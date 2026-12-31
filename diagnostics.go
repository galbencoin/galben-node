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
//
// Direction is Outbound if this node opened any of the connections, and
// Inbound otherwise.
type PeerInfo struct {
	ID                string
	Connections       []ConnectionInfo
	Inbound, Outbound int
	Direction         string
	Compatible        bool
	AnnouncedHeight   *uint64
	AnnouncedTip      string
	Latency           time.Duration
	LatencyMeasured   bool
}

// PeerCounts adds up the compatible peers. Each one counts once, so Connected
// is the sum of the other two.
type PeerCounts struct{ Connected, Inbound, Outbound int }

// StorageInfo describes the retained history. EarliestHeight is the first
// block whose body is available from there to the tip.
type StorageInfo struct{ PruneGiB, EarliestHeight uint64 }

// SyncProgress contains local synchronization observations and remote claims.
// AnnouncedTargetHeight is only meaningful when Target is nonempty.
//
// The last three fields summarize it for a person, and are nil while unknown.
// Percent goes from 0 to 100, and only a synchronized node reaches 100. The speed
// is the average of the last minute. The target is a claim of the peers.
type SyncProgress struct {
	Target, Dependency                     string
	AnnouncedTargetHeight, ValidatedHeight uint64
	LinkedHeight, LocalHeight              uint64
	State, Error                           string
	Sources                                []string
	NextRetry                              time.Time
	Percent, BlocksPerSecond               *float64
	RemainingSeconds                       *uint64
}

// Diagnostics is a read-only snapshot. Hashes are hexadecimal, addresses are
// multiaddresses and latency is the last measured round-trip duration.
// Transport and ledger samples are independent, while the tip, height and
// mempool belong to the same local publication boundary.
//
// Synchronized reports whether the node has the current chain, as far as its
// compatible peers know. Without any, it is false. State is more detailed, but it
// also changes while a new block waits for its activation time.
type Diagnostics struct {
	Network, PeerID       string
	ProtocolVersion       int
	ListenAddresses       []string
	ChainID, Genesis, Tip string
	Height                uint64
	Mempool               MempoolStats
	State                 string
	Synchronized          bool
	Progress              SyncProgress
	Peers                 []PeerInfo
	PeerCounts            PeerCounts
	Storage               StorageInfo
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
		Mempool: MempoolStats(s.Chain.Mempool), State: string(s.State), Synchronized: s.Synchronized,
		Peers: make([]PeerInfo, 0, len(s.Peers)),
		Progress: SyncProgress{
			Target: hashText(s.Progress.Target), Dependency: hashText(s.Progress.Dependency),
			AnnouncedTargetHeight: s.Progress.TargetHeight, ValidatedHeight: s.Progress.ValidatedHeight,
			LinkedHeight: s.Progress.LinkedHeight, LocalHeight: s.Progress.LocalHeight,
			State: string(s.Progress.State), NextRetry: s.Progress.NextRetry,
			Sources: make([]string, 0, len(s.Progress.Sources)),
			Percent: s.Estimate.Percent, BlocksPerSecond: s.Estimate.BlocksPerSecond, RemainingSeconds: s.Estimate.RemainingSeconds,
		},
		Storage: StorageInfo{PruneGiB: s.PruneGiB, EarliestHeight: s.Earliest},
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
		info := PeerInfo{ID: p.ID, Inbound: p.Inbound, Outbound: p.Outbound, Direction: "Inbound", Compatible: p.Compatible,
			Latency: p.Latency, LatencyMeasured: p.LatencyMeasured, Connections: make([]ConnectionInfo, 0, len(p.Connections))}
		if p.Outbound != 0 {
			info.Direction = "Outbound"
		}
		if p.Compatible {
			height := p.AnnouncedHeight
			info.AnnouncedHeight = &height
			info.AnnouncedTip = hashText(p.AnnouncedTip)
			d.PeerCounts.Connected++
			if p.Outbound != 0 {
				d.PeerCounts.Outbound++
			} else {
				d.PeerCounts.Inbound++
			}
		}
		for _, c := range p.Connections {
			info.Connections = append(info.Connections, ConnectionInfo(c))
		}
		d.Peers = append(d.Peers, info)
	}
	return d
}
