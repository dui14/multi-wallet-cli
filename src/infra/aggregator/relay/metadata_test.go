package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func metadataClient(t *testing.T, hits *int32) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"chains": []map[string]any{
			{
				"id": 999, "name": "hyperevm", "displayName": "HyperEVM", "vmType": "evm",
				"httpRpcUrl": "https://rpc.hyperliquid.xyz/evm", "explorerUrl": "https://hyperevmscan.io",
				"currency": map[string]any{"symbol": "HYPE", "decimals": 18},
			},
			{"id": 792703809, "name": "solana", "displayName": "Solana", "vmType": "svm", "currency": map[string]any{"symbol": "SOL", "decimals": 9}},
			{"id": 1, "name": "ethereum", "vmType": "hypevm"},
		}})
	}))
	t.Cleanup(server.Close)
	client := NewClient(t.TempDir())
	client.SetBaseURL(server.URL)
	return client
}

func TestMetadataSourceMapsChain(t *testing.T) {
	var hits int32
	source := NewMetadataSource(metadataClient(t, &hits))

	meta, ok, err := source.LookupChain(context.Background(), 999)

	expectNoError(t, err)
	expectTrue(t, ok)
	expectEqual(t, "HyperEVM", meta.Name)
	expectEqual(t, "evm", meta.VMType)
	expectEqual(t, "HYPE", meta.NativeSymbol)
	expectEqual(t, uint8(18), meta.NativeDecimals)
	expectEqual(t, "https://hyperevmscan.io", meta.Explorer)
	expectEqual(t, []string{"https://rpc.hyperliquid.xyz/evm"}, meta.RPCs)
	expectEqual(t, "relay", meta.Source)
}

func TestMetadataSourceMapsSolanaAndUnknownVM(t *testing.T) {
	var hits int32
	source := NewMetadataSource(metadataClient(t, &hits))

	sol, ok, err := source.LookupChain(context.Background(), 792703809)
	expectNoError(t, err)
	expectTrue(t, ok)
	other, _, _ := source.LookupChain(context.Background(), 1)

	expectEqual(t, "svm", sol.VMType)
	expectEqual(t, uint8(9), sol.NativeDecimals)
	expectEqual(t, "ethereum", other.Name)
	expectEqual(t, "hypevm", other.VMType)
}

func TestMetadataSourceCachesAndReportsMissing(t *testing.T) {
	var hits int32
	source := NewMetadataSource(metadataClient(t, &hits))

	_, found, err := source.LookupChain(context.Background(), 424242)
	_, _, _ = source.LookupChain(context.Background(), 999)

	expectNoError(t, err)
	expectFalse(t, found)
	expectEqual(t, 1, atomic.LoadInt32(&hits))
}

func TestMetadataSourceFailureIsNotCached(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"chains":[{"id":1,"name":"ethereum"}]}`))
	}))
	t.Cleanup(server.Close)
	client := NewClient(t.TempDir())
	client.SetBaseURL(server.URL)
	source := NewMetadataSource(client)

	_, _, err := source.LookupChain(context.Background(), 1)
	_, found, retryErr := source.LookupChain(context.Background(), 1)

	expectError(t, err)
	expectNoError(t, retryErr)
	expectTrue(t, found)
}
