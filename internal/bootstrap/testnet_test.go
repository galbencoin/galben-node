//go:build testnet

// Integrity of the embedded testnet genesis.

package bootstrap

import (
	"bytes"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/genesis"
	"galben.org/node/internal/monetary"
	"galben.org/node/internal/protocol"
)

func TestEmbeddedTestnetGenesis(t *testing.T) {
	cfg, err := TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Mode != protocol.TestNetwork {
		t.Fatal("unexpected network mode")
	}

	if block.MinimumBlockInterval != 10 {
		t.Fatal("unexpected minimum block interval")
	}

	if genesis.TransactionCount != 1_000 {
		t.Fatal("unexpected genesis transaction count")
	}

	if genesis.InitialAmount != monetary.UnitsPerCoin {
		t.Fatal("unexpected genesis issuance amount")
	}

	raw := TestnetGenesis()

	if len(raw) != 41_632 {
		t.Fatalf("unexpected genesis size: %d", len(raw))
	}

	var b block.Block

	if err := b.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}

	if b.Hash != cfg.GenesisBlockHash {
		t.Fatal("unexpected genesis block hash")
	}

	if b.Header.Height != 0 {
		t.Fatal("unexpected genesis height")
	}

	if b.Header.TransactionCount != 1_000 {
		t.Fatal("unexpected transaction count")
	}

	if b.Header.Timestamp != b.Header.ActivationTimestamp {
		t.Fatal("unexpected activation timestamp")
	}

	if b.Header.Timestamp%block.MinimumBlockInterval != 0 {
		t.Fatal("unaligned genesis timestamp")
	}

	view, err := genesis.InitializeGenesisState(cfg, raw)
	if err != nil {
		t.Fatal(err)
	}

	supply := view.Supply()

	if supply.TotalSupply.Uint64() != genesis.TotalAmount {
		t.Fatal("unexpected total supply")
	}

	if supply.RemainingGenesisSupply.Uint64() != genesis.TotalAmount {
		t.Fatal("unexpected remaining genesis supply")
	}

	if supply.CirculatingSupply.Sign() != 0 {
		t.Fatal("unexpected circulating supply")
	}

	if view.Work().Sign() != 0 {
		t.Fatal("unexpected genesis work")
	}
}

func TestCorruptedTestnetGenesis(t *testing.T) {
	cfg, err := TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}

	raw := TestnetGenesis()
	raw[len(raw)-1] ^= 1

	if _, err := genesis.InitializeGenesisState(cfg, raw); err == nil {
		t.Fatal("corrupted genesis accepted")
	}
}

func TestWrongTestnetGenesisHash(t *testing.T) {
	cfg, err := TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}

	cfg.GenesisBlockHash[0] ^= 1

	if _, err := genesis.InitializeGenesisState(cfg, TestnetGenesis()); err == nil {
		t.Fatal("wrong genesis hash accepted")
	}
}

func TestTestnetGenesisIsolation(t *testing.T) {
	first := TestnetGenesis()
	second := TestnetGenesis()

	first[0] ^= 1

	if bytes.Equal(first, second) {
		t.Fatal("genesis data is not isolated")
	}

	if !bytes.Equal(second, TestnetGenesis()) {
		t.Fatal("embedded genesis was modified")
	}
}
