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
package org.hyperledger.besu.evm.recentroots;

import org.hyperledger.besu.datatypes.Address;
import org.hyperledger.besu.datatypes.Hash;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Objects;

import org.apache.tuweni.bytes.Bytes;
import org.apache.tuweni.bytes.Bytes32;

/**
 * Constants and helpers for EIP-8272 recent roots.
 *
 * <p>The recent root contract is an ordinary deployment, not a predeploy; the protocol installs
 * nothing at activation. This class only provides the canonical constants and the derivation
 * functions used by the write/validation operations.
 */
public final class RecentRoots {

  /** Number of entries in each root source ring buffer (RECENT_ROOT_LENGTH). */
  public static final int RECENT_ROOT_LENGTH = 8192;

  /** Maximum age of a referenceable root (RECENT_ROOT_USABLE_WINDOW). */
  public static final int RECENT_ROOT_USABLE_WINDOW = RECENT_ROOT_LENGTH - 1;

  /** Maximum number of tuples in a single validation operation. */
  public static final int MAX_RECENT_ROOT_REFERENCES = 16;

  /** Packed length of one (source_id, slot, root) tuple. */
  public static final int RECENT_ROOT_TUPLE_BYTES = 72;

  /** Calldata length of the write operation: salt (32) || root (32). */
  public static final int RECENT_ROOT_WRITE_DATA_LENGTH = 64;

  /** Canonical recent root contract address. */
  public static final Address RECENT_ROOT_ADDRESS =
      Address.fromHexString("0x8272D9679689Ea2f307140CdF9002D27dC00Ffff");

  /** Canonical runtime code of the recent root contract. */
  public static final Bytes RECENT_ROOT_CODE =
      Bytes.fromHexString(
          "0x346100ba57366040146100c05736604836066100ba5780156100ba5761048081116100ba574b60005b602081013560c01c828110156100ba5780830361200011156100ba577f8f42481679c8e6fefa040974b3c905e0ce3f2e464ba93acdb074a41181617efc60005260488260203760686000207fbdc897da2177d260ff5f4be5d4b2aad43f89c3347a305b584fa5a2546d053daa60005290611fff1660c01b60405260486000205414156100ba5760480182811061002857005b60006000fd5b33600052602060006020376034600c20807f8f42481679c8e6fefa040974b3c905e0ce3f2e464ba93acdb074a41181617efc6040524b606852606052602060206088376068604020817fbdc897da2177d260ff5f4be5d4b2aad43f89c3347a305b584fa5a2546d053daa60a852611fff4b1660d05260c852604860a8205500");

  /** Standard 10-byte deployment loader stub followed by {@link #RECENT_ROOT_CODE}. */
  public static final Bytes RECENT_ROOT_INIT_CODE =
      Bytes.concatenate(Bytes.fromHexString("0x61014080600a5f395ff3"), RECENT_ROOT_CODE);

  /** keccak256("RECENT_ROOT_ENTRY"). */
  public static final Hash ENTRY_DOMAIN = Hash.hash(Bytes.wrap("RECENT_ROOT_ENTRY".getBytes(StandardCharsets.UTF_8)));

  /** keccak256("RECENT_ROOT_STORAGE"). */
  public static final Hash STORAGE_DOMAIN = Hash.hash(Bytes.wrap("RECENT_ROOT_STORAGE".getBytes(StandardCharsets.UTF_8)));

  private RecentRoots() {}

  /**
   * Derives a root source identifier: {@code keccak256(source_address || salt)}.
   *
   * @param source the source address
   * @param salt the 32-byte salt
   * @return the source identifier
   */
  public static Hash sourceId(final Address source, final Hash salt) {
    return Hash.hash(Bytes.concatenate(source.getBytes(), salt.getBytes()));
  }

  /**
   * Computes the committed entry hash for a tuple: {@code keccak256(ENTRY_DOMAIN || source_id ||
   * uint64_be(slot) || root)}.
   *
   * @param sourceId the source identifier
   * @param slot the slot number
   * @param root the root
   * @return the entry hash
   */
  public static Hash entryHash(final Hash sourceId, final long slot, final Hash root) {
    return Hash.hash(
        Bytes.concatenate(
            ENTRY_DOMAIN.getBytes(), sourceId.getBytes(), Bytes.ofUnsignedLong(slot), root.getBytes()));
  }

  /**
   * Computes the storage key of ring-buffer index {@code index} of a root source: {@code
   * keccak256(STORAGE_DOMAIN || source_id || uint64_be(index))}.
   *
   * @param sourceId the source identifier
   * @param index the ring-buffer index
   * @return the storage key
   */
  public static Hash storageKey(final Hash sourceId, final long index) {
    return Hash.hash(Bytes.concatenate(
        STORAGE_DOMAIN.getBytes(), sourceId.getBytes(), Bytes.ofUnsignedLong(index)));
  }

  /**
   * Maps a slot to its ring-buffer index.
   *
   * @param slot the slot number
   * @return the ring-buffer index
   */
  public static long index(final long slot) {
    return Long.remainderUnsigned(slot, RECENT_ROOT_LENGTH);
  }

  /**
   * Decodes recent-root validation calldata: {@code n} packed 72-byte tuples (source_id ||
   * uint64_be(slot) || root), with no selector or length prefix.
   *
   * @param data the calldata
   * @return the decoded tuples
   * @throws IllegalArgumentException if the data is empty, not a multiple of 72 bytes, or contains
   *     more than {@link #MAX_RECENT_ROOT_REFERENCES} tuples
   */
  public static List<RecentRootTuple> parseTuples(final Bytes data) {
    Objects.requireNonNull(data, "data");
    if (data.isEmpty()) {
      throw new IllegalArgumentException("recent root validation data empty");
    }
    if (data.size() % RECENT_ROOT_TUPLE_BYTES != 0) {
      throw new IllegalArgumentException(
          "recent root validation data length not a multiple of " + RECENT_ROOT_TUPLE_BYTES);
    }
    final int count = data.size() / RECENT_ROOT_TUPLE_BYTES;
    if (count > MAX_RECENT_ROOT_REFERENCES) {
      throw new IllegalArgumentException(
          "recent root validation data has more than "
              + MAX_RECENT_ROOT_REFERENCES
              + " tuples");
    }
    final List<RecentRootTuple> tuples = new ArrayList<>(count);
    for (int i = 0; i < count; i++) {
      final int offset = i * RECENT_ROOT_TUPLE_BYTES;
      final Hash sourceId = Hash.wrap(Bytes32.wrap(data.slice(offset, 32)));
      final long slot = data.slice(offset + 32, 8).toUnsignedBigInteger().longValueExact();
      final Hash root = Hash.wrap(Bytes32.wrap(data.slice(offset + 40, 32)));
      tuples.add(new RecentRootTuple(sourceId, slot, root));
    }
    return tuples;
  }

  /** One packed (source_id, slot, root) recent-root validation tuple. */
  public record RecentRootTuple(Hash sourceId, long slot, Hash root) {

    /** Returns the storage key this tuple is (or would be) stored under. */
    public Hash storageKey() {
      return RecentRoots.storageKey(sourceId, index(slot));
    }

    /** Returns the entry hash this tuple must match in storage. */
    public Hash entryHash() {
      return RecentRoots.entryHash(sourceId, slot, root);
    }
  }
}
