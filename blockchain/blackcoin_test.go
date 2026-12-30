// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package blockchain

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/ecdsa"
	"github.com/btcsuite/btcd/btcutil/v2"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/btcsuite/btcd/wire/v2"
)

func TestBlackcoinStakeModifierAndTimestamps(t *testing.T) {
	params := &chaincfg.MainNetParams

	if mod := ComputeStakeModifier(nil, chainhash.Hash{0x01}); mod != (chainhash.Hash{}) {
		t.Fatalf("expected zero modifier for genesis parent, got %s", mod)
	}

	parent := &blockNode{stakeModifier: chainhash.Hash{0xaa}}
	kernel := chainhash.Hash{0xbb}
	var raw [chainhash.HashSize * 2]byte
	copy(raw[:32], kernel[:])
	copy(raw[32:], parent.stakeModifier[:])
	want := chainhash.DoubleHashH(raw[:])
	if got := ComputeStakeModifier(parent, kernel); got != want {
		t.Fatalf("ComputeStakeModifier mismatch: got %s want %s", got, want)
	}

	// FutureDrift: +600s pre-V2, +15s V2+, +86400s on regtest.
	if got := FutureDrift(100, 1400000000, params); got != 1400000600 {
		t.Fatalf("pre-V2 FutureDrift=%d, want 1400000600", got)
	}
	if got := FutureDrift(500000, 1796043632, params); got != 1796043647 {
		t.Fatalf("V2+ FutureDrift=%d, want 1796043647", got)
	}
	if got := FutureDrift(10, 1796043632, &chaincfg.RegressionNetParams); got != 1796043632+86400 {
		t.Fatalf("regtest FutureDrift=%d, want +86400", got)
	}

	// CheckCoinStakeTimestamp: 16s mask under V2+.
	if !CheckCoinStakeTimestamp(1400000001, 1400000001, params) {
		t.Fatalf("pre-V2 unmasked equal timestamp should pass")
	}
	if CheckCoinStakeTimestamp(1796043633, 1796043633, params) {
		t.Fatalf("V2+ unmasked timestamp should fail")
	}
	if !CheckCoinStakeTimestamp(1796043632, 1796043632, params) {
		t.Fatalf("V2+ 16s-aligned timestamp should pass")
	}
}

func TestBlackcoinMinFeeAndDifficultyTransitions(t *testing.T) {
	params := &chaincfg.MainNetParams
	v31Time := params.Blackcoin.ProtocolV3_1Time + 1

	if got := CalcBlackcoinMinFeeForSize(100, v31Time, params); got != BlackcoinMinTxFee {
		t.Fatalf("min fee for 100 vB=%d, want %d", got, BlackcoinMinTxFee)
	}
	if got := CalcBlackcoinMinFeeForSize(101, v31Time, params); got != 10100 {
		t.Fatalf("min fee for 101 vB=%d, want 10100", got)
	}
	if got := CalcBlackcoinMinFeeForSize(250, v31Time, params); got != 25000 {
		t.Fatalf("min fee for 250 vB=%d, want 25000", got)
	}

	// PermittedDifficultyTransition: forged jump rejected, height 319002 allowed.
	if PermittedDifficultyTransition(params, 500000, 0x1b04864c, 0x03000001) {
		t.Fatalf("forged difficulty jump should be rejected")
	}
	if !PermittedDifficultyTransition(params, 10000, 0x1e0fffff, 0x03000001) {
		t.Fatalf("mixed PoW/PoS era should be skipped")
	}
	v1Bits := BigToCompact(params.Blackcoin.PosLimit)
	v2Bits := BigToCompact(params.Blackcoin.PosLimitV2)
	if !PermittedDifficultyTransition(params, 319002, v1Bits, v2Bits) {
		t.Fatalf("historical V1->V2 transition block 319002 must be allowed")
	}

	// Retargeting: regtest always returns 0x207fffff once two prev blocks exist.
	g := &blockNode{height: 0, timestamp: 1393221600, bits: 0x1f00ffff}
	b1 := &blockNode{parent: g, height: 1, timestamp: 1393221664, bits: 0x1f00ffff}
	b2 := &blockNode{parent: b1, height: 2, timestamp: 1393221728, bits: 0x1f00ffff}
	if got := GetNextBlackcoinTargetRequired(b2, &chaincfg.RegressionNetParams, false); got != 0x207fffff {
		t.Fatalf("regtest target=%#x, want 0x207fffff", got)
	}

	// Mainnet V3 10x spacing cap check.
	m0 := &blockNode{height: 0, timestamp: 1700000000, bits: v2Bits, flags: wire.BlockProofOfStake}
	m1 := &blockNode{parent: m0, height: 1, timestamp: 1700000064, bits: v2Bits, flags: wire.BlockProofOfStake}
	m2 := &blockNode{parent: m1, height: 2, timestamp: 1700010000, bits: v2Bits, flags: wire.BlockProofOfStake}
	if got := GetNextBlackcoinTargetRequired(m2, params, true); got != v2Bits {
		t.Fatalf("expected capped V3 PoS target clamped at posLimitV2 (%#x), got %#x", v2Bits, got)
	}
}

func TestBlackcoinBlockSignatureP2PKAndOpReturn(t *testing.T) {
	priv, err := btcec.NewPrivateKey()
	if err != nil {
		t.Fatalf("NewPrivateKey failed: %v", err)
	}
	pubBytes := priv.PubKey().SerializeCompressed()

	buildPoSBlock := func(vout1Script []byte) *btcutil.Block {
		cb := wire.NewMsgTx(2)
		cb.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: wire.MaxPrevOutIndex}, []byte{0x01, 0x01}, nil))
		cb.AddTxOut(wire.NewTxOut(0, nil))

		cs := wire.NewMsgTx(2)
		cs.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{0xaa}, Index: 0}, []byte{0x51}, nil))
		cs.AddTxOut(wire.NewTxOut(0, nil))
		cs.AddTxOut(wire.NewTxOut(150000000, vout1Script))

		msg := wire.NewMsgBlock(&wire.BlockHeader{
			Version:   7,
			Timestamp: time.Unix(1796043632, 0),
			Bits:      0x1b04864c,
			Flags:     wire.BlockProofOfStake,
		})
		msg.AddTransaction(cb)
		msg.AddTransaction(cs)
		hash := msg.BlockHash()
		msg.Signature = ecdsa.Sign(priv, hash[:]).Serialize()
		return btcutil.NewBlock(msg)
	}

	// P2PK carrier.
	p2pk, err := txscript.NewScriptBuilder().AddData(pubBytes).AddOp(txscript.OP_CHECKSIG).Script()
	if err != nil {
		t.Fatalf("build P2PK script: %v", err)
	}
	if err := CheckBlockSignature(buildPoSBlock(p2pk)); err != nil {
		t.Fatalf("valid P2PK block signature rejected: %v", err)
	}

	// OP_RETURN SignKey carrier.
	opRet, err := txscript.NewScriptBuilder().AddOp(txscript.OP_RETURN).AddData(pubBytes).Script()
	if err != nil {
		t.Fatalf("build OP_RETURN script: %v", err)
	}
	if err := CheckBlockSignature(buildPoSBlock(opRet)); err != nil {
		t.Fatalf("valid OP_RETURN block signature rejected: %v", err)
	}

	// Tampered signature must fail.
	bad := buildPoSBlock(opRet)
	bad.MsgBlock().Signature[len(bad.MsgBlock().Signature)-1] ^= 0xff
	if err := CheckBlockSignature(bad); err == nil {
		t.Fatalf("tampered block signature must fail")
	}

	// PoW block with signature must fail.
	powMsg := wire.NewMsgBlock(&wire.BlockHeader{Version: 7, Timestamp: time.Unix(1796043632, 0)})
	cb := wire.NewMsgTx(2)
	cb.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: wire.MaxPrevOutIndex}, []byte{0x01, 0x01}, nil))
	cb.AddTxOut(wire.NewTxOut(0, nil))
	powMsg.AddTransaction(cb)
	powMsg.Signature = []byte{0x01}
	if err := CheckBlockSignature(btcutil.NewBlock(powMsg)); err == nil {
		t.Fatalf("PoW block with non-empty signature must fail")
	}
}

func TestBlackcoinUnknownWitnessAndSanity(t *testing.T) {
	params := &chaincfg.MainNetParams

	mkBlk := func(ver int32, txTime int64, pkScript []byte) *btcutil.Block {
		cb := wire.NewMsgTx(ver)
		cb.Timestamp = time.Unix(txTime, 0)
		cb.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: wire.MaxPrevOutIndex}, []byte{0x01, 0x01}, nil))
		cb.AddTxOut(wire.NewTxOut(0, pkScript))
		msg := wire.NewMsgBlock(&wire.BlockHeader{
			Version:   7,
			Timestamp: time.Unix(1796043632, 0),
			Bits:      0x1b04864c,
		})
		msg.AddTransaction(cb)
		return btcutil.NewBlock(msg)
	}

	// Witness v2 output rejected by CheckUnknownWitnessVersions.
	w2 := append([]byte{txscript.OP_2, 0x20}, make([]byte, 32)...)
	if err := CheckUnknownWitnessVersions(mkBlk(2, 0, w2)); err == nil {
		t.Fatalf("expected unknown witness version 2 to be rejected")
	}
	// Witness v1 (P2TR) output allowed.
	w1 := append([]byte{txscript.OP_1, 0x20}, make([]byte, 32)...)
	if err := CheckUnknownWitnessVersions(mkBlk(2, 0, w1)); err != nil {
		t.Fatalf("expected witness v1 (Taproot) to be allowed: %v", err)
	}
	// V3.2: v1 tx with nTime > block.nTime must fail.
	if err := CheckBlackcoinBlockSanity(mkBlk(1, 1796043700, nil), params, 6165000, false); err == nil {
		t.Fatalf("expected V3.2 v1 tx nTime > block.nTime to be rejected")
	}
}

func TestBlackcoinKernelHashAndUtxoSerialization(t *testing.T) {
	prevNode := &blockNode{stakeModifier: chainhash.Hash{0x11}}
	prevOut := wire.OutPoint{Hash: chainhash.Hash{0x22}, Index: 1}
	var buf [chainhash.HashSize + 4 + chainhash.HashSize + 4 + 4]byte
	copy(buf[0:32], prevNode.stakeModifier[:])
	binary.LittleEndian.PutUint32(buf[32:36], 1700000000)
	copy(buf[36:68], prevOut.Hash[:])
	binary.LittleEndian.PutUint32(buf[68:72], prevOut.Index)
	binary.LittleEndian.PutUint32(buf[72:76], 1796043632)

	// With max target bits and positive weight, kernel check passes.
	if !CheckStakeKernelHash(prevNode, 0x207fffff, 1700000000, 100000000, prevOut, 1796043632) {
		t.Fatalf("expected easy kernel check to pass")
	}
	// Timestamp violation must fail.
	if CheckStakeKernelHash(prevNode, 0x207fffff, 1796043700, 100000000, prevOut, 1796043632) {
		t.Fatalf("expected nTimeTx < blockFromTime to fail")
	}

	// UtxoEntry serialization preserves IsCoinStake and TxTime.
	orig := &UtxoEntry{
		amount:      500000000,
		pkScript:    []byte{txscript.OP_TRUE},
		blockHeight: 123456,
		txTime:      1700001234,
		packedFlags: tfCoinStake,
	}
	raw, err := serializeUtxoEntry(orig)
	if err != nil {
		t.Fatalf("serializeUtxoEntry failed: %v", err)
	}
	got, err := deserializeUtxoEntry(raw)
	if err != nil {
		t.Fatalf("deserializeUtxoEntry failed: %v", err)
	}
	if !got.IsCoinStake() || got.IsCoinBase() || got.TxTime() != orig.txTime || got.BlockHeight() != orig.blockHeight || got.Amount() != orig.amount {
		t.Fatalf("UTXO roundtrip mismatch: got=%+v want=%+v", got, orig)
	}

	// SpentTxOut serialization preserves IsCoinStake and TxTime.
	stxoOrig := &SpentTxOut{
		Amount:      orig.amount,
		PkScript:    orig.pkScript,
		Height:      orig.blockHeight,
		IsCoinStake: true,
		TxTime:      orig.txTime,
	}
	sbuf := make([]byte, spentTxOutSerializeSize(stxoOrig))
	putSpentTxOut(sbuf, stxoOrig)
	var stxoGot SpentTxOut
	if _, err := decodeSpentTxOut(sbuf, &stxoGot); err != nil {
		t.Fatalf("decodeSpentTxOut failed: %v", err)
	}
	if !stxoGot.IsCoinStake || stxoGot.IsCoinBase || stxoGot.TxTime != stxoOrig.TxTime || stxoGot.Height != stxoOrig.Height || !bytes.Equal(stxoGot.PkScript, stxoOrig.PkScript) {
		t.Fatalf("SpentTxOut roundtrip mismatch: got=%+v want=%+v", stxoGot, stxoOrig)
	}
}

func TestBlackcoinReviewRegressions(t *testing.T) {
	params := &chaincfg.MainNetParams

	// 1. CalcBlockSubsidy / CalcBlockSubsidyForType return PoW (10,000 BLK) and PoS (1.5 BLK).
	if got := CalcBlockSubsidy(100, params); got != BlackcoinPoWSubsidy {
		t.Fatalf("CalcBlockSubsidy=%d, want %d", got, BlackcoinPoWSubsidy)
	}
	if got := CalcBlockSubsidyForType(100, params, true); got != BlackcoinPoSSubsidy {
		t.Fatalf("CalcBlockSubsidyForType(PoS)=%d, want %d", got, BlackcoinPoSSubsidy)
	}

	// 1b. PoS header bound must enforce PosLimit even when PosLimit < PowLimit (testnet).
	testParams := &chaincfg.TestNet3Params
	tsTest := NewMedianTime()
	nowTest := tsTest.AdjustedTime().Unix() &^ 0xf
	easyTestPoS := &wire.BlockHeader{
		Version:   7,
		Timestamp: time.Unix(nowTest, 0),
		Bits:      BigToCompact(testParams.PowLimit), // easier than PosLimit on testnet
		Flags:     wire.BlockProofOfStake,
	}
	if err := checkBlackcoinHeaderSanity(easyTestPoS, testParams, tsTest, BFNone, 3056000); err == nil {
		t.Fatalf("testnet PoS header with target > PosLimit must be rejected even when < PowLimit")
	}
	// Legacy params without PosLimit must reject PoS headers without panicking.
	if err := checkBlackcoinHeaderSanity(easyTestPoS, &chaincfg.SimNetParams, tsTest, BFNone, 1); err == nil {
		t.Fatalf("PoS header on network without PosLimit must be rejected")
	}

	// 2. SetBlackcoinMeta clears stale PoS flag for PoW blocks and marks dirty.
	bi := newBlockIndex(nil, params)
	node := &blockNode{height: 1, flags: wire.BlockProofOfStake}
	newMod := chainhash.Hash{0x99}
	bi.SetBlackcoinMeta(node, false, newMod)
	if node.flags&wire.BlockProofOfStake != 0 {
		t.Fatalf("expected BlockProofOfStake to be cleared on PoW block")
	}
	if node.stakeModifier != newMod {
		t.Fatalf("expected stakeModifier=%s, got %s", newMod, node.stakeModifier)
	}
	if _, dirty := bi.dirty[node]; !dirty {
		t.Fatalf("expected node to be marked dirty after SetBlackcoinMeta")
	}

	// 3. deserializeBlockRow reads appended flags and stakeModifier.
	var row bytes.Buffer
	hdr := node.Header()
	hdr.Version = 7
	hdr.Timestamp = time.Unix(1796043632, 0)
	if err := hdr.Serialize(&row); err != nil {
		t.Fatalf("header.Serialize failed: %v", err)
	}
	row.WriteByte(byte(statusValid))
	var fbuf [4]byte
	binary.LittleEndian.PutUint32(fbuf[:], wire.BlockProofOfStake|wire.BlockStakeModifier)
	row.Write(fbuf[:])
	row.Write(newMod[:])

	_, st, gotFlags, gotMod, err := deserializeBlockRow(row.Bytes())
	if err != nil {
		t.Fatalf("deserializeBlockRow failed: %v", err)
	}
	if st != statusValid || gotFlags != wire.BlockProofOfStake|wire.BlockStakeModifier || gotMod != newMod {
		t.Fatalf("deserializeBlockRow mismatch: st=%v flags=%#x mod=%s", st, gotFlags, gotMod)
	}

	// 4. checkBlackcoinHeaderSanity allows PoS headers without PoW hash,
	//    rejects unmasked V2+ timestamps, and rejects FutureDrift violations.
	ts := NewMedianTime()
	now := ts.AdjustedTime().Unix() &^ 0xf
	posHdr := &wire.BlockHeader{
		Version:   7,
		Timestamp: time.Unix(now, 0),
		Bits:      BigToCompact(params.Blackcoin.PosLimitV2),
		Flags:     wire.BlockProofOfStake,
	}
	if err := checkBlackcoinHeaderSanity(posHdr, params, ts, BFNone, 6165000); err != nil {
		t.Fatalf("valid PoS header rejected: %v", err)
	}
	unmasked := *posHdr
	unmasked.Timestamp = time.Unix(now+1, 0)
	if err := checkBlackcoinHeaderSanity(&unmasked, params, ts, BFNone, 6165000); err == nil {
		t.Fatalf("unmasked V2+ PoS header must be rejected")
	}
	future := *posHdr
	future.Timestamp = time.Unix(now+32, 0)
	if err := checkBlackcoinHeaderSanity(&future, params, ts, BFNone, 6165000); err == nil {
		t.Fatalf("PoS header beyond FutureDrift must be rejected")
	}

	// 5. CheckBlackcoinTransactionInputs must be deterministic using nBlockTime
	//    (pre-V3.1 maturity=0 even though wall clock is 2026).
	cbHash := chainhash.Hash{0xcc}
	outPoint := wire.OutPoint{Hash: cbHash, Index: 0}
	view := NewUtxoViewpoint()
	view.entries[outPoint] = &UtxoEntry{
		amount:      100000000,
		pkScript:    []byte{txscript.OP_TRUE},
		blockHeight: 100,
		txTime:      1500000000,
		packedFlags: tfCoinBase,
	}
	spend := wire.NewMsgTx(2)
	spend.AddTxIn(wire.NewTxIn(&outPoint, nil, nil))
	spend.AddTxOut(wire.NewTxOut(99900000, []byte{txscript.OP_TRUE}))
	if _, err := CheckBlackcoinTransactionInputs(btcutil.NewTx(spend), 105, view, params, 1500000100); err != nil {
		t.Fatalf("pre-V3.1 deterministic blockTime check should allow maturity=0: %v", err)
	}
	if _, err := CheckBlackcoinTransactionInputs(btcutil.NewTx(spend), 105, view, params, params.Blackcoin.ProtocolV3_1Time+100); err == nil {
		t.Fatalf("V3.1+ should reject immature coinbase spend")
	}

	// 6. Multi-block stake modifier chaining matches ComputeStakeModifier.
	mod0 := chainhash.Hash{0x01}
	k1 := chainhash.Hash{0x02}
	k2 := chainhash.Hash{0x03}
	mod1 := computeStakeModifierFromPrev(mod0, k1)
	mod2 := computeStakeModifierFromPrev(mod1, k2)
	wantMod2 := ComputeStakeModifier(&blockNode{stakeModifier: mod1}, k2)
	if mod2 != wantMod2 {
		t.Fatalf("chained stake modifier mismatch: got %s want %s", mod2, wantMod2)
	}
}

func TestBlackcoinParseDERSignatureLax(t *testing.T) {
	priv, err := btcec.NewPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	digest := chainhash.DoubleHashB([]byte("blackcoin-lax-der-test"))
	strictSig := ecdsa.Sign(priv, digest)
	strictBytes := strictSig.Serialize()

	// 1. Strict DER parses and verifies.
	parsed, err := parseDERSignatureLax(strictBytes)
	if err != nil {
		t.Fatalf("strict DER failed: %v", err)
	}
	if !parsed.Verify(digest, pub) {
		t.Fatalf("strict DER signature failed verify")
	}

	// 2. Non-strict DER with extra leading zero byte on R and trailing byte verifies.
	rScalar := strictSig.R()
	rBytes := rScalar.Bytes()
	rPadded := append([]byte{0x00, 0x00}, rBytes[:]...)
	sHigh := strictSig.S()
	if !sHigh.IsOverHalfOrder() {
		sHigh.Negate()
	}
	sHighBytes := sHigh.Bytes()
	var lax []byte
	lax = append(lax, 0x30, byte(2+len(rPadded)+2+len(sHighBytes)))
	lax = append(lax, 0x02, byte(len(rPadded)))
	lax = append(lax, rPadded...)
	lax = append(lax, 0x02, byte(len(sHighBytes)))
	lax = append(lax, sHighBytes[:]...)
	lax = append(lax, 0xde, 0xad) // trailing garbage ignored by lax parser

	parsedLax, err := parseDERSignatureLax(lax)
	if err != nil {
		t.Fatalf("lax/high-S DER failed: %v", err)
	}
	parsedS := parsedLax.S()
	if parsedS.IsOverHalfOrder() {
		t.Fatalf("parseDERSignatureLax must normalize high-S to low-S")
	}
	if !parsedLax.Verify(digest, pub) {
		t.Fatalf("lax/high-S DER signature failed verify")
	}

	// 3. Malformed inputs rejected cleanly.
	for name, bad := range map[string][]byte{
		"empty":     nil,
		"no-seq":    {0x31, 0x00},
		"truncated": {0x30, 0x06, 0x02, 0x01, 0x01},
		"zero-r":    {0x30, 0x06, 0x02, 0x01, 0x00, 0x02, 0x01, 0x01},
		"zero-s":    {0x30, 0x06, 0x02, 0x01, 0x01, 0x02, 0x01, 0x00},
		"r-33-nz":   append(append([]byte{0x30, 0x26, 0x02, 0x21}, bytes.Repeat([]byte{0x01}, 33)...), 0x02, 0x01, 0x01),
	} {
		if _, err := parseDERSignatureLax(bad); err == nil {
			t.Fatalf("expected error for malformed DER %s", name)
		}
	}
}
