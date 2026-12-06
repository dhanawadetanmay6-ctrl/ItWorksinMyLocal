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
	"testing"

	"github.com/holiman/uint256"
	"github.com/stretchr/testify/require"

	"github.com/erigontech/erigon/common"
	"github.com/erigontech/erigon/execution/chain"
	"github.com/erigontech/erigon/execution/protocol/mdgas"
	"github.com/erigontech/erigon/execution/protocol/params"
	"github.com/erigontech/erigon/execution/state"
	"github.com/erigontech/erigon/execution/types"
	"github.com/erigontech/erigon/execution/types/accounts"
	"github.com/erigontech/erigon/execution/vm/evmtypes"
)

func eip8298Config(bogota bool) *chain.Config {
	cfg := *chain.AllProtocolChanges
	cfg.AmsterdamTime = new(uint64)
	if bogota {
		cfg.BogotaTime = new(uint64)
	} else {
		cfg.BogotaTime = nil
	}
	return &cfg
}

// setCodeFromCall builds PUSH20 source; SETCODEFROM; PUSH1 0; SSTORE; STOP so
// the success flag lands in storage slot 0 of the executing account.
func setCodeFromCall(source accounts.Address) []byte {
	sourceValue := source.Value()
	code := []byte{byte(PUSH20)}
	code = append(code, sourceValue[:]...)
	return append(code, byte(SETCODEFROM), byte(PUSH1), 0, byte(SSTORE), byte(STOP))
}

// runSetCodeFrom executes the caller code against a prepared state and returns
// the post-state code hash of the executing account plus the success flag.
func runSetCodeFrom(t *testing.T, cfg *chain.Config, source, self accounts.Address, fixtures func(*state.IntraBlockState)) (accounts.CodeHash, uint256.Int) {
	t.Helper()
	ibs := state.New(state.NewNoopReader())
	t.Cleanup(ibs.Close)
	if fixtures != nil {
		fixtures(ibs)
	}
	require.NoError(t, ibs.SetCode(self, setCodeFromCall(source), 0))
	require.NoError(t, ibs.SetBalance(accounts.ZeroAddress, *uint256.NewInt(1), 0))

	blockCtx := gasTraceBlockContext()
	blockCtx.Time = 1
	evm := NewEVM(blockCtx, evmtypes.TxContext{}, ibs, cfg, Config{})
	ibs.Prepare(evm.ChainRules(), accounts.ZeroAddress, accounts.ZeroAddress, self, ActivePrecompiles(evm.ChainRules()), nil)

	_, _, _, err := evm.Call(accounts.ZeroAddress, self, nil, mdgas.MdGas{Execution: 200_000}, uint256.Int{}, false)
	require.NoError(t, err)

	hash, err := ibs.GetCodeHash(self)
	require.NoError(t, err)
	flag, err := ibs.GetState(self, accounts.InternKey(common.Hash{}))
	require.NoError(t, err)
	return hash, flag
}

// TestSetCodeFromValidSource checks that a deployed, non-EF source is adopted
// without depositing code and that the instruction reports success.
func TestSetCodeFromValidSource(t *testing.T) {
	t.Parallel()
	source := accounts.InternAddress(common.HexToAddress("0x5000"))
	self := accounts.InternAddress(common.HexToAddress("0x6000"))
	sourceCode := []byte{byte(PUSH1), 1, byte(STOP)}

	hash, flag := runSetCodeFrom(t, eip8298Config(true), source, self, func(ibs *state.IntraBlockState) {
		require.NoError(t, ibs.SetCode(source, sourceCode, 0))
	})
	require.True(t, flag.Eq(uint256.NewInt(1)))
	require.Equal(t, accounts.NewCode(sourceCode).Hash, hash)
}

// TestSetCodeFromInvalidSources checks the validity rules: absent, empty-code,
// EF-prefixed, delegation-indicator and same-transaction-created sources are
// all rejected with success = 0 and no code change.
func TestSetCodeFromInvalidSources(t *testing.T) {
	t.Parallel()
	self := accounts.InternAddress(common.HexToAddress("0x6000"))
	delegate := accounts.InternAddress(common.HexToAddress("0x1234"))

	for _, tc := range []struct {
		name    string
		fixture func(*state.IntraBlockState, accounts.Address)
	}{
		{name: "absent source", fixture: func(*state.IntraBlockState, accounts.Address) {}},
		{name: "empty code", fixture: func(ibs *state.IntraBlockState, src accounts.Address) {
			require.NoError(t, ibs.SetCode(src, []byte{}, 0))
		}},
		{name: "EF-prefixed code", fixture: func(ibs *state.IntraBlockState, src accounts.Address) {
			require.NoError(t, ibs.SetCode(src, []byte{0xEF, 0x01, 0x00, 0x01}, 0))
		}},
		{name: "delegation indicator", fixture: func(ibs *state.IntraBlockState, src accounts.Address) {
			require.NoError(t, ibs.SetCode(src, types.AddressToDelegation(delegate), 0))
		}},
		{name: "created in transaction", fixture: func(ibs *state.IntraBlockState, src accounts.Address) {
			require.NoError(t, ibs.CreateAccount(src, true))
			require.NoError(t, ibs.SetCode(src, []byte{byte(STOP)}, 0))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source := accounts.InternAddress(common.HexToAddress("0x5001"))
			hash, flag := runSetCodeFrom(t, eip8298Config(true), source, self, func(ibs *state.IntraBlockState) {
				tc.fixture(ibs, source)
			})
			require.True(t, flag.IsZero(), "invalid source must report failure")
			require.Equal(t, accounts.NewCode(setCodeFromCall(source)).Hash, hash, "invalid source must leave the code hash unchanged")
		})
	}
}

// TestSetCodeFromPreForkUndefined checks that 0xA7 is still the undefined
// opcode in the Amsterdam instruction set and registered only under Bogota.
func TestSetCodeFromPreForkUndefined(t *testing.T) {
	t.Parallel()
	amd := newAmsterdamInstructionSet()
	require.Zero(t, amd[SETCODEFROM].numPop, "0xA7 must be undefined before Bogota")
	_, _, err := amd[SETCODEFROM].execute(0, nil, &CallContext{Contract: Contract{Code: []byte{byte(SETCODEFROM)}}})
	require.ErrorIs(t, err, &ErrInvalidOpCode{opcode: SETCODEFROM})
	bogota := newBogotaInstructionSet()
	require.Equal(t, 1, bogota[SETCODEFROM].numPop, "SETCODEFROM must be registered under Bogota")
}

// setCodeFromHandlerGas invokes the SETCODEFROM handler once and returns the
// execution gas it charged.
func setCodeFromHandlerGas(t *testing.T, source, self accounts.Address, setup func(*state.IntraBlockState), warmSource bool) uint64 {
	t.Helper()
	ibs := state.New(state.NewNoopReader())
	t.Cleanup(ibs.Close)
	if setup != nil {
		setup(ibs)
	}
	require.NoError(t, ibs.SetCode(self, []byte{byte(STOP)}, 0))
	require.NoError(t, ibs.SetBalance(accounts.ZeroAddress, *uint256.NewInt(1), 0))

	blockCtx := gasTraceBlockContext()
	blockCtx.Time = 1
	evm := NewEVM(blockCtx, evmtypes.TxContext{}, ibs, eip8298Config(true), Config{})
	ibs.Prepare(evm.ChainRules(), accounts.ZeroAddress, accounts.ZeroAddress, self, ActivePrecompiles(evm.ChainRules()), nil)
	if warmSource {
		ibs.AddAddressToAccessList(source)
	}

	call := &CallContext{gas: 100_000}
	call.Contract.addr = self
	sourceValue := source.Value()
	call.Stack.push(*new(uint256.Int).SetBytes(sourceValue[:]))
	before := call.gas
	_, _, err := opSetCodeFrom(0, evm, call)
	require.NoError(t, err)
	require.True(t, call.Stack.peek().Eq(uint256.NewInt(1)), "valid source must report success")
	return before - call.gas
}

// TestSetCodeFromGasCold checks the staged charges: a cold source that is
// adopted costs SOURCE_ACCOUNT_ACCESS + WARM_ACCESS + WARM_ACCESS +
// ACCOUNT_WRITE.
func TestSetCodeFromGasCold(t *testing.T) {
	t.Parallel()
	source := accounts.InternAddress(common.HexToAddress("0x5002"))
	self := accounts.InternAddress(common.HexToAddress("0x6002"))

	used := setCodeFromHandlerGas(t, source, self, func(ibs *state.IntraBlockState) {
		require.NoError(t, ibs.SetCode(source, []byte{byte(PUSH1), 1, byte(STOP)}, 0))
	}, false)
	want := params.ColdAccountAccessCostEIP8038 + 2*params.WarmStorageReadCostEIP2929 + params.AccountWriteCostEIP8038
	require.Equal(t, want, used)
}

// TestSetCodeFromGasWarm checks the warm-source charge.
func TestSetCodeFromGasWarm(t *testing.T) {
	t.Parallel()
	source := accounts.InternAddress(common.HexToAddress("0x5003"))
	self := accounts.InternAddress(common.HexToAddress("0x6003"))

	used := setCodeFromHandlerGas(t, source, self, func(ibs *state.IntraBlockState) {
		require.NoError(t, ibs.SetCode(source, []byte{byte(PUSH1), 1, byte(STOP)}, 0))
	}, true)
	// WARM source access + code-query fee, the current-account access fee, and
	// the write charge: 9300 under the EIP-8038 parameters.
	want := 3*params.WarmStorageReadCostEIP2929 + params.AccountWriteCostEIP8038
	require.Equal(t, want, used)
}

// TestSetCodeFromGasSameCodeHash checks that a valid source whose code hash
// already matches pays the current-account access fee but no write charge.
func TestSetCodeFromGasSameCodeHash(t *testing.T) {
	t.Parallel()
	source := accounts.InternAddress(common.HexToAddress("0x5004"))
	self := accounts.InternAddress(common.HexToAddress("0x6004"))

	used := setCodeFromHandlerGas(t, source, self, func(ibs *state.IntraBlockState) {
		require.NoError(t, ibs.SetCode(source, []byte{byte(STOP)}, 0))
		require.NoError(t, ibs.SetCode(self, []byte{byte(STOP)}, 0))
	}, false)
	// PUSH-free: source access (cold + warm) and the current-account access fee
	// only; the write charge is skipped because the hashes already match.
	want := params.ColdAccountAccessCostEIP8038 + 2*params.WarmStorageReadCostEIP2929
	require.Equal(t, want, used)
}
