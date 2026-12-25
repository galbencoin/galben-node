package disk

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/cockroachdb/pebble/v2"

	"galben.org/node/internal/block"
	"galben.org/node/internal/config"
	"galben.org/node/internal/crypto"
	"galben.org/node/internal/genesis"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/mempool"
	"galben.org/node/internal/mining"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/state"
	"galben.org/node/internal/validation"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestBudgetAndMixedSegments(t *testing.T) {
	key := must(identity.GenerateKey())
	id := block.ChainID{1}
	g := must(genesis.CreateGenesisBlock(id, 0, key))
	net := must(protocol.NewTestNetwork(id, g.Hash))
	net.Consensus.BaseDifficulty = 2
	c := must(config.Load(map[string]string{"GALBEN_DATA_DIR": t.TempDir(), "GALBEN_MIN_FREE_DISK_GIB": "0", "GALBEN_TX_INDEX": "true", "GALBEN_ADDRESS_INDEX": "true", "GALBEN_PRUNE_GIB": "5"}))
	s := must(Open(c, net))
	defer func() { s.Close() }()
	v := must(genesis.InitializeGenesisState(net, must(g.MarshalBinary())))
	check(t, s.Save(g, nil, v))
	check(t, s.Activate(Hash{}, v))
	validator := must(validation.New(c.Validation))
	pay := identity.Address{42}
	var ids []state.Hash
	views := []*state.View{v}
	var frames [][]byte
	for i := range 5 {
		now := uint64(i * 300)
		j := must(mining.Build(v, mempool.New(validator, v, 1024), key.PublicKey(), pay, nil, now))
		p := j.Challenge()
		var n mining.Nonce
		for k := uint64(0); ; k++ {
			binary.BigEndian.PutUint64(n[8:], k)
			hash := crypto.SHA3Sum512(append(p[:], n[:]...))
			if bytes.Compare(hash[:], p[len(p)-block.TargetSize:]) < 0 {
				break
			}
		}
		raw := must(j.Complete(n, v, validator, key, now))
		var b block.Block
		check(t, b.UnmarshalBinary(raw))
		next := validator.ValidateBlock(v, &b, now+300).View()
		check(t, s.Save(&b, v, next))
		check(t, s.Activate(v.Tip(), next))
		ids = append(ids, next.Tip())
		views = append(views, next)
		frames = append(frames, raw)
		v = next
	}
	openHistory := func(t *testing.T, height int) *Store {
		t.Helper()
		cfg := c
		cfg.DataDir = t.TempDir()
		store := must(Open(cfg, net))
		t.Cleanup(func() { check(t, store.Close()) })
		check(t, store.Save(g, nil, views[0]))
		check(t, store.Activate(Hash{}, views[0]))
		for i := range height {
			var b block.Block
			check(t, b.UnmarshalBinary(frames[i]))
			check(t, store.Save(&b, views[i], views[i+1]))
			check(t, store.Activate(views[i].Tip(), views[i+1]))
		}
		return store
	}
	t.Run("bounded progress under load", func(t *testing.T) {
		store := openHistory(t, 3)
		limit := uint64(1)
		stop := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			for {
				select {
				case <-stop:
					done <- nil
					return
				default:
				}
				if _, err := store.Block(g.Hash); err != nil {
					done <- err
					return
				}
			}
		}()
		defer func() {
			close(stop)
			check(t, <-done)
		}()
		for turn := range 64 {
			before := store.PruneStats()
			more, err := store.pruneStep(limit, true)
			check(t, err)
			after := store.PruneStats()
			if after.BlocksRemoved-before.BlocksRemoved+after.ReferencesMoved-before.ReferencesMoved+after.SegmentsFreed-before.SegmentsFreed > 1 {
				t.Fatal("multiple publications in one turn")
			}
			if turn < 2 {
				i := turn + 3
				var b block.Block
				check(t, b.UnmarshalBinary(frames[i]))
				check(t, store.Save(&b, views[i], views[i+1]))
				check(t, store.Activate(views[i].Tip(), views[i+1]))
				if after.BlocksRemoved != uint64(turn+1) || after.SegmentsFreed != 0 {
					t.Fatal("no logical progress during extensions", after)
				}
			}
			if !more {
				if after.BlocksRemoved != 4 || after.SegmentsFreed == 0 || after.LastProgress.IsZero() || after.Blocked == "" || len(store.dirty) != 0 {
					t.Fatal("protected tip or unfinished cleanup", after)
				}
				check(t, must(store.Restore()).Audit())
				return
			}
		}
		t.Fatal("pruning did not settle")
	})
	t.Run("fork during pruning", func(t *testing.T) {
		store := openHistory(t, 5)
		if !must(store.pruneStep(1, true)) {
			t.Fatal("missing continuation")
		}
		check(t, store.Activate(views[5].Tip(), views[3]))
		var b block.Block
		check(t, b.UnmarshalBinary(frames[4]))
		check(t, store.Save(&b, views[4], views[5]))
		check(t, store.prune(1, nil))
		for _, view := range views[3:] {
			if len(must(store.Block(view.Tip()))) == 0 {
				t.Fatal("lost protected history")
			}
		}
		if store.PruneStats().Blocked == "" {
			t.Fatal("missing protection diagnostic")
		}
		check(t, store.Resolve(b.Hash))
		check(t, store.prune(1, nil))
		if _, err := store.Block(b.Hash); !errors.Is(err, ErrMissing) {
			t.Fatal("resolved branch retained", err)
		}
		check(t, must(store.Restore()).Audit())
	})
	if s.Earliest() != 0 {
		t.Fatal("initial suffix")
	}
	generation := s.generation
	check(t, s.Activate(v.Tip(), views[2]))
	if _, err := s.ActiveHash(3); !errors.Is(err, ErrMissing) || generation != s.generation || len(s.alternatives) != 3 {
		t.Fatal("short rollback")
	}
	check(t, s.Close())
	s = must(Open(c, net))
	restored := must(s.Restore())
	check(t, restored.Audit())
	if !bytes.Equal(restored.Metadata(), views[2].Metadata()) || len(s.alternatives) != 3 {
		t.Fatal("rollback recovery")
	}
	check(t, s.Activate(restored.Tip(), v))
	if generation != s.generation || len(s.alternatives) != 0 {
		t.Fatal("short extension")
	}
	check(t, must(s.Restore()).Audit())
	limit := s.used - 1
	check(t, s.prune(limit, func() bool { return true }))
	if s.used != limit+1 {
		t.Fatal("ignored foreground")
	}
	// Interrupt immediately after a durable move, then reopen before cleanup.
	original := make(map[Hash]liveRecord)
	for id, r := range s.live {
		original[id] = r
	}
	moved := false
	check(t, s.prune(limit, func() bool {
		for id, r := range s.live {
			old := original[id]
			if old.body != r.body || len(r.undo) > 0 && old.undo[0] != r.undo[0] {
				moved = true
				return true
			}
		}
		return false
	}))
	if !moved || s.PruneStats().ReferencesMoved == 0 || s.cursor == nil {
		t.Fatal("no surviving record moved")
	}
	check(t, s.Close())
	s = must(Open(c, net))
	check(t, must(s.Restore()).Audit())
	for id, r := range s.live {
		raw := must(s.Block(id))
		if len(raw) == 0 || r.height > 0 && !bytes.Equal(raw, frames[r.height-1]) {
			t.Fatal("body lost after move")
		}
		if len(r.undo) > 0 && len(must(s.Undo(id))) == 0 {
			t.Fatal("undo lost after move")
		}
	}
	check(t, s.prune(limit, nil))
	earliest := s.Earliest()
	if earliest == 0 || earliest > v.Height() {
		t.Fatal("pruned suffix", earliest)
	}
	for i, id := range ids {
		_, err := s.Block(id)
		if (err == nil) != (uint64(i+1) >= earliest) {
			t.Fatal(i, err)
		}
	}
	if s.used > limit*9/10 {
		t.Fatal("budget")
	}
	if _, err := s.Block(ids[0]); !errors.Is(err, ErrMissing) {
		t.Fatal("old body", err)
	}
	if _, err := s.Undo(ids[0]); !errors.Is(err, ErrMissing) {
		t.Fatal("old undo", err)
	}
	if must(s.Record(ids[0])).Header.Height != 1 || must(s.ActiveHash(1)) != ids[0] {
		t.Fatal("header or height lost")
	}
	if len(must(s.Movements(pay))) != 2*(len(s.live)-1) {
		t.Fatal("index not pruned")
	}
	check(t, s.Close())
	c.PruneGiB = 0
	s = must(Open(c, net))
	if _, err := s.Block(ids[0]); !errors.Is(err, ErrMissing) {
		t.Fatal("pruning disabled restored history")
	}
	if s.Earliest() != earliest || must(s.Restore()).Tip() != v.Tip() {
		t.Fatal("recovery")
	}
	if must(v.Undo(must(s.Undo(v.Tip())))).Tip() != ids[3] {
		t.Fatal("undo")
	}
	for i := int(earliest) - 2; i >= 0; i-- {
		var b block.Block
		check(t, b.UnmarshalBinary(frames[i]))
		check(t, s.Save(&b, views[i], views[i+1]))
		if _, ok := s.alternatives[b.Hash]; ok {
			t.Fatal("active marked as alternative")
		}
	}
	usage := must(s.Usage())
	if usage.LiveBytes != s.used || usage.SegmentBytes < usage.LiveBytes {
		t.Fatal(usage)
	}
	if s.Earliest() != 0 || len(s.Pending()) != 0 {
		t.Fatal("rehydrated suffix")
	}
	// Simulate an interrupted generation build and a database from version one.
	check(t, s.db.Set(at('H'+1-s.generation, 1), []byte("partial"), pebble.Sync))
	fingerprint := must(s.get([]byte("network")))
	copy(fingerprint, "GLB5:1")
	check(t, s.db.Set([]byte("network"), fingerprint, pebble.Sync))
	for range 2 {
		check(t, s.Close())
		s = must(Open(c, net))
		if !bytes.Equal(must(s.Restore()).Metadata(), v.Metadata()) || s.Earliest() != 0 {
			t.Fatal("migration changed state")
		}
		if _, err := s.get(at('H'+1-s.generation, 1)); !errors.Is(err, ErrMissing) {
			t.Fatal("inactive generation retained")
		}
	}
	for _, hash := range []Hash{v.Tip(), g.Hash} {
		if len(must(s.Block(hash))) == 0 {
			t.Fatal("protected body")
		}
	}
}
