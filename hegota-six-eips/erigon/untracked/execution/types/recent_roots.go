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

package types

import (
	"encoding/binary"

	"github.com/erigontech/erigon/common"
	"github.com/erigontech/erigon/common/crypto"
)

// EIP-8272 @ 5e32ce9abb (Recent Roots for Frame Transactions) constants.
const (
	// RecentRootLength is the per-source ring buffer length in slots.
	RecentRootLength = 8192
	// RecentRootUsableWindow bounds how far back a reference may reach:
	// current_slot - slot <= RecentRootUsableWindow.
	RecentRootUsableWindow = RecentRootLength - 1
	// MaxRecentRootReferences bounds the tuples in one validation call.
	MaxRecentRootReferences = 16
	// RecentRootTupleBytes is the packed size of one (source_id, slot, root) tuple.
	RecentRootTupleBytes = 72
)

var (
	// RecentRootAddress hosts the recent root contract. It is an ordinary
	// contract deployment, not a protocol-installed predeploy.
	RecentRootAddress = common.HexToAddress("0x8272D9679689Ea2f307140CdF9002D27dC00Ffff")

	// RecentRootDeployer is the synthetic sender of the deployment transaction.
	RecentRootDeployer = common.HexToAddress("0x14bf16d4c9842bf1EbF396e553477C66EB0a8A82")

	// RecentRootCode is the runtime code of the recent root contract
	// (EIP-8272 @ 5e32ce9abb, "Bytecode").
	RecentRootCode = common.FromHex("346100ba57366040146100c05736604836066100ba5780156100ba5761048081116100ba574b60005b602081013560c01c828110156100ba5780830361200011156100ba577f8f42481679c8e6fefa040974b3c905e0ce3f2e464ba93acdb074a41181617efc60005260488260203760686000207fbdc897da2177d260ff5f4be5d4b2aad43f89c3347a305b584fa5a2546d053daa60005290611fff1660c01b60405260486000205414156100ba5760480182811061002857005b60006000fd5b33600052602060006020376034600c20807f8f42481679c8e6fefa040974b3c905e0ce3f2e464ba93acdb074a41181617efc6040524b606852606052602060206088376068604020817fbdc897da2177d260ff5f4be5d4b2aad43f89c3347a305b584fa5a2546d053daa60a852611fff4b1660d05260c852604860a8205500")

	// RecentRootInitCode is the deployment transaction input; executing it
	// installs RecentRootCode (EIP-8272 @ 5e32ce9abb, "Deployment").
	RecentRootInitCode = common.FromHex("61014080600a5f395ff3346100ba57366040146100c05736604836066100ba5780156100ba5761048081116100ba574b60005b602081013560c01c828110156100ba5780830361200011156100ba577f8f42481679c8e6fefa040974b3c905e0ce3f2e464ba93acdb074a41181617efc60005260488260203760686000207fbdc897da2177d260ff5f4be5d4b2aad43f89c3347a305b584fa5a2546d053daa60005290611fff1660c01b60405260486000205414156100ba5760480182811061002857005b60006000fd5b33600052602060006020376034600c20807f8f42481679c8e6fefa040974b3c905e0ce3f2e464ba93acdb074a41181617efc6040524b606852606052602060206088376068604020817fbdc897da2177d260ff5f4be5d4b2aad43f89c3347a305b584fa5a2546d053daa60a852611fff4b1660d05260c852604860a8205500")

	// RecentRootCodeHash identifies the deployed contract code; public mempool
	// validation requires exactly this code at RecentRootAddress.
	RecentRootCodeHash = crypto.Keccak256Hash(RecentRootCode)

	recentRootEntryDomain   = crypto.Keccak256Hash([]byte("RECENT_ROOT_ENTRY"))
	recentRootStorageDomain = crypto.Keccak256Hash([]byte("RECENT_ROOT_STORAGE"))
)

// RecentRootTuple is one (source_id, slot, root) reference from a recent root
// verifier frame's data.
type RecentRootTuple struct {
	SourceID common.Hash
	Slot     uint64
	Root     common.Hash
}

// RecentRootSourceID derives the source identifier for a writer address and salt:
// keccak256(source_address || salt).
func RecentRootSourceID(source common.Address, salt common.Hash) common.Hash {
	var input [52]byte
	copy(input[:20], source[:])
	copy(input[20:], salt[:])
	return crypto.Keccak256Hash(input[:])
}

// RecentRootEntryHash commits an entry: keccak256(RECENT_ROOT_ENTRY_DOMAIN ||
// source_id || uint64_be(slot) || root).
func RecentRootEntryHash(sourceID common.Hash, slot uint64, root common.Hash) common.Hash {
	var input [104]byte
	copy(input[:32], recentRootEntryDomain[:])
	copy(input[32:64], sourceID[:])
	binary.BigEndian.PutUint64(input[64:72], slot)
	copy(input[72:], root[:])
	return crypto.Keccak256Hash(input[:])
}

// RecentRootStorageKey derives the ring-buffer storage key for a source at
// index i: keccak256(RECENT_ROOT_STORAGE_DOMAIN || source_id || uint64_be(i)).
func RecentRootStorageKey(sourceID common.Hash, i uint64) common.Hash {
	var input [72]byte
	copy(input[:32], recentRootStorageDomain[:])
	copy(input[32:64], sourceID[:])
	binary.BigEndian.PutUint64(input[64:72], i)
	return crypto.Keccak256Hash(input[:])
}

// RecentRootStorageKeys returns the storage keys a validation call with the
// given tuples may read: one ring-buffer slot per tuple. The recent root
// contract reads no other storage.
func RecentRootStorageKeys(tuples []RecentRootTuple) []common.Hash {
	keys := make([]common.Hash, len(tuples))
	for i, tuple := range tuples {
		keys[i] = RecentRootStorageKey(tuple.SourceID, tuple.Slot%RecentRootLength)
	}
	return keys
}

// ParseRecentRootTuples decodes a validation operation's calldata: n packed
// 72-byte tuples with 1 <= n <= MAX_RECENT_ROOT_REFERENCES. It reports false
// for empty data, a non-multiple length, or too many tuples; the contract
// reverts on exactly these inputs.
func ParseRecentRootTuples(data []byte) ([]RecentRootTuple, bool) {
	if len(data) == 0 || len(data)%RecentRootTupleBytes != 0 || len(data)/RecentRootTupleBytes > MaxRecentRootReferences {
		return nil, false
	}
	tuples := make([]RecentRootTuple, 0, len(data)/RecentRootTupleBytes)
	for off := 0; off+RecentRootTupleBytes <= len(data); off += RecentRootTupleBytes {
		tuples = append(tuples, RecentRootTuple{
			SourceID: common.BytesToHash(data[off : off+32]),
			Slot:     binary.BigEndian.Uint64(data[off+32 : off+40]),
			Root:     common.BytesToHash(data[off+40 : off+72]),
		})
	}
	return tuples, true
}

// IsRecentRootVerifier reports whether the frame has the canonical recent root
// verifier shape (EIP-8272 @ 5e32ce9abb, "Recent root verifier frame").
func (frame *Frame) IsRecentRootVerifier() bool {
	if frame.Mode != FrameVerify || frame.Target == nil || *frame.Target != RecentRootAddress {
		return false
	}
	if frame.Flags != 0 || !frame.Value.IsZero() || frame.Limits.State != 0 {
		return false
	}
	_, ok := ParseRecentRootTuples(frame.Data)
	return ok
}

// RecentRootTuples returns the references of the transaction's recent root
// verifier frame; ok is false when the transaction has none.
func (tx *FrameTransaction) RecentRootTuples() ([]RecentRootTuple, bool) {
	index := tx.RecentRootVerifierFrame()
	if index < 0 {
		return nil, false
	}
	return ParseRecentRootTuples(tx.Frames[index].Data)
}

// RecentRootStale reports whether a reference is unusable at currentSlot.
// References must target strictly earlier slots and stay inside the ring.
func RecentRootStale(currentSlot, slot uint64) bool {
	return slot >= currentSlot || currentSlot-slot >= RecentRootLength
}

// RecentRootVerifierFrame returns the index of the transaction's recent root
// verifier frame, or -1 when there is none. If several frames match the
// canonical shape it returns -2: the transaction is then ineligible for the
// public mempool, which permits at most one.
func (tx *FrameTransaction) RecentRootVerifierFrame() int {
	index := -1
	for i := range tx.Frames {
		if !tx.Frames[i].IsRecentRootVerifier() {
			continue
		}
		if index >= 0 {
			return -2
		}
		index = i
	}
	return index
}
