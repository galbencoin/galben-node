package walletapi

import "errors"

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
