package transfer

import (
	"math/big"
	"testing"
)

func TestManyToOneLine_TokenFullBalanceSends(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(5_000_000)})
	source := manySource("sub1", manySourceOne)
	item := manyToken()
	item.Amount = big.NewInt(5_000_000)
	line, skip := runManyLine(t, flow, source, item)
	if skip != "" || line.Value.Cmp(big.NewInt(5_000_000)) != 0 {
		t.Fatalf("token amount equal to balance must send, got %v skip %q", line.Value, skip)
	}
	item.Amount = big.NewInt(5_000_001)
	_, skip = runManyLine(t, flow, source, item)
	if skip != skipInsufficientBalance {
		t.Fatalf("token amount above balance must be skipped, got %q", skip)
	}
}

func TestManyToOneLine_NativeEqualToBalanceIsSkipped(t *testing.T) {
	flow := manyFlow(map[string]*big.Int{manySourceOne: big.NewInt(1_000)})
	item := TokenLine{Symbol: "ETH", Native: true, Amount: big.NewInt(1_000)}
	_, skip := runManyLine(t, flow, manySource("sub1", manySourceOne), item)
	if skip != skipInsufficientBalance {
		t.Fatalf("native amount equal to balance must be skipped, got %q", skip)
	}
}

func TestResolveAmount_TokenFullBalanceOneToOne(t *testing.T) {
	flow := &Flow{}
	item := manyToken()
	item.Amount = big.NewInt(5_000_000)
	value, err := flow.resolveAmount(item, big.NewInt(5_000_000))
	if err != nil || value.Cmp(big.NewInt(5_000_000)) != 0 {
		t.Fatalf("full balance must resolve, got %v err %v", value, err)
	}
	item.Amount = big.NewInt(5_000_001)
	if _, err := flow.resolveAmount(item, big.NewInt(5_000_000)); err == nil {
		t.Fatal("amount above balance must fail")
	}
}

func TestRequireBelowBalance_OneToManyTokenTotalEqualAllowed(t *testing.T) {
	values := []*big.Int{big.NewInt(2_000_000), big.NewInt(3_000_000)}
	if err := requireBelowBalance("USDC", values, big.NewInt(5_000_000), false); err != nil {
		t.Fatalf("token total equal to balance must pass, got %v", err)
	}
	if err := requireBelowBalance("USDC", values, big.NewInt(4_999_999), false); err == nil {
		t.Fatal("token total above balance must fail")
	}
	if err := requireBelowBalance("ETH", values, big.NewInt(5_000_000), true); err == nil {
		t.Fatal("native total equal to balance must fail")
	}
}
