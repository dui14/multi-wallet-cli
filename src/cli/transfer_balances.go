package cli

import (
	"context"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"golang.org/x/sync/errgroup"

	transferapp "multi-wallet-cli/app/transfer"
	"multi-wallet-cli/cli/theme"
	"multi-wallet-cli/domain/amount"
	"multi-wallet-cli/domain/wallet"
	"multi-wallet-cli/infra/i18n"
)

const sourceBalanceWorkers = 8

type sourceBalance struct {
	Wallet  wallet.PublicWallet
	Balance *big.Int
	Known   bool
}

type balanceSummary struct {
	Total   *big.Int
	Funded  int
	Wallets int
	Unknown int
}

type sourceBalanceBook struct {
	sources []wallet.PublicWallet
	items   map[string][]sourceBalance
}

func newSourceBalanceBook(sources []wallet.PublicWallet) *sourceBalanceBook {
	return &sourceBalanceBook{sources: sources, items: map[string][]sourceBalance{}}
}

func tokenBookKey(line transferapp.TokenLine) string {
	if line.Native {
		return "native"
	}
	return strings.ToLower(strings.TrimSpace(line.Address))
}

func summarizeBalances(items []sourceBalance) balanceSummary {
	summary := balanceSummary{Total: big.NewInt(0), Wallets: len(items)}
	for _, item := range items {
		if !item.Known || item.Balance == nil {
			summary.Unknown++
			continue
		}
		summary.Total.Add(summary.Total, item.Balance)
		if item.Balance.Sign() > 0 {
			summary.Funded++
		}
	}
	return summary
}

func fundedBalances(items []sourceBalance) []sourceBalance {
	out := make([]sourceBalance, 0, len(items))
	for _, item := range items {
		if item.Known && item.Balance != nil && item.Balance.Sign() > 0 {
			out = append(out, item)
		}
	}
	return out
}

func largestBalance(items []sourceBalance) *big.Int {
	var largest *big.Int
	for _, item := range items {
		if !item.Known || item.Balance == nil {
			continue
		}
		if largest == nil || item.Balance.Cmp(largest) > 0 {
			largest = item.Balance
		}
	}
	return largest
}

func validateSourceAmount(native bool, value *big.Int, balance *big.Int) error {
	return amount.ValidateOne(native, value, balance)
}

func balanceTag(symbol string, decimals uint8, balance *big.Int) string {
	if balance == nil {
		return symbol
	}
	return fmt.Sprintf("%s · %s", symbol, amount.Format(balance, decimals))
}

func aggregateChoiceLabel(name string, decimals uint8, summary balanceSummary) string {
	counts := fmt.Sprintf("%d/%d", summary.Funded, summary.Wallets)
	if summary.Unknown > 0 {
		counts = fmt.Sprintf("%s, %d?", counts, summary.Unknown)
	}
	return fmt.Sprintf("%s · %s (%s)", name, amount.Format(summary.Total, decimals), counts)
}

func sourceDisplayName(item wallet.PublicWallet) string {
	if strings.TrimSpace(item.Label) != "" {
		return item.Label
	}
	return theme.TruncateMiddle(item.Address, 14)
}

func (a *App) sourceBalances(ctx context.Context, draft transferDraft, book *sourceBalanceBook, line transferapp.TokenLine) ([]sourceBalance, error) {
	key := tokenBookKey(line)
	if cached, ok := book.items[key]; ok {
		return cached, nil
	}
	items := make([]sourceBalance, len(book.sources))
	var group errgroup.Group
	group.SetLimit(sourceBalanceWorkers)
	for index, source := range book.sources {
		items[index] = sourceBalance{Wallet: source}
		group.Go(func() error {
			balance, err := a.walletTokenBalance(ctx, draft, source, line)
			if err != nil || balance == nil {
				return nil
			}
			items[index].Balance = balance
			items[index].Known = true
			return nil
		})
	}
	_ = group.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if summarizeBalances(items).Unknown == 0 {
		book.items[key] = items
	}
	return items, nil
}

func (a *App) askManyToOneTokenChoices(ctx context.Context, draft transferDraft, book *sourceBalanceBook) ([]transferapp.TokenLine, error) {
	lines := a.registryTokenLines(draft)
	options := make([]string, 0, len(lines)+1)
	byLabel := map[string]transferapp.TokenLine{}
	for _, line := range lines {
		items, err := a.sourceBalances(ctx, draft, book, line)
		if err != nil {
			return nil, err
		}
		summary := summarizeBalances(items)
		name := line.Symbol
		if line.Native {
			name = fmt.Sprintf(i18n.T("transfer.native_option"), draft.network.NativeSymbol)
		}
		label := aggregateChoiceLabel(name, line.Decimals, summary)
		line.Balance = summary.Total
		options = append(options, label)
		byLabel[label] = line
	}
	sort.Strings(options)
	options = append(options, i18n.T("transfer.custom_option"))
	return a.pickTokenLines(ctx, draft, options, byLabel)
}
