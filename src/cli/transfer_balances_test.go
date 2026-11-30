package cli

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"multi-wallet-cli/domain/amount"
	"multi-wallet-cli/domain/wallet"
)

func sampleSourceBalances() []sourceBalance {
	return []sourceBalance{
		{Wallet: wallet.PublicWallet{Label: "main"}, Balance: big.NewInt(0), Known: true},
		{Wallet: wallet.PublicWallet{Label: "sub1"}, Balance: big.NewInt(5_000_000), Known: true},
		{Wallet: wallet.PublicWallet{Label: "sub2"}, Balance: big.NewInt(5_000_000), Known: true},
		{Wallet: wallet.PublicWallet{Label: "sub3"}, Balance: big.NewInt(5_000_000), Known: true},
		{Wallet: wallet.PublicWallet{Label: "sub4"}, Balance: big.NewInt(0), Known: true},
	}
}

func TestSummarizeBalances_SumsAndCountsFundedWallets(t *testing.T) {
	summary := summarizeBalances(sampleSourceBalances())
	if summary.Total.Cmp(big.NewInt(15_000_000)) != 0 {
		t.Fatalf("total = %s", summary.Total)
	}
	if summary.Funded != 3 || summary.Wallets != 5 || summary.Unknown != 0 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestSummarizeBalances_UnknownWalletsExcludedFromSum(t *testing.T) {
	items := append(sampleSourceBalances(), sourceBalance{Wallet: wallet.PublicWallet{Label: "down"}})
	summary := summarizeBalances(items)
	if summary.Total.Cmp(big.NewInt(15_000_000)) != 0 || summary.Unknown != 1 || summary.Wallets != 6 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestAggregateChoiceLabel(t *testing.T) {
	summary := summarizeBalances(sampleSourceBalances())
	if got := aggregateChoiceLabel("USDC", 6, summary); got != "USDC · 15 (3/5)" {
		t.Fatalf("label = %q", got)
	}
	items := append(sampleSourceBalances(), sourceBalance{})
	if got := aggregateChoiceLabel("USDC", 6, summarizeBalances(items)); got != "USDC · 15 (3/6, 1?)" {
		t.Fatalf("label with unknown = %q", got)
	}
}

func TestFundedAndLargestBalances(t *testing.T) {
	items := sampleSourceBalances()
	if got := len(fundedBalances(items)); got != 3 {
		t.Fatalf("funded = %d", got)
	}
	if got := largestBalance(items); got.Cmp(big.NewInt(5_000_000)) != 0 {
		t.Fatalf("largest = %s", got)
	}
	if largestBalance([]sourceBalance{{}}) != nil {
		t.Fatal("largest of unknown balances must be nil")
	}
}

func TestValidateSourceAmount_AgainstLargestBalance(t *testing.T) {
	largest := largestBalance(sampleSourceBalances())
	if err := validateSourceAmount(big.NewInt(4_999_999), largest); err != nil {
		t.Fatalf("value below the largest balance must pass, got %v", err)
	}
	if err := validateSourceAmount(big.NewInt(5_000_000), largest); !errors.Is(err, amount.ErrNotBelowBalance) {
		t.Fatalf("value equal to the balance must fail, got %v", err)
	}
	if err := validateSourceAmount(big.NewInt(0), largest); !errors.Is(err, amount.ErrNonPositive) {
		t.Fatalf("zero must fail, got %v", err)
	}
	if err := validateSourceAmount(big.NewInt(1), nil); !errors.Is(err, amount.ErrBalanceUnavailable) {
		t.Fatalf("missing balance must fail, got %v", err)
	}
}

func TestSourceDisplayName_FallsBackToAddress(t *testing.T) {
	if got := sourceDisplayName(wallet.PublicWallet{Label: "evm-sub1"}); got != "evm-sub1" {
		t.Fatalf("name = %q", got)
	}
	if got := sourceDisplayName(wallet.PublicWallet{Address: "0x00000000000000000000000000000000000000a1"}); got == "" {
		t.Fatal("unlabeled wallet must show a shortened address")
	}
}

func TestFundedBalances_ExcludesUnknownWallets(t *testing.T) {
	items := append(sampleSourceBalances(), sourceBalance{Wallet: wallet.PublicWallet{Label: "down"}})
	for _, item := range fundedBalances(items) {
		if item.Wallet.Label == "down" {
			t.Fatal("unreadable wallet must not be prompted or sent")
		}
	}
}

func TestDestinationKey_MatchesChecksumForLowercase(t *testing.T) {
	raw := "0xfd9e762a5f3d69d84a0509e3926e901525ea7455"
	if got := destinationKey(strings.ToLower(raw)); got != common.HexToAddress(raw).Hex() {
		t.Fatalf("key = %s", got)
	}
}
