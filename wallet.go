package node

import (
	"errors"

	"galben.org/node/internal/p2p"
	"galben.org/node/internal/p2p/service"
	"galben.org/node/internal/state"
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

// ErrRelayDeferred means that the local mempool holds the transaction, but it
// was not announced to any peer. Send the same bytes again to retry.
var ErrRelayDeferred = service.ErrRelayDeferred

// BroadcastTransaction admits a transaction locally and announces it to peers.
// It also accepts one that WalletBackend has already admitted, and returns the
// same admission errors as Submit. Without peers it waits a few seconds and
// returns ErrRelayDeferred.
func (n *Node) BroadcastTransaction(raw []byte) error {
	backend, err := n.WalletBackend()
	if err != nil {
		return err
	}
	if err := backend.Submit(raw); err != nil {
		return err
	}
	tx, err := api.Unmarshal(raw)
	if err != nil {
		return err
	}
	err = n.service.BroadcastTransaction(tx)
	n.logger.Debug("[node] Local transaction submitted", "bytes", len(raw), "relayed", err == nil)
	switch {
	case errors.Is(err, ErrRelayDeferred):
		return err
	case errors.Is(err, state.ErrHistory):
		// A confirmed transaction needs no announcement. Submit checks it.
		return backend.Submit(raw)
	case errors.Is(err, p2p.ErrInvalid):
		// The mempool holds the same payment with another signature.
		return errors.Join(api.ErrRejected, err)
	}
	return err
}

// CompiledWalletNetwork returns the configured network identity without opening
// storage, a node, or a transport. An unconfigured genesis is an error.
func CompiledWalletNetwork() (api.Network, error) {
	cfg, err := walletNetworkProfile()
	if err != nil {
		return api.Network{}, err
	}
	return api.Network{ChainID: cfg.ChainID, Genesis: cfg.GenesisBlockHash}, nil
}
