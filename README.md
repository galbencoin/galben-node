# galben-node

Public Go API for the Galben node. The module is `galben.org/node`. Local
settings do not change consensus rules or select a different network.

## Packages

| Package | Purpose |
| --- | --- |
| `galben.org/node` | Node configuration, lifecycle, diagnostics and mining |
| `galben.org/node/walletapi` | Types and backend interface for external wallets, and access to private files |
| `galben.org/node/walletapi/ledger` | Wallet backend for a local ledger |
| `cmd/genesis` | Command to create and verify genesis files |

The packages below `internal` cannot be imported by external modules.

## Architecture

`Node` is a facade. It converts the public configuration, selects the compiled network and starts one P2P service, which owns the ledger.

```text
host application (galben-daemon)
  |
  |  galben.org/node                 galben.org/node/walletapi
  v                                         ^
Node --> p2p/service --> ledger --> walletapi/ledger.Adapter --> galben-wallet
           |               |
           |               +-- validation, mempool, mining, storage/disk
           +-- p2p/transport, p2p/gossip, p2p/discovery
```

### Flow

| Operation | Path |
| --- | --- |
| Start | `OpenWithRules` -> validate settings -> `compiledNetwork` -> `service.OpenWithDiscovery` -> ledger, identity, host, listeners |
| Receive a block | service -> `Ledger.Submit` -> validation -> storage -> new active state |
| Mine | `Mining.Build` -> `Ledger.Build` -> worker -> `MiningJob.Complete` -> `Ledger.CompleteFresh` -> `BroadcastBlock` |
| Pay | `WalletBackend().Submit` -> mempool, then `Node.BroadcastTransaction` -> gossip |
| Stop | `Close` -> network -> ledger -> directory lock |

### Ports and adapters

| Port | Direction | Adapter |
| --- | --- | --- |
| `walletapi.Backend` | Outbound port of the wallet | `walletapi/ledger.Adapter`, over the ledger of the node |
| `Pending(visit)` | Optional port of the wallet | The same adapter, over the mempool |
| `clock func() uint64` | Outbound | System clock if nil |
| `*slog.Logger` | Outbound | Supplied by the host |
| `Node`, `Mining` and `MiningJob` methods | Inbound | `galben-daemon` connects them to the RPC server and the mining worker |

### Network ports

| Port | Protocol | Setting |
| --- | --- | --- |
| 28444 | UDP (QUIC v1) and TCP | `cfg.P2P.Port` and `cfg.P2P.ListenAddress` |
| 5353 | UDP multicast | mDNS, testnet only, with `OpenWithDiscovery(..., true)` |

The node does not open an RPC port. `galben-rpc` provides a local Unix socket for the daemon, or a named pipe on Windows.

### Example program

Build this program with `-tags testnet`. It runs until Ctrl+C or until the node stops by itself.

```go
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"time"

	"galben.org/node"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	cfg, err := node.DefaultConfig()
	if err != nil {
		log.Fatal(err)
	}
	cfg.DataDir = "./data"
	cfg.P2P.LocalOnly = true

	n, err := node.Open(ctx, cfg, nil)
	if err != nil {
		log.Fatal(err)
	}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for running := true; running; {
		select {
		case <-ctx.Done():
			running = false
		case <-n.Stopped():
			log.Print(n.StopError())
			running = false
		case <-tick.C:
			d := n.Diagnostics()
			log.Printf("%s height=%d peers=%d", d.State, d.Height, len(d.Peers))
		}
	}
	if err := n.Close(); err != nil {
		log.Fatal(err)
	}
}
```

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

`Validate` returns a `*node.FieldError` with the name of the wrong setting, a
stable code and its limit. It never contains the rejected value.

`OpenWithOptions(ctx, cfg, node.Options{...})` accepts every optional setting:
the clock, the logger, the testnet seeds and discovery, the experimental
profiles and a `Progress` function. The other open functions are shortcuts.
`Progress` receives a stage, the units already processed and their total, which
is zero while it is unknown. The stages are `StageOpeningStorage`,
`StageRestoringState`, `StageRebuildingIndexes`, `StageRecoveringBlocks` and
`StageStartingNetwork`. The calls must return promptly. Cancelling the context
interrupts any stage, and the next start continues or repeats it.

If the platform has no default data directory, for example in a service
without `HOME`, `DefaultConfig` returns `ErrDefaultDir` with every other
setting. Set `cfg.DataDir` and continue only for that error.

Import `galben.org/node`. A nil clock uses the system clock; a supplied
clock returns Unix seconds. Cancel the context to initiate shutdown or call
`Close` directly to wait for cleanup. Repeated calls to `Close` return the
same result. A storage write with an uncertain result also stops the node:
`Stopped()` is then closed and `StopError()` returns the cause, but the host
must still call `Close`. Data directories are network-specific beneath the configured
base, and only one node can own each directory at a time. A relative
`DataDir` is resolved once, when the node opens.

`OpenWithLogger` also accepts a `*slog.Logger` for diagnostics. Each message
starts with the module that writes it, such as `[node]` or `[ledger]`. A nil
logger leaves the default logging of dependencies unchanged.

`DefaultConfig` ignores `GALBEN_*` environment variables and `.env` files.
`.env.example` is only a reference for the main settings and their defaults.
Set the corresponding `Config` fields, or use the daemon flags.

Build with `-tags testnet` to use the embedded testnet genesis. Mainnet
startup is disabled until its genesis and difficulty are approved.
`CompiledNetwork()` returns `mainnet` or `testnet`, and `ProtocolVersion` is
the P2P protocol version.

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
check. `node.OpenWithConsensus(ctx, cfg, clock, logger, addresses, mdns,
&params)` validates the settings again before opening the ledger. Passing nil
uses the compiled defaults, as do the existing open functions. Mainnet rejects
every non-nil override, including values equal to the testnet defaults.

The compiled testnet defaults are base difficulty 10 and a growth interval
of 105,120 blocks. Supply the same values to all peers and on every restart.
The database records both values, so opening an existing directory with
different values fails. For any consensus change, including migration from
the previous default of 1,000, prepare a separate network with a distinct
ChainID, a new signed genesis and empty data directories. Update the embedded
genesis and matching network constants together before building. Overrides
alone leave the network identity unchanged, so peers with incompatible
rules can still connect. They disconnect after exchanging a block that one
of them rejects.

The minimum payment of 0.0001 GLB per recipient is one of these consensus
changes. Earlier testnet chains may contain smaller payments, which current
nodes reject.

## Experimental testnet block rules

Start with `rules, err := node.DefaultTestnetRules()`. Check the error, adjust
the desired fields and call `rules.Validate()`. Pass the result by reference
to `node.OpenWithRules(ctx, cfg, clock, logger, addresses, mdns, consensus,
&rules)`. The last two arguments independently accept nil for compiled
defaults. Mainnet rejects explicit overrides. Each node uses its own copy.

`MinimumBlockInterval` is in seconds and `ASRWindow` counts ancestors.
`StakeActivationHeight` sets the first mandatory deposit height.
`StakeLockBlocks` sets the delay before each deposit becomes spendable.
`MaxBlockSize` counts bytes and `MaxTransactionsPerBlock` includes reward
payments and deposits. `MaxRecipientsPerTransaction` limits batch transfers.
Use matching values across peers and restarts. Follow the network isolation
requirements above for consensus changes. These rules are not stored in the
database, so the node cannot detect a change on restart.
`BlockReconstructionTimeoutSeconds` controls local priority while reconstructing
a compact block. See the daemon README for ranges and defaults.

## Memory

Each node keeps the whole active state in memory, and restarting loads it
again. Plan the memory of the host for these permanent costs:

| Data | Live memory |
| --- | ---: |
| Each account with a balance | About 128 bytes |
| Each block header | About 0.5 KiB |
| Each distinct block producer key | About 2.8 KiB |

One million accounts take about 122 MiB. Headers add about 51 MiB per year
with one block every 300 seconds, and about 1.5 GiB per year with one every
10 seconds. Blocks signed with the same key share a single copy of it. With
its default settings, the Go runtime can use about twice the live memory. Set
`GOMEMLIMIT` to make it collect garbage earlier.

Validating and activating a block needs more memory for a short time. In a
local test, a 249 MiB block that opened 1.9 million accounts took the process
to more than 5 GiB. Leave a margin above the permanent state.

The minimum payment of 0.0001 GLB per recipient makes it expensive to open
many accounts at once. It does not limit the size of the state.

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

`Progress.Percent`, `BlocksPerSecond` and `RemainingSeconds` summarize the
synchronization, and are nil while unknown. The percentage is 100 only while
`Synchronized` is true, and the speed is the average of the last minute.
`Synchronized` reports whether the node has the current chain, as far as its
compatible peers know. Prefer it to `State`, which also changes while a new block
waits for its activation time. `Direction` is
`Outbound` if this node opened any of the connections to the peer. `PeerCounts`
counts each compatible peer once. `Storage` contains the prune budget and the
first height whose blocks are available.

## Local mining

`ValidateMiningAddress(address)` validates a canonical payout address without
opening data. After opening the node, `n.OpenMining(address, allowOffline)`
explicitly loads or creates one dedicated block-signing seed in the locked
network directory. The seed is not the P2P identity or the payout private
key. On Unix, its permissions must exclude group and other access. On
Windows, only the current user, `SYSTEM` and `Administrators` can have access.
It is not encrypted; back it up securely. A node admits only one mining owner.

`Mining.Ready()` requires synchronization with an accepted peer and healthy
ledger state, with no pending block that can replace the active tip: more
work, or the same work and a greater height. Remote tips that cannot be
verified only stop it for a limited time. `Mining.WaitReason()` returns
`pending_activation`, `node_maintenance` or `waiting_for_sync` while mining is
not ready. The explicit offline exception is restricted to local-only
testnet at height zero without transport connections. `Mining.Build()`
returns an opaque job: send only `Challenge()` to the worker, check
`Refresh()` to know when to replace it, and pass the returned nonce to
`Complete()` once. A mempool change makes `Refresh()` request a new job, but
`Complete()` still accepts a solution for the old one until its activation
time or a new tip. Go checks freshness and proof, seals the block and
submits it locally. Results distinguish stale, rejected, invalid proof,
pending activation and valid. Only the latter two are eligible for relay;
a separate relay error does not invalidate a locally accepted block. A
rejected result has a stable `Cause` that is safe to log: `ledger_closed`,
`storage_uncertain`, `resources` or `candidate_rejected`.
`MiningBuildCause(err)` converts a `Build` error into a stable category that
is safe to log.

`Mining.Stake()` describes the deposit that the next block needs: the network,
the parent, the key of the producer and the minimum amount, which is zero before
the stake activation height. Its `Maximum` is the largest amount that any later
block can need. The host asks a wallet to sign the deposit and passes it to
`Build(node.SignedStake{Parent: ..., Raw: ...})`. A deposit is only valid on its
own parent. If the tip changed, the error has the cause `parent_changed`. Without
a deposit, `Build` fails from height 11 with the default rules.

## Local wallet backend

`Node.WalletBackend()` exposes the public `walletapi.Backend` interface
implemented by the existing `walletapi/ledger` adapter. The adapter uses
the ledger already owned by the running node. Its `Tip` returns the active
network (ChainID and genesis), height and hash. It does not open another
database or own the node lifecycle. `Account.NextBlock` is the amount that
the address can use in the next block. It includes the deposits that the
block releases, which are still part of `Locked`.

The adapter also implements the optional interfaces of `walletapi`, which a
wallet detects with a type assertion:

| Interface | Purpose |
| --- | --- |
| `SnapshotBackend` | Fixes every read to one immutable state, so a new block does not affect a query |
| `GenesisBackend` | Lists the genesis issuances with funds |
| `HistoryBackend` | Returns the first height whose blocks are available |
| `RangeBackend` | Reads the movements of an address from a height |

A query over a snapshot returns `walletapi.ErrChanged` if a reorganization
removes the blocks that it needs.

The caller must finish wallet work and close the wallet before closing
the node. A closed node refuses to provide a new backend. Transaction
submission through the adapter is local admission only. The host announces
the same bytes to the network with `n.BroadcastTransaction(raw)`, for
example with the `Raw` field of a wallet record after `BroadcastTransfer`.
It also admits a transaction that was not submitted before.

| Error | Meaning |
| --- | --- |
| `walletapi.ErrRejected` | The node evaluated the transaction and rejected it |
| `walletapi.ErrUndetermined` | Its timestamp is already used, and the node cannot find it in the active chain. The index may be disabled or pruned, or a later payment was confirmed. Synchronize before paying again |
| `node.ErrRelayDeferred` | Only from `BroadcastTransaction`. The mempool holds the transaction, but no peer received it. Call it again with the same bytes |

Retrying a transaction that is already confirmed returns no error if the
transaction index is enabled.

`walletapi.PublishFile`, `CreatePrivateFile`, `StatPrivateFile` and
`ReadPrivateFile` give the wallet and the daemon the same atomic publication
and permission checks that the node uses for its own keys. Rejected files
match `ErrPrivateFile` or `ErrPrivateFileSize`.

Use `CompiledWalletNetwork()` to obtain the ChainID and genesis hash of the
compiled network without opening a node. It returns an error on mainnet while
its genesis hash is not configured.

## Genesis files

The testnet genesis is embedded from `internal/bootstrap/testnet.genesis`, and
its hash is set in `internal/networks/testnet.go`. Check it with the genesis
command:

```sh
go run -tags testnet ./cmd/genesis verify --network testnet \
  --input internal/bootstrap/testnet.genesis
```

`create` generates a genesis block for a network without a configured hash.
Each build supports only its own network. The timestamp must be a multiple of
the minimum block interval (300 seconds, or 10 in testnet). The command does
not replace an existing output file and refuses to run if the genesis hash is
already set. It signs with a new key that it does not save.

After creating the file, set the hash printed by the command in
`internal/networks`, rebuild and run `verify`. See
[Generate Genesis Block](genesis_gen.md) for the complete commands.

The mainnet genesis hash is currently empty, so `verify` and node startup fail
in the default build. The file `internal/bootstrap/mainnet.genesis` is not
embedded or used yet.

## Build

The module is a library with one command. Build both profiles from this directory:

```sh
go build ./...
go build -tags testnet ./...
go build -tags testnet -o ./dist/galben-genesis ./cmd/genesis
```

Every module of the node must use the same `testnet` tag. To run a node, build `galbend` in `galben-daemon`.

## Local development

Go 1.27.4 or later is required. `go.mod` pins the published revisions of the
internal modules. For development against sibling checkouts, use a temporary
Go workspace. Do not commit local workspace replacements to the independent
modules.

Run tests in both build modes:

```sh
go test -count=1 ./...
go test -tags testnet -count=1 ./...
go vet ./...
go vet -tags testnet ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
