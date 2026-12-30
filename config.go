// Package node exposes the operational configuration and lifecycle of a Galben node.
package node

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"galben.org/node/internal/config"
)

// Config contains local resource and network settings, not consensus rules.
// Obtain a complete configuration with DefaultConfig before overriding fields.
type Config struct {
	DataDir                                          string
	PruneGiB, MempoolMiB, DBCacheMiB, MinFreeDiskGiB uint64
	TxIndex, AddressIndex                            bool
	MiningRefreshSeconds                             uint64
	Validation                                       ValidationConfig
	P2P                                              P2PConfig
}

// ValidationConfig controls local block admission and signature verification.
// SignatureWorkers is zero for automatic selection.
type ValidationConfig struct {
	MaxConcurrentBlockValidations int
	MaxPendingBlocks              int
	MaxPendingMemoryMiB           uint64
	SignatureWorkers              int
}

// P2PConfig controls the transport, peer limits and synchronization budgets.
type P2PConfig struct {
	ListenAddress                   string
	LocalOnly                       bool
	Port                            int
	MemoryMiB                       int
	UploadMiBPerSecond              int
	DownloadMiBPerSecond            int
	MaxPeers                        int
	MaxInbound                      int
	MaxOutbound                     int
	MinOutbound                     int
	MaxPeersPerIP                   int
	MaxOutboundPeersPerIPv4Subnet   int
	MaxOutboundPeersPerIPv6Subnet   int
	MaxKnownPeers                   int
	MaxSyncPeers                    int
	MaxConcurrentBlockDownloads     int
	MaxPendingHeaders               int
	MaxRequestRetries               int
	HeadersTimeoutSeconds           int
	BlockDownloadIdleTimeoutSeconds int
	BlockDownloadTimeoutSeconds     int
	MempoolSyncPeers                int
	MempoolSyncIntervalSeconds      int
	MaxConcurrentTxRequests         int
	TransactionTimeoutSeconds       int
	MempoolSync                     bool
}

// ErrDefaultDir indicates that the caller must supply a data directory.
var ErrDefaultDir = config.ErrDefaultDir

// DefaultConfig resolves platform defaults without opening files or sockets.
// On ErrDefaultDir the other settings are valid. Set DataDir before using the
// configuration.
func DefaultConfig() (Config, error) {
	c, err := config.Load(nil)
	if err != nil && !errors.Is(err, ErrDefaultDir) {
		return Config{}, err
	}
	return Config{
		DataDir:              c.DataDir,
		PruneGiB:             c.PruneGiB,
		MempoolMiB:           c.MempoolMiB,
		DBCacheMiB:           c.DBCacheMiB,
		MinFreeDiskGiB:       c.MinFreeDiskGiB,
		TxIndex:              c.TxIndex,
		AddressIndex:         c.AddressIndex,
		MiningRefreshSeconds: uint64(c.MiningRefresh / time.Second),
		Validation: ValidationConfig{
			MaxConcurrentBlockValidations: c.Validation.MaxConcurrentBlockValidations,
			MaxPendingBlocks:              c.Validation.MaxPendingBlocks,
			MaxPendingMemoryMiB:           c.Validation.MaxPendingBlocksMemory / config.MiB,
		},
		P2P: P2PConfig(c.P2P),
	}, err
}

// Validate checks the complete configuration without opening files or sockets.
func (c Config) Validate() error {
	_, err := c.internalConfig()
	return err
}

// Use the existing explicit loader to preserve its overflow checks and
// validation, including automatic signature worker selection.
func (c Config) internalConfig() (config.Config, error) {
	if c.DataDir == "" {
		return config.Config{}, fmt.Errorf("empty data directory")
	}
	// Internal storage-only configurations may omit P2P. A node cannot.
	if err := config.P2P(c.P2P).Validate(); err != nil {
		return config.Config{}, err
	}
	number := func(n uint64) string { return strconv.FormatUint(n, 10) }
	count := strconv.Itoa
	flag := strconv.FormatBool
	return config.Load(map[string]string{
		"GALBEN_DATA_DIR":                                c.DataDir,
		"GALBEN_PRUNE_GIB":                               number(c.PruneGiB),
		"GALBEN_MEMPOOL_MIB":                             number(c.MempoolMiB),
		"GALBEN_DB_CACHE_MIB":                            number(c.DBCacheMiB),
		"GALBEN_MIN_FREE_DISK_GIB":                       number(c.MinFreeDiskGiB),
		"GALBEN_TX_INDEX":                                flag(c.TxIndex),
		"GALBEN_ADDRESS_INDEX":                           flag(c.AddressIndex),
		"GALBEN_MINING_REFRESH_SECONDS":                  number(c.MiningRefreshSeconds),
		"GALBEN_MAX_CONCURRENT_VALIDATIONS":              count(c.Validation.MaxConcurrentBlockValidations),
		"GALBEN_MAX_PENDING_BLOCKS":                      count(c.Validation.MaxPendingBlocks),
		"GALBEN_MAX_PENDING_MEMORY_MIB":                  number(c.Validation.MaxPendingMemoryMiB),
		"GALBEN_SIGNATURE_WORKERS":                       count(c.Validation.SignatureWorkers),
		"GALBEN_P2P_LISTEN_ADDRESS":                      c.P2P.ListenAddress,
		"GALBEN_P2P_LOCAL_ONLY":                          flag(c.P2P.LocalOnly),
		"GALBEN_P2P_PORT":                                count(c.P2P.Port),
		"GALBEN_P2P_MEMORY_MIB":                          count(c.P2P.MemoryMiB),
		"GALBEN_P2P_UPLOAD_MIB_PER_SECOND":               count(c.P2P.UploadMiBPerSecond),
		"GALBEN_P2P_DOWNLOAD_MIB_PER_SECOND":             count(c.P2P.DownloadMiBPerSecond),
		"GALBEN_P2P_MAX_PEERS":                           count(c.P2P.MaxPeers),
		"GALBEN_P2P_MAX_INBOUND":                         count(c.P2P.MaxInbound),
		"GALBEN_P2P_MAX_OUTBOUND":                        count(c.P2P.MaxOutbound),
		"GALBEN_P2P_MIN_OUTBOUND":                        count(c.P2P.MinOutbound),
		"GALBEN_P2P_MAX_PEERS_PER_IP":                    count(c.P2P.MaxPeersPerIP),
		"GALBEN_P2P_MAX_OUTBOUND_PEERS_PER_IPV4_SUBNET":  count(c.P2P.MaxOutboundPeersPerIPv4Subnet),
		"GALBEN_P2P_MAX_OUTBOUND_PEERS_PER_IPV6_SUBNET":  count(c.P2P.MaxOutboundPeersPerIPv6Subnet),
		"GALBEN_P2P_MAX_KNOWN_PEERS":                     count(c.P2P.MaxKnownPeers),
		"GALBEN_P2P_MAX_SYNC_PEERS":                      count(c.P2P.MaxSyncPeers),
		"GALBEN_P2P_MAX_CONCURRENT_BLOCK_DOWNLOADS":      count(c.P2P.MaxConcurrentBlockDownloads),
		"GALBEN_P2P_MAX_PENDING_HEADERS":                 count(c.P2P.MaxPendingHeaders),
		"GALBEN_P2P_MAX_REQUEST_RETRIES":                 count(c.P2P.MaxRequestRetries),
		"GALBEN_P2P_HEADERS_TIMEOUT_SECONDS":             count(c.P2P.HeadersTimeoutSeconds),
		"GALBEN_P2P_BLOCK_DOWNLOAD_IDLE_TIMEOUT_SECONDS": count(c.P2P.BlockDownloadIdleTimeoutSeconds),
		"GALBEN_P2P_BLOCK_DOWNLOAD_TIMEOUT_SECONDS":      count(c.P2P.BlockDownloadTimeoutSeconds),
		"GALBEN_P2P_MEMPOOL_SYNC_PEERS":                  count(c.P2P.MempoolSyncPeers),
		"GALBEN_P2P_MEMPOOL_SYNC_INTERVAL_SECONDS":       count(c.P2P.MempoolSyncIntervalSeconds),
		"GALBEN_P2P_MAX_CONCURRENT_TX_REQUESTS":          count(c.P2P.MaxConcurrentTxRequests),
		"GALBEN_P2P_TRANSACTION_TIMEOUT_SECONDS":         count(c.P2P.TransactionTimeoutSeconds),
		"GALBEN_P2P_MEMPOOL_SYNC":                        flag(c.P2P.MempoolSync),
	})
}
