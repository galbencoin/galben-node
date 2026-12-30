// Public configuration, used as an external module would.

package node_test

import (
	"errors"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"galben.org/node"
)

func TestPublicConfig(t *testing.T) {
	t.Setenv("GALBEN_P2P_PORT", "invalid")
	t.Setenv("GALBEN_DATA_DIR", "ignored")
	c, err := node.DefaultConfig()
	if err != nil || c.P2P.Port != 28444 || c.Validation.SignatureWorkers != 0 {
		t.Fatal(c, err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c.DataDir = filepath.Join(t.TempDir(), "not-created")
	c.P2P.Port = l.Addr().(*net.TCPAddr).Port
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.DataDir); !os.IsNotExist(err) {
		t.Fatal("validation created a data directory", err)
	}
}

func TestMissingDefaultDirectory(t *testing.T) {
	want, err := node.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA"} {
		t.Setenv(name, "")
	}
	c, err := node.DefaultConfig()
	if !errors.Is(err, node.ErrDefaultDir) {
		t.Fatal(err)
	}
	want.DataDir = ""
	if c != want {
		t.Fatal("incomplete defaults", c, want)
	}
	if err := c.Validate(); err == nil {
		t.Fatal("empty data directory accepted")
	}
	c.DataDir = t.TempDir()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicConfigLimits(t *testing.T) {
	base, err := node.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		edit func(*node.Config)
	}{
		{"empty_directory", func(c *node.Config) { c.DataDir = "" }},
		{"prune_below_minimum", func(c *node.Config) { c.PruneGiB = 4 }},
		{"prune_overflow", func(c *node.Config) { c.PruneGiB = math.MaxUint64 }},
		{"disk_overflow", func(c *node.Config) { c.MinFreeDiskGiB = math.MaxInt64/(1<<30) + 1 }},
		{"cache_overflow", func(c *node.Config) { c.DBCacheMiB = math.MaxInt64/(1<<20) + 1 }},
		{"mempool_zero", func(c *node.Config) { c.MempoolMiB = 0 }},
		{"mempool_overflow", func(c *node.Config) { c.MempoolMiB = math.MaxInt64/(1<<20) + 1 }},
		{"refresh_zero", func(c *node.Config) { c.MiningRefreshSeconds = 0 }},
		{"refresh_overflow", func(c *node.Config) { c.MiningRefreshSeconds = math.MaxInt64/1_000_000_000 + 1 }},
		{"validation_zero", func(c *node.Config) { c.Validation.MaxConcurrentBlockValidations = 0 }},
		{"pending_zero", func(c *node.Config) { c.Validation.MaxPendingBlocks = 0 }},
		{"pending_memory_overflow", func(c *node.Config) { c.Validation.MaxPendingMemoryMiB = math.MaxInt64/(1<<20) + 1 }},
		{"signature_workers_negative", func(c *node.Config) { c.Validation.SignatureWorkers = -1 }},
		{"port_zero", func(c *node.Config) { c.P2P.Port = 0 }},
		{"port_overflow", func(c *node.Config) { c.P2P.Port = 65536 }},
		{"p2p_memory", func(c *node.Config) { c.P2P.MemoryMiB = 271 }},
		{"p2p_connections", func(c *node.Config) { c.P2P.MaxInbound = c.P2P.MaxPeers }},
		{"p2p_timeout", func(c *node.Config) { c.P2P.BlockDownloadTimeoutSeconds = 1 }},
		{"p2p_zero", func(c *node.Config) { c.P2P = node.P2PConfig{} }},
	}
	if strconv.IntSize > 32 {
		n := int64(math.MaxInt32) + 1
		tests = append(tests, struct {
			name string
			edit func(*node.Config)
		}{"p2p_count_overflow", func(c *node.Config) { c.P2P.MaxKnownPeers = int(n) }})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			tc.edit(&c)
			if err := c.Validate(); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}
