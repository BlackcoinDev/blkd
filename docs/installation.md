# Installation

The first step is to install blkd.  See one of the following sections for
details on building from source.

## Requirements

[Go](https://go.dev) 1.26.12 or newer.

## Linux/BSD/macOS/POSIX Installation

* Install Go 1.26.12+ according to the [installation instructions](https://go.dev/doc/install)
* Ensure Go was installed properly and is a supported version:

```bash
go version
```

* Clone and build `blkd` and `blkctl`:

```bash
git clone -b blackcoin https://github.com/BlackcoinDev/blkd.git
cd blkd
make build
```

Or build directly with Go:

```bash
go build -o blkd .
go build -o blkctl ./cmd/btcctl
```

## Startup

Typically blkd will run and start downloading the block chain with no extra
configuration necessary. See [HOWTO_blkd.md](HOWTO_blkd.md) for testnet and
mainnet sync examples.
