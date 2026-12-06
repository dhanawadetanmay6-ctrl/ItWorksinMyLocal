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

import org.hyperledger.besu.datatypes.Wei;

import java.util.Objects;

/** EIP-8141 frame transaction fee envelope. */
public final class FrameTxFees {
  public static final FrameTxFees ZERO = new FrameTxFees(Wei.ZERO, Wei.ZERO);

  private final Wei maxFee;
  private final Wei maxPriorityFeePerGas;

  public FrameTxFees(final Wei maxFee, final Wei maxPriorityFeePerGas) {
    this.maxFee = Objects.requireNonNull(maxFee, "maxFee");
    this.maxPriorityFeePerGas =
        Objects.requireNonNull(maxPriorityFeePerGas, "maxPriorityFeePerGas");
  }

  public Wei maxFee() {
    return maxFee;
  }

  public Wei maxPriorityFeePerGas() {
    return maxPriorityFeePerGas;
  }
}
