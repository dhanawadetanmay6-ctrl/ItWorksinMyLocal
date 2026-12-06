# Besu — IN PROGRESS (not complete)

Source: `/home/tanmay/src/besu-xdc`
Remote: `origin` → `https://github.com/XDCIndia/besu-xdc`
Branch: `main` (no local commit — all work is uncommitted)
HEAD: `3021947` — *housekeeping: move trivy action from 0.35.0 to v0.35.0 (#10082)* (2026-03-25)

> **Status: in progress.** Three of the six EIPs are not finished. Do not read this directory as
> a complete Besu implementation of the six EIPs.

## What is here

`uncommitted-tracked.patch` — 24 tracked files.

`untracked/` — 14 files that do not exist in upstream Besu:

| File | Purpose |
|---|---|
| `ethereum/core/.../FrameTransaction.java` | 8141 frame transaction (type 0x06) |
| `ethereum/core/.../TxFrame.java`, `TxFrameSignature.java`, `FrameTxFees.java` | 8141 frame records and fee split |
| `ethereum/core/.../encoding/FrameTransaction{Encoder,Decoder}.java` | 8141 RLP codec |
| `ethereum/core/.../mainnet/FrameTransactionProcessor.java` | 8141 execution path |
| `evm/.../operation/SetCodeFromOperation.java` | 8298 SETCODEFROM (0xA7) |
| `evm/.../operation/TxTraceOperation.java`, `EventDataCopyOperation.java` | 7906 TXTRACE / EVENTDATACOPY |
| `evm/.../recentroots/RecentRoots.java` | 8272 derivation helper, constants, contract artifacts |
| `evm/src/test/.../SetCodeFromOperationTest.java` | 8298 tests (7) |
| `evm/src/test/.../ECRECPrecompiledContractEip8151Test.java` | 8151 tests (6) |
| `evm/src/test/.../recentroots/RecentRootsTest.java` | 8272 tests (9) |

Modified tracked files cover fork wiring and the transaction/EVM touchpoints:
`GenesisConfigOptions` / `JsonGenesisConfigOptions` / `StubGenesisConfigOptions` (`bogotaTime`,
`eip<NNNN>Time`), `MilestoneDefinitions` (BOGOTA milestone), `MainnetProtocolSpecs.bogotaDefinition`,
`MainnetEVMs.bogota`, `EvmSpec.bogota`, `MainnetPrecompiledContractRegistries`,
`ECRECPrecompiledContract` (8151 restricted mode), `FrontierGasCalculator`, `MessageFrame`,
`Transaction` / `TransactionType` / `TransactionDecoder` / `TransactionEncoder`,
`MainnetTransactionProcessor`, `MainnetTransactionValidator`, `PendingTransaction`, and the JSON-RPC
transaction result classes.

## Per-EIP status

| EIP | Status | Evidence in this directory |
|---|---|---|
| 8141 Frame transactions | **in progress** | Frame-tx stack written 2026-12-06 (untracked). Not compiled and not tested after it was added. |
| 8250 Keyed nonces | **in progress** | `nonceKeys` fields only, inside `FrameTransaction` and its encoder/decoder. No nonce-manager contract or pool selection logic. |
| 8272 Recent roots | **partial** | `RecentRoots` helper + 9 tests cross-checked against Geth vectors; on-chain write/verify path blocked on 8141. |
| 7906 Transaction assertions | **partial** | `TxTraceOperation`, `EventDataCopyOperation`; gating on ASSERT frames is unverified. |
| 8151 Restricted ecRecover | implemented | `ECRECPrecompiledContract` restricted mode with EIP-8038 code-check gas; 6 tests. |
| 8298 SETCODEFROM | implemented | `SetCodeFromOperation` with the Geth-matching gas table; 7 tests. |

## Verification evidence

Last recorded green runs (2026-12-05, recorded in
`../erigon/untracked/HEGOTA_FIVE_CLIENT_FINAL_REPORT.md`):

- `./gradlew :evm:compileJava :ethereum:core:compileJava` — BUILD SUCCESSFUL
- `./gradlew :config:compileJava` — BUILD SUCCESSFUL
- `:evm:test` `SetCodeFromOperationTest` 7/7, `RecentRootsTest` 9/9, `ECRECPrecompiledContractEip8151Test` 6/6
- `:config:test` `GenesisConfigOptionsTest` 57/57
- `:ethereum:core:test` `ProtocolScheduleBuilderTest` 10/10

These runs **predate** the frame-tx stack added on 2026-12-06, so the current tree has never been
built as a whole. Toolchain used locally: Gradle 9.3.1 with JDK 21
(`/home/tanmay/toolchains/jdk-21.0.13.1+2`).

## Remaining work

1. Compile the tree with the frame-tx stack and fix the resulting errors.
2. Complete 8250 keyed-nonce selection (nonce manager contract, pool admission, nonce lookup).
3. Complete 7906 ASSERT-frame semantics on top of 8141.
4. Wire the 8272 on-chain path once 8141 exists.
5. Set Apothem (Chain ID 51) activation timestamps — none are set anywhere, and none were invented.
