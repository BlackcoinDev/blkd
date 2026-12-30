// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package wire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chainhash/v2"
)

func TestBlockHeaderWireVsDiskAndFlagsExcludedFromHash(t *testing.T) {
	hdr := BlockHeader{
		Version:    7,
		PrevBlock:  chainhash.Hash{0x01, 0x02},
		MerkleRoot: chainhash.Hash{0x03, 0x04},
		Timestamp:  time.Unix(1796043632, 0),
		Bits:       0x1b04864c,
		Nonce:      42,
		Flags:      BlockProofOfStake | BlockStakeModifier,
	}

	var wireBuf bytes.Buffer
	if err := hdr.BtcEncode(&wireBuf, ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("BtcEncode failed: %v", err)
	}
	if wireBuf.Len() != 84 {
		t.Fatalf("expected 84-byte wire header, got %d", wireBuf.Len())
	}

	var decodedWire BlockHeader
	if err := decodedWire.BtcDecode(&wireBuf, ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("BtcDecode failed: %v", err)
	}
	if decodedWire.Flags != hdr.Flags {
		t.Fatalf("expected Flags=%#x, got %#x", hdr.Flags, decodedWire.Flags)
	}

	var diskBuf bytes.Buffer
	if err := hdr.Serialize(&diskBuf); err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}
	if diskBuf.Len() != 80 {
		t.Fatalf("expected 80-byte disk header, got %d", diskBuf.Len())
	}

	var decodedDisk BlockHeader
	if err := decodedDisk.Deserialize(&diskBuf); err != nil {
		t.Fatalf("Deserialize failed: %v", err)
	}
	if decodedDisk.Flags != 0 {
		t.Fatalf("expected disk Flags=0, got %#x", decodedDisk.Flags)
	}

	// BlockHash must ignore Flags for both SHA256d (v7+) and Scrypt (v<=6).
	hdrNoFlags := hdr
	hdrNoFlags.Flags = 0
	if hdr.BlockHash() != hdrNoFlags.BlockHash() {
		t.Fatalf("v7 BlockHash must exclude Flags")
	}

	hdrV6 := hdr
	hdrV6.Version = 6
	hdrV6NoFlags := hdrV6
	hdrV6NoFlags.Flags = 0
	if hdrV6.BlockHash() != hdrV6NoFlags.BlockHash() {
		t.Fatalf("v6 BlockHash must exclude Flags")
	}
	if hdrV6.BlockHash() != hdrV6.PoWHash() {
		t.Fatalf("v6 BlockHash must equal Scrypt PoWHash")
	}
	if hdr.BlockHash() == hdr.PoWHash() {
		t.Fatalf("v7 BlockHash must use SHA256d, not Scrypt PoWHash")
	}
}

func TestMsgHeadersTrailingSignatureLen(t *testing.T) {
	msg := NewMsgHeaders()
	msg.AddBlockHeader(&BlockHeader{
		Version:   7,
		Timestamp: time.Unix(1796043632, 0),
		Bits:      0x1e0fffff,
		Nonce:     7,
		Flags:     BlockProofOfStake,
	})

	var buf bytes.Buffer
	if err := msg.BtcEncode(&buf, ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("BtcEncode failed: %v", err)
	}
	// 1 byte count + 84 byte header + 1 byte txCount + 1 byte sigLen.
	if buf.Len() != 87 {
		t.Fatalf("expected 87-byte headers message, got %d", buf.Len())
	}

	var decoded MsgHeaders
	if err := decoded.BtcDecode(bytes.NewReader(buf.Bytes()), ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("BtcDecode failed: %v", err)
	}
	if len(decoded.Headers) != 1 || decoded.Headers[0].Flags != BlockProofOfStake {
		t.Fatalf("unexpected decoded headers: %+v", decoded.Headers)
	}

	// Non-zero trailing signature length must be rejected.
	bad := append([]byte(nil), buf.Bytes()...)
	bad[len(bad)-1] = 1
	var badDecoded MsgHeaders
	if err := badDecoded.BtcDecode(bytes.NewReader(bad), ProtocolVersion, WitnessEncoding); err == nil {
		t.Fatalf("expected error for non-zero header signature length")
	}
}

func TestMsgTxTimestampVersionGating(t *testing.T) {
	prev := OutPoint{Hash: chainhash.Hash{0xaa}, Index: 0}

	txV1 := NewMsgTx(1)
	txV1.Timestamp = time.Unix(1393221600, 0)
	txV1.AddTxIn(NewTxIn(&prev, []byte{0x51}, nil))
	txV1.AddTxOut(NewTxOut(1000, []byte{0x51}))

	txV2 := txV1.Copy()
	txV2.Version = 2

	if txV1.SerializeSize() != txV2.SerializeSize()+4 {
		t.Fatalf("expected v1 tx (%d bytes) to be 4 bytes larger than v2 (%d bytes)",
			txV1.SerializeSize(), txV2.SerializeSize())
	}

	var b1, b2 bytes.Buffer
	if err := txV1.Serialize(&b1); err != nil {
		t.Fatalf("v1 Serialize failed: %v", err)
	}
	if err := txV2.Serialize(&b2); err != nil {
		t.Fatalf("v2 Serialize failed: %v", err)
	}

	var d1, d2 MsgTx
	if err := d1.Deserialize(&b1); err != nil {
		t.Fatalf("v1 Deserialize failed: %v", err)
	}
	if err := d2.Deserialize(&b2); err != nil {
		t.Fatalf("v2 Deserialize failed: %v", err)
	}
	if d1.Timestamp.Unix() != 1393221600 {
		t.Fatalf("expected v1 Timestamp=1393221600, got %d", d1.Timestamp.Unix())
	}
	if d2.Timestamp.Unix() != 0 {
		t.Fatalf("expected v2 Timestamp=0, got %d", d2.Timestamp.Unix())
	}

	locs1 := txV1.PkScriptLocs()
	locs2 := txV2.PkScriptLocs()
	if locs1[0] != locs2[0]+4 {
		t.Fatalf("expected v1 PkScriptLoc (%d) = v2 (%d) + 4", locs1[0], locs2[0])
	}
}

func TestMsgBlockWireDiskAndPoSClassification(t *testing.T) {
	cb := NewMsgTx(2)
	cb.AddTxIn(NewTxIn(&OutPoint{Index: MaxPrevOutIndex}, []byte{0x01, 0x01}, nil))
	cb.AddTxOut(NewTxOut(0, nil))

	cs := NewMsgTx(2)
	cs.AddTxIn(NewTxIn(&OutPoint{Hash: chainhash.Hash{0xbb}, Index: 0}, []byte{0x51}, nil))
	cs.AddTxOut(NewTxOut(0, nil)) // empty coinstake marker
	cs.AddTxOut(NewTxOut(150000000, []byte{0x51}))

	blk := NewMsgBlock(&BlockHeader{
		Version:   7,
		Timestamp: time.Unix(1796043632, 0),
		Bits:      0x1b04864c,
		Flags:     BlockProofOfStake,
	})
	blk.AddTransaction(cb)
	blk.AddTransaction(cs)
	blk.Signature = []byte{0x30, 0x06, 0x02, 0x01, 0x01, 0x02, 0x01, 0x01}

	if !blk.IsProofOfStake() || blk.IsProofOfWork() {
		t.Fatalf("expected block to be classified as PoS")
	}

	var wireBuf, diskBuf bytes.Buffer
	if err := blk.BtcEncode(&wireBuf, ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("BtcEncode failed: %v", err)
	}
	if err := blk.Serialize(&diskBuf); err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}
	if wireBuf.Len() != diskBuf.Len()+4 {
		t.Fatalf("expected wire block (%d) = disk block (%d) + 4", wireBuf.Len(), diskBuf.Len())
	}
	if blk.SerializeSize() != diskBuf.Len() {
		t.Fatalf("SerializeSize (%d) != actual disk size (%d)", blk.SerializeSize(), diskBuf.Len())
	}

	wireBytes := wireBuf.Bytes()
	diskBytes := diskBuf.Bytes()

	var fromWire, fromDisk MsgBlock
	if err := fromWire.BtcDecode(bytes.NewReader(wireBytes), ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("BtcDecode failed: %v", err)
	}
	if err := fromDisk.Deserialize(bytes.NewReader(diskBytes)); err != nil {
		t.Fatalf("Deserialize failed: %v", err)
	}
	if !bytes.Equal(fromWire.Signature, blk.Signature) || !bytes.Equal(fromDisk.Signature, blk.Signature) {
		t.Fatalf("block signature mismatch after roundtrip")
	}
	if fromWire.Header.Flags != BlockProofOfStake || fromDisk.Header.Flags != 0 {
		t.Fatalf("unexpected flags after roundtrip: wire=%#x disk=%#x", fromWire.Header.Flags, fromDisk.Header.Flags)
	}

	locs, err := (&MsgBlock{}).DeserializeTxLoc(bytes.NewBuffer(diskBytes))
	if err != nil {
		t.Fatalf("DeserializeTxLoc failed: %v", err)
	}
	if len(locs) != 2 {
		t.Fatalf("expected 2 tx locs, got %d", len(locs))
	}
}

func TestMsgMerkleBlockWireHeaderFlags(t *testing.T) {
	h := chainhash.Hash{0x42}
	msg := NewMsgMerkleBlock(&BlockHeader{
		Version:   7,
		Timestamp: time.Unix(1796043632, 0),
		Bits:      0x1b04864c,
		Nonce:     9,
		Flags:     BlockProofOfStake | BlockStakeModifier,
	})
	msg.Transactions = 2
	msg.AddTxHash(&h)
	msg.Flags = []byte{0x01}

	var buf bytes.Buffer
	if err := msg.BtcEncode(&buf, ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("MsgMerkleBlock.BtcEncode failed: %v", err)
	}
	// 84 (wire header) + 4 (tx count) + 1 (hash count) + 32 (hash) + 1 (flags len) + 1 (flags).
	if buf.Len() != 123 {
		t.Fatalf("expected 123-byte merkleblock, got %d", buf.Len())
	}

	var decoded MsgMerkleBlock
	if err := decoded.BtcDecode(bytes.NewReader(buf.Bytes()), ProtocolVersion, WitnessEncoding); err != nil {
		t.Fatalf("MsgMerkleBlock.BtcDecode failed: %v", err)
	}
	if decoded.Header.Flags != msg.Header.Flags {
		t.Fatalf("expected Flags=%#x, got %#x", msg.Header.Flags, decoded.Header.Flags)
	}
	if decoded.Transactions != 2 || len(decoded.Hashes) != 1 || *decoded.Hashes[0] != h {
		t.Fatalf("merkleblock body mismatch after roundtrip")
	}
}

func TestMsgTxZeroTimestampEncodesZero(t *testing.T) {
	tx := &MsgTx{
		Version: 1,
		TxIn:    []*TxIn{NewTxIn(&OutPoint{Index: MaxPrevOutIndex}, []byte{0x01, 0x01}, nil)},
		TxOut:   []*TxOut{NewTxOut(0, nil)},
	}
	var buf bytes.Buffer
	if err := tx.Serialize(&buf); err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}
	raw := buf.Bytes()
	// Bytes 4..8 are the serialized uint32 nTime field.
	if !bytes.Equal(raw[4:8], []byte{0, 0, 0, 0}) {
		t.Fatalf("expected zero time.Time{} to encode nTime=0, got %x", raw[4:8])
	}
}

func TestBlackcoinTxSuperfluousWitnessRecord(t *testing.T) {
	// v2 tx with BIP144 witness marker+flag (0x00 0x01), 1 input, 1 output,
	// empty witness stack (0x00), locktime 0 — must fail with errSuperfluousWitnessRecord.
	raw := []byte{
		0x02, 0x00, 0x00, 0x00, // version 2 (no nTime)
		0x00, 0x01, // witness marker & flag
		0x01, // 1 input
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		0xff, 0xff, 0xff, 0xff, // prevout index
		0x00,                   // empty scriptSig
		0xff, 0xff, 0xff, 0xff, // sequence
		0x01,                   // 1 output
		0, 0, 0, 0, 0, 0, 0, 0, // value 0
		0x01, 0x51, // script OP_TRUE
		0x00,       // 0 witness items for input 0 (superfluous!)
		0, 0, 0, 0, // locktime
	}

	var tx MsgTx
	err := tx.BtcDecode(bytes.NewReader(raw), ProtocolVersion, WitnessEncoding)
	if !errors.Is(err, errSuperfluousWitnessRecord) {
		t.Fatalf("expected %v, got %v", errSuperfluousWitnessRecord, err)
	}

	// Same check for v1 tx (with 4-byte nTime).
	rawV1 := make([]byte, 0, len(raw)+4)
	rawV1 = append(rawV1, 0x01, 0x00, 0x00, 0x00)
	rawV1 = append(rawV1, 0x10, 0x20, 0x30, 0x40) // nTime
	rawV1 = append(rawV1, raw[4:]...)
	var txV1 MsgTx
	err = txV1.BtcDecode(bytes.NewReader(rawV1), ProtocolVersion, WitnessEncoding)
	if !errors.Is(err, errSuperfluousWitnessRecord) {
		t.Fatalf("v1: expected %v, got %v", errSuperfluousWitnessRecord, err)
	}
}

func TestBlackcoinTruncatedDecodeBudget(t *testing.T) {
	// v2 tx claiming 0xffff inputs with zero remaining bytes must fail fast.
	var v2Buf bytes.Buffer
	_ = binary.Write(&v2Buf, binary.LittleEndian, uint32(2))
	_ = WriteVarInt(&v2Buf, 0, 0xffff)
	if err := (&MsgTx{}).BtcDecode(bytes.NewReader(v2Buf.Bytes()), ProtocolVersion, WitnessEncoding); err == nil {
		t.Fatalf("expected truncated v2 tx with huge txIn count to fail")
	}

	// v1 tx claiming 0xffff inputs after nTime must fail fast.
	var v1Buf bytes.Buffer
	_ = binary.Write(&v1Buf, binary.LittleEndian, uint32(1))
	_ = binary.Write(&v1Buf, binary.LittleEndian, uint32(1700000000))
	_ = WriteVarInt(&v1Buf, 0, 0xffff)
	if err := (&MsgTx{}).BtcDecode(bytes.NewReader(v1Buf.Bytes()), ProtocolVersion, WitnessEncoding); err == nil {
		t.Fatalf("expected truncated v1 tx with huge txIn count to fail")
	}

	// Wire block with 84B header claiming 0xffff transactions must fail fast.
	var blkBuf bytes.Buffer
	var hdr [84]byte
	hdr[0] = 7
	blkBuf.Write(hdr[:])
	_ = WriteVarInt(&blkBuf, 0, 0xffff)
	if err := (&MsgBlock{}).BtcDecode(bytes.NewReader(blkBuf.Bytes()), ProtocolVersion, WitnessEncoding); err == nil {
		t.Fatalf("expected truncated wire block with huge tx count to fail")
	}
}

func TestBlackcoinBlockAndTxWireErrors(t *testing.T) {
	// Truncated 80B wire header (missing 4B Flags).
	var shortHdr [80]byte
	if err := (&BlockHeader{}).BtcDecode(bytes.NewReader(shortHdr[:]), ProtocolVersion, WitnessEncoding); err == nil {
		t.Fatalf("expected 80-byte wire header missing Flags to fail")
	}

	// Truncated v1 tx (missing nTime bytes).
	shortV1 := []byte{0x01, 0x00, 0x00, 0x00, 0xaa, 0xbb}
	if err := (&MsgTx{}).BtcDecode(bytes.NewReader(shortV1), ProtocolVersion, WitnessEncoding); err == nil {
		t.Fatalf("expected v1 tx with truncated nTime to fail")
	}

	// MsgBlock missing trailing vchBlockSig length byte.
	var blkNoSig bytes.Buffer
	var hdr [84]byte
	hdr[0] = 7
	blkNoSig.Write(hdr[:])
	blkNoSig.WriteByte(0x00) // 0 txs, missing sigLen varint
	if err := (&MsgBlock{}).BtcDecode(bytes.NewReader(blkNoSig.Bytes()), ProtocolVersion, WitnessEncoding); err == nil {
		t.Fatalf("expected wire block missing vchBlockSig length to fail")
	}
}
