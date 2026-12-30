// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package txscript

import (
	"bytes"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/wire/v2"
)

func TestBlackcoinMaxOpReturnRelay(t *testing.T) {
	if MaxDataCarrierSize != 220 {
		t.Fatalf("MaxDataCarrierSize=%d, want 220", MaxDataCarrierSize)
	}
	if MaxOpReturnRelay != 223 {
		t.Fatalf("MaxOpReturnRelay=%d, want 223", MaxOpReturnRelay)
	}

	payload := make([]byte, MaxDataCarrierSize)

	// Minimal push: OP_RETURN + OP_PUSHDATA1 + len(220) + 220 bytes = 223 bytes.
	minimal := make([]byte, 0, 223)
	minimal = append(minimal, OP_RETURN, OP_PUSHDATA1, byte(len(payload)))
	minimal = append(minimal, payload...)
	if len(minimal) != MaxOpReturnRelay {
		t.Fatalf("minimal script len=%d, want %d", len(minimal), MaxOpReturnRelay)
	}
	if !isNullDataScript(0, minimal) {
		t.Fatalf("expected 223-byte minimal OP_RETURN script to be accepted")
	}

	// Non-minimal OP_PUSHDATA2: 224 bytes total must be rejected.
	pushData2 := make([]byte, 0, 224)
	pushData2 = append(pushData2, OP_RETURN, OP_PUSHDATA2, byte(len(payload)), 0x00)
	pushData2 = append(pushData2, payload...)
	if isNullDataScript(0, pushData2) {
		t.Fatalf("expected 224-byte OP_PUSHDATA2 OP_RETURN script to be rejected")
	}

	// Non-minimal OP_PUSHDATA4: 226 bytes total must be rejected.
	pushData4 := make([]byte, 0, 226)
	pushData4 = append(pushData4, OP_RETURN, OP_PUSHDATA4, byte(len(payload)), 0x00, 0x00, 0x00)
	pushData4 = append(pushData4, payload...)
	if isNullDataScript(0, pushData4) {
		t.Fatalf("expected 226-byte OP_PUSHDATA4 OP_RETURN script to be rejected")
	}
}

func TestBlackcoinSighashTimestamp(t *testing.T) {
	makeTx := func(version int32, ts time.Time) *wire.MsgTx {
		tx := wire.NewMsgTx(version)
		tx.Timestamp = ts
		tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{0x01}, Index: 0}, nil, nil))
		tx.AddTxOut(wire.NewTxOut(100000, []byte{OP_TRUE}))
		return tx
	}

	t1 := time.Unix(1700000000, 0)
	t2 := time.Unix(1700000064, 0)
	p2wpkh := make([]byte, 22)
	p2wpkh[0] = OP_0
	p2wpkh[1] = 20
	p2tr := make([]byte, 34)
	p2tr[0] = OP_1
	p2tr[1] = 32
	prevP2WPKH := NewCannedPrevOutputFetcher(p2wpkh, 200000)
	prevP2TR := NewCannedPrevOutputFetcher(p2tr, 200000)

	// Legacy sighash: v1 commits to nTime; v2 ignores Timestamp.
	legV1A, err := CalcSignatureHash([]byte{OP_TRUE}, SigHashAll, makeTx(1, t1), 0)
	if err != nil {
		t.Fatal(err)
	}
	legV1B, err := CalcSignatureHash([]byte{OP_TRUE}, SigHashAll, makeTx(1, t2), 0)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(legV1A, legV1B) {
		t.Fatalf("legacy v1 sighash must commit to nTime")
	}

	legV2A, err := CalcSignatureHash([]byte{OP_TRUE}, SigHashAll, makeTx(2, t1), 0)
	if err != nil {
		t.Fatal(err)
	}
	legV2B, err := CalcSignatureHash([]byte{OP_TRUE}, SigHashAll, makeTx(2, t2), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(legV2A, legV2B) {
		t.Fatalf("legacy v2 sighash must ignore Timestamp")
	}

	// SegWit v0 (BIP143) sighash: v1 commits to nTime; v2 ignores Timestamp.
	witV1ATx := makeTx(1, t1)
	witV1BTx := makeTx(1, t2)
	witV1A, err := CalcWitnessSigHash(p2wpkh, NewTxSigHashes(witV1ATx, prevP2WPKH), SigHashAll, witV1ATx, 0, 200000)
	if err != nil {
		t.Fatal(err)
	}
	witV1B, err := CalcWitnessSigHash(p2wpkh, NewTxSigHashes(witV1BTx, prevP2WPKH), SigHashAll, witV1BTx, 0, 200000)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(witV1A, witV1B) {
		t.Fatalf("segwit v0 sighash for v1 tx must commit to nTime")
	}

	witV2ATx := makeTx(2, t1)
	witV2BTx := makeTx(2, t2)
	witV2A, err := CalcWitnessSigHash(p2wpkh, NewTxSigHashes(witV2ATx, prevP2WPKH), SigHashAll, witV2ATx, 0, 200000)
	if err != nil {
		t.Fatal(err)
	}
	witV2B, err := CalcWitnessSigHash(p2wpkh, NewTxSigHashes(witV2BTx, prevP2WPKH), SigHashAll, witV2BTx, 0, 200000)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(witV2A, witV2B) {
		t.Fatalf("segwit v0 sighash for v2 tx must ignore Timestamp")
	}

	// Pre-1970 (negative Unix) timestamps normalize to 0, matching wire encoding.
	zeroTx := makeTx(1, time.Time{})
	negTx := makeTx(1, time.Unix(-1, 0))
	witZero, err := CalcWitnessSigHash(p2wpkh, NewTxSigHashes(zeroTx, prevP2WPKH), SigHashAll, zeroTx, 0, 200000)
	if err != nil {
		t.Fatal(err)
	}
	witNeg, err := CalcWitnessSigHash(p2wpkh, NewTxSigHashes(negTx, prevP2WPKH), SigHashAll, negTx, 0, 200000)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(witZero, witNeg) {
		t.Fatalf("segwit v0 sighash must normalize negative Timestamp to nTime=0")
	}
	legZero, err := CalcSignatureHash([]byte{OP_TRUE}, SigHashAll, zeroTx, 0)
	if err != nil {
		t.Fatal(err)
	}
	legNeg, err := CalcSignatureHash([]byte{OP_TRUE}, SigHashAll, negTx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(legZero, legNeg) {
		t.Fatalf("legacy v1 sighash must normalize negative Timestamp to nTime=0")
	}

	// Taproot (BIP341) sighash: never commits to nTime (even for v1).
	trV1ATx := makeTx(1, t1)
	trV1BTx := makeTx(1, t2)
	trV1A, err := CalcTaprootSignatureHash(NewTxSigHashes(trV1ATx, prevP2TR), SigHashDefault, trV1ATx, 0, prevP2TR)
	if err != nil {
		t.Fatal(err)
	}
	trV1B, err := CalcTaprootSignatureHash(NewTxSigHashes(trV1BTx, prevP2TR), SigHashDefault, trV1BTx, 0, prevP2TR)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(trV1A, trV1B) {
		t.Fatalf("taproot v1 sighash must NOT commit to nTime")
	}
}
