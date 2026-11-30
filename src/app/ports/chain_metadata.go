package ports

import "context"

type ChainMetadata struct {
	ChainID        int64
	Name           string
	VMType         string
	NativeSymbol   string
	NativeDecimals uint8
	Explorer       string
	RPCs           []string
	Testnet        bool
	Source         string
}

type ChainMetadataSource interface {
	LookupChain(ctx context.Context, chainID int64) (ChainMetadata, bool, error)
}
