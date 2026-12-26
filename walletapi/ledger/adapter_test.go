package ledger

import api "galben.org/node/walletapi"

// Check the concrete adapter without adding a dependency on the wallet module.
var _ interface {
	Tip() (api.Tip, error)
	Account(api.Address) (api.Account, error)
	Reserve(api.ID) (api.Amount, error)
	ActiveHash(uint64) ([64]byte, error)
	Movements(api.Address, func(api.Movement) error) error
	Pending(func([]byte) error) error
	Submit([]byte) error
} = Adapter{}
