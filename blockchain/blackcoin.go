// Copyright (c) 2014-2026 The Blackcoin developers
// Copyright (c) 2011-2013 The PPCoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package blockchain

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/ecdsa"
	"github.com/btcsuite/btcd/btcutil/v2"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcd/txscript/v2"
	"github.com/btcsuite/btcd/wire/v2"
)

const (
	// MaxBlackcoinMoney matches MAX_MONEY = INT64_MAX in Blackcoin More.
	MaxBlackcoinMoney int64 = math.MaxInt64

	// BlackcoinPoWSubsidy is the flat PoW block subsidy (10,000 BLK).
	BlackcoinPoWSubsidy int64 = 10000 * btcutil.SatoshiPerBitcoin

	// BlackcoinPoSSubsidy is the flat PoS block subsidy (1.5 BLK).
	BlackcoinPoSSubsidy int64 = btcutil.SatoshiPerBitcoin * 3 / 2

	// BlackcoinMinTxFee is the consensus minimum fee for Protocol V3.1+
	// transactions up to 100 virtual bytes.
	BlackcoinMinTxFee int64 = 10000

	// BlackcoinTxFeePerKB is the consensus minimum fee rate (sat/kvB) for
	// Protocol V3.1+ transactions larger than 100 virtual bytes.
	BlackcoinTxFeePerKB int64 = 100000

	// regTestMinDiffBits is the fixed regtest target returned by
	// GetNextTargetRequired in Blackcoin More (src/pow.cpp).
	regTestMinDiffBits uint32 = 0x207fffff
)

// IsCoinStake reports whether the transaction is a Blackcoin PoS coinstake.
func IsCoinStake(tx *btcutil.Tx) bool {
	return tx.MsgTx().IsCoinStake()
}

// CalcBlackcoinBlockSubsidy returns the PoW or PoS subsidy in satoshis.
func CalcBlackcoinBlockSubsidy(isProofOfStake bool) int64 {
	if isProofOfStake {
		return BlackcoinPoSSubsidy
	}
	return BlackcoinPoWSubsidy
}

// CalcBlackcoinMinFee computes the consensus minimum fee for tx at timestamp
// nTime, matching src/consensus/minfee.cpp and CFeeRate::GetFeeChecked().
func CalcBlackcoinMinFee(tx *btcutil.Tx, nTime int64, params *chaincfg.Params) int64 {
	weight := GetTransactionWeight(tx)
	if weight <= 0 {
		return 0
	}
	vsize := (weight + WitnessScaleFactor - 1) / WitnessScaleFactor
	return CalcBlackcoinMinFeeForSize(uint64(vsize), nTime, params)
}

// CalcBlackcoinMinFeeForSize computes the minimum fee for a transaction of
// virtual size nBytes at timestamp nTime.
func CalcBlackcoinMinFeeForSize(nBytes uint64, nTime int64, params *chaincfg.Params) int64 {
	if nBytes == 0 {
		return 0
	}
	if nBytes > math.MaxUint32 {
		return MaxBlackcoinMoney
	}
	if params.Blackcoin.IsProtocolV3_1(nTime) {
		if nBytes <= 100 {
			return BlackcoinMinTxFee
		}
		return feeForRateCeil(BlackcoinTxFeePerKB, nBytes)
	}
	return feeForRateCeil(BlackcoinTxFeePerKB, nBytes)
}

// feeForRateCeil computes ceil(ratePerKB * numBytes / 1000), clamped to
// MaxBlackcoinMoney, matching CFeeRate::GetFeeChecked().
func feeForRateCeil(ratePerKB int64, numBytes uint64) int64 {
	if ratePerKB <= 0 || numBytes == 0 {
		return 0
	}
	absRate := uint64(ratePerKB)
	q := absRate / 1000
	r := absRate % 1000
	rem := (r*numBytes + 999) / 1000
	maxMoney := uint64(MaxBlackcoinMoney)
	if q > (maxMoney-rem)/numBytes {
		return MaxBlackcoinMoney
	}
	return int64(q*numBytes + rem)
}

// BlackcoinBlockMeta returns the PoS flag and rolling stake modifier for the
// block identified by hash, or an error if the block is unknown.
//
// This function is safe for concurrent access.
func (b *BlockChain) BlackcoinBlockMeta(hash *chainhash.Hash) (bool, chainhash.Hash, error) {
	node := b.index.LookupNode(hash)
	if node == nil {
		return false, chainhash.Hash{}, fmt.Errorf("block %s is not known", hash)
	}

	b.index.RLock()
	isPoS := node.IsProofOfStake()
	mod := node.stakeModifier
	b.index.RUnlock()
	return isPoS, mod, nil
}

// ComputeStakeModifier computes SHA256d(kernel || prev.stakeModifier),
// matching ComputeStakeModifier in src/pos.cpp.
func ComputeStakeModifier(prev *blockNode, kernel chainhash.Hash) chainhash.Hash {
	if prev == nil {
		return chainhash.Hash{}
	}
	return computeStakeModifierFromPrev(prev.stakeModifier, kernel)
}

func computeStakeModifierFromPrev(prevModifier, kernel chainhash.Hash) chainhash.Hash {
	var buf [chainhash.HashSize * 2]byte
	copy(buf[:chainhash.HashSize], kernel[:])
	copy(buf[chainhash.HashSize:], prevModifier[:])
	return chainhash.DoubleHashH(buf[:])
}

// blockKernelHash returns the kernel hash input for ComputeStakeModifier
// (coinstake input 0 prevout hash for PoS, block hash for PoW).
func blockKernelHash(block *btcutil.Block) chainhash.Hash {
	if block.MsgBlock().IsProofOfStake() {
		return block.MsgBlock().Transactions[1].TxIn[0].PreviousOutPoint.Hash
	}
	return *block.Hash()
}

// checkBlackcoinHeaderSanity performs context-independent header checks for
// both PoW and PoS headers (skipping the PoW hash check when BlockProofOfStake
// is set in header.Flags, while validating target bounds and FutureDrift).
func checkBlackcoinHeaderSanity(header *wire.BlockHeader, params *chaincfg.Params,
	timeSource MedianTimeSource, flags BehaviorFlags, chainHeight int32) error {

	if !header.Timestamp.Equal(time.Unix(header.Timestamp.Unix(), 0)) {
		return ruleError(ErrInvalidTime, fmt.Sprintf(
			"block timestamp of %v has a higher precision than one second",
			header.Timestamp))
	}

	isPoS := header.Flags&wire.BlockProofOfStake != 0
	if isPoS {
		// Guard against exported legacy Bitcoin params where Blackcoin PoS
		// limits are unset.
		posLimit := params.Blackcoin.PosLimit
		if posLimit == nil {
			return ruleError(ErrUnexpectedDifficulty,
				"PoS header rejected on network without PosLimit")
		}
		// Context-free bound uses PosLimit (and allows PowLimit on regtest
		// where GetNextBlackcoinTargetRequired returns 0x207fffff).
		maxPosTarget := posLimit
		if params.PoWNoRetargeting && params.PowLimit != nil &&
			params.PowLimit.Cmp(maxPosTarget) > 0 {
			maxPosTarget = params.PowLimit
		}
		target := CompactToBig(header.Bits)
		if target.Sign() <= 0 || target.Cmp(maxPosTarget) > 0 {
			return ruleError(ErrUnexpectedDifficulty, fmt.Sprintf(
				"PoS header target difficulty %064x exceeds PosLimit %064x",
				target, maxPosTarget))
		}
		if params.Blackcoin.IsProtocolV2(header.Timestamp.Unix()) &&
			!CheckStakeBlockTimestamp(header.Timestamp.Unix(), params) {
			return ruleError(ErrBadCoinstakeTime,
				"PoS header timestamp violates 16-second mask")
		}
	} else {
		if err := checkProofOfWork(header, params.PowLimit, flags); err != nil {
			return err
		}
	}

	maxTime := FutureDrift(chainHeight, timeSource.AdjustedTime().Unix(), params)
	if header.Timestamp.Unix() > maxTime {
		return ruleError(ErrTimeTooNew, fmt.Sprintf(
			"block timestamp %d exceeds FutureDrift limit %d",
			header.Timestamp.Unix(), maxTime))
	}
	return nil
}

// FutureDrift returns the maximum permissible timestamp ahead of nTime,
// matching FutureDrift() in src/validation.cpp.
func FutureDrift(chainHeight int32, nTime int64, params *chaincfg.Params) int64 {
	if params.PoWNoRetargeting && chainHeight <= params.Blackcoin.LastPOWBlock {
		return nTime + 24*60*60
	}
	if params.Blackcoin.IsProtocolV2(nTime) {
		return nTime + 15
	}
	return nTime + 10*60
}

// CheckCoinStakeTimestamp checks whether block and coinstake timestamps obey
// Blackcoin equality and Protocol V2 16-second mask rules.
func CheckCoinStakeTimestamp(nTimeBlock, nTimeTx int64, params *chaincfg.Params) bool {
	if params.Blackcoin.IsProtocolV2(nTimeBlock) {
		return nTimeBlock == nTimeTx && (nTimeTx&params.Blackcoin.StakeTimestampMask) == 0
	}
	return nTimeBlock == nTimeTx
}

// CheckStakeBlockTimestamp is the header-only form of CheckCoinStakeTimestamp.
func CheckStakeBlockTimestamp(nTimeBlock int64, params *chaincfg.Params) bool {
	return CheckCoinStakeTimestamp(nTimeBlock, nTimeBlock, params)
}

// getBlackcoinTargetLimit returns the PoW or PoS target limit at nTime.
func getBlackcoinTargetLimit(nTime int64, params *chaincfg.Params, isProofOfStake bool) *big.Int {
	if isProofOfStake {
		if params.Blackcoin.IsProtocolV2(nTime) {
			return new(big.Int).Set(params.Blackcoin.PosLimitV2)
		}
		return new(big.Int).Set(params.Blackcoin.PosLimit)
	}
	return new(big.Int).Set(params.PowLimit)
}

// getLastBlockIndex returns the nearest ancestor (including node) matching
// isProofOfStake, or the genesis node if none exists.
func getLastBlockIndex(node *blockNode, isProofOfStake bool) *blockNode {
	for node != nil && node.parent != nil && node.IsProofOfStake() != isProofOfStake {
		node = node.parent
	}
	return node
}

// GetNextBlackcoinTargetRequired calculates the required compact target bits
// for the next PoW or PoS block after lastNode, matching src/pow.cpp.
func GetNextBlackcoinTargetRequired(lastNode *blockNode, params *chaincfg.Params, isProofOfStake bool) uint32 {
	if lastNode == nil {
		return BigToCompact(params.PowLimit)
	}

	prev := getLastBlockIndex(lastNode, isProofOfStake)
	targetLimit := BigToCompact(getBlackcoinTargetLimit(lastNode.timestamp, params, isProofOfStake))
	if prev.parent == nil {
		return targetLimit
	}
	prevPrev := getLastBlockIndex(prev.parent, isProofOfStake)
	if prevPrev.parent == nil {
		return targetLimit
	}

	if params.Name == chaincfg.RegressionNetParams.Name {
		return regTestMinDiffBits
	}

	return calculateNextBlackcoinTargetRequired(prev, prevPrev.timestamp, params, isProofOfStake)
}

func calculateNextBlackcoinTargetRequired(prev *blockNode, firstBlockTime int64, params *chaincfg.Params, isProofOfStake bool) uint32 {
	if isProofOfStake {
		if params.Blackcoin.PoSNoRetargeting {
			return prev.bits
		}
	} else {
		if params.PoWNoRetargeting {
			return prev.bits
		}
	}

	targetSpacing := int64(params.Blackcoin.TargetSpacingV1.Seconds())
	if params.Blackcoin.IsProtocolV2(prev.timestamp) {
		targetSpacing = int64(params.TargetTimePerBlock.Seconds())
	}
	actualSpacing := prev.timestamp - firstBlockTime

	if params.Blackcoin.IsProtocolV1RetargetingFixed(prev.timestamp) && actualSpacing < 0 {
		actualSpacing = targetSpacing
	}
	if params.Blackcoin.IsProtocolV3(prev.timestamp) && actualSpacing > targetSpacing*10 {
		actualSpacing = targetSpacing * 10
	}

	targetLimit := getBlackcoinTargetLimit(prev.timestamp, params, isProofOfStake)
	bnNew := CompactToBig(prev.bits)

	targetTimespan := int64(params.TargetTimespan.Seconds())
	interval := targetTimespan / targetSpacing
	num := big.NewInt((interval-1)*targetSpacing + actualSpacing + actualSpacing)
	den := big.NewInt((interval + 1) * targetSpacing)
	bnNew.Mul(bnNew, num)
	bnNew.Quo(bnNew, den)

	if bnNew.Sign() <= 0 || bnNew.Cmp(targetLimit) > 0 {
		bnNew = targetLimit
	}
	return BigToCompact(bnNew)
}

// PermittedDifficultyTransition bounds single-block PoS difficulty jumps
// during header presync, matching src/pow.cpp (including height 319002).
func PermittedDifficultyTransition(params *chaincfg.Params, height int32, oldBits, newBits uint32) bool {
	if params.Blackcoin.PoSNoRetargeting {
		return true
	}
	if int64(height) <= int64(params.Blackcoin.LastPOWBlock)+1 {
		return true
	}

	oldTarget := CompactToBig(oldBits)
	newTarget := CompactToBig(newBits)
	if oldTarget.Sign() <= 0 || newTarget.Sign() <= 0 {
		return false
	}

	posLimit := params.Blackcoin.PosLimit
	posLimitV2 := CompactToBig(BigToCompact(params.Blackcoin.PosLimitV2))
	if newTarget.Cmp(posLimit) > 0 {
		return false
	}

	var minTarget *big.Int
	if oldTarget.Cmp(posLimitV2) <= 0 {
		quarter := new(big.Int).Rsh(oldTarget, 2)
		minTarget = new(big.Int).Sub(oldTarget, quarter)
	} else if height == 319002 {
		eighth := new(big.Int).Rsh(oldTarget, 3)
		if eighth.Cmp(posLimitV2) < 0 {
			minTarget = eighth
		} else {
			minTarget = posLimitV2
		}
	} else {
		minTarget = new(big.Int).Rsh(oldTarget, 3)
	}
	return newTarget.Cmp(minTarget) >= 0
}

// CheckStakeKernelHash verifies Blackcoin kernel protocol v3:
//
//	SHA256d(nStakeModifier || blockFromTime || prevout.hash || prevout.index || nTimeTx)
//	    <= CompactToBig(nBits) * prevoutValue
func CheckStakeKernelHash(prevNode *blockNode, bits uint32, blockFromTime uint32,
	prevoutValue int64, prevout wire.OutPoint, nTimeTx uint32) bool {

	return checkStakeKernelHashWithModifier(prevNode.stakeModifier, bits,
		blockFromTime, prevoutValue, prevout, nTimeTx)
}

func checkStakeKernelHashWithModifier(stakeModifier chainhash.Hash, bits uint32,
	blockFromTime uint32, prevoutValue int64, prevout wire.OutPoint,
	nTimeTx uint32) bool {

	if nTimeTx < blockFromTime || prevoutValue <= 0 {
		return false
	}

	target := CompactToBig(bits)
	if target.Sign() <= 0 {
		return false
	}
	target.Mul(target, big.NewInt(prevoutValue))

	var buf [chainhash.HashSize + 4 + chainhash.HashSize + 4 + 4]byte
	off := 0
	off += copy(buf[off:], stakeModifier[:])
	binary.LittleEndian.PutUint32(buf[off:], blockFromTime)
	off += 4
	off += copy(buf[off:], prevout.Hash[:])
	binary.LittleEndian.PutUint32(buf[off:], prevout.Index)
	off += 4
	binary.LittleEndian.PutUint32(buf[off:], nTimeTx)

	hashProof := chainhash.DoubleHashH(buf[:])
	return HashToBig(&hashProof).Cmp(target) <= 0
}

// CheckProofOfStake validates the kernel input maturity, signature (using
// deployment-gated P2SH/Witness/Taproot flags), and stake kernel hash.
func CheckProofOfStake(prevNode *blockNode, coinstake *btcutil.Tx, bits uint32,
	view *UtxoViewpoint, nTimeTx uint32, params *chaincfg.Params,
	scriptFlags txscript.ScriptFlags, sigCache *txscript.SigCache,
	hashCache *txscript.HashCache) error {

	return checkProofOfStakeWithModifier(prevNode, prevNode.stakeModifier,
		coinstake, bits, view, nTimeTx, params, scriptFlags, sigCache, hashCache)
}

func checkProofOfStakeWithModifier(prevNode *blockNode, stakeModifier chainhash.Hash,
	coinstake *btcutil.Tx, bits uint32, view *UtxoViewpoint, nTimeTx uint32,
	params *chaincfg.Params, scriptFlags txscript.ScriptFlags,
	sigCache *txscript.SigCache, hashCache *txscript.HashCache) error {

	if !IsCoinStake(coinstake) {
		return ruleError(ErrBadStakeKernel, "CheckProofOfStake called on non-coinstake tx")
	}

	txIn := coinstake.MsgTx().TxIn[0]
	coinPrev := view.LookupEntry(txIn.PreviousOutPoint)
	if coinPrev == nil || coinPrev.IsSpent() {
		return ruleError(ErrBadStakeKernel, fmt.Sprintf(
			"stake prevout does not exist: %v", txIn.PreviousOutPoint))
	}

	maturity := int32(params.CoinbaseMaturity)
	if prevNode.height+1-coinPrev.BlockHeight() < maturity {
		return ruleError(ErrBadStakeKernel, fmt.Sprintf(
			"stake prevout not mature: got %d, need %d",
			prevNode.height+1-coinPrev.BlockHeight(), maturity))
	}

	blockFrom := prevNode.Ancestor(coinPrev.BlockHeight())
	if blockFrom == nil {
		return ruleError(ErrBadStakeKernel, fmt.Sprintf(
			"block at height %d for stake prevout not loaded", coinPrev.BlockHeight()))
	}

	// Verify input 0 signature with deployment-gated P2SH/Witness/Taproot flags.
	var txSigHashes *txscript.TxSigHashes
	if hashCache != nil {
		txSigHashes, _ = hashCache.GetSigHashes(coinstake.Hash())
	}
	if txSigHashes == nil {
		txSigHashes = txscript.NewTxSigHashes(coinstake.MsgTx(), view)
	}
	vm, err := txscript.NewEngine(
		coinPrev.PkScript(), coinstake.MsgTx(), 0, scriptFlags,
		sigCache, txSigHashes, coinPrev.Amount(), view,
	)
	if err != nil {
		return ruleError(ErrBadStakeKernel, fmt.Sprintf(
			"coinstake script engine init failed: %v", err))
	}
	if err := vm.Execute(); err != nil {
		return ruleError(ErrBadStakeKernel, fmt.Sprintf(
			"coinstake input 0 script verification failed: %v", err))
	}

	blockFromTime := coinPrev.TxTime()
	if blockFromTime == 0 {
		blockFromTime = uint32(blockFrom.timestamp)
	}
	if !checkStakeKernelHashWithModifier(stakeModifier, bits, blockFromTime,
		coinPrev.Amount(), txIn.PreviousOutPoint, nTimeTx) {
		return ruleError(ErrBadStakeKernel, fmt.Sprintf(
			"stake kernel hash failed on coinstake %v", coinstake.Hash()))
	}
	return nil
}

// isCompressedOrUncompressedPubKey mirrors IsCompressedOrUncompressedPubKey in
// Blackcoin More (src/script/interpreter.cpp).
func isCompressedOrUncompressedPubKey(b []byte) bool {
	switch len(b) {
	case 33:
		return b[0] == 0x02 || b[0] == 0x03
	case 65:
		return b[0] == 0x04 || b[0] == 0x06 || b[0] == 0x07
	default:
		return false
	}
}

// CheckBlockSignature validates vchBlockSig against the block hash, matching
// CheckBlockSignature() in Blackcoin More (src/validation.cpp:3701-3739).
func CheckBlockSignature(block *btcutil.Block) error {
	msgBlock := block.MsgBlock()
	if msgBlock.IsProofOfWork() {
		if len(msgBlock.Signature) != 0 {
			return ruleError(ErrBadBlockSignature,
				"proof-of-work block must not carry a block signature")
		}
		return nil
	}

	if len(msgBlock.Signature) == 0 {
		return ruleError(ErrBadBlockSignature,
			"proof-of-stake block missing block signature")
	}
	if len(msgBlock.Transactions) < 2 || len(msgBlock.Transactions[1].TxOut) < 2 {
		return ruleError(ErrBadBlockSignature,
			"coinstake missing signing output vout[1]")
	}

	pkScript := msgBlock.Transactions[1].TxOut[1].PkScript
	var pubKeyBytes []byte

	if txscript.IsPayToPubKey(pkScript) {
		tok := txscript.MakeScriptTokenizer(0, pkScript)
		if !tok.Next() || tok.Err() != nil {
			return ruleError(ErrBadBlockSignature, "failed to parse P2PK signing script")
		}
		pubKeyBytes = tok.Data()
	} else {
		// OP_RETURN carrier: extract pubkey from first push after OP_RETURN.
		// Intentionally uses `else` (not strict NULL_DATA) to match 26.2/29.x consensus.
		tok := txscript.MakeScriptTokenizer(0, pkScript)
		if !tok.Next() || tok.Err() != nil || tok.Opcode() != txscript.OP_RETURN {
			return ruleError(ErrBadBlockSignature, "invalid PoS signing output script")
		}
		if !tok.Next() || tok.Err() != nil {
			return ruleError(ErrBadBlockSignature, "missing pubkey push after OP_RETURN")
		}
		pubKeyBytes = tok.Data()
		if !isCompressedOrUncompressedPubKey(pubKeyBytes) {
			return ruleError(ErrBadBlockSignature, "OP_RETURN signing key is not a valid pubkey")
		}
	}

	pubKey, err := btcec.ParsePubKey(pubKeyBytes)
	if err != nil {
		return ruleError(ErrBadBlockSignature, fmt.Sprintf("invalid block signing pubkey: %v", err))
	}
	// Blackcoin More's CPubKey::Verify (src/pubkey.cpp:277-292) uses
	// ecdsa_signature_parse_der_lax and normalizes high-S before verifying.
	sig, err := parseDERSignatureLax(msgBlock.Signature)
	if err != nil {
		return ruleError(ErrBadBlockSignature, fmt.Sprintf("invalid block signature DER: %v", err))
	}

	hash := block.Hash()
	if !sig.Verify(hash[:], pubKey) {
		return ruleError(ErrBadBlockSignature, "block signature verification failed")
	}
	return nil
}

// parseDERSignatureLax mirrors ecdsa_signature_parse_der_lax in Blackcoin More
// (src/pubkey.cpp:45-185) so historical non-strict DER and high-S PoS block
// signatures validate identically to blackmored.
func parseDERSignatureLax(input []byte) (*ecdsa.Signature, error) {
	pos := 0
	if pos == len(input) || input[pos] != 0x30 {
		return nil, fmt.Errorf("missing DER sequence tag")
	}
	pos++

	if pos == len(input) {
		return nil, fmt.Errorf("missing DER sequence length")
	}
	lenbyte := int(input[pos])
	pos++
	if lenbyte&0x80 != 0 {
		lenbyte -= 0x80
		if lenbyte > len(input)-pos {
			return nil, fmt.Errorf("truncated DER sequence length")
		}
		pos += lenbyte
	}

	readInt := func() ([]byte, error) {
		if pos == len(input) || input[pos] != 0x02 {
			return nil, fmt.Errorf("missing DER integer tag")
		}
		pos++
		if pos == len(input) {
			return nil, fmt.Errorf("missing DER integer length")
		}
		lb := int(input[pos])
		pos++
		var ilen int
		if lb&0x80 != 0 {
			lb -= 0x80
			if lb > len(input)-pos {
				return nil, fmt.Errorf("truncated DER integer length")
			}
			for lb > 0 && input[pos] == 0 {
				pos++
				lb--
			}
			if lb >= 4 {
				return nil, fmt.Errorf("DER integer length overflow")
			}
			for lb > 0 {
				ilen = (ilen << 8) + int(input[pos])
				pos++
				lb--
			}
		} else {
			ilen = lb
		}
		if ilen > len(input)-pos {
			return nil, fmt.Errorf("truncated DER integer")
		}
		val := input[pos : pos+ilen]
		pos += ilen
		return val, nil
	}

	rBytes, err := readInt()
	if err != nil {
		return nil, err
	}
	sBytes, err := readInt()
	if err != nil {
		return nil, err
	}

	for len(rBytes) > 0 && rBytes[0] == 0 {
		rBytes = rBytes[1:]
	}
	for len(sBytes) > 0 && sBytes[0] == 0 {
		sBytes = sBytes[1:]
	}
	if len(rBytes) > 32 || len(sBytes) > 32 {
		return nil, fmt.Errorf("DER integer exceeds 32 bytes")
	}

	var rBuf, sBuf [32]byte
	copy(rBuf[32-len(rBytes):], rBytes)
	copy(sBuf[32-len(sBytes):], sBytes)

	var r, s btcec.ModNScalar
	if r.SetBytes(&rBuf) != 0 || r.IsZero() {
		return nil, fmt.Errorf("invalid signature R scalar")
	}
	if s.SetBytes(&sBuf) != 0 || s.IsZero() {
		return nil, fmt.Errorf("invalid signature S scalar")
	}
	if s.IsOverHalfOrder() {
		s.Negate()
	}
	return ecdsa.NewSignature(&r, &s), nil
}

// CheckUnknownWitnessVersions rejects blocks creating outputs with witness
// version > 1 (Protocol V3.2 rule in ContextualCheckBlock).
func CheckUnknownWitnessVersions(block *btcutil.Block) error {
	for _, tx := range block.MsgBlock().Transactions {
		for _, txOut := range tx.TxOut {
			if !txscript.IsWitnessProgram(txOut.PkScript) {
				continue
			}
			ver, _, err := txscript.ExtractWitnessProgramInfo(txOut.PkScript)
			if err != nil {
				continue
			}
			if ver > 1 {
				return ruleError(ErrUnknownWitnessVersion, fmt.Sprintf(
					"block contains output with unknown witness version %d", ver))
			}
		}
	}
	return nil
}

// txUnixTime returns 0 for unset (zero or epoch) transaction timestamps.
func txUnixTime(tx *wire.MsgTx) int64 {
	if tx.Timestamp.IsZero() {
		return 0
	}
	u := tx.Timestamp.Unix()
	if u <= 0 {
		return 0
	}
	return u
}

// CheckBlackcoinBlockSanity performs Blackcoin-specific block checks matching
// CheckBlock() in src/validation.cpp (timestamps, PoS coinbase marker,
// coinstake placement, block signature, and V3.2 v1 tx timestamp rule).
func CheckBlackcoinBlockSanity(block *btcutil.Block, params *chaincfg.Params,
	chainHeight int32, checkSig bool) error {

	msgBlock := block.MsgBlock()
	blockTime := msgBlock.Header.Timestamp.Unix()

	// Coinbase timestamp check (v1 coinbase only; v2+ have no serialized nTime).
	cb := msgBlock.Transactions[0]
	cbTime := blockTime
	if wire.HasTxTimestamp(cb.Version) {
		if t := txUnixTime(cb); t != 0 {
			cbTime = t
		}
	}
	if blockTime > FutureDrift(chainHeight, cbTime, params) {
		return ruleError(ErrTxTimeViolation, "coinbase timestamp is too early")
	}

	isPoS := msgBlock.IsProofOfStake()
	if isPoS {
		cs := msgBlock.Transactions[1]
		csTime := blockTime
		if t := txUnixTime(cs); t != 0 {
			csTime = t
		}
		if !CheckCoinStakeTimestamp(blockTime, csTime, params) {
			return ruleError(ErrBadCoinstakeTime, "coinstake timestamp violation")
		}

		// Coinbase output must be empty (or empty + 0-value witness commitment).
		hasWitCommit := hasWitnessCommitment(block)
		if !hasWitCommit {
			if len(cb.TxOut) != 1 || !cb.TxOut[0].IsEmpty() {
				return ruleError(ErrBadCoinstake,
					"coinbase output not empty for proof-of-stake block")
			}
		} else {
			if len(cb.TxOut) != 2 || !cb.TxOut[0].IsEmpty() || cb.TxOut[1].Value != 0 {
				return ruleError(ErrBadCoinstake,
					"coinbase output not empty for segwit proof-of-stake block")
			}
		}
	}

	// No transaction at index >= 2 may be a coinstake.
	for i := 2; i < len(msgBlock.Transactions); i++ {
		if msgBlock.Transactions[i].IsCoinStake() {
			return ruleError(ErrBadCoinstake, fmt.Sprintf(
				"block contains coinstake at index %d", i))
		}
	}

	if checkSig {
		if err := CheckBlockSignature(block); err != nil {
			return err
		}
	}

	// Protocol V3.2: block timestamp must not be earlier than v1 tx nTime.
	if params.Blackcoin.IsProtocolV3_2(blockTime) {
		for _, tx := range msgBlock.Transactions {
			if wire.HasTxTimestamp(tx.Version) {
				if t := txUnixTime(tx); t != 0 && blockTime < t {
					return ruleError(ErrTxTimeViolation,
						"block timestamp earlier than v1 transaction timestamp")
				}
			}
		}
	}

	return nil
}

// hasWitnessCommitment reports whether the block's coinbase contains a
// BIP141 witness commitment output.
func hasWitnessCommitment(block *btcutil.Block) bool {
	cb := block.MsgBlock().Transactions[0]
	for _, txOut := range cb.TxOut {
		if len(txOut.PkScript) >= 38 &&
			txOut.PkScript[0] == txscript.OP_RETURN &&
			txOut.PkScript[1] == 0x24 &&
			txOut.PkScript[2] == 0xaa &&
			txOut.PkScript[3] == 0x21 &&
			txOut.PkScript[4] == 0xa9 &&
			txOut.PkScript[5] == 0xed {
			return true
		}
	}
	return false
}
