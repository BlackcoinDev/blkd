// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package chaincfg

import (
	"testing"

	"github.com/btcsuite/btcd/wire/v2"
)

func TestBlackcoinGenesisBlocks(t *testing.T) {
	cases := []struct {
		name           string
		params         *Params
		wantMagic      wire.BitcoinNet
		wantPort       string
		wantHash       string
		wantMerkleRoot string
	}{
		{
			name:           "mainnet",
			params:         &MainNetParams,
			wantMagic:      0x05223570,
			wantPort:       "15714",
			wantHash:       "000001faef25dec4fbcf906e6242621df2c183bf232f263d0ba5b101911e4563",
			wantMerkleRoot: "12630d16a97f24b287c8c2594dda5fb98c9e6c70fc61d44191931ea2aa08dc90",
		},
		{
			name:           "testnet",
			params:         &TestNet3Params,
			wantMagic:      0xefc0f2cd,
			wantPort:       "25714",
			wantHash:       "0000724595fb3b9609d441cbfb9577615c292abf07d996d3edabc48de843642d",
			wantMerkleRoot: "12630d16a97f24b287c8c2594dda5fb98c9e6c70fc61d44191931ea2aa08dc90",
		},
		{
			name:           "regtest",
			params:         &RegressionNetParams,
			wantMagic:      0x06223570,
			wantPort:       "35714",
			wantHash:       "0000724595fb3b9609d441cbfb9577615c292abf07d996d3edabc48de843642d",
			wantMerkleRoot: "12630d16a97f24b287c8c2594dda5fb98c9e6c70fc61d44191931ea2aa08dc90",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.params.Net != tc.wantMagic {
				t.Fatalf("Net magic mismatch: got %#x want %#x", tc.params.Net, tc.wantMagic)
			}
			if tc.params.DefaultPort != tc.wantPort {
				t.Fatalf("DefaultPort mismatch: got %s want %s", tc.params.DefaultPort, tc.wantPort)
			}
			gotHash := tc.params.GenesisBlock.BlockHash()
			if gotHash.String() != tc.wantHash {
				t.Fatalf("GenesisBlock.BlockHash() mismatch: got %s want %s", gotHash, tc.wantHash)
			}
			if tc.params.GenesisHash.String() != tc.wantHash {
				t.Fatalf("GenesisHash mismatch: got %s want %s", tc.params.GenesisHash, tc.wantHash)
			}
			gotTxHash := tc.params.GenesisBlock.Transactions[0].TxHash()
			if gotTxHash.String() != tc.wantMerkleRoot {
				t.Fatalf("Genesis coinbase TxHash mismatch: got %s want %s", gotTxHash, tc.wantMerkleRoot)
			}
		})
	}
}

func TestBlackcoinProtocolActivations(t *testing.T) {
	b := &MainNetParams.Blackcoin

	if b.IsProtocolV1RetargetingFixed(1395631999) {
		t.Fatalf("expected V1 retarget fix inactive at exception timestamp 1395631999")
	}
	if !b.IsProtocolV1RetargetingFixed(1395632000) {
		t.Fatalf("expected V1 retarget fix active at 1395632000")
	}

	if b.IsProtocolV2(1407053625) || b.IsProtocolV2(1407053678) {
		t.Fatalf("expected V2 inactive at threshold and historical exception 1407053678")
	}
	if !b.IsProtocolV2(1407053679) {
		t.Fatalf("expected V2 active at 1407053679")
	}

	if b.IsProtocolV3(1444028400) || !b.IsProtocolV3(1444028401) {
		t.Fatalf("unexpected V3 boundary behavior")
	}

	if b.IsProtocolV3_1(1713938400) || !b.IsProtocolV3_1(1713938401) {
		t.Fatalf("unexpected V3.1 boundary behavior")
	}

	if b.IsProtocolV3_2(1796043600) || !b.IsProtocolV3_2(1796043632) {
		t.Fatalf("unexpected V3.2 boundary behavior")
	}

	if got := RegressionNetParams.Deployments[DeploymentSegwit].EffectiveAlwaysActiveHeight(); got != 1 {
		t.Fatalf("expected regtest SegWit AlwaysActiveHeight=1, got %d", got)
	}
}
