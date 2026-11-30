package configsvc

import (
	"context"
	"errors"
	"strings"
	"testing"

	"multi-wallet-cli/app/ports"
)

type fakeMetadata struct {
	meta  ports.ChainMetadata
	found bool
	err   error
}

func (f fakeMetadata) LookupChain(context.Context, int64) (ports.ChainMetadata, bool, error) {
	return f.meta, f.found, f.err
}

func suggestService(t *testing.T, sources ...MetadataSource) *Service {
	t.Helper()
	service := liveService(t)
	WithChainMetadata(sources...)(service)
	return service
}

func TestSuggestNetwork_FirstSourceIsAuthoritative(t *testing.T) {
	relaySource := MetadataSource{Name: "relay", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "HyperEVM", VMType: "evm", NativeSymbol: "HYPE", NativeDecimals: 18, Explorer: "https://hyperevmscan.io",
	}}}
	listSource := MetadataSource{Name: "chainlist", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Other", NativeSymbol: "XXX", NativeDecimals: 6, Explorer: "https://other.example/", Testnet: true,
	}}}
	good := chainServer(t, 999)
	service := suggestService(t, relaySource, listSource)

	got, err := service.SuggestNetwork(context.Background(), 999, []string{good.URL})

	expectNoError(t, err)
	expectTrue(t, got.Found)
	expectEqual(t, []string{"relay"}, got.Sources)
	expectEqual(t, "HyperEVM", got.Draft.Name)
	expectEqual(t, "HYPE", got.Draft.NativeSymbol)
	expectEqual(t, uint8(18), got.Draft.NativeDecimals)
	expectEqual(t, "https://hyperevmscan.io/", got.Draft.Explorer)
	expectEqual(t, []string{good.URL}, got.Draft.RPCs)
	expectFalse(t, got.Testnet)
}

func TestSuggestNetwork_ChainlistOnlyTestnet(t *testing.T) {
	good1 := chainServer(t, 998)
	good2 := chainServer(t, 998)
	bad := forbiddenServer(t)
	listSource := MetadataSource{Name: "chainlist", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Hyperliquid EVM Testnet", VMType: "evm", NativeSymbol: "HYPE", NativeDecimals: 18, Testnet: true,
		RPCs: []string{bad.URL, good1.URL, good2.URL},
	}}}
	relaySource := MetadataSource{Name: "relay", Source: fakeMetadata{}}
	service := suggestService(t, relaySource, listSource)

	got, err := service.SuggestNetwork(context.Background(), 998, nil)

	expectNoError(t, err)
	expectTrue(t, got.Found)
	expectEqual(t, []string{"chainlist"}, got.Sources)
	expectEqual(t, []string{good1.URL, good2.URL}, got.Draft.RPCs)
	expectLen(t, got.Warnings, 2)
	expectEqual(t, WarningRPCSkipped, got.Warnings[0].Kind)
	expectEqual(t, 1, got.Warnings[0].Index)
	expectEqual(t, WarningExplorerAbsent, got.Warnings[1].Kind)
}

func TestSuggestNetwork_CapsSuggestedRPCs(t *testing.T) {
	var urls []string
	for i := 0; i < maxSuggestedRPCs+2; i++ {
		urls = append(urls, chainServer(t, 5).URL)
	}
	source := MetadataSource{Name: "chainlist", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Goerli", NativeSymbol: "ETH", NativeDecimals: 18, RPCs: urls,
	}}}
	service := suggestService(t, source)

	got, err := service.SuggestNetwork(context.Background(), 5, nil)

	expectNoError(t, err)
	expectLen(t, got.Draft.RPCs, maxSuggestedRPCs)
}

func TestSuggestNetwork_NotFoundReturnsEmptyDraft(t *testing.T) {
	service := suggestService(t, MetadataSource{Name: "relay", Source: fakeMetadata{}})

	got, err := service.SuggestNetwork(context.Background(), 424242, nil)

	expectNoError(t, err)
	expectFalse(t, got.Found)
	expectEmpty(t, got.Draft.Name)
	expectEmpty(t, got.Draft.NativeSymbol)
	expectEqual(t, "evm", got.Draft.VMType)
	expectEqual(t, 424242, got.Draft.ChainID)
	expectEmpty(t, got.Draft.RPCs)
}

func TestSuggestNetwork_FailingSourceIsTolerated(t *testing.T) {
	failing := MetadataSource{Name: "relay", Source: fakeMetadata{err: errors.New("boom")}}
	working := MetadataSource{Name: "chainlist", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Sepolia", NativeSymbol: "ETH", NativeDecimals: 18,
	}}}
	service := suggestService(t, failing, working)

	got, err := service.SuggestNetwork(context.Background(), 11155111, nil)

	expectNoError(t, err)
	expectTrue(t, got.Found)
	expectEqual(t, "Sepolia", got.Draft.Name)
	expectEqual(t, "https://sepolia.etherscan.io/", got.Draft.Explorer)
	expectNotEmpty(t, got.Warnings)
	expectEqual(t, WarningSourceFailed, got.Warnings[0].Kind)
	expectContains(t, got.Warnings[0].Detail, "relay")
}

func TestSuggestNetwork_ChainIDMismatchSkipsUserRPC(t *testing.T) {
	wrong := chainServer(t, 1)
	good := chainServer(t, 999)
	service := suggestService(t, MetadataSource{Name: "relay", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "HyperEVM", NativeSymbol: "HYPE", NativeDecimals: 18,
	}}})

	got, err := service.SuggestNetwork(context.Background(), 999, []string{wrong.URL, good.URL})

	expectNoError(t, err)
	expectEqual(t, []string{good.URL}, got.Draft.RPCs)
	expectEqual(t, WarningRPCSkipped, got.Warnings[0].Kind)
	expectEqual(t, 1, got.Warnings[0].Index)
}

func TestSuggestNetwork_RejectsNonPositiveChainID(t *testing.T) {
	_, err := suggestService(t).SuggestNetwork(context.Background(), 0, nil)
	expectError(t, err)
}

func TestAddNetwork_HonorsDraftExplorer(t *testing.T) {
	service := liveService(t)
	good := chainServer(t, 999)

	added, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name: "HyperEVM", ChainID: 999, VMType: "evm", NativeSymbol: "HYPE", NativeDecimals: 18,
		RPCs: []string{good.URL}, Explorer: "https://hyperevmscan.io",
	})

	expectNoError(t, err)
	expectFalse(t, hasWarning(added.Warnings, WarningExplorerAbsent))
}

func TestAddNetwork_RejectsInvalidExplorer(t *testing.T) {
	service := liveService(t)
	_, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name: "HyperEVM", ChainID: 999, VMType: "evm", NativeSymbol: "HYPE", NativeDecimals: 18, Explorer: "ftp://x",
	})
	expectError(t, err)
}

func TestSuggestNetwork_DisagreeingSourceDoesNotLeakIdentity(t *testing.T) {
	relaySource := MetadataSource{Name: "relay", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "HyperEVM", VMType: "evm", NativeSymbol: "HYPE", NativeDecimals: 18,
	}}}
	listSource := MetadataSource{Name: "chainlist", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Wanchain Testnet", NativeSymbol: "WAN", NativeDecimals: 18, Testnet: true, Explorer: "https://testnet.wanscan.org/",
	}}}
	service := suggestService(t, relaySource, listSource)

	got, err := service.SuggestNetwork(context.Background(), 999, nil)

	expectNoError(t, err)
	expectEqual(t, "HyperEVM", got.Draft.Name)
	expectEqual(t, "HYPE", got.Draft.NativeSymbol)
	expectEqual(t, "", got.Draft.Explorer)
	expectFalse(t, got.Testnet)
	expectEqual(t, []string{"relay"}, got.Sources)
	expectTrue(t, hasWarning(got.Warnings, WarningExplorerAbsent))
}

func TestSuggestNetwork_AgreeingSourceFillsExplorerAndRPCs(t *testing.T) {
	good := chainServer(t, 5)
	relaySource := MetadataSource{Name: "relay", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Goerli", NativeSymbol: "eth", NativeDecimals: 18,
	}}}
	listSource := MetadataSource{Name: "chainlist", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "goerli", NativeSymbol: "ETH", NativeDecimals: 18, Explorer: "https://goerli.example.org", RPCs: []string{good.URL},
	}}}
	service := suggestService(t, relaySource, listSource)

	got, err := service.SuggestNetwork(context.Background(), 5, nil)

	expectNoError(t, err)
	expectEqual(t, "https://goerli.example.org/", got.Draft.Explorer)
	expectEqual(t, []string{good.URL}, got.Draft.RPCs)
	expectEqual(t, []string{"relay", "chainlist"}, got.Sources)
}

func TestSuggestNetwork_SanitizesRemoteStrings(t *testing.T) {
	source := MetadataSource{Name: "relay", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "\x1b[31mEvil\u009b  Chain\n" + strings.Repeat("x", 200), NativeSymbol: "A\x1bB" + strings.Repeat("Z", 50), NativeDecimals: 18,
	}}}
	service := suggestService(t, source)

	got, err := service.SuggestNetwork(context.Background(), 7, nil)

	expectNoError(t, err)
	expectFalse(t, strings.ContainsAny(got.Draft.Name, "\x1b\u009b\n"))
	expectTrue(t, strings.HasPrefix(got.Draft.Name, "[31mEvil Chain"))
	expectEqual(t, maxNameRunes, len([]rune(got.Draft.Name)))
	expectEqual(t, maxSymbolRunes, len([]rune(got.Draft.NativeSymbol)))
}

func TestSuggestNetwork_DropsUnsafeSuggestedRPCs(t *testing.T) {
	good := chainServer(t, 5)
	source := MetadataSource{Name: "relay", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Goerli", NativeSymbol: "ETH", NativeDecimals: 18,
		RPCs: []string{"file:///etc/passwd", "https://user:pass@rpc.example.org", "ws://rpc.example.org", good.URL},
	}}}
	service := suggestService(t, source)

	got, err := service.SuggestNetwork(context.Background(), 5, nil)

	expectNoError(t, err)
	expectEqual(t, []string{good.URL}, got.Draft.RPCs)
	expectFalse(t, hasWarning(got.Warnings, WarningRPCSkipped))
}

func TestSuggestNetwork_UnmappedVMTypeIsNotRelabelled(t *testing.T) {
	relaySource := MetadataSource{Name: "relay", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Odd", VMType: "hypevm", NativeSymbol: "ODD", NativeDecimals: 18,
	}}}
	listSource := MetadataSource{Name: "chainlist", Source: fakeMetadata{found: true, meta: ports.ChainMetadata{
		Name: "Odd", VMType: "evm", NativeSymbol: "ODD", NativeDecimals: 18,
	}}}
	service := suggestService(t, relaySource, listSource)

	got, err := service.SuggestNetwork(context.Background(), 1337, nil)

	expectNoError(t, err)
	expectEqual(t, "", got.Draft.VMType)
}
