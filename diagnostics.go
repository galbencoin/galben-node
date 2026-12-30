package node

import (
	"encoding/hex"
	"time"

	"galben.org/node/internal/p2p"
	"galben.org/node/internal/p2p/service"
	"galben.org/node/internal/protocol"
)

// ProtocolVersion is the compiled major version of the P2P protocol.
const ProtocolVersion = p2p.ProtocolVersion

// CompiledNetwork identifies the selected consensus profile without opening it.
func CompiledNetwork() string {
	if protocol.CompiledNetworkMode == protocol.TestNetwork {
		return "testnet"
	}
	return "mainnet"
}

// MempoolStats summarizes the local pool. PendingBytes belongs to transfers
// that wait for funds.
type MempoolStats struct {
	Transactions            int
	UsedBytes, PendingBytes uint64
	Revision                uint64
}

// ConnectionInfo describes one transport connection.
type ConnectionInfo struct {
	Direction     string
	RemoteAddress string
}

// PeerInfo describes transport connections to one peer. Compatible means
// that the status exchange accepted the peer's chain ID and genesis.
// An absent AnnouncedHeight means no accepted status, not height zero.
type PeerInfo struct {
	ID                string
	Connections       []ConnectionInfo
	Inbound, Outbound int
	Compatible        bool
	AnnouncedHeight   *uint64
	AnnouncedTip      string
	Latency           time.Duration
	LatencyMeasured   bool
}

// SyncProgress contains local synchronization observations and remote claims.
// AnnouncedTargetHeight is only meaningful when Target is nonempty.
type SyncProgress struct {
	Target, Dependency                     string
	AnnouncedTargetHeight, ValidatedHeight uint64
	LinkedHeight, LocalHeight              uint64
	State, Error                           string
	Sources                                []string
	NextRetry                              time.Time
}

// Diagnostics is a read-only snapshot. Hashes are hexadecimal, addresses are
// multiaddresses and latency is the last measured round-trip duration.
// Transport and ledger samples are independent, while the tip, height and
// mempool belong to the same local publication boundary.
type Diagnostics struct {
	Network, PeerID       string
	ProtocolVersion       int
	ListenAddresses       []string
	ChainID, Genesis, Tip string
	Height                uint64
	Mempool               MempoolStats
	State                 string
	Progress              SyncProgress
	Peers                 []PeerInfo
	MaintenanceError      string
}

// hashText returns an empty text for a missing hash.
func hashText(hash [64]byte) string {
	if hash == [64]byte{} {
		return ""
	}
	return hex.EncodeToString(hash[:])
}

// Diagnostics returns independent copies; it is safe during shutdown.
func (n *Node) Diagnostics() Diagnostics {
	return publicDiagnostics(n.service.Snapshot())
}

// publicDiagnostics converts the internal snapshot to types that external
// modules can use.
func publicDiagnostics(s service.Snapshot) Diagnostics {
	d := Diagnostics{
		Network: CompiledNetwork(), ProtocolVersion: ProtocolVersion, PeerID: s.PeerID,
		ListenAddresses: append([]string{}, s.ListenAddresses...),
		ChainID:         hex.EncodeToString(s.ChainID[:]), Genesis: hashText(s.Genesis),
		Tip: hashText(s.Chain.Tip), Height: s.Chain.Height,
		Mempool: MempoolStats(s.Chain.Mempool), State: string(s.State),
		Peers: make([]PeerInfo, 0, len(s.Peers)),
		Progress: SyncProgress{
			Target: hashText(s.Progress.Target), Dependency: hashText(s.Progress.Dependency),
			AnnouncedTargetHeight: s.Progress.TargetHeight, ValidatedHeight: s.Progress.ValidatedHeight,
			LinkedHeight: s.Progress.LinkedHeight, LocalHeight: s.Progress.LocalHeight,
			State: string(s.Progress.State), NextRetry: s.Progress.NextRetry,
			Sources: make([]string, 0, len(s.Progress.Sources)),
		},
	}
	if s.MaintenanceError != nil {
		d.MaintenanceError = s.MaintenanceError.Error()
	}
	if s.Progress.Err != nil {
		d.Progress.Error = s.Progress.Err.Error()
	}
	for _, id := range s.Progress.Sources {
		d.Progress.Sources = append(d.Progress.Sources, id.String())
	}
	for _, p := range s.Peers {
		info := PeerInfo{ID: p.ID, Inbound: p.Inbound, Outbound: p.Outbound, Compatible: p.Compatible,
			Latency: p.Latency, LatencyMeasured: p.LatencyMeasured, Connections: make([]ConnectionInfo, 0, len(p.Connections))}
		if p.Compatible {
			height := p.AnnouncedHeight
			info.AnnouncedHeight = &height
			info.AnnouncedTip = hashText(p.AnnouncedTip)
		}
		for _, c := range p.Connections {
			info.Connections = append(info.Connections, ConnectionInfo(c))
		}
		d.Peers = append(d.Peers, info)
	}
	return d
}
