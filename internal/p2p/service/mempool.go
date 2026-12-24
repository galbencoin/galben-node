package service

import (
	"context"
	"sync"
	"time"

	"galben.org/node/internal/identity"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/p2p/gossip"
	"galben.org/node/internal/transaction"
	"galben.org/node/internal/validation"
	"github.com/libp2p/go-libp2p/core/peer"
	"golang.org/x/time/rate"
)

func (s *Service) admit(raw []byte, expected *p2p.ID) (bool, error) {
	tx, e := transaction.Unmarshal(raw)
	if e != nil || !p2p.Individual(tx.TypeCode()) {
		return false, p2p.ErrInvalid
	}
	if expected != nil {
		ctx := transaction.Context{ChainID: s.net.ChainID}
		id, e := ctx.Hash(tx)
		if e != nil || id != *expected {
			return false, p2p.ErrInvalid
		}
	}
	r := s.Ledger.Add(tx)
	if r.Status == validation.PendingFunding {
		var a identity.Address
		switch t := tx.(type) {
		case *transaction.Transfer:
			a = identity.DeriveAddress(t.SenderPublicKey)
		case *transaction.BatchTransfer:
			a = identity.DeriveAddress(t.SenderPublicKey)
		default:
			return false, nil
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.pending[a] == nil {
			if len(s.pending) >= 4096 {
				for k, v := range s.pending {
					if v.Tokens() >= 4 {
						delete(s.pending, k)
					}
				}
				if len(s.pending) >= 4096 {
					return false, nil
				}
			}
			s.pending[a] = rate.NewLimiter(1, 4)
		}
		return s.pending[a].Allow() && s.relay.AllowN(time.Now(), len(raw)), nil
	}
	return r.Status == validation.Valid, r.Err
}
func (s *Service) BroadcastTransaction(tx transaction.Transaction) error {
	raw, e := transaction.Marshal(tx)
	if e != nil {
		return e
	}
	ok, e := s.admit(raw, nil)
	if !ok {
		return e
	}
	return gossip.Publish(s.ctx, s.topics.Tx, raw)
}
func (s *Service) syncPool(list []remote) {
	s.mu.Lock()
	if !s.cfg.MempoolSync || time.Since(s.lastPool) < time.Duration(s.cfg.MempoolSyncIntervalSeconds)*time.Second {
		s.mu.Unlock()
		return
	}
	s.lastPool = time.Now()
	s.mu.Unlock()
	for _, r := range list[:min(len(list), s.cfg.MempoolSyncPeers)] {
		if s.ctx.Err() != nil {
			return
		}
		s.poolFrom(r.id)
	}
}
func (s *Service) poolFrom(id peer.ID) {
	ctx, cancel := context.WithTimeout(s.ctx, time.Duration(s.cfg.MempoolSyncIntervalSeconds)*time.Second)
	defer cancel()
	var cursor []byte
	limit := rate.NewLimiter(90, 8)
	pages := rate.NewLimiter(9, 1)
	for s.allowed(id) && ctx.Err() == nil {
		if pages.Wait(ctx) != nil {
			return
		}
		b, done, e := s.host.Request(ctx, id, p2p.MessageGetMempool, cursor)
		if e != nil {
			return
		}
		ids, e := p2p.ParsePage(b, cursor)
		done()
		if e != nil {
			s.host.Fault(id, 30)
			return
		}
		var group sync.WaitGroup
		for _, hash := range ids {
			if s.Ledger.PoolRaw(hash) != nil {
				continue
			}
			if limit.Wait(ctx) != nil {
				break
			}
			select {
			case s.requests <- struct{}{}:
			case <-ctx.Done():
				group.Wait()
				return
			}
			group.Add(1)
			go func() {
				defer group.Done()
				defer func() { <-s.requests }()
				raw, free, e := s.host.Request(ctx, id, p2p.MessageGetTx, hash[:])
				if e != nil {
					return
				}
				defer free()
				ok, e := s.admit(raw, &hash)
				if e == p2p.ErrInvalid {
					s.host.Fault(id, 30)
					return
				}
				if ok {
					gossip.Publish(ctx, s.topics.Tx, raw)
				}
			}()
		}
		group.Wait()
		if len(ids) < p2p.MaxMempoolIDsPerMessage {
			return
		}
		cursor = ids[len(ids)-1][:]
	}
}
