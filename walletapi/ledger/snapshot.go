package ledger

import (
	"errors"

	"galben.org/node/internal/state"
	api "galben.org/node/walletapi"
)

// Snapshot pins the reads to the active state. The view is immutable, so new
// blocks do not affect the result.
func (a Adapter) Snapshot() (api.Backend, error) {
	return snapshot{a, a.Node.View()}, nil
}

// Issuances visits the genesis issuances with funds, in identifier order.
func (a Adapter) Issuances(visit func(api.ID, api.Amount) error) error {
	return issuances(a.Node.View(), visit)
}

// issuances visits the issuances with funds of a view.
func issuances(v *state.View, visit func(api.ID, api.Amount) error) error {
	var err error
	v.Reserves(func(id api.ID, amount api.Amount) bool {
		if amount != (api.Amount{}) {
			err = visit(id, amount)
		}
		return err == nil
	})
	return err
}

// EarliestHeight returns the first height whose block bodies are available.
func (a Adapter) EarliestHeight() (uint64, error) { return a.Node.Earliest(), nil }

// snapshot is an adapter whose reads use a fixed view. The embedded adapter
// supplies the operations that have no meaning in the past.
type snapshot struct {
	Adapter
	view *state.View
}

// The following methods replace those that read the active state.
func (s snapshot) Snapshot() (api.Backend, error)                   { return s, nil }
func (s snapshot) Tip() (api.Tip, error)                            { return tip(s.view) }
func (s snapshot) Account(a api.Address) (api.Account, error)       { return account(s.view, a) }
func (s snapshot) Reserve(id api.ID) (api.Amount, error)            { return reserve(s.view, id) }
func (s snapshot) Issuances(f func(api.ID, api.Amount) error) error { return issuances(s.view, f) }

// ActiveHash returns the hash of the block at a height of the pinned branch.
func (s snapshot) ActiveHash(height uint64) ([64]byte, error) {
	h, ok := s.view.Header(height)
	if !ok {
		return [64]byte{}, errors.New("height above the snapshot")
	}
	return h.Hash()
}

// Movements returns the complete history up to the pinned height.
func (s snapshot) Movements(address api.Address, visit func(api.Movement) error) error {
	return s.MovementsFrom(address, 0, visit)
}

// MovementsFrom reads the index of the active chain, which contains the pinned
// branch unless a reorganization replaces it. In that case it returns
// ErrChanged.
func (s snapshot) MovementsFrom(address api.Address, height uint64, visit func(api.Movement) error) error {
	var known uint64
	var hash [64]byte
	err := s.Adapter.MovementsFrom(address, height, func(m api.Movement) error {
		if m.Height > s.view.Height() {
			return errAbove
		}
		// Several movements often share the block.
		if m.Height != known || hash == [64]byte{} {
			var err error
			if hash, err = s.ActiveHash(m.Height); err != nil {
				return err
			}
			known = m.Height
		}
		if m.Block != hash {
			return api.ErrChanged
		}
		return visit(m)
	})
	if err != nil && !errors.Is(err, errAbove) {
		return err
	}
	// Without this check, movements of an abandoned branch could be missing.
	active, err := s.Adapter.ActiveHash(s.view.Height())
	if err != nil || active != s.view.Tip() {
		return errors.Join(api.ErrChanged, err)
	}
	return nil
}

// errAbove ends a scan at the first movement after the snapshot.
var errAbove = errors.New("movement above the snapshot")
