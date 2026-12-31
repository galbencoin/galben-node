package node

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"galben.org/node/internal/block"
	"galben.org/node/internal/ledger"
	"galben.org/node/internal/p2p/service"
	"galben.org/node/internal/storage/blockfile"
	"galben.org/node/internal/storage/disk"
)

// Node owns a single P2P service and its ledger.
type Node struct {
	service               *service.Service
	done                  chan struct{}
	once                  sync.Once
	closeErr              error
	dataDir               string
	localOnly             bool
	miningMu              sync.Mutex
	miningOpened, closing bool
	stopped               chan struct{}
	stopErr               error
	logger                *slog.Logger
}

// Open starts the compiled network with the supplied local configuration.
// The optional clock returns Unix seconds; nil uses the system clock.
// Cancelling ctx initiates shutdown; Close waits for the result.
func Open(ctx context.Context, c Config, clock func() uint64) (*Node, error) {
	return OpenWithLogger(ctx, c, clock, nil)
}

// OpenWithLogger starts the node with an optional diagnostic logger.
func OpenWithLogger(ctx context.Context, c Config, clock func() uint64, logger *slog.Logger) (*Node, error) {
	return OpenWithBootstrap(ctx, c, clock, logger, nil)
}

// NormalizeBootstrap validates and deduplicates explicit testnet seeds
// without opening a node or changing local configuration.
func NormalizeBootstrap(c P2PConfig, addresses []string) ([]string, error) {
	return service.NormalizeBootstrap(c, addresses)
}

// OpenWithBootstrap starts a node with optional explicit testnet seeds.
func OpenWithBootstrap(ctx context.Context, c Config, clock func() uint64, logger *slog.Logger, addresses []string) (*Node, error) {
	return OpenWithDiscovery(ctx, c, clock, logger, addresses, false)
}

// ValidateMDNS validates optional LAN discovery without opening a node.
func ValidateMDNS(c P2PConfig, enabled bool) error {
	return service.ValidateMDNS(c, enabled)
}

// OpenWithDiscovery starts a node with explicit seeds and optional testnet mDNS.
func OpenWithDiscovery(ctx context.Context, c Config, clock func() uint64, logger *slog.Logger, addresses []string, mdns bool) (*Node, error) {
	return OpenWithConsensus(ctx, c, clock, logger, addresses, mdns, nil)
}

// OpenWithConsensus starts the compiled network. A nil consensus uses its
// defaults. Non-nil settings are accepted only in testnet builds.
func OpenWithConsensus(ctx context.Context, c Config, clock func() uint64, logger *slog.Logger, addresses []string, mdns bool, consensus *TestnetConsensus) (*Node, error) {
	return OpenWithRules(ctx, c, clock, logger, addresses, mdns, consensus, nil)
}

// OpenWithRules also accepts a per-node testnet profile. Nil keeps the
// compiled rules. No runtime rule is negotiated or written to disk.
func OpenWithRules(ctx context.Context, c Config, clock func() uint64, logger *slog.Logger, addresses []string, mdns bool, consensus *TestnetConsensus, rules *TestnetRules) (*Node, error) {
	return OpenWithOptions(ctx, c, Options{Clock: clock, Logger: logger, Bootstrap: addresses, MDNS: mdns, Consensus: consensus, Rules: rules})
}

// ErrSpace means that the free space of the volume is below MinFreeDiskGiB.
var ErrSpace = blockfile.ErrSpace

// Stages that an opening reports, in order. The ones without work are skipped.
const (
	StageOpeningStorage    = disk.StageOpening
	StageRestoringState    = disk.StageRestoring
	StageRebuildingIndexes = disk.StageIndexing
	StageRecoveringBlocks  = disk.StageRecovering
	StageStartingNetwork   = service.StageNetwork
)

// Options contains the optional settings of OpenWithOptions. The zero value
// opens the compiled network with the system clock and no logger.
type Options struct {
	// Clock returns Unix seconds.
	Clock  func() uint64
	Logger *slog.Logger

	// Bootstrap contains explicit seeds, and MDNS enables LAN discovery. Both
	// are only for testnet, like the two profiles below.
	Bootstrap []string
	MDNS      bool
	Consensus *TestnetConsensus
	Rules     *TestnetRules

	// Progress receives the advance of the opening: a stage, the units already
	// processed and their total, which is zero while it is unknown. The calls
	// are sequential and must return promptly.
	Progress func(stage string, done, total uint64)
}

// OpenWithOptions starts a node. Cancelling the context during the opening
// also stops a long recovery, which continues the next time.
func OpenWithOptions(ctx context.Context, c Config, o Options) (*Node, error) {
	logger, rules := o.Logger, o.Rules
	if ctx == nil {
		return nil, errors.New("nil node context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg, err := c.Resolve()
	if err != nil {
		return nil, err
	}
	if err := ValidateMDNS(c.P2P, o.MDNS); err != nil {
		return nil, err
	}
	seeds, err := NormalizeBootstrap(c.P2P, o.Bootstrap)
	if err != nil {
		return nil, err
	}
	var selected TestnetRules
	if rules != nil {
		selected = *rules
		if err := selected.Validate(); err != nil {
			return nil, err
		}
		// The timeout is a local setting, so it does not go into the network
		// rules.
		cfg.ReconstructionTimeout = time.Duration(selected.BlockReconstructionTimeoutSeconds) * time.Second
	}
	net, raw, err := compiledNetwork(o.Consensus)
	if err != nil {
		return nil, err
	}
	// Keep the default rules implicit, so that both forms are the same
	// network.
	if rules != nil && selected.BlockRules != BlockRules(block.DefaultRules()) {
		net.Rules = block.Rules(selected.BlockRules)
	}
	// Resolve the locked directory once. A later change of the working
	// directory or of a link must not move the mining seed.
	if cfg.DataDir, err = filepath.Abs(cfg.DataDir); err != nil {
		return nil, err
	}
	start, log := time.Now(), discard
	if logger != nil {
		log = logger.With("component", "node")
	}
	log.Debug("[node] Opening node", "network", CompiledNetwork(), "protocol", ProtocolVersion, "mempool_mib", cfg.MempoolMiB,
		"signature_workers", cfg.Validation.MaxSignatureWorkers, "block_validations", cfg.Validation.MaxConcurrentBlockValidations)
	s, err := service.OpenWithProgress(ctx, cfg, net, raw, o.Clock, logger, seeds, o.MDNS, o.Progress)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.EvalSymlinks(cfg.Directory(net.Mode))
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	n := &Node{service: s, done: make(chan struct{}), stopped: make(chan struct{}), dataDir: dir, localOnly: cfg.P2P.LocalOnly, logger: log}
	log.Debug("[node] Node open", "height", s.Ledger.View().Height(), "duration", time.Since(start).Round(time.Millisecond))
	// Follow the context and the ledger until the node closes. Either of them
	// can end first.
	go func() {
		stopping := s.Ledger.Stopping()
		for {
			select {
			case <-ctx.Done():
				n.Close()
				return
			case <-n.done:
				return
			case <-stopping:
				n.reportStop()
				stopping = nil
			}
		}
	}()
	return n, nil
}

// reportStop ignores the shutdown that Close starts.
func (n *Node) reportStop() {
	n.miningMu.Lock()
	defer n.miningMu.Unlock()
	if n.closing {
		return
	}
	n.stopErr = n.service.Ledger.MaintenanceError()
	n.logger.Error("[node] Node stopped by itself; close it and open it again", "cause", ledger.Cause(n.stopErr))
	close(n.stopped)
}

// Stopped closes if the node stops working on its own, for example after a
// write with an uncertain result. It stays open during a normal Close. The
// owner must still call Close and open the node again to recover.
func (n *Node) Stopped() <-chan struct{} { return n.stopped }

// StopError returns the cause once Stopped is closed.
func (n *Node) StopError() error {
	n.miningMu.Lock()
	defer n.miningMu.Unlock()
	return n.stopErr
}

// Close stops network work and releases the ledger and directory lock.
// Repeated and concurrent calls return the same result.
func (n *Node) Close() error {
	if n == nil || n.service == nil {
		return nil
	}
	n.once.Do(func() {
		// Reject new mining and wallet owners before closing the service.
		n.miningMu.Lock()
		n.closing = true
		n.miningMu.Unlock()
		start := time.Now()
		n.closeErr = n.service.Close()
		n.logger.Debug("[node] Node released", "duration", time.Since(start).Round(time.Millisecond))
		close(n.done)
	})
	return n.closeErr
}
