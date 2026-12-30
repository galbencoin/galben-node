//go:build testnet

// Verification of the embedded testnet genesis.

package main

import (
	"os"
	"path/filepath"
	"testing"

	"galben.org/node/internal/bootstrap"
)

func TestVerifyTestnet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "testnet.genesis")
	raw := bootstrap.TestnetGenesis()
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"verify", "--network", "testnet", "--input", path}
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(args); err == nil {
		t.Fatal("altered genesis verified")
	}
}

func TestConfiguredTestnet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "testnet.genesis")
	if err := run([]string{"create", "--network", "testnet", "--timestamp", "300", "--output", path}); err == nil {
		t.Fatal("configured genesis replaced")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
