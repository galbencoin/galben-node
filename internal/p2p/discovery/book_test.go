package discovery

import (
	"path/filepath"
	"testing"
)

func TestIdentity(t *testing.T) {
	dir := t.TempDir()
	a, e := Identity(dir)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Identity(dir)
	if e != nil || !a.Equals(b) {
		t.Fatal("identity changed")
	}
	c, e := Identity(filepath.Join(dir, "other"))
	if e != nil || c.Equals(a) {
		t.Fatal("identity shared")
	}
}
