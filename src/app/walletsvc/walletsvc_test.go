package walletsvc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"multi-wallet-cli/domain/errcodes"
	"multi-wallet-cli/domain/wallet"
	"multi-wallet-cli/infra/keystore"
)

const (
	keyOne = "0x0123456789012345678901234567890123456789012345678901234567890123"
	keyTwo = "0x1123456789012345678901234567890123456789012345678901234567890123"
)

var testPassword = []byte("correct horse battery")

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	baseDir := t.TempDir()
	svc := New(keystore.NewRepository(baseDir))
	svc.set = wallet.NewSet(nil, nil)
	return svc, baseDir
}

func addRequest(key string, label string) ImportWalletRequest {
	return ImportWalletRequest{
		PrivateKey: []byte(key),
		ChainKind:  wallet.ChainKindEVM,
		Label:      label,
		Password:   testPassword,
		KeyFile:    make([]byte, 32),
	}
}

func mustNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAddWallet_UpdatesLiveSet(t *testing.T) {
	svc, _ := newTestService(t)
	result, err := svc.AddWallet(context.Background(), addRequest(keyOne, "alpha"))
	mustNoError(t, err)
	if result.File != "alpha.json" {
		t.Fatalf("unexpected file %s", result.File)
	}
	if svc.Wallets().Count() != 1 {
		t.Fatalf("expected 1 wallet, got %d", svc.Wallets().Count())
	}
	entry := svc.Wallets().ByLabel("alpha")
	if entry == nil || len(entry.PrivateKeyCopy()) == 0 {
		t.Fatal("expected live wallet with key")
	}
	if len(svc.ListWallets()) != 1 {
		t.Fatal("expected list to include the wallet")
	}
}

func TestImportWallet_DoesNotTouchLiveSet(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.ImportWallet(context.Background(), addRequest(keyOne, "alpha"))
	mustNoError(t, err)
	if svc.Wallets().Count() != 0 {
		t.Fatal("import must not attach to live set")
	}
}

func TestAddWallet_RejectsDuplicates(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.AddWallet(context.Background(), addRequest(keyOne, "alpha"))
	mustNoError(t, err)

	_, err = svc.AddWallet(context.Background(), addRequest(keyTwo, "ALPHA"))
	if !errors.Is(err, errcodes.ErrDuplicateLabel) {
		t.Fatalf("expected duplicate label, got %v", err)
	}
	_, err = svc.AddWallet(context.Background(), addRequest(keyOne, "other"))
	if !errors.Is(err, errcodes.ErrDuplicateAddress) {
		t.Fatalf("expected duplicate address, got %v", err)
	}
	if svc.Wallets().Count() != 1 {
		t.Fatalf("expected 1 wallet, got %d", svc.Wallets().Count())
	}
}

func TestDeleteWallet_RemovesFileZeroizesKeyAndUpdatesSet(t *testing.T) {
	svc, baseDir := newTestService(t)
	_, err := svc.AddWallet(context.Background(), addRequest(keyOne, "alpha"))
	mustNoError(t, err)
	_, err = svc.AddWallet(context.Background(), addRequest(keyTwo, "beta"))
	mustNoError(t, err)
	entry := svc.Wallets().ByLabel("alpha")

	name, err := svc.WalletFileName(context.Background(), "alpha")
	mustNoError(t, err)
	if name != "alpha.json" {
		t.Fatalf("unexpected name %s", name)
	}
	deleted, err := svc.DeleteWallet(context.Background(), "alpha")
	mustNoError(t, err)
	if deleted != "alpha.json" {
		t.Fatalf("unexpected deleted %s", deleted)
	}
	if svc.Wallets().Count() != 1 || svc.Wallets().ByLabel("alpha") != nil {
		t.Fatal("expected alpha removed from set")
	}
	for _, b := range entry.PrivateKeyCopy() {
		if b != 0 {
			t.Fatal("expected key zeroized")
		}
	}
	if _, err := os.Stat(filepath.Join(baseDir, "wallets", "alpha.json")); !os.IsNotExist(err) {
		t.Fatalf("expected alpha file gone, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(baseDir, "wallets", "beta.json")); err != nil {
		t.Fatalf("expected beta file kept: %v", err)
	}
}

func TestDeleteWallet_LastWalletEmptiesSet(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.AddWallet(context.Background(), addRequest(keyOne, "alpha"))
	mustNoError(t, err)
	_, err = svc.DeleteWallet(context.Background(), "alpha")
	mustNoError(t, err)
	if svc.Wallets().Count() != 0 {
		t.Fatal("expected empty set")
	}
	has, err := svc.HasWallets(context.Background())
	mustNoError(t, err)
	if has {
		t.Fatal("expected no wallet files")
	}
}

func TestDeleteWallet_UnknownLabel(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.DeleteWallet(context.Background(), "ghost")
	if !errors.Is(err, errcodes.ErrWalletNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}
