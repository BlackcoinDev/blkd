// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcjson"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/database"
	_ "github.com/btcsuite/btcd/database/ffldb"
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
	if res.Time == nil || *res.Time != txTime.Unix() || res.Blocktime != 0 {
		t.Fatalf("v1 unconfirmed got time=%v blocktime=%d, want %d/0", res.Time, res.Blocktime, txTime.Unix())
	}

	// v1 confirmed: time preserves nTime rather than being overwritten by blocktime.
	res, err = createTxRawResult(&chaincfg.MainNetParams, v1, v1.TxHash().String(), blkHdr, "abc", 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time == nil || *res.Time != txTime.Unix() || res.Blocktime != blkTime.Unix() {
		t.Fatalf("v1 confirmed got time=%v blocktime=%d, want %d/%d", res.Time, res.Blocktime, txTime.Unix(), blkTime.Unix())
	}

	// v1 zero/negative timestamp normalizes to 0 and still emits "time": 0 in JSON.
	v1Neg := makeTx(1, time.Unix(-5, 0))
	res, err = createTxRawResult(&chaincfg.MainNetParams, v1Neg, v1Neg.TxHash().String(), blkHdr, "abc", 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time == nil || *res.Time != 0 {
		t.Fatalf("v1 negative timestamp got time=%v, want 0", res.Time)
	}
	rawV1Neg, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var mV1Neg map[string]interface{}
	if err := json.Unmarshal(rawV1Neg, &mV1Neg); err != nil {
		t.Fatal(err)
	}
	if val, ok := mV1Neg["time"]; !ok || val != float64(0) {
		t.Fatalf("TxRawResult for v1 zero/negative nTime must emit time:0, got %s", rawV1Neg)
	}

	// v2 unconfirmed: time is nil and omitted from JSON.
	v2 := makeTx(2, txTime)
	res, err = createTxRawResult(&chaincfg.MainNetParams, v2, v2.TxHash().String(), nil, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time != nil {
		t.Fatalf("v2 unconfirmed got time=%d, want nil", *res.Time)
	}
	rawV2, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var mV2Unconf map[string]interface{}
	if err := json.Unmarshal(rawV2, &mV2Unconf); err != nil {
		t.Fatal(err)
	}
	if _, ok := mV2Unconf["time"]; ok {
		t.Fatalf("TxRawResult for unconfirmed v2 must omit time, got %s", rawV2)
	}

	// v2 confirmed: time equals blocktime.
	res, err = createTxRawResult(&chaincfg.MainNetParams, v2, v2.TxHash().String(), blkHdr, "abc", 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	if res.Time == nil || *res.Time != blkTime.Unix() || res.Blocktime != blkTime.Unix() {
		t.Fatalf("v2 confirmed got time=%v blocktime=%d, want %d/%d", res.Time, res.Blocktime, blkTime.Unix(), blkTime.Unix())
	}

	// SearchRawTransactionsResult uses the same shared blackcoinTxRPCTime helper.
	srt := btcjson.SearchRawTransactionsResult{
		Txid: "01",
		Time: blackcoinTxRPCTime(v1Neg, blkHdr),
	}
	rawSRT, err := json.Marshal(srt)
	if err != nil {
		t.Fatal(err)
	}
	var mSRT map[string]interface{}
	if err := json.Unmarshal(rawSRT, &mSRT); err != nil {
		t.Fatal(err)
	}
	if val, ok := mSRT["time"]; !ok || val != float64(0) {
		t.Fatalf("SearchRawTransactionsResult for v1 zero/negative nTime must emit time:0, got %s", rawSRT)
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

func TestBlackcoinRPCGetBlockChainInfoHeadersAhead(t *testing.T) {
	raw, err := os.ReadFile("blockchain/testdata/blackmore_regtest_diff.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx struct {
		Blocks []struct {
			Height    int32  `json:"height"`
			HeaderHex string `json:"headerHex"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	params := &chaincfg.RegressionNetParams
	db, err := database.Create("ffldb", t.TempDir(), params.Net)
	if err != nil {
		t.Fatalf("database.Create: %v", err)
	}
	defer db.Close()

	chain, err := blockchain.New(&blockchain.Config{
		DB:          db,
		ChainParams: params,
		Checkpoints: params.Checkpoints,
		TimeSource:  blockchain.NewMedianTime(),
	})
	if err != nil {
		t.Fatalf("blockchain.New: %v", err)
	}

	// Process headers 1..3 without connecting full blocks.
	for _, b := range fx.Blocks {
		if b.Height == 0 || b.Height > 3 {
			continue
		}
		hb, err := hex.DecodeString(b.HeaderHex)
		if err != nil {
			t.Fatal(err)
		}
		var hdr wire.BlockHeader
		if err := hdr.Deserialize(bytes.NewReader(hb)); err != nil {
			t.Fatal(err)
		}
		if _, err := chain.ProcessBlockHeader(&hdr, blockchain.BFNone, false); err != nil {
			t.Fatalf("ProcessBlockHeader(%d): %v", b.Height, err)
		}
	}

	oldCfg := cfg
	cfg = &config{}
	defer func() { cfg = oldCfg }()

	srv := &rpcServer{cfg: rpcserverConfig{Chain: chain, ChainParams: params}}
	res, err := handleGetBlockChainInfo(srv, nil, nil)
	if err != nil {
		t.Fatalf("handleGetBlockChainInfo: %v", err)
	}
	info, ok := res.(*btcjson.GetBlockChainInfoResult)
	if !ok {
		t.Fatalf("unexpected result type %T", res)
	}
	if info.Blocks != 0 || info.Headers != 3 {
		t.Fatalf("got blocks=%d headers=%d, want blocks=0 headers=3", info.Blocks, info.Headers)
	}
}
