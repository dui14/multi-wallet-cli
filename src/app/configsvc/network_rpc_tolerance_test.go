package configsvc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"multi-wallet-cli/domain/errcodes"
	"multi-wallet-cli/infra/config"
)

func chainServer(t *testing.T, chainID int64) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":"0x%s"}`, strconv.FormatInt(chainID, 16))
	}))
	t.Cleanup(server.Close)
	return server
}

func forbiddenServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(server.Close)
	return server
}

func statusServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server
}

func liveService(t *testing.T) *Service {
	t.Helper()
	service := newTestService(t)
	service.validators = DefaultValidators()
	return service
}

func hasWarning(warnings []Warning, kind WarningKind) bool {
	for _, warning := range warnings {
		if warning.Kind == kind {
			return true
		}
	}
	return false
}

func TestAddNetwork_SkipsForbiddenRPCAndKeepsGoodOnes(t *testing.T) {
	service := liveService(t)
	good1 := chainServer(t, 999)
	good2 := chainServer(t, 999)
	bad := forbiddenServer(t)
	added, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "HyperVM",
		ChainID:        999,
		VMType:         "evm",
		NativeSymbol:   "HYPE",
		NativeDecimals: 18,
		RPCs:           []string{good1.URL, good2.URL, bad.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasWarning(added.Warnings, WarningRPCSkipped) {
		t.Fatalf("expected skipped rpc warning, got %#v", added.Warnings)
	}
	for _, warning := range added.Warnings {
		if warning.Kind == WarningRPCSkipped && warning.Index != 3 {
			t.Fatalf("skipped index = %d, want 3", warning.Index)
		}
	}
	networks, err := config.LoadNetworks(service.baseDir)
	if err != nil {
		t.Fatal(err)
	}
	got := networks["hypervm"].SeedRPCs
	if len(got) != 2 || got[0] != good1.URL || got[1] != good2.URL {
		t.Fatalf("persisted rpcs = %v, want [%s %s]", got, good1.URL, good2.URL)
	}
}

func TestAddNetwork_AllRPCsFailing(t *testing.T) {
	service := liveService(t)
	_, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Dead Chain",
		ChainID:        999,
		VMType:         "evm",
		NativeSymbol:   "DED",
		NativeDecimals: 18,
		RPCs:           []string{forbiddenServer(t).URL, forbiddenServer(t).URL},
	})
	if !errors.Is(err, errcodes.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	networks, loadErr := config.LoadNetworks(service.baseDir)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if _, exists := networks["dead-chain"]; exists {
		t.Fatal("network must not be saved when no rpc is reachable")
	}
}

func TestAddNetwork_ChainIDMismatchOnReachableRPC(t *testing.T) {
	service := liveService(t)
	_, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Mismatch",
		ChainID:        999,
		VMType:         "evm",
		NativeSymbol:   "MIS",
		NativeDecimals: 18,
		RPCs:           []string{chainServer(t, 999).URL, chainServer(t, 1234).URL},
	})
	if !errors.Is(err, errcodes.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for chain id mismatch, got %v", err)
	}
}

func TestAddNetwork_UnknownExplorerSavesWithWarning(t *testing.T) {
	service := liveService(t)
	added, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Unlisted",
		ChainID:        987654,
		VMType:         "evm",
		NativeSymbol:   "UNL",
		NativeDecimals: 18,
		RPCs:           []string{chainServer(t, 987654).URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasWarning(added.Warnings, WarningExplorerAbsent) {
		t.Fatalf("expected explorer warning, got %#v", added.Warnings)
	}
	networks, err := config.LoadNetworks(service.baseDir)
	if err != nil {
		t.Fatal(err)
	}
	if networks["unlisted"].Explorer != "" {
		t.Fatalf("explorer = %q, want empty", networks["unlisted"].Explorer)
	}
}

func TestAddNetwork_SkippedWarningDoesNotLeakURLPath(t *testing.T) {
	service := liveService(t)
	bad := forbiddenServer(t)
	added, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Secret Path",
		ChainID:        999,
		VMType:         "evm",
		NativeSymbol:   "SEC",
		NativeDecimals: 18,
		RPCs:           []string{chainServer(t, 999).URL, bad.URL + "/KEY123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, warning := range added.Warnings {
		if warning.Kind != WarningRPCSkipped {
			continue
		}
		found = true
		if strings.Contains(warning.Detail, "KEY123") {
			t.Fatalf("warning leaks url path: %q", warning.Detail)
		}
	}
	if !found {
		t.Fatal("expected skipped warning")
	}
}

func TestAddNetwork_UndeclaredChainIDWithDisagreeingRPCsFails(t *testing.T) {
	service := liveService(t)
	_, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Disagree",
		VMType:         "evm",
		NativeSymbol:   "DIS",
		NativeDecimals: 18,
		RPCs:           []string{chainServer(t, 999).URL, chainServer(t, 1234).URL},
	})
	if !errors.Is(err, errcodes.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestAddNetwork_DuplicateIdentityRejectedWithSkippedRPC(t *testing.T) {
	service := liveService(t)
	_, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Ethereum Clone",
		ChainID:        1,
		VMType:         "evm",
		NativeSymbol:   "ETH",
		NativeDecimals: 18,
		RPCs:           []string{forbiddenServer(t).URL, chainServer(t, 1).URL},
	})
	if !errors.Is(err, errcodes.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for duplicate identity, got %v", err)
	}
}

func TestAddNetwork_RateLimitedRPCIsSkipped(t *testing.T) {
	service := liveService(t)
	good := chainServer(t, 999)
	added, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Throttled",
		ChainID:        999,
		VMType:         "evm",
		NativeSymbol:   "THR",
		NativeDecimals: 18,
		RPCs:           []string{statusServer(t, http.StatusTooManyRequests).URL, good.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasWarning(added.Warnings, WarningRPCSkipped) {
		t.Fatalf("expected skipped warning, got %#v", added.Warnings)
	}
	networks, err := config.LoadNetworks(service.baseDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := networks["throttled"].SeedRPCs; len(got) != 1 || got[0] != good.URL {
		t.Fatalf("persisted rpcs = %v, want [%s]", got, good.URL)
	}
}

func TestAddNetwork_WebsocketOnlyKeepsAllWithoutProbing(t *testing.T) {
	service := liveService(t)
	rpcs := []string{"wss://ws-one.example", "wss://ws-two.example"}
	added, err := service.AddNetwork(context.Background(), NetworkDraft{
		Name:           "Sockets",
		ChainID:        987655,
		VMType:         "evm",
		NativeSymbol:   "SOC",
		NativeDecimals: 18,
		RPCs:           rpcs,
	})
	if err != nil {
		t.Fatal(err)
	}
	if hasWarning(added.Warnings, WarningRPCSkipped) {
		t.Fatalf("unexpected skipped warning: %#v", added.Warnings)
	}
	networks, err := config.LoadNetworks(service.baseDir)
	if err != nil {
		t.Fatal(err)
	}
	got := networks["sockets"].SeedRPCs
	if len(got) != 2 || got[0] != rpcs[0] || got[1] != rpcs[1] {
		t.Fatalf("persisted rpcs = %v, want %v", got, rpcs)
	}
}
