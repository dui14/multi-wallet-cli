package transfer

import (
	"context"
	"fmt"
	"math/big"
)

func (s *Service) PlanOneToOne(ctx context.Context, req Request, signer KeySigner) (Plan, error) {
	flow := s.NewFlow(req.Chain)
	flow.signer = signer
	if err := flow.prepareEVM(req.From); err != nil {
		return Plan{}, err
	}
	return flow.buildOneToOne(ctx, req)
}

func (f *Flow) buildOneToOne(ctx context.Context, req Request) (Plan, error) {
	plan, err := f.collectOneToOne(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	if err := f.finalizePlan(ctx, plan); err != nil {
		return Plan{}, err
	}
	return *plan, nil
}

func (f *Flow) collectOneToOne(ctx context.Context, req Request) (*Plan, error) {
	if err := f.requireRecipientEVM(req.To); err != nil {
		return nil, err
	}
	recipient := normalizeEVMAddress(req.To)
	plan := f.emptyPlan(req)
	appendLine := f.lineAppender(plan)
	tokenCount := len(req.Tokens)
	for index, item := range req.Tokens {
		if item.Native && item.Max && index != tokenCount-1 {
			return nil, fmt.Errorf("native max must be the last token in the queue")
		}
		phase := f.newPhase(item)
		resolved, err := f.loadMeta(ctx, item)
		if err != nil {
			return nil, err
		}
		balance, err := f.balanceOf(ctx, req.From.Address, resolved)
		if err != nil {
			return nil, err
		}
		if item.SkipZero || balance.Sign() == 0 {
			plan.Skipped = append(plan.Skipped, SkipRow{Wallet: req.From.Label, Token: resolved.Symbol, Reason: skipZeroBalance})
			continue
		}
		var amount *big.Int
		if item.Native && item.Max {
			resolved.Max = true
			amount = big.NewInt(0)
		} else {
			amount, err = f.resolveAmount(resolved, balance)
			if err != nil {
				return nil, err
			}
		}
		resolved.Amount = amount
		transfer := f.transferLine(req.From, recipient, resolved, amount)
		transfer.Fee = big.NewInt(0)
		appendLine(transfer)
		phase.Token = resolved
		if resolved.Custom || resolved.Unverified {
			phase.FeeOnTransfer = true
		}
		plan.Phases = append(plan.Phases, phase)
	}
	if len(plan.Lines) == 0 {
		return nil, fmt.Errorf("no tokens have transferable balance")
	}
	return plan, nil
}
