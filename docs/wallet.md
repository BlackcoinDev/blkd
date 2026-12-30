# Wallet

blkd was intentionally developed without an integrated wallet for security
reasons. A separate Blackcoin wallet (`blkwallet`) is planned over RPC/PSBT;
until then, `blkctl --wallet` intentionally remains compatible with
[btcwallet](https://github.com/btcsuite/btcwallet) paths, config, and default
ports (`8332`/`18332`).
