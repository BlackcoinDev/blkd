// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcjson"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/btcsuite/btcd/wire/v2"
)

func TestBlackcoinRPCBlockFlagsAndJSON(t *testing.T) {
	if got := blackcoinBlockFlags(false); got != "proof-of-work" {
		t.Fatalf("blackcoinBlockFlags(false)=%q, want proof-of-work", got)
	}
	if got := blackcoinBlockFlags(true); got != "proof-of-stake" {
		t.Fatalf("blackcoinBlockFlags(true)=%q, want proof-of-stake", got)
	}

	mod := chainhash.Hash{0xaa, 0xbb}.String()

	powBlk := btcjson.GetBlockVerboseResult{
		Hash:     "00",
		Flags:    blackcoinBlockFlags(false),
		Modifier: mod,
	}
	powJSON, err := json.Marshal(powBlk)
	if err != nil {
		t.Fatal(err)
	}
	var powMap map[string]interface{}
	if err := json.Unmarshal(powJSON, &powMap); err != nil {
		t.Fatal(err)
	}
	if powMap["flags"] != "proof-of-work" || powMap["modifier"] != mod {
		t.Fatalf("unexpected PoW block JSON: %s", powJSON)
	}
	if _, exists := powMap["signature"]; exists {
		t.Fatalf("PoW block JSON must omit signature field: %s", powJSON)
	}

	posBlk := btcjson.GetBlockVerboseResult{
		Hash:      "01",
		Flags:     blackcoinBlockFlags(true),
		Modifier:  mod,
		Signature: "3045",
	}
	posJSON, err := json.Marshal(posBlk)
	if err != nil {
		t.Fatal(err)
	}
	var posMap map[string]interface{}
	if err := json.Unmarshal(posJSON, &posMap); err != nil {
		t.Fatal(err)
	}
	if posMap["flags"] != "proof-of-stake" || posMap["signature"] != "3045" {
		t.Fatalf("unexpected PoS block JSON: %s", posJSON)
	}

	hdr := btcjson.GetBlockHeaderVerboseResult{
		Hash:     "02",
		Flags:    blackcoinBlockFlags(true),
		Modifier: mod,
	}
	hdrJSON, err := json.Marshal(hdr)
	if err != nil {
		t.Fatal(err)
	}
	var hdrMap map[string]interface{}
	if err := json.Unmarshal(hdrJSON, &hdrMap); err != nil {
		t.Fatal(err)
	}
	if hdrMap["flags"] != "proof-of-stake" || hdrMap["modifier"] != mod {
		t.Fatalf("unexpected block header JSON: %s", hdrJSON)
	}
}

func TestBlackcoinRPCTxTimestamps(t *testing.T) {
	txTime := time.Unix(1700000000, 0)
	blkTime := time.Unix(1700000064, 0)
	blkHdr := &wire.BlockHeader{Timestamp: blkTime}

	makeTx := func(ver int32, ts time.Time) *wire.MsgTx {
		tx := wire.NewMsgTx(ver)
		tx.Timestamp = ts
		tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{0x01}, Index: 0}, nil, nil))
		tx.AddTxOut(wire.NewTxOut(100000, []byte{txscript.OP_TRUE}))
		return tx
	}

	// v1 unconfirmed: time equals serialized nTime.
	v1 := makeTx(1, txTime)
	res, err := createTxRawResult(&chaincfg.MainNetParams, v1, v1.TxHash().String(), nil, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time != txTime.Unix() || res.Blocktime != 0 {
		t.Fatalf("v1 unconfirmed got time=%d blocktime=%d, want %d/0", res.Time, res.Blocktime, txTime.Unix())
	}

	// v1 confirmed: time preserves nTime rather than being overwritten by blocktime.
	res, err = createTxRawResult(&chaincfg.MainNetParams, v1, v1.TxHash().String(), blkHdr, "abc", 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time != txTime.Unix() || res.Blocktime != blkTime.Unix() {
		t.Fatalf("v1 confirmed got time=%d blocktime=%d, want %d/%d", res.Time, res.Blocktime, txTime.Unix(), blkTime.Unix())
	}

	// v1 negative timestamp normalizes to 0.
	v1Neg := makeTx(1, time.Unix(-5, 0))
	res, err = createTxRawResult(&chaincfg.MainNetParams, v1Neg, v1Neg.TxHash().String(), nil, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time != 0 {
		t.Fatalf("v1 negative timestamp got time=%d, want 0", res.Time)
	}

	// v2 unconfirmed: time omitted (0).
	v2 := makeTx(2, txTime)
	res, err = createTxRawResult(&chaincfg.MainNetParams, v2, v2.TxHash().String(), nil, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time != 0 {
		t.Fatalf("v2 unconfirmed got time=%d, want 0", res.Time)
	}

	// v2 confirmed: time equals blocktime.
	res, err = createTxRawResult(&chaincfg.MainNetParams, v2, v2.TxHash().String(), blkHdr, "abc", 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time != blkTime.Unix() || res.Blocktime != blkTime.Unix() {
		t.Fatalf("v2 confirmed got time=%d blocktime=%d, want %d/%d", res.Time, res.Blocktime, blkTime.Unix(), blkTime.Unix())
	}

	// decoderawtransaction: v1 emits "time" (including 0); v2 omits "time".
	srv := &rpcServer{cfg: rpcserverConfig{ChainParams: &chaincfg.MainNetParams}}
	decodeJSON := func(tx *wire.MsgTx) map[string]interface{} {
		var buf bytes.Buffer
		if err := tx.Serialize(&buf); err != nil {
			t.Fatal(err)
		}
		cmd := btcjson.NewDecodeRawTransactionCmd(hex.EncodeToString(buf.Bytes()))
		out, err := handleDecodeRawTransaction(srv, cmd, nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	mV1Zero := decodeJSON(makeTx(1, time.Time{}))
	if val, ok := mV1Zero["time"]; !ok || val != float64(0) {
		t.Fatalf("v1 zero nTime decoderawtransaction must emit time:0, got %v", mV1Zero)
	}
	mV1 := decodeJSON(v1)
	if val, ok := mV1["time"]; !ok || val != float64(txTime.Unix()) {
		t.Fatalf("v1 decoderawtransaction got time=%v, want %d", val, txTime.Unix())
	}
	mV2 := decodeJSON(v2)
	if _, ok := mV2["time"]; ok {
		t.Fatalf("v2 decoderawtransaction must omit time, got %v", mV2)
	}
}
