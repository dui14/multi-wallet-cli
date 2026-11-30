package cli

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	transferapp "multi-wallet-cli/app/transfer"
	"multi-wallet-cli/domain/amount"
)

func TestValidateSourceAmount_TokenAndNativeBoundaries(t *testing.T) {
	balance := big.NewInt(5_000_000)
	if err := validateSourceAmount(false, big.NewInt(5_000_000), balance); err != nil {
		t.Fatalf("token equal to the balance must pass, got %v", err)
	}
	if err := validateSourceAmount(false, big.NewInt(5_000_001), balance); !errors.Is(err, amount.ErrNotAtMostBalance) {
		t.Fatalf("token above the balance must fail, got %v", err)
	}
	if err := validateSourceAmount(true, big.NewInt(5_000_000), balance); !errors.Is(err, amount.ErrNotBelowBalance) {
		t.Fatalf("native equal to the balance must fail, got %v", err)
	}
	if err := validateSourceAmount(true, big.NewInt(4_999_999), balance); err != nil {
		t.Fatalf("native below the balance must pass, got %v", err)
	}
}

func TestBalanceTag(t *testing.T) {
	if got := balanceTag("USDC", 6, big.NewInt(15_000_000)); got != "USDC · 15" {
		t.Fatalf("tag = %q", got)
	}
	if got := balanceTag("USDC", 6, nil); got != "USDC" {
		t.Fatalf("tag without balance = %q", got)
	}
}

func TestTokenChoiceLabel_NativeShowsBalance(t *testing.T) {
	line := transferapp.TokenLine{Symbol: "HYPE", Native: true, Decimals: 18, Balance: big.NewInt(77_000_000_000_000_000)}
	if got := tokenChoiceLabel(line, "HYPE"); got != "Native (HYPE) · 0.077" {
		t.Fatalf("label = %q", got)
	}
	line.Balance = nil
	if got := tokenChoiceLabel(line, "HYPE"); got != "Native (HYPE)" {
		t.Fatalf("label without balance = %q", got)
	}
}

func TestAmountRejectText_TokenAndNativeWording(t *testing.T) {
	token := amountRejectText("USDC", big.NewInt(5_000_000), 6, amount.ErrNotAtMostBalance)
	if !strings.Contains(token, "at most") {
		t.Fatalf("token text = %q", token)
	}
	total := amountRejectText("USDC", big.NewInt(5_000_000), 6, amount.ErrTotalNotAtMostBalance)
	if !strings.Contains(total, "at most") {
		t.Fatalf("token total text = %q", total)
	}
	native := amountRejectText("HYPE", big.NewInt(5_000_000), 6, amount.ErrNotBelowBalance)
	if !strings.Contains(native, "less than") {
		t.Fatalf("native text = %q", native)
	}
}
