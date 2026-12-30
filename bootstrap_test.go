// Public validation of seeds and mDNS in both profiles.

package node

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBootstrapAPI(t *testing.T) {
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.DataDir = filepath.Join(t.TempDir(), "not-created")
	const seed = "/ip4/127.0.0.1/tcp/28444/p2p/12D3KooWFbabE7LFoNgsFH3xYbc7pGncKMMWrsn1cpEYP1k7LWyG"
	got, err := NormalizeBootstrap(c.P2P, []string{seed, seed})
	if CompiledNetwork() == "testnet" {
		if err != nil || len(got) != 1 || got[0] != seed {
			t.Fatal(got, err)
		}
	} else if err == nil {
		t.Fatal("mainnet bootstrap accepted")
	}
	if n, err := OpenWithBootstrap(context.Background(), c, nil, nil, []string{"invalid"}); err == nil {
		n.Close()
		t.Fatal("invalid seed opened node")
	}
	if _, err := os.Stat(c.DataDir); !os.IsNotExist(err) {
		t.Fatal("invalid seed created data", err)
	}
}

func TestMDNSAPI(t *testing.T) {
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	c.DataDir = filepath.Join(t.TempDir(), "not-created")
	if err := ValidateMDNS(c.P2P, false); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMDNS(c.P2P, true); (err == nil) != (CompiledNetwork() == "testnet") {
		t.Fatal(err)
	}
	c.P2P.LocalOnly = true
	if n, err := OpenWithDiscovery(context.Background(), c, nil, nil, nil, true); err == nil {
		n.Close()
		t.Fatal("isolated multicast opened node")
	}
	if _, err := os.Stat(c.DataDir); !os.IsNotExist(err) {
		t.Fatal("mDNS validation created data", err)
	}
}
