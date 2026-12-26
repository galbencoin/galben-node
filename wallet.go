package node

import (
	"errors"

	api "galben.org/node/walletapi"
	"galben.org/node/walletapi/ledger"
)

// WalletBackend returns an adapter to the already open node ledger.
// The caller must finish using the backend before closing the node.
func (n *Node) WalletBackend() (api.Backend, error) {
	if n == nil {
		return nil, errors.New("node unavailable")
	}
	n.miningMu.Lock()
	defer n.miningMu.Unlock()
	if n.closing || n.service == nil || n.service.Ledger == nil {
		return nil, errors.New("node unavailable")
	}
	return ledger.Adapter{Node: n.service.Ledger}, nil
}
