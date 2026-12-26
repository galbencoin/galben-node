# galben-node

Public Go API for the Galben node. Local settings do not change consensus
rules or select a different network.

## Configuration and lifecycle

Use a complete configuration returned by `DefaultConfig`, then override
the local settings and call `Validate` without starting the node.

```go
cfg, err := node.DefaultConfig()
if err != nil {
	return err
}
cfg.DataDir = "./data"
cfg.P2P.Port = 28445
if err := cfg.Validate(); err != nil {
	return err
}
n, err := node.Open(ctx, cfg, nil)
if err != nil {
	return err
}
defer n.Close()
```

Import `galben.org/node`. A nil clock uses the system clock; a supplied
clock returns Unix seconds. Cancel the context to initiate shutdown or call
`Close` directly to wait for cleanup. Repeated calls to `Close` return the
same result. Data directories are network-specific beneath the configured
base, and only one node can own each directory at a time.

Build with `-tags testnet` to use the embedded testnet genesis. Mainnet
startup is disabled until its genesis and difficulty are approved.

## Diagnostics

Call `n.Diagnostics()` to obtain the compiled network and protocol version,
local peer ID, listening multiaddresses, chain identifiers, validated height
and tip, mempool accounting, synchronization progress and maintenance error.
Peers are grouped by ID with inbound and outbound connections. A transport
connection is not necessarily a compatible peer: the status exchange must
accept the chain ID and genesis first. An absent announced height means no
accepted status; zero is a valid announced height. Latency is the last
successful RTT measurement when available. Snapshots contain independent
copies and can be read concurrently with connection changes and shutdown.
Transport and chain are sampled independently.

## Local development

Go 1.27.4 and a temporary workspace containing the Galben modules are
required for development against the supplied repositories. The service
dependency is temporarily declared as `v0.0.0` because this snapshot has no
published service revision. In the temporary workspace, use a version-specific
replacement pointing to the sibling service checkout, for example from a
workspace root containing both repositories:

```sh
go work edit -replace=galben.org/node/internal/p2p/service@v0.0.0=./galben-p2p-service
```

Pin the actual service revision when it is released. Do not commit local
workspace replacements to the independent modules.

Run tests in both build modes:

```sh
go test -count=1 ./...
go test -tags testnet -count=1 ./...
go vet ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
