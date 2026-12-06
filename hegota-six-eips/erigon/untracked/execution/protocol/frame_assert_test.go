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
	"github.com/erigontech/erigon/execution/protocol/mdgas"
	"github.com/erigontech/erigon/execution/protocol/params"
	"github.com/erigontech/erigon/execution/tracing"
	"github.com/erigontech/erigon/execution/types"
	"github.com/erigontech/erigon/execution/types/accounts"
)

// TestFrameTransactionAssertFailureRevertsExecutionBody pins EIP-7906: a failed
// ASSERT reverts the execution body while the transaction stays valid, and the
// remaining ASSERT frames are skipped with no gas used.
func TestFrameTransactionAssertFailureRevertsExecutionBody(t *testing.T) {
	t.Parallel()
	evm, tx := frameTestEnv(t)
	ibs := evm.IntraBlockState()
	require.NoError(t, ibs.SetCode(accounts.InternAddress(tx.SenderAddress), []byte{0x60, 0x03, 0x5f, 0x5f, 0xaa}, tracing.CodeChangeUnspecified))
	target := common.HexToAddress("0x2000")
	assertTarget := common.HexToAddress("0x3000")
	skipTarget := common.HexToAddress("0x4000")
	require.NoError(t, ibs.SetCode(accounts.InternAddress(target), []byte{0x60, 0x01, 0x60, 0x00, 0x55, 0x00}, tracing.CodeChangeUnspecified))
	// 0xfe is INVALID: the ASSERT frame halts exceptionally.
	require.NoError(t, ibs.SetCode(accounts.InternAddress(assertTarget), []byte{0xfe}, tracing.CodeChangeUnspecified))
	require.NoError(t, ibs.SetCode(accounts.InternAddress(skipTarget), []byte{0x00}, tracing.CodeChangeUnspecified))

	tx.Frames = []types.Frame{
		{Mode: types.FrameVerify, Flags: types.FrameApproveBoth, Limits: mdgas.MdGas{Execution: 1_000}},
		{Mode: types.FrameSender, Target: &target, Limits: mdgas.MdGas{Execution: 100_000, State: params.StateGasPerStorageSet}},
		{Mode: types.FrameAssert, Target: &assertTarget, Limits: mdgas.MdGas{Execution: 100_000}},
		{Mode: types.FrameAssert, Target: &skipTarget, Limits: mdgas.MdGas{Execution: 100_000}},
	}
	result, err := applyFrameTest(t, evm, tx)
	require.NoError(t, err, "an ASSERT failure must not invalidate the transaction")
	require.NoError(t, result.Err)
	require.Equal(t, types.ReceiptStatusSuccessful, result.FrameReceipts[1].Status)
	require.Equal(t, types.ReceiptStatusFailed, result.FrameReceipts[2].Status)
	require.Equal(t, types.ReceiptStatusSkipped, result.FrameReceipts[3].Status)
	require.Zero(t, result.FrameReceipts[3].GasUsed.Execution, "skipped ASSERT frames use no gas")

	value, err := ibs.GetState(accounts.InternAddress(target), accounts.InternKey(common.Hash{}))
	require.NoError(t, err)
	require.True(t, value.IsZero(), "the execution body must be reverted")
	require.Empty(t, result.FrameReceipts[1].Logs, "reverted body logs are discarded")
	require.Zero(t, result.FrameReceipts[1].GasUsed.State, "reverted body state gas is removed")
}

// TestFrameTransactionAssertSuccessKeepsExecutionBody checks that a passing
// ASSERT leaves the execution body committed and all frames executed.
func TestFrameTransactionAssertSuccessKeepsExecutionBody(t *testing.T) {
	t.Parallel()
	evm, tx := frameTestEnv(t)
	ibs := evm.IntraBlockState()
	require.NoError(t, ibs.SetCode(accounts.InternAddress(tx.SenderAddress), []byte{0x60, 0x03, 0x5f, 0x5f, 0xaa}, tracing.CodeChangeUnspecified))
	target := common.HexToAddress("0x2000")
	assertTarget := common.HexToAddress("0x3000")
	require.NoError(t, ibs.SetCode(accounts.InternAddress(target), []byte{0x60, 0x01, 0x60, 0x00, 0x55, 0x00}, tracing.CodeChangeUnspecified))
	require.NoError(t, ibs.SetCode(accounts.InternAddress(assertTarget), []byte{0x00}, tracing.CodeChangeUnspecified))

	tx.Frames = []types.Frame{
		{Mode: types.FrameVerify, Flags: types.FrameApproveBoth, Limits: mdgas.MdGas{Execution: 1_000}},
		{Mode: types.FrameSender, Target: &target, Limits: mdgas.MdGas{Execution: 100_000, State: params.StateGasPerStorageSet}},
		{Mode: types.FrameAssert, Target: &assertTarget, Limits: mdgas.MdGas{Execution: 100_000}},
	}
	result, err := applyFrameTest(t, evm, tx)
	require.NoError(t, err)
	require.NoError(t, result.Err)
	require.Equal(t, types.ReceiptStatusSuccessful, result.FrameReceipts[2].Status)
	value, err := ibs.GetState(accounts.InternAddress(target), accounts.InternKey(common.Hash{}))
	require.NoError(t, err)
	require.True(t, value.Eq(uint256.NewInt(1)))
}

// TestFrameTransactionAssertIsReadOnly checks that state writes made from an
// ASSERT frame halt the frame instead of taking effect.
func TestFrameTransactionAssertIsReadOnly(t *testing.T) {
	t.Parallel()
	evm, tx := frameTestEnv(t)
	ibs := evm.IntraBlockState()
	require.NoError(t, ibs.SetCode(accounts.InternAddress(tx.SenderAddress), []byte{0x60, 0x03, 0x5f, 0x5f, 0xaa}, tracing.CodeChangeUnspecified))
	assertTarget := common.HexToAddress("0x3000")
	// SSTORE(0, 1) inside the ASSERT frame is a static-context violation.
	require.NoError(t, ibs.SetCode(accounts.InternAddress(assertTarget), []byte{0x60, 0x01, 0x60, 0x00, 0x55, 0x00}, tracing.CodeChangeUnspecified))

	tx.Frames = []types.Frame{
		{Mode: types.FrameVerify, Flags: types.FrameApproveBoth, Limits: mdgas.MdGas{Execution: 1_000}},
		{Mode: types.FrameAssert, Target: &assertTarget, Limits: mdgas.MdGas{Execution: 100_000}},
	}
	result, err := applyFrameTest(t, evm, tx)
	require.NoError(t, err)
	require.NoError(t, result.Err)
	require.Equal(t, types.ReceiptStatusFailed, result.FrameReceipts[1].Status)
	value, err := ibs.GetState(accounts.InternAddress(assertTarget), accounts.InternKey(common.Hash{}))
	require.NoError(t, err)
	require.True(t, value.IsZero())
}
