package node

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"galben.org/node/internal/p2p/service"
)

// Node owns a single P2P service and its ledger.
type Node struct {
	service  *service.Service
	done     chan struct{}
	once     sync.Once
	closeErr error
}

// Open starts the compiled network with the supplied local configuration.
// The optional clock returns Unix seconds; nil uses the system clock.
// Cancelling ctx initiates shutdown; Close waits for the result.
func Open(ctx context.Context, c Config, clock func() uint64) (*Node, error) {
	return OpenWithLogger(ctx, c, clock, nil)
}

// OpenWithLogger starts the node with an optional diagnostic logger.
func OpenWithLogger(ctx context.Context, c Config, clock func() uint64, logger *slog.Logger) (*Node, error) {
	if ctx == nil {
		return nil, errors.New("nil node context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg, err := c.internalConfig()
	if err != nil {
		return nil, err
	}
	net, raw, err := compiledNetwork()
	if err != nil {
		return nil, err
	}
	s, err := service.OpenWithLogger(ctx, cfg, net, raw, clock, logger)
	if err != nil {
		return nil, err
	}
	n := &Node{service: s, done: make(chan struct{})}
	go func() {
		select {
		case <-ctx.Done():
			n.Close()
		case <-n.done:
		}
	}()
	return n, nil
}

// Close stops network work and releases the ledger and directory lock.
// Repeated and concurrent calls return the same result.
func (n *Node) Close() error {
	if n == nil || n.service == nil {
		return nil
	}
	n.once.Do(func() {
		n.closeErr = n.service.Close()
		close(n.done)
	})
	return n.closeErr
}
