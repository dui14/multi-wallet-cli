package relay

import (
	"context"
	"strings"
	"sync"

	"multi-wallet-cli/app/ports"
)

const (
	metadataSourceName = "relay"
	maxNativeDecimals  = 255
)

var vmTypeAliases = map[string]string{
	"evm":   "evm",
	"svm":   "svm",
	"tvm":   "tvm",
	"suivm": "move",
	"move":  "move",
}

type MetadataSource struct {
	client *Client
	mu     sync.Mutex
	chains map[int64]Chain
}

func NewMetadataSource(client *Client) *MetadataSource {
	return &MetadataSource{client: client}
}

func (s *MetadataSource) LookupChain(ctx context.Context, chainID int64) (ports.ChainMetadata, bool, error) {
	index, err := s.load(ctx)
	if err != nil {
		return ports.ChainMetadata{}, false, err
	}
	chain, ok := index[chainID]
	if !ok {
		return ports.ChainMetadata{}, false, nil
	}
	return toMetadata(chain), true, nil
}

func (s *MetadataSource) load(ctx context.Context) (map[int64]Chain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chains != nil {
		return s.chains, nil
	}
	list, err := s.client.Chains(ctx)
	if err != nil {
		return nil, err
	}
	index := make(map[int64]Chain, len(list))
	for _, chain := range list {
		index[chain.ID] = chain
	}
	s.chains = index
	return index, nil
}

func toMetadata(chain Chain) ports.ChainMetadata {
	name := strings.TrimSpace(chain.DisplayName)
	if name == "" {
		name = strings.TrimSpace(chain.Name)
	}
	meta := ports.ChainMetadata{
		ChainID:  chain.ID,
		Name:     name,
		VMType:   mapVMType(chain.VMType),
		Explorer: strings.TrimSpace(chain.ExplorerURL),
		Source:   metadataSourceName,
	}
	if symbol := strings.TrimSpace(chain.Currency.Symbol); symbol != "" {
		meta.NativeSymbol = symbol
		if chain.Currency.Decimals > 0 && chain.Currency.Decimals <= maxNativeDecimals {
			meta.NativeDecimals = uint8(chain.Currency.Decimals)
		}
	}
	if rpc := strings.TrimSpace(chain.HTTPRPCURL); rpc != "" {
		meta.RPCs = []string{rpc}
	}
	return meta
}

func mapVMType(raw string) string {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if mapped, ok := vmTypeAliases[normalized]; ok {
		return mapped
	}
	return normalized
}
