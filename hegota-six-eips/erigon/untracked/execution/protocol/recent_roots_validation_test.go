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

package protocol

import (
	"testing"

	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"

	"github.com/erigontech/erigon/common"
	"github.com/erigontech/erigon/execution/chain"
	"github.com/erigontech/erigon/execution/protocol/mdgas"
	"github.com/erigontech/erigon/execution/state"
	"github.com/erigontech/erigon/execution/tracing"
	"github.com/erigontech/erigon/execution/types"
	"github.com/erigontech/erigon/execution/types/accounts"
)

const recentRootTestSlot = 1_000

func recentRootTestTuple(sourceID common.Hash, slot uint64, root common.Hash) []byte {
	data := make([]byte, types.RecentRootTupleBytes)
	copy(data[:32], sourceID[:])
	data[32], data[33], data[34], data[35] = byte(slot>>56), byte(slot>>48), byte(slot>>40), byte(slot>>32)
	data[36], data[37], data[38], data[39] = byte(slot>>24), byte(slot>>16), byte(slot>>8), byte(slot)
	copy(data[40:], root[:])
	return data
}

func recentRootTestFrame(data []byte) types.Frame {
	return types.Frame{
		Mode:   types.FrameVerify,
		Target: &types.RecentRootAddress,
		Data:   data,
		Limits: mdgas.MdGas{Execution: 30_000},
	}
}

func recentRootTestApproval() types.Frame {
	return types.Frame{Mode: types.FrameVerify, Flags: types.FrameApproveBoth, Limits: mdgas.MdGas{Execution: 1_000}}
}

// The canonical prefix places an optional recent root verifier frame directly
// after the optional expiry verifier frame.
func TestFrameValidationRecentRootPrefix(t *testing.T) {
	tuple := recentRootTestTuple(common.Hash{1}, recentRootTestSlot-1, common.Hash{2})
	expiry := types.Frame{Mode: types.FrameVerify, Target: &types.FrameExpiryVerifier, Data: make([]byte, 8), Limits: mdgas.MdGas{Execution: 5_000}}
	deploy := types.Frame{Mode: types.FrameDefault, Limits: mdgas.MdGas{Execution: 1_000}}
	for name, tc := range map[string]struct {
		frames []types.Frame
		valid  bool
	}{
		"verify only":       {frames: []types.Frame{recentRootTestFrame(tuple), recentRootTestApproval()}, valid: true},
		"expiry then roots": {frames: []types.Frame{expiry, recentRootTestFrame(tuple), recentRootTestApproval()}, valid: true},
		"deploy then roots": {frames: []types.Frame{recentRootTestFrame(tuple), deploy, recentRootTestApproval()}, valid: true},
		"all three":         {frames: []types.Frame{expiry, recentRootTestFrame(tuple), deploy, recentRootTestApproval()}, valid: true},
		"roots after approval": {
			frames: []types.Frame{recentRootTestApproval(), recentRootTestFrame(tuple)},
		},
		"roots without approval": {
			frames: []types.Frame{recentRootTestFrame(tuple)},
		},
		"roots after deploy": {
			frames: []types.Frame{expiry, deploy, recentRootTestFrame(tuple), recentRootTestApproval()},
		},
		"two root frames": {
			frames: []types.Frame{recentRootTestFrame(tuple), recentRootTestFrame(tuple), recentRootTestApproval()},
		},
	} {
		t.Run(name, func(t *testing.T) {
			tx := &types.FrameTransaction{SenderAddress: common.HexToAddress("0x1000"), Frames: tc.frames}
			err := ValidateFrameTransactionPrefix(tx)
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, errFramePrefix)
			}
		})
	}
}

// Public mempool validation rejects the frame unless the canonical contract is
// deployed at RECENT_ROOT_ADDRESS.
func TestFrameValidationRecentRootContractCode(t *testing.T) {
	tuple := recentRootTestTuple(common.Hash{1}, recentRootTestSlot-1, common.Hash{2})
	for name, tc := range map[string]struct {
		code []byte
		err  string
	}{
		"missing":   {err: "recent root verifier"},
		"different": {code: []byte{byte(0x00)}, err: "recent root verifier"},
		"canonical": {code: types.RecentRootCode},
	} {
		t.Run(name, func(t *testing.T) {
			evm, tx := frameTestEnv(t)
			evm.Context.SlotNumber = recentRootTestSlot
			ibs := evm.IntraBlockState()
			require.NoError(t, ibs.SetCode(accounts.InternAddress(types.RecentRootAddress), tc.code, tracing.CodeChangeUnspecified))
			require.NoError(t, ibs.SetCode(accounts.InternAddress(tx.SenderAddress), []byte{0x60, 3, 0x5f, 0x5f, 0xaa}, tracing.CodeChangeUnspecified))
			tx.Frames = []types.Frame{recentRootTestFrame(tuple), recentRootTestApproval()}
			_, err := ValidateFrameTransaction(evm, tx)
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}
			// Canonical code without the referenced entry reverts inside the contract.
			require.ErrorContains(t, err, "revert")
		})
	}
}

// References must target slots strictly before current_slot.
func TestFrameValidationRecentRootSlot(t *testing.T) {
	evm, tx := frameTestEnv(t)
	evm.Context.SlotNumber = recentRootTestSlot
	ibs := evm.IntraBlockState()
	require.NoError(t, ibs.SetCode(accounts.InternAddress(types.RecentRootAddress), types.RecentRootCode, tracing.CodeChangeUnspecified))
	require.NoError(t, ibs.SetCode(accounts.InternAddress(tx.SenderAddress), []byte{0x60, 3, 0x5f, 0x5f, 0xaa}, tracing.CodeChangeUnspecified))
	for name, tc := range map[string]struct {
		slot uint64
		err  string
	}{
		"previous slot":  {slot: recentRootTestSlot - 1},
		"current slot":   {slot: recentRootTestSlot, err: "current_slot"},
		"following slot": {slot: recentRootTestSlot + 1, err: "current_slot"},
	} {
		t.Run(name, func(t *testing.T) {
			tuple := recentRootTestTuple(common.Hash{1}, tc.slot, common.Hash{2})
			tx.Frames = []types.Frame{recentRootTestFrame(tuple), recentRootTestApproval()}
			_, err := ValidateFrameTransaction(evm, tx)
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}
			require.ErrorContains(t, err, "revert", "missing entry reaches contract execution")
		})
	}
}

// The deployment constants must install the canonical code at the canonical address.
func TestRecentRootDeployment(t *testing.T) {
	cfg := chain.AllProtocolChanges.Copy()
	cfg.BogotaTime = common.NewUint64(0)
	ibs := state.New(state.NewNoopReader())
	defer ibs.Close()
	evm := newTestEVM(ibs, cfg, 30_000_000)
	_, created, _, _, err := evm.Create(accounts.InternAddress(types.RecentRootDeployer), types.RecentRootInitCode, mdgas.MdGas{Execution: 1_293_600}, uint256.Int{}, nil, false)
	require.NoError(t, err)
	require.Equal(t, types.RecentRootAddress, created.Value())
	codeHash, err := ibs.GetCodeHash(created)
	require.NoError(t, err)
	require.Equal(t, accounts.InternCodeHash(types.RecentRootCodeHash), codeHash)
}

// The verifier frame may read SLOTNUM and only its own derived storage keys.
func TestFrameValidationRecentRootPermissions(t *testing.T) {
	sourceID := types.RecentRootSourceID(common.HexToAddress("0x2000"), common.Hash{3})
	root := common.Hash{4}
	slot := uint64(recentRootTestSlot - 1)
	evm, tx := frameTestEnv(t)
	evm.Context.SlotNumber = recentRootTestSlot
	ibs := evm.IntraBlockState()
	require.NoError(t, ibs.SetCode(accounts.InternAddress(types.RecentRootAddress), types.RecentRootCode, tracing.CodeChangeUnspecified))
	require.NoError(t, ibs.SetCode(accounts.InternAddress(tx.SenderAddress), []byte{0x60, 3, 0x5f, 0x5f, 0xaa}, tracing.CodeChangeUnspecified))
	key := types.RecentRootStorageKey(sourceID, slot%types.RecentRootLength)
	entry := types.RecentRootEntryHash(sourceID, slot, root)
	require.NoError(t, ibs.SetState(accounts.InternAddress(types.RecentRootAddress), accounts.InternKey(key), *uint256.NewInt(0).SetBytes(entry[:])))

	tx.Frames = []types.Frame{
		recentRootTestFrame(recentRootTestTuple(sourceID, slot, root)),
		recentRootTestApproval(),
	}
	result, err := ValidateFrameTransaction(evm, tx)
	require.NoError(t, err)
	require.Equal(t, tx.SenderAddress, result.Payer)
	require.Contains(t, result.Dependencies, types.RecentRootAddress)
}
