// Peer counts, storage and progress of the public diagnostics.

package node

import (
	"testing"

	"galben.org/node/internal/p2p/service"
)

func TestDiagnosticSummary(t *testing.T) {
	percent, speed, seconds := 12.5, 3.0, uint64(90)
	d := publicDiagnostics(service.Snapshot{
		PruneGiB: 5, Earliest: 1200,
		Synchronized: true,
		Estimate:     service.SyncEstimate{Percent: &percent, BlocksPerSecond: &speed, RemainingSeconds: &seconds},
		Peers: []service.PeerInfo{
			{ID: "in", Inbound: 2, Compatible: true},
			{ID: "out", Outbound: 1, Compatible: true},
			{ID: "both", Inbound: 1, Outbound: 1, Compatible: true},
			{ID: "pending", Outbound: 1},
		},
	})
	if d.PeerCounts != (PeerCounts{Connected: 3, Inbound: 1, Outbound: 2}) {
		t.Fatal("wrong counts", d.PeerCounts)
	}
	for i, want := range []string{"Inbound", "Outbound", "Outbound", "Outbound"} {
		if d.Peers[i].Direction != want {
			t.Fatal(d.Peers[i])
		}
	}
	if d.Storage != (StorageInfo{PruneGiB: 5, EarliestHeight: 1200}) {
		t.Fatal(d.Storage)
	}
	if p := d.Progress; *p.Percent != percent || *p.BlocksPerSecond != speed || *p.RemainingSeconds != seconds {
		t.Fatal(p)
	}
	if !d.Synchronized || publicDiagnostics(service.Snapshot{}).Synchronized {
		t.Fatal("wrong synchronization")
	}
	if p := publicDiagnostics(service.Snapshot{}).Progress; p.Percent != nil || p.BlocksPerSecond != nil || p.RemainingSeconds != nil {
		t.Fatal("unknown values published", p)
	}
}
