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

package vm

import (
	"errors"
	"fmt"

	"github.com/holiman/uint256"

	"github.com/erigontech/erigon/execution/state"
	"github.com/erigontech/erigon/execution/types"
)

// EIP-7906 @ 9099f412d2 transaction assertion opcodes.

var (
	// ErrAssertFrame is an exceptional halt: TXTRACE and EVENTDATACOPY are
	// valid only while executing inside an ASSERT mode frame.
	ErrAssertFrame = errors.New("opcode requires an ASSERT frame")
	// ErrTxTraceParameter is an exceptional halt: an undefined param, a
	// reserved-nonzero input, an out-of-range index, or a missing topic.
	ErrTxTraceParameter = errors.New("invalid transaction trace parameter")
)

// TXTRACE selector params (EIP-7906 @ 9099f412d2, "Transaction Trace Opcode").
const (
	txTraceBalancesChanged = 0x00
	txTraceSlotsChanged    = 0x01
	txTraceCodesChanged    = 0x02
	txTraceNoncesChanged   = 0x03
	txTraceBalanceAddress  = 0x04
	txTraceBalanceBefore   = 0x05
	txTraceBalanceAfter    = 0x06
	txTraceSlotAddress     = 0x07
	txTraceSlotBefore      = 0x08
	txTraceSlotAfter       = 0x09
	txTraceSlotKey         = 0x0A
	txTraceCodeAddress     = 0x0B
	txTraceCodeBefore      = 0x0C
	txTraceCodeAfter       = 0x0D
	txTraceNonceAddress    = 0x0E
	txTraceNonceBefore     = 0x0F
	txTraceNonceAfter      = 0x10
	txTraceEventsCount     = 0x11
	txTraceEventAddress    = 0x12
	txTraceEventTopicCount = 0x13
	txTraceEventTopic0     = 0x14
	txTraceEventTopic3     = 0x17
	txTraceEventDataLen    = 0x18
	txTraceGasPreCharge    = 0x19
	txTraceGasPayer        = 0x1A
)

// assertFrameDiff returns the transaction diff for the currently executing
// frame, or the exceptional-halt error when not inside an ASSERT frame.
func assertFrameDiff(evm *EVM) (*state.TxDiff, error) {
	ctx := evm.FrameContext
	if ctx == nil {
		return nil, ErrFrameContext
	}
	if ctx.Transaction.Frames[ctx.Index].Mode != types.FrameAssert {
		return nil, ErrAssertFrame
	}
	diff, err := ctx.TxDiff()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, err)
	}
	return diff, nil
}

// txTraceIndex validates an in2 table index as a full 256-bit value.
func txTraceIndex(in2 *uint256.Int, count int) (uint64, error) {
	if !in2.IsUint64() {
		return 0, ErrTxTraceParameter
	}
	index := in2.Uint64()
	if index >= uint64(count) {
		return 0, ErrTxTraceParameter
	}
	return index, nil
}

func opTxTrace(pc uint64, evm *EVM, call *CallContext) (uint64, []byte, error) {
	diff, err := assertFrameDiff(evm)
	if err != nil {
		return pc, nil, err
	}
	// TXTRACE takes param from the top of the stack; the result replaces in2.
	param, in2 := call.Stack.pop1Peek1()
	if !param.IsUint64() || param.Uint64() > txTraceGasPayer {
		return pc, nil, ErrTxTraceParameter
	}
	p := param.Uint64()
	// Params without a table index reserve in2 == 0.
	switch p {
	case txTraceBalancesChanged, txTraceSlotsChanged, txTraceCodesChanged, txTraceNoncesChanged,
		txTraceEventsCount, txTraceGasPreCharge, txTraceGasPayer:
		if !in2.IsZero() {
			return pc, nil, ErrTxTraceParameter
		}
	}
	switch p {
	case txTraceBalancesChanged:
		in2.SetUint64(uint64(len(diff.Balances)))
	case txTraceSlotsChanged:
		in2.SetUint64(uint64(len(diff.Slots)))
	case txTraceCodesChanged:
		in2.SetUint64(uint64(len(diff.Codes)))
	case txTraceNoncesChanged:
		in2.SetUint64(uint64(len(diff.Nonces)))
	case txTraceEventsCount:
		in2.SetUint64(uint64(len(diff.Events)))
	case txTraceGasPreCharge:
		in2.Set(&evm.FrameContext.MaxCost)
	case txTraceGasPayer:
		payer := evm.FrameContext.Payer.Value()
		in2.SetBytes(payer[:])
	case txTraceBalanceAddress, txTraceBalanceBefore, txTraceBalanceAfter:
		index, err := txTraceIndex(in2, len(diff.Balances))
		if err != nil {
			return pc, nil, err
		}
		entry := &diff.Balances[index]
		switch p {
		case txTraceBalanceAddress:
			in2.SetBytes(entry.Address[:])
		case txTraceBalanceBefore:
			in2.Set(&entry.Before)
		default:
			in2.Set(&entry.After)
		}
	case txTraceSlotAddress, txTraceSlotBefore, txTraceSlotAfter, txTraceSlotKey:
		index, err := txTraceIndex(in2, len(diff.Slots))
		if err != nil {
			return pc, nil, err
		}
		entry := &diff.Slots[index]
		switch p {
		case txTraceSlotAddress:
			in2.SetBytes(entry.Address[:])
		case txTraceSlotBefore:
			in2.Set(&entry.Before)
		case txTraceSlotAfter:
			in2.Set(&entry.After)
		default:
			in2.SetBytes(entry.Key[:])
		}
	case txTraceCodeAddress, txTraceCodeBefore, txTraceCodeAfter:
		index, err := txTraceIndex(in2, len(diff.Codes))
		if err != nil {
			return pc, nil, err
		}
		entry := &diff.Codes[index]
		switch p {
		case txTraceCodeAddress:
			in2.SetBytes(entry.Address[:])
		case txTraceCodeBefore:
			in2.SetBytes(entry.Before[:])
		default:
			in2.SetBytes(entry.After[:])
		}
	case txTraceNonceAddress, txTraceNonceBefore, txTraceNonceAfter:
		index, err := txTraceIndex(in2, len(diff.Nonces))
		if err != nil {
			return pc, nil, err
		}
		entry := &diff.Nonces[index]
		switch p {
		case txTraceNonceAddress:
			in2.SetBytes(entry.Address[:])
		case txTraceNonceBefore:
			in2.SetUint64(entry.Before)
		default:
			in2.SetUint64(entry.After)
		}
	default:
		// Event fields: address, topic count, topics, data length.
		index, err := txTraceIndex(in2, len(diff.Events))
		if err != nil {
			return pc, nil, err
		}
		event := diff.Events[index]
		switch p {
		case txTraceEventAddress:
			in2.SetBytes(event.Address[:])
		case txTraceEventTopicCount:
			in2.SetUint64(uint64(len(event.Topics)))
		case txTraceEventDataLen:
			in2.SetUint64(uint64(len(event.Data)))
		default:
			// txTraceEventTopic0..txTraceEventTopic3
			topic := p - txTraceEventTopic0
			if int(topic) >= len(event.Topics) {
				return pc, nil, ErrTxTraceParameter
			}
			in2.SetBytes(event.Topics[topic][:])
		}
	}
	return pc, nil, nil
}

func opEventDataCopy(pc uint64, evm *EVM, call *CallContext) (uint64, []byte, error) {
	diff, err := assertFrameDiff(evm)
	if err != nil {
		return pc, nil, err
	}
	// Stack: event_index, memOffset, dataOffset, length.
	eventIndex := call.Stack.pop()
	memOffset, dataOffset, length := call.Stack.pop3()
	if !eventIndex.IsUint64() || eventIndex.Uint64() >= uint64(len(diff.Events)) {
		return pc, nil, ErrTxTraceParameter
	}
	data := diff.Events[eventIndex.Uint64()].Data
	// dataOffset + length must not exceed the data length, evaluated without
	// 256-bit wraparound; the check also applies when length is zero.
	dataLen := uint64(len(data))
	offset64, offsetOverflow := dataOffset.Uint64WithOverflow()
	length64, lengthOverflow := length.Uint64WithOverflow()
	if offsetOverflow || lengthOverflow || offset64 > dataLen || length64 > dataLen-offset64 {
		return pc, nil, ErrTxTraceParameter
	}
	if length64 != 0 {
		// The interpreter expanded memory to memOffset + length already.
		call.Memory.SetFromData(memOffset.Uint64(), length64, offset64, data)
	}
	return pc, nil, nil
}
