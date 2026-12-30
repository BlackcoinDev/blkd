// Copyright (c) 2026 The Blackcoin developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package txscript

import "testing"

func TestBlackcoinMaxOpReturnRelay(t *testing.T) {
	if MaxDataCarrierSize != 220 {
		t.Fatalf("MaxDataCarrierSize=%d, want 220", MaxDataCarrierSize)
	}
	if MaxOpReturnRelay != 223 {
		t.Fatalf("MaxOpReturnRelay=%d, want 223", MaxOpReturnRelay)
	}

	payload := make([]byte, MaxDataCarrierSize)

	// Minimal push: OP_RETURN + OP_PUSHDATA1 + len(220) + 220 bytes = 223 bytes.
	minimal := make([]byte, 0, 223)
	minimal = append(minimal, OP_RETURN, OP_PUSHDATA1, byte(len(payload)))
	minimal = append(minimal, payload...)
	if len(minimal) != MaxOpReturnRelay {
		t.Fatalf("minimal script len=%d, want %d", len(minimal), MaxOpReturnRelay)
	}
	if !isNullDataScript(0, minimal) {
		t.Fatalf("expected 223-byte minimal OP_RETURN script to be accepted")
	}

	// Non-minimal OP_PUSHDATA2: 224 bytes total must be rejected.
	pushData2 := make([]byte, 0, 224)
	pushData2 = append(pushData2, OP_RETURN, OP_PUSHDATA2, byte(len(payload)), 0x00)
	pushData2 = append(pushData2, payload...)
	if isNullDataScript(0, pushData2) {
		t.Fatalf("expected 224-byte OP_PUSHDATA2 OP_RETURN script to be rejected")
	}

	// Non-minimal OP_PUSHDATA4: 226 bytes total must be rejected.
	pushData4 := make([]byte, 0, 226)
	pushData4 = append(pushData4, OP_RETURN, OP_PUSHDATA4, byte(len(payload)), 0x00, 0x00, 0x00)
	pushData4 = append(pushData4, payload...)
	if isNullDataScript(0, pushData4) {
		t.Fatalf("expected 226-byte OP_PUSHDATA4 OP_RETURN script to be rejected")
	}
}
