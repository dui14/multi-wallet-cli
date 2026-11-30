package configsvc

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"unicode"

	"multi-wallet-cli/app/ports"
	"multi-wallet-cli/domain/errcodes"
	"multi-wallet-cli/infra/logging"
)

const (
	maxSuggestedRPCs       = 3
	maxRPCCandidates       = 8
	defaultSuggestedVMType = "evm"
	defaultNativeDecimals  = 18
	noReachablePrefix      = "no reachable rpc among"
	probeConcurrency       = 4
	maxNameRunes           = 64
	maxSymbolRunes         = 12
	maxExplorerRunes       = 256
)

type MetadataSource struct {
	Name   string
	Source ports.ChainMetadataSource
}

type Option func(*Service)

func WithChainMetadata(sources ...MetadataSource) Option {
	return func(s *Service) {
		s.metadata = append(s.metadata, sources...)
	}
}

type NetworkSuggestion struct {
	Draft    NetworkDraft
	Found    bool
	Testnet  bool
	Sources  []string
	Warnings []Warning
}

func (s *Service) SuggestNetwork(ctx context.Context, chainID int64, rpcs []string) (NetworkSuggestion, error) {
	if err := ctx.Err(); err != nil {
		return NetworkSuggestion{}, err
	}
	if chainID <= 0 {
		return NetworkSuggestion{}, fmt.Errorf("%w: chain id must be a positive number", errcodes.ErrInvalidInput)
	}
	merged, sources, warnings := s.lookupMetadata(ctx, chainID)
	suggestion := NetworkSuggestion{
		Found:    len(sources) > 0,
		Testnet:  merged.Testnet,
		Sources:  sources,
		Warnings: warnings,
	}
	vmType := strings.ToLower(strings.TrimSpace(merged.VMType))
	if vmType == "" {
		vmType = defaultSuggestedVMType
	}
	draftVM := vmType
	if !supportedVMTypes[vmType] {
		draftVM = ""
	}
	decimals := merged.NativeDecimals
	if merged.NativeSymbol != "" && decimals == 0 {
		decimals = defaultNativeDecimals
	}
	draft := NetworkDraft{
		Name:           merged.Name,
		ChainID:        chainID,
		VMType:         draftVM,
		NativeSymbol:   strings.ToUpper(merged.NativeSymbol),
		NativeDecimals: decimals,
	}
	candidates, limit, skipped := suggestionCandidates(rpcs, merged.RPCs)
	kept, rpcSkipped := s.probeSuggestedRPCs(ctx, draft, candidates, limit)
	draft.RPCs = kept
	for _, item := range append(skipped, rpcSkipped...) {
		suggestion.Warnings = append(suggestion.Warnings, Warning{Kind: WarningRPCSkipped, Index: item.Index, Detail: item.Reason})
	}
	draft.Explorer = suggestedExplorer(merged.Explorer, chainID, vmType)
	if draft.Explorer == "" && vmType == "evm" {
		suggestion.Warnings = append(suggestion.Warnings, Warning{Kind: WarningExplorerAbsent})
	}
	suggestion.Draft = draft
	return suggestion, nil
}

func (s *Service) lookupMetadata(ctx context.Context, chainID int64) (ports.ChainMetadata, []string, []Warning) {
	merged := ports.ChainMetadata{ChainID: chainID}
	var names []string
	var warnings []Warning
	primary := false
	for _, source := range s.metadata {
		if source.Source == nil {
			continue
		}
		meta, found, err := source.Source.LookupChain(ctx, chainID)
		if err != nil {
			warnings = append(warnings, Warning{Kind: WarningSourceFailed, Detail: source.Name + ": " + logging.ScrubText(err.Error())})
			continue
		}
		if !found {
			continue
		}
		meta = sanitizeMetadata(meta)
		if !primary {
			primary = true
			merged = meta
			merged.ChainID = chainID
			names = append(names, source.Name)
			continue
		}
		if mergeSecondary(&merged, meta) {
			names = append(names, source.Name)
		}
	}
	return merged, names, warnings
}

func mergeSecondary(into *ports.ChainMetadata, from ports.ChainMetadata) bool {
	into.RPCs = appendUnique(into.RPCs, from.RPCs)
	if !sameIdentity(*into, from) {
		return false
	}
	if into.Explorer == "" {
		into.Explorer = from.Explorer
	}
	if into.VMType == "" {
		into.VMType = from.VMType
	}
	return true
}

func sameIdentity(a, b ports.ChainMetadata) bool {
	return a.NativeSymbol != "" && strings.EqualFold(a.NativeSymbol, b.NativeSymbol) &&
		a.Name != "" && strings.EqualFold(a.Name, b.Name)
}

func appendUnique(base, extra []string) []string {
	seen := make(map[string]bool, len(base))
	for _, item := range base {
		seen[item] = true
	}
	out := append([]string{}, base...)
	for _, item := range extra {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

func sanitizeMetadata(meta ports.ChainMetadata) ports.ChainMetadata {
	meta.Name = sanitizeText(meta.Name, maxNameRunes)
	meta.NativeSymbol = sanitizeText(meta.NativeSymbol, maxSymbolRunes)
	meta.VMType = sanitizeText(meta.VMType, maxSymbolRunes)
	meta.Explorer = strings.Join(strings.Fields(stripControl(meta.Explorer)), "")
	if len([]rune(meta.Explorer)) > maxExplorerRunes {
		meta.Explorer = ""
	}
	return meta
}

func stripControl(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
}

func sanitizeText(text string, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(stripControl(text)), " ")
	runes := []rune(collapsed)
	if len(runes) > maxRunes {
		runes = runes[:maxRunes]
	}
	return strings.TrimSpace(string(runes))
}

func validSuggestedRPC(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func suggestionCandidates(userRPCs, suggested []string) ([]string, int, []SkippedRPC) {
	var skipped []SkippedRPC
	provided := make([]string, 0, len(userRPCs))
	seen := map[string]bool{}
	for index, raw := range userRPCs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Host == "" || !isSupportedRPCScheme(parsed.Scheme) {
			skipped = append(skipped, SkippedRPC{Index: index + 1, Reason: logging.MaskRPCURL(trimmed) + " is not a valid RPC URL"})
			continue
		}
		seen[trimmed] = true
		provided = append(provided, trimmed)
	}
	if len(userRPCs) > 0 {
		return provided, 0, skipped
	}
	valid := make([]string, 0, len(suggested))
	for _, raw := range suggested {
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" && !seen[trimmed] && validSuggestedRPC(trimmed) {
			seen[trimmed] = true
			valid = append(valid, trimmed)
		}
		if len(valid) >= maxRPCCandidates {
			break
		}
	}
	return valid, maxSuggestedRPCs, nil
}

func (s *Service) probeSuggestedRPCs(ctx context.Context, draft NetworkDraft, candidates []string, limit int) ([]string, []SkippedRPC) {
	var validator NetworkValidator
	if s.validators != nil {
		if found, ok := s.validators.Validator(draft.VMType); ok {
			validator = found
		}
	}
	kept := make([]string, 0, len(candidates))
	if validator == nil {
		for _, candidate := range candidates {
			if limit > 0 && len(kept) >= limit {
				break
			}
			kept = append(kept, candidate)
		}
		return kept, nil
	}
	type outcome struct {
		kept []string
		err  error
	}
	outcomes := make([]outcome, len(candidates))
	gate := make(chan struct{}, probeConcurrency)
	var group sync.WaitGroup
	for index, candidate := range candidates {
		group.Add(1)
		gate <- struct{}{}
		go func(index int, candidate string) {
			defer group.Done()
			defer func() { <-gate }()
			result, err := validator.ValidateRPCs(ctx, draft, []string{candidate})
			outcomes[index] = outcome{kept: result.Kept, err: err}
		}(index, candidate)
	}
	group.Wait()
	var skipped []SkippedRPC
	for index, item := range outcomes {
		if limit > 0 && len(kept) >= limit {
			break
		}
		if item.err != nil {
			skipped = append(skipped, SkippedRPC{Index: index + 1, Reason: skipReason(item.err)})
			continue
		}
		kept = append(kept, item.kept...)
	}
	return kept, skipped
}

func suggestedExplorer(fromMetadata string, chainID int64, vmType string) string {
	if explorer := normalizeExplorerURL(fromMetadata); explorer != "" {
		return explorer
	}
	if vmType != "evm" {
		return ""
	}
	return ExplorerForChainID(chainID)
}

func normalizeExplorerURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return strings.TrimRight(trimmed, "/") + "/"
}

func skipReason(err error) string {
	reason := err.Error()
	if strings.HasPrefix(reason, noReachablePrefix) {
		if _, detail, found := strings.Cut(reason, ": "); found {
			reason = detail
		}
	}
	return logging.ScrubText(reason)
}
