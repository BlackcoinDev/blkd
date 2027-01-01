module github.com/btcsuite/btcd/chaincfg/v2

go 1.26.12

require (
	github.com/btcsuite/btcd/chainhash/v2 v2.0.0
	github.com/btcsuite/btcd/wire/v2 v2.0.0
	github.com/stretchr/testify v1.12.1
)

require (
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace (
	github.com/btcsuite/btcd/chainhash/v2 => ../chainhash
	github.com/btcsuite/btcd/wire/v2 => ../wire
)
