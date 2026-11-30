package cli

import (
	"math/big"
	"testing"

	transferapp "multi-wallet-cli/app/transfer"
	"multi-wallet-cli/infra/i18n"
)

func TestHasZeroBalance(t *testing.T) {
	cases := []struct {
		name    string
		balance *big.Int
		want    bool
	}{
		{"unknown", nil, false},
		{"zero", big.NewInt(0), true},
		{"funded", big.NewInt(1), false},
	}
	for _, item := range cases {
		line := transferapp.TokenLine{Symbol: "USDC", Decimals: 6, Balance: item.balance}
		if got := hasZeroBalance(line); got != item.want {
			t.Fatalf("%s: got %v want %v", item.name, got, item.want)
		}
	}
}

func TestSkipEmptyToken_MarksMaxAndKeepsFundedUntouched(t *testing.T) {
	empty := transferapp.TokenLine{Symbol: "USDC", Decimals: 6, Balance: big.NewInt(0), Amount: big.NewInt(5)}
	if !skipEmptyToken(&empty) || !empty.SkipZero || empty.Max || empty.Amount != nil {
		t.Fatalf("zero balance must be skipped and flagged, got %+v", empty)
	}
	funded := transferapp.TokenLine{Symbol: "USDT", Decimals: 6, Balance: big.NewInt(7)}
	if skipEmptyToken(&funded) || funded.Max {
		t.Fatalf("funded token must not be skipped, got %+v", funded)
	}
}

func TestSkippedTokenText(t *testing.T) {
	i18n.SetLanguage("en")
	line := transferapp.TokenLine{Symbol: "USDC", Decimals: 6, Balance: big.NewInt(0)}
	if got := skippedTokenText(line); got != "USDC · 0 · skipped" {
		t.Fatalf("unexpected label %q", got)
	}
}
