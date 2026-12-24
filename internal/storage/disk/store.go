// Package disk publishes file references only after the referenced records have
// been synced. The active state and height map share a Pebble generation.
package disk

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"

	"github.com/cockroachdb/pebble/v2"

	"galben.org/node/internal/block"
	"galben.org/node/internal/config"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/blockfile"
)

var (
	ErrMissing = errors.New("historical data not available locally")
	ErrIndex   = errors.New("optional index is disabled")
	ErrClosed  = errors.New("database closed")
	ErrNetwork = errors.New("storage version or network mismatch")
)

type Hash = state.Hash
type Record struct {
	Header block.Header
	Work   [80]byte
	Fees   state.Amount
	Body   blockfile.Ref
	Undo   []blockfile.Ref
}

func (r Record) AccumulatedWork() *big.Int { return new(big.Int).SetBytes(r.Work[:]) }
func (r Record) Size() uint64 {
	var total uint64
	if r.Body.Length != 0 {
		total = r.Body.Length + blockfile.HeaderSize
	}
	for _, u := range r.Undo {
		total += u.Length + blockfile.HeaderSize
	}
	return total
}

func (r Record) encode() []byte {
	data := new(bytes.Buffer)
	for _, x := range []any{r.Header, r.Work, r.Fees, r.Body, r.Undo} {
		if err := binary.Write(data, binary.BigEndian, x); err != nil {
			panic(err)
		}
	}
	return data.Bytes()
}

func decode(raw []byte) (Record, error) {
	var r Record
	reader := bytes.NewReader(raw)
	for _, x := range []any{&r.Header, &r.Work, &r.Fees, &r.Body} {
		if err := binary.Read(reader, binary.BigEndian, x); err != nil {
			return r, err
		}
	}
	if reader.Len()%24 != 0 {
		return r, blockfile.ErrCorrupt
	}
	r.Undo = make([]blockfile.Ref, reader.Len()/24)
	return r, binary.Read(reader, binary.BigEndian, r.Undo)
}

type Store struct {
	mu           sync.RWMutex
	db           *pebble.DB
	root         string
	cfg          config.Config
	net          protocol.NetworkConfig
	files, undo  *blockfile.Files
	generation   byte
	tip          Hash
	initialized  bool
	used         uint64
	live         map[Hash]liveRecord
	alternatives map[Hash]liveRecord
	dirty        map[segment]bool
	shrinking    bool
}

func key(prefix byte, h Hash) []byte  { return append([]byte{prefix}, h[:]...) }
func at(prefix byte, h uint64) []byte { return binary.BigEndian.AppendUint64([]byte{prefix}, h) }
func (s *Store) get(k []byte) ([]byte, error) {
	if s.db == nil {
		return nil, ErrClosed
	}
	data, closer, err := s.db.Get(k)
	if errors.Is(err, pebble.ErrNotFound) {
		return nil, ErrMissing
	}
	if err != nil {
		return nil, err
	}
	defer closer.Close()
	return bytes.Clone(data), nil
}

func (s *Store) scan(prefix []byte, fn func(k, v []byte) error) error {
	if s.db == nil {
		return ErrClosed
	}
	end := bytes.Clone(prefix)
	for len(end) > 0 && end[len(end)-1] == 255 {
		end = end[:len(end)-1]
	}
	end[len(end)-1]++
	it, err := s.db.NewIter(&pebble.IterOptions{LowerBound: prefix, UpperBound: end})
	if err != nil {
		return err
	}
	defer it.Close()
	for valid := it.First(); valid; valid = it.Next() {
		if err = fn(it.Key(), it.Value()); err != nil {
			return err
		}
	}
	return it.Error()
}

func (s *Store) record(h Hash) (Record, error) {
	data, err := s.get(key('B', h))
	if err != nil {
		return Record{}, err
	}
	return decode(data)
}

func (s *Store) Record(h Hash) (Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.record(h)
}

func (s *Store) active(height uint64) (Hash, error) {
	data, err := s.get(at('H'+s.generation, height))
	if err != nil {
		return Hash{}, err
	}
	if len(data) != 64 {
		return Hash{}, blockfile.ErrCorrupt
	}
	return Hash(data), nil
}

func (s *Store) ActiveHash(height uint64) (Hash, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active(height)
}

func (s *Store) Block(hash Hash) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, err := s.record(hash)
	if err != nil {
		return nil, err
	}
	if r.Body.Length == 0 {
		return nil, ErrMissing
	}
	return s.files.Read(r.Body)
}

func (s *Store) Undo(hash Hash) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, err := s.record(hash)
	if err != nil {
		return nil, err
	}
	if len(r.Undo) == 0 {
		return nil, ErrMissing
	}
	var data []byte
	for _, ref := range r.Undo {
		part, e := s.undo.Read(ref)
		if e != nil {
			return nil, e
		}
		data = append(data, part...)
	}
	return data, nil
}

func Open(c config.Config, net protocol.NetworkConfig) (*Store, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := net.Validate(); err != nil {
		return nil, err
	}
	root := c.Directory(net.Mode)
	for _, dir := range []string{"database", "snapshots", "temporary", "pending"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			return nil, err
		}
	}
	cache := pebble.NewCache(int64(c.DBCacheMiB * config.MiB))
	defer cache.Unref()
	db, err := pebble.Open(filepath.Join(root, "database"), &pebble.Options{Cache: cache})
	if err != nil {
		return nil, err
	}
	s := &Store{alternatives: make(map[Hash]liveRecord), live: make(map[Hash]liveRecord), dirty: make(map[segment]bool), root: root, cfg: c, net: net, db: db}
	if err = s.recover(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) recover() error {
	var fingerprint bytes.Buffer
	fingerprint.WriteString("GLB5:1")
	if err := binary.Write(&fingerprint, binary.BigEndian, s.net); err != nil {
		return err
	}
	stored, err := s.get([]byte("network"))
	if errors.Is(err, ErrMissing) {
		// Never claim a different database or silently discard existing data files.
		for _, dir := range []string{"blocks", "undo"} {
			entries, e := os.ReadDir(filepath.Join(s.root, dir))
			if e != nil && !os.IsNotExist(e) {
				return e
			}
			if len(entries) > 0 {
				return ErrNetwork
			}
		}
		if err = s.db.Set([]byte("network"), fingerprint.Bytes(), pebble.Sync); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if !bytes.Equal(stored, fingerprint.Bytes()) {
		return ErrNetwork
	}
	p, err := s.get([]byte("current"))
	if err == nil {
		if len(p) != 1+state.MetadataSize || p[0] > 1 {
			return blockfile.ErrCorrupt
		}
		s.generation = p[0]
		s.tip = Hash(p[9:73])
		s.initialized = true
	} else if !errors.Is(err, ErrMissing) {
		return err
	}
	s.files, err = blockfile.Open(s.root, false, s.cfg.MinFreeDiskGiB*config.GiB)
	if err != nil {
		return err
	}
	s.undo, err = blockfile.Open(s.root, true, s.cfg.MinFreeDiskGiB*config.GiB)
	if err != nil {
		return err
	}
	endsCheck, revCheck := map[uint64]uint64{}, map[uint64]uint64{}
	ends, rev := map[uint64]uint64{}, map[uint64]uint64{}
	err = s.scan([]byte{'B'}, func(k, v []byte) error {
		r, e := decode(v)
		if e != nil {
			return e
		}
		if len(k) != 65 {
			return blockfile.ErrCorrupt
		}
		hash, e := r.Header.Hash()
		if e != nil || hash != Hash(k[1:]) {
			return blockfile.ErrCorrupt
		}
		if r.Body.Length != 0 {
			ends[r.Body.File] = max(ends[r.Body.File], r.Body.End())
		}
		for _, u := range r.Undo {
			rev[u.File] = max(rev[u.File], u.End())
		}
		s.track(hash, r)
		if r.Header.Height != 0 {
			s.used += r.Size()
			if r.Body.Length != 0 {
				active, e := s.active(r.Header.Height)
				if e != nil && !errors.Is(e, ErrMissing) {
					return e
				}
				if active != hash {
					s.alternatives[hash] = s.live[hash]
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, r := range s.live {
		endsCheck[r.body.File] += r.body.Length + blockfile.HeaderSize
		for _, u := range r.undo {
			revCheck[u.File] += u.Length + blockfile.HeaderSize
		}
	}
	for n, end := range ends {
		if endsCheck[n] != end {
			s.dirty[segment{false, n}] = true
		}
	}
	for n, end := range rev {
		if revCheck[n] != end {
			s.dirty[segment{true, n}] = true
		}
	}
	if err = s.files.Recover(ends); err != nil {
		return err
	}
	if err = s.undo.Recover(rev); err != nil {
		return err
	}
	if err = s.discard(1 - s.generation); err != nil {
		return err
	}
	return s.ensureIndexes()
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Store) checkSpace() error {
	if s.cfg.MinFreeDiskGiB == 0 {
		return nil
	}
	free, err := blockfile.Available(s.root)
	if err != nil {
		return err
	}
	if free < s.cfg.MinFreeDiskGiB*config.GiB {
		return blockfile.ErrSpace
	}
	return nil
}

// Save writes a validated candidate, independently of whether it wins selection.
func (s *Store) Save(b *block.Block, parent, next *state.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return ErrClosed
	}
	if b == nil || next == nil || next.Config() != s.net || next.Tip() != b.Hash {
		return ErrNetwork
	}
	if err := s.checkSpace(); err != nil {
		return err
	}
	raw, err := b.MarshalBinary()
	if err != nil {
		return err
	}
	r, err := s.record(b.Hash)
	fresh := errors.Is(err, ErrMissing)
	if err != nil && !fresh {
		return err
	}
	oldSize := r.Size()
	if fresh {
		r.Header = b.Header
		next.Work().FillBytes(r.Work[:])
		r.Fees, err = transactionFees(b)
		if err != nil {
			return err
		}
	}
	if !fresh && r.Body.Length != 0 && (parent == nil || len(r.Undo) != 0) {
		return nil
	}
	batch := s.db.NewBatch()
	defer batch.Close()
	if b.Header.Height == 0 || b.Header.PreviousBlockHash != s.tip {
		s.files.Rotate()
		s.undo.Rotate()
		defer s.files.Rotate()
		defer s.undo.Rotate()
	}
	if r.Body.Length == 0 {
		r.Body, err = s.files.Append(raw)
		if err != nil {
			return err
		}
		if err = s.index(batch, b, false); err != nil {
			return err
		}
	}
	if parent != nil && len(r.Undo) == 0 {
		data, e := next.UndoData(parent)
		if e != nil {
			return e
		}
		for len(data) > 0 {
			n := min(len(data), config.MaxUndoFileSize-blockfile.HeaderSize)
			ref, e := s.undo.Append(data[:n])
			if e != nil {
				return e
			}
			r.Undo = append(r.Undo, ref)
			data = data[n:]
		}
	}
	if err = batch.Set(key('B', b.Hash), r.encode(), nil); err != nil {
		return err
	}
	if err = batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("publish record: %w", err)
	}
	s.track(b.Hash, r)
	if r.Header.Height != 0 {
		s.used += r.Size() - oldSize
		if oldSize == 0 {
			s.alternatives[b.Hash] = s.live[b.Hash]
		}
	}
	return nil
}
