package blockfile

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestSegmentRecovery(t *testing.T) {
	root := t.TempDir()
	f, err := Open(root, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.limit = HeaderSize + 8
	one, err := f.Append([]byte("retained"))
	if err != nil {
		t.Fatal(err)
	}
	two, err := f.Append([]byte("orphan"))
	if err != nil || one.File == two.File {
		t.Fatal(err)
	}
	if err = f.Recover(map[uint64]uint64{one.File: one.End()}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(f.path(two.File)); !os.IsNotExist(err) {
		t.Fatal("orphan survived")
	}
	data, err := f.Read(one)
	if err != nil || !bytes.Equal(data, []byte("retained")) {
		t.Fatal(err)
	}
	file, err := os.OpenFile(f.path(one.File), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.WriteAt([]byte("x"), HeaderSize); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if _, err = f.Read(one); !errors.Is(err, ErrCorrupt) {
		t.Fatal(err)
	}
	if err = os.Truncate(f.path(one.File), int64(one.End()-1)); err != nil {
		t.Fatal(err)
	}
	if err = f.Recover(map[uint64]uint64{one.File: one.End()}); !errors.Is(err, ErrCorrupt) {
		t.Fatal(err)
	}
}
