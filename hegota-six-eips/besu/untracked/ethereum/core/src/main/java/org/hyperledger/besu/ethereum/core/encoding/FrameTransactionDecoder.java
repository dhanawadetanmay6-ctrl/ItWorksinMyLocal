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
package org.hyperledger.besu.ethereum.core.encoding;

import org.hyperledger.besu.datatypes.Address;
import org.hyperledger.besu.datatypes.Hash;
import org.hyperledger.besu.datatypes.TransactionType;
import org.hyperledger.besu.datatypes.VersionedHash;
import org.hyperledger.besu.datatypes.Wei;
import org.hyperledger.besu.ethereum.core.FrameTransaction;
import org.hyperledger.besu.ethereum.core.FrameTxFees;
import org.hyperledger.besu.ethereum.core.Transaction;
import org.hyperledger.besu.ethereum.core.TxFrame;
import org.hyperledger.besu.ethereum.core.TxFrameSignature;
import org.hyperledger.besu.ethereum.rlp.RLP;
import org.hyperledger.besu.ethereum.rlp.RLPInput;

import java.math.BigInteger;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;

import org.apache.tuweni.bytes.Bytes;

public class FrameTransactionDecoder {

  private FrameTransactionDecoder() {}

  public static Transaction decode(final Bytes input) {
    final RLPInput txRlp = RLP.input(input.slice(1));
    txRlp.enterList();
    final BigInteger chainId = txRlp.readBigIntegerScalar();
    final List<Long> nonceKeys = txRlp.readList(RLPInput::readLongScalar);
    final long nonceSeq = txRlp.readLongScalar();
    final Address sender = Address.wrap(txRlp.readBytes());
    final List<TxFrame> frames = decodeFrames(txRlp);
    final List<TxFrameSignature> signatures = decodeSignatures(txRlp);
    final FrameTxFees fees = decodeFees(txRlp);
    final List<VersionedHash> blobHashes =
        txRlp.readList(rlp -> new VersionedHash(rlp.readBytes32()));
    txRlp.leaveList();

    final FrameTransaction frameTx =
        new FrameTransaction(nonceKeys, nonceSeq, sender, fees, frames, signatures, blobHashes);
    long gasLimit = FrameTransaction.INTRINSIC_GAS_COST
        + ((long) frames.size() * FrameTransaction.PER_FRAME_GAS_COST);
    for (final TxFrame frame : frames) {
      gasLimit += Math.max(0L, frame.gasLimit());
    }
    return Transaction.builder()
        .type(TransactionType.FRAME)
        .chainId(chainId)
        .nonce(nonceSeq)
        .sender(sender)
        .gasLimit(gasLimit)
        .maxPriorityFeePerGas(fees.maxPriorityFeePerGas())
        .maxFeePerGas(fees.maxFee())
        .value(Wei.ZERO)
        .payload(Bytes.EMPTY)
        .frameTransaction(frameTx)
        .rawRlp(txRlp.raw())
        .sizeForBlockInclusion(input.size())
        .sizeForAnnouncement(input.size())
        .hash(Hash.hash(input))
        .build();
  }

  private static FrameTxFees decodeFees(final RLPInput rlp) {
    rlp.enterList();
    final Wei maxFee = Wei.of(rlp.readUInt256Scalar());
    final Wei maxPriority = Wei.of(rlp.readUInt256Scalar());
    rlp.leaveList();
    return new FrameTxFees(maxFee, maxPriority);
  }

  private static List<TxFrame> decodeFrames(final RLPInput rlp) {
    final List<TxFrame> frames = new ArrayList<>();
    rlp.enterList();
    while (!rlp.isEndOfCurrentList()) {
      rlp.enterList();
      final int mode = rlp.readIntScalar();
      final int flags = rlp.readIntScalar();
      final Bytes targetBytes = rlp.readBytes();
      final Optional<Address> target =
          targetBytes.isEmpty() ? Optional.empty() : Optional.of(Address.wrap(targetBytes));
      final long executionGas = rlp.readLongScalar();
      final long stateGas = rlp.readLongScalar();
      final Wei value = Wei.of(rlp.readUInt256Scalar());
      final Bytes data = rlp.readBytes();
      rlp.leaveList();
      frames.add(new TxFrame(mode, flags, target, executionGas, stateGas, value, data));
    }
    rlp.leaveList();
    return frames;
  }

  private static List<TxFrameSignature> decodeSignatures(final RLPInput rlp) {
    final List<TxFrameSignature> sigs = new ArrayList<>();
    rlp.enterList();
    while (!rlp.isEndOfCurrentList()) {
      rlp.enterList();
      final int scheme = rlp.readIntScalar();
      final Bytes signerBytes = rlp.readBytes();
      final Optional<Address> signer =
          signerBytes.isEmpty() ? Optional.empty() : Optional.of(Address.wrap(signerBytes));
      final Bytes msg = rlp.readBytes();
      final Bytes signature = rlp.readBytes();
      rlp.leaveList();
      sigs.add(new TxFrameSignature(scheme, signer, msg, signature));
    }
    rlp.leaveList();
    return sigs;
  }
}
