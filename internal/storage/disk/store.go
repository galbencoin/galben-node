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
	"sort"
	"sync"
	"sync/atomic"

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

func (r Record) encode() ([]byte, error) {
	data := new(bytes.Buffer)
	for _, x := range []any{r.Header, r.Work, r.Fees, r.Body, r.Undo} {
		if err := binary.Write(data, binary.BigEndian, x); err != nil {
			return nil, err
		}
	}
	return data.Bytes(), nil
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
	cursor                    *pruneCursor
	stats                     PruneStats
	revision                  atomic.Uint64
	forkRevision              uint64
	blockedLimit              uint64
	blockedRevision           uint64
	segmentKnown, segmentSide bool
	mu                        sync.RWMutex
	db                        *pebble.DB
	root                      string
	cfg                       config.Config
	net                       protocol.NetworkConfig
	files, undo               *blockfile.Files
	generation                byte
	tip                       Hash
	initialized               bool
	used                      uint64
	live                      map[Hash]liveRecord
	alternatives              map[Hash]liveRecord
	dirty                     map[segment]bool
	shrinking                 bool
	earliest, sequence        uint64
	intents                   map[Hash]uint64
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
	return bytes.Clone(data), closer.Close()
}

func (s *Store) scan(prefix []byte, fn func(k, v []byte) error) (result error) {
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
	defer func() { result = errors.Join(result, it.Close()) }()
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
	return s.readUndo(r.Undo)
}

func (s *Store) readUndo(refs []blockfile.Ref) ([]byte, error) {
	if len(refs) == 0 {
		return nil, ErrMissing
	}
	var data []byte
	for _, ref := range refs {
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
	for _, dir := range []string{"database", "temporary", "pending"} {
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
	s := &Store{intents: make(map[Hash]uint64), alternatives: make(map[Hash]liveRecord), live: make(map[Hash]liveRecord), dirty: make(map[segment]bool), root: root, cfg: c, net: net, db: db}
	if err = s.recover(); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return s, nil
}

func (s *Store) recover() error {
	var fingerprint bytes.Buffer
	fingerprint.WriteString("GLB5:2")
	if err := binary.Write(&fingerprint, binary.BigEndian, s.net); err != nil {
		return err
	}
	legacy := false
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
	} else if bytes.Equal(stored, append([]byte("GLB5:1"), fingerprint.Bytes()[6:]...)) {
		legacy = true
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
	if err = s.scan([]byte{'J'}, func(k, v []byte) error {
		if len(k) != 65 || len(v) != 8 {
			return blockfile.ErrCorrupt
		}
		seq := binary.BigEndian.Uint64(v)
		if seq == 0 {
			return blockfile.ErrCorrupt
		}
		s.intents[Hash(k[1:])] = seq
		s.sequence = max(s.sequence, seq)
		return nil
	}); err != nil {
		return err
	}
	var current Record
	if legacy && s.initialized {
		current, err = s.record(s.tip)
		if err != nil {
			return err
		}
	}
	endsCheck, revCheck := map[uint64]uint64{}, map[uint64]uint64{}
	ends, rev := map[uint64]uint64{}, map[uint64]uint64{}
	candidates := make(map[Hash]struct{})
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
		if legacy && s.initialized && (bytes.Compare(r.Work[:], current.Work[:]) > 0 || r.Work == current.Work && r.Header.Height > current.Header.Height) {
			s.sequence++
			if e = s.db.Set(key('J', hash), binary.BigEndian.AppendUint64(nil, s.sequence), pebble.Sync); e != nil {
				return e
			}
			s.intents[hash] = s.sequence
		}
		s.track(hash, r)
		if r.Header.Height != 0 {
			s.used += r.Size()
			if r.Body.Length != 0 {
				candidates[hash] = struct{}{}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Stream the active height index once instead of a lookup per body.
	if s.initialized {
		if err = s.scan([]byte{'H' + s.generation}, func(k, data []byte) error {
			if len(k) != 9 || len(data) != len(Hash{}) {
				return blockfile.ErrCorrupt
			}
			id := Hash(data)
			if r, ok := s.live[id]; ok && r.height != binary.BigEndian.Uint64(k[1:]) {
				return blockfile.ErrCorrupt
			}
			delete(candidates, id)
			return nil
		}); err != nil {
			return err
		}
	}
	for id := range candidates {
		s.alternatives[id] = s.live[id]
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
	s.updateEarliest()
	if legacy {
		if err = s.db.Set([]byte("network"), fingerprint.Bytes(), pebble.Sync); err != nil {
			return err
		}
	}
	return s.ensureIndexes()
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	if s.cursor != nil {
		s.cursor.stop()
		s.cursor = nil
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
	return s.Stage(b, parent, next, true)
}

// Stage records an intent only for a complete unit of adoption.
func (s *Store) Stage(b *block.Block, parent, next *state.View, complete bool) error {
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
	active, e := s.active(b.Header.Height)
	if e != nil && !errors.Is(e, ErrMissing) {
		return e
	}
	intent := complete && s.initialized && active != b.Hash && s.intents[b.Hash] == 0
	if !intent && !fresh && r.Body.Length != 0 && (parent == nil || len(r.Undo) != 0) {
		return nil
	}
	batch := s.db.NewBatch()
	defer batch.Close()
	if r.Body.Length == 0 || parent != nil && len(r.Undo) == 0 {
		side := b.Header.PreviousBlockHash != s.tip
		if !s.segmentKnown || side != s.segmentSide || b.Header.Height == 0 {
			s.files.Rotate()
			s.undo.Rotate()
		}
		s.segmentKnown, s.segmentSide = b.Header.Height != 0, side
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
	encoded, err := r.encode()
	if err != nil {
		return err
	}
	if err = batch.Set(key('B', b.Hash), encoded, nil); err != nil {
		return err
	}
	if intent {
		s.sequence++
		if err = batch.Set(key('J', b.Hash), binary.BigEndian.AppendUint64(nil, s.sequence), nil); err != nil {
			return err
		}
	}
	if err = batch.Commit(pebble.Sync); err != nil {
		return fmt.Errorf("publish record: %w", err)
	}
	if intent {
		s.intents[b.Hash] = s.sequence
		if s.cursor != nil && s.cursor.added != nil {
			s.cursor.added[b.Hash] = true
		}
	}
	s.revision.Add(1)
	s.track(b.Hash, r)
	if r.Header.Height != 0 {
		s.used += r.Size() - oldSize
		if active == b.Hash {
			if r.Header.Height+1 == s.earliest {
				s.updateEarliest()
			}
		} else if oldSize == 0 {
			s.alternatives[b.Hash] = s.live[b.Hash]
		}
	}
	return nil
}

func (s *Store) Pending() []Hash {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]Hash, 0, len(s.intents))
	for id := range s.intents {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return s.intents[ids[i]] < s.intents[ids[j]] })
	return ids
}

func (s *Store) Resolve(id Hash) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return ErrClosed
	}
	if s.intents[id] == 0 {
		return nil
	}
	if err := s.db.Delete(key('J', id), pebble.Sync); err != nil {
		return err
	}
	delete(s.intents, id)
	if s.cursor != nil {
		delete(s.cursor.added, id)
	}
	s.revision.Add(1)
	return nil
}

// Usage separates the pruning charge from segment file lengths and free
// filesystem space. Only explicit diagnostics enumerate the files.
type Usage struct {
	LiveBytes, SegmentBytes, FreeBytes, ReserveBytes uint64
	PendingSegments                                  int
}

func (s *Store) Usage() (Usage, error) {
	s.mu.RLock()
	if s.db == nil {
		s.mu.RUnlock()
		return Usage{}, ErrClosed
	}
	u := Usage{LiveBytes: s.used, ReserveBytes: s.cfg.MinFreeDiskGiB * config.GiB, PendingSegments: len(s.dirty)}
	s.mu.RUnlock()
	for _, dir := range []string{"blocks", "undo"} {
		entries, err := os.ReadDir(filepath.Join(s.root, dir))
		if err != nil {
			return u, err
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".dat" {
				continue
			}
			info, err := entry.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return u, err
			}
			u.SegmentBytes += uint64(info.Size())
		}
	}
	free, err := blockfile.Available(s.root)
	u.FreeBytes = free
	return u, err
}

func (s *Store) HasPending() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.intents) != 0
}
