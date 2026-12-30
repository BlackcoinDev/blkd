// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package cpuminer

import (
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil/v2"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/mining"
	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/btcsuite/btcd/wire/v2"
)

type stubTxSource struct{}

func (stubTxSource) LastUpdated() time.Time             { return time.Time{} }
func (stubTxSource) MiningDescs() []*mining.TxDesc      { return nil }
func (stubTxSource) HaveTransaction(*chainhash.Hash) bool { return false }

func TestBlackcoinSolveBlockUsesScryptPoWHash(t *testing.T) {
	params := &chaincfg.RegressionNetParams
	coinbase := wire.NewMsgTx(wire.BlackcoinTxVersion)
	coinbase.AddTxIn(wire.NewTxIn(
		&wire.OutPoint{Hash: chainhash.Hash{}, Index: wire.MaxPrevOutIndex},
		[]byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
		nil,
	))
	coinbase.AddTxOut(wire.NewTxOut(blockchain.CalcBlockSubsidy(1, params), []byte{txscript.OP_TRUE}))

	// Use regtest mindiff (0x207fffff, matching blackcoinRegTestPowLimit) so
	// solveBlock finishes in a few Scrypt hashes instead of ~65k hashes.
	const regtestMinDiffBits = 0x207fffff
	msgBlock := &wire.MsgBlock{
		Header: wire.BlockHeader{
			Version:   0x20000000, // version > 6: BlockHash is SHA256d, PoWHash is Scrypt
			Timestamp: time.Unix(1700000000, 0),
			Bits:      regtestMinDiffBits,
		},
		Transactions: []*wire.MsgTx{coinbase},
	}

	g := mining.NewBlkTmplGenerator(&mining.Policy{}, params, stubTxSource{}, nil, nil, nil, nil)
	m := &CPUMiner{
		g:            g,
		updateHashes: make(chan uint64, 1),
		cfg: Config{
			ChainParams: params,
		},
	}

	// Long ticker prevents BestSnapshot() from firing on the stub generator.
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	if !m.solveBlock(msgBlock, 1, ticker, make(chan struct{})) {
		t.Fatalf("solveBlock failed to find a valid regtest nonce")
	}

	powHash := msgBlock.Header.PoWHash()
	blockHash := msgBlock.Header.BlockHash()
	if powHash == blockHash {
		t.Fatalf("expected version > 6 PoWHash (Scrypt) and BlockHash (SHA256d) to differ")
	}
	target := blockchain.CompactToBig(msgBlock.Header.Bits)
	if blockchain.HashToBig(&powHash).Cmp(target) > 0 {
		t.Fatalf("solved nonce failed Scrypt PoW check: powHash=%s target=%064x", powHash, target)
	}
	if err := blockchain.CheckProofOfWork(btcutil.NewBlock(msgBlock), params.PowLimit); err != nil {
		t.Fatalf("CheckProofOfWork rejected solved block: %v", err)
	}
}
