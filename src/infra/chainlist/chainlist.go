package chainlist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"multi-wallet-cli/app/ports"
)

const (
	defaultURL     = "https://chainid.network/chains.json"
	urlEnv         = "CHAINLIST_URL"
	requestTimeout = 20 * time.Second
	maxBodyBytes   = 16 << 20
	sourceName     = "chainlist"
	templateMarker = "${"
	testnetMarker  = "testnet"
	maxDecimals    = 255
)

type entry struct {
	Name           string   `json:"name"`
	ChainID        int64    `json:"chainId"`
	RPC            []string `json:"rpc"`
	NativeCurrency struct {
		Symbol   string `json:"symbol"`
		Decimals int    `json:"decimals"`
	} `json:"nativeCurrency"`
	Explorers []struct {
		URL string `json:"url"`
	} `json:"explorers"`
	Title string `json:"title"`
	Chain string `json:"chain"`
}

type Source struct {
	url    string
	client *http.Client
	mu     sync.Mutex
	index  map[int64]entry
}

func New(rawURL string) *Source {
	endpoint := strings.TrimSpace(rawURL)
	if endpoint == "" {
		endpoint = strings.TrimSpace(os.Getenv(urlEnv))
	}
	if endpoint == "" {
		endpoint = defaultURL
	}
	return &Source{url: endpoint, client: &http.Client{Timeout: requestTimeout}}
}

func (s *Source) LookupChain(ctx context.Context, chainID int64) (ports.ChainMetadata, bool, error) {
	index, err := s.load(ctx)
	if err != nil {
		return ports.ChainMetadata{}, false, err
	}
	item, ok := index[chainID]
	if !ok {
		return ports.ChainMetadata{}, false, nil
	}
	return toMetadata(item), true, nil
}

func (s *Source) load(ctx context.Context) (map[int64]entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index != nil {
		return s.index, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return nil, fmt.Errorf("build chainlist request: %w", err)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("chainlist request failed: %w", sanitizeError(err))
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("chainlist returned HTTP %d", response.StatusCode)
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read chainlist response: %w", sanitizeError(err))
	}
	if len(payload) > maxBodyBytes {
		return nil, fmt.Errorf("chainlist response exceeds %d bytes", maxBodyBytes)
	}
	var list []entry
	if err := json.Unmarshal(payload, &list); err != nil {
		return nil, fmt.Errorf("decode chainlist response: %w", err)
	}
	index := make(map[int64]entry, len(list))
	for _, item := range list {
		if _, exists := index[item.ChainID]; !exists {
			index[item.ChainID] = item
		}
	}
	s.index = index
	return index, nil
}

func sanitizeError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

func toMetadata(item entry) ports.ChainMetadata {
	meta := ports.ChainMetadata{
		ChainID: item.ChainID,
		Name:    strings.TrimSpace(item.Name),
		VMType:  "evm",
		RPCs:    plainRPCs(item.RPC),
		Testnet: strings.Contains(strings.ToLower(item.Name), testnetMarker) || strings.Contains(strings.ToLower(item.Title), testnetMarker),
		Source:  sourceName,
	}
	if symbol := strings.TrimSpace(item.NativeCurrency.Symbol); symbol != "" {
		meta.NativeSymbol = symbol
		if item.NativeCurrency.Decimals > 0 && item.NativeCurrency.Decimals <= maxDecimals {
			meta.NativeDecimals = uint8(item.NativeCurrency.Decimals)
		}
	}
	if len(item.Explorers) > 0 {
		meta.Explorer = normalizeExplorer(item.Explorers[0].URL)
	}
	return meta
}

func plainRPCs(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, endpoint := range raw {
		trimmed := strings.TrimSpace(endpoint)
		if trimmed == "" || strings.Contains(trimmed, templateMarker) {
			continue
		}
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func normalizeExplorer(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	return strings.TrimRight(trimmed, "/") + "/"
}
