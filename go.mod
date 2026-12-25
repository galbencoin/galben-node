module galben.org/node

go 1.27.4

require (
	galben.org/node/internal/block v0.0.0
	galben.org/node/internal/chain v0.0.0
	galben.org/node/internal/config v0.0.0
	galben.org/node/internal/crypto v0.0.0
	galben.org/node/internal/genesis v0.0.0
	galben.org/node/internal/identity v0.0.0
	galben.org/node/internal/ledger v0.0.0
	galben.org/node/internal/mempool v0.0.0
	galben.org/node/internal/mining v0.0.0
	galben.org/node/internal/monetary v0.0.0
	galben.org/node/internal/p2p v0.0.0
	galben.org/node/internal/p2p/compact v0.0.0
	galben.org/node/internal/p2p/discovery v0.0.0
	galben.org/node/internal/p2p/gossip v0.0.0
	galben.org/node/internal/p2p/peers v0.0.0
	galben.org/node/internal/p2p/service v0.0.0
	galben.org/node/internal/p2p/sync v0.0.0
	galben.org/node/internal/p2p/transport v0.0.0
	galben.org/node/internal/poas/asr v0.0.0
	galben.org/node/internal/poas/pos v0.0.0
	galben.org/node/internal/poas/pow v0.0.0
	galben.org/node/internal/protocol v0.0.0
	galben.org/node/internal/state v0.0.0
	galben.org/node/internal/storage v0.0.0
	galben.org/node/internal/storage/blockfile v0.0.0
	galben.org/node/internal/storage/disk v0.0.0
	galben.org/node/internal/storage/memory v0.0.0
	galben.org/node/internal/transaction v0.0.0
	galben.org/node/internal/validation v0.0.0
)

require (
	github.com/cloudflare/circl v1.6.5 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace (
	galben.org/node/internal/block => ../galben-libs/galben-block
	galben.org/node/internal/chain => ../galben-libs/galben-chain
	galben.org/node/internal/config => ../galben-libs/galben-config
	galben.org/node/internal/crypto => ../galben-libs/galben-crypto
	galben.org/node/internal/genesis => ../galben-libs/galben-genesis
	galben.org/node/internal/identity => ../galben-libs/galben-identity
	galben.org/node/internal/ledger => ../galben-libs/galben-ledger
	galben.org/node/internal/mempool => ../galben-libs/galben-mempool
	galben.org/node/internal/mining => ../galben-libs/galben-mining
	galben.org/node/internal/monetary => ../galben-libs/galben-monetary
	galben.org/node/internal/p2p => ../galben-libs/galben-p2p
	galben.org/node/internal/p2p/compact => ../galben-libs/galben-p2p-compact
	galben.org/node/internal/p2p/discovery => ../galben-libs/galben-p2p-discovery
	galben.org/node/internal/p2p/gossip => ../galben-libs/galben-p2p-gossip
	galben.org/node/internal/p2p/peers => ../galben-libs/galben-p2p-peers
	galben.org/node/internal/p2p/service => ../galben-libs/galben-p2p-service
	galben.org/node/internal/p2p/sync => ../galben-libs/galben-p2p-sync
	galben.org/node/internal/p2p/transport => ../galben-libs/galben-p2p-transport
	galben.org/node/internal/poas/asr => ../galben-libs/galben-poas-asr
	galben.org/node/internal/poas/pos => ../galben-libs/galben-poas-pos
	galben.org/node/internal/poas/pow => ../galben-libs/galben-poas-pow
	galben.org/node/internal/protocol => ../galben-libs/galben-protocol
	galben.org/node/internal/state => ../galben-libs/galben-state
	galben.org/node/internal/storage => ../galben-libs/galben-storage
	galben.org/node/internal/storage/blockfile => ../galben-libs/galben-storage-blockfile
	galben.org/node/internal/storage/disk => ../galben-libs/galben-storage-disk
	galben.org/node/internal/storage/memory => ../galben-libs/galben-storage-memory
	galben.org/node/internal/transaction => ../galben-libs/galben-transaction
	galben.org/node/internal/validation => ../galben-libs/galben-validation
)
