//go:build testnet

// Opening, closing and exclusive use of the data directory.

package node

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/ledger"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.DataDir = t.TempDir()
	c.MinFreeDiskGiB = 0
	c.DBCacheMiB = 4
	c.P2P.Port = freePort(t)
	return c
}

func freePort(t *testing.T) int {
	t.Helper()
	// The node uses the same number for TCP and for QUIC over UDP.
	for range 20 {
		l, err := net.Listen("tcp4", "0.0.0.0:0")
		if err != nil {
			t.Fatal(err)
		}
		port := l.Addr().(*net.TCPAddr).Port
		u, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
		l.Close()
		if err == nil {
			u.Close()
			return port
		}
	}
	t.Fatal("no free TCP/UDP port")
	return 0
}

func openTestNode(t *testing.T, ctx context.Context, c Config) *Node {
	t.Helper()
	n, err := Open(ctx, c, func() uint64 { return 1 })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := n.Close(); err != nil {
			t.Error(err)
		}
	})
	return n
}

func TestOpenCloseReopen(t *testing.T) {
	c := testConfig(t)
	n := openTestNode(t, context.Background(), c)
	if now := n.service.Ledger.Now(); now != 1 {
		t.Fatal("injected clock not used", now)
	}
	v := n.service.Ledger.View()
	if v.Height() != 0 {
		t.Fatal(v.Height())
	}
	tip := v.Tip()
	keyPath := filepath.Join(c.DataDir, "testnet", "peer.key")
	key, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}

	other := c
	other.P2P.Port = freePort(t)
	if second, err := Open(context.Background(), other, nil); err == nil {
		second.Close()
		t.Fatal("second node opened the same directory")
	} else if !strings.Contains(err.Error(), "lock node directory") {
		t.Fatal(err)
	}
	// Check the operating-system lock from an independent process.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNodeLockWorker$")
	cmd.Env = append(os.Environ(), "GALBEN_TEST_NODE_LOCK_DIR="+other.DataDir, "GALBEN_TEST_NODE_LOCK_PORT="+strconv.Itoa(other.P2P.Port))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if n.service.Ledger.View().Tip() != tip {
		t.Fatal("first node changed after competing open")
	}
	if got, err := os.ReadFile(keyPath); err != nil || !bytes.Equal(got, key) {
		t.Fatal("identity changed after competing open", err)
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openTestNode(t, context.Background(), c)
	if reopened.service.Ledger.View().Height() != 0 || reopened.service.Ledger.View().Tip() != tip {
		t.Fatal("chain did not survive restart")
	}
	if got, err := os.ReadFile(keyPath); err != nil || !bytes.Equal(got, key) {
		t.Fatal("identity did not survive restart", err)
	}
}

func TestNodeLockWorker(t *testing.T) {
	dir := os.Getenv("GALBEN_TEST_NODE_LOCK_DIR")
	if dir == "" {
		t.Skip("subprocess only")
	}
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.DataDir = dir
	c.MinFreeDiskGiB = 0
	c.DBCacheMiB = 4
	c.P2P.Port, err = strconv.Atoi(os.Getenv("GALBEN_TEST_NODE_LOCK_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	n, err := Open(context.Background(), c, nil)
	if err == nil {
		n.Close()
		t.Fatal("second process opened the same directory")
	}
	if !strings.Contains(err.Error(), "lock node directory") {
		t.Fatal(err)
	}
}

func TestOpenWithLedgerLock(t *testing.T) {
	c := testConfig(t)
	internal, err := c.internalConfig()
	if err != nil {
		t.Fatal(err)
	}
	net, err := bootstrap.TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}
	l, err := ledger.OpenWithLogger(internal, net, bootstrap.TestnetGenesis(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if n, err := Open(context.Background(), c, nil); err == nil {
		n.Close()
		t.Fatal("node opened a locked ledger")
	}
	if _, err := os.Stat(filepath.Join(c.DataDir, "testnet", "peer.key")); !os.IsNotExist(err) {
		t.Fatal("identity created before acquiring the database lock", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	openTestNode(t, context.Background(), c)
}

func TestOpenOccupiedPort(t *testing.T) {
	for _, network := range []string{"tcp4", "udp4"} {
		t.Run(network, func(t *testing.T) {
			c := testConfig(t)
			var closePort func() error
			if network == "tcp4" {
				l, err := net.Listen(network, "0.0.0.0:0")
				if err != nil {
					t.Fatal(err)
				}
				c.P2P.Port = l.Addr().(*net.TCPAddr).Port
				closePort = l.Close
			} else {
				l, err := net.ListenPacket(network, "0.0.0.0:0")
				if err != nil {
					t.Fatal(err)
				}
				c.P2P.Port = l.LocalAddr().(*net.UDPAddr).Port
				closePort = l.Close
			}
			t.Cleanup(func() { closePort() })
			if n, err := Open(context.Background(), c, nil); err == nil {
				n.Close()
				t.Fatal("opened occupied port")
			}
			if err := closePort(); err != nil {
				t.Fatal(err)
			}
			// Both the directory lock and any partially opened sockets must
			// have been released, including UDP when TCP failed.
			openTestNode(t, context.Background(), c)
		})
	}
}

func TestContextAndConcurrentClose(t *testing.T) {
	c := testConfig(t)
	ctx, cancel := context.WithCancel(context.Background())
	n := openTestNode(t, ctx, c)
	cancel()
	select {
	case <-n.done:
	case <-time.After(5 * time.Second):
		t.Fatal("context cancellation did not close the node")
	}
	n = openTestNode(t, context.Background(), c)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := n.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	select {
	case <-n.done:
	case <-time.After(5 * time.Second):
		t.Fatal("node did not close")
	}
	openTestNode(t, context.Background(), c)

	c.DataDir = filepath.Join(t.TempDir(), "not-created")
	if n, err := Open(ctx, c, nil); !errors.Is(err, context.Canceled) {
		if n != nil {
			n.Close()
		}
		t.Fatal(err)
	}
	if _, err := os.Stat(c.DataDir); !os.IsNotExist(err) {
		t.Fatal("cancelled startup created data", err)
	}
}

func TestLockSurvivesLedgerClose(t *testing.T) {
	c := testConfig(t)
	n := openTestNode(t, context.Background(), c)
	if err := n.service.Ledger.Close(); err != nil {
		t.Fatal(err)
	}
	other := c
	other.P2P.Port = freePort(t)
	if second, err := Open(context.Background(), other, nil); err == nil {
		second.Close()
		t.Fatal("directory lock released before service shutdown")
	} else if !strings.Contains(err.Error(), "lock node directory") {
		t.Fatal(err)
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	openTestNode(t, context.Background(), c)
}

func TestDirectoryAliasLock(t *testing.T) {
	c := testConfig(t)
	n := openTestNode(t, context.Background(), c)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(c.DataDir, alias); err != nil {
		t.Skip(fmt.Sprintf("symlink unavailable: %v", err))
	}
	other := c
	other.DataDir = alias
	other.P2P.Port = freePort(t)
	if second, err := Open(context.Background(), other, nil); err == nil {
		second.Close()
		t.Fatal("directory alias bypassed lock")
	} else if !strings.Contains(err.Error(), "lock node directory") {
		t.Fatal(err)
	}
	if n.service.Ledger.View().Height() != 0 {
		t.Fatal("first node damaged")
	}
}
