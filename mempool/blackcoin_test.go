// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package mempool

import (
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil/v2"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/btcsuite/btcd/wire/v2"
)

func TestBlackcoinMempoolPolicy(t *testing.T) {
	if DefaultMinRelayTxFee != btcutil.Amount(blockchain.BlackcoinTxFeePerKB) {
		t.Fatalf("DefaultMinRelayTxFee=%d, want %d", DefaultMinRelayTxFee, blockchain.BlackcoinTxFeePerKB)
	}
	if got := calcMinRequiredTxRelayFee(101, DefaultMinRelayTxFee); got != 10100 {
		t.Fatalf("calcMinRequiredTxRelayFee(101)=%d, want 10100", got)
	}

	now := time.Unix(1796043700, 0)
	mp := New(&Config{
		Policy: Policy{
			MinRelayTxFee:     DefaultMinRelayTxFee,
			MaxTxVersion:      2,
			RejectReplacement: true,
		},
		ChainParams:    &chaincfg.MainNetParams,
		BestHeight:     func() int32 { return 6165000 },
		MedianTimePast: func() time.Time { return now.Add(-64 * time.Second) },
		AdjustedTime:   func() time.Time { return now },
	})

	// 1. Loose coinstake transaction must be rejected with RejectInvalid.
	csMsg := wire.NewMsgTx(2)
	csMsg.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{0xaa}, Index: 0}, []byte{0x51}, nil))
	csMsg.AddTxOut(wire.NewTxOut(0, nil))
	csMsg.AddTxOut(wire.NewTxOut(150000000, []byte{txscript.OP_TRUE}))
	if _, err := mp.ProcessTransaction(btcutil.NewTx(csMsg), false, false, 0); err == nil {
		t.Fatalf("loose coinstake transaction must be rejected")
	} else {
		code, ok := extractRejectCode(err)
		if !ok || code != wire.RejectInvalid || !strings.Contains(err.Error(), "individual coinstake") {
			t.Fatalf("unexpected loose coinstake error: code=%v (ok=%v) err=%v", code, ok, err)
		}
	}

	// 2. v1 transaction with timestamp > FutureDrift must be rejected with RejectNonstandard.
	futureV1 := wire.NewMsgTx(1)
	futureV1.Timestamp = now.Add(60 * time.Second)
	futureV1.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{0xbb}, Index: 0}, []byte{0x51}, nil))
	futureV1.AddTxOut(wire.NewTxOut(100000, []byte{txscript.OP_TRUE}))
	if _, err := mp.ProcessTransaction(btcutil.NewTx(futureV1), false, false, 0); err == nil {
		t.Fatalf("v1 transaction beyond FutureDrift must be rejected")
	} else {
		code, ok := extractRejectCode(err)
		if !ok || code != wire.RejectNonstandard || !strings.Contains(err.Error(), "FutureDrift") {
			t.Fatalf("unexpected FutureDrift error: code=%v (ok=%v) err=%v", code, ok, err)
		}
	}

	// 3. Fee floor enforced even for small transactions under V3.1+.
	smallTx := wire.NewMsgTx(2)
	smallTx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{0xcc}, Index: 0}, []byte{0x51}, nil))
	smallTx.AddTxOut(wire.NewTxOut(100000, []byte{txscript.OP_TRUE}))
	if err := mp.validateRelayFeeMet(btcutil.NewTx(smallTx), 9999, 80, nil, 6165001, true, false); err == nil {
		t.Fatalf("fee below BlackcoinMinTxFee (10000) must be rejected")
	}
	if err := mp.validateRelayFeeMet(btcutil.NewTx(smallTx), 10000, 80, nil, 6165001, true, false); err != nil {
		t.Fatalf("fee meeting BlackcoinMinTxFee (10000) must be accepted: %v", err)
	}

	// 4. RBF disabled when RejectReplacement is true.
	op := wire.OutPoint{Hash: chainhash.Hash{0xdd}, Index: 0}
	existing := wire.NewMsgTx(2)
	existing.AddTxIn(wire.NewTxIn(&op, nil, nil))
	existing.TxIn[0].Sequence = 0xfffffffd // signals BIP125 RBF
	existing.AddTxOut(wire.NewTxOut(100000, []byte{txscript.OP_TRUE}))
	mp.outpoints[op] = btcutil.NewTx(existing)

	repl := wire.NewMsgTx(2)
	repl.AddTxIn(wire.NewTxIn(&op, nil, nil))
	repl.AddTxOut(wire.NewTxOut(90000, []byte{txscript.OP_TRUE}))
	if _, err := mp.checkPoolDoubleSpend(btcutil.NewTx(repl)); err == nil {
		t.Fatalf("RBF replacement must be rejected when RejectReplacement is true")
	}
}
