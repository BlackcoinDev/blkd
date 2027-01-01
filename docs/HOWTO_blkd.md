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
(cd wire && go test ./...)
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
testnet's `LastPOWBlock` is `math.MaxInt32`, so testnet allows PoW throughout
and never exercises the **PoW→PoS transition** or `LastPOWBlock` enforcement
(though any PoS block still runs `CheckProofOfStake`, `CheckBlockSignature`,
and `CheckCoinStakeTimestamp`, as already exercised on regtest). Mainnet is
required to validate the PoW→PoS transition and `LastPOWBlock` cutoff.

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
   - Push the latest `blackcoin` branch to `BlackcoinDev/blkd`.
   - On Ubuntu: pull (`git pull --ff-only`), rebuild `go build -o blkd .`, and run the targeted tests:
     ```bash
     go test -v ./blockchain -run "TestBlackcoin|TestBlackmore"
     go test ./mempool ./peer ./btcjson ./rpcclient ./mining/cpuminer
     (cd chaincfg && go test ./...)
     (cd wire && go test ./...)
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

---

## 9. Repository Module Layout

`blkd` keeps the upstream Go module paths (`github.com/btcsuite/btcd/...`) and
package directories so merges from `btcsuite/btcd` remain straightforward. There
are **10 `go.mod` files** (1 root + 9 submodules); modified submodules are wired
locally via the `replace` block in the root `go.mod`:

| Module | `go.mod` Path | Resolution in Root `go.mod` |
|--------|---------------|-----------------------------|
| `github.com/btcsuite/btcd` | `./go.mod` | Root module |
| `github.com/btcsuite/btcd/address/v2` | `./address/go.mod` | Local (`=> ./address`) |
| `github.com/btcsuite/btcd/btcec/v2` | `./btcec/go.mod` | Upstream (`v2.5.1`) |
| `github.com/btcsuite/btcd/btcutil/v2` | `./btcutil/go.mod` | Local (`=> ./btcutil`) |
| `github.com/btcsuite/btcd/chaincfg/v2` | `./chaincfg/go.mod` | Local (`=> ./chaincfg`) |
| `github.com/btcsuite/btcd/chainhash/v2` | `./chainhash/go.mod` | Local (`=> ./chainhash`) |
| `github.com/btcsuite/btcd/psbt/v2` | `./psbt/go.mod` | Local (`=> ./psbt`) |
| `github.com/btcsuite/btcd/txscript/v2` | `./txscript/go.mod` | Local (`=> ./txscript`) |
| `github.com/btcsuite/btcd/v2transport` | `./v2transport/go.mod` | Upstream (`v1.1.1`) |
| `github.com/btcsuite/btcd/wire/v2` | `./wire/go.mod` | Local (`=> ./wire`) |

Notes:
- `btcec/v2/ecdsa` is a subpackage inside `btcec/v2`, not a separate module.
- All other directories (`blockchain`, `mempool`, `peer`, `rpcclient`, `btcjson`, `netsync`, `database`, `mining`, `cmd/*`, etc.) are packages inside the root `github.com/btcsuite/btcd` module.
- Because the modified submodules are separate Go modules, run tests inside them (`(cd wire && go test ./...)`, `(cd chaincfg && go test ./...)`, `(cd txscript && go test ./...)`) in addition to the root module tests.

---

## 10. Wallet Support (`blkwallet` vs `btcwallet`)

`blkd` intentionally does **not** include a built-in wallet or staking engine.
Like `btcd`, it acts purely as a validating chain server; wallet and optional
staking functionality belong in separate daemons communicating over RPC/websockets.

`blkctl --wallet` currently remains pointed at `btcwallet` defaults
(`~/.btcwallet`, `btcwallet.conf`, `rpc.cert`, ports `8332`/`18332`) purely as
a temporary upstream-compatibility shim. **`btcwallet` is not a practical
Blackcoin wallet**, because it assumes Bitcoin-specific rules:
- Legacy `B` addresses, `blk`/`tblk`/`blrt` Bech32 HRPs, mainnet HD coin type
  `10` (testnet/regtest `1`), and v1 `nTime` transaction serialization.
- Blackcoin's fee floor (`100,000` sat/kB, min `10,000` sat for vsize ≤ 100),
  RBF disabled by default, `FutureDrift` timestamps, and v1/v2 tx semantics.
- PoS requirements: coinstake construction, coin maturity (`500` mainnet / `10`
  testnet & regtest) for both coinbase and coinstake outputs, stake modifiers,
  block signing, and reward accounting.

### Planned direction
1. **Short term:** treat `blkctl --wallet` as upstream/`btcwallet`-compatibility
   only, not Blackcoin wallet support.
2. **Medium term (Milestone 8):** build a dedicated non-staking `blkwallet`
   using Blackcoin chain params and `blkd` transaction/PSBT rules, with its own
   app dir (`~/.blkwallet`), config (`blkwallet.conf`), cert, and ports.
3. **Keep `blkd` wallet-free:** `blkd` validates blocks and relays txs;
   `blkwallet` handles keys, transactions, and PSBT; optional PoS staking lives
   in a separate module/daemon (Milestone 9).
4. **Switch defaults:** once `blkwallet` exists, update `blkctl --wallet`
   defaults to `blkwallet` (keeping explicit flags/cert overrides available).

---

## 11. Roadmap (Remaining Milestones)

### Immediate Finish Line (Rest of Milestone 7)
1. **Finish mainnet PoS IBD to tip** (`4,232,630` → `6,169,957+`): verify CSV
   (`4,908,715`), SegWit (`5,805,000`), Protocol V3.1, the 7 pre-V3.2 exploit
   blocks (`6,119,547`–`6,129,368`), and Protocol V3.2 + Taproot. Preserve any
   failing block as a regression fixture before changing consensus logic.
2. **Restart persistence across multiple PoS eras:** stop and restart `blkd` at
   multiple mainnet PoS heights (not just `~10,002`), verifying persisted
   `flags`/`stakeModifier` survive reloads across V2/V3 boundaries.
3. **Live tip, mempool & RPC parity against `blackmored`:**
   - multi-block reorg handling and sampled RPC diffs (`getblock`,
     `getblockheader`, `getblockchaininfo`)
   - v1 tx `nTime` preservation and v2+ omission
   - `FutureDrift` boundary behavior
   - Blackcoin fee floor (`10,000` sat min / `100,000` sat/kB)
   - RBF rejection and sequence selection
   - rejection of loose coinbase/coinstake transactions from the mempool
4. **Optional performance polish:** measure during mainnet IBD first; if
   needed, cache header `BlockHash()` in the block-node/index layer (where
   hashes are immutable, not inside mutable header structs) to avoid
   recomputing Scrypt ~3× per pre-V2 header.

### Milestone 8 — Separate Non-Staking Wallet (`blkwallet`)
1. **Define wallet RPC ports early:** pick distinct ports (e.g.
   `15716`/`25716`/`35716`) before implementation so `blkctl` defaults and docs
   do not churn.
2. **Repository & chain config:** fork/create `blkwallet` with Blackcoin params
   (`B` legacy addresses, `blk`/`tblk`/`blrt` Bech32 HRPs, mainnet HD coin type
   `10`, testnet/regtest `1`)
   and dedicated paths (`~/.blkwallet`, `blkwallet.conf`, `rpc.cert`).
3. **Beyond chain params:**
   - handle empty coinbase outputs and coinstake transactions in block
     parsing/indexing
   - handle v1 `nTime` in tx serialization/signing while defaulting new spends
     to v2
   - enforce Blackcoin dust/fee/maturity rules (`500` mainnet / `10` testnet &
     regtest for both coinbase and coinstake outputs) and avoid RBF signaling
     by default
   - support PSBT v0/v2 and Blackcoin addresses/HRPs
4. **CLI integration:** keep `blkctl --wallet` on the temporary `btcwallet`
   shim until `blkwallet` exists (optional non-blocking warning/error when
   `~/.btcwallet` is absent), then switch defaults to `blkwallet` while keeping
   explicit flag/cert overrides.

### Milestone 9 — Optional Staking Module (Separate from Normal Wallet)
1. **Staking metadata / RPC design:** a separate staker needs UTXO metadata
   beyond a normal wallet model (block height, tx `nTime` / fallback block
   time, current tip `stakeModifier`, kernel eligibility). Plan an RPC/index
   extension or wallet-side index before implementing kernel search.
2. **UTXO / stake selection & kernel search:** respect `nCoinbaseMaturity`,
   `nStakeTimestampMask` (`0xf`, 16-second ticks), `prev.StakeModifier`, and
   `CheckStakeKernelHash`.
3. **Coinstake construction & block signing:** valid PoS blocks with empty
   coinbase (`vout[0]` empty, optional witness commitment `vout[1]`), coinstake
   reward (`1.5 BLK + fees`), `OP_RETURN <SignKey>` or P2PK signing carrier, and
   canonical low-S DER `vchBlockSig`.
4. **Cold staking / hot-key separation (explicit spike/optional sub-milestone):**
   because PoS coinstake must spend the stake UTXO and sign the block, true
   spending/signing key separation requires a specific script/delegation design.
5. **Staking RPCs & testing:** `getstakinginfo`, stake weight, expected
   time-to-stake; validate via regtest differential staking against
   `blackmored` before testnet/mainnet tests.

### Milestone 10 — Hardening, Release Readiness & Ongoing Maintenance
1. **Wire or remove declared-only params:** `MinimumChainWork` and
   `DefaultAssumeValid` are currently set in `chaincfg/params.go` but not wired
   into `blockchain/` or `netsync/`. Either implement and test them or remove
   them so params do not imply protections that are not enforced.
2. **CI & test matrix (start earlier than release):** run `go vet` and full
   per-module tests in CI, track skipped legacy Bitcoin fixtures, and add
   captured mainnet PoS/V3.2/exploit blocks as differential fixtures.
3. **Legacy network audit:** remove or clearly quarantine unported Bitcoin
   params (`TestNet4Params`, `SimNetParams`, `SigNetParams`).
4. **Packaging & ops:** reproducible release binaries (`blkd`, `blkctl`,
   `addblock`, `findcheckpoint`, `gencerts`), Docker image publishing, and an
   optional systemd unit file.
5. **Upstream tracking:** periodically merge `btcsuite/btcd` security,
   networking, and storage improvements, and track `blackcoin-more` consensus
   changes and future protocol activations.
