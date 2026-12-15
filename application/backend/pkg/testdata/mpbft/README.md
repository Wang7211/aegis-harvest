`native-config.block` is a public configuration block from the migrated research
channel `mychannel`, block 893. Its Fabric header hash is
`335e4776fb9fa07e631128e35940bd53c9fa4e08af7ced32280f3532dd8aaf7d`.

It contains public channel configuration, public node certificates and committed
signatures, with no node private keys or BLS private shares. Tests use the genuine
11-node / 48-byte BLS certificate as a positive fixture and independently tamper
with quorum size, signer uniqueness, aggregation, block data and signed metadata.
