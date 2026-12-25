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
	github.com/DataDog/zstd v1.5.7 // indirect
	github.com/RaduBerinde/axisds v0.1.0 // indirect
	github.com/RaduBerinde/btreemap v0.0.0-20260105202824-d3184786f603 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/cockroachdb/crlib v0.0.0-20261124235842-79757bfad8dc // indirect
	github.com/cockroachdb/errors v1.14.0 // indirect
	github.com/cockroachdb/logtags v0.0.0-20241215232642-bb51bb14a506 // indirect
	github.com/cockroachdb/pebble/v2 v2.1.7 // indirect
	github.com/cockroachdb/redact v1.1.8 // indirect
	github.com/cockroachdb/swiss v0.0.0-20261218144157-2fbc58d11793 // indirect
	github.com/cockroachdb/tokenbucket v0.0.0-20250429170803-42689b6311bb // indirect
	github.com/getsentry/sentry-go v0.50.1 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/golang/snappy v1.0.0 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/klauspost/cpuid/v2 v2.4.2 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/minio/minlz v1.3.3 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/pandatix/go-abnf v0.6.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/prometheus/client_golang v1.25.0 // indirect
	github.com/prometheus/client_model v0.6.3 // indirect
	github.com/prometheus/common v0.75.0 // indirect
	github.com/prometheus/procfs v0.23.0 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	github.com/zeebo/xxh3 v1.2.1 // indirect
	golang.org/x/exp v0.0.0-20261221221335-b60be12c2001 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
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
