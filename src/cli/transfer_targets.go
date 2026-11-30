package cli

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/ethereum/go-ethereum/common"

	transferapp "multi-wallet-cli/app/transfer"
	"multi-wallet-cli/cli/theme"
	"multi-wallet-cli/domain/amount"
	"multi-wallet-cli/domain/wallet"
	"multi-wallet-cli/infra/i18n"
)

func parseAddressList(raw string) []string {
	replacer := strings.NewReplacer(",", "\n", ";", "\n", " ", "\n")
	parts := strings.Split(replacer.Replace(raw), "\n")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func dedupeAddresses(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		key := strings.ToLower(strings.TrimSpace(value))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, strings.TrimSpace(value))
	}
	return out
}

func (a *App) askOneToManyDestinations(unlocked *wallet.WalletSet, request *transferapp.Request, vm string) error {
	for {
		options := a.destinationWalletOptions(unlocked)
		labels := make([]string, 0, len(options)+1)
		byLabel := make(map[string]string, len(options))
		for _, option := range options {
			labels = append(labels, option.label)
			byLabel[option.label] = option.address
		}
		manual := i18n.T("transfer.destination.manual")
		labels = append(labels, manual)
		selected := []string{}
		if err := survey.AskOne(&survey.MultiSelect{Message: i18n.T("transfer.recipients"), Options: labels}, &selected, theme.SurveyOpts()...); err != nil {
			return handleSurveyError(err)
		}
		chosen := make([]string, 0, len(selected))
		manualChosen := false
		for _, label := range selected {
			if label == manual {
				manualChosen = true
				continue
			}
			if address, ok := byLabel[label]; ok {
				chosen = append(chosen, address)
			}
		}
		pasted := ""
		if manualChosen {
			if err := survey.AskOne(&survey.Input{Message: i18n.T("transfer.paste_recipients")}, &pasted, theme.SurveyOpts()...); err != nil {
				return handleSurveyError(err)
			}
			if strings.TrimSpace(pasted) != "" {
				items, message, secret := inspectPastedAddresses(pasted, vm)
				if secret {
					fmt.Println(message)
					return errPasteSecurity
				}
				if message != "" {
					fmt.Println(message)
					continue
				}
				chosen = append(chosen, items...)
			}
		}
		request.Recipients = dedupeAddresses(chosen)
		if len(request.Recipients) == 0 {
			fmt.Println(theme.Error(i18n.T("transfer.destination.required")))
			continue
		}
		return a.askAmountMode(request)
	}
}

func (a *App) askAmountMode(request *transferapp.Request) error {
	options := []string{i18n.T("transfer.amount_equal"), i18n.T("transfer.amount_different")}
	choice := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("transfer.amount_mode"), Options: options}, &choice, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	if choice == i18n.T("transfer.amount_different") {
		request.Split = transferapp.SplitPerRecipient
		return a.fillSplitEach(request)
	}
	request.Split = transferapp.SplitSame
	return a.fillEqualAmounts(request)
}

func (a *App) fillEqualAmounts(request *transferapp.Request) error {
	count := len(request.Recipients)
	for index := range request.Tokens {
		token := &request.Tokens[index]
		if skipEmptyToken(token) {
			continue
		}
		tag := i18n.T("transfer.recipients_count", token.Symbol, amount.Format(token.Balance, token.Decimals), count)
		label := fmt.Sprintf(i18n.T("transfer.amount_for"), tag)
		value, blank, err := a.askBoundedAmount(token.Symbol, token.Decimals, token.Balance, count, label, true, token.Native)
		if err != nil {
			return err
		}
		if blank {
			token.Max = true
			token.Amount = nil
			continue
		}
		token.Max = false
		token.Amount = value
	}
	return nil
}

func (a *App) fillSplitEach(request *transferapp.Request) error {
	for index := range request.Tokens {
		token := &request.Tokens[index]
		if skipEmptyToken(token) {
			continue
		}
		for {
			complete, err := a.askSplitForToken(token, request.Recipients)
			if err != nil {
				return err
			}
			if complete {
				break
			}
		}
	}
	return nil
}

func (a *App) askSplitForToken(token *transferapp.TokenLine, recipients []string) (bool, error) {
	token.PerRecipient = map[string]*big.Int{}
	var remaining *big.Int
	if token.Balance != nil {
		remaining = new(big.Int).Set(token.Balance)
	}
	for position, recipient := range recipients {
		label := i18n.T("transfer.each_left", token.Symbol, theme.TruncateMiddle(recipient, 12), amount.Format(remaining, token.Decimals))
		value, _, err := a.askBoundedAmount(token.Symbol, token.Decimals, remaining, 1, label, false, token.Native)
		if err != nil {
			return false, err
		}
		token.PerRecipient[destinationKey(recipient)] = value
		remaining = new(big.Int).Sub(remaining, value)
		if remaining.Sign() == 0 && position < len(recipients)-1 {
			fmt.Println(theme.Error(amountRejectText(token.Symbol, token.Balance, token.Decimals, amount.ErrTotalNotAtMostBalance)))
			return false, nil
		}
	}
	return true, nil
}

func destinationKey(value string) string {
	trimmed := strings.TrimSpace(value)
	if common.IsHexAddress(trimmed) {
		return common.HexToAddress(trimmed).Hex()
	}
	return strings.ToLower(trimmed)
}

func (a *App) askManyToOneAmounts(ctx context.Context, draft transferDraft, request *transferapp.Request, book *sourceBalanceBook) error {
	options := []string{i18n.T("transfer.amount_equal"), i18n.T("transfer.amount_different")}
	choice := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("transfer.amount_mode"), Options: options}, &choice, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	different := choice == i18n.T("transfer.amount_different")
	for index := range request.Tokens {
		token := &request.Tokens[index]
		items, err := a.sourceBalances(ctx, draft, book, *token)
		if err != nil {
			return err
		}
		token.Amount = nil
		token.PerSource = nil
		token.PerSourceMax = nil
		token.Max = true
		if len(fundedBalances(items)) == 0 {
			if summarizeBalances(items).Unknown > 0 {
				return errors.New(i18n.T("transfer.balance_unavailable", token.Symbol))
			}
			continue
		}
		if different {
			err = a.askPerSourceAmounts(token, items)
		} else {
			err = a.askEqualSourceAmount(token, items)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *App) askEqualSourceAmount(token *transferapp.TokenLine, items []sourceBalance) error {
	summary := summarizeBalances(items)
	fmt.Println(theme.Help(i18n.T("transfer.many_summary", token.Symbol, amount.Format(summary.Total, token.Decimals), summary.Funded, summary.Wallets)))
	label := fmt.Sprintf(i18n.T("transfer.amount_for"), token.Symbol)
	value, blank, err := a.askBoundedAmount(token.Symbol, token.Decimals, largestBalance(items), 1, label, true, token.Native)
	if err != nil {
		return err
	}
	if blank {
		return nil
	}
	token.Max = false
	token.Amount = value
	return nil
}

func (a *App) askPerSourceAmounts(token *transferapp.TokenLine, items []sourceBalance) error {
	perSource := map[string]*big.Int{}
	perSourceMax := map[string]bool{}
	for _, item := range items {
		if !item.Known || item.Balance == nil {
			fmt.Println(theme.Warning(i18n.T("transfer.wallet_skipped", token.Symbol, sourceDisplayName(item.Wallet))))
		}
	}
	for _, item := range fundedBalances(items) {
		label := i18n.T("transfer.wallet_amount", token.Symbol, sourceDisplayName(item.Wallet), amount.Format(item.Balance, token.Decimals))
		value, blank, err := a.askBoundedAmount(token.Symbol, token.Decimals, item.Balance, 1, label, true, token.Native)
		if err != nil {
			return err
		}
		key := destinationKey(item.Wallet.Address)
		if blank {
			perSourceMax[key] = true
			continue
		}
		perSource[key] = value
	}
	token.PerSource = perSource
	token.PerSourceMax = perSourceMax
	token.Max = len(perSourceMax) > 0
	return nil
}
