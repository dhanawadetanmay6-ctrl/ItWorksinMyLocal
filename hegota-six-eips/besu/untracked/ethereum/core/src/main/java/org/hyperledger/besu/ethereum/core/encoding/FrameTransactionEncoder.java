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
import org.hyperledger.besu.datatypes.VersionedHash;
import org.hyperledger.besu.ethereum.core.FrameTransaction;
import org.hyperledger.besu.ethereum.core.Transaction;
import org.hyperledger.besu.ethereum.core.TxFrame;
import org.hyperledger.besu.ethereum.core.TxFrameSignature;
import org.hyperledger.besu.ethereum.rlp.RLPOutput;

import org.apache.tuweni.bytes.Bytes;

public class FrameTransactionEncoder {

  private FrameTransactionEncoder() {}

  public static void encode(final Transaction transaction, final RLPOutput out) {
    final FrameTransaction frameTx =
        transaction
            .getFrameTransaction()
            .orElseThrow(() -> new IllegalStateException("FRAME tx missing payload"));
    out.startList();
    out.writeBigIntegerScalar(transaction.getChainId().orElseThrow());
    out.startList();
    for (final Long key : frameTx.nonceKeys()) {
      out.writeLongScalar(key);
    }
    out.endList();
    out.writeLongScalar(frameTx.nonceSeq());
    out.writeBytes(frameTx.sender().getBytes());

    out.startList();
    for (final TxFrame frame : frameTx.frames()) {
      out.startList();
      out.writeIntScalar(frame.mode());
      out.writeIntScalar(frame.flags());
      out.writeBytes(frame.target().map(Address::getBytes).orElse(Bytes.EMPTY));
      out.writeLongScalar(frame.executionGasLimit());
      out.writeLongScalar(frame.stateGasLimit());
      out.writeUInt256Scalar(frame.value());
      out.writeBytes(frame.data());
      out.endList();
    }
    out.endList();

    out.startList();
    for (final TxFrameSignature sig : frameTx.signatures()) {
      out.startList();
      out.writeIntScalar(sig.scheme());
      out.writeBytes(sig.signer().map(Address::getBytes).orElse(Bytes.EMPTY));
      out.writeBytes(sig.msg());
      out.writeBytes(sig.signature());
      out.endList();
    }
    out.endList();

    out.startList();
    out.writeUInt256Scalar(frameTx.fees().maxFee());
    out.writeUInt256Scalar(frameTx.fees().maxPriorityFeePerGas());
    out.endList();

    out.startList();
    for (final VersionedHash h : frameTx.blobHashes()) {
      out.writeBytes(h.getBytes());
    }
    out.endList();
    out.endList();
  }
}
