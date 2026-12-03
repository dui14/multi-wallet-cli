package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/term"

	balanceapp "multi-wallet-cli/app/balance"
	bridgeapp "multi-wallet-cli/app/bridge"
	"multi-wallet-cli/app/configsvc"
	"multi-wallet-cli/app/relayexec"
	swapapp "multi-wallet-cli/app/swap"
	transferapp "multi-wallet-cli/app/transfer"
	"multi-wallet-cli/app/walletsvc"
	"multi-wallet-cli/cli/theme"
	"multi-wallet-cli/domain/errcodes"
	"multi-wallet-cli/domain/wallet"
	"multi-wallet-cli/infra/aggregator/relay"
	"multi-wallet-cli/infra/chainlist"
	"multi-wallet-cli/infra/crypto"
	"multi-wallet-cli/infra/evm"
	"multi-wallet-cli/infra/i18n"
	"multi-wallet-cli/infra/keystore"
	"multi-wallet-cli/infra/logcsv"
)

var errSetupRequired = errors.New("setup required")

type Options struct {
	Setup bool
}

type App struct {
	wallets  *walletsvc.Service
	config   *configsvc.Service
	balance  *balanceapp.Service
	transfer *transferapp.Service
	swap     *swapapp.Service
	bridge   *bridgeapp.Service
	signer   *keySignerHolder
	txLogger *logcsv.Writer
	master   []byte
}

func Run(ctx context.Context, opts Options) error {
	theme.Init()
	repo := keystore.NewRepository(".")
	balanceService, balanceErr := balanceapp.New(".")
	if balanceErr != nil {
		return balanceErr
	}
	transferService, transferErr := transferapp.NewService(".")
	if transferErr != nil {
		return transferErr
	}
	txLogger, loggerErr := logcsv.NewWriter(filepath.Join(".", "logs"))
	if loggerErr != nil {
		return loggerErr
	}
	transferService.AttachLogger(txLogger)
	networks, tokens, _ := loadSwapRegistries(".")
	signer := &keySignerHolder{}
	relayClient := relay.NewClient(".")
	relayEngine := relayexec.NewEngine(relayClient, evm.NewClient(), signer.sign, chainResolver(networks))
	swapService := swapapp.NewService(networks, tokens, relayEngine, txLogger)
	bridgeService := bridgeapp.NewService(networks, tokens, relayEngine, txLogger)
	metadataSources := configsvc.WithChainMetadata(
		configsvc.MetadataSource{Name: "relay", Source: relay.NewMetadataSource(relayClient)},
		configsvc.MetadataSource{Name: "chainlist", Source: chainlist.New("")},
	)
	app := &App{wallets: walletsvc.New(repo), config: configsvc.New(repo, ".", metadataSources), balance: balanceService, transfer: transferService, swap: swapService, bridge: bridgeService, signer: signer, txLogger: txLogger}
	defer app.wallets.Zeroize()
	defer func() { crypto.Zeroize(app.master) }()
	defer txLogger.Close()
	if language, err := repo.LoadLanguage(ctx); err == nil {
		i18n.SetLanguage(language)
	}

	if opts.Setup {
		return app.RunSetup(ctx)
	}
	return app.runSession(ctx)
}

func (a *App) runSession(ctx context.Context) error {
	for {
		unlocked, err := a.startSession(ctx)
		if err != nil {
			if errors.Is(err, errcodes.ErrNoWallets) {
				return nil
			}
			return err
		}
		if unlocked == nil {
			return nil
		}
		a.signer.set(unlocked)
		err = a.RunMenu(ctx, unlocked)
		if !errors.Is(err, errSetupRequired) {
			return err
		}
		crypto.Zeroize(a.master)
		a.master = nil
	}
}

func (a *App) startSession(ctx context.Context) (*wallet.WalletSet, error) {
	hasWallets, err := a.wallets.HasWallets(ctx)
	if err != nil {
		return nil, err
	}
	if hasWallets || !term.IsTerminal(int(os.Stdin.Fd())) {
		return a.RunUnlock(ctx)
	}
	outcome, err := a.runSetup(ctx, true)
	if err != nil {
		return nil, err
	}
	if outcome.added == 0 {
		return nil, nil
	}
	defer outcome.release()
	count, err := a.wallets.WalletFileCount(ctx)
	if err != nil {
		return nil, err
	}
	set, spin, err := a.unlockWith(ctx, outcome.password, outcome.keyFile, count)
	if err != nil {
		spin.Error(walletsvc.UserMessage(err))
		return nil, err
	}
	spin.Success(i18n.T("unlock.success", set.Count()))
	reportUnlockFailures(set)
	return set, nil
}

func handleSurveyError(err error) error {
	if err == nil {
		return nil
	}
	if err.Error() == "interrupt" {
		return fmt.Errorf("%w: %s", errcodes.ErrInterrupted, i18n.T("error.interrupted"))
	}
	return err
}
