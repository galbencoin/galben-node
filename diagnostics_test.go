// Conversion of the peer diagnostics.

package node

import (
	"testing"
	"time"

	"galben.org/node/internal/p2p"
	"galben.org/node/internal/p2p/service"
)

func TestDiagnosticPeerConversion(t *testing.T) {
	s := service.Snapshot{
		PeerID: "local", ListenAddresses: []string{"local-address"},
		Peers: []service.PeerInfo{
			{ID: "pending", Inbound: 1, Connections: []service.ConnectionInfo{{Direction: "Inbound", RemoteAddress: "remote"}}},
			{ID: "accepted", Outbound: 1, Compatible: true, AnnouncedTip: p2p.Hash{1},
				Latency: time.Millisecond, LatencyMeasured: true},
		},
	}
	d := publicDiagnostics(s)
	if d.Peers[0].Compatible || d.Peers[0].AnnouncedHeight != nil || d.Peers[0].AnnouncedTip != "" ||
		d.Peers[0].LatencyMeasured || !d.Peers[1].Compatible || d.Peers[1].AnnouncedHeight == nil ||
		*d.Peers[1].AnnouncedHeight != 0 || d.Peers[1].AnnouncedTip != hashText(p2p.Hash{1}) ||
		d.Peers[1].Latency != time.Millisecond || !d.Peers[1].LatencyMeasured {
		t.Fatal(d.Peers)
	}
	d.ListenAddresses[0] = "changed"
	d.Peers[0].Connections[0].RemoteAddress = "changed"
	*d.Peers[1].AnnouncedHeight = 999
	again := publicDiagnostics(s)
	if again.ListenAddresses[0] == "changed" || again.Peers[0].Connections[0].RemoteAddress == "changed" ||
		*again.Peers[1].AnnouncedHeight != 0 {
		t.Fatal("snapshot did not own its values")
	}
}
