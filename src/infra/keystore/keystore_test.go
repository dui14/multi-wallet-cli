package keystore

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"multi-wallet-cli/domain/wallet"
)

func TestSaveWallet_UsesLabelAsFilename(t *testing.T) {
	baseDir := t.TempDir()
	repository := NewRepository(baseDir)
	password := []byte("correct horse battery")
	privateKey := []byte("private-key")
	keyFile := make([]byte, 32)

	path, err := repository.SaveWallet(context.Background(), SaveWalletRequest{
		Address:    "0x123",
		Label:      "treasury",
		ChainKind:  wallet.ChainKindEVM,
		PrivateKey: privateKey,
		Password:   password,
		KeyFile:    keyFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "treasury.json" {
		t.Fatalf("expected treasury.json, got %s", filepath.Base(path))
	}
	if _, err := os.Stat(filepath.Join(baseDir, "wallets", "treasury.json")); err != nil {
		t.Fatalf("expected label-named wallet file: %v", err)
	}
	files, err := repository.WalletFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("expected one wallet file, got %d", len(files))
	}
}

func saveTestWallet(t *testing.T, repository *Repository, label string, address string) string {
	t.Helper()
	path, err := repository.SaveWallet(context.Background(), SaveWalletRequest{
		Address:    address,
		Label:      label,
		ChainKind:  wallet.ChainKindEVM,
		PrivateKey: []byte("private-key"),
		Password:   []byte("correct horse battery"),
		KeyFile:    make([]byte, 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDeleteWallet_RemovesFileAndReturnsBaseName(t *testing.T) {
	repository := NewRepository(t.TempDir())
	path := saveTestWallet(t, repository, "treasury", "0x123")

	name, err := repository.DeleteWallet(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if name != "treasury.json" {
		t.Fatalf("expected treasury.json, got %s", name)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, got %v", err)
	}
}

func TestDeleteWallet_RejectsPathOutsideWalletDir(t *testing.T) {
	baseDir := t.TempDir()
	repository := NewRepository(baseDir)
	saveTestWallet(t, repository, "treasury", "0x123")
	outside := filepath.Join(baseDir, "outside.json")
	if err := os.WriteFile(outside, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	traversal := filepath.Join(baseDir, "wallets", "..", "outside.json")

	for _, candidate := range []string{outside, traversal} {
		if _, err := repository.DeleteWallet(context.Background(), candidate); err == nil {
			t.Fatalf("expected rejection for %s", candidate)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside file must remain: %v", err)
	}
}

func TestFindWalletFile_ByAddress(t *testing.T) {
	repository := NewRepository(t.TempDir())
	want := saveTestWallet(t, repository, "treasury", "0xAbC")
	got, err := repository.FindWalletFile(context.Background(), "0xabc")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
	if _, err := repository.FindWalletFile(context.Background(), "0xmissing"); err == nil {
		t.Fatal("expected not found error")
	}
}
