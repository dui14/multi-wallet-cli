package configsvc

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"multi-wallet-cli/domain/errcodes"
	"multi-wallet-cli/infra/config"
	"multi-wallet-cli/infra/rpc"
)

// NetworkValidator verifies RPC reachability and resolves a VM's native network
// identity so duplicate networks can be detected before they are persisted.
// Each VM type supplies its own implementation; VM types without a registered
// validator are saved without live checks and that limitation is surfaced to the
// user.
type NetworkValidator interface {
	// ValidateRPCs probes every http(s) endpoint. Unreachable endpoints are
	// skipped and reported in the result; reachable endpoints must agree on one
	// identity matching the draft when the draft declares one. It fails when
	// endpoints were probeable but none was reachable. The identity is empty
	// when no endpoint can be probed live (for example all websocket URLs).
	ValidateRPCs(ctx context.Context, draft NetworkDraft, rpcs []string) (ValidationResult, error)
	// Identity reads the native network identity reported by a single endpoint.
	Identity(ctx context.Context, rpcURL string) (string, error)
	// StoredIdentity returns the identity already recorded for a network when the
	// VM type persists a reliable one. The second result is false when the
	// identity must be read live from the network RPC.
	StoredIdentity(network config.Network) (string, bool)
}

// SkippedRPC records an endpoint dropped during validation. Index is the
// 1-based position in the submitted list and Reason is already masked.
type SkippedRPC struct {
	Index  int
	Reason string
}

// ValidationResult is the outcome of probing a draft's endpoints.
type ValidationResult struct {
	Identity string
	Kept     []string
	Skipped  []SkippedRPC
}

// ValidatorRegistry resolves the NetworkValidator for a VM type.
type ValidatorRegistry interface {
	Validator(vmType string) (NetworkValidator, bool)
}

// DefaultValidators builds the registry of VM validators known to the tool.
func DefaultValidators() ValidatorRegistry {
	return vmRegistry{prober: rpc.NewProber(nil)}
}

type vmRegistry struct{ prober *rpc.Prober }

func (r vmRegistry) Validator(vmType string) (NetworkValidator, bool) {
	switch vmType {
	case "evm":
		return evmValidator{prober: r.prober}, true
	case "svm":
		return svmValidator{prober: r.prober}, true
	default:
		return nil, false
	}
}

func isLiveProbe(endpoint string) bool {
	lower := strings.ToLower(endpoint)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

type evmValidator struct{ prober *rpc.Prober }

func (evmValidator) StoredIdentity(network config.Network) (string, bool) {
	if network.ChainID == 0 {
		return "", false
	}
	return strconv.FormatInt(network.ChainID, 10), true
}

func (v evmValidator) Identity(ctx context.Context, rpcURL string) (string, error) {
	chainID, err := v.prober.EVMChainID(ctx, rpcURL)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(chainID, 10), nil
}

func (v evmValidator) ValidateRPCs(ctx context.Context, draft NetworkDraft, rpcs []string) (ValidationResult, error) {
	return validateEndpoints(rpcs, func(endpoint string) (string, error) {
		chainID, err := v.prober.EVMChainID(ctx, endpoint)
		if err != nil {
			return "", err
		}
		if draft.ChainID != 0 && chainID != draft.ChainID {
			return "", identityMismatch{fmt.Errorf("reports chain id %d but the network declares %d", chainID, draft.ChainID)}
		}
		return strconv.FormatInt(chainID, 10), nil
	})
}

type svmValidator struct{ prober *rpc.Prober }

func (svmValidator) StoredIdentity(config.Network) (string, bool) {
	return "", false
}

func (v svmValidator) Identity(ctx context.Context, rpcURL string) (string, error) {
	return v.prober.SolanaGenesisHash(ctx, rpcURL)
}

func (v svmValidator) ValidateRPCs(ctx context.Context, _ NetworkDraft, rpcs []string) (ValidationResult, error) {
	return validateEndpoints(rpcs, func(endpoint string) (string, error) {
		return v.prober.SolanaGenesisHash(ctx, endpoint)
	})
}

type identityMismatch struct{ error }

func validateEndpoints(rpcs []string, identify func(string) (string, error)) (ValidationResult, error) {
	result := ValidationResult{Kept: make([]string, 0, len(rpcs))}
	probed := 0
	for index, endpoint := range rpcs {
		if !isLiveProbe(endpoint) {
			result.Kept = append(result.Kept, endpoint)
			continue
		}
		probed++
		resolved, err := identify(endpoint)
		if err != nil {
			var mismatch identityMismatch
			if errors.As(err, &mismatch) {
				return ValidationResult{}, fmt.Errorf("rpc %d %w", index+1, mismatch.error)
			}
			result.Skipped = append(result.Skipped, SkippedRPC{Index: index + 1, Reason: err.Error()})
			continue
		}
		if result.Identity == "" {
			result.Identity = resolved
		} else if result.Identity != resolved {
			return ValidationResult{}, fmt.Errorf("rpc %d reports network identity %s but an earlier rpc reported %s", index+1, resolved, result.Identity)
		}
		result.Kept = append(result.Kept, endpoint)
	}
	if probed > 0 && probed == len(result.Skipped) {
		return ValidationResult{}, fmt.Errorf("no reachable rpc among %d probed endpoints: %s", probed, result.Skipped[0].Reason)
	}
	return result, nil
}

// validateNetwork runs the VM validator for the draft and rejects duplicate
// identities before the network is written. It returns the resolved native
// identity (for EVM the chain id reported by eth_chainId) so the caller can
// derive the block explorer. VM types without a validator are accepted without
// live checks and report an empty identity.
func (s *Service) validateNetwork(ctx context.Context, networks map[string]config.Network, slug, vmType string, draft NetworkDraft, network config.Network, rpcs []string) (ValidationResult, error) {
	passthrough := ValidationResult{Kept: rpcs}
	if s.validators == nil {
		return passthrough, nil
	}
	validator, ok := s.validators.Validator(vmType)
	if !ok {
		return passthrough, nil
	}
	result, err := validator.ValidateRPCs(ctx, draft, rpcs)
	if err != nil {
		return ValidationResult{}, fmt.Errorf("%w: %s", errcodes.ErrInvalidInput, err)
	}
	identity := result.Identity
	if identity == "" {
		if declared, ok := validator.StoredIdentity(network); ok {
			identity = declared
		}
	}
	result.Identity = identity
	if identity == "" {
		return result, nil
	}
	for otherSlug, other := range networks {
		if otherSlug == slug || !strings.EqualFold(other.VMType, vmType) {
			continue
		}
		otherIdentity, ok := validator.StoredIdentity(other)
		if !ok {
			endpoint := other.PrimaryRPC()
			if endpoint == "" {
				continue
			}
			otherIdentity, err = validator.Identity(ctx, endpoint)
			if err != nil {
				continue
			}
		}
		if otherIdentity != "" && otherIdentity == identity {
			return ValidationResult{}, fmt.Errorf("%w: network identity already registered as %q", errcodes.ErrInvalidInput, otherSlug)
		}
	}
	return result, nil
}
