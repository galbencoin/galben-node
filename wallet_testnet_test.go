//go:build testnet

// Relay of wallet transactions and its errors.

package node

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/storage/disk"
	api "galben.org/node/walletapi"
)

func TestBroadcastTransaction(t *testing.T) {
	raw, id, now := testWithdrawal(t, 0)
	open := func(seeds ...string) *Node {
		t.Helper()
		c := testConfig(t)
		c.P2P.LocalOnly = true
		c.P2P.ListenAddress = "127.0.0.1"
		// Only an announcement can deliver the transaction.
		c.P2P.MempoolSync = false
		n, err := OpenWithBootstrap(context.Background(), c, func() uint64 { return now }, nil, seeds)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { n.Close() })
		return n
	}
	a := open()
	if err := a.BroadcastTransaction(raw); !errors.Is(err, ErrRelayDeferred) || errors.Is(err, api.ErrRejected) || a.service.Ledger.PoolRaw(id) == nil {
		t.Fatal("transaction without peers", err)
	}
	d := a.Diagnostics()
	b := open(d.ListenAddresses[0] + "/p2p/" + d.PeerID)
	waitUntil(t, "synchronized peers", func() bool { return a.service.MiningReady(false) && b.service.MiningReady(false) })
	backend, err := a.WalletBackend()
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Submit(raw); err != nil {
		t.Fatal(err)
	}
	if b.service.Ledger.PoolRaw(id) != nil {
		t.Fatal("local admission announced the transaction")
	}
	for range 2 {
		if err := a.BroadcastTransaction(raw); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, "announcement", func() bool { return bytes.Equal(b.service.Ledger.PoolRaw(id), raw) })
	}
	if a.Diagnostics().MaintenanceError != "" {
		t.Fatal("delivered transaction still reported", a.Diagnostics().MaintenanceError)
	}
	if err := a.BroadcastTransaction(raw[:len(raw)-1]); err == nil || errors.Is(err, ErrRelayDeferred) {
		t.Fatal("invalid bytes announced", err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.BroadcastTransaction(raw); err == nil || errors.Is(err, api.ErrRejected) || errors.Is(err, ErrRelayDeferred) {
		t.Fatal("closed node", err)
	}
	if err := (*Node)(nil).BroadcastTransaction(raw); err == nil {
		t.Fatal("missing node")
	}
}

func TestBroadcastOtherSignature(t *testing.T) {
	_, _, now := testWithdrawal(t, 0)
	n, err := Open(context.Background(), testConfig(t), func() uint64 { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	net, err := bootstrap.TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}
	amount, err := api.Parse("0.5")
	if err != nil {
		t.Fatal(err)
	}
	fee, err := api.Parse("0.00000001")
	if err != nil {
		t.Fatal(err)
	}
	key := api.Key([api.SeedSize]byte{1})
	tx, err := api.Payment(now, 20, key.PublicKey(), []api.Recipient{{RecipientAddress: identity.Address{5}, Amount: amount}}, fee)
	if err != nil {
		t.Fatal(err)
	}
	ctx := api.Context{ChainID: net.ChainID}
	if err := ctx.Sign(tx, key); err != nil {
		t.Fatal(err)
	}
	raw, err := api.Marshal(tx)
	if err != nil {
		t.Fatal(err)
	}
	backend, err := n.WalletBackend()
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Submit(raw); err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err := n.BroadcastTransaction(raw); !errors.Is(err, api.ErrRejected) || errors.Is(err, ErrRelayDeferred) {
		t.Fatal("altered signature", err)
	}
}

func TestBroadcastConfirmed(t *testing.T) {
	raw, id, start := testWithdrawal(t, 0)
	for _, index := range []bool{true, false} {
		var now atomic.Uint64
		now.Store(start)
		c := testConfig(t)
		c.TxIndex = index
		n, m := openMiningNode(t, c, &now, func(*TestnetRules) {})
		backend, err := n.WalletBackend()
		if err != nil {
			t.Fatal(err)
		}
		if err := backend.Submit(raw); err != nil {
			t.Fatal(err)
		}
		job, err := m.Build()
		if err != nil {
			t.Fatal(err)
		}
		challenge := job.Challenge()
		if got := job.Complete(miningNonce(t, challenge, true)); got.Status != MiningPendingActivation {
			t.Fatal(got)
		}
		now.Store(binary.BigEndian.Uint64(challenge[81:89]))
		l := n.service.Ledger
		waitUntil(t, "confirmation", func() bool { return l.Process() == nil && l.View().Height() == 1 })
		_, lookup := l.Transaction(id)
		begin := time.Now()
		err = n.BroadcastTransaction(raw)
		if index && (lookup != nil || err != nil) {
			t.Fatal("confirmed transaction", lookup, err)
		}
		if !index && (!errors.Is(lookup, disk.ErrIndex) || !errors.Is(err, api.ErrUndetermined) || errors.Is(err, api.ErrRejected)) {
			t.Fatal("unknown outcome", lookup, err)
		}
		if time.Since(begin) > 4*time.Second {
			t.Fatal("waited for peers without a transaction to announce")
		}
	}
}
