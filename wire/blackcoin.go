// Copyright (c) 2014-2026 The Blackcoin developers
// Copyright (c) 2014-2015 PPCD developers.
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package wire

import (
	"bytes"

	"github.com/btcsuite/btcd/chainhash/v2"
	"golang.org/x/crypto/scrypt"
)

const (
	// BlackcoinTxVersion is the current default transaction version in
	// Blackcoin More (v2+ transactions omit the serialized nTime field).
	BlackcoinTxVersion int32 = 2

	// MinPeerProtocolVersion is the minimum peer protocol version accepted
	// by Blackcoin More (v29.x-dev).
	MinPeerProtocolVersion uint32 = 70016

	// Block header nFlags bits transmitted on the wire for headers-first
	// sync (excluded from block hash and disk serialization).
	BlockProofOfStake  uint32 = 1 << 0
	BlockStakeEntropy  uint32 = 1 << 1
	BlockStakeModifier uint32 = 1 << 2
)

// HasTxTimestamp reports whether a transaction with the given version includes
// the legacy 4-byte nTime field immediately after the version field.
// Blackcoin More checks static_cast<int32_t>(tx.version) < 2.
func HasTxTimestamp(version int32) bool {
	return version < 2
}

// IsNull reports whether the outpoint is the null outpoint used by coinbase
// transaction inputs.
func (o *OutPoint) IsNull() bool {
	return o.Hash == (chainhash.Hash{}) && o.Index == MaxPrevOutIndex
}

// IsEmpty reports whether the transaction output has zero value and an empty
// public key script.
func (t *TxOut) IsEmpty() bool {
	return t.Value == 0 && len(t.PkScript) == 0
}

// IsCoinBase reports whether the transaction is a coinbase transaction.
func (msg *MsgTx) IsCoinBase() bool {
	return len(msg.TxIn) == 1 && msg.TxIn[0].PreviousOutPoint.IsNull()
}

// IsCoinStake reports whether the transaction is a Proof-of-Stake coinstake
// transaction (non-empty non-coinbase vin[0], at least two outputs, and an
// empty vout[0] marker).
func (msg *MsgTx) IsCoinStake() bool {
	return len(msg.TxIn) > 0 &&
		!msg.TxIn[0].PreviousOutPoint.IsNull() &&
		len(msg.TxOut) >= 2 &&
		msg.TxOut[0].IsEmpty()
}

// IsProofOfStake reports whether the block is a Proof-of-Stake block.
func (msg *MsgBlock) IsProofOfStake() bool {
	return len(msg.Transactions) > 1 && msg.Transactions[1].IsCoinStake()
}

// IsProofOfWork reports whether the block is a Proof-of-Work block.
func (msg *MsgBlock) IsProofOfWork() bool {
	return !msg.IsProofOfStake()
}

// PoWHash computes the Scrypt(1024, 1, 1, 256) hash of the 80-byte serialized
// block header (excluding nFlags), matching CBlockHeader::GetPoWHash().
func (h *BlockHeader) PoWHash() chainhash.Hash {
	var raw [blockHeaderLen]byte
	buf := bytes.NewBuffer(raw[:0])
	_ = writeBlockHeader(buf, 0, h)

	key, err := scrypt.Key(buf.Bytes(), buf.Bytes(), 1024, 1, 1, chainhash.HashSize)
	if err != nil {
		// Parameters are fixed and valid; unreachable.
		panic(err)
	}

	var hash chainhash.Hash
	copy(hash[:], key)
	return hash
}
