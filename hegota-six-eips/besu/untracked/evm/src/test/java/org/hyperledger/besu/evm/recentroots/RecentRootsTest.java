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

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import org.hyperledger.besu.datatypes.Address;
import org.hyperledger.besu.datatypes.Hash;
import org.hyperledger.besu.evm.recentroots.RecentRoots.RecentRootTuple;

import java.util.List;

import org.apache.tuweni.bytes.Bytes;
import org.junit.jupiter.api.Test;

class RecentRootsTest {

  // Vectors cross-checked against go-ethereum core/types RecentRoot* helpers.
  private static final Address SOURCE = Address.fromHexString("0x1111111111111111111111111111111111111111");
  private static final Hash SALT =
      Hash.fromHexString("0x2222222222222222222222222222222222222222222222222222222222222222");
  private static final Hash ROOT =
      Hash.fromHexString("0x3333333333333333333333333333333333333333333333333333333333333333");

  @Test
  void sourceIdMatchesGethVector() {
    assertThat(RecentRoots.sourceId(SOURCE, SALT))
        .isEqualTo(
            Hash.fromHexString(
                "0x2bc0e4453d022b3e9e099d968a3291ad16b616abdb07af6b9d3b771b8b35da13"));
  }

  @Test
  void entryHashMatchesGethVector() {
    final Hash sourceId = RecentRoots.sourceId(SOURCE, SALT);
    assertThat(RecentRoots.entryHash(sourceId, 5, ROOT))
        .isEqualTo(
            Hash.fromHexString(
                "0x1b4da93ac7fdf6f71f1fc732848aac6ba5865cd27afb74f290a6306bfac93ea4"));
  }

  @Test
  void storageKeyMatchesGethVector() {
    final Hash sourceId = RecentRoots.sourceId(SOURCE, SALT);
    assertThat(RecentRoots.storageKey(sourceId, 5))
        .isEqualTo(
            Hash.fromHexString(
                "0xb826cacdbc7af941034a143212e71c2186ccb2ee7336501eaf4fcba5d95616ec"));
  }

  @Test
  void indexMapsByModuloLength() {
    assertThat(RecentRoots.index(9000)).isEqualTo(808);
    assertThat(RecentRoots.index(0)).isZero();
  }

  @Test
  void frozenConstantsMatchSpec() {
    assertThat(RecentRoots.RECENT_ROOT_LENGTH).isEqualTo(8192);
    assertThat(RecentRoots.RECENT_ROOT_USABLE_WINDOW).isEqualTo(8191);
    assertThat(RecentRoots.MAX_RECENT_ROOT_REFERENCES).isEqualTo(16);
    assertThat(RecentRoots.RECENT_ROOT_TUPLE_BYTES).isEqualTo(72);
    assertThat(RecentRoots.RECENT_ROOT_WRITE_DATA_LENGTH).isEqualTo(64);
    assertThat(RecentRoots.RECENT_ROOT_ADDRESS)
        .isEqualTo(Address.fromHexString("0x8272D9679689Ea2f307140CdF9002D27dC00Ffff"));
    assertThat(RecentRoots.RECENT_ROOT_INIT_CODE)
        .isEqualTo(
            Bytes.concatenate(
                Bytes.fromHexString("0x61014080600a5f395ff3"), RecentRoots.RECENT_ROOT_CODE));
  }

  @Test
  void parseTuplesRoundTrips() {
    final Bytes tuple =
        Bytes.concatenate(
            Hash.fromHexString(
                    "0x2bc0e4453d022b3e9e099d968a3291ad16b616abdb07af6b9d3b771b8b35da13")
                .getBytes(),
            Bytes.ofUnsignedLong(5),
            ROOT.getBytes());
    final List<RecentRootTuple> tuples = RecentRoots.parseTuples(tuple);

    assertThat(tuples).hasSize(1);
    final RecentRootTuple parsed = tuples.get(0);
    assertThat(parsed.slot()).isEqualTo(5);
    assertThat(parsed.root()).isEqualTo(ROOT);
    assertThat(parsed.entryHash()).isEqualTo(RecentRoots.entryHash(parsed.sourceId(), 5, ROOT));
    assertThat(parsed.storageKey()).isEqualTo(RecentRoots.storageKey(parsed.sourceId(), 5));
  }

  @Test
  void parseTuplesRejectsEmpty() {
    assertThatThrownBy(() -> RecentRoots.parseTuples(Bytes.EMPTY))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("empty");
  }

  @Test
  void parseTuplesRejectsWrongLength() {
    assertThatThrownBy(() -> RecentRoots.parseTuples(Bytes.repeat((byte) 0, 64)))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("multiple of 72");
  }

  @Test
  void parseTuplesRejectsTooMany() {
    final Bytes seventeen = Bytes.repeat((byte) 0, 17 * 72);
    assertThatThrownBy(() -> RecentRoots.parseTuples(seventeen))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessageContaining("more than 16");
  }
}
