package walletapi

import "errors"

// ErrHistoryIndex reports that the node does not keep the indexes that the
// history needs.
var ErrHistoryIndex = errors.New("wallet history index is disabled")

// ErrRejected reports a transaction that the node evaluated and did not
// accept.
var ErrRejected = errors.New("transaction rejected")

// ErrUndetermined means that the timestamp is already used and the node cannot
// tell whether this transaction or a later one was confirmed. It is not a
// rejection. Synchronize the history before paying again.
var ErrUndetermined = errors.New("transaction outcome undetermined")

// Network identifies a chain by its chain ID and genesis hash.
type Network struct {
	ChainID [32]byte
	Genesis [64]byte
}

// Tip describes the active tip of a network.
type Tip struct {
	Network Network
	Height uint64
	Hash [64]byte
}

// Account describes one address at the active tip. NextBlock is the amount that
// a transaction in the next block can use: Available plus the deposits and
// rewards released by then. A backend can leave it at zero.
type Account struct {
	Available, Locked, Immature Amount
	LastTransfer, LastWithdrawal uint64
	NextBlock Amount
}

// Movement is a confirmed transaction that affects an address. Raw contains
// its complete encoding.
type Movement struct {
	ID ID
	Height uint64
	Block [64]byte
	Raw []byte
}

// Backend reads one active network and admits local transactions.
// It is valid while its owning node remains open.
type Backend interface {
	Tip() (Tip, error)
	Account(Address) (Account, error)
	Reserve(ID) (Amount, error)
	ActiveHash(uint64) ([64]byte, error)
	Movements(Address, func(Movement) error) error
	Submit([]byte) error
}

// ErrChanged reports that the active chain left the state that a query was
// reading. Repeat the whole query.
var ErrChanged = errors.New("active chain changed during the query")

// The following interfaces are optional. A wallet detects each one with a type
// assertion.

// SnapshotBackend pins every read to one immutable view of the chain. Submit
// and the optional mempool still use the current state.
type SnapshotBackend interface {
	Snapshot() (Backend, error)
}

// GenesisBackend lists the genesis issuances that still hold funds.
type GenesisBackend interface {
	Issuances(visit func(ID, Amount) error) error
}

// HistoryBackend returns the first height whose block bodies are available. It
// is zero if the history is complete.
type HistoryBackend interface {
	EarliestHeight() (uint64, error)
}

// RangeBackend reads the movements of an address from a height, so that a
// wallet does not read its whole history again after each block.
type RangeBackend interface {
	MovementsFrom(address Address, height uint64, visit func(Movement) error) error
}
