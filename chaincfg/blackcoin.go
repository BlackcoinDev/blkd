// Copyright (c) 2014-2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package chaincfg

import (
	"math/big"
	"time"

	"github.com/btcsuite/btcd/chainhash/v2"
)

// Blackcoin target limits parsed directly from blackcoin-more v29.x-dev
// (src/kernel/chainparams.cpp).
var (
	blackcoinMainPowLimit, _ = new(big.Int).SetString(
		"00000fffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", 16,
	)
	blackcoinTestPowLimit, _ = new(big.Int).SetString(
		"0000ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", 16,
	)
	blackcoinRegTestPowLimit, _ = new(big.Int).SetString(
		"7fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", 16,
	)
	blackcoinPosLimit, _ = new(big.Int).SetString(
		"00000fffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", 16,
	)
	blackcoinPosLimitV2, _ = new(big.Int).SetString(
		"000000000000ffffffffffffffffffffffffffffffffffffffffffffffffffff", 16,
	)
	blackcoinMainMinChainWork, _ = new(big.Int).SetString(
		"000000000000000000000000000000000000000000000543cb75031e9637f1d0", 16,
	)
	blackcoinTestMinChainWork, _ = new(big.Int).SetString(
		"0000000000000000000000000000000000000000000000a0419a47152bdc7c05", 16,
	)
)

// BlackcoinParams holds Proof-of-Stake and protocol activation parameters
// matching Blackcoin More v29.x-dev (src/consensus/params.h and
// src/kernel/chainparams.cpp).
type BlackcoinParams struct {
	MaxReorganizationDepth int32
	LastPOWBlock           int32
	StakeTimestampMask     int64

	PosLimit         *big.Int
	PosLimitV2       *big.Int
	PoSNoRetargeting bool

	TargetSpacingV1 time.Duration

	// Protocol activation timestamps (Unix seconds).
	ProtocolV1RetargetingFixedTime int64
	ProtocolV2Time                 int64
	ProtocolV3Time                 int64
	ProtocolV3_1Time               int64
	ProtocolV3_2Time               int64

	// Buried deployment heights for CSV (BIP68/112/113) and SegWit (BIP141/143/147).
	CSVHeight    int32
	SegwitHeight int32

	// Sync / assume-valid anchors.
	MinimumChainWork   *big.Int
	DefaultAssumeValid *chainhash.Hash

	// Informational dev-fund P2SH address (used by wallet/staking modules later).
	DevFundAddress string
}

// IsProtocolV1RetargetingFixed reports whether the V1 retargeting fix is
// active at Unix timestamp t (preserving the historical 1395631999 exception).
func (b *BlackcoinParams) IsProtocolV1RetargetingFixed(t int64) bool {
	return t > b.ProtocolV1RetargetingFixedTime && t != 1395631999
}

// IsProtocolV2 reports whether Protocol V2 is active at Unix timestamp t
// (preserving the historical 1407053678 exception).
func (b *BlackcoinParams) IsProtocolV2(t int64) bool {
	return t > b.ProtocolV2Time && t != 1407053678
}

// IsProtocolV3 reports whether Protocol V3 is active at Unix timestamp t
// (preserving the historical 1444028400 exception).
func (b *BlackcoinParams) IsProtocolV3(t int64) bool {
	return t > b.ProtocolV3Time && t != 1444028400
}

// IsProtocolV3_1 reports whether Protocol V3.1 is active at Unix timestamp t
// (preserving the historical 1713938400 exception).
func (b *BlackcoinParams) IsProtocolV3_1(t int64) bool {
	return t > b.ProtocolV3_1Time && t != 1713938400
}

// IsProtocolV3_2 reports whether Protocol V3.2 is active at Unix timestamp t.
func (b *BlackcoinParams) IsProtocolV3_2(t int64) bool {
	return t > b.ProtocolV3_2Time
}
