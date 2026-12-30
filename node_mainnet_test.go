//go:build !testnet

// Mainnet startup must be rejected for now.

package node_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"galben.org/node"
)

func TestIncompleteMainnet(t *testing.T) {
	c, err := node.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.DataDir = filepath.Join(t.TempDir(), "not-created")
	n, err := node.Open(context.Background(), c, nil)
	if err == nil {
		n.Close()
		t.Fatal("incomplete mainnet opened")
	}
	if !strings.Contains(err.Error(), "mainnet genesis") {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.DataDir); !os.IsNotExist(err) {
		t.Fatal("incomplete mainnet created data", err)
	}
}

func TestMainnetRejectsTestnetConsensus(t *testing.T) {
	c, err := node.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.DataDir = filepath.Join(t.TempDir(), "not-created")
	if _, err := node.DefaultTestnetConsensus(); err == nil {
		t.Fatal("mainnet provided testnet defaults")
	}
	for _, p := range []node.TestnetConsensus{{BaseDifficulty: 2, DifficultyGrowthInterval: 1}, {BaseDifficulty: 1000, DifficultyGrowthInterval: 105120}, {}} {
		if err := p.Validate(); err == nil {
			t.Fatal("mainnet accepted experimental settings")
		}
		n, err := node.OpenWithConsensus(context.Background(), c, nil, nil, nil, false, &p)
		if err == nil {
			n.Close()
			t.Fatal("mainnet opened with experimental settings")
		}
		if !strings.Contains(err.Error(), "only in testnet") {
			t.Fatal("expected rejection before mainnet genesis lookup", err)
		}
	}
	if _, err := os.Stat(c.DataDir); !os.IsNotExist(err) {
		t.Fatal("unexpected data directory", err)
	}
}
