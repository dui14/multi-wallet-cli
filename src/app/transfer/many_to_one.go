package transfer

import (
	"context"
	"fmt"
	"math/big"

	"multi-wallet-cli/domain/amount"
	"multi-wallet-cli/domain/wallet"
)

func (s *Service) PlanManyToOne(ctx context.Context, req Request, signer KeySigner) (Plan, error) {
	flow := s.NewFlow(req.Chain)
	flow.signer = signer
	if err := flow.prepareEVM(req.From); err != nil {
		return Plan{}, err
	}
	return flow.buildManyToOne(ctx, req)
}

func (f *Flow) buildManyToOne(ctx context.Context, req Request) (Plan, error) {
	if err := f.requireRecipientEVM(req.To); err != nil {
		return Plan{}, err
	}
	recipient := normalizeEVMAddress(req.To)
	if len(req.Froms) == 0 {
		return Plan{}, fmt.Errorf("select at least one source wallet")
	}
	plan := f.emptyPlan(req)
	for _, item := range req.Tokens {
		phase := f.newPhase(item)
		for _, source := range req.Froms {
			line, skipReason, err := f.manyToOneLine(ctx, source, recipient, item)
			if err != nil {
				return Plan{}, err
			}
			if skipReason != "" {
				plan.Skipped = append(plan.Skipped, SkipRow{Wallet: source.Label, Token: item.Symbol, Reason: skipReason})
				continue
			}
			line.Nonce = uint64(len(plan.Lines))
			plan.Lines = append(plan.Lines, line)
			plan.Gas.Add(plan.Gas, line.Fee)
			phase.Sent++
		}
		plan.Phases = append(plan.Phases, phase)
	}
	if len(plan.Lines) == 0 {
		return Plan{}, fmt.Errorf("no wallets have transferable balance")
	}
	if err := f.finalizePlan(ctx, plan); err != nil {
		return Plan{}, err
	}
	return *plan, nil
}

const (
	skipZeroBalance         = "zero balance"
	skipInsufficientBalance = "insufficient balance"
	skipNoAmount            = "no amount set"
	skipShareRoundsToZero   = "share rounds to zero"
)

func sourceFixedAmount(item TokenLine, address string) (*big.Int, string) {
	if item.PerSource == nil && item.PerSourceMax == nil {
		return item.Amount, ""
	}
	key := normalizeEVMAddress(address)
	if value, ok := item.PerSource[key]; ok && value != nil {
		return value, ""
	}
	if item.PerSourceMax[key] {
		return nil, ""
	}
	return nil, skipNoAmount
}

func (f *Flow) manyToOneLine(ctx context.Context, source wallet.PublicWallet, recipient string, item TokenLine) (LinePlan, string, error) {
	resolved, err := f.loadMeta(ctx, item)
	if err != nil {
		return LinePlan{}, "", err
	}
	balance, err := f.balanceOf(ctx, source.Address, resolved)
	if err != nil {
		return LinePlan{}, "", err
	}
	if balance.Sign() == 0 {
		return LinePlan{}, skipZeroBalance, nil
	}
	sendAmount := new(big.Int).Set(balance)
	fixed, skipReason := sourceFixedAmount(item, source.Address)
	if skipReason != "" {
		return LinePlan{}, skipReason, nil
	}
	switch {
	case fixed != nil:
		if fixed.Sign() <= 0 {
			return LinePlan{}, "", fmt.Errorf("%s: amount must be greater than zero", item.Symbol)
		}
		if amount.ValidateOne(resolved.Native, fixed, balance) != nil {
			return LinePlan{}, skipInsufficientBalance, nil
		}
		sendAmount = new(big.Int).Set(fixed)
		if resolved.Native {
			resolved.Max = false
			resolved.Amount = new(big.Int).Set(fixed)
		}
	case resolved.Native:
		resolved.Max = true
		resolved.Keep = item.Keep
		sendAmount = big.NewInt(0)
	case item.Keep != nil && item.Keep.Sign() > 0:
		if item.Keep.Cmp(balance) >= 0 {
			return LinePlan{}, "", fmt.Errorf("%s: amount must be less than the balance", item.Symbol)
		}
		sendAmount = new(big.Int).Sub(balance, item.Keep)
	}
	if !resolved.Native && sendAmount.Sign() <= 0 {
		return LinePlan{}, skipZeroBalance, nil
	}
	line := f.transferLine(source, recipient, resolved, sendAmount)
	line.Kind = KindTransfer
	line.Fee = big.NewInt(0)
	return line, "", nil
}
