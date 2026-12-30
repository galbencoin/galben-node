// File handling and arguments of the genesis command.

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"galben.org/node/internal/genesis"
)

func TestGenesisFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.genesis")
	raw := bytes.Repeat([]byte{7}, genesis.BlockSize)
	if err := writeGenesis(path, raw); err != nil {
		t.Fatal(err)
	}
	if got, err := readGenesis(path); err != nil || !bytes.Equal(got, raw) {
		t.Fatal(err)
	}
	if err := writeGenesis(path, make([]byte, genesis.BlockSize)); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("existing genesis changed", err)
	}
	for _, size := range []int{0, genesis.BlockSize - 1, genesis.BlockSize + 1} {
		path := filepath.Join(t.TempDir(), "invalid.genesis")
		if err := writeGenesis(path, make([]byte, size)); err == nil {
			t.Fatal("invalid size accepted", size)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("invalid file retained", size, err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readGenesis(path); err == nil {
			t.Fatal("invalid size read", size)
		}
	}
	if _, err := readGenesis(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestCommandArguments(t *testing.T) {
	output := filepath.Join(t.TempDir(), "output.genesis")
	for _, args := range [][]string{
		nil,
		{"unknown"},
		{"create"},
		{"create", "--network", "other", "--timestamp", "300", "--output", output},
		{"create", "--network", networkName, "--timestamp", "300", "--output", output, "extra"},
		{"verify"},
		{"verify", "--network", "other", "--input", output},
		{"verify", "--network", networkName},
		{"verify", "--network", networkName, "--input", output},
		{"verify", "--network", networkName, "--input", output, "extra"},
	} {
		if err := run(args); err == nil {
			t.Fatal("invalid arguments accepted", args)
		}
	}
	if err := run([]string{"help"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("invalid command created a file", err)
	}
}
