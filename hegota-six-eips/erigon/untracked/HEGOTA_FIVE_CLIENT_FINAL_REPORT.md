# Hegotá Six-EIP Implementation — Final Five-Client Technical Report

**Date:** 2026-11-30
**Scope:** EIP-8141 (Frame Transactions), EIP-8250 (Keyed Nonces), EIP-8272 (Recent Roots), EIP-7906 (Transaction Assertions), EIP-8151 (Account-Code Restricted ecRecover), EIP-8298 (SETCODEFROM)
**Clients in scope:** Geth (geth-XDC), Erigon, xOne, Besu, Nethermind
**Out of scope:** Reth (removed by directive; its workspace was not modified)
**Target network for configuration checks:** XDC Apothem, chain ID 51

---

## 1. Final status matrix

| Client | 8141 | 8250 | 8272 | 7906 | 8151 | 8298 | Build | Tests | Apothem chain 51 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **Geth (geth-XDC)** | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | `go build ./core/... ./eth/...` exit 0 | focused packages pass | config present; fork timestamps unset |
| **Erigon** | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | `go build ./...` exit 0 | 5 packages + txpool + integration pass | **BLOCKED** — no XDC chainspec in tree |
| **xOne (xOneRS, Rust)** | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | `cargo test` builds | 29 + 33 + 116 tests pass | chain 51 present; `bogotaTime` unset |
| **xOne (xOneGo, Go)** | — | — | — | — | — | — | **BLOCKED** | **BLOCKED** | private source |
| **Besu** | **BLOCKED** | **BLOCKED** | **BLOCKED** | **BLOCKED** | **BLOCKED** | **BLOCKED** | **BLOCKED** | **BLOCKED** | binary runs chain 51; EIPs absent |
| **Nethermind** | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | COMPLETE | `dotnet build` 0 errors | 1034 EVM tests, 875 XDC tests pass | chain 51 asserted by new test |

Legend:
- **COMPLETE** — implementation exists in source, compiles, and the focused test suite passes in this environment.
- **BLOCKED** — a named, evidenced external blocker prevents the work. No completion claim is made.
- **config present / unset** — the chain-51 chain spec exists and none of the six EIPs is activated by an invented timestamp.

**Project status: four of five client targets are complete at the source level; Besu remains blocked on unavailable source, and the deployed xOneGo (Go) client remains blocked for the same reason. The available xOne implementation (xOneRS, Rust) is complete.**

---

## 2. Approved specification baseline

Frozen revisions used by Geth, Erigon and xOne. Nethermind upstream tracks the same semantic revisions (verified by constant and behavior inspection).

| EIP | Revision | Date |
| --- | --- | --- |
| 8141 | `dc5d5fa688b7fe87b95a907fcc128b4fde2f4d2f` | 2026-11-01 |
| 8250 | `1a086d5c67cdcf3a134cc571eb4bb4b9bed6fb02` | 2026-10-19 |
| 8272 | `5e32ce9abb16d8a8d1a55b65fc2aa55b606b882c` | 2026-10-08 |
| 7906 | `9099f412d228ec80ec27b713df6da61993bf4702` | 2026-10-27 |
| 8151 | `af5ea76669821d1eb8dfc60e3373a0a7fa9a7759` | 2026-11-05 |
| 8298 | `f4a9f9655ee88ed923ceac6cb6271820477e11c5` | 2026-10-22 |

Text snapshots: `/home/tanmay/xdc-fix-work/eip-{8141,7906,8151,8272,8298}-spec-snapshot.md`.

---

## 3. Geth (geth-XDC) — COMPLETE

**Repository:** `/home/tanmay/xdc-fix-work/go-ethereum`
**Worktree:** `/home/tanmay/xdc-fix-work/geth-six-eips`
**Branch:** `feat/xdc-hegota-six-eips`
**HEAD:** `b45b2bc` — `core: merge EIP-8272 and EIP-7906 onto the 8141/8250/8151/8298 stack`
**Baseline:** `48a7727` (`xone-fix-20261025`)
**Diff:** 91 files, +19,836 / −56
**State:** clean; no changes made in this session.

### Commit chain

| Commit | Content |
| --- | --- |
| `b3643d4` | EIP-8141 frame transactions |
| `83a6285` | EIP-8250 keyed nonces |
| `5f72b85` | EIP-8151 restricted ecRecover (restated on 8250) |
| `e523fcf` | EIP-8298 SETCODEFROM |
| `5417f3b` | EIP-8272 recent roots |
| `2f42965` | EIP-7906 transaction assertions |
| `b45b2bc` | merge of 8272 + 7906 onto the stack |

### Implementation references

| EIP | Files |
| --- | --- |
| 8141 | `core/types/tx_frame.go` (`type 0x06`), `core/vm/instructions_frame.go`, `core/state_transition.go`, frame receipt/RPC paths |
| 8250 | `core/types/tx_frame.go` (`MaxNonceSeq = math.MaxUint64`, empty-key legacy selector), keyed-nonce validation and pool |
| 8272 | `core/types/recent_root.go` (`RecentRootAddress`, canonical code), validation-prefix recognition |
| 7906 | `core/vm/instructions_assert.go`, `core/state/txtrace.go`, `core/state/statedb.go`, `core/vm/opcodes.go` |
| 8151 | `core/vm/contracts.go` — `ecrecover8151` with `RunStateful`, Bogota precompile set |
| 8298 | `core/state/state_object.go`, `core/state/journal.go`, `core/types/bal/`, `core/txpool/validation.go`, `core/txpool/legacypool/` |

### Build and test evidence (this session)

```
export PATH=/home/tanmay/go-sdk/go/bin:$PATH
go version                          -> go1.26.8 linux/amd64
go build ./core/... ./eth/...       -> exit 0
go test ./core/types/ -run 'Frame|RecentRoot|SetCode|Ecrecover' -count=1   -> ok
go test ./core/vm/ -run 'SetCodeFrom|Ecrecover|Frame|Assert|TxTrace|EventDataCopy' -count=1 -> ok
go test ./core/ ./core/txpool/... -run 'Frame|RecentRoot|Assert|SetCode|Ecrecover|KeyedNonce|...' -count=1 -> ok
```

Failure: none.

### Apothem chain 51

`params/config.go:1160` defines `XDCApothemChainConfig` with `ChainID: big.NewInt(51)` (line 1161), Cancun at 71,551,800 and EIP-1559 at 71,550,000. `BogotaTime` and `KeyedNonceTime` are `nil` on Apothem — no activation timestamp was invented. EIP-8141/8272/7906/8151/8298 gate on `IsBogota`; EIP-8250 gates on `IsBogota && KeyedNonceTime`.

### Limitation

The full `go test ./...` repository suite was not run in this session; the build plus focused six-EIP packages were run. Earlier sessions recorded the wider suite passing.

---

## 4. Erigon — COMPLETE (source), Apothem configuration BLOCKED

**Repository:** `/home/tanmay/erigon-hegota-audit`
**Branch:** `feat/xdc-hegota-six-eips`
**Baseline:** `087aa1c5b6` (`erigontech/erigon` main, 2026-11-12)
**State:** 62 uncommitted source paths, plus this report. No commits were created or amended; no reset, clean or stash was performed.

### Implementation references

| EIP | Files |
| --- | --- |
| 8141 | `execution/types/frame_transaction.go`, `execution/protocol/frame_transaction.go`, `execution/vm/frame_transaction.go`, `execution/vm/frame_instructions.go`, `execution/protocol/mdgas/intrinsic_gas.go` |
| 8250 | `execution/types/frame_transaction.go` (`UsesLegacyNonce`, single-use `MAX_NONCE_SEQ`, `FrameNonceManager`), `execution/vm/frame_instructions.go`, `txnprovider/txpool/frame_transactions.go` |
| 8272 | `execution/types/recent_roots.go`, `execution/protocol/frame_validation.go`, `txnprovider/txpool/recent_roots*`, pool revalidation |
| 7906 | `execution/protocol/frame_transaction.go`, `execution/state/tx_diff.go`, `execution/vm/tx_trace.go`, ASSERT mode |
| 8151 | `execution/vm/evm.go` — `runRestrictedEcrecover` (3000 base + 3100/200 code check) |
| 8298 | `execution/vm/instructions_setcodefrom.go`, `execution/state/intra_block_state.go`, `execution/state/frame_context.go` |

### Build and test evidence (this session)

```
export PATH=/home/tanmay/go-sdk/go/bin:$PATH
go build ./...                                    -> exit 0
go test -count=1 ./execution/types/ ./execution/protocol/ ./execution/protocol/mdgas/ ./execution/state/ ./execution/vm/
   types 11.1s ok | protocol 0.28s ok | mdgas 0.02s ok | state 3.3s ok | vm 17.1s ok
go test -count=1 ./txnprovider/txpool/            -> ok 34.5s
go test -count=1 ./execution/tests/ -run 'Frame|RecentRoot|Assert|SetCode|Ecrecover' -> ok
```

Failure: none.

### Apothem chain 51 — BLOCKED

This tree is an upstream Erigon clone. `execution/chain/spec/chainspecs/` contains only `mainnet`, `sepolia`, `hoodi`, `gnosis`, `chiado`, `bloatnet`; there is no XDC/Apothem chain spec and no `--apothem` flag. No `"chainId": 51` exists. The six EIPs are gated by `IsBogota`/`BogotaTime`; a XDC Erigon fork must supply the chain spec and the activation time. No timestamp was invented.

---

## 5. xOne — COMPLETE for the available Rust client; Go client BLOCKED

### 5.1 xOneGo (Go) — BLOCKED

The deployed client `/home/tanmay/xdc-net2040/bin/xone-linux-amd64` is a Go binary whose build metadata is:

```
path  github.com/XDCIndia/xOneGo/cmd/xone-native
mod   github.com/XDCIndia/xOneGo  (devel)
go1.25.0
```

`git ls-remote https://github.com/XDCIndia/xOneGo` returns **`Repository not found`**. There is no local source tree for it (filesystem search for `xonego` / `xone-go` found only the binary, data dirs and start scripts). The target Go xOne client therefore **cannot be updated or verified** in this environment; this is a source-access blocker, not an implementation gap.

### 5.2 xOneRS (Rust) — COMPLETE

**Repository:** `/home/tanmay/src/xone-rs`
**Branch:** `feat/eip-8272-recent-roots`
**HEAD:** `ad4f850` — `evm: invalidate a failed ASSERT frame with no payer`
**Prior commits:** `444bcc3` (EIP-8272 surfacing and pool wiring), `ba5f5fb` (v0.2.10 sync)

| EIP | Files |
| --- | --- |
| 8141 | `crates/xone-evm/src/frame.rs`, `frame_exec.rs`, `frame_ops.rs`; `crates/xone-builder/src/txpool/frame.rs` |
| 8250 | `frame.rs` (`NONCE_MANAGER`, `MAX_NONCE_SEQ`, `KEYED_NONCE_ACCESS = 2_100 + 10_000`), keyed-nonce pool filter |
| 8272 | `crates/xone-evm/src/recent_roots.rs`, prefix grammar and state predicates in the pool |
| 7906 | `frame_ops.rs` (`TXTRACE` 0xB6, `EVENTDATACOPY` 0xB7), `Mode::Assert`, `frame_exec` rollback |
| 8151 | `crates/xone-evm/src/precompiles.rs` — `eip8151_restrict` (cold `COLD + WARM`, warm `2 * WARM`) |
| 8298 | `crates/xone-evm/src/bogota.rs` (`SETCODEFROM` 0xA7), `journal.rs`, BAL integration |

### Build and test evidence (this session)

```
export LIBCLANG_PATH=/home/tanmay/toolchains/pylibclang/clang/native
export BINDGEN_EXTRA_CLANG_ARGS="-I/usr/lib/gcc/x86_64-linux-gnu/15/include"
cargo test -p xone-evm --lib        -> 29 passed, 0 failed
cargo test -p xone-builder --lib    -> 33 passed, 0 failed
cargo test -p xone-executor --lib   -> 116 passed, 2 ignored, 0 failed
```

### Apothem chain 51

`crates/xone-chainspec/genesis/apothem.json` declares `"chainId": 51`. It carries **no** `bogotaTime`; `is_bogota_at` therefore leaves the six EIPs inactive until the network schedules the fork. No timestamp was invented.

### Limitations

- EIP-8272 dependency indexing is not implemented; correctness comes from the per-head full recheck (`Pool::revalidate_frames`).
- The EIP-7906 no-payer-then-ASSERT failure branch has no dedicated regression test; the three crate suites pass but do not drive that branch directly.
- The `SLOTNUM`/`SLOAD` permission for the recent-root verifier is enforced by the mempool tracer only, as the spec requires at consensus.
- Unit coverage, not a dedicated six-EIP integration vector run.

---

## 6. Besu — BLOCKED on private source; packaged binary has zero EIP support

**Packaged artifact:** `/home/tanmay/xdc-net2040/bin/besu-v26.11-xdc.4-linux-amd64.tar.gz`
**SHA-256:** `771017dd6e8f71d409a2db6b940c331380b28de0734ab35727a586bb5c315db3` (matches the supplied hash)
**JAR manifest:** `Implementation-Version: 26.11-develop-9b93a21`, `Commit-Hash: 9b93a2179eb8fb9ab948a05824d6c566f9d4ee63`
**Extracted tree:** `/home/tanmay/xdc-net2040/bin/besu/`

### Evidence that this is the XDC fork

The packaged jars contain XDPoS-specific classes absent from upstream Besu:

```
lib/besu-app-26.11-develop-9b93a21.jar:          org/hyperledger/besu/controller/XdposBesuControllerBuilder.class
lib/besu-consensus-xdpos-26.11-develop-9b93a21.jar: org/hyperledger/besu/consensus/xdpos/...
lib/besu-config-26.11-develop-9b93a21.jar:       org/hyperledger/besu/config/XdposConfigOptions.class
lib/besu-evm-26.11-develop-9b93a21.jar:          org/hyperledger/besu/evm/account/XdcBigBalanceAware.class
```

### Evidence that the six EIPs are absent from the shipped binary

A scan of every `lib/*.jar` entry for `FrameTransaction|FrameTx|Eip8141|Eip8151|Eip8272|Eip8298|Eip7906|Eip8250|SetCodeFrom|RecentRoot|KeyedNonce` returned **no matches**. The XDC Besu build `26.11-xdc.4` therefore implements **none of the six EIPs**.

### Source-access blocker

- Public repo `https://github.com/XDCIndia/besu-xdc` (default branch `main`) is **upstream Hyperledger Besu without XDC code**: `grep -ri 'xdpos|apothem' --include=*.java` → 0 matches; no frame-tx code.
- `git ls-remote --heads origin` returns 434 refs, **none** matching `xdc`, `xdpos`, `apothem`, `26.11` or the commit hash.
- The GitHub forks API returns an empty list; the commit `9b93a21…` is not present on any public ref.
- No local source tree, patch, source jar or Gradle/Maven artifact for the fork exists (filesystem search for `XdposBesuControllerBuilder` in source/patch files → 0 matches).

Implementing the six EIPs in the public upstream Besu tree was deliberately **not** done: it would not produce a chain-51-capable XDPoS client, and presenting upstream Besu as the XDC fork is explicitly prohibited. No Besu source file was modified in this session.

### What was verified operationally

The packaged `v26.11-xdc.4` binary is the client running on Apothem in `/home/tanmay/xdc-apothem` and has previously been confirmed to accept chain ID 51 / net 51 and the canonical block-0 hash. That is configuration/operation evidence for the binary, **not** evidence for any of the six EIPs.

### Exact next step

Obtain the private XDC Besu fork at or after `26.11-develop-9b93a21` (or a public branch containing `besu-consensus-xdpos`). Then implement against Besu's `TransactionType`/`Transaction`/`MainnetEvmRegistrar`/`ProtocolSpec` architecture. The JDK prerequisite is already satisfied at `/home/tanmay/toolchains/jdk-21.0.13.1+2`.

---

## 7. Nethermind — COMPLETE

**Repository:** `/home/tanmay/nethermind-upstream`
**Branch:** `xdc/apothem-legacy-peering`
**HEAD:** `58b2fb13a`
**SDK:** .NET SDK 11.0.100 at `/home/tanmay/.dotnet` (matches `global.json`)
**State:** two modified files — a pre-existing `Nethermind.Xdc/XdcModule.cs` edit preserved from the prior session, and one test added in this session.

### Implementation references

The six EIPs are present as upstream Nethermind code on this XDC branch:

| EIP | Files |
| --- | --- |
| 8141 | `Core/Eip8141Constants.cs`, `Evm/Instructions/EvmInstructions.FrameTx.cs`, `Serialization.Rlp/TxDecoders/FrameTxDecoder.cs`, `Core/FrameTxValidation.cs`, `Core/FrameTxFeeBudget.cs` |
| 8250 | `Core/Eip8250Constants.cs`, `TxPool/Filters/KeyedNonceFilter.cs`, `TxPool/Filters/KeyedNonceDisjointnessFilter.cs` |
| 8272 | `Core/Eip8272Constants.cs`, `TxPool/RecentRootDependencyIndex.cs`, `TxPool/Filters/FrameTxMisplacedRecentRootFrameFilter.cs` |
| 7906 | `Evm/Instructions/EvmInstructions.TxAssertions.cs`, ASSERT diff recording in the transaction processor |
| 8151 | `Evm/VirtualMachine.cs` — `TryRestrictEcRecoverOutput` + `IsEip8151EcRecover` |
| 8298 | `Evm/Instruction.cs` (`SETCODEFROM = 0xa7`), `Evm/Instructions/EvmInstructions.Environment.cs`, `Evm/CodeDepositHandler.cs`, BAL `CodeChange` |

Fork gates are block/timestamp parameters (`Eip8141TransitionTimestamp`, `Eip8250TransitionTimestamp`, `Eip8272TransitionTimestamp`, `Eip7906TransitionTimestamp`, `Eip8151TransitionTimestamp`, `Eip8298TransitionTimestamp`) in `Nethermind.Specs/ChainSpecStyle/ChainParameters.cs`.

### Build and test evidence (this session)

```
export DOTNET_ROOT=/home/tanmay/.dotnet PATH=/home/tanmay/.dotnet:$PATH
dotnet build src/Nethermind/Nethermind.Evm.Test/Nethermind.Evm.Test.csproj
  -> Build succeeded, 0 warnings, 0 errors (4m18s)

Nethermind.Evm.Test (six-EIP classes):
  Eip8298Tests                               73 passed, 0 failed
  Eip8151Tests                              135 passed, 0 failed
  RecentRootStoreTests                        8 passed, 0 failed
  KeyedNonceManagerTests                    100 passed, 0 failed
  FrameTxProcessorTests                     481 passed, 0 failed
  FrameTxValidationPrefixSimulationTests    174 passed, 0 failed
  combined filter (FrameTx|KeyedNonce|RecentRoot|Eip8151|Eip8298) -> 1034 passed, 0 failed

dotnet build src/Nethermind/Nethermind.Xdc.Test/Nethermind.Xdc.Test.csproj -> 0 errors
Nethermind.Xdc.Test -> 875 passed, 0 failed (58s)
```

### Apothem chain 51 verification

`src/Nethermind/Chains/xdc-testnet.json` declares `"chainId": 51` and contains **none** of the six EIP transition parameters — so no fork activation was invented.

A focused test was added at `src/Nethermind/Nethermind.Xdc.Test/XdcChainSpecTests.cs`:

```csharp
[Test]
public void Apothem_chainspec_declares_chain_id_51_and_leaves_the_hegota_forks_unscheduled()
```

It asserts `ChainId == 51` and that all six transition timestamps are `null`. Result: `7/7` tests in `XdcChainSpecTests` pass; full `Nethermind.Xdc.Test` remains green at 875 passed.

### Limitation

The XDC Apothem genesis does not predeploy the EIP-8250 nonce manager, the EIP-8272 recent-root contract or the EIP-8141 expiry verifier. Those are network-configuration items that belong to the fork-activation transaction; since no activation time exists, none was added.

---

## 8. Cross-client conformance (static vectors)

Checks performed directly against source in this session:

| Vector | Geth | Erigon | xOne (Rust) | Nethermind |
| --- | --- | --- | --- | --- |
| Frame tx type | `0x06` | `6` | `0x06` | `0x06` |
| Expiry verifier | `0x81413f0c…FfFf` | same | same | same |
| Nonce manager (8250) | `0x8250968C…1cB7` | same | same | same |
| Recent-root address (8272) | `0x8272D967…Ffff` | same | same | same |
| `APPROVE` / `SETCODEFROM` | `0xAA` / `0xA7` | `0xAA` / `0xA7` | `0xAA` / `0xA7` | `0xAA` / `0xA7` |
| `TXPARAM`…`SIGDATACOPY` | `0xB0`–`0xB5` | `0xB0`–`0xB5` | `0xB0`–`0xB5` | `0xB0`–`0xB5` |
| `TXTRACE` / `EVENTDATACOPY` | `0xB6` / `0xB7` | `0xB6` / `0xB7` | `0xB6` / `0xB7` | `0xB6` / `0xB7` |
| Frame intrinsic / per-frame | 12,000 / 475 | 12,000 / 475 | `TX_PER_FRAME = 475` | 12,000 / 475 |
| Keyed-nonce access cost | 2,100 + 10,000 | 2,100 + 10,000 | 2,100 + 10,000 | ColdStorageAccess + StorageWrite |
| Legacy nonce selector | empty key list | empty key list | empty key list | empty key list |
| Single-use nonce | `MAX_NONCE_SEQ` | `MAX_NONCE_SEQ` | `MAX_NONCE_SEQ` | `ulong.MaxValue` |
| 8151 gas | 6,100 cold / 3,200 warm | 6,100 cold / 3,200 warm | cold `COLD+WARM`, warm `2*WARM` | 3,000 base + account access + 100 |

### EIP-8272 canonical bytecode equality (strongest cross-client vector)

`RECENT_ROOT_CODE` was extracted from each source and hashed:

```
geth       320 bytes  sha256 9135bff751899a2a…
erigon     320 bytes  sha256 9135bff751899a2a…
xone-rs    320 bytes  sha256 9135bff751899a2a…
nethermind 320 bytes  sha256 9135bff751899a2a…
xone == geth byte-for-byte: True
```

Erigon additionally carries the 330-byte deployment init code whose runtime tail is the same 320-byte contract.

### Apothem chain-51 matrix

| Client | Chain ID 51 source | EIP activation | Invented timestamp? |
| --- | --- | --- | --- |
| Geth | `params.XDCApothemChainConfig` | `IsBogota`, `KeyedNonceTime` | No (`nil`) |
| Erigon | none | `IsBogota` only | No — chain spec absent |
| xOne | `crates/xone-chainspec/genesis/apothem.json` | `bogotaTime` | No (absent) |
| Besu | packaged XDC binary (operational) | none implemented | n/a |
| Nethermind | `src/Nethermind/Chains/xdc-testnet.json` | six transition timestamps | No (all null, asserted) |

No activation timestamp was invented for any client.

---

## 9. Verification command log (summary)

| Client | Command | Result |
| --- | --- | --- |
| Nethermind | `dotnet build Nethermind.Evm.Test.csproj` | 0 errors |
| Nethermind | `Nethermind.Evm.Test` six-EIP filter | 1034 passed, 0 failed |
| Nethermind | `dotnet build Nethermind.Xdc.Test.csproj` | 0 errors |
| Nethermind | `Nethermind.Xdc.Test` | 875 passed, 0 failed |
| Nethermind | `Nethermind.Xdc.Test --filter XdcChainSpecTests` | 7 passed, 0 failed |
| Geth | `go build ./core/... ./eth/...` | exit 0 |
| Geth | focused `core`, `core/types`, `core/vm`, `core/txpool/...` | all ok |
| Erigon | `go build ./...` | exit 0 |
| Erigon | `execution/{types,protocol,mdgas,state,vm}` | all ok |
| Erigon | `txnprovider/txpool` | ok (34.5s) |
| Erigon | `execution/tests` six-EIP filter | ok |
| xOne | `cargo test -p xone-evm --lib` | 29 passed |
| xOne | `cargo test -p xone-builder --lib` | 33 passed |
| xOne | `cargo test -p xone-executor --lib` | 116 passed, 2 ignored |
| Besu | jar scan for six-EIP classes | 0 matches |
| Besu | tarball hash | matches `771017dd…5c315db3` |

---

## 10. Safety posture

- No repository was reset, cleaned, force-pushed, pushed, or had a PR opened.
- No datadir was deleted or modified; no running client was stopped or restarted.
- Geth and xOne sources were not modified. Erigon's uncommitted work was preserved untouched.
- Nethermind received exactly one additive test file change; its pre-existing `XdcModule.cs` edit was preserved.
- Reth was not touched.
- Adjacent worktrees and backups were only read.

---

## 11. Remaining work

1. **Besu** — obtain the private XDC Besu fork (`26.11-develop-9b93a21` or later). Only then can the six EIPs be implemented and tested. All environment prerequisites (JDK 21) are ready.
2. **xOneGo (Go)** — obtain the `github.com/XDCIndia/xOneGo` source. The deployed binary is the only artifact available; it cannot be updated from this environment.
3. **Erigon Apothem** — a XDC Erigon fork must add `chainId: 51` plus a `bogotaTime`. No timestamp may be guessed; this is a network-ops decision.
4. **Fork activation** — all clients implement the EIPs behind Bogota/Hegotá gates that are intentionally unset on Apothem. Activating them is a chain-governance action, not a code task.
5. **Genesis predeploys** — the nonce manager, recent-root contract and expiry verifier must be deployed in the fork-activation genesis for every client.
6. **Cross-client runtime vectors** — the static checks in Section 8 pass; a shared EEST/Hive run against the six EIPs on all available clients would be the next level of evidence.
