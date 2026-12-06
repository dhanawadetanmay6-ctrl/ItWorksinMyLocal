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
package org.hyperledger.besu.ethereum.mainnet;

import org.hyperledger.besu.datatypes.Address;
import org.hyperledger.besu.datatypes.Hash;
import org.hyperledger.besu.datatypes.Wei;
import org.hyperledger.besu.ethereum.core.FrameTransaction;
import org.hyperledger.besu.ethereum.core.ProcessableBlockHeader;
import org.hyperledger.besu.ethereum.core.Transaction;
import org.hyperledger.besu.ethereum.core.TxFrame;
import org.hyperledger.besu.ethereum.mainnet.feemarket.FeeMarket;
import org.hyperledger.besu.ethereum.processing.TransactionProcessingResult;
import org.hyperledger.besu.ethereum.transaction.TransactionInvalidReason;
import org.hyperledger.besu.evm.account.MutableAccount;
import org.hyperledger.besu.evm.blockhash.BlockHashLookup;
import org.hyperledger.besu.evm.frame.MessageFrame;
import org.hyperledger.besu.evm.processor.AbstractMessageProcessor;
import org.hyperledger.besu.evm.tracing.OperationTracer;
import org.hyperledger.besu.evm.worldstate.WorldUpdater;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.List;

import org.hyperledger.besu.datatypes.Log;

import java.util.Optional;

import org.apache.tuweni.bytes.Bytes;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

/** Minimal EIP-8141 frame transaction execution path. */
public final class FrameTransactionProcessor {

  private static final Logger LOG = LoggerFactory.getLogger(FrameTransactionProcessor.class);

  private FrameTransactionProcessor() {}

  public static TransactionProcessingResult process(
      final MainnetTransactionProcessor processor,
      final WorldUpdater worldState,
      final ProcessableBlockHeader blockHeader,
      final Transaction transaction,
      final Address miningBeneficiary,
      final OperationTracer operationTracer,
      final BlockHashLookup blockHashLookup,
      final FeeMarket feeMarket,
      final Wei blobGasPrice) {
    final FrameTransaction frameTx = transaction.getFrameTransaction().orElseThrow();
    final Address sender = transaction.getSender();
    final MutableAccount senderAccount = worldState.getOrCreateSenderAccount(sender);
    senderAccount.incrementNonce();

    final Wei gasPrice =
        feeMarket.getTransactionPriceCalculator().price(transaction, blockHeader.getBaseFee());
    final long intrinsic = Math.max(transaction.getGasLimit(), frameTx.maxGas());
    final Wei upfront = gasPrice.multiply(intrinsic);
    if (senderAccount.getBalance().compareTo(upfront) < 0) {
      return TransactionProcessingResult.invalid(
          ValidationResult.invalid(
              TransactionInvalidReason.UPFRONT_COST_EXCEEDS_BALANCE,
              "frame tx upfront cost exceeds balance"));
    }
    final Wei prevBalance = senderAccount.decrementBalance(upfront);

    final WorldUpdater updater = worldState.updater();
    operationTracer.traceStartTransaction(updater, transaction);

    final List<Log> logs = new ArrayList<>();
    long gasUsed = FrameTransaction.INTRINSIC_GAS_COST + (long) frameTx.frames().size() * FrameTransaction.PER_FRAME_GAS_COST;
    boolean paymentApproved = false;
    Address payer = sender;
    boolean executionApprovedForSender = false;
    boolean atomicBatchFailed = false;

    for (int i = 0; i < frameTx.frames().size(); i++) {
      final TxFrame frame = frameTx.frames().get(i);
      if (atomicBatchFailed) {
        continue;
      }
      final boolean isVerify = frame.mode() == TxFrame.MODE_VERIFY;
      final boolean isSender = frame.mode() == TxFrame.MODE_SENDER;
      final boolean isAssert = frame.mode() == TxFrame.MODE_ASSERT;
      final Address caller = isSender ? sender : Address.fromHexString("0x00000000000000000000000000000000000000aa");
      final Address target = frame.target().orElse(sender);

      if (isSender && !executionApprovedForSender) {
        return fail(gasUsed, transaction.getGasLimit(), "SENDER frame not approved");
      }

      if ((frame.flags() & TxFrame.FLAG_APPROVE_EXECUTION) != 0 && target.equals(sender)) {
        executionApprovedForSender = true;
      }
      if ((frame.flags() & TxFrame.FLAG_APPROVE_PAYMENT) != 0) {
        paymentApproved = true;
        payer = target;
      }

      final WorldUpdater frameUpdater = isVerify || isAssert ? updater.updater() : updater;
      final MutableAccount targetAccount = frameUpdater.getOrCreate(target);
      if (isSender && !frame.value().isZero()) {
        final MutableAccount senderMutable = frameUpdater.getOrCreateSenderAccount(sender);
        if (senderMutable.getBalance().compareTo(frame.value()) < 0) {
          if (frame.isAtomicBatch() || (i > 0 && frameTx.frames().get(i - 1).isAtomicBatch())) {
            atomicBatchFailed = true;
          }
          if (isVerify) {
            return fail(gasUsed, transaction.getGasLimit(), "VERIFY frame value transfer failed");
          }
          continue;
        }
        senderMutable.decrementBalance(frame.value());
        targetAccount.incrementBalance(frame.value());
      }

      final MessageFrame frameMsg =
          MessageFrame.builder()
              .maxStackSize(Integer.MAX_VALUE)
              .worldUpdater(frameUpdater.updater())
              .initialGas(frame.executionGasLimit())
              .originator(sender)
              .gasPrice(gasPrice)
              .blobGasPrice(blobGasPrice)
              .sender(caller)
              .value(frame.value())
              .apparentValue(frame.value())
              .blockValues(blockHeader)
              .completer(__ -> {})
              .miningBeneficiary(miningBeneficiary)
              .blockHashLookup(blockHashLookup)
              .type(MessageFrame.Type.MESSAGE_CALL)
              .address(target)
              .contract(target)
              .inputData(frame.data())
              .code(processor.getCodeFromAccount(frameUpdater, targetAccount))
              .isStatic(isVerify || isAssert)
              .build();
      frameMsg.setFrameTransactionAssertContext(isAssert);

      final Deque<MessageFrame> stack = new ArrayDeque<>();
      stack.push(frameMsg);
      while (!stack.isEmpty()) {
        processor.process(stack.peekFirst(), operationTracer);
        if (stack.peekFirst().getState() == MessageFrame.State.COMPLETED_SUCCESS
            || stack.peekFirst().getState() == MessageFrame.State.COMPLETED_FAILED
            || stack.peekFirst().getExceptionalHaltReason().isPresent()) {
          if (stack.size() == 1) {
            final MessageFrame done = stack.pop();
            final long used = frame.executionGasLimit() - done.getRemainingGas();
            gasUsed += Math.max(0L, used);
            final boolean ok =
                done.getState() == MessageFrame.State.COMPLETED_SUCCESS
                    && done.getExceptionalHaltReason().isEmpty();
            if (ok) {
              logs.addAll(done.getLogs());
              frameUpdater.commit();
            } else {
              if (frame.isAtomicBatch() || (i > 0 && frameTx.frames().get(i - 1).isAtomicBatch())) {
                atomicBatchFailed = true;
              }
              if (isVerify || isAssert) {
                return fail(gasUsed, transaction.getGasLimit(), "VERIFY/ASSERT frame failed");
              }
            }
            break;
          }
        }
      }
    }

    if (!paymentApproved) {
      return fail(gasUsed, transaction.getGasLimit(), "No payment approval");
    }

    // charge payer (simple model)
    final MutableAccount payerAccount = updater.getOrCreate(payer);
    final Wei totalFee = gasPrice.multiply(Math.min(gasUsed, transaction.getGasLimit()));
    if (payerAccount.getBalance().compareTo(totalFee) < 0) {
      return fail(gasUsed, transaction.getGasLimit(), "Payer balance insufficient");
    }
    if (!payer.equals(sender)) {
      // refund sender upfront and charge payer
      senderAccount.incrementBalance(upfront);
      payerAccount.decrementBalance(totalFee);
    } else {
      // refund unused gas
      final long refundGas = Math.max(0L, transaction.getGasLimit() - gasUsed);
      senderAccount.incrementBalance(gasPrice.multiply(refundGas));
    }
    final MutableAccount coinbase = updater.getOrCreate(miningBeneficiary);
    coinbase.incrementBalance(totalFee);

    updater.commit();
    worldState.commit();
    final Bytes output = Bytes.EMPTY;
    return TransactionProcessingResult.successful(
        logs,
        gasUsed,
        Math.max(0L, transaction.getGasLimit() - gasUsed),
        output,
        Optional.empty(),
        validationResult());
  }

  private static ValidationResult<TransactionInvalidReason> validationResult() {
    return ValidationResult.valid();
  }

  private static TransactionProcessingResult fail(
      final long gasUsed,
      final long gasLimit,
      final String reason) {
    return TransactionProcessingResult.failed(
        gasUsed,
        Math.max(0L, gasLimit - gasUsed),
        ValidationResult.invalid(TransactionInvalidReason.EXECUTION_HALTED, reason),
        Optional.of(Bytes.of(reason.getBytes(java.nio.charset.StandardCharsets.UTF_8))),
        Optional.empty(),
        Optional.empty());
  }
}
