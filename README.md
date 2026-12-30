blkd
====

[![ISC License](https://img.shields.io/badge/license-ISC-blue.svg)](http://copyfree.org)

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

## Requirements

[Go](https://go.dev) 1.26.12 or newer.

- The `go` line in every `go.mod`, which sets the minimum Go version and the
  language version, is Go 1.26.12.
- Use Go 1.26.12 or newer on the Go 1.26 branch, and Go 1.27.5 or newer on the
  Go 1.27 branch.

## Installation

#### Linux/BSD/macOS/POSIX - Build from Source

- Install Go 1.26.12+ according to the [official instructions](https://go.dev/doc/install).

- Ensure Go is installed properly:

```bash
$ go version
```

- Clone and build `blkd` and `blkctl`:

```bash
$ git clone -b blackcoin https://github.com/BlackcoinDev/blkd.git
$ cd blkd
$ make build
```

Or build directly with Go:

```bash
$ go build -o blkd .
$ go build -o blkctl ./cmd/btcctl
```

## Updating

```bash
$ cd blkd
$ git pull
$ make build
```

## Getting Started

blkd has several configuration options available, stored by default in
`~/.blkd/blkd.conf` on POSIX systems (`%LOCALAPPDATA%\Blkd\blkd.conf` on
Windows). See [sample-blkd.conf](sample-blkd.conf) and
[docs/HOWTO_blkd.md](docs/HOWTO_blkd.md) for setup and syncing instructions.

```bash
$ ./blkd
```

### Default Ports

| Network | P2P Port | RPC Port |
|---------|----------|----------|
| Mainnet | `15714`  | `15715`  |
| Testnet | `25714`  | `25715`  |
| Regtest | `35714`  | `35715`  |

## Issue Tracker

Use the [GitHub issue tracker](https://github.com/BlackcoinDev/blkd/issues) for
issues in this repository.

## Documentation

Documentation is located in the [docs](docs) folder. Start with
[docs/HOWTO_blkd.md](docs/HOWTO_blkd.md) for Ubuntu build, test, and sync steps.

## License

blkd is licensed under the [copyfree](http://copyfree.org) ISC License. See
[LICENSE](LICENSE) for full details. Original `btcd` copyright belongs to The
btcsuite developers and The Decred developers.
