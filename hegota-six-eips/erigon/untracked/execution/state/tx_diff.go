// Copyright 2026 The Erigon Authors
// This file is part of Erigon.
//
// Erigon is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// Erigon is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with Erigon. If not, see <http://www.gnu.org/licenses/>.

package state

import (
	"bytes"
	"slices"

	"github.com/holiman/uint256"

	"github.com/erigontech/erigon/common"
	"github.com/erigontech/erigon/execution/types"
	"github.com/erigontech/erigon/execution/types/accounts"
)

// EIP-7906 @ 9099f412d2 transaction state diff ("State Difference Semantics").
// The diff is the net difference between the transaction prestate and the state
// as of the reading TXTRACE call. It is derived from the surviving journal
// entries since transaction start (each carrying the prevalue of the first
// surviving write) combined with live reads for the current values.
//
// A storage wipe (a CREATE onto an address holding only storage, or the removal
// of an empty account that holds storage) clears slots the transaction never
// wrote; those slots are absent from Slots, as the specification requires:
// reporting them would require iterating the account's prestate storage.

// TxDiffBalance is one entry of the balances_changed table.
type TxDiffBalance struct {
	Address common.Address
	Before  uint256.Int
	After   uint256.Int
}

// TxDiffSlot is one entry of the slots_changed table.
type TxDiffSlot struct {
	Address common.Address
	Key     common.Hash
	Before  uint256.Int
	After   uint256.Int
}

// TxDiffCode is one entry of the codes_changed table, with EXTCODEHASH
// semantics: a nonexistent account counts as the empty-code hash.
type TxDiffCode struct {
	Address common.Address
	Before  common.Hash
	After   common.Hash
}

// TxDiffNonce is one entry of the nonces_changed table; a nonexistent account
// counts as nonce 0.
type TxDiffNonce struct {
	Address common.Address
	Before  uint64
	After   uint64
}

// TxDiff is the transaction's observable outcome for TXTRACE and EVENTDATACOPY.
// Entries are sorted by address as uint160, slots within an address by key as
// uint256; events keep emission order.
type TxDiff struct {
	Balances []TxDiffBalance
	Slots    []TxDiffSlot
	Codes    []TxDiffCode
	Nonces   []TxDiffNonce
	Events   types.Logs
}

// txDiffOrigins accumulates the transaction-prestate values of every account
// field and slot the transaction changed, taken from the first surviving
// journal entry for each.
type txDiffOrigins struct {
	created  map[accounts.Address]bool // account did not exist at transaction start
	balances map[accounts.Address]uint256.Int
	nonces   map[accounts.Address]uint64
	codes    map[accounts.Address]accounts.CodeHash
	slots    map[frameStorageSlot]uint256.Int
	order    []accounts.Address // first-touch order, deduplicated
}

// buildTxDiff assembles the diff of the current transaction from the journal
// entries and logs recorded since journalStart/logStart (both captured at
// transaction start, before any frame executed).
func (ibs *IntraBlockState) buildTxDiff(journalStart, logStart int) (*TxDiff, error) {
	origins := &txDiffOrigins{
		created:  make(map[accounts.Address]bool),
		balances: make(map[accounts.Address]uint256.Int),
		nonces:   make(map[accounts.Address]uint64),
		codes:    make(map[accounts.Address]accounts.CodeHash),
		slots:    make(map[frameStorageSlot]uint256.Int),
	}
	entries := ibs.journal.entries
	if journalStart > len(entries) {
		journalStart = len(entries)
	}
	for i := journalStart; i < len(entries); i++ {
		entry := &entries[i]
		addr := entry.account
		switch entry.kind {
		case kindCreateObject:
			// The account did not exist at transaction start: all fields have
			// zero prestate values.
			if _, ok := origins.created[addr]; !ok {
				origins.created[addr] = true
				origins.balances[addr] = uint256.Int{}
				origins.nonces[addr] = 0
				origins.codes[addr] = accounts.EmptyCodeHash
				origins.order = append(origins.order, addr)
			}
		case kindResetObject:
			// CREATE onto an existing account. The EIP-684 collision rule
			// admits the creation only when the account has nonce 0 and empty
			// code, so the prestate nonce and code hash are known; the balance
			// is carried over and appears only through a later change entry.
			if _, ok := origins.created[addr]; !ok {
				if _, ok = origins.nonces[addr]; !ok {
					origins.nonces[addr] = 0
				}
				if _, ok = origins.codes[addr]; !ok {
					origins.codes[addr] = accounts.EmptyCodeHash
				}
				if !slices.Contains(origins.order, addr) {
					origins.order = append(origins.order, addr)
				}
			}
		case kindBalance, kindSelfdestruct:
			// selfdestructChange also records the pre-destruct balance.
			if _, ok := origins.balances[addr]; !ok {
				origins.balances[addr] = entry.value
				origins.order = append(origins.order, addr)
			}
		case kindNonce:
			if _, ok := origins.nonces[addr]; !ok {
				origins.nonces[addr] = entry.aux
				origins.order = append(origins.order, addr)
			}
		case kindCode:
			if _, ok := origins.codes[addr]; !ok {
				prev := accounts.EmptyCodeHash
				if entry.extra != nil {
					prev = entry.extra.prevhash
				}
				origins.codes[addr] = prev
				origins.order = append(origins.order, addr)
			}
		case kindStorage, kindFakeStorage:
			slot := frameStorageSlot{addr, entry.key}
			if _, ok := origins.slots[slot]; !ok {
				origins.slots[slot] = entry.value
			}
		}
	}

	diff := &TxDiff{}
	for _, addr := range origins.order {
		// Balances.
		if before, ok := origins.balances[addr]; ok {
			after, err := ibs.GetBalance(addr)
			if err != nil {
				return nil, err
			}
			if before != after {
				diff.Balances = append(diff.Balances, TxDiffBalance{Address: addr.Value(), Before: before, After: after})
			}
		}
		// Nonces.
		if before, ok := origins.nonces[addr]; ok {
			after, err := ibs.GetNonce(addr)
			if err != nil {
				return nil, err
			}
			if before != after {
				diff.Nonces = append(diff.Nonces, TxDiffNonce{Address: addr.Value(), Before: before, After: after})
			}
		}
		// Code hashes, with EXTCODEHASH semantics.
		if before, ok := origins.codes[addr]; ok {
			after, err := ibs.GetCodeHash(addr)
			if err != nil {
				return nil, err
			}
			if before != after {
				diff.Codes = append(diff.Codes, TxDiffCode{Address: addr.Value(), Before: before.Value(), After: after.Value()})
			}
		}
	}
	for slot, before := range origins.slots {
		after, err := ibs.GetState(slot.address, slot.key)
		if err != nil {
			return nil, err
		}
		if before != after {
			diff.Slots = append(diff.Slots, TxDiffSlot{Address: slot.address.Value(), Key: slot.key.Value(), Before: before, After: after})
		}
	}

	// Deterministic enumeration: addresses ascending as uint160, storage keys
	// ascending as uint256 within one address.
	compareAddress := func(a, b common.Address) int { return bytes.Compare(a[:], b[:]) }
	slices.SortFunc(diff.Balances, func(a, b TxDiffBalance) int { return compareAddress(a.Address, b.Address) })
	slices.SortFunc(diff.Codes, func(a, b TxDiffCode) int { return compareAddress(a.Address, b.Address) })
	slices.SortFunc(diff.Nonces, func(a, b TxDiffNonce) int { return compareAddress(a.Address, b.Address) })
	slices.SortFunc(diff.Slots, func(a, b TxDiffSlot) int {
		if c := compareAddress(a.Address, b.Address); c != 0 {
			return c
		}
		return bytes.Compare(a.Key[:], b.Key[:])
	})

	// Events survive in emission order; reverted frames' logs are already gone.
	if logStart >= 0 && logStart <= ibs.LogCount() {
		diff.Events = ibs.LogsSince(logStart)
	}
	return diff, nil
}
