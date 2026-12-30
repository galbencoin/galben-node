//go:build testnet

// Notification of a node that stops by itself.

package node

import (
	"context"
	"testing"
	"time"
)

func TestStoppedByItself(t *testing.T) {
	closed := func(n *Node, limit time.Duration) bool {
		select {
		case <-n.Stopped():
			return true
		case <-time.After(limit):
			return false
		}
	}
	n := openTestNode(t, context.Background(), testConfig(t))
	if closed(n, 100*time.Millisecond) || n.StopError() != nil {
		t.Fatal("running node reported as stopped")
	}
	// The ledger ends admission after a write with an uncertain result.
	n.service.Ledger.BeginClose()
	if !closed(n, 5*time.Second) {
		t.Fatal("internal stop not reported")
	}
	select {
	case <-n.done:
		t.Fatal("the signal closed the node")
	default:
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		n := openTestNode(t, ctx, testConfig(t))
		if cancelled {
			cancel()
			<-n.done
		} else if err := n.Close(); err != nil {
			t.Fatal(err)
		}
		cancel()
		if closed(n, 100*time.Millisecond) {
			t.Fatal("normal shutdown reported as a failure", cancelled)
		}
	}
}
