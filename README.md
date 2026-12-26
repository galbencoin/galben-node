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

Set `cfg.P2P.ListenAddress` to a literal IPv4 or IPv6 address to bind TCP
and QUIC to that address. The empty default selects both address families
(with optional IPv6). Testnet supports `cfg.P2P.LocalOnly = true`, which
restricts listeners, peer addresses and discovery to loopback. An explicit
listen address in this mode must be loopback; mainnet rejects this setting.

Testnet callers may use `NormalizeBootstrap(cfg.P2P, addresses)` to validate
and deduplicate explicit seed multiaddresses, and `OpenWithBootstrap(ctx, cfg,
clock, logger, addresses)` to start with those seeds. The original lifecycle
APIs retain their behavior. Mainnet accepts no explicit seeds.

Testnet callers can opt into LAN multicast DNS discovery using
`OpenWithDiscovery(ctx, cfg, clock, logger, addresses, true)`. Use
`ValidateMDNS(cfg.P2P, true)` to validate the policy without opening
the node. Existing open functions leave discovery disabled. This
option requires a non-loopback multicast interface and LAN listener;
it is incompatible with local-only mode and rejected by mainnet.
The node stops mDNS when closed. See the daemon README for the platform
verification status and example commands.

## Experimental testnet consensus

Use `node.DefaultTestnetConsensus()` to obtain a separate copy of the
difficulty parameters. Set `BaseDifficulty` above 1 and
`DifficultyGrowthInterval` above 0. Call `params.Validate()` for a preflight
check. `node.OpenWithConsensus(ctx, cfg, clock, logger, addresses, mdns, &params)`
validates the settings again before opening the ledger. Passing nil uses
the compiled defaults, as do the existing open functions. Mainnet rejects
every non-nil override, including values equal to the testnet defaults.

Supply the same values to all test peers and on every restart. Use a new
directory when changing rules. The settings do not change the genesis,
ChainID or network identity. Peers can connect despite incompatible rules.

## Experimental testnet block rules

Start with `rules, err := node.DefaultTestnetRules()`. Check the error,
adjust the desired fields and call `rules.Validate()`. Pass the result
by reference to
`node.OpenWithRules(ctx, cfg, clock, logger, addresses, mdns, consensus, &rules)`.
The last two arguments independently accept nil for compiled defaults.
Mainnet rejects explicit overrides. Each node uses its own copy.

`MinimumBlockInterval` is in seconds and `ASRWindow` counts ancestors.
`StakeActivationHeight` sets the first mandatory deposit height.
`StakeLockBlocks` sets the delay before each deposit becomes spendable.
`MaxBlockSize` counts bytes and `MaxTransactionsPerBlock` includes reward
payments and deposits. `MaxRecipientsPerTransaction` limits batch transfers.
Use matching values across peers and restarts, with a fresh directory
for each experiment. `BlockReconstructionTimeoutSeconds` controls local
priority while reconstructing a compact block. See the daemon README
for ranges and defaults.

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

## Local mining

`ValidateMiningAddress(address)` validates a canonical payout address without
opening data. After opening the node, `n.OpenMining(address, allowOffline)`
explicitly loads or creates one dedicated block-signing seed in the locked
network directory. The seed is not the P2P identity or the payout private
key. On Unix, its permissions must exclude group and other access. It is
not encrypted; back it up securely. A node admits only one mining owner.

`Mining.Ready()` requires synchronization with an accepted peer and healthy
ledger state. The explicit offline exception is restricted to local-only
testnet at height zero without transport connections. `Mining.Build()`
returns an opaque job: send only `Challenge()` to the worker, check
`Refresh()` before sending or accepting work, and pass the returned nonce to
`Complete()` once. Go checks freshness and proof, seals the block and
submits it locally. Results distinguish stale, rejected, invalid proof,
pending activation and valid. Only the latter two are eligible for relay;
a separate relay error does not invalidate a locally accepted block.
Mandatory stake deposits are not supplied by this API.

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


## Local wallet backend

`Node.WalletBackend()` exposes the public `walletapi.Backend` interface
implemented by the existing `walletapi/ledger` adapter. The adapter uses
the ledger already owned by the running node. Its `Tip` returns the active
network (ChainID and genesis), height and hash. It does not open another
database or own the node lifecycle.

The caller must finish wallet work and close the wallet before closing
the node. A closed node refuses to provide a new backend. Transaction
submission through the adapter is local admission only; network relay
remains the host's responsibility.
