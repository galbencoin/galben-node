//go:build !testnet

// Creation of a mainnet genesis file.

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/genesis"
)

func TestCreateMainnet(t *testing.T) {
	if genesisHash != "" {
		t.Skip("mainnet genesis already configured")
	}
	path := filepath.Join(t.TempDir(), "mainnet.genesis")
	for _, args := range [][]string{
		{"--output", path},
		{"--timestamp", "301", "--output", path},
		{"--timestamp", "253402300800", "--output", path},
		{"--timestamp", "300"},
	} {
		if err := run(append([]string{"create", "--network", "mainnet"}, args...)); err == nil {
			t.Fatal("invalid arguments accepted", args)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("invalid command created a file", args, err)
		}
	}
	args := []string{"create", "--network", "mainnet", "--timestamp", "300", "--output", path}
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	raw, err := readGenesis(path)
	if err != nil {
		t.Fatal(err)
	}
	var b block.Block
	if err := b.UnmarshalBinary(raw); err != nil || b.Header.Timestamp != 300 {
		t.Fatal(b.Header.Timestamp, err)
	}
	id, err := networkID()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := newNetwork(id, b.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.InitializeGenesisState(cfg, raw); err != nil {
		t.Fatal(err)
	}
	if err := run(args); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("existing genesis changed", err)
	}
	// The hash is not configured, so no file can be verified yet.
	if err := run([]string{"verify", "--network", "mainnet", "--input", path}); err == nil {
		t.Fatal("unconfigured genesis verified")
	}
}
