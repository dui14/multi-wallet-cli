package cli

import (
	"context"
	"fmt"
	"strconv"

	"github.com/AlecAivazis/survey/v2"

	"multi-wallet-cli/app/walletsvc"
	"multi-wallet-cli/cli/theme"
	"multi-wallet-cli/domain/wallet"
	"multi-wallet-cli/infra/crypto"
	"multi-wallet-cli/infra/i18n"
	"multi-wallet-cli/infra/keyfile"
)

const walletOptionAddressWidth = 18

func (a *App) runManageWallets(ctx context.Context) error {
	for {
		choice, err := a.askManageWalletsMenu()
		if err != nil {
			return err
		}
		switch choice {
		case manageList:
			a.printWalletList()
		case manageAdd:
			if err := a.runAddWallet(ctx); err != nil {
				return err
			}
		case manageDelete:
			if err := a.runDeleteWallet(ctx); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

func (a *App) askManageWalletsMenu() (string, error) {
	options := []string{i18n.T("wallets.list"), i18n.T("wallets.add"), i18n.T("wallets.delete"), i18n.T("config.back")}
	values := map[string]string{
		options[0]: manageList,
		options[1]: manageAdd,
		options[2]: manageDelete,
		options[3]: menuBack,
	}
	answer := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("wallets.menu"), Options: options}, &answer, theme.SurveyOpts()...); err != nil {
		return "", handleSurveyError(err)
	}
	return values[answer], nil
}

func walletKindLabel(kind wallet.ChainKind) string {
	if kind == wallet.ChainKindSolana {
		return i18n.T("setup.wallet.kind.solana")
	}
	return i18n.T("setup.wallet.kind.evm")
}

func walletListRows(items []wallet.PublicWallet) [][]string {
	rows := make([][]string, 0, len(items))
	for index, item := range items {
		rows = append(rows, []string{strconv.Itoa(index + 1), item.Label, walletKindLabel(item.ChainKind), item.Address})
	}
	return rows
}

func (a *App) printWalletList() {
	items := a.wallets.ListWallets()
	if len(items) == 0 {
		fmt.Println(theme.Info(i18n.T("wallets.empty")))
		return
	}
	headers := []string{
		i18n.T("wallets.col.index"),
		i18n.T("wallets.col.label"),
		i18n.T("wallets.col.type"),
		i18n.T("wallets.col.address"),
	}
	buildListTable(headers, walletListRows(items)).Render()
}

func (a *App) runAddWallet(ctx context.Context) error {
	keyFile, err := keyfile.Load()
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("keyfile.load.failed"), err)
	}
	defer crypto.Zeroize(keyFile)
	result, err := a.collectWallet(ctx, a.master, keyFile, true)
	if err != nil {
		if err.Error() == "interrupt" {
			return handleSurveyError(err)
		}
		fmt.Println(theme.Error(walletsvc.UserMessage(err)))
		return nil
	}
	fmt.Println(theme.Success(i18n.T("setup.wallet.saved", result.Label, theme.TruncateMiddle(result.Address, walletOptionAddressWidth), result.File)))
	return nil
}

func isLastWallet(liveCount int) bool {
	return liveCount <= 1
}

func (a *App) runDeleteWallet(ctx context.Context) error {
	items := a.wallets.ListWallets()
	if len(items) == 0 {
		fmt.Println(theme.Info(i18n.T("wallets.empty")))
		return nil
	}
	options := make([]string, len(items))
	byOption := make(map[string]wallet.PublicWallet, len(items))
	for index, item := range items {
		option := item.Label + " - " + theme.TruncateMiddle(item.Address, walletOptionAddressWidth)
		options[index] = option
		byOption[option] = item
	}
	answer := ""
	if err := survey.AskOne(&survey.Select{Message: i18n.T("wallets.delete.prompt"), Options: options}, &answer, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	target := byOption[answer]
	fileName, err := a.wallets.WalletFileName(ctx, target.Label)
	if err != nil {
		return err
	}
	isLast := isLastWallet(len(items))
	if isLast {
		fmt.Println(theme.Warning(i18n.T("wallets.delete.last")))
	}
	confirmed := false
	if err := survey.AskOne(&survey.Confirm{
		Message: i18n.T("wallets.delete.warning", fileName, target.Label, theme.TruncateMiddle(target.Address, walletOptionAddressWidth)),
		Default: false,
	}, &confirmed, theme.SurveyOpts()...); err != nil {
		return handleSurveyError(err)
	}
	if !confirmed {
		fmt.Println(theme.Info(i18n.T("wallets.delete.cancelled")))
		return nil
	}
	deleted, err := a.wallets.DeleteWallet(ctx, target.Label)
	if err != nil {
		return err
	}
	fmt.Println(theme.Success(i18n.T("wallets.delete.saved", target.Label, deleted)))
	if isLast {
		return errSetupRequired
	}
	return nil
}
