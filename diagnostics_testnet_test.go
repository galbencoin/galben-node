//go:build testnet

// Diagnostics of a running node.

package node

import (
	"context"
	"encoding/hex"
	"testing"

	"galben.org/node/internal/bootstrap"
)

func TestNodeDiagnostics(t *testing.T) {
	c := testConfig(t)
	n := openTestNode(t, context.Background(), c)
	net, err := bootstrap.TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}
	d := n.Diagnostics()
	if d.Network != "testnet" || d.ProtocolVersion != ProtocolVersion || d.PeerID == "" ||
		d.Height != 0 || d.Genesis != hex.EncodeToString(net.GenesisBlockHash[:]) || d.Tip != d.Genesis ||
		d.ChainID != hex.EncodeToString(net.ChainID[:]) || len(d.ListenAddresses) == 0 ||
		len(d.Peers) != 0 || d.Mempool.Transactions != 0 || d.MaintenanceError != "" {
		t.Fatal(d)
	}
	d.ListenAddresses[0] = "changed"
	if n.Diagnostics().ListenAddresses[0] == "changed" {
		t.Fatal("mutable addresses")
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	d = n.Diagnostics()
	if d.State != "Stopping" || d.Height != 0 || d.PeerID == "" || len(d.Peers) != 0 || len(d.ListenAddresses) != 0 {
		t.Fatal(d)
	}
}
