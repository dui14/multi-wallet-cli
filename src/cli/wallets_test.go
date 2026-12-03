package cli

import "testing"

func TestIsLastWallet(t *testing.T) {
	cases := map[int]bool{0: true, 1: true, 2: false, 5: false}
	for count, want := range cases {
		if got := isLastWallet(count); got != want {
			t.Fatalf("count %d: expected %v, got %v", count, want, got)
		}
	}
}
