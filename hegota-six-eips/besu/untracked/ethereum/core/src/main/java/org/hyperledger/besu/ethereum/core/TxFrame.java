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
import org.hyperledger.besu.datatypes.Wei;

import java.util.Objects;
import java.util.Optional;

import org.apache.tuweni.bytes.Bytes;

/** A single frame of an EIP-8141 frame transaction. */
public final class TxFrame {

  public static final int MODE_DEFAULT = 0x0;
  public static final int MODE_VERIFY = 0x1;
  public static final int MODE_SENDER = 0x2;
  public static final int MODE_ASSERT = 0x3;

  public static final int FLAG_APPROVE_PAYMENT = 0x1;
  public static final int FLAG_APPROVE_EXECUTION = 0x2;
  public static final int FLAG_APPROVE_SCOPE_MASK = 0x3;
  public static final int FLAG_ATOMIC_BATCH = 0x4;
  public static final int FLAG_VALID_MASK = 0x7;

  private final int mode;
  private final int flags;
  private final Optional<Address> target;
  private final long executionGasLimit;
  private final long stateGasLimit;
  private final Wei value;
  private final Bytes data;

  public TxFrame(
      final int mode,
      final int flags,
      final Optional<Address> target,
      final long executionGasLimit,
      final long stateGasLimit,
      final Wei value,
      final Bytes data) {
    this.mode = mode;
    this.flags = flags;
    this.target = Objects.requireNonNull(target, "target");
    this.executionGasLimit = executionGasLimit;
    this.stateGasLimit = stateGasLimit;
    this.value = Objects.requireNonNull(value, "value");
    this.data = Objects.requireNonNull(data, "data");
  }

  public int mode() {
    return mode;
  }

  public int flags() {
    return flags;
  }

  public Optional<Address> target() {
    return target;
  }

  public long executionGasLimit() {
    return executionGasLimit;
  }

  public long stateGasLimit() {
    return stateGasLimit;
  }

  public Wei value() {
    return value;
  }

  public Bytes data() {
    return data;
  }

  public long gasLimit() {
    final long total = executionGasLimit + stateGasLimit;
    if (Long.compareUnsigned(total, executionGasLimit) < 0) {
      return -1L;
    }
    return total;
  }

  public boolean isAtomicBatch() {
    return (flags & FLAG_ATOMIC_BATCH) != 0;
  }

  public int allowedApproveScope() {
    return flags & FLAG_APPROVE_SCOPE_MASK;
  }
}
