/* SPDX-License-Identifier: MIT
 *
 * Copyright (C) 2017-2025 WireGuard LLC. All Rights Reserved.
 */

package device

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"sync"
)

// MaxIndexPrefixBits caps how many high bits of a local index can be fixed.
// The rest stay random: with 12 bits fixed, a device still has 2^20 indexes
// to choose from, far more than it holds live at once.
const MaxIndexPrefixBits = 12

type IndexTableEntry struct {
	peer      *Peer
	handshake *Handshake
	keypair   *Keypair
}

type IndexTable struct {
	sync.RWMutex
	table map[uint32]IndexTableEntry

	// prefix is placed in the bits of every new local index that prefixMask
	// selects (the high bits). The peer echoes our local index back as the
	// receiver index of every packet it sends us, so a fixed prefix lets
	// something in front of this device, such as a load balancer, tell
	// from the packet alone which device a session belongs to. A zero
	// mask keeps indexes fully random.
	prefix     uint32
	prefixMask uint32
}

func randUint32() (uint32, error) {
	var integer [4]byte
	_, err := rand.Read(integer[:])
	// Arbitrary endianness; both are intrinsified by the Go compiler.
	return binary.LittleEndian.Uint32(integer[:]), err
}

func (table *IndexTable) Init() {
	table.Lock()
	defer table.Unlock()
	table.table = make(map[uint32]IndexTableEntry)
}

// SetPrefix fixes the top bits of every local index allocated from now on to
// prefix. bits == 0 makes indexes fully random again. Indexes already in use
// keep working: lookups go by full index, so only new handshakes pick up the
// new prefix.
func (table *IndexTable) SetPrefix(prefix uint32, bits uint8) error {
	if bits > MaxIndexPrefixBits {
		return fmt.Errorf("index prefix: %d bits is more than the maximum of %d", bits, MaxIndexPrefixBits)
	}
	if bits == 0 && prefix != 0 {
		return fmt.Errorf("index prefix: %d needs a non-zero number of bits", prefix)
	}
	if bits > 0 && prefix >= 1<<bits {
		return fmt.Errorf("index prefix: %d does not fit in %d bits", prefix, bits)
	}

	table.Lock()
	defer table.Unlock()
	if bits == 0 {
		table.prefix, table.prefixMask = 0, 0
		return nil
	}
	shift := 32 - uint32(bits)
	table.prefix = prefix << shift
	table.prefixMask = ^uint32(0) << shift
	return nil
}

func (table *IndexTable) Delete(index uint32) {
	table.Lock()
	defer table.Unlock()
	delete(table.table, index)
}

func (table *IndexTable) SwapIndexForKeypair(index uint32, keypair *Keypair) {
	table.Lock()
	defer table.Unlock()
	entry, ok := table.table[index]
	if !ok {
		return
	}
	table.table[index] = IndexTableEntry{
		peer:      entry.peer,
		keypair:   keypair,
		handshake: nil,
	}
}

func (table *IndexTable) NewIndexForHandshake(peer *Peer, handshake *Handshake) (uint32, error) {
	for {
		// generate random index

		index, err := randUint32()
		if err != nil {
			return index, err
		}

		// check if index used

		table.RLock()
		index = index&^table.prefixMask | table.prefix
		_, ok := table.table[index]
		table.RUnlock()
		if ok {
			continue
		}

		// check again while locked

		table.Lock()
		_, found := table.table[index]
		if found {
			table.Unlock()
			continue
		}
		table.table[index] = IndexTableEntry{
			peer:      peer,
			handshake: handshake,
			keypair:   nil,
		}
		table.Unlock()
		return index, nil
	}
}

func (table *IndexTable) Lookup(id uint32) IndexTableEntry {
	table.RLock()
	defer table.RUnlock()
	return table.table[id]
}
