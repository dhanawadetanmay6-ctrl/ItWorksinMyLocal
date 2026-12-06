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
package org.hyperledger.besu.ethereum.core;

import org.hyperledger.besu.datatypes.Address;
import org.hyperledger.besu.datatypes.Hash;
import org.hyperledger.besu.datatypes.VersionedHash;
import org.hyperledger.besu.ethereum.rlp.RLP;
import org.hyperledger.besu.ethereum.rlp.RLPOutput;

import java.math.BigInteger;
import java.util.List;
import java.util.Objects;

import org.apache.tuweni.bytes.Bytes;

/** EIP-8141 frame transaction payload (keyed-nonce wire layout). */
public final class FrameTransaction {

  public static final int MAX_FRAMES = 64;
  public static final long INTRINSIC_GAS_COST = 12_000L;
  public static final long PER_FRAME_GAS_COST = 475L;
  public static final long ARBITRARY_VERIFICATION_GAS_COST = 100L;
  public static final long SECP256K1_VERIFICATION_GAS_COST = 2_800L;
  public static final long P256_VERIFICATION_GAS_COST = 6_700L;
  public static final long MAX_VERIFY_GAS = 300_000L;

  private final List<Long> nonceKeys;
  private final long nonceSeq;
  private final Address sender;
  private final FrameTxFees fees;
  private final List<TxFrame> frames;
  private final List<TxFrameSignature> signatures;
  private final List<VersionedHash> blobHashes;

  public FrameTransaction(
      final List<Long> nonceKeys,
      final long nonceSeq,
      final Address sender,
      final FrameTxFees fees,
      final List<TxFrame> frames,
      final List<TxFrameSignature> signatures,
      final List<VersionedHash> blobHashes) {
    this.nonceKeys = List.copyOf(nonceKeys);
    this.nonceSeq = nonceSeq;
    this.sender = Objects.requireNonNull(sender, "sender");
    this.fees = Objects.requireNonNull(fees, "fees");
    this.frames = List.copyOf(frames);
    this.signatures = List.copyOf(signatures);
    this.blobHashes = List.copyOf(blobHashes);
  }

  public List<Long> nonceKeys() {
    return nonceKeys;
  }

  public long nonceSeq() {
    return nonceSeq;
  }

  public Address sender() {
    return sender;
  }

  public FrameTxFees fees() {
    return fees;
  }

  public List<TxFrame> frames() {
    return frames;
  }

  public List<TxFrameSignature> signatures() {
    return signatures;
  }

  public List<VersionedHash> blobHashes() {
    return blobHashes;
  }

  public long maxGas() {
    long sum = INTRINSIC_GAS_COST + ((long) frames.size() * PER_FRAME_GAS_COST);
    for (final TxFrame frame : frames) {
      final long g = frame.gasLimit();
      if (g < 0) {
        return Long.MAX_VALUE;
      }
      sum += g;
      sum += frame.data().size() * 16L;
    }
    sum += signatures.size() * SECP256K1_VERIFICATION_GAS_COST;
    return sum;
  }

  public Bytes sigHashPayloadBytes(final BigInteger chainId) {
    // Conservative hash preimage: encode payload without replacing empty-msg signatures.
    // This is sufficient for deterministic tx hash wiring in this client integration.
    return RLP.encode(rlp -> writeForSigHash(rlp, chainId));
  }

  private void writeForSigHash(final RLPOutput out, final BigInteger chainId) {
    out.startList();
    out.writeBigIntegerScalar(chainId);
    out.startList();
    for (final Long key : nonceKeys) {
      out.writeLongScalar(key);
    }
    out.endList();
    out.writeLongScalar(nonceSeq);
    out.writeBytes(sender.getBytes());
    out.startList();
    for (final TxFrame frame : frames) {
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
    for (final TxFrameSignature sig : signatures) {
      out.startList();
      out.writeIntScalar(sig.scheme());
      out.writeBytes(sig.signer().map(Address::getBytes).orElse(Bytes.EMPTY));
      out.writeBytes(sig.msg());
      if (sig.msg().isEmpty()) {
        out.writeLongScalar(sig.signature().size());
      } else {
        out.writeBytes(sig.signature());
      }
      out.endList();
    }
    out.endList();
    out.startList();
    out.writeUInt256Scalar(fees.maxFee());
    out.writeUInt256Scalar(fees.maxPriorityFeePerGas());
    out.endList();
    out.startList();
    for (final VersionedHash h : blobHashes) {
      out.writeBytes(h.getBytes());
    }
    out.endList();
    out.endList();
  }
}
