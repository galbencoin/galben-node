// Conversion between the public and the internal configuration.

package node

import (
	"runtime"
	"testing"
	"time"

	"galben.org/node/internal/config"
	"galben.org/node/internal/protocol"
)

func TestConfigConversion(t *testing.T) {
	want, err := config.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.Validation.SignatureWorkers != 0 {
		t.Fatal("default signature workers are not automatic")
	}
	got, err := c.internalConfig()
	if err != nil || got != want || got.Validation.MaxSignatureWorkers != runtime.GOMAXPROCS(0) {
		t.Fatal(got, want, err)
	}

	c.DataDir = t.TempDir()
	c.PruneGiB, c.MempoolMiB, c.DBCacheMiB, c.MinFreeDiskGiB = 5, 123, 43, 0
	c.TxIndex, c.AddressIndex = true, true
	c.MiningRefreshSeconds = 23
	c.Validation = ValidationConfig{MaxConcurrentBlockValidations: 3, MaxPendingBlocks: 37, MaxPendingMemoryMiB: 99, SignatureWorkers: 4}
	c.P2P = P2PConfig{
		ListenAddress:                   "127.0.0.1",
		LocalOnly:                       protocol.CompiledNetworkMode == protocol.TestNetwork,
		Port:                            28445,
		MemoryMiB:                       900,
		UploadMiBPerSecond:              8,
		DownloadMiBPerSecond:            16,
		MaxPeers:                        90,
		MaxInbound:                      51,
		MaxOutbound:                     23,
		MinOutbound:                     11,
		MaxPeersPerIP:                   3,
		MaxOutboundPeersPerIPv4Subnet:   4,
		MaxOutboundPeersPerIPv6Subnet:   5,
		MaxKnownPeers:                   800,
		MaxSyncPeers:                    6,
		MaxConcurrentBlockDownloads:     7,
		MaxPendingHeaders:               900,
		MaxRequestRetries:               9,
		HeadersTimeoutSeconds:           20,
		BlockDownloadIdleTimeoutSeconds: 40,
		BlockDownloadTimeoutSeconds:     800,
		MempoolSyncPeers:                12,
		MempoolSyncIntervalSeconds:      660,
		MaxConcurrentTxRequests:         13,
		TransactionTimeoutSeconds:       15,
		MempoolSync:                     false,
	}
	want.DataDir = c.DataDir
	want.PruneGiB, want.MempoolMiB, want.DBCacheMiB, want.MinFreeDiskGiB = 5, 123, 43, 0
	want.TxIndex, want.AddressIndex = true, true
	want.MiningRefresh = 23 * time.Second
	want.Validation.MaxConcurrentBlockValidations = 3
	want.Validation.MaxPendingBlocks = 37
	want.Validation.MaxPendingBlocksMemory = 99 * config.MiB
	want.Validation.MaxSignatureWorkers = 4
	want.P2P = config.P2P(c.P2P)
	got, err = c.internalConfig()
	if err != nil || got != want {
		t.Fatal(got, want, err)
	}
}
