package service

import (
	"context"
	"sync"
	"time"

	"galben.org/node/internal/block"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/p2p/compact"
	"galben.org/node/internal/p2p/gossip"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/transaction"
	"galben.org/node/internal/validation"
	"github.com/libp2p/go-libp2p/core/peer"
)

type frame struct {
	raw     []byte
	release func()
}

func (s *Service) sources(first peer.ID) []peer.ID {
	var ids []peer.ID
	if first != "" {
		ids = append(ids, first)
	}
	for _, r := range s.ranked() {
		if r.id != first {
			ids = append(ids, r.id)
		}
	}
	return ids
}

// fetch is also called under ledger locks. Never query the ledger from here.
func (s *Service) fetch(id p2p.Hash) ([]byte, error) {
	f, e := s.full(s.ctx, id, s.sources(""))
	if e != nil {
		return nil, e
	}
	f.release()
	return f.raw, nil
}
func (s *Service) full(ctx context.Context, id p2p.Hash, ids []peer.ID) (frame, error) {
	if len(ids) == 0 {
		return frame{}, p2p.ErrBusy
	}
	for i := 0; i <= s.cfg.MaxRequestRetries && ctx.Err() == nil; i++ {
		src := ids[i%len(ids)]
		select {
		case s.downloads <- struct{}{}:
		case <-ctx.Done():
			return frame{}, ctx.Err()
		}
		raw, free, e := s.host.Request(ctx, src, p2p.MessageGetBlock, id[:])
		<-s.downloads
		if e != nil {
			continue
		}
		var b block.Block
		if b.UnmarshalBinary(raw) == nil && b.Hash == id && b.CheckHash() == nil && (b.Header.Height == 0) == (id == s.net.GenesisBlockHash) {
			return frame{raw, free}, nil
		}
		free()
		s.host.Fault(src, 50)
	}
	return frame{}, p2p.ErrInvalid
}
func (s *Service) precheck(b *block.Block) bool {
	h := &b.Header
	return (h.Height != 1 || h.PreviousBlockHash == s.net.GenesisBlockHash) && b.CheckPreliminaryPoW(s.net.Consensus) == nil && identity.Verify(h.PublicKey, append(s.net.ChainID[:], b.Hash[:]...), identity.BlockContext, b.Signature) == nil
}
func (s *Service) fill(ctx context.Context, c *compact.Candidate, list []compact.Entry, ids []peer.ID) bool {
	if len(ids) == 0 {
		return false
	}
	ids = ids[:min(4, len(ids))]
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	page := 0
	for len(list) > 0 {
		batch := list[:min(len(list), p2p.MaxRequestedTransactions)]
		list = list[len(batch):]
		start := page
		page++
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			for i := 0; i < 3 && len(batch) > 0 && ctx.Err() == nil; i++ {
				id := ids[(start+i)%len(ids)]
				raw, free, e := s.host.Request(ctx, id, p2p.MessageGetBlockTxs, compact.Request(c.Block.Hash, batch))
				if e != nil {
					continue
				}
				data, e := compact.ParseResponse(raw, c.Block.Hash, batch)
				if e != nil {
					free()
					s.host.Fault(id, 30)
					continue
				}
				var left []compact.Entry
				for _, entry := range batch {
					if b, ok := data[entry.Index]; ok {
						c.Parts[entry.Index] = b
					} else {
						left = append(left, entry)
					}
				}
				free()
				batch = left
			}
		}()
	}
	wg.Wait()
	for _, e := range c.Missing {
		if c.Parts[e.Index] == nil {
			return false
		}
	}
	return true
}
func (s *Service) reconstruct(ctx context.Context, c *compact.Candidate, ids []peer.ID) (frame, error) {
	select {
	case s.reconstructions <- struct{}{}:
	case <-ctx.Done():
		return frame{}, ctx.Err()
	}
	defer func() { <-s.reconstructions }()
	// Reserve both the retained transaction bytes and the assembled frame.
	const maxEntry = transaction.BatchTransferBaseSize + transaction.MaxRecipientsPerTransaction*transaction.RecipientSize
	cost := 2 * min(block.MaxBlockSize, len(c.Parts)*(maxEntry+4)+block.FixedSize)
	if s.host.Memory.Take(cost) {
		var missing []compact.Entry
		for _, e := range c.Missing {
			c.Parts[e.Index] = s.Ledger.Match(e.ID)
			if c.Parts[e.Index] == nil {
				missing = append(missing, e)
			}
		}
		if len(missing)*2 <= len(c.Parts) && s.fill(ctx, c, missing, ids) {
			raw, e := c.Assemble(s.net.ChainID)
			if e != nil && len(missing) < len(c.Missing) {
				for _, entry := range c.Missing {
					c.Parts[entry.Index] = nil
				}
				if s.fill(ctx, c, c.Missing, ids) {
					raw, e = c.Assemble(s.net.ChainID)
				}
			}
			if e == nil {
				return frame{raw, func() { s.host.Memory.Release(cost) }}, nil
			}
		}
		c.Parts = nil
		s.host.Memory.Release(cost)
	}
	return s.full(ctx, c.Block.Hash, ids)
}
func (s *Service) recent(ctx context.Context, id p2p.Hash, ids []peer.ID) (frame, error) {
	if len(ids) > 0 && id != s.net.GenesisBlockHash {
		b, free, e := s.host.Request(ctx, ids[0], p2p.MessageGetCompactBlock, id[:])
		if e == nil {
			c, e := compact.Decode(b)
			if e == nil && c.Block.Hash == id && s.precheck(&c.Block) {
				defer free()
				return s.reconstruct(ctx, c, ids)
			}
			free()
			s.host.Fault(ids[0], 30)
		}
	}
	return s.full(ctx, id, ids)
}
func (s *Service) validate(ctx context.Context, src peer.ID, k byte, b []byte) bool {
	if !s.host.Memory.Take(len(b)) {
		return false
	}
	defer s.host.Memory.Release(len(b))
	if k == p2p.MessageTx {
		ok, _ := s.admit(b, nil)
		return ok
	}
	a := s.Ledger.Arrival()
	c, e := compact.Decode(b)
	if e != nil || !s.precheck(&c.Block) {
		return false
	}
	id, h := c.Block.Hash, c.Block.Header
	s.mu.Lock()
	if time.Since(s.seen[id]) < 30*time.Minute {
		s.mu.Unlock()
		return false
	}
	s.mu.Unlock()
	if _, e := s.Ledger.Record(id); e == nil {
		return false
	}
	parent, e := s.Ledger.Record(h.PreviousBlockHash)
	if e != nil {
		if !s.recoverParents(ctx, src, h) {
			s.signal()
			return false
		}
		parent, e = s.Ledger.Record(h.PreviousBlockHash)
	}
	if e != nil || parent.Header.Height != h.Height-1 {
		return false
	}
	timing, e := protocol.BlockInterval(block.MinimumBlockInterval).CheckBlock(h.Timestamp, h.ActivationTimestamp, parent.Header.ActivationTimestamp, s.Ledger.Now())
	if e != nil {
		return false
	}
	if timing != protocol.PendingValidation {
		s.Ledger.ReserveArrival(h, id, a)
	}
	f, e := s.reconstruct(ctx, c, s.sources(src))
	if e != nil {
		return false
	}
	defer f.release()
	r := s.Ledger.Submit(f.raw)
	if r.Status == validation.Invalid {
		s.Ledger.Cancel(h, id)
	}
	if r.Status != validation.Valid && r.Status != validation.PendingActivation {
		return false
	}
	s.mu.Lock()
	for hash, when := range s.seen {
		if time.Since(when) >= 30*time.Minute {
			delete(s.seen, hash)
		}
	}
	if len(s.seen) < 4096 {
		s.seen[id] = time.Now()
	}
	s.mu.Unlock()
	return true
}

// BroadcastBlock only announces a locally validated frame.
func (s *Service) BroadcastBlock(id p2p.Hash) error {
	cost := s.Ledger.FrameSize(id)
	if cost == 0 {
		return p2p.ErrInvalid
	}
	if !s.host.Memory.Take(cost) {
		return p2p.ErrBusy
	}
	defer s.host.Memory.Release(cost)
	raw, e := s.Ledger.Frame(id)
	if e != nil {
		return e
	}
	b, e := compact.Encode(raw)
	if e != nil {
		return e
	}
	return gossip.Publish(s.ctx, s.topics.Block, b)
}
