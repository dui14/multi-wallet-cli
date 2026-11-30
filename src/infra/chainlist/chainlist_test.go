package chainlist

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

const fixture = `[
 {"name":"Ethereum Sepolia","chainId":11155111,
  "rpc":["https://rpc.sepolia.org","https://sepolia.infura.io/v3/${INFURA_API_KEY}","wss://sepolia.drpc.org","https://sepolia.drpc.org"],
  "nativeCurrency":{"name":"Sepolia Ether","symbol":"ETH","decimals":18},
  "explorers":[{"name":"etherscan","url":"https://sepolia.etherscan.io"}]},
 {"name":"Hyperliquid EVM Testnet","chainId":998,"rpc":["https://api.hyperliquid-testnet.xyz/evm"],
  "nativeCurrency":{"name":"HYPE","symbol":"HYPE","decimals":18},"explorers":[]},
 {"name":"Ethereum Mainnet","chainId":1,"rpc":[],"nativeCurrency":{"symbol":"ETH","decimals":18}}
]`

func serve(t *testing.T, body string, hits *int32) *Source {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits != nil {
			atomic.AddInt32(hits, 1)
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return New(server.URL)
}

func TestLookupChainFiltersTemplateAndSocketRPCs(t *testing.T) {
	source := serve(t, fixture, nil)

	meta, ok, err := source.LookupChain(context.Background(), 11155111)

	expectNoError(t, err)
	expectTrue(t, ok)
	expectEqual(t, "Ethereum Sepolia", meta.Name)
	expectEqual(t, "evm", meta.VMType)
	expectEqual(t, "ETH", meta.NativeSymbol)
	expectEqual(t, uint8(18), meta.NativeDecimals)
	expectEqual(t, "https://sepolia.etherscan.io/", meta.Explorer)
	expectEqual(t, []string{"https://rpc.sepolia.org", "https://sepolia.drpc.org"}, meta.RPCs)
	expectEqual(t, "chainlist", meta.Source)
}

func TestLookupChainDetectsTestnet(t *testing.T) {
	source := serve(t, fixture, nil)

	testnet, _, err := source.LookupChain(context.Background(), 998)
	expectNoError(t, err)
	mainnet, _, err := source.LookupChain(context.Background(), 1)
	expectNoError(t, err)

	expectTrue(t, testnet.Testnet)
	expectFalse(t, mainnet.Testnet)
	expectEmpty(t, testnet.Explorer)
}

func TestLookupChainNotFound(t *testing.T) {
	source := serve(t, fixture, nil)

	_, ok, err := source.LookupChain(context.Background(), 424242)

	expectNoError(t, err)
	expectFalse(t, ok)
}

func TestLookupChainCachesList(t *testing.T) {
	var hits int32
	source := serve(t, fixture, &hits)

	_, _, _ = source.LookupChain(context.Background(), 1)
	_, _, _ = source.LookupChain(context.Background(), 998)

	expectEqual(t, 1, atomic.LoadInt32(&hits))
}

func TestLookupChainHTTPErrorIsReported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(server.Close)

	_, _, err := New(server.URL).LookupChain(context.Background(), 1)

	expectError(t, err)
	expectContains(t, err.Error(), "502")
}

func TestNewReadsURLFromEnv(t *testing.T) {
	t.Setenv(urlEnv, "http://example.invalid/list.json")

	expectEqual(t, "http://example.invalid/list.json", New("").url)
}
