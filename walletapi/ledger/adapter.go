// Package ledger connects a local Galben ledger to the wallet backend.
package ledger

import (
	"errors"
	"fmt"

	core "galben.org/node/internal/ledger"
	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/transaction"
	"galben.org/node/internal/validation"
	api "galben.org/node/walletapi"
)

// Ledger is an alias that lets the host name the type.
type Ledger = core.Ledger

// Adapter implements walletapi.Backend with the ledger of a running node.
type Adapter struct{ Node *Ledger }

// The adapter also implements every optional interface.
var _ interface {
	api.Backend
	api.SnapshotBackend
	api.GenesisBackend
	api.HistoryBackend
	api.RangeBackend
} = Adapter{}

// Tip returns the active network and tip.
func (a Adapter) Tip() (api.Tip, error) { return tip(a.Node.View()) }

// tip describes the position of a view.
func tip(v *state.View) (api.Tip, error) {
	cfg := v.Config()
	return api.Tip{Network: api.Network{ChainID: cfg.ChainID, Genesis: cfg.GenesisBlockHash}, Height: v.Height(), Hash: v.Tip()}, nil
}

// Account returns balances and history from a single view of the state.
func (a Adapter) Account(address api.Address) (api.Account, error) {
	return account(a.Node.View(), address)
}

// account reads one address in a view.
func account(v *state.View, address api.Address) (api.Account, error) {
	x := v.Account(address)
	t, _ := v.TransferHistory(address)
	w, _ := v.WithdrawalHistory(address)
	next, err := api.FromUnits(v.NextFunds(address))
	if err != nil {
		return api.Account{}, err
	}
	return api.Account{Available: x.AvailableBalance, Locked: x.LockedBalance, Immature: x.ImmatureBalance, LastTransfer: t.Timestamp, LastWithdrawal: w.Timestamp, NextBlock: next}, nil
}

// Reserve returns the units left in a genesis issuance.
func (a Adapter) Reserve(id api.ID) (api.Amount, error) { return reserve(a.Node.View(), id) }

// reserve reads one issuance in a view.
func reserve(v *state.View, id api.ID) (api.Amount, error) {
	x, ok := v.Reserve(id)
	if !ok {
		return x, errors.New("unknown genesis issuance")
	}
	return x, nil
}

// ActiveHash returns the hash of the active block at a height.
func (a Adapter) ActiveHash(height uint64) ([64]byte, error) {
	return a.Node.ActiveHash(height)
}

// The history can change between two reads.
const movementAttempts = 8

// Movements restarts if the history changes during the scan, so visit can
// receive a movement twice. Compare the tip before and after the call.
func (a Adapter) Movements(address api.Address, visit func(api.Movement) error) error {
	return a.MovementsFrom(address, 0, visit)
}

// MovementsFrom is Movements without those below a height. If only new blocks
// arrive, it continues from the last movement instead of starting again.
func (a Adapter) MovementsFrom(address api.Address, height uint64, visit func(api.Movement) error) error {
	from := height
	var err error
	for attempt := 0; attempt < movementAttempts; attempt++ {
		var last api.Movement
		err = a.movements(address, from, func(m api.Movement) error {
			last = api.Movement{Height: m.Height, Block: m.Block}
			return visit(m)
		})
		if !errors.Is(err, errHistoryChanged) {
			break
		}
		// While the last block is active, so are all the earlier ones.
		if hash, e := a.Node.ActiveHash(last.Height); e != nil || hash != last.Block {
			from = height
		} else if last.Height > from {
			from, attempt = last.Height, 0
		}
	}
	return err
}

// errHistoryChanged tells MovementsFrom to try again.
var errHistoryChanged = fmt.Errorf("%w: movement history", api.ErrChanged)

// movements goes through the history once, page by page.
func (a Adapter) movements(address api.Address, height uint64, visit func(api.Movement) error) error {
	var cursor *disk.MovementCursor
	for {
		rows, next, err := a.Node.MovementsPageFrom(address, height, cursor, 128)
		if err != nil {
			if errors.Is(err, disk.ErrIndex) {
				return errors.Join(api.ErrHistoryIndex, err)
			}
			if errors.Is(err, disk.ErrCursorExpired) {
				return errors.Join(errHistoryChanged, err)
			}
			return err
		}
		for _, row := range rows {
			tx, err := a.Node.Transaction(row.ID)
			if err != nil {
				if errors.Is(err, disk.ErrIndex) {
					return errors.Join(api.ErrHistoryIndex, err)
				}
				if errors.Is(err, disk.ErrMissing) {
					// The block of this row left the active chain after the page was read.
					return errors.Join(errHistoryChanged, err)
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
	// A closed ledger has not evaluated the transaction, and a timestamp ahead
	// of the clock can be accepted later.
	if errors.Is(r.Err, disk.ErrClosed) || errors.Is(r.Err, transaction.ErrTimestamp) {
		return r.Err
	}
	if errors.Is(r.Err, state.ErrHistory) {
		return a.confirmed(tx, r.Err)
	}
	if r.Status == validation.Invalid {
		return errors.Join(api.ErrRejected, r.Err)
	}
	if r.Err != nil {
		return r.Err
	}
	return errors.New("transaction not admitted")
}

// confirmed accepts a retry of a transaction that is already in the active
// chain. Any other one with a used timestamp has an unknown outcome, because
// the index can be disabled or pruned.
func (a Adapter) confirmed(tx api.Transaction, cause error) error {
	ctx := api.Context{ChainID: a.Node.View().Config().ChainID}
	id, err := ctx.Hash(tx)
	if err != nil {
		return err
	}
	_, err = a.Node.Transaction(id)
	if errors.Is(err, disk.ErrIndex) || errors.Is(err, disk.ErrMissing) {
		return errors.Join(api.ErrUndetermined, cause)
	}
	return err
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
