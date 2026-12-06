/*
 * Copyright contributors to Hyperledger Besu.
 *
 * Licensed under the Apache License, Version 2.0 (the "License"); you may not use this file except in compliance with
 * the License. You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software distributed under the License is distributed on
 * an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the License for the
 * specific language governing permissions and limitations under the License.
 *
 * SPDX-License-Identifier: Apache-2.0
 */
package org.hyperledger.besu.evm.precompile;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import org.hyperledger.besu.evm.account.Account;
import org.hyperledger.besu.evm.frame.MessageFrame;
import org.hyperledger.besu.evm.gascalculator.SpuriousDragonGasCalculator;
import org.hyperledger.besu.evm.worldstate.WorldUpdater;

import java.util.concurrent.atomic.AtomicLong;

import org.apache.tuweni.bytes.Bytes;
import org.junit.jupiter.api.Test;

class ECRECPrecompiledContractEip8151Test {

  // Valid ecRecover vector; recovers 0x0c65a9d9ffc02c7c99e36e32ce0f950c7804ceda.
  private static final String INPUT =
      "0x0049872459827432342344987245982743234234498724598274323423429943000000000000000000000000000000000000000000000000000000000000001be8359c341771db7f9ea3a662a1741d27775ce277961470028e054ed3285aab8e31f63eaac35c4e6178abbc2a1073040ac9bbb0b67f2bc89a2e9593ba9abe8c53";
  private static final Bytes EXPECTED = Bytes.fromHexString("0x0000000000000000000000000c65a9d9ffc02c7c99e36e32ce0f950c7804ceda");

  @Test
  void unrestrictedReturnsRecoveredAddress() {
    final ECRECPrecompiledContract precompile =
        new ECRECPrecompiledContract(new SpuriousDragonGasCalculator(), false);
    final PrecompiledContract.PrecompileContractResult res =
        precompile.computePrecompile(Bytes.fromHexString(INPUT), mockFrame(null));
    assertThat(res.output()).isEqualTo(EXPECTED);
  }

  @Test
  void restrictedReturnsAddressWhenNoAccountCode() {
    final ECRECPrecompiledContract precompile =
        new ECRECPrecompiledContract(new SpuriousDragonGasCalculator(), true);
    final PrecompiledContract.PrecompileContractResult res =
        precompile.computePrecompile(Bytes.fromHexString(INPUT), mockFrame(null));
    assertThat(res.output()).isEqualTo(EXPECTED);
  }

  @Test
  void restrictedReturnsEmptyWhenRecoveredAccountHasCode() {
    final ECRECPrecompiledContract precompile =
        new ECRECPrecompiledContract(new SpuriousDragonGasCalculator(), true);
    final Account account = mock(Account.class);
    when(account.hasCode()).thenReturn(true);
    when(account.getCode()).thenReturn(Bytes.fromHexString("0x6001600101"));
    final PrecompiledContract.PrecompileContractResult res =
        precompile.computePrecompile(Bytes.fromHexString(INPUT), mockFrame(account));
    assertThat(res.output()).isEqualTo(Bytes.EMPTY);
  }

  @Test
  void restrictedAllowsEip7702DelegationCode() {
    final ECRECPrecompiledContract precompile =
        new ECRECPrecompiledContract(new SpuriousDragonGasCalculator(), true);
    final Account account = mock(Account.class);
    when(account.hasCode()).thenReturn(true);
    when(account.getCode())
        .thenReturn(Bytes.fromHexString("0xef0100" + "00".repeat(19) + "ff"));
    final PrecompiledContract.PrecompileContractResult res =
        precompile.computePrecompile(Bytes.fromHexString(INPUT), mockFrame(account));
    assertThat(res.output()).isEqualTo(EXPECTED);
  }

  @Test
  void restrictedChargesColdCodeCheckCost() {
    final ECRECPrecompiledContract precompile =
        new ECRECPrecompiledContract(new SpuriousDragonGasCalculator(), true);
    final Account account = mock(Account.class);
    when(account.hasCode()).thenReturn(false);
    final AtomicLong gas = new AtomicLong(10_000L);
    final MessageFrame frame = mock(MessageFrame.class);
    final WorldUpdater updater = mock(WorldUpdater.class);
    when(frame.getWorldUpdater()).thenReturn(updater);
    when(frame.getRemainingGas()).thenAnswer(inv -> gas.get());
    when(frame.isAddressWarm(any())).thenReturn(false);
    when(frame.decrementRemainingGas(anyLong()))
        .thenAnswer(
            inv -> {
              gas.addAndGet(-inv.getArgument(0, Long.class));
              return gas.get();
            });
    when(updater.get(any())).thenReturn(account);

    final PrecompiledContract.PrecompileContractResult res =
        precompile.computePrecompile(Bytes.fromHexString(INPUT), frame);

    assertThat(res.output()).isEqualTo(EXPECTED);
    // Base ecrecover gas is not charged here; only the EIP-8038 code check: cold 3000 + warm 100.
    assertThat(gas.get()).isEqualTo(10_000L - 3_100L);
  }

  @Test
  void restrictedHaltsWhenCodeCheckGasInsufficient() {
    final ECRECPrecompiledContract precompile =
        new ECRECPrecompiledContract(new SpuriousDragonGasCalculator(), true);
    final MessageFrame frame = mock(MessageFrame.class);
    final WorldUpdater updater = mock(WorldUpdater.class);
    when(frame.getWorldUpdater()).thenReturn(updater);
    when(frame.getRemainingGas()).thenReturn(3_099L);
    when(frame.isAddressWarm(any())).thenReturn(false);
    when(updater.get(any())).thenReturn(null);

    final PrecompiledContract.PrecompileContractResult res =
        precompile.computePrecompile(Bytes.fromHexString(INPUT), frame);

    assertThat(res.haltReason()).contains(org.hyperledger.besu.evm.frame.ExceptionalHaltReason.INSUFFICIENT_GAS);
  }

  private MessageFrame mockFrame(final Account account) {
    final MessageFrame frame = mock(MessageFrame.class);
    final WorldUpdater updater = mock(WorldUpdater.class);
    when(frame.getWorldUpdater()).thenReturn(updater);
    when(frame.getRemainingGas()).thenReturn(1_000_000L);
    when(frame.isAddressWarm(any())).thenReturn(false);
    when(updater.get(any())).thenReturn(account);
    return frame;
  }
}
