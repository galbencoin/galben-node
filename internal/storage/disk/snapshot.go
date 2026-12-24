package disk

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/blockfile"
)

func (s *Store) snapshots() ([]string, error) {
	dir := filepath.Join(s.root, "snapshots")
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, f := range files {
		if ok, _ := filepath.Match("snapshot-????????????????????-*.dat", f.Name()); ok {
			names = append(names, filepath.Join(dir, f.Name()))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names, nil
}

// Snapshot writes a trusted local checkpoint of the current immutable view.
func (s *Store) Snapshot(v *state.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return ErrClosed
	}
	if v == nil || v.Tip() != s.tip || v.Config() != s.net {
		return state.ErrParent
	}
	if s.cfg.SnapshotCount == 0 {
		return nil
	}
	if err := s.checkSpace(); err != nil {
		return err
	}
	dir := filepath.Join(s.root, "snapshots")
	path := filepath.Join(dir, fmt.Sprintf("snapshot-%020d-%x.dat", v.Height(), v.Tip()))
	f, err := os.CreateTemp(dir, ".building-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sum := sha256.New()
	w := bufio.NewWriterSize(io.MultiWriter(f, sum), 65536)
	if _, err = w.Write(v.Metadata()); err != nil {
		return err
	}
	count := 0
	if err = v.Walk(func(r state.Record) error {
		count++
		if count%16384 == 0 {
			if e := s.checkSpace(); e != nil {
				return e
			}
		}
		return state.WriteRecord(w, r)
	}); err != nil {
		return err
	}
	if err = w.Flush(); err != nil {
		return err
	}
	if _, err = f.Write(sum.Sum(nil)); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	if err = blockfile.SyncDir(dir); err != nil {
		return err
	}
	files, err := s.snapshots()
	if err != nil {
		return err
	}
	for i, name := range files {
		if uint64(i) >= s.cfg.SnapshotCount {
			if err = os.Remove(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) loadSnapshot(path string, limit uint64) (*state.View, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.Size() < state.MetadataSize+sha256.Size {
		return nil, blockfile.ErrCorrupt
	}
	sum := sha256.New()
	rd := bufio.NewReader(io.TeeReader(io.LimitReader(f, st.Size()-sha256.Size), sum))
	meta := make([]byte, state.MetadataSize)
	if _, err = io.ReadFull(rd, meta); err != nil {
		return nil, err
	}
	h := binary.BigEndian.Uint64(meta)
	if h > limit {
		return nil, ErrMissing
	}
	id, err := s.active(h)
	if err != nil || id != Hash(meta[8:72]) {
		return nil, ErrMissing
	}
	return s.restore(meta, func(visit func(state.Record) error) error {
		for {
			r, e := state.ReadRecord(rd)
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if e = visit(r); e != nil {
				return e
			}
		}
		var checksum [sha256.Size]byte
		if _, e := io.ReadFull(f, checksum[:]); e != nil || !bytes.Equal(checksum[:], sum.Sum(nil)) {
			return blockfile.ErrCorrupt
		}
		return nil
	})
}

// Checkpoint skips stale forks, incomplete files and damaged checkpoints.
func (s *Store) Checkpoint(limit uint64) (*state.View, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return nil, ErrClosed
	}
	names, err := s.snapshots()
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if v, e := s.loadSnapshot(name, limit); e == nil {
			return v, nil
		}
	}
	return nil, ErrMissing
}
