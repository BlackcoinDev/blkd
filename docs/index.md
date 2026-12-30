# blkd

[![ISC License](http://img.shields.io/badge/license-ISC-blue.svg)](http://copyfree.org)

blkd is a Blackcoin full-node implementation written in Go (golang).

> Forked from `btcsuite/btcd` v0.28.0 (ISC License). Consensus rules are aligned
> with [Blackcoin More](https://github.com/CoinBlack/blackcoin-more) (`v29.x-dev`).

blkd downloads, validates, and serves the Blackcoin block chain, including
Scrypt PoW, Proof-of-Stake (PoS) kernel/modifier validation, Protocol
V2/V3/V3.1/V3.2 rules, SegWit, and Taproot. It also relays blocks and
transactions and maintains a mempool enforcing Blackcoin's fee and timestamp
policy.

Like `btcd`, blkd does *NOT* include built-in wallet or staking functionality.
The current focus is a validating non-staking full node; a separate wallet over
RPC/PSBT and an optional staking module are planned separately.

## Contents

* [HOWTO (Ubuntu 26.04)](HOWTO_blkd.md)
* [Installation](installation.md)
* [Update](update.md)
* [Configuration](configuration.md)
* [Configuring TOR](configuring_tor.md)
* [Docker](using_docker.md)
* [Controlling](controlling.md)
* [Mining](mining.md)
* [Wallet](wallet.md)
* [Developer resources](developer_resources.md)
* [JSON RPC API](json_rpc_api.md)
* [Code contribution guidelines](code_contribution_guidelines.md)
* [Contact](contact.md)

## License

blkd is licensed under the [copyfree](http://copyfree.org) ISC License. See
[LICENSE](../LICENSE) for full details. Original `btcd` copyright belongs to The
btcsuite developers and The Decred developers.

