// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package blockchain

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/btcsuite/btcd/address/v2"
	"github.com/btcsuite/btcd/btcutil/v2"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/database"
	_ "github.com/btcsuite/btcd/database/ffldb"
	"github.com/btcsuite/btcd/wire/v2"
)

type diffFixture struct {
	Source      string `json:"source"`
	PeerVersion uint32 `json:"peerVersion"`
	Addresses   struct {
		Legacy  string `json:"legacy"`
		SegWit  string `json:"segwit"`
		Taproot string `json:"taproot"`
	} `json:"addresses"`
	HeadersMsgHex string `json:"headersMsgHex"`
	Block16MsgHex string `json:"block16MsgHex"`
	Blocks        []struct {
		Height     int32  `json:"height"`
		Hash       string `json:"hash"`
		HeaderHex  string `json:"headerHex"`
		BlockHex   string `json:"blockHex"`
		MerkleRoot string `json:"merkleRoot"`
		Bits       string `json:"bits"`
		Flags      string `json:"flags"`
		Modifier   string `json:"modifier"`
		Time       int64  `json:"time"`
	} `json:"blocks"`
	Txs []struct {
		TxID    string `json:"txid"`
		WTxID   string `json:"wtxid"`
		Version int32  `json:"version"`
		HasTime bool   `json:"hasTime"`
		Time    int64  `json:"time"`
		Hex     string `json:"hex"`
	} `json:"txs"`
}

func TestBlackmoreRegtestDifferential(t *testing.T) {
	raw, err := os.ReadFile("testdata/blackmore_regtest_diff.json")
	if err != nil {
		t.Fatalf("read differential fixture: %v", err)
	}
	var fx diffFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal differential fixture: %v", err)
	}

	params := &chaincfg.RegressionNetParams

	// 1. Verify address encoding parity (legacy, SegWit blrt1q, Taproot blrt1p).
	for label, addrStr := range map[string]string{
		"legacy":  fx.Addresses.Legacy,
		"segwit":  fx.Addresses.SegWit,
		"taproot": fx.Addresses.Taproot,
	} {
		decoded, err := address.DecodeAddress(addrStr, params)
		if err != nil {
			t.Fatalf("DecodeAddress(%s=%s) failed: %v", label, addrStr, err)
		}
		if decoded.EncodeAddress() != addrStr {
			t.Fatalf("re-encoded %s addr = %s, want %s", label, decoded.EncodeAddress(), addrStr)
		}
	}

	// 2. Verify raw transaction deserialization, txid, wtxid, and nTime presence.
	for _, txFx := range fx.Txs {
		txBytes, err := hex.DecodeString(txFx.Hex)
		if err != nil {
			t.Fatalf("decode tx %s hex: %v", txFx.TxID, err)
		}
		var mtx wire.MsgTx
		if err := mtx.Deserialize(bytes.NewReader(txBytes)); err != nil {
			t.Fatalf("deserialize tx %s: %v", txFx.TxID, err)
		}
		if mtx.TxHash().String() != txFx.TxID {
			t.Fatalf("txid mismatch: got %s, want %s", mtx.TxHash(), txFx.TxID)
		}
		if mtx.WitnessHash().String() != txFx.WTxID {
			t.Fatalf("wtxid mismatch: got %s, want %s", mtx.WitnessHash(), txFx.WTxID)
		}
		if mtx.Version != txFx.Version {
			t.Fatalf("tx %s version mismatch: got %d, want %d", txFx.TxID, mtx.Version, txFx.Version)
		}
		if wire.HasTxTimestamp(mtx.Version) != txFx.HasTime {
			t.Fatalf("tx %s HasTxTimestamp=%v, want %v", txFx.TxID, wire.HasTxTimestamp(mtx.Version), txFx.HasTime)
		}
		if txFx.HasTime && mtx.Timestamp.Unix() != txFx.Time {
			t.Fatalf("tx %s timestamp=%d, want %d", txFx.TxID, mtx.Timestamp.Unix(), txFx.Time)
		}
	}

	// 2b. Verify live P2P wire messages captured from blackmored v29.5.0.
	if fx.PeerVersion != wire.MinPeerProtocolVersion {
		t.Fatalf("peerVersion=%d, want %d", fx.PeerVersion, wire.MinPeerProtocolVersion)
	}
	hdrMsgBytes, err := hex.DecodeString(fx.HeadersMsgHex)
	if err != nil {
		t.Fatalf("decode headersMsgHex: %v", err)
	}
	_, msg, _, err := wire.ReadMessageWithEncodingN(bytes.NewReader(hdrMsgBytes), fx.PeerVersion, params.Net, wire.WitnessEncoding)
	if err != nil {
		t.Fatalf("wire.ReadMessage(headers) failed: %v", err)
	}
	hdrsMsg, ok := msg.(*wire.MsgHeaders)
	if !ok {
		t.Fatalf("expected *wire.MsgHeaders, got %T", msg)
	}
	if len(hdrsMsg.Headers) != len(fx.Blocks)-1 {
		t.Fatalf("headers count=%d, want %d", len(hdrsMsg.Headers), len(fx.Blocks)-1)
	}
	for i, h := range hdrsMsg.Headers {
		if h.BlockHash().String() != fx.Blocks[i+1].Hash {
			t.Fatalf("wire header[%d] hash=%s, want %s", i, h.BlockHash(), fx.Blocks[i+1].Hash)
		}
	}

	blk16WireBytes, err := hex.DecodeString(fx.Block16MsgHex)
	if err != nil {
		t.Fatalf("decode block16MsgHex: %v", err)
	}
	_, bmsg, _, err := wire.ReadMessageWithEncodingN(bytes.NewReader(blk16WireBytes), fx.PeerVersion, params.Net, wire.WitnessEncoding)
	if err != nil {
		t.Fatalf("wire.ReadMessage(block 16) failed: %v", err)
	}
	blk16Msg, ok := bmsg.(*wire.MsgBlock)
	if !ok {
		t.Fatalf("expected *wire.MsgBlock, got %T", bmsg)
	}
	if blk16Msg.BlockHash().String() != fx.Blocks[16].Hash {
		t.Fatalf("wire block 16 hash=%s, want %s", blk16Msg.BlockHash(), fx.Blocks[16].Hash)
	}

	// 3. Spin up a real blkd BlockChain backed by ffldb and replay all blocks 0..14
	// produced by blackmored v29.5.0 (including SegWit v0 + Taproot spend block).
	dbPath := t.TempDir()
	db, err := database.Create("ffldb", dbPath, params.Net)
	if err != nil {
		t.Fatalf("database.Create: %v", err)
	}
	defer db.Close()

	chain, err := New(&Config{
		DB:          db,
		ChainParams: params,
		Checkpoints: params.Checkpoints,
		TimeSource:  NewMedianTime(),
	})
	if err != nil {
		t.Fatalf("blockchain.New: %v", err)
	}

	for _, bFx := range fx.Blocks {
		hdrBytes, err := hex.DecodeString(bFx.HeaderHex)
		if err != nil {
			t.Fatalf("height %d decode headerHex: %v", bFx.Height, err)
		}
		var hdr wire.BlockHeader
		if err := hdr.Deserialize(bytes.NewReader(hdrBytes)); err != nil {
			t.Fatalf("height %d deserialize header: %v", bFx.Height, err)
		}
		if hdr.BlockHash().String() != bFx.Hash {
			t.Fatalf("height %d header hash got %s, want %s", bFx.Height, hdr.BlockHash(), bFx.Hash)
		}
		if hdr.MerkleRoot.String() != bFx.MerkleRoot {
			t.Fatalf("height %d merkleRoot got %s, want %s", bFx.Height, hdr.MerkleRoot, bFx.MerkleRoot)
		}

		blkBytes, err := hex.DecodeString(bFx.BlockHex)
		if err != nil {
			t.Fatalf("height %d decode blockHex: %v", bFx.Height, err)
		}
		blk, err := btcutil.NewBlockFromBytes(blkBytes)
		if err != nil {
			t.Fatalf("height %d NewBlockFromBytes: %v", bFx.Height, err)
		}
		if blk.Hash().String() != bFx.Hash {
			t.Fatalf("height %d block hash got %s, want %s", bFx.Height, blk.Hash(), bFx.Hash)
		}

		if bFx.Height > 0 {
			isMain, isOrphan, err := chain.ProcessBlock(blk, BFNone)
			if err != nil {
				t.Fatalf("height %d ProcessBlock failed: %v", bFx.Height, err)
			}
			if !isMain || isOrphan {
				t.Fatalf("height %d ProcessBlock got isMain=%v isOrphan=%v, want true/false", bFx.Height, isMain, isOrphan)
			}
		}

		h, err := chainhash.NewHashFromStr(bFx.Hash)
		if err != nil {
			t.Fatal(err)
		}
		isPoS, mod, err := chain.BlackcoinBlockMeta(h)
		if err != nil {
			t.Fatalf("height %d BlackcoinBlockMeta: %v", bFx.Height, err)
		}
		wantPoS := bFx.Flags == "proof-of-stake"
		if isPoS != wantPoS {
			t.Fatalf("height %d isPoS=%v, want %v", bFx.Height, isPoS, wantPoS)
		}
		if mod.String() != bFx.Modifier {
			t.Fatalf("height %d stakeModifier mismatch:\n got: %s\nwant: %s", bFx.Height, mod, bFx.Modifier)
		}
	}
}

func TestBlackmoreRegtestPoSDifferential(t *testing.T) {
	raw, err := os.ReadFile("testdata/blackmore_regtest_pos_diff.json")
	if err != nil {
		t.Fatalf("read PoS differential fixture: %v", err)
	}
	var fx struct {
		Source     string `json:"source"`
		PosHeights []int  `json:"posHeights"`
		Blocks     []struct {
			Height     int32  `json:"height"`
			Hash       string `json:"hash"`
			HeaderHex  string `json:"headerHex"`
			BlockHex   string `json:"blockHex"`
			MerkleRoot string `json:"merkleRoot"`
			Bits       string `json:"bits"`
			Flags      string `json:"flags"`
			Modifier   string `json:"modifier"`
			Signature  string `json:"signature"`
			Time       int64  `json:"time"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal PoS differential fixture: %v", err)
	}
	if len(fx.PosHeights) == 0 {
		t.Fatalf("fixture contains no PoS blocks")
	}

	params := &chaincfg.RegressionNetParams
	db, err := database.Create("ffldb", t.TempDir(), params.Net)
	if err != nil {
		t.Fatalf("database.Create: %v", err)
	}
	defer db.Close()

	chain, err := New(&Config{
		DB:          db,
		ChainParams: params,
		Checkpoints: params.Checkpoints,
		TimeSource:  NewMedianTime(),
	})
	if err != nil {
		t.Fatalf("blockchain.New: %v", err)
	}

	// Pass 1: headers-first validation through ProcessBlockHeader (exercises
	// checkBlackcoinHeaderSanity and CheckBlockHeaderContext for PoS heights
	// 154, 161 (1b00ffff), 162 (207fffff), and 163-165).
	for _, bFx := range fx.Blocks {
		if bFx.Height == 0 {
			continue
		}
		hdrBytes, err := hex.DecodeString(bFx.HeaderHex)
		if err != nil {
			t.Fatalf("height %d decode headerHex: %v", bFx.Height, err)
		}
		var hdr wire.BlockHeader
		if err := hdr.Deserialize(bytes.NewReader(hdrBytes)); err != nil {
			t.Fatalf("height %d deserialize header: %v", bFx.Height, err)
		}
		if bFx.Flags == "proof-of-stake" {
			hdr.Flags = wire.BlockProofOfStake
		}
		if _, err := chain.ProcessBlockHeader(&hdr, BFNone, false); err != nil {
			t.Fatalf("height %d ProcessBlockHeader failed (flags=%s bits=%s): %v",
				bFx.Height, bFx.Flags, bFx.Bits, err)
		}
	}

	// Pass 2: full block validation through ProcessBlock (exercises
	// CheckProofOfStake, coinstake input-0 verification, OP_RETURN SignKey,
	// block signature verification, and rolling stake modifier parity).
	for _, bFx := range fx.Blocks {
		blkBytes, err := hex.DecodeString(bFx.BlockHex)
		if err != nil {
			t.Fatalf("height %d decode blockHex: %v", bFx.Height, err)
		}
		blk, err := btcutil.NewBlockFromBytes(blkBytes)
		if err != nil {
			t.Fatalf("height %d NewBlockFromBytes: %v", bFx.Height, err)
		}
		if blk.Hash().String() != bFx.Hash {
			t.Fatalf("height %d hash=%s, want %s", bFx.Height, blk.Hash(), bFx.Hash)
		}
		if bFx.Height > 0 {
			isMain, isOrphan, err := chain.ProcessBlock(blk, BFNone)
			if err != nil {
				t.Fatalf("height %d ProcessBlock failed (flags=%s): %v", bFx.Height, bFx.Flags, err)
			}
			if !isMain || isOrphan {
				t.Fatalf("height %d ProcessBlock got isMain=%v isOrphan=%v", bFx.Height, isMain, isOrphan)
			}
		}

		wantPoS := bFx.Flags == "proof-of-stake"
		if blk.MsgBlock().IsProofOfStake() != wantPoS {
			t.Fatalf("height %d IsProofOfStake=%v, want %v", bFx.Height, blk.MsgBlock().IsProofOfStake(), wantPoS)
		}
		if wantPoS && hex.EncodeToString(blk.MsgBlock().Signature) != bFx.Signature {
			t.Fatalf("height %d PoS block signature mismatch", bFx.Height)
		}

		h, _ := chainhash.NewHashFromStr(bFx.Hash)
		isPoS, mod, err := chain.BlackcoinBlockMeta(h)
		if err != nil {
			t.Fatalf("height %d BlackcoinBlockMeta: %v", bFx.Height, err)
		}
		if isPoS != wantPoS {
			t.Fatalf("height %d node isPoS=%v, want %v", bFx.Height, isPoS, wantPoS)
		}
		if mod.String() != bFx.Modifier {
			t.Fatalf("height %d stakeModifier mismatch:\n got: %s\nwant: %s", bFx.Height, mod, bFx.Modifier)
		}
	}
}
