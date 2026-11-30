package cli

import (
	"reflect"
	"testing"

	"multi-wallet-cli/infra/config"
)

func TestNetworkListRowsSortsCaseInsensitiveAndDashes(t *testing.T) {
	got := networkListRows(map[string]config.Network{
		"solana": {Name: "solana", VMType: "svm", ChainID: 0},
		"base":   {Name: "Base", VMType: "evm", ChainID: 8453, Explorer: "https://basescan.org"},
		"arb":    {Name: "arbitrum", VMType: "evm", ChainID: 42161},
	})
	want := [][]string{
		{"arbitrum", "42161", "evm", "-"},
		{"Base", "8453", "evm", "https://basescan.org"},
		{"solana", "-", "svm", "-"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestNetworkListRowsFallsBackToSlugWhenNameEmpty(t *testing.T) {
	got := networkListRows(map[string]config.Network{"optimism": {VMType: "evm", ChainID: 10}})
	want := [][]string{{"optimism", "10", "evm", "-"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestNetworkListRowsTiebreaksSameNameByCase(t *testing.T) {
	got := networkListRows(map[string]config.Network{
		"b": {Name: "base", VMType: "evm", ChainID: 2},
		"a": {Name: "Base", VMType: "evm", ChainID: 1},
	})
	want := [][]string{
		{"Base", "1", "evm", "-"},
		{"base", "2", "evm", "-"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTokenListRowsUsesDisplayNameAndSorts(t *testing.T) {
	networks := map[string]config.Network{"base": {Name: "Base"}}
	tokens := map[string]map[string]config.Token{
		"unknown": {"ZED": {Symbol: "ZED", Address: "0x3"}},
		"base": {
			"USDC": {Symbol: "USDC", Address: "0x2"},
			"DAI":  {Symbol: "DAI", Address: "0x1"},
		},
	}
	want := [][]string{
		{"DAI", "Base", "0x1"},
		{"USDC", "Base", "0x2"},
		{"ZED", "unknown", "0x3"},
	}
	if got := tokenListRows(tokens, networks); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestTokenListRowsDashesEmptyAddress(t *testing.T) {
	tokens := map[string]map[string]config.Token{"base": {"ETH": {Symbol: "ETH"}}}
	want := [][]string{{"ETH", "base", "-"}}
	if got := tokenListRows(tokens, nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
