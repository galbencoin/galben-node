# Generate Genesis Block

## Generate the Testnet Genesis Block

```bash
go build -mod=mod -tags=testnet -o ./dist/galben-genesis ./cmd/genesis

./dist/galben-genesis create \
    --network testnet \
    --timestamp 1798286400 \
    --output internal/bootstrap/testnet.genesis
```

Copy the generated hash into `TestnetGenesisBlockHash` in `internal/networks/testnet.go`, then rebuild and verify.

```bash
go build -mod=mod -tags=testnet -o ./dist/galben-genesis ./cmd/genesis

./dist/galben-genesis verify \
    --network testnet \
    --input internal/bootstrap/testnet.genesis
```
