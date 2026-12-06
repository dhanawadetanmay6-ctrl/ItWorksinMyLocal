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

	"github.com/erigontech/erigon/common"
	"github.com/erigontech/erigon/execution/protocol/params"
	"github.com/erigontech/erigon/execution/tracing"
	"github.com/erigontech/erigon/execution/types/accounts"
)

// ErrSetCodeFromSystemContract halts SETCODEFROM when the protocol invoked the
// current frame from SYSTEM_ADDRESS.
var ErrSetCodeFromSystemContract = errors.New("SETCODEFROM in a system contract")

func enable8298(jt *JumpTable) {
	jt[SETCODEFROM] = operation{execute: opSetCodeFrom, numPop: 1, numPush: 1}
}

// useExecutionGas charges amount from the frame's execution gas.
func (call *CallContext) useExecutionGas(amount uint64) bool {
	if call.gas < amount {
		return false
	}
	call.gas -= amount
	return true
}

// opSetCodeFrom implements EIP-8298 SETCODEFROM: it sets the current account's
// code hash to the code hash of an existing source account without depositing
// code. Gas is charged in the staged order the EIP prescribes, so the handler
// charges it directly: the static-context and system-contract halts happen
// before the source is accessed, and the source, current-account and write
// charges follow in sequence.
func opSetCodeFrom(pc uint64, evm *EVM, call *CallContext) (uint64, []byte, error) {
	if evm.readOnly {
		return pc, nil, ErrWriteProtection
	}
	if call.Contract.Caller() == params.SystemAddress {
		return pc, nil, ErrSetCodeFromSystemContract
	}
	ibs := evm.intraBlockState
	source := accounts.InternAddress(common.Address(call.Stack.peek().Bytes20()))

	cold := !ibs.AddressInAccessList(source)
	sourceAccess := params.WarmStorageReadCostEIP2929
	if cold {
		sourceAccess = coldAccountAccessCost(evm.chainRules)
	}
	if !call.useExecutionGas(sourceAccess + params.WarmStorageReadCostEIP2929) {
		return pc, nil, ErrOutOfGas
	}
	// The source is warmed once its gas is charged, whether or not it is valid.
	if cold {
		ibs.AddAddressToAccessList(source)
	}
	ibs.MarkAddressAccess(source, false)

	valid := false
	var sourceHash accounts.CodeHash
	exists, err := ibs.Exist(source)
	if err != nil {
		return pc, nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, err)
	}
	created, err := ibs.CreatedInTx(source)
	if err != nil {
		return pc, nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, err)
	}
	if exists && !created {
		sourceHash, err = ibs.GetCodeHash(source)
		if err != nil {
			return pc, nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, err)
		}
		if !sourceHash.IsEmpty() {
			// The source's own code is inspected; an EIP-7702 delegation is
			// never resolved, so its target is not accessed or warmed.
			code, codeErr := ibs.GetCode(source)
			if codeErr != nil {
				return pc, nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, codeErr)
			}
			valid = len(code) > 0 && code[0] != 0xEF
		}
	}
	if !valid {
		call.Stack.peek().Clear()
		return pc, nil, nil
	}

	if !call.useExecutionGas(params.WarmStorageReadCostEIP2929) {
		return pc, nil, ErrOutOfGas
	}
	self := call.Address()
	selfHash, err := ibs.GetCodeHash(self)
	if err != nil {
		return pc, nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, err)
	}
	if selfHash == sourceHash {
		call.Stack.peek().SetOne()
		return pc, nil, nil
	}
	if !call.useExecutionGas(params.AccountWriteCostEIP8038) {
		return pc, nil, ErrOutOfGas
	}
	code, err := ibs.GetCode(source)
	if err != nil {
		return pc, nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, err)
	}
	if err := ibs.SetCode(self, code, tracing.CodeChangeContractCreation); err != nil {
		return pc, nil, fmt.Errorf("%w: %w", ErrIntraBlockStateFailed, err)
	}
	call.Stack.peek().SetOne()
	return pc, nil, nil
}
