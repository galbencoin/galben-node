package disk

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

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
		v = next
		if i == 1 {
			check(t, s.Snapshot(v))
		}
	}
	limit := s.used - 1
	check(t, s.prune(limit, func() bool { return true }))
	if s.used != limit+1 {
		t.Fatal("ignored foreground")
	}
	check(t, s.prune(limit, nil))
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
	if must(s.Restore()).Tip() != v.Tip() || must(s.Checkpoint(3)).Height() != 2 {
		t.Fatal("recovery")
	}
	if must(v.Undo(must(s.Undo(v.Tip())))).Tip() != ids[3] {
		t.Fatal("undo")
	}
	for _, hash := range []Hash{v.Tip(), g.Hash} {
		if len(must(s.Block(hash))) == 0 {
			t.Fatal("protected body")
		}
	}
}
