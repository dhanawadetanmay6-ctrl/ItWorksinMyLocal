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

import java.util.Objects;
import java.util.Optional;

import org.apache.tuweni.bytes.Bytes;

/** A signature entry of an EIP-8141 frame transaction. */
public final class TxFrameSignature {

  public static final int SCHEME_ARBITRARY = 0x0;
  public static final int SCHEME_SECP256K1 = 0x1;
  public static final int SCHEME_P256 = 0x2;

  public static final int SECP256K1_SIGNATURE_LENGTH = 65;
  public static final int P256_SIGNATURE_LENGTH = 128;

  private final int scheme;
  private final Optional<Address> signer;
  private final Bytes msg;
  private final Bytes signature;

  public TxFrameSignature(
      final int scheme, final Optional<Address> signer, final Bytes msg, final Bytes signature) {
    this.scheme = scheme;
    this.signer = Objects.requireNonNull(signer, "signer");
    this.msg = Objects.requireNonNull(msg, "msg");
    this.signature = Objects.requireNonNull(signature, "signature");
  }

  public int scheme() {
    return scheme;
  }

  public Optional<Address> signer() {
    return signer;
  }

  public Bytes msg() {
    return msg;
  }

  public Bytes signature() {
    return signature;
  }

  public boolean signsCanonicalHash() {
    return msg.isEmpty();
  }
}
