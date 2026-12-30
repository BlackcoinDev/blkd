// Copyright (c) 2013-2016 The btcsuite developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package wire

import (
	"bytes"
	"fmt"
	"io"

	"github.com/btcsuite/btcd/chainhash/v2"
)

// defaultTransactionAlloc is the default size used for the backing array
// for transactions.  The transaction array will dynamically grow as needed, but
// this figure is intended to provide enough space for the number of
// transactions in the vast majority of blocks without needing to grow the
// backing array multiple times.
const defaultTransactionAlloc = 2048

// MaxBlocksPerMsg is the maximum number of blocks allowed per message.
const MaxBlocksPerMsg = 500

// MaxBlockPayload is the maximum bytes a block message can be in bytes.
// After Segregated Witness, the max block payload has been raised to 4MB.
const MaxBlockPayload = 4000000

// maxTxPerBlock is the maximum number of transactions that could
// possibly fit into a block.
const maxTxPerBlock = (MaxBlockPayload / minTxPayload) + 1

// TxLoc holds locator data for the offset and length of where a transaction is
// located within a MsgBlock data buffer.
type TxLoc struct {
	TxStart int
	TxLen   int
}

// MsgBlock implements the Message interface and represents a bitcoin
// block message.  It is used to deliver block and transaction information in
// response to a getdata message (MsgGetData) for a given block hash.
type MsgBlock struct {
	Header       BlockHeader
	Transactions []*MsgTx
	// Signature is the Proof-of-Stake block signature (vchBlockSig). It is
	// empty for Proof-of-Work blocks.
	Signature []byte
}

// Copy creates a deep copy of MsgBlock.
func (msg *MsgBlock) Copy() *MsgBlock {
	block := &MsgBlock{
		Header:       msg.Header,
		Transactions: make([]*MsgTx, len(msg.Transactions)),
	}

	for i, tx := range msg.Transactions {
		block.Transactions[i] = tx.Copy()
	}

	if len(msg.Signature) > 0 {
		block.Signature = make([]byte, len(msg.Signature))
		copy(block.Signature, msg.Signature)
	}

	return block
}

// AddTransaction adds a transaction to the message.
func (msg *MsgBlock) AddTransaction(tx *MsgTx) error {
	msg.Transactions = append(msg.Transactions, tx)
	return nil

}

// ClearTransactions removes all transactions from the message.
func (msg *MsgBlock) ClearTransactions() {
	msg.Transactions = make([]*MsgTx, 0, defaultTransactionAlloc)
}

// BtcDecode decodes r using the bitcoin protocol encoding into the receiver.
// This is part of the Message interface implementation.
// See Deserialize for decoding blocks stored to disk, such as in a database, as
// opposed to decoding blocks from the wire.
func (msg *MsgBlock) BtcDecode(r io.Reader, pver uint32, enc MessageEncoding) error {
	return msg.decode(r, pver, enc, true)
}

func (msg *MsgBlock) decode(r io.Reader, pver uint32, enc MessageEncoding,
	includeFlags bool) error {

	buf := binarySerializer.Borrow()
	defer binarySerializer.Return(buf)

	var err error
	if includeFlags {
		err = readBlockHeaderBufWithFlags(r, pver, &msg.Header, buf)
	} else {
		err = readBlockHeaderBuf(r, pver, &msg.Header, buf)
	}
	if err != nil {
		return err
	}

	txCount, err := ReadVarIntBuf(r, pver, buf)
	if err != nil {
		return err
	}

	// Prevent more transactions than could possibly fit into a block.
	// It would be possible to cause memory exhaustion and panics without
	// a sane upper bound on this count.
	if txCount > maxTxPerBlock {
		str := fmt.Sprintf("too many transactions to fit into a block "+
			"[count %d, max %d]", txCount, maxTxPerBlock)
		return messageError("MsgBlock.BtcDecode", str)
	}
	if err := validateElementCount(
		r, txCount, minTxPayload,
	); err != nil {
		return err
	}

	// A single arena is shared by every transaction in the block.  Each
	// transaction's btcDecode rewinds it, which is safe because the
	// scripts are copied into their final exactly-sized buffer before the
	// next transaction is decoded.
	ar := borrowScriptArena()
	defer ar.release()

	msg.Transactions = make([]*MsgTx, 0, txCount)
	for i := uint64(0); i < txCount; i++ {
		tx := MsgTx{}
		err := tx.btcDecode(r, pver, enc, buf, ar)
		if err != nil {
			return err
		}
		msg.Transactions = append(msg.Transactions, &tx)
	}

	msg.Signature, err = ReadVarBytes(r, pver, MaxBlockPayload,
		"block signature")
	if err != nil {
		return err
	}

	return nil
}

// Deserialize decodes a block from r into the receiver using a format that is
// suitable for long-term storage such as a database while respecting the
// Version field in the block. Blackcoin disk format omits Header.Flags while
// keeping the trailing Signature vector.
func (msg *MsgBlock) Deserialize(r io.Reader) error {
	return msg.decode(r, 0, WitnessEncoding, false)
}

// DeserializeNoWitness decodes a block from r into the receiver similar to
// Deserialize, however DeserializeNoWitness strips all (if any) witness data
// from the transactions within the block.
func (msg *MsgBlock) DeserializeNoWitness(r io.Reader) error {
	return msg.decode(r, 0, BaseEncoding, false)
}

// DeserializeTxLoc decodes r in the same manner Deserialize does, but it takes
// a byte buffer instead of a generic reader and returns a slice containing the
// start and length of each transaction within the raw data that is being
// deserialized.
func (msg *MsgBlock) DeserializeTxLoc(r *bytes.Buffer) ([]TxLoc, error) {
	fullLen := r.Len()

	buf := binarySerializer.Borrow()
	defer binarySerializer.Return(buf)

	// At the current time, there is no difference between the wire encoding
	// at protocol version 0 and the stable long-term storage format.  As
	// a result, make use of existing wire protocol functions.
	err := readBlockHeaderBuf(r, 0, &msg.Header, buf)
	if err != nil {
		return nil, err
	}

	txCount, err := ReadVarIntBuf(r, 0, buf)
	if err != nil {
		return nil, err
	}

	// Prevent more transactions than could possibly fit into a block.
	// It would be possible to cause memory exhaustion and panics without
	// a sane upper bound on this count.
	if txCount > maxTxPerBlock {
		str := fmt.Sprintf("too many transactions to fit into a block "+
			"[count %d, max %d]", txCount, maxTxPerBlock)
		return nil, messageError("MsgBlock.DeserializeTxLoc", str)
	}
	if err := validateElementCount(
		r, txCount, minTxPayload,
	); err != nil {
		return nil, err
	}

	ar := borrowScriptArena()
	defer ar.release()

	// Deserialize each transaction while keeping track of its location
	// within the byte stream.
	msg.Transactions = make([]*MsgTx, 0, txCount)
	txLocs := make([]TxLoc, txCount)
	for i := uint64(0); i < txCount; i++ {
		txLocs[i].TxStart = fullLen - r.Len()
		tx := MsgTx{}
		err := tx.btcDecode(r, 0, WitnessEncoding, buf, ar)
		if err != nil {
			return nil, err
		}
		msg.Transactions = append(msg.Transactions, &tx)
		txLocs[i].TxLen = (fullLen - r.Len()) - txLocs[i].TxStart
	}

	msg.Signature, err = ReadVarBytes(r, 0, MaxBlockPayload,
		"block signature")
	if err != nil {
		return nil, err
	}

	return txLocs, nil
}

// BtcEncode encodes the receiver to w using the bitcoin protocol encoding.
// This is part of the Message interface implementation.
// See Serialize for encoding blocks to be stored to disk, such as in a
// database, as opposed to encoding blocks for the wire.
func (msg *MsgBlock) BtcEncode(w io.Writer, pver uint32, enc MessageEncoding) error {
	return msg.encode(w, pver, enc, true)
}

func (msg *MsgBlock) encode(w io.Writer, pver uint32, enc MessageEncoding,
	includeFlags bool) error {

	buf := binarySerializer.Borrow()
	defer binarySerializer.Return(buf)

	var err error
	if includeFlags {
		err = writeBlockHeaderBufWithFlags(w, pver, &msg.Header, buf)
	} else {
		err = writeBlockHeaderBuf(w, pver, &msg.Header, buf)
	}
	if err != nil {
		return err
	}

	err = WriteVarIntBuf(w, pver, uint64(len(msg.Transactions)), buf)
	if err != nil {
		return err
	}

	for _, tx := range msg.Transactions {
		err = tx.btcEncode(w, pver, enc, buf)
		if err != nil {
			return err
		}
	}

	return WriteVarBytes(w, pver, msg.Signature)
}

// Serialize encodes the block to w using a format suitable for long-term
// storage such as a database. Blackcoin disk format omits Header.Flags while
// keeping the trailing Signature vector.
func (msg *MsgBlock) Serialize(w io.Writer) error {
	return msg.encode(w, 0, WitnessEncoding, false)
}

// SerializeNoWitness encodes a block to w using an identical format to
// Serialize, with all (if any) witness data stripped from all transactions.
func (msg *MsgBlock) SerializeNoWitness(w io.Writer) error {
	return msg.encode(w, 0, BaseEncoding, false)
}

// SerializeSize returns the number of bytes it would take to serialize the
// block, factoring in any witness data within transaction.
func (msg *MsgBlock) SerializeSize() int {
	// Block header bytes + Serialized varint size for the number of
	// transactions.
	n := blockHeaderLen + VarIntSerializeSize(uint64(len(msg.Transactions)))

	for _, tx := range msg.Transactions {
		n += tx.SerializeSize()
	}

	n += VarIntSerializeSize(uint64(len(msg.Signature))) + len(msg.Signature)
	return n
}

// SerializeSizeStripped returns the number of bytes it would take to serialize
// the block, excluding any witness data (if any).
func (msg *MsgBlock) SerializeSizeStripped() int {
	// Block header bytes + Serialized varint size for the number of
	// transactions.
	n := blockHeaderLen + VarIntSerializeSize(uint64(len(msg.Transactions)))

	for _, tx := range msg.Transactions {
		n += tx.SerializeSizeStripped()
	}

	n += VarIntSerializeSize(uint64(len(msg.Signature))) + len(msg.Signature)
	return n
}

// Command returns the protocol command string for the message.  This is part
// of the Message interface implementation.
func (msg *MsgBlock) Command() string {
	return CmdBlock
}

// MaxPayloadLength returns the maximum length the payload can be for the
// receiver.  This is part of the Message interface implementation.
func (msg *MsgBlock) MaxPayloadLength(pver uint32) uint32 {
	// Block header at 80 bytes + transaction count + max transactions
	// which can vary up to the MaxBlockPayload (including the block header
	// and transaction count).
	return MaxBlockPayload
}

// BlockHash computes the block identifier hash for this block.
func (msg *MsgBlock) BlockHash() chainhash.Hash {
	return msg.Header.BlockHash()
}

// TxHashes returns a slice of hashes of all of transactions in this block.
func (msg *MsgBlock) TxHashes() ([]chainhash.Hash, error) {
	hashList := make([]chainhash.Hash, 0, len(msg.Transactions))
	for _, tx := range msg.Transactions {
		hashList = append(hashList, tx.TxHash())
	}
	return hashList, nil
}

// NewMsgBlock returns a new bitcoin block message that conforms to the
// Message interface.  See MsgBlock for details.
func NewMsgBlock(blockHeader *BlockHeader) *MsgBlock {
	return &MsgBlock{
		Header:       *blockHeader,
		Transactions: make([]*MsgTx, 0, defaultTransactionAlloc),
	}
}
