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

var (
	eip8151Precompile = accounts.InternAddress(common.BytesToAddress([]byte{1}))
	eip8151Recovered  = common.HexToAddress("0xceaccac640adf55b2028469bd36ba501f28b699d")
	eip8151Input      = common.Hex2Bytes("38d18acb67d25c8bb9942764b62f18e17054f66a817bd4295423adf9ed98873e000000000000000000000000000000000000000000000000000000000000001b38d18acb67d25c8bb9942764b62f18e17054f66a817bd4295423adf9ed98873e789d1dd423d25f0772d2748d60f7e4b81bb14d086eba8e8e8efb6dcff8a4ae02")
)

func eip8151Config(bogota bool) *chain.Config {
	cfg := *chain.AllProtocolChanges
	cfg.AmsterdamTime = new(uint64)
	if bogota {
		cfg.BogotaTime = new(uint64)
	} else {
		cfg.BogotaTime = nil
	}
	return &cfg
}

func newEIP8151EVM(t *testing.T, cfg *chain.Config, setup func(*state.IntraBlockState)) *EVM {
	t.Helper()
	ibs := state.New(state.NewNoopReader())
	t.Cleanup(ibs.Close)
	if setup != nil {
		setup(ibs)
	}
	blockCtx := gasTraceBlockContext()
	blockCtx.Time = 1
	evm := NewEVM(blockCtx, evmtypes.TxContext{}, ibs, cfg, Config{})
	ibs.Prepare(evm.ChainRules(), accounts.ZeroAddress, accounts.ZeroAddress, accounts.ZeroAddress, ActivePrecompiles(evm.ChainRules()), nil)
	return evm
}

// TestRestrictedECRecoverCodeCheck pins the EIP-8151 account-code restriction:
// the recovered address is returned only when its raw code is empty or exactly
// an EIP-7702 delegation indicator.
func TestRestrictedECRecoverCodeCheck(t *testing.T) {
	t.Parallel()
	regularCode := []byte{byte(PUSH1), 1, byte(STOP)}
	delegation := types.AddressToDelegation(accounts.InternAddress(common.HexToAddress("0x1234")))

	for _, tc := range []struct {
		name    string
		code    []byte
		allowed bool
	}{
		{name: "absent account", code: nil, allowed: true},
		{name: "empty code", code: []byte{}, allowed: true},
		{name: "regular code", code: regularCode, allowed: false},
		{name: "delegation indicator", code: delegation, allowed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			evm := newEIP8151EVM(t, eip8151Config(true), func(ibs *state.IntraBlockState) {
				if tc.code != nil {
					require.NoError(t, ibs.SetCode(accounts.InternAddress(eip8151Recovered), tc.code, 0))
				}
			})
			pool := mdgas.MdGas{Execution: 100_000}
			out, remaining, err := evm.runRestrictedEcrecover(eip8151Input, pool, evm.Config().Tracer)
			require.NoError(t, err)
			if tc.allowed {
				require.Len(t, out, 32)
				require.Equal(t, eip8151Recovered, common.BytesToAddress(out[12:]))
			} else {
				require.Empty(t, out)
			}
			// 3000 base + COLD_ACCOUNT_ACCESS 3000 + WARM_ACCESS 100.
			require.Equal(t, uint64(6100), pool.Execution-remaining.Execution)
		})
	}
}

// TestRestrictedECRecoverWarmCost checks the warm-account form of the code-check
// cost, which depends on accessed_addresses taken before the read.
func TestRestrictedECRecoverWarmCost(t *testing.T) {
	t.Parallel()
	evm := newEIP8151EVM(t, eip8151Config(true), func(ibs *state.IntraBlockState) {
		require.NoError(t, ibs.SetCode(accounts.InternAddress(eip8151Recovered), []byte{byte(STOP)}, 0))
	})
	evm.intraBlockState.AddAddressToAccessList(accounts.InternAddress(eip8151Recovered))
	pool := mdgas.MdGas{Execution: 100_000}
	_, remaining, err := evm.runRestrictedEcrecover(eip8151Input, pool, evm.Config().Tracer)
	require.NoError(t, err)
	// 3000 base + WARM_ACCESS 100 + WARM_ACCESS 100.
	require.Equal(t, uint64(3200), pool.Execution-remaining.Execution)
}

// TestRestrictedECRecoverForkGating checks that the pre-Bogota ecRecover keeps
// its stateless behaviour: a recovered address with regular code is returned.
func TestRestrictedECRecoverForkGating(t *testing.T) {
	t.Parallel()
	evm := newEIP8151EVM(t, eip8151Config(false), func(ibs *state.IntraBlockState) {
		require.NoError(t, ibs.SetCode(accounts.InternAddress(eip8151Recovered), []byte{byte(STOP)}, 0))
	})
	pool := mdgas.MdGas{Execution: 100_000}
	out, gasRemaining, _, err := evm.Call(accounts.ZeroAddress, eip8151Precompile, eip8151Input, pool, uint256.Int{}, false)
	require.NoError(t, err)
	require.Len(t, out, 32)
	require.GreaterOrEqual(t, pool.Execution-gasRemaining.Execution, params.EcrecoverGas)

	out, _, _, err = evm.Call(accounts.ZeroAddress, eip8151Precompile, eip8151Input, mdgas.MdGas{Execution: params.EcrecoverGas}, uint256.Int{}, false)
	require.NoError(t, err, "pre-Bogota ecRecover must still run on its 3000-gas budget")
	require.Len(t, out, 32)
}

// TestRestrictedECRecoverOutOfGas checks that the code-check cost is charged
// after recovery: a 3000-gas call that recovers successfully now halts.
func TestRestrictedECRecoverOutOfGas(t *testing.T) {
	t.Parallel()
	evm := newEIP8151EVM(t, eip8151Config(true), nil)
	_, _, _, err := evm.Call(accounts.ZeroAddress, eip8151Precompile, eip8151Input, mdgas.MdGas{Execution: params.EcrecoverGas}, uint256.Int{}, false)
	require.ErrorIs(t, err, ErrOutOfGas)
}
