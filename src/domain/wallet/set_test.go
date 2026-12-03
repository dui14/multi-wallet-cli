package wallet

import "testing"

func TestWalletSetAddRemove(t *testing.T) {
	set := NewSet(nil, nil)
	first := New("0xaaa", "alpha", ChainKindEVM, []byte{1, 2, 3})
	second := New("0xbbb", "beta", ChainKindEVM, []byte{4, 5, 6})
	set.Add(first)
	set.Add(second)
	if set.Count() != 2 {
		t.Fatalf("expected 2 wallets, got %d", set.Count())
	}
	if set.ByLabel("alpha") != first {
		t.Fatal("expected alpha lookup after add")
	}
	if !set.Remove("alpha") {
		t.Fatal("expected remove to report true")
	}
	if set.Count() != 1 || set.ByLabel("alpha") != nil {
		t.Fatal("expected alpha gone")
	}
	for _, b := range first.PrivateKeyCopy() {
		if b != 0 {
			t.Fatal("expected removed wallet key to be zeroized")
		}
	}
	if set.ByLabel("beta") != second {
		t.Fatal("expected beta untouched")
	}
	if set.Remove("missing") {
		t.Fatal("expected remove of unknown label to report false")
	}
}

func TestWalletSetAddReplacesSameLabel(t *testing.T) {
	set := NewSet(nil, nil)
	set.Add(New("0xaaa", "alpha", ChainKindEVM, []byte{1}))
	set.Add(New("0xccc", "alpha", ChainKindEVM, []byte{2}))
	if set.Count() != 1 {
		t.Fatalf("expected 1 wallet, got %d", set.Count())
	}
	if set.ByLabel("alpha").Address != "0xccc" {
		t.Fatal("expected replacement wallet")
	}
}
