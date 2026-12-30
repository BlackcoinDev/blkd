// Copyright (c) 2014-2026 The btcsuite developers
// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package chaincfg

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func assertBlackcoinGenesis(t *testing.T, p *Params) {
	t.Helper()

	var buf bytes.Buffer
	require.NoError(t, p.GenesisBlock.Serialize(&buf))

	hash := p.GenesisBlock.BlockHash()
	require.True(t, p.GenesisHash.IsEqual(&hash),
		"genesis hash mismatch: got %s want %s", hash, p.GenesisHash)

	txHash := p.GenesisBlock.Transactions[0].TxHash()
	require.True(t, p.GenesisBlock.Header.MerkleRoot.IsEqual(&txHash),
		"genesis merkle root mismatch: got %s want %s",
		txHash, p.GenesisBlock.Header.MerkleRoot)
}

// TestGenesisBlock tests the Blackcoin mainnet genesis block.
func TestGenesisBlock(t *testing.T) {
	assertBlackcoinGenesis(t, &MainNetParams)
}

// TestRegTestGenesisBlock tests the Blackcoin regtest genesis block.
func TestRegTestGenesisBlock(t *testing.T) {
	assertBlackcoinGenesis(t, &RegressionNetParams)
}

// TestTestNet3GenesisBlock tests the Blackcoin testnet genesis block.
func TestTestNet3GenesisBlock(t *testing.T) {
	assertBlackcoinGenesis(t, &TestNet3Params)
}

// TestTestNet4GenesisBlock is skipped because TestNet4 is unported in
// Blackcoin More v29.x-dev.
func TestTestNet4GenesisBlock(t *testing.T) {
	t.Skip("legacy unported Bitcoin TestNet4 network")
}

// TestSimNetGenesisBlock is skipped because SimNet is an unported legacy
// Bitcoin test network.
func TestSimNetGenesisBlock(t *testing.T) {
	t.Skip("legacy unported Bitcoin SimNet network")
}

// TestSigNetGenesisBlock is skipped because SigNet is not registered in this
// Blackcoin fork.
func TestSigNetGenesisBlock(t *testing.T) {
	t.Skip("legacy unported Bitcoin SigNet network")
}
