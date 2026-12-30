# Generate Genesis Block

The commands work with the published modules and inside a Go workspace. Do not add `-mod=mod`: Go rejects it in a workspace, and outside one it can change `go.mod`.

| Network | Hash in `internal/networks` | File in `internal/bootstrap` | Available command |
| --- | --- | --- | --- |
| Testnet | Set | Embedded in the testnet build | `verify` |
| Mainnet | Empty | Present, but not embedded or used | `create`, with a new output file |

## Verify the Testnet Genesis Block

This is the only step needed for the current testnet. It does not change any file.

```bash
go build -tags=testnet -o ./dist/galben-genesis ./cmd/genesis

./dist/galben-genesis verify \
    --network testnet \
    --input internal/bootstrap/testnet.genesis
```

## Generate a Genesis Block for a New Network

`create` works only if the network has no configured hash and the output file does not exist. Otherwise it stops with `genesis is already configured` or `file exists`. Do not delete the genesis of a running network to avoid these errors: its nodes would stop accepting each other.

Prepare a new testnet in a separate checkout:

1. Set a new random 32-byte `TestnetChainID` in `internal/networks/testnet.go` and leave `TestnetGenesisBlockHash` empty.
2. Create the file under a new name. The timestamp must be a multiple of 10 seconds in testnet and 300 in mainnet.

```bash
go build -tags=testnet -o ./dist/galben-genesis ./cmd/genesis

./dist/galben-genesis create \
    --network testnet \
    --timestamp 1798286400 \
    --output ./dist/testnet.genesis
```

3. Copy the generated hash into `TestnetGenesisBlockHash` and replace `internal/bootstrap/testnet.genesis` in that checkout with the new file.
4. Rebuild and run the `verify` command of the previous section. Start the nodes with empty data directories.

## Mainnet

Node startup is disabled in the mainnet build until its genesis and difficulty are approved. The file `internal/bootstrap/mainnet.genesis` is not an approved genesis: its hash is not configured, so `verify` reports `mainnet genesis block hash is not configured`.

To prepare a candidate, use a new output file:

```bash
go build -o ./dist/galben-genesis ./cmd/genesis

./dist/galben-genesis create \
    --network mainnet \
    --timestamp 1798286400 \
    --output ./dist/mainnet.genesis
```

Setting `MainnetGenesisBlockHash` in `internal/networks/mainnet.go` allows `verify` to check that file. It does not enable node startup.
