package node

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"galben.org/node/internal/identity"
)

func TestMiningSigner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mining.seed")
	k, err := miningSigner(dir)
	if err != nil {
		t.Fatal(err)
	}
	again, err := miningSigner(dir)
	if err != nil || k.PublicKey() != again.PublicKey() {
		t.Fatal("signer identity was not preserved", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != identity.SeedSize {
		t.Fatal(info, err)
	}
	if runtime.GOOS != "windows" {
		if info.Mode().Perm() != 0600 {
			t.Fatal("insecure signer permissions")
		}
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := miningSigner(dir); err == nil {
			t.Fatal("insecure signer loaded")
		}
		if err := os.Chmod(path, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := miningSigner(dir); err == nil {
		t.Fatal("malformed seed loaded")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "other")
	if err := os.WriteFile(target, make([]byte, identity.SeedSize), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err == nil {
		if _, err := miningSigner(dir); err == nil {
			t.Fatal("symlink signer loaded")
		}
	}
}

func TestMiningAddress(t *testing.T) {
	a, err := identity.EncodeAddress(identity.Address{42})
	if err != nil || ValidateMiningAddress(a) != nil || ValidateMiningAddress("invalid") == nil {
		t.Fatal("payout validation failed", err)
	}
}
