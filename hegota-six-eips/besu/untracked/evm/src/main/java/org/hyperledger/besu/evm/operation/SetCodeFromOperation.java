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

import org.hyperledger.besu.datatypes.Address;
import org.hyperledger.besu.datatypes.Hash;
import org.hyperledger.besu.evm.EVM;
import org.hyperledger.besu.evm.account.Account;
import org.hyperledger.besu.evm.account.MutableAccount;
import org.hyperledger.besu.evm.frame.ExceptionalHaltReason;
import org.hyperledger.besu.evm.frame.MessageFrame;
import org.hyperledger.besu.evm.gascalculator.GasCalculator;
import org.hyperledger.besu.evm.internal.Words;
import org.hyperledger.besu.evm.worldstate.UpdateTrackingAccount;

import org.apache.tuweni.bytes.Bytes;
import org.apache.tuweni.units.bigints.UInt256;

/**
 * EIP-8298 SETCODEFROM (0xa7).
 *
 * <p>Adopts the code of a source account onto the current execution-environment account. All gas is
 * charged inside the handler so that EIP-8298's staged charging order is preserved.
 */
public class SetCodeFromOperation extends AbstractOperation {

  /** EIP-8038 account write surcharge (ACCOUNT_WRITE). */
  private static final long ACCOUNT_WRITE_GAS = 8_000L;

  /** EIP-8038 cold account-access cost (COLD_ACCOUNT_ACCESS). */
  private static final long COLD_ACCOUNT_ACCESS_GAS = 3_000L;

  /** EIP-8038 warm account-access cost (WARM_ACCESS). */
  private static final long WARM_ACCESS_GAS = 100L;

  private static final Address SYSTEM_ADDRESS =
      Address.fromHexString("0xfffffffffffffffffffffffffffffffffffffffe");

  private static final OperationResult STACK_UNDERFLOW =
      new OperationResult(0L, ExceptionalHaltReason.INSUFFICIENT_STACK_ITEMS);

  private static final OperationResult ILLEGAL_STATE_CHANGE =
      new OperationResult(0L, ExceptionalHaltReason.ILLEGAL_STATE_CHANGE);

  public SetCodeFromOperation(final GasCalculator gasCalculator) {
    super(0xA7, "SETCODEFROM", 1, 1, gasCalculator);
  }

  @Override
  public OperationResult execute(final MessageFrame frame, final EVM evm) {
    // Restriction halts precede any gas charge and must not access the source.
    if (frame.isStatic()) {
      return ILLEGAL_STATE_CHANGE;
    }
    if (frame.stackSize() < 1) {
      return STACK_UNDERFLOW;
    }
    if (frame.getSenderAddress().equals(SYSTEM_ADDRESS)) {
      return ILLEGAL_STATE_CHANGE;
    }

    final Address source = Words.toAddress(frame.popStackItem());

    // SETCODEFROM_SOURCE_GAS = SOURCE_ACCOUNT_ACCESS_COST + WARM_ACCESS.
    final boolean sourceWarm = frame.isAddressWarm(source);
    final long sourceAccessCost = sourceWarm ? WARM_ACCESS_GAS : COLD_ACCOUNT_ACCESS_GAS;
    final long sourceGas = sourceAccessCost + WARM_ACCESS_GAS;
    if (frame.getRemainingGas() < sourceGas) {
      return new OperationResult(sourceGas, ExceptionalHaltReason.INSUFFICIENT_GAS);
    }
    frame.decrementRemainingGas(sourceGas);
    if (!sourceWarm) {
      frame.warmUpAddress(source);
    }

    final Account sourceAccount = frame.getWorldUpdater().get(source);
    if (!isValidSource(sourceAccount)) {
      // Invalid source: no state change, no current-access or write gas.
      frame.incrementRemainingGas(sourceGas);
      frame.pushStackItem(UInt256.ZERO);
      return new OperationResult(sourceGas, null);
    }

    // Valid source: charge SETCODEFROM_CURRENT_ACCESS_GAS before the hash comparison.
    final long currentAccessGas = WARM_ACCESS_GAS;
    if (frame.getRemainingGas() < currentAccessGas) {
      frame.incrementRemainingGas(sourceGas);
      return new OperationResult(
          sourceGas + currentAccessGas, ExceptionalHaltReason.INSUFFICIENT_GAS);
    }
    frame.decrementRemainingGas(currentAccessGas);

    final MutableAccount self = frame.getWorldUpdater().getAccount(frame.getRecipientAddress());
    if (self == null) {
      frame.incrementRemainingGas(sourceGas + currentAccessGas);
      return new OperationResult(
          sourceGas + currentAccessGas, ExceptionalHaltReason.ILLEGAL_STATE_CHANGE);
    }

    final Hash sourceHash = sourceAccount.getCodeHash();
    if (sourceHash.equals(self.getCodeHash())) {
      // Same code hash: success without the write charge.
      frame.incrementRemainingGas(sourceGas + currentAccessGas);
      frame.pushStackItem(UInt256.ONE);
      return new OperationResult(sourceGas + currentAccessGas, null);
    }

    // Charge SETCODEFROM_WRITE_GAS before adopting the code hash.
    if (frame.getRemainingGas() < ACCOUNT_WRITE_GAS) {
      frame.incrementRemainingGas(sourceGas + currentAccessGas);
      return new OperationResult(
          sourceGas + currentAccessGas + ACCOUNT_WRITE_GAS,
          ExceptionalHaltReason.INSUFFICIENT_GAS);
    }
    frame.decrementRemainingGas(ACCOUNT_WRITE_GAS);

    final Bytes sourceCode = sourceAccount.getCode();
    self.setCode(sourceCode);
    frame.getEip7928AccessList().ifPresent(t -> t.addTouchedAccount(self.getAddress()));

    final long totalCost = sourceGas + currentAccessGas + ACCOUNT_WRITE_GAS;
    frame.incrementRemainingGas(totalCost);
    frame.pushStackItem(UInt256.ONE);
    return new OperationResult(totalCost, null);
  }

  private static boolean isValidSource(final Account sourceAccount) {
    if (sourceAccount == null) {
      return false;
    }
    // A source created in the current transaction (EIP-6780 definition) is invalid.
    if (sourceAccount instanceof UpdateTrackingAccount<?> tracking
        && tracking.getWrappedAccount() == null) {
      return false;
    }
    if (!sourceAccount.hasCode()) {
      return false;
    }
    final Bytes code = sourceAccount.getCode();
    // EIP-7702 delegations (0xef0100...) are never resolved and are not valid sources.
    return !code.isEmpty() && (code.get(0) & 0xFF) != 0xEF;
  }
}
