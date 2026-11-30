package amount

import (
	"math/big"
	"testing"
)

func TestAtMostBalance_AllowsEqualRejectsAbove(t *testing.T) {
	balance := big.NewInt(100)
	if err := AtMostBalance(big.NewInt(100), balance); err != nil {
		t.Fatalf("equal must pass, got %v", err)
	}
	if err := AtMostBalance(big.NewInt(101), balance); err != ErrNotAtMostBalance {
		t.Fatalf("above must fail, got %v", err)
	}
	if err := AtMostBalance(big.NewInt(0), balance); err != ErrNonPositive {
		t.Fatalf("zero must fail, got %v", err)
	}
	if err := AtMostBalance(big.NewInt(1), nil); err != ErrBalanceUnavailable {
		t.Fatalf("nil balance must fail, got %v", err)
	}
}

func TestTotalAtMostBalance_AllowsSumEqualToBalance(t *testing.T) {
	balance := big.NewInt(100)
	if err := TotalAtMostBalance([]*big.Int{big.NewInt(40), big.NewInt(60)}, balance); err != nil {
		t.Fatalf("sum equal must pass, got %v", err)
	}
	if err := TotalAtMostBalance([]*big.Int{big.NewInt(40), big.NewInt(61)}, balance); err != ErrTotalNotAtMostBalance {
		t.Fatalf("sum above must fail, got %v", err)
	}
	if err := TotalAtMostBalance([]*big.Int{big.NewInt(40), big.NewInt(0)}, balance); err != ErrNonPositive {
		t.Fatalf("zero entry must fail, got %v", err)
	}
}

func TestValidate_TokenEqualOkNativeEqualRejected(t *testing.T) {
	balance := big.NewInt(100)
	if err := ValidateOne(false, big.NewInt(100), balance); err != nil {
		t.Fatalf("token equal must pass, got %v", err)
	}
	if err := ValidateOne(true, big.NewInt(100), balance); err != ErrNotBelowBalance {
		t.Fatalf("native equal must fail, got %v", err)
	}
	if err := ValidateRepeated(false, big.NewInt(50), 2, balance); err != nil {
		t.Fatalf("token repeated total equal must pass, got %v", err)
	}
	if err := ValidateRepeated(true, big.NewInt(50), 2, balance); err != ErrTotalNotBelowBalance {
		t.Fatalf("native repeated total equal must fail, got %v", err)
	}
	if err := ValidateRepeated(false, big.NewInt(50), 0, balance); err != ErrNonPositive {
		t.Fatalf("zero count must fail, got %v", err)
	}
	if err := ValidateTotal(false, []*big.Int{big.NewInt(30), big.NewInt(70)}, balance); err != nil {
		t.Fatalf("token total equal must pass, got %v", err)
	}
	if err := ValidateTotal(true, []*big.Int{big.NewInt(30), big.NewInt(70)}, balance); err != ErrTotalNotBelowBalance {
		t.Fatalf("native total equal must fail, got %v", err)
	}
}
