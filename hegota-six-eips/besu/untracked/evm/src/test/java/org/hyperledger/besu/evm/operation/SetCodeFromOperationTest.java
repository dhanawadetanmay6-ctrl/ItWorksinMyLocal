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
package org.hyperledger.besu.evm.operation;

import static org.assertj.core.api.Assertions.assertThat;

import org.hyperledger.besu.datatypes.Address;
import org.hyperledger.besu.evm.account.MutableAccount;
import org.hyperledger.besu.evm.frame.ExceptionalHaltReason;
import org.hyperledger.besu.evm.frame.MessageFrame;
import org.hyperledger.besu.evm.gascalculator.AmsterdamGasCalculator;
import org.hyperledger.besu.evm.internal.Words;
import org.hyperledger.besu.evm.operation.Operation.OperationResult;
import org.hyperledger.besu.evm.testutils.TestMessageFrameBuilder;
import org.hyperledger.besu.evm.toy.ToyWorld;
import org.hyperledger.besu.evm.worldstate.WorldUpdater;

import org.apache.tuweni.bytes.Bytes;
import org.apache.tuweni.units.bigints.UInt256;
import org.junit.jupiter.api.Test;

class SetCodeFromOperationTest {

  private static final Address CURRENT = Address.fromHexString("0x1000000000000000000000000000000000000001");
  private static final Address SOURCE = Address.fromHexString("0x2000000000000000000000000000000000000002");

  private final ToyWorld toyWorld = new ToyWorld();
  private final WorldUpdater world = toyWorld.updater();
  private final SetCodeFromOperation operation = new SetCodeFromOperation(new AmsterdamGasCalculator());

  @Test
  void adoptsSourceCodeAndPushesOne() {
    world.getOrCreate(CURRENT);
    world.getOrCreate(SOURCE).setCode(Bytes.fromHexString("0x600160020150"));
    final MessageFrame frame = frame(SOURCE, false);
    final OperationResult result = operation.execute(frame, null);

    assertThat(result.getHaltReason()).isNull();
    assertThat(UInt256.fromBytes(frame.getStackItem(0))).isEqualTo(UInt256.ONE);
    assertThat(world.get(CURRENT).getCode()).isEqualTo(Bytes.fromHexString("0x600160020150"));
    // Cold source: (3000 cold + 100 warm) + 100 current warm + 8000 account write.
    assertThat(result.getGasCost()).isEqualTo(3_000L + 100L + 100L + 8_000L);
  }

  @Test
  void warmSourceChargesWarmSourceGas() {
    world.getOrCreate(CURRENT);
    world.getOrCreate(SOURCE).setCode(Bytes.fromHexString("0x600160020150"));
    final MessageFrame frame = frame(SOURCE, false);
    frame.warmUpAddress(SOURCE);
    final OperationResult result = operation.execute(frame, null);

    assertThat(result.getHaltReason()).isNull();
    assertThat(result.getGasCost()).isEqualTo(200L + 100L + 8_000L);
  }

  @Test
  void systemCallerHalts() {
    world.getOrCreate(SOURCE).setCode(Bytes.fromHexString("0x600160020150"));
    final MessageFrame frame =
        new TestMessageFrameBuilder()
            .worldUpdater(world)
            .address(CURRENT)
            .contract(CURRENT)
            .sender(Address.fromHexString("0xfffffffffffffffffffffffffffffffffffffffe"))
            .build();
    frame.pushStackItem(Words.fromAddress(SOURCE));
    final OperationResult result = operation.execute(frame, null);

    assertThat(result.getHaltReason()).isEqualTo(ExceptionalHaltReason.ILLEGAL_STATE_CHANGE);
  }

  @Test
  void invalidSourcePushesZeroWithoutStateChange() {
    final MessageFrame frame = frame(SOURCE, false);
    final OperationResult result = operation.execute(frame, null);

    assertThat(result.getHaltReason()).isNull();
    assertThat(UInt256.fromBytes(frame.getStackItem(0))).isEqualTo(UInt256.ZERO);
    assertThat(world.get(CURRENT)).isNull();
    // Invalid cold source: 3000 cold + 100 warm.
    assertThat(result.getGasCost()).isEqualTo(3_100L);
  }

  @Test
  void rejectsEfPrefixedSource() {
    world.getOrCreate(SOURCE).setCode(Bytes.fromHexString("0xef01016001"));
    final MessageFrame frame = frame(SOURCE, false);
    final OperationResult result = operation.execute(frame, null);

    assertThat(result.getHaltReason()).isNull();
    assertThat(UInt256.fromBytes(frame.getStackItem(0))).isEqualTo(UInt256.ZERO);
  }

  @Test
  void staticContextHalts() {
    final MessageFrame frame = frame(SOURCE, true);
    final OperationResult result = operation.execute(frame, null);

    assertThat(result.getHaltReason()).isEqualTo(ExceptionalHaltReason.ILLEGAL_STATE_CHANGE);
  }

  @Test
  void sameHashAdoptsWithoutChangingCode() {
    final Bytes code = Bytes.fromHexString("0x600160020150");
    world.getOrCreate(SOURCE).setCode(code);
    world.getOrCreate(CURRENT).setCode(code);
    final MessageFrame frame = frame(SOURCE, false);
    final OperationResult result = operation.execute(frame, null);

    assertThat(result.getHaltReason()).isNull();
    assertThat(UInt256.fromBytes(frame.getStackItem(0))).isEqualTo(UInt256.ONE);
    assertThat(world.get(CURRENT).getCode()).isEqualTo(code);
    // Cold source, unchanged hash: 3000 cold + 100 warm + 100 current.
    assertThat(result.getGasCost()).isEqualTo(3_200L);
  }

  private MessageFrame frame(final Address source, final boolean isStatic) {
    final MessageFrame frame =
        new TestMessageFrameBuilder()
            .worldUpdater(world)
            .address(CURRENT)
            .contract(CURRENT)
            .isStatic(isStatic)
            .build();
    frame.pushStackItem(Words.fromAddress(source));
    return frame;
  }
}
