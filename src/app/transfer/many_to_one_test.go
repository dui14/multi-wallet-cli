package transfer

import (
	"context"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"multi-wallet-cli/domain/wallet"
)

const (
	manyTokenAddress = "0x00000000000000000000000000000000000000A1"
	manyRecipient    = "0x00000000000000000000000000000000000000B2"
	manySourceOne    = "0x0000000000000000000000000000000000000C01"
	manySourceTwo    = "0x0000000000000000000000000000000000000C02"
	manySourceThree  = "0x0000000000000000000000000000000000000C03"
)

func manyFlow(balances map[string]*big.Int) *Flow {
	flow := &Flow{balances: map[string]*big.Int{}, meta: map[string]TokenLine{}}
	for owner, value := range balances {
		flow.balances[owner+":"+normalizeEVMAddress(manyTokenAddress)] = value
		flow.balances[owner+":"] = value
	}
	return flow
}

func manySource(label string, address string) wallet.PublicWallet {
	return wallet.PublicWallet{Label: label, Address: address, ChainKind: wallet.ChainKindEVM}
}

func manyToken() TokenLine {
	return TokenLine{Symbol: "USDC", Address: manyTokenAddress, Decimals: 6}
}

func runManyLine(t *testing.T, flow *Flow, source wallet.PublicWallet, item TokenLine) (LinePlan, string) {
	t.Helper()
	line, skip, err := flow.manyToOneLine(context.Background(), source, manyRecipient, item)
	if err != nil {
		t.Fatal(err)
	}
	return line, skip
}

func TestManyToOneLine_EqualFixedSkipsInsufficientWallet(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{
		manySourceOne: big.NewInt(5_000_000),
		manySourceTwo: big.NewInt(2_000_000),
	})
	item := manyToken()
	item.Amount = big.NewInt(3_000_000)

	line, skip := runManyLine(t, flow, manySource("sub1", manySourceOne), item)
	if skip != "" || line.Value.Cmp(big.NewInt(3_000_000)) != 0 {
		t.Fatalf("funded wallet must send the fixed amount, got value %v skip %q", line.Value, skip)
	}
	_, skip = runManyLine(t, flow, manySource("sub2", manySourceTwo), item)
	if skip != skipInsufficientBalance {
		t.Fatalf("wallet below the fixed amount must be skipped, got %q", skip)
	}
}

func TestManyToOneLine_FixedEqualToBalanceIsSkipped(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(5_000_000)})
	item := manyToken()
	item.Amount = big.NewInt(5_000_000)
	_, skip := runManyLine(t, flow, manySource("sub1", manySourceOne), item)
	if skip != skipInsufficientBalance {
		t.Fatalf("amount equal to balance must be skipped, got %q", skip)
	}
}

func TestManyToOneLine_ZeroBalanceStillSkipped(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(0)})
	item := manyToken()
	item.Amount = big.NewInt(1)
	_, skip := runManyLine(t, flow, manySource("main", manySourceOne), item)
	if skip != skipZeroBalance {
		t.Fatalf("zero balance must keep its reason, got %q", skip)
	}
}

func TestManyToOneLine_PerSourceAmounts(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{
		manySourceOne:   big.NewInt(5_000_000),
		manySourceTwo:   big.NewInt(5_000_000),
		manySourceThree: big.NewInt(5_000_000),
	})
	item := manyToken()
	item.PerSource = map[string]*big.Int{
		normalizeEVMAddress(manySourceOne): big.NewInt(1_000_000),
	}
	item.PerSourceMax = map[string]bool{normalizeEVMAddress(manySourceTwo): true}

	first, skip := runManyLine(t, flow, manySource("sub1", manySourceOne), item)
	if skip != "" || first.Value.Cmp(big.NewInt(1_000_000)) != 0 {
		t.Fatalf("sub1 value = %v skip %q", first.Value, skip)
	}
	second, skip := runManyLine(t, flow, manySource("sub2", manySourceTwo), item)
	if skip != "" || second.Value.Cmp(big.NewInt(5_000_000)) != 0 {
		t.Fatalf("explicit max must send the full balance, got %v skip %q", second.Value, skip)
	}
	_, skip = runManyLine(t, flow, manySource("sub3", manySourceThree), item)
	if skip != skipNoAmount {
		t.Fatalf("wallet absent from both maps must be skipped, got %q", skip)
	}
}

func TestManyToOneLine_PerSourceEmptyMapsSkipEveryone(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(5_000_000)})
	item := manyToken()
	item.PerSource = map[string]*big.Int{}
	item.PerSourceMax = map[string]bool{}
	_, skip := runManyLine(t, flow, manySource("down", manySourceOne), item)
	if skip != skipNoAmount {
		t.Fatalf("different mode with no entry must skip, got %q", skip)
	}
}

func TestManyToOneLine_PerSourceKeyNormalization(t *testing.T) {
	lower := strings.ToLower(manySourceOne)
	flow := manyFlow(map[string]*big.Int{lower: big.NewInt(5_000_000)})
	item := manyToken()
	item.PerSource = map[string]*big.Int{normalizeEVMAddress(lower): big.NewInt(2_000_000)}
	line, skip := runManyLine(t, flow, manySource("sub1", lower), item)
	if skip != "" || line.Value.Cmp(big.NewInt(2_000_000)) != 0 {
		t.Fatalf("lowercase source must match its checksum key, got %v skip %q", line.Value, skip)
	}
}

func TestManyToOneLine_EqualBlankAndFixedAcrossTokens(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(5_000_000)})
	source := manySource("sub1", manySourceOne)
	blank := manyToken()
	blank.Max = true
	fixed := manyToken()
	fixed.Amount = big.NewInt(2_000_000)

	maxLine, skip := runManyLine(t, flow, source, blank)
	if skip != "" || maxLine.Value.Cmp(big.NewInt(5_000_000)) != 0 {
		t.Fatalf("blank token must send max, got %v skip %q", maxLine.Value, skip)
	}
	fixedLine, skip := runManyLine(t, flow, source, fixed)
	if skip != "" || fixedLine.Value.Cmp(big.NewInt(2_000_000)) != 0 {
		t.Fatalf("fixed token must send its amount, got %v skip %q", fixedLine.Value, skip)
	}
}

func TestManyToOneLine_MaxPathUnchanged(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(7_000_000)})
	item := manyToken()
	item.Max = true
	line, skip := runManyLine(t, flow, manySource("sub1", manySourceOne), item)
	if skip != "" || line.Value.Cmp(big.NewInt(7_000_000)) != 0 {
		t.Fatalf("max must send the full token balance, got %v skip %q", line.Value, skip)
	}

	native := TokenLine{Symbol: "ETH", Native: true, Max: true}
	nativeLine, skip := runManyLine(t, flow, manySource("sub1", manySourceOne), native)
	if skip != "" || !nativeLine.Token.Max || nativeLine.Value.Sign() != 0 {
		t.Fatalf("native max must stay deferred to gas planning, got %+v skip %q", nativeLine, skip)
	}
}

func TestManyToOneLine_NativeFixedAmount(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{
		manySourceOne: big.NewInt(1_000),
		manySourceTwo: big.NewInt(100),
	})
	item := TokenLine{Symbol: "ETH", Native: true, Amount: big.NewInt(400)}

	line, skip := runManyLine(t, flow, manySource("sub1", manySourceOne), item)
	if skip != "" || line.Token.Max || line.Value.Cmp(big.NewInt(400)) != 0 {
		t.Fatalf("fixed native amount must be sent as is, got %+v skip %q", line, skip)
	}
	_, skip = runManyLine(t, flow, manySource("sub2", manySourceTwo), item)
	if skip != skipInsufficientBalance {
		t.Fatalf("native wallet below the amount must be skipped, got %q", skip)
	}
}

func TestPreflightOwner_NativeFixedAmountMustCoverGas(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(1_000)})
	owner := manySource("sub1", manySourceOne)
	item := TokenLine{Symbol: "ETH", Native: true, Amount: big.NewInt(900)}
	line := flow.transferLine(owner, manyRecipient, item, big.NewInt(900))
	plan := &Plan{Lines: []LinePlan{line}}
	group := indexGroup{owner: owner, indexes: []int{0}}

	enough := []plannedChunk{{cost: big.NewInt(100)}}
	if err := flow.preflightOwner(context.Background(), plan, group, enough); err != nil {
		t.Fatalf("amount plus gas equal to the balance must pass, got %v", err)
	}
	short := []plannedChunk{{cost: big.NewInt(101)}}
	err := flow.preflightOwner(context.Background(), plan, group, short)
	if err == nil || !strings.Contains(err.Error(), "native balance too low") {
		t.Fatalf("amount plus gas above the balance must fail, got %v", err)
	}
}

func TestNormalizeEVMAddress_ChecksumForLowercase(t *testing.T) {
	raw := "0xfd9e762a5f3d69d84a0509e3926e901525ea7455"
	if got := normalizeEVMAddress(raw); got != common.HexToAddress(raw).Hex() {
		t.Fatalf("key = %s", got)
	}
}
