// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package peer

import (
	"testing"

	"github.com/btcsuite/btcd/wire/v2"
)

func TestBlackcoinMinProtocolVersion(t *testing.T) {
	if MinAcceptableProtocolVersion != wire.MinPeerProtocolVersion {
		t.Fatalf("MinAcceptableProtocolVersion=%d, want %d",
			MinAcceptableProtocolVersion, wire.MinPeerProtocolVersion)
	}
	if MinAcceptableProtocolVersion != 70016 {
		t.Fatalf("expected Blackcoin min peer protocol version 70016, got %d",
			MinAcceptableProtocolVersion)
	}
}
