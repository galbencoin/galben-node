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
	golang.org/x/sys v0.51.0 // indirect
)

replace (
	galben.org/node/internal/block => github.com/galbencoin/galben-block v0.0.0-20261225200110-85f3439e6cef
	galben.org/node/internal/chain => github.com/galbencoin/galben-chain v0.0.0-20261225200116-ddba2520ac22
	galben.org/node/internal/config => github.com/galbencoin/galben-config v0.0.0-20261225200126-93f93ee56dcc
	galben.org/node/internal/crypto => github.com/galbencoin/galben-crypto v0.0.0-20261225200140-36fb31ae4619
	galben.org/node/internal/genesis => github.com/galbencoin/galben-genesis v0.0.0-20261225200148-9f87834a554f
	galben.org/node/internal/identity => github.com/galbencoin/galben-identity v0.0.0-20261225200153-2edcd046a137
	galben.org/node/internal/ledger => github.com/galbencoin/galben-ledger v0.0.0-20261225200101-13bd75e18581
	galben.org/node/internal/mempool => github.com/galbencoin/galben-mempool v0.0.0-20261225200210-1e4ad4bd21f3
	galben.org/node/internal/mining => github.com/galbencoin/galben-mining v0.0.0-20261225200217-ee4294ecf0d4
	galben.org/node/internal/monetary => github.com/galbencoin/galben-monetary v0.0.0-20261225200222-23643081288b
	galben.org/node/internal/p2p => github.com/galbencoin/galben-p2p v0.0.0-20261225200227-cf70b08ce5af
	galben.org/node/internal/p2p/compact => github.com/galbencoin/galben-p2p-compact v0.0.0-20261225200232-b2c3d3e019fb
	galben.org/node/internal/p2p/discovery => github.com/galbencoin/galben-p2p-discovery v0.0.0-20261225200238-cb801f198909
	galben.org/node/internal/p2p/gossip => github.com/galbencoin/galben-p2p-gossip v0.0.0-20261225201440-8a3f47d9369c
	galben.org/node/internal/p2p/peers => github.com/galbencoin/galben-p2p-peers v0.0.0-20261225201444-30be762c7357
	galben.org/node/internal/p2p/service => github.com/galbencoin/galben-p2p-service v0.0.0-20261225201447-63e20255dfa7
	galben.org/node/internal/p2p/sync => github.com/galbencoin/galben-p2p-sync v0.0.0-20261225201450-04ed90b0dc6f
	galben.org/node/internal/p2p/transport => github.com/galbencoin/galben-p2p-transport v0.0.0-20261225201452-11bfceaceff9
	galben.org/node/internal/poas/asr => github.com/galbencoin/galben-poas-asr v0.0.0-20261225201456-cee0c9711952
	galben.org/node/internal/poas/pos => github.com/galbencoin/galben-poas-pos v0.0.0-20261225201459-c113c4037314
	galben.org/node/internal/poas/pow => github.com/galbencoin/galben-poas-pow v0.0.0-20261225201502-22d4be300c75
	galben.org/node/internal/protocol => github.com/galbencoin/galben-protocol v0.0.0-20261225201504-36f68a86dc2f
	galben.org/node/internal/state => github.com/galbencoin/galben-state v0.0.0-20261225202209-7095e1222729
	galben.org/node/internal/storage => github.com/galbencoin/galben-storage v0.0.0-20261225201507-aecbc34ee1fc
	galben.org/node/internal/storage/blockfile => github.com/galbencoin/galben-storage-blockfile v0.0.0-20261225202210-c73ca763069c
	galben.org/node/internal/storage/disk => github.com/galbencoin/galben-storage-disk v0.0.0-20261225202217-7e1567c9d6fc
	galben.org/node/internal/storage/memory => github.com/galbencoin/galben-storage-memory v0.0.0-20261225201516-2bbc5df60965
	galben.org/node/internal/transaction => github.com/galbencoin/galben-transaction v0.0.0-20261225202221-3210d574668d
	galben.org/node/internal/validation => github.com/galbencoin/galben-validation v0.0.0-20261225202225-894a950a92d8
)
