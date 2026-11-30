package transfer

import (
	"context"
	"fmt"
	"math/big"
)

func (s *Service) PlanOneToMany(ctx context.Context, req Request, signer KeySigner) (Plan, error) {
	flow := s.NewFlow(req.Chain)
	flow.signer = signer
	if err := flow.prepareEVM(req.From); err != nil {
		return Plan{}, err
	}
	return flow.buildOneToMany(ctx, req)
}

func (f *Flow) buildOneToMany(ctx context.Context, req Request) (Plan, error) {
	plan, err := f.collectOneToMany(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	if err := f.finalizePlan(ctx, plan); err != nil {
		return Plan{}, err
	}
	return *plan, nil
}

func (f *Flow) collectOneToMany(ctx context.Context, req Request) (*Plan, error) {
	recipients, err := f.requireRecipientsEVM(req.Recipients)
	if err != nil {
		return nil, err
	}
	plan := f.emptyPlan(req)
	appendLine := f.lineAppender(plan)
	for _, item := range req.Tokens {
		if item.Native {
			continue
		}
		resolved, loadErr := f.loadMeta(ctx, item)
		if loadErr != nil {
			return nil, loadErr
		}
		balance, balanceErr := f.balanceOf(ctx, req.From.Address, resolved)
		if balanceErr != nil {
			return nil, balanceErr
		}
		if item.SkipZero || balance.Sign() == 0 {
			plan.Skipped = append(plan.Skipped, SkipRow{Wallet: req.From.Label, Token: resolved.Symbol, Reason: skipZeroBalance})
			continue
		}
		tokenRecipients := recipients
		var values []*big.Int
		if item.Max {
			var dropped []string
			tokenRecipients, values, dropped = positiveShares(recipients, shareBalance(balance, len(recipients)))
			for range dropped {
				plan.Skipped = append(plan.Skipped, SkipRow{Wallet: req.From.Label, Token: resolved.Symbol, Reason: skipShareRoundsToZero})
			}
			if len(values) == 0 {
				plan.Skipped = append(plan.Skipped, SkipRow{Wallet: req.From.Label, Token: resolved.Symbol, Reason: skipZeroBalance})
				continue
			}
		} else {
			splitValues, splitErr := splitAmounts(resolved, recipients, req.Split)
			if splitErr != nil {
				return nil, splitErr
			}
			values = splitValues
		}
		if err := requireBelowBalance(resolved.Symbol, values, balance, false); err != nil {
			return nil, err
		}
		phase := f.newPhase(resolved)
		phase.Recipients = tokenRecipients
		phase.Values = values
		if resolved.Custom || resolved.Unverified {
			phase.FeeOnTransfer = true
		}
		for index, recipient := range tokenRecipients {
			transfer := f.transferLine(req.From, recipient, resolved, values[index])
			transfer.Fee = big.NewInt(0)
			appendLine(transfer)
		}
		plan.Phases = append(plan.Phases, phase)
	}
	if err := f.buildOneToManyNative(ctx, req, plan, appendLine, recipients); err != nil {
		return nil, err
	}
	if len(plan.Lines) == 0 {
		return nil, fmt.Errorf("no tokens have transferable balance")
	}
	return plan, nil
}

func positiveShares(recipients []string, values []*big.Int) ([]string, []*big.Int, []string) {
	keptRecipients := make([]string, 0, len(recipients))
	keptValues := make([]*big.Int, 0, len(values))
	dropped := make([]string, 0)
	for index, value := range values {
		if index >= len(recipients) {
			continue
		}
		if value == nil || value.Sign() <= 0 {
			dropped = append(dropped, recipients[index])
			continue
		}
		keptRecipients = append(keptRecipients, recipients[index])
		keptValues = append(keptValues, value)
	}
	return keptRecipients, keptValues, dropped
}

func (f *Flow) buildOneToManyNative(ctx context.Context, req Request, plan *Plan, appendLine func(LinePlan), recipients []string) error {
	for _, item := range req.Tokens {
		if !item.Native {
			continue
		}
		nativeItem := f.nativeItemOf(item)
		balance, err := f.balanceOf(ctx, req.From.Address, nativeItem)
		if err != nil {
			return err
		}
		if item.SkipZero || balance.Sign() == 0 {
			plan.Skipped = append(plan.Skipped, SkipRow{Wallet: req.From.Label, Token: nativeItem.Symbol, Reason: skipZeroBalance})
			continue
		}
		var values []*big.Int
		if item.Max {
			values = make([]*big.Int, len(recipients))
			for index := range values {
				values[index] = big.NewInt(0)
			}
		} else {
			values, err = splitAmounts(item, recipients, req.Split)
			if err != nil {
				return err
			}
			if err = requireBelowBalance(nativeItem.Symbol, values, balance, true); err != nil {
				return err
			}
		}
		phase := f.newPhase(nativeItem)
		phase.Recipients = recipients
		phase.Values = values
		for index, recipient := range recipients {
			transfer := f.transferLine(req.From, recipient, nativeItem, values[index])
			if item.Max {
				transfer.Token.Max = true
			}
			transfer.Fee = big.NewInt(0)
			appendLine(transfer)
		}
		plan.Phases = append(plan.Phases, phase)
	}
	return nil
}
