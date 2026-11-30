package transfer

import (
	"context"
	"math/big"
	"testing"

	"multi-wallet-cli/domain/wallet"
	"multi-wallet-cli/infra/config"
)

const (
	skipTokenUSDC = "0x00000000000000000000000000000000000000D1"
	skipTokenUSDT = "0x00000000000000000000000000000000000000D2"
	skipOwner     = "0x0000000000000000000000000000000000000E01"
	skipDest      = "0x0000000000000000000000000000000000000F01"
)

func skipFlow(native *big.Int, usdc *big.Int, usdt *big.Int) *Flow {
	flow := &Flow{
		balances: map[string]*big.Int{},
		meta:     map[string]TokenLine{},
		network:  config.Network{NativeSymbol: "BNB", NativeDecimals: 18},
	}
	flow.balances[skipOwner+":"] = native
	flow.balances[skipOwner+":"+normalizeEVMAddress(skipTokenUSDC)] = usdc
	flow.balances[skipOwner+":"+normalizeEVMAddress(skipTokenUSDT)] = usdt
	return flow
}

func skipRequest(mode string, tokens []TokenLine) Request {
	return Request{
		Mode:       mode,
		From:       wallet.PublicWallet{Label: "evm-main", Address: skipOwner, ChainKind: wallet.ChainKindEVM},
		To:         skipDest,
		Recipients: []string{skipDest, "0x0000000000000000000000000000000000000F02", "0x0000000000000000000000000000000000000F03"},
		Tokens:     tokens,
		Split:      SplitSame,
	}
}

func skipTokens() []TokenLine {
	return []TokenLine{
		{Symbol: "USDC", Address: skipTokenUSDC, Decimals: 6, Max: true},
		{Symbol: "USDT", Address: skipTokenUSDT, Decimals: 6, Max: true},
		{Symbol: "BNB", Native: true, Max: true},
	}
}

func TestCollectOneToOne_SkipsZeroBalanceTokens(t *testing.T) {
	flow := skipFlow(big.NewInt(1_130_000_000_000_000), big.NewInt(0), big.NewInt(0))
	plan, err := flow.collectOneToOne(context.Background(), skipRequest(ModeOneToOne, skipTokens()))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Lines) != 1 || !plan.Lines[0].Token.Native {
		t.Fatalf("only the native line must remain, got %d lines", len(plan.Lines))
	}
	if len(plan.Skipped) != 2 || plan.Skipped[0].Token != "USDC" || plan.Skipped[1].Token != "USDT" {
		t.Fatalf("expected USDC and USDT skipped, got %+v", plan.Skipped)
	}
	for _, skip := range plan.Skipped {
		if skip.Wallet != "evm-main" || skip.Reason != skipZeroBalance {
			t.Fatalf("unexpected skip row %+v", skip)
		}
	}
}

func TestCollectOneToOne_AllZeroFails(t *testing.T) {
	flow := skipFlow(big.NewInt(0), big.NewInt(0), big.NewInt(0))
	_, err := flow.collectOneToOne(context.Background(), skipRequest(ModeOneToOne, skipTokens()))
	if err == nil || err.Error() != "no tokens have transferable balance" {
		t.Fatalf("all-zero balances must fail with the no-balance error, got %v", err)
	}
}

func TestCollectOneToOne_FixedAmountAboveBalanceStillFails(t *testing.T) {
	flow := skipFlow(big.NewInt(1), big.NewInt(5_000_000), big.NewInt(0))
	tokens := []TokenLine{{Symbol: "USDC", Address: skipTokenUSDC, Decimals: 6, Amount: big.NewInt(5_000_001)}}
	if _, err := flow.collectOneToOne(context.Background(), skipRequest(ModeOneToOne, tokens)); err == nil {
		t.Fatal("amount above balance must fail")
	}
}

func TestCollectOneToMany_SkipsZeroBalanceToken(t *testing.T) {
	flow := skipFlow(big.NewInt(1_000_000), big.NewInt(0), big.NewInt(0))
	tokens := []TokenLine{
		{Symbol: "USDC", Address: skipTokenUSDC, Decimals: 6, Max: true},
		{Symbol: "BNB", Native: true, Amount: big.NewInt(1000)},
	}
	plan, err := flow.collectOneToMany(context.Background(), skipRequest(ModeOneToMany, tokens))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Lines) != 3 {
		t.Fatalf("native must send to every recipient, got %d lines", len(plan.Lines))
	}
	for _, line := range plan.Lines {
		if !line.Token.Native {
			t.Fatalf("unexpected token line %s", line.Token.Symbol)
		}
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Token != "USDC" || plan.Skipped[0].Reason != skipZeroBalance {
		t.Fatalf("expected USDC skipped, got %+v", plan.Skipped)
	}
}

func TestCollectOneToMany_ZeroNativeSkipped(t *testing.T) {
	flow := skipFlow(big.NewInt(0), big.NewInt(9_000_000), big.NewInt(0))
	tokens := []TokenLine{
		{Symbol: "USDC", Address: skipTokenUSDC, Decimals: 6, Max: true},
		{Symbol: "BNB", Native: true, Max: true},
	}
	plan, err := flow.collectOneToMany(context.Background(), skipRequest(ModeOneToMany, tokens))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Lines) != 3 || len(plan.Skipped) != 1 || plan.Skipped[0].Token != "BNB" {
		t.Fatalf("expected 3 USDC lines and BNB skipped, got %d lines, %+v", len(plan.Lines), plan.Skipped)
	}
}

func TestCollectOneToMany_MaxDropsZeroShares(t *testing.T) {
	flow := skipFlow(big.NewInt(0), big.NewInt(2), big.NewInt(0))
	tokens := []TokenLine{{Symbol: "USDC", Address: skipTokenUSDC, Decimals: 6, Max: true}}
	plan, err := flow.collectOneToMany(context.Background(), skipRequest(ModeOneToMany, tokens))
	if err != nil {
		t.Fatal(err)
	}
	total := big.NewInt(0)
	for _, line := range plan.Lines {
		if line.Value.Sign() <= 0 {
			t.Fatalf("zero-value line must be dropped, got %v", line.Value)
		}
		total.Add(total, line.Value)
	}
	if len(plan.Lines) != 2 || total.Cmp(big.NewInt(2)) != 0 {
		t.Fatalf("expected two lines totalling 2, got %d lines total %v", len(plan.Lines), total)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0].Reason != skipShareRoundsToZero || plan.Skipped[0].Token != "USDC" {
		t.Fatalf("expected one share skip row, got %+v", plan.Skipped)
	}
	if len(plan.Phases) != 1 || len(plan.Phases[0].Recipients) != 2 || len(plan.Phases[0].Values) != 2 {
		t.Fatalf("phase must list only funded recipients, got %+v", plan.Phases)
	}
}

func TestPositiveShares(t *testing.T) {
	recipients := []string{"a", "b", "c"}
	values := []*big.Int{big.NewInt(1), big.NewInt(0), big.NewInt(3)}
	gotRecipients, gotValues, droppedRecipients := positiveShares(recipients, values)
	if len(gotRecipients) != 2 || gotRecipients[0] != "a" || gotRecipients[1] != "c" || len(gotValues) != 2 || len(droppedRecipients) != 1 || droppedRecipients[0] != "b" {
		t.Fatalf("unexpected result %v %v", gotRecipients, gotValues)
	}
	empty, none, _ := positiveShares(recipients, []*big.Int{big.NewInt(0), big.NewInt(0), big.NewInt(0)})
	if len(empty) != 0 || len(none) != 0 {
		t.Fatal("all-zero shares must yield nothing")
	}
}

func TestCollectOneToOne_SkipZeroFlagSkipsFundedToken(t *testing.T) {
	flow := skipFlow(big.NewInt(1_000_000), big.NewInt(5_000_000), big.NewInt(0))
	tokens := []TokenLine{
		{Symbol: "USDC", Address: skipTokenUSDC, Decimals: 6, SkipZero: true},
		{Symbol: "BNB", Native: true, Max: true},
	}
	plan, err := flow.collectOneToOne(context.Background(), skipRequest(ModeOneToOne, tokens))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Lines) != 1 || !plan.Lines[0].Token.Native || len(plan.Skipped) != 1 || plan.Skipped[0].Token != "USDC" {
		t.Fatalf("flagged token must be skipped despite balance, got %d lines %+v", len(plan.Lines), plan.Skipped)
	}
}

func TestCollectOneToMany_SkipZeroFlagSkipsFundedToken(t *testing.T) {
	flow := skipFlow(big.NewInt(1_000_000), big.NewInt(5_000_000), big.NewInt(0))
	tokens := []TokenLine{
		{Symbol: "USDC", Address: skipTokenUSDC, Decimals: 6, SkipZero: true},
		{Symbol: "BNB", Native: true, Amount: big.NewInt(1000)},
	}
	plan, err := flow.collectOneToMany(context.Background(), skipRequest(ModeOneToMany, tokens))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Lines) != 3 || len(plan.Skipped) != 1 || plan.Skipped[0].Token != "USDC" || plan.Skipped[0].Reason != skipZeroBalance {
		t.Fatalf("flagged token must be skipped despite balance, got %d lines %+v", len(plan.Lines), plan.Skipped)
	}
}
