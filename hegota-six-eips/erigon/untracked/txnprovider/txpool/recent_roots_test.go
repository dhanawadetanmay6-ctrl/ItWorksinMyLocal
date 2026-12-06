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

package txpool

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/erigontech/erigon/common"
	"github.com/erigontech/erigon/common/crypto"
	"github.com/erigontech/erigon/execution/chain"
	"github.com/erigontech/erigon/execution/protocol/mdgas"
	"github.com/erigontech/erigon/execution/types"
	"github.com/erigontech/erigon/execution/types/accounts"
	"github.com/erigontech/erigon/node/gointerfaces"
	"github.com/erigontech/erigon/node/gointerfaces/remoteproto"
	"github.com/erigontech/erigon/txnprovider/txpool/txpoolcfg"
)

const recentRootTestCurrentSlot = 10_000

func recentRootTestData(slots ...uint64) []byte {
	sourceID, root := common.Hash{1}, common.Hash{2}
	data := make([]byte, 0, len(slots)*types.RecentRootTupleBytes)
	for _, slot := range slots {
		tuple := make([]byte, types.RecentRootTupleBytes)
		copy(tuple[:32], sourceID[:])
		binary.BigEndian.PutUint64(tuple[32:40], slot)
		copy(tuple[40:], root[:])
		data = append(data, tuple...)
	}
	return data
}

func recentRootPoolSlot(t *testing.T, sender common.Address, slots ...uint64) *TxnSlot {
	t.Helper()
	slot := framePoolSlot(t, sender, 1, 2)
	frame := slot.Txn.(*types.FrameTransaction)
	frame.Frames = []types.Frame{
		{Mode: types.FrameVerify, Target: &types.RecentRootAddress, Data: recentRootTestData(slots...), Limits: mdgas.MdGas{Execution: 30_000}},
		{Mode: types.FrameVerify, Flags: types.FrameApproveBoth, Limits: mdgas.MdGas{Execution: 100}},
	}
	var data bytes.Buffer
	require.NoError(t, frame.MarshalBinary(&data))
	// framePoolSlot already cached the hash of the original frames.
	slot.Rlp, slot.IDHash, slot.Size = data.Bytes(), crypto.Keccak256Hash(data.Bytes()), uint32(data.Len())
	return slot
}

func TestFramePoolRecentRootAdmission(t *testing.T) {
	chainConfig := chain.AllProtocolChanges.Copy()
	chainConfig.BogotaTime = common.NewUint64(0)
	_, pool, _, _, sender := newTestPoolWithFundedSender(t, accounts.EmptyCodeHash, chainConfig)
	pool.pendingSlotNumber.Store(recentRootTestCurrentSlot)
	for name, tc := range map[string]struct {
		slot  uint64
		local bool
		want  txpoolcfg.DiscardReason
	}{
		"previous slot":      {slot: recentRootTestCurrentSlot - 1, want: txpoolcfg.Success},
		"oldest usable slot": {slot: recentRootTestCurrentSlot - types.RecentRootLength + 1, want: txpoolcfg.Success},
		"current slot":       {slot: recentRootTestCurrentSlot, want: txpoolcfg.InvalidFrame},
		"future slot":        {slot: recentRootTestCurrentSlot + 1, want: txpoolcfg.InvalidFrame},
		"outside ring":       {slot: recentRootTestCurrentSlot - types.RecentRootLength, want: txpoolcfg.InvalidFrame},
		"local stale":        {slot: recentRootTestCurrentSlot, local: true, want: txpoolcfg.Success},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, pool.validateFrame(recentRootPoolSlot(t, sender, tc.slot), tc.local))
		})
	}
	t.Run("without a slot number", func(t *testing.T) {
		pool.pendingSlotNumber.Store(0)
		require.Equal(t, txpoolcfg.InvalidFrame, pool.validateFrame(recentRootPoolSlot(t, sender, recentRootTestCurrentSlot-1), false))
	})
}

func TestFramePoolRecentRootSlotEviction(t *testing.T) {
	ctx, pool, sender := keyedFramePoolEnv(t)
	pool.pendingSlotNumber.Store(recentRootTestCurrentSlot)
	slot := recentRootPoolSlot(t, sender, recentRootTestCurrentSlot-1)
	var txns TxnSlots
	txns.Append(slot, sender[:], true)
	reasons, err := pool.AddLocalTxns(ctx, txns)
	require.NoError(t, err)
	require.Equal(t, txpoolcfg.Success, reasons[0])
	backend := pool.ethBackend.(*frameValidationBackend)
	backend.calls = nil

	pool.pendingSlotNumber.Store(recentRootTestCurrentSlot + types.RecentRootLength)
	pool.lock.Lock()
	pending := pool.invalidateFrames(newBlockChangeForAccounts(common.Hash{2}, 0, sender))
	pool.lock.Unlock()
	require.Empty(t, pending)
	require.Empty(t, backend.calls, "age eviction needs no simulation")
	require.NotContains(t, pool.byHash, string(slot.IDHash[:]))
	require.Empty(t, pool.frameReservations)
}

func TestFramePoolRecentRootStorageDependency(t *testing.T) {
	for name, tc := range map[string]struct {
		key          func(tuple types.RecentRootTuple) common.Hash
		revalidating bool
	}{
		"referenced entry": {
			key: func(tuple types.RecentRootTuple) common.Hash {
				return types.RecentRootStorageKey(tuple.SourceID, tuple.Slot%types.RecentRootLength)
			},
			revalidating: true,
		},
		"unreferenced entry": {
			key: func(types.RecentRootTuple) common.Hash {
				return types.RecentRootStorageKey(common.Hash{9}, 1)
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, pool, sender := keyedFramePoolEnv(t)
			pool.pendingSlotNumber.Store(recentRootTestCurrentSlot)
			slot := recentRootPoolSlot(t, sender, recentRootTestCurrentSlot-1)
			var txns TxnSlots
			txns.Append(slot, sender[:], true)
			reasons, err := pool.AddLocalTxns(ctx, txns)
			require.NoError(t, err)
			require.Equal(t, txpoolcfg.Success, reasons[0])
			backend := pool.ethBackend.(*frameValidationBackend)
			backend.calls, backend.valid = nil, false

			tuples, ok := slot.Txn.(*types.FrameTransaction).RecentRootTuples()
			require.True(t, ok)
			change := &remoteproto.AccountChange{
				Address: gointerfaces.ConvertAddressToH160(types.RecentRootAddress), Action: remoteproto.Action_STORAGE,
				StorageChanges: []*remoteproto.StorageChange{{Location: gointerfaces.ConvertHashToH256(tc.key(tuples[0]))}},
			}
			pool.lock.Lock()
			pending := pool.invalidateFrames(&remoteproto.StateChangeBatch{ChangeBatch: []*remoteproto.StateChange{{Changes: []*remoteproto.AccountChange{change}}}})
			generation := pool.stateGeneration
			pool.lock.Unlock()
			require.NoError(t, pool.revalidateFrames(ctx, pending, generation, pool.stateBlockHash))
			if !tc.revalidating {
				require.Empty(t, backend.calls)
				require.Contains(t, pool.byHash, string(slot.IDHash[:]))
				return
			}
			require.Equal(t, []common.Hash{slot.IDHash}, backend.calls)
			require.NotContains(t, pool.byHash, string(slot.IDHash[:]))
			require.Empty(t, pool.frameReservations)
		})
	}
}
