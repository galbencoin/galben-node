package walletapi

import "errors"

var ErrHistoryIndex = errors.New("wallet history index is disabled")

var ErrRejected = errors.New("transaction rejected")

type Network struct {
	ChainID [32]byte
	Genesis [64]byte
}

type Tip struct {
	Network Network
	Height uint64
	Hash [64]byte
}

type Account struct {
	Available, Locked, Immature Amount
	LastTransfer, LastWithdrawal uint64
}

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
