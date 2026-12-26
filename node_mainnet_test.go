//go:build !testnet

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
