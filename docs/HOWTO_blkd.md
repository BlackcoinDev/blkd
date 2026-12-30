# HOWTO: Build, Test, and Run `blkd` on Ubuntu 26.04

This guide covers building `blkd` (Blackcoin validating non-staking full node), running its test suites, syncing against `blackmored` v29.x on testnet and mainnet, and comparing RPC output for differential verification.

---

## 1. Push and Clone the `blackcoin` Branch

From your development machine (if local commits have not been pushed yet):

```bash
cd /Users/blackcoindev/Development/Blackcoin/blkd
git push BlackcoinDev blackcoin
```

On the Ubuntu 26.04 VM:

```bash
sudo apt update && sudo apt install -y git curl jq build-essential
git clone -b blackcoin https://github.com/BlackcoinDev/blkd.git
cd blkd
```

If already cloned:

```bash
git checkout blackcoin && git pull
```

---

## 2. Install Go (1.26.12+) and Build

`go.mod` declares `go 1.26.12`, so install Go 1.26.12 or newer.

Check the installed Go version:

```bash
go version || true
```

If Go is missing or older than 1.26.12, install the official tarball (replace `amd64` with `arm64` on ARM VMs; if this exact patch tarball is unavailable, use the latest 1.26.x/1.27.x from https://go.dev/dl/):

```bash
curl -LO https://go.dev/dl/go1.26.12.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.26.12.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc
go version
```

Build the binary:

```bash
go build -o blkd .
```

---

## 3. Run the Test Suites

```bash
go test -v ./blockchain -run "TestBlackcoin|TestBlackmore"
go test ./mempool ./peer ./btcjson ./rpcclient ./mining/cpuminer
(cd chaincfg && go test ./...)
(cd txscript && go test ./...)
go test -run "TestHelp|TestBlackcoinRPC" .
```

---

## 4. Run `blkd`

### Network Ports

| Network | P2P Port | Default RPC Port |
|---------|----------|------------------|
| Mainnet | `15714`  | `15715`          |
| Testnet | `25714`  | `25715`          |
| Regtest | `35714`  | `35715`          |

> **Note:** `blkd` defaults to `~/.blkd` (`blkd.conf`) and Blackcoin's RPC
> ports (`15715` / `25715` / `35715`). The examples below pass `--datadir` and
> `--rpclisten` explicitly to isolate test syncs.

> `--datadir` is namespaced by network internally: the paths used below become
> `$HOME/.blkd-testnet/testnet` and `$HOME/.blkd-mainnet/mainnet`.
> `--connect` also disables DNS seeding and inbound listening; add
> `--listen=0.0.0.0:25714` (or `15714`) if you also want inbound peers.

### Testnet (Connectivity First)

Use testnet first to validate P2P connectivity, header sync, and RPC. Note that
testnet's `LastPOWBlock` is `math.MaxInt32`, so testnet does not exercise PoS,
stake kernels, or PoS block-signature/DER validation; mainnet is required for
those.

Sync against a known `blackmored` v29.x peer using `--connect`, or omit
`--connect` to use DNS seeds:

```bash
./blkd \
  --testnet \
  --datadir=$HOME/.blkd-testnet \
  --rpcuser=blk \
  --rpcpass=blkpass \
  --rpclisten=127.0.0.1:25715 \
  --notls \
  --txindex \
  --connect=<blackmored-ip>:25714 \
  --debuglevel=SYNC=debug,CHAN=debug
```

### Mainnet (Required for PoS Validation)

```bash
./blkd \
  --datadir=$HOME/.blkd-mainnet \
  --rpcuser=blk \
  --rpcpass=blkpass \
  --rpclisten=127.0.0.1:15715 \
  --notls \
  --txindex \
  --connect=<blackmored-ip>:15714 \
  --debuglevel=SYNC=debug,CHAN=debug
```

---

## 5. Inspect RPC Output and Compare Against `blackmored`

The examples below use the testnet RPC port `25715`; substitute `15715` for
mainnet. Use a mainnet height above `10001` (e.g. `HEIGHT=10001`) to inspect a
PoS block's `flags`, `modifier`, and `signature`.

### Chain status

```bash
curl -s --user blk:blkpass \
  -H 'content-type: text/plain;' \
  --data-binary '{"jsonrpc":"1.0","id":"1","method":"getblockchaininfo","params":[]}' \
  http://127.0.0.1:25715/ | jq .result
```

### Block header and Blackcoin PoS metadata

```bash
HEIGHT=10001   # use a mainnet height > 10000 to inspect a PoS block
HASH=$(curl -s --user blk:blkpass \
  --data-binary "{\"jsonrpc\":\"1.0\",\"id\":\"1\",\"method\":\"getblockhash\",\"params\":[$HEIGHT]}" \
  http://127.0.0.1:25715/ | jq -r .result)

curl -s --user blk:blkpass \
  --data-binary "{\"jsonrpc\":\"1.0\",\"id\":\"1\",\"method\":\"getblockheader\",\"params\":[\"$HASH\",true]}" \
  http://127.0.0.1:25715/ | jq .result
```

Compare `hash`, `flags` (`proof-of-work` / `proof-of-stake`), `modifier`, `bits`, and `difficulty` against `blackmored`:

```bash
blackmore-cli getblockheader "$HASH" true
```

For full PoS blocks (including `signature`), use `getblock` with verbosity `1` or `2`:

```bash
curl -s --user blk:blkpass \
  --data-binary "{\"jsonrpc\":\"1.0\",\"id\":\"1\",\"method\":\"getblock\",\"params\":[\"$HASH\",1]}" \
  http://127.0.0.1:25715/ | jq '{hash, height, flags, modifier, signature, bits, difficulty}'
```

---

## 6. Key Consensus Checkpoints to Watch During IBD

| Transition / Boundary | Mainnet | Testnet |
|-----------------------|---------|---------|
| Last PoW block | `10000` | `math.MaxInt32` (PoW allowed throughout) |
| Protocol V1 retarget fix | `1395631999` | `1395631999` |
| Protocol V2 (`nVersion >= 7`, SHA256d block ID, Scrypt PoW) | `1407053625` | `1407053625` |
| Protocol V3 | `1444028400` | `1444028400` |
| Protocol V3.1 (maturity + min fee floor) | `1713938400` | `1667779200` |
| Protocol V3.2 (single-fee + strict conservation + witness v>1 ban) | `1796043600` | `1796043600` |

Watch specifically for:
- **PoW → PoS transition** (mainnet height `10001+`): confirms `CheckProofOfStake`, kernel hash, and `vchBlockSig`.
- **Any `invalid block signature DER` error**: unexpected since `parseDERSignatureLax` is already ported (`24a1b17f`), so capture the raw block and check for an edge case in the lax DER parser.
- **Pre-V3.2 exploit blocks** (mainnet heights `6119547`, `6121192`, `6121851`, `6123835`, `6124583`, `6127636`, `6129368`): must validate cleanly under pre-V3.2 replay rules.
- **Restart persistence**: stop `blkd` with `Ctrl-C`, start it again, and confirm it resumes syncing without re-downloading or losing `flags`/`stakeModifier`.

---

## 7. Reporting Validation Failures

If any block fails validation, record:
1. Network (`mainnet` / `testnet` / `regtest`)
2. Block height and hash
3. Exact error line from `blkd` output
4. Output of `blackmore-cli getblock <hash> 0` and `blackmore-cli getblock <hash> 2`

That allows adding the exact block as a regression fixture in `blockchain/`.

---

## 8. Mainnet PoS IBD Test Checklist

Now that regtest PoS sync (`1,575+` blocks, `0` mismatches) is clean, run the mainnet PoS IBD test in this order:

1. **Push and build on the VM**
   - Push the latest `blackcoin` commits (`5b897e76..d40f1189` and later) to `BlackcoinDev/blackcoin`.
   - On Ubuntu: pull, rebuild `go build -o blkd .`, and run the targeted tests:
     ```bash
     go test -v ./blockchain -run "TestBlackcoin|TestBlackmore"
     go test ./mempool ./peer ./btcjson ./rpcclient ./mining/cpuminer
     (cd chaincfg && go test ./...)
     (cd txscript && go test ./...)
     go test -run "TestHelp|TestBlackcoinRPC" .
     ```

2. **Start mainnet sync**
   - Use `--connect` to a known-good mainnet `blackmored` peer if available.
   - For the initial sync validation run, omit `--txindex` for speed and disk; add it later for `getrawtransaction` checks.
   - Keep checkpoints enabled and pass `--rpclisten=127.0.0.1:15715 --notls`:
     ```bash
     ./blkd \
       --datadir=$HOME/.blkd-mainnet \
       --rpcuser=blk \
       --rpcpass=blkpass \
       --rpclisten=127.0.0.1:15715 \
       --notls \
       --connect=<blackmored-ip>:15714 \
       --debuglevel=SYNC=debug,CHAN=debug
     ```

3. **Watch the critical mainnet boundaries**
   - **Height `10001`**: first PoS block after `LastPOWBlock=10000` — exercises `CheckProofOfStake`, kernel hash, coinstake validation, and `CheckBlockSignature`.
   - **Any `invalid block signature DER` error**: unexpected since `parseDERSignatureLax` is already ported (`24a1b17f`), so capture the raw block to check for a lax-DER edge case.
   - **Protocol V2/V3/V3.1/V3.2 boundaries**, including the pre-V3.2 exploit blocks (`6119547`, `6121192`, `6121851`, `6123835`, `6124583`, `6127636`, `6129368`); capture exact failures if any appear.
   - **Restart test around height `10002+`**: stop after a few PoS blocks, restart, and verify persisted `flags`/`stakeModifier` and clean resume.

4. **Live differential checks against `blackmored`**
   - At sampled heights across PoW, early PoS, V2/V3, V3.1, V3.2, and the tip, compare:
     - `hash`
     - `flags` (`proof-of-work` / `proof-of-stake`)
     - `modifier`
     - `bits` / `difficulty`
     - PoS block `signature` via `getblock`
   - Verify `getblockheader` / `getblock` RPC output against `blackmore-cli` at those heights.

5. **Failure protocol**
   - If a block fails, capture height, hash, exact `blkd` error line, and `blackmore-cli getblock <hash> 0` / `2`, then add the block as a regression fixture before changing consensus logic.

6. **After mainnet IBD passes**
   - Live tip tracking, restart persistence, and basic reorg/mempool/P2P parity tests against `blackmored`.
   - Full workspace regression cleanup and release-readiness checks (remaining legacy test fixtures, unported network params, RPC edge cases).
