/* SPDX-License-Identifier: MIT
 *
 * Copyright (C) 2017-2025 WireGuard LLC. All Rights Reserved.
 */

package device

import "testing"

func newTestIndexTable(t *testing.T, prefix uint32, bits uint8) *IndexTable {
	t.Helper()
	var table IndexTable
	table.Init()
	if err := table.SetPrefix(prefix, bits); err != nil {
		t.Fatalf("SetPrefix(%d, %d): %v", prefix, bits, err)
	}
	return &table
}

func TestIndexPrefix(t *testing.T) {
	for _, bits := range []uint8{1, 8, MaxIndexPrefixBits} {
		prefix := uint32(1)<<bits - 1 // all ones: catches a mask that is off by one bit
		table := newTestIndexTable(t, prefix, bits)
		shift := 32 - uint32(bits)

		seen := make(map[uint32]bool)
		var randomBits uint32
		for i := 0; i < 1000; i++ {
			index, err := table.NewIndexForHandshake(nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := index >> shift; got != prefix {
				t.Fatalf("bits=%d: index %#08x has prefix %d, want %d", bits, index, got, prefix)
			}
			if seen[index] {
				t.Fatalf("bits=%d: index %#08x allocated twice", bits, index)
			}
			seen[index] = true
			randomBits |= index &^ table.prefixMask
		}
		// The low bits must still vary: every one of them should have been
		// set at least once in 1000 draws.
		if want := ^uint32(0) >> bits; randomBits != want {
			t.Errorf("bits=%d: random part only covered %#08x, want %#08x", bits, randomBits, want)
		}
	}
}

func TestIndexPrefixZeroPrefix(t *testing.T) {
	table := newTestIndexTable(t, 0, 8)
	for i := 0; i < 1000; i++ {
		index, err := table.NewIndexForHandshake(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if index>>24 != 0 {
			t.Fatalf("index %#08x should have a zero top byte", index)
		}
	}
}

func TestIndexPrefixDisabled(t *testing.T) {
	table := newTestIndexTable(t, 3, 8)
	if err := table.SetPrefix(0, 0); err != nil {
		t.Fatal(err)
	}
	var top uint32
	for i := 0; i < 1000; i++ {
		index, err := table.NewIndexForHandshake(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		top |= index
	}
	if top>>24 != 0xff {
		t.Errorf("with the prefix cleared, the top byte should be random again; saw only %#02x", top>>24)
	}
}

func TestIndexPrefixChangeKeepsOldIndexes(t *testing.T) {
	table := newTestIndexTable(t, 1, 8)
	peer := new(Peer)
	old, err := table.NewIndexForHandshake(peer, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := table.SetPrefix(2, 8); err != nil {
		t.Fatal(err)
	}
	if got := table.Lookup(old).peer; got != peer {
		t.Fatalf("index %#08x from the old prefix no longer resolves", old)
	}
	next, err := table.NewIndexForHandshake(peer, nil)
	if err != nil {
		t.Fatal(err)
	}
	if next>>24 != 2 {
		t.Fatalf("index %#08x after the change should use prefix 2", next)
	}
}

func TestIndexPrefixInvalid(t *testing.T) {
	var table IndexTable
	table.Init()
	for _, tc := range []struct {
		prefix uint32
		bits   uint8
	}{
		{prefix: 0, bits: MaxIndexPrefixBits + 1},
		{prefix: 1, bits: 0},
		{prefix: 256, bits: 8},
		{prefix: 2, bits: 1},
	} {
		if err := table.SetPrefix(tc.prefix, tc.bits); err == nil {
			t.Errorf("SetPrefix(%d, %d) should fail", tc.prefix, tc.bits)
		}
	}
	// A rejected call must leave indexes fully random.
	if table.prefixMask != 0 || table.prefix != 0 {
		t.Errorf("rejected SetPrefix changed the table: prefix %#08x mask %#08x", table.prefix, table.prefixMask)
	}
}

// TestIndexPrefixHandshake checks the property a load balancer relies on: after
// a handshake, the index each side sends to the other carries the receiving
// side's prefix.
func TestIndexPrefixHandshake(t *testing.T) {
	goroutineLeakCheck(t)
	pair := genTestPair(t, false)
	prefixes := [2]uint32{5, 9}
	for i := range pair {
		if err := pair[i].dev.SetIndexPrefix(prefixes[i], 8); err != nil {
			t.Fatal(err)
		}
	}
	pair.Send(t, Ping, nil)
	pair.Send(t, Pong, nil)

	for i := range pair {
		dev := pair[i].dev
		dev.peers.RLock()
		for _, peer := range dev.peers.keyMap {
			kp := peer.keypairs.Current()
			if kp == nil {
				t.Fatalf("dev%d: no current keypair after ping", i)
			}
			if got := kp.localIndex >> 24; got != prefixes[i] {
				t.Errorf("dev%d: local index %#08x has prefix %d, want %d", i, kp.localIndex, got, prefixes[i])
			}
			if got := kp.remoteIndex >> 24; got != prefixes[i^1] {
				t.Errorf("dev%d: remote index %#08x has prefix %d, want the other side's %d", i, kp.remoteIndex, got, prefixes[i^1])
			}
		}
		dev.peers.RUnlock()
	}
}
