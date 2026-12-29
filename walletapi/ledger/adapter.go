// Package ledger connects a local Galben ledger to the wallet backend.
package ledger

import (
	"errors"

	core "galben.org/node/internal/ledger"
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/validation"
	api "galben.org/node/walletapi"
)

type Ledger = core.Ledger
type Adapter struct{ Node *Ledger }

func (a Adapter) Tip() (api.Tip, error) {
	v := a.Node.View()
	cfg := v.Config()
	return api.Tip{Network: api.Network{ChainID: cfg.ChainID, Genesis: cfg.GenesisBlockHash}, Height: v.Height(), Hash: v.Tip()}, nil
}

func (a Adapter) Account(address api.Address) (api.Account, error) {
	v := a.Node.View()
	x := v.Account(address)
	t, _ := v.TransferHistory(address)
	w, _ := v.WithdrawalHistory(address)
	return api.Account{Available: x.AvailableBalance, Locked: x.LockedBalance, Immature: x.ImmatureBalance, LastTransfer: t.Timestamp, LastWithdrawal: w.Timestamp}, nil
}

func (a Adapter) Reserve(id api.ID) (api.Amount, error) {
	x, ok := a.Node.View().Reserve(id)
	if !ok {
		return x, errors.New("unknown genesis issuance")
	}
	return x, nil
}

func (a Adapter) ActiveHash(height uint64) ([64]byte, error) {
	return a.Node.ActiveHash(height)
}

func (a Adapter) Movements(address api.Address, visit func(api.Movement) error) error {
	var cursor *disk.MovementCursor
	for {
		rows, next, err := a.Node.MovementsPage(address, cursor, 128)
		if err != nil {
			if errors.Is(err, disk.ErrIndex) {
				return errors.Join(api.ErrHistoryIndex, err)
			}
			return err
		}
		for _, row := range rows {
			tx, err := a.Node.Transaction(row.ID)
			if err != nil {
				if errors.Is(err, disk.ErrIndex) {
					return errors.Join(api.ErrHistoryIndex, err)
				}
				return err
			}
			raw, err := api.Marshal(tx)
			if err != nil {
				return err
			}
			if err := visit(api.Movement{ID: row.ID, Height: row.Height, Block: row.Block, Raw: raw}); err != nil {
				return err
			}
		}
		if next == nil {
			return nil
		}
		cursor = next
	}
}

// Submit performs local mempool admission. The host owns network relay.
func (a Adapter) Submit(raw []byte) error {
	tx, err := api.Unmarshal(raw)
	if err != nil {
		return err
	}
	r := a.Node.Add(tx)
	if r.Status == validation.Valid || r.Status == validation.PendingFunding || r.Status == validation.Duplicate {
		return nil
	}
	// A closed ledger has not evaluated the transaction.
	if errors.Is(r.Err, disk.ErrClosed) {
		return r.Err
	}
	if r.Status == validation.Invalid {
		return errors.Join(api.ErrRejected, r.Err)
	}
	if r.Err != nil {
		return r.Err
	}
	return errors.New("transaction not admitted")
}

// Pending visits an immutable snapshot of the local mempool.
func (a Adapter) Pending(visit func([]byte) error) error {
	txs, err := a.Node.Transactions()
	if err != nil {
		return err
	}
	for _, tx := range txs {
		raw, err := api.Marshal(tx)
		if err != nil {
			return err
		}
		if err = visit(raw); err != nil {
			return err
		}
	}
	return nil
}
