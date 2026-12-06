# ERIGON 6-EIP PHASE 1 AUDIT — Hegotá/Bogotá EIPs

**Scope:** Investigation and planning only. No source code, configuration, or test files were modified. No builds or test executions were performed; all findings are from code reading, Git history, and upstream documentation.

**Audit repository:** `/home/tanmay/erigon-hegota-audit`
- Remote: `https://github.com/erigontech/erigon` (verified via `git remote -v`)
- Branch: `main` (single-branch clone)
- HEAD: `087aa1c5b637215511b34f7fd402b2922af1568b` (2026-11-12 07:06:14 UTC)
- `go.mod`: `module github.com/erigontech/erigon`, `go 1.26.8`

**Protected repository:** `/home/tanmay/xdc-fix-work/go-ethereum` was never entered, listed, read, or touched by any Git command. The XDC Geth EIP worktrees under `/home/tanmay/xdc-fix-work/*` (frame-tx-8141, frame-tx-8250, eip-8272-recent-roots, eip-7906-assertions, eip-8151-ecrecover, eip-8298-setcodefrom, cross-client-*) were likewise not accessed.

**Spec sources (fetched 2026-11-12):**
- Current drafts: https://eips.ethereum.org/EIPS/eip-{8141,8250,8272,7906,8151,8298}
- Bogota devnet-1 pins (per ethpandaops notes and Erigon commit `2e2fea3e29`): EIP-8141 @ `af3a7802`, EIP-8250 @ `e3285064`, EIP-8272 @ `5e32ce9a`, EIP-7906 @ `4be9e59f`
- Bogota devnet-1 coordination page: https://notes.ethereum.org/@ethpandaops/bogota-devnet-1

---

## 1. Executive Summary

Erigon `main` already contains a substantial, merged implementation of the frame-transaction core:

| EIP | Title | Status on Erigon `main` |
| --- | --- | --- |
| EIP-8141 | Frame Transactions | **IMPLEMENTED** (at Bogota devnet-1 pinned spec level; current eips.ethereum.org draft has drifted) |
| EIP-8250 | Keyed Nonces | **IMPLEMENTED** (same pin; deltas vs current draft documented in §4) |
| EIP-8272 | Recent Roots | **NOT IMPLEMENTED** on main; open draft PR #25515 |
| EIP-7906 | Transaction Assertions | **NOT IMPLEMENTED** on main; open draft PR #25602; its devnet fixtures currently fail under explicit CI failure budgets |
| EIP-8151 | Account-Code-Restricted ecRecover | **NOT IMPLEMENTED**; no upstream Erigon work found |
| EIP-8298 | SETCODEFROM | **NOT IMPLEMENTED**; no upstream Erigon work found; explicitly out of Bogota devnet-1 scope |

Key facts:
- The merged implementation (PR #25243, commit `2e2fea3e29`, 2026-11-04) replaced Erigon's experimental RIP-7560 AA path with type-`0x06` frame transactions plus EIP-8250 keyed nonces, activated at the chain's **Bogota** fork (`BogotaTime` / `IsBogota`). "Hegota" appears only in one Engine API commit message (`6c6d95d952`); the code-level fork identifier is uniformly **Bogota**.
- The fork is **not enabled by any shipped chain spec** (no `bogotaTime` in any `execution/chain/spec/chainspecs/*.json`); it exists only in test forks (`execution/tests/testforks/forks.go:220-225`).
- All consensus prerequisites already exist on main: EIP-8037 two-dimensional gas, EIP-8038 gas reprice, EIP-7843 `SLOTNUM`, EIP-2780, EIP-7976 calldata floor, EIP-7825 tx gas cap, EIP-7928 block access list (header field + recording path).
- The most important Phase 2 decision is the **target spec revision**: merged code tracks the devnet-1 pins; the live drafts of EIP-8141/8250/7906 have since changed in consensus-visible ways (fee model, legacy-nonce encoding, single-use keys, 7906 naming/opcode map).

---

## 2. Erigon Architecture Overview

Relevant layout of this Erigon tree (Erigon 3.x structure):

| Component | Location | Role for this audit |
| --- | --- | --- |
| Transaction model | `execution/types/` | `transaction.go` (type registry; `FrameTxType = 6` at line 56; parser case at line 260), `frame_transaction.go`, `frame_receipt.go`, `receipt.go` |
| Chain / fork config | `execution/chain/chain_config.go` | `BogotaTime` field (line 81), `IsBogota(time)` (403-405), fork ordering check vs `amsterdamTime` (641), `Rules` struct with `IsBogota` (939) |
| EVM interpreter | `execution/vm/` | `jump_table.go` (fork instruction sets), `interpreter.go` (`jumpTable()` fork switch at ~457), `opcodes.go` (opcode constants), `instructions.go` + `frame_instructions.go` (implementations), `evm.go` (call paths, `FrameContext` field at line 82), `contracts.go` (precompiles), `eips.go` (fork-scoped opcode enablers) |
| State transition / protocol | `execution/protocol/` | `TxnExecutor` (per-transaction state transition), `frame_transaction.go` (frame sequencing + fee settlement), `frame_validation.go` (public-mempool prefix policy), `mdgas/` (two-dimensional gas), `params/protocol.go` (consensus constants) |
| Intra-block state | `execution/state/` | `IntraBlockState` (journaled state; `GetCode` :822, `GetCodeHash` :920, `SetCode` :1637, `SetCodeByHash` :457), `frame_context.go` (frame-scoped approval/gas context) |
| Transaction pool | `txnprovider/txpool/` | `pool.go`, `pool_txn_parser.go` (`FrameTxnType = 6` at :43; parse case :141), `frame_transactions.go` (validation, admission, reservations, invalidation), `frame_remote.go` (remote-tx worker), `fetch.go` (:183 wires prefix rejection) |
| Engine API | `execution/engineapi/` | `engine_server.go` (:1500 Bogota gate for `engine_getInclusionListV1`), `engine_api_methods.go` (:308 references `engine/bogota.md`) |
| RPC | `rpc/ethapi/`, `rpc/jsonrpc/` | frame tx JSON (`api.go` :937-938), receipts generator, frame-aware tracing |
| Execution-stage tests / EEST | `execution/tests/`, `tools/eest-spec-shards.yml`, `tools/run-eest-spec-test.sh` | in-tree integration tests + execution-spec-tests shard configuration |

Fork ladder in the EVM (`execution/vm/jump_table.go`):
- `newOsakaInstructionSet` (129) → `newAmsterdamInstructionSet` (119: adds EIP-8024 DUPN/SWAPN/EXCHANGE, EIP-7843 SLOTNUM, EIP-8037 state-gas, EIP-8038 reprice) → `newBogotaInstructionSet` (106-117: adds `APPROVE`, `TXPARAM`, `FRAMEDATALOAD`, `FRAMEDATACOPY`, `FRAMEPARAM`, `SIGPARAM`, `SIGDATACOPY`).
- `Rules.IsBogota` derives from `Config.IsBogota(header.Time)` (`execution/vm/evmtypes/rules.go:48`).

---

## 3. EIP-8141 Audit — Frame Transactions

**Status: IMPLEMENTED** (merged, at Bogota devnet-1 pinned revision `af3a7802`; activation-gated by `IsBogota`).

### What the spec requires (devnet-1 pin, af3a7802)
Type-`0x06` EIP-2718 transaction `[chain_id, nonce, sender, frames, signatures, fees, blob_versioned_hashes]` with `fees = [max_priority_fee_per_gas, max_fee_per_gas, max_fee_per_blob_gas]`; frames `[mode, flags, target, limits[execution,state], value, data]`; modes DEFAULT/VERIFY/SENDER; `APPROVE (0xaa)`; introspection `TXPARAM/FRAMEDATALOAD/FRAMEDATACOPY/FRAMEPARAM/SIGPARAM/SIGDATACOPY (0xb0-0xb5)`; two-dimensional gas; per-frame receipts with `payer`; signature schemes ARBITRARY/SECP256K1/P256; default-code EOA path; expiry verifier at `0x81413f0cF12e9b6a49B1D0439E081c577D57FfFf`; mempool validation-prefix policy.

### Evidence in Erigon
- **Type + validation:** `execution/types/frame_transaction.go` — `FrameTransaction` struct (lines 103-114), `Frame` (75-82), `FrameSignature` (86-91), `FrameFees{TipCap,FeeCap,BlobFeeCap}` (93-97), mode/flag constants (43-56), `FrameExpiryVerifier` address (69), static `Validate()` (212-264: frame count 1..64, mode/flags bounds, value-only-in-SENDER, approval-scope target rule, atomic-batch structure, expiry-frame rules, blob hash version check, EIP-7825 cap via `params.MaxTxnGasLimit`), `validateSignatures()` incl. P256 via `common/crypto/secp256r1` (266-312), `SigningHash()` (591-603).
- **Execution:** `execution/protocol/frame_transaction.go` — `executeFrameTransaction` (40-288): `IsBogota` gate (42), nonce checks (53-91), fee-cap checks (92-101), `maxCost` reservation (105-116), EIP-2929 prepare (117), per-frame loop with sender-approval gate (162-164), atomic-batch rollback (165-167, 211-230), VERIFY-failure-invalidates rule (196-198), transient-storage reset between frames (168), payer check (232-234), settlement with EIP-3529 refund quotient, EIP-7976 floor and EIP-7778-style "refund does not free block capacity" (241-276), `ExecutionResult` with `Payer` + `FrameReceipts` (278-283).
- **EVM:** `execution/vm/frame_transaction.go` — `FrameEntryPoint = 0xaa` (36), `opApprove` (42-56; exceptional halt outside frame txs via `ErrFrameContext`), `approveFrame` (60-103; scope check, single-approval rules, balance check, nonce consumption, `maxCost` debit), `ExecuteTransactionFrame` (163-271; entry access charge, value transfer, precompile dispatch, default-code path for empty-code VERIFY frames checking `SECP256K1` signature index 0/1 by scope at 225-244, EIP-7702 delegation resolution, VERIFY→`StaticCall` / others→`Call`).
- **Opcodes:** `execution/vm/opcodes.go` (APPROVE=0xaa :114; TXPARAM..SIGDATACOPY=0xb0..0xb5 :117-122), wired in `newBogotaInstructionSet` (`jump_table.go:106-117`), implementations in `frame_instructions.go` (gas costs match spec: TXPARAM 2, FRAMEDATALOAD 3, copies priced like CALLDATACOPY).
- **Frame context / state-gas journaling:** `execution/state/frame_context.go` — `FrameContext` (30-48), journaled `ChargeStateGas` (92-100), `SetApproval` (102-109), cross-frame storage-charge ownership + refills (111-145), journaled transient-storage reset (80-86).
- **Intrinsic gas:** `execution/protocol/mdgas/intrinsic_gas.go` — `CalcFrameIntrinsicGas` (64-73) using `params.FrameIntrinsicGas=12000`, `FrameOverheadGas=475` (`params/protocol.go:44-45`).
- **Receipts:** `execution/types/frame_receipt.go` — consensus RLP `[cumulative_gas_used, payer, [frame receipts]]` (32-36), aggregate status/log derivation (38-57), JSON (85-127).
- **Mempool policy:** `execution/protocol/frame_validation.go` — `ValidateFrameTransaction` simulation (94-137), recognized prefixes (139-199: optional expiry frame, optional deploy frame, `self_verify`, or `only_verify`+`pay`), `MAX_VERIFY_GAS=100_000` / `MAX_VERIFY_STATE_GAS=500_000` (76-79), exact expiry-verifier bytecode match (83), banned-opcode tracer incl. TIMESTAMP exception only for the canonical expiry frame (288-355), dependency tracking, creation-nonce bounds, payer balance reservation; pool-side enforcement in `txnprovider/txpool/frame_transactions.go` (admission `checkFrameSender` :406, `checkFrameReservation` :440, invalidation `invalidateFrames` :572, revalidation `revalidateFrames` :669).
- **Networking/RPC:** pool parser (`pool_txn_parser.go:43,141,235`), blob wrapper support, remote frame worker (`frame_remote.go`), RPC JSON (`rpc/ethapi/api.go:937`), receipts and tracers (synthetic root call, `protocol/frame_transaction.go:140-151`; documented in `llms-full.txt`).
- **Engine API:** `engine_getInclusionListV1` gated on `IsBogota` (`engine_server.go:1500`).

### Deltas vs the CURRENT live EIP-8141 draft (as of 2026-11-12)
1. **Fee model:** live draft replaced the three per-gas caps with an aggregate `max_fee` budget (`fees = [max_fee, max_priority_fee_per_gas]`, `max_cost` computed from including-block base fees). Erigon implements the pinned 3-field model end-to-end (type, RLP, `AsMessage` 459-484, settlement).
2. **Signature hash:** live draft elides empty-`msg` signature bytes **but commits to their byte length**; Erigon sets them to `nil` (`SigningHash`, 594-599). Different hash → consensus-incompatible across revisions.
3. **TXPARAM map:** live draft skips `0x05/0x06`; Erigon returns `BLOB_FEE_CAP` (0x05) and `MAX_COST` (0x06) (`frame_instructions.go:49-52`).

### Tests
In-tree: `execution/types/frame_transaction_test.go` (23 test funcs), `execution/protocol/frame_transaction_test.go` (27), `frame_introspection_test.go`, `frame_validation_test.go` (~15), `execution/tests/frame_transaction_test.go` (8 integration tests incl. `TestFrameTransactionInsertChain`, `TestFrameValidationAtBogotaActivation`), `txnprovider/txpool/frame_transactions_test.go` (62), `frame_remote_test.go`, `rpc/jsonrpc/frame_tracing_test.go`, `rpc/ethapi/frame_transaction_test.go`. EEST: devnet shards run `tests-bogota-devnet@v1.1.1` with failure budgets attributed entirely to EIP-7906 (see §11). 17 transaction-fixture failures are documented upstream gas-expectation mismatches, not implementation bugs (commit message of `2e2fea3e29`).

---

## 4. EIP-8250 Audit — Keyed Nonces for Frame Transactions

**Status: IMPLEMENTED** (merged with #25243, at devnet-1 pin `e3285064`).

### Spec requirements (devnet-1 pin)
Replace `nonce` with `(nonce_keys, nonce_seq)`; `nonce_keys == [0]` aliases the legacy account nonce; 1..16 strictly-increasing keys; per-key sequence in `NONCE_MANAGER` (`0x8250968C12e01A19d6F667b9B2F3b3A4d0e51cB7`) at slot `keccak256(pad32(sender) || key)`; per-non-zero-key `KEYED_NONCE_ACCESS_COST = 12100` in intrinsic gas and calldata floor; first-use state gas `97920`; nonce consumption at payment approval; TXPARAM additions `0x0D..0x10`; manager predeployed via genesis/keyless deploy, not installed by the fork.

### Evidence in Erigon
- Type: `NonceKeys []uint256.Int` + `Nonce uint64` fields (`execution/types/frame_transaction.go:106-107`); `FrameNonceManager` address (:71, matches spec); `FrameMaxNonceKeys = 16` (:55); `validateNonceKeys()` (493-506: count 1..16, strictly increasing, zero key only alone); `UsesLegacyNonce()` = `[0]` sentinel (510-512, matches pin); `FrameNonceSlot()` (514-519, exact spec formula); `NonceKeysHash()` fixed-width commitment (523-530).
- Intrinsic gas: `CalcFrameIntrinsicGas` charges `KeyedNoncesLen * (ColdStorageAccessCostEIP8038 + StorageWriteCostEIP8038)` = 2100+10000 = 12,100 per key (`mdgas/intrinsic_gas.go:66`), incl. in floor (:71); nonce RLP bytes priced as calldata (`frame_transaction.go:400-419`).
- Validity + consumption: legacy path compares account nonce, keyed path compares every manager slot (`protocol/frame_transaction.go:57-91`); manager must pre-exist (:63-69, with comment explaining the replay risk otherwise); consumption writes `tx.Nonce+1` to all selected slots at payment approval with first-use state gas `params.StateGasPerStorageSet` = 64*1530 = 97,920 (`vm/frame_transaction.go:105-158`; `params/protocol.go:227,234`).
- Introspection: TXPARAM `0x0D` LEGACY_NONCE, `0x0E` NONCE_KEY_COUNT, `0x0F` NONCE_KEYS_HASH, `0x10` NONCE_KEY_0 (`frame_instructions.go:66-74`).
- Pool: replacement requires identical `(nonce, nonce_keys)` (`txnprovider/txpool/frame_transactions.go:406-420`); keyed txs add the nonce manager as an invalidation dependency (`protocol/frame_validation.go:110-113`).

### Deltas vs the CURRENT live EIP-8250 draft
1. Live draft: `nonce_keys == []` selects the legacy nonce; Erigon/devnet-1: `[0]` sentinel (empty list is rejected at `validateNonceKeys`). Encoding-level consensus difference.
2. Live draft: `nonce_seq == MAX_NONCE_SEQ (2^64-1)` = single-use keys (validity requires unused; consumption exhausts). Erigon rejects `tx.Nonce == math.MaxUint64` outright (`protocol/frame_transaction.go:57-59`, `ErrNonceMax`) — safe against the `nonce+1` overflow, but no single-use semantics.
3. Live draft exempts `nonce_seq` from data pricing when single-use; N/A under (2).
4. Upstream spec skew noted: the live EIP-8250 payload section still shows 3 fee fields while live EIP-8141 moved to 2 — upstream revisions are not mutually consistent today.

---

## 5. EIP-8272 Audit — Recent Roots for Frame Transactions

**Status: NOT IMPLEMENTED** on main (open upstream draft PR #25515).

### Evidence of absence
- No occurrence of `RECENT_ROOT_ADDRESS` (`0x8272D9679689Ea2f307140CdF9002D27dC00Ffff`), `RecentRoot`, or the entry/storage-key derivation anywhere in Go code (searched `execution/`, `txnprovider/`).
- No canonical recent-root verifier frame handling in the mempool prefix validator; `SLOTNUM` is currently **banned** during validation-prefix simulation (`execution/protocol/frame_validation.go:297`), so an 8272 verifier frame would be rejected by the public pool today.
- No chainspec/genesis predeploy wiring.

### What exists that it builds on
- EIP-7843 `SLOTNUM` (0x4b): implemented — `execution/vm/opcodes.go:111`, `instructions.go:794-795`, enabled in the Amsterdam set (`jump_table.go:122`), block context field `evmtypes.SlotNumber` (`evmtypes.go:54`). (8272 requires clients to source `current_slot` from EIP-7843, which Erigon already plumbs.)
- Frame validation-prefix machinery and dependency-indexed invalidation (§3), which is exactly where the 8272 canonical VERIFY frame must be admitted.

### Upstream state
- PR **#25515** "protocol, txpool: implement EIP-8272 recent roots" (open, draft, 145 commits, targets main, devnet-1 pin `5e32ce9a`). Per its description and review threads: adds public-pool handling; open review findings around head-selection/stale-view handling, activation transitions across reorgs, and gossip buffering.
- Issue #25241 notes "the recent-root consensus fixtures already pass" — expected, since the 8272 contract is ordinary EVM bytecode (no new opcode); the hard part is mempool prefix recognition, slot-aware revalidation, and dependency indexing.

### Phase 2 impact
Files: `execution/protocol/frame_validation.go` (recognize canonical verifier frame, allow `SLOTNUM` only for it, record `(source_id, slot)` dependencies), `txnprovider/txpool/frame_transactions.go` (+`frame_remote.go`) (revalidation triggers on slot advance / reorg), `execution/types/` (helper predicates, constants), `execution/protocol/params/protocol.go` (constants), genesis/chainspec predeploy for devnets, tests. No EVM opcode changes needed.

---

## 6. EIP-7906 Audit — Transaction Assertions via State Diff Opcode

**Status: NOT IMPLEMENTED** on main (open upstream draft PR #25602; its devnet fixtures fail under explicit CI budgets).

### Evidence of absence
- No `ASSERT` (or devnet-1 `POST_TX`) frame mode: `Frame` modes are `FrameDefault/FrameVerify/FrameSender` only, and `Validate()` rejects `Mode > FrameSender` (`execution/types/frame_transaction.go:43-47, 233`).
- No `TXTRACE`/`TXDIFF`/`EVENTDATACOPY` opcodes: `execution/vm/opcodes.go` defines nothing past `SIGDATACOPY` (0xb5); no 0xb6/0xb7.
- `tools/eest-spec-shards.yml`: devnet shards carry `max-allowed-failures: 274` (statetests) and `279` (blocktests/enginextests) annotated `# EIP-7906: .../issues/25241` (lines 57, 61, 116, 120, 374, 378). Per issue #25241, **all** measured devnet failures are 7906 cases.
- No transaction state-diff tracking surface in `execution/state/` for opcode consumption (the existing journal is rollback-oriented, not an enumerable diff API).

### Spec notes
- Live draft: new frame mode `ASSERT = 3` (trailing, read-only suffix; failure rolls back the execution body but keeps validation prefix/payment), opcodes `TXTRACE (0xb6)`, `EVENTDATACOPY (0xb7)`.
- Devnet-1 pin (`4be9e59f`, used by PR #25602): named `POST_TX` + `TXDIFF` — naming/shape drift vs the live draft, same class of drift as 8141/8250.
- PR #25602 states an **EIP-8253 prerequisite** (no contract creation over existing storage); no 8253 markers exist in Erigon Go code — flagged for Phase 2.

### Phase 2 impact
Files: `execution/types/frame_transaction.go` (new mode, suffix validity rules), `execution/protocol/frame_transaction.go` (assertion-failure rollback semantics, receipt statuses incl. skipped), `execution/vm/opcodes.go` + `jump_table.go` + new instruction implementations, `execution/state/` (enumerable transaction diff: balance/storage/code/nonce/events), `execution/tracing/` + `rpc/jsonrpc/` (diff/trace surfacing), eest budgets → 0. This is the largest single-EIP engineering item because of the diff-enumeration substrate.

---

## 7. EIP-8151 Audit — Account-Code-Restricted ecRecover

**Status: NOT IMPLEMENTED** (no upstream Erigon work found).

### Evidence of absence
- `execution/vm/contracts.go:283-322`: `ecrecover` is a pure `Run(input []byte) ([]byte, error)` — no state access; the `PrecompiledContract` interface itself is stateless (`contracts.go:63`). No account-code check, no access-list warm/cold charging, fixed `params.EcrecoverGas` (3000).
- No `8151` references in Go code; no related upstream Erigon PR found (GitHub search); spec-side fixtures were merged upstream in `ethereum/execution-specs#3860` (2026-10-22).

### Phase 2 impact
- The precompile must become **state-aware**: either extend the precompile interface/dispatch (`contracts.go`, `evm.go` call paths — precompile invocation at `contracts.go:278` area) or give address `0x01` a special stateful path. Required behavior: after recovery, charge cold/warm account access + code-query fee (EIP-8038 values already in `params/protocol.go`: `ColdAccountAccessCostEIP8038=3000`, `WarmStorageReadCostEIP2929=100`), warm the address, read raw code, return empty output unless code is empty or exactly a 23-byte `0xef0100||address` EIP-7702 delegation indicator; record the read in the EIP-7928 BAL (BAL substrate exists: `types/block.go:114` header field; recording toggled by `vm.Config().NoBAL`, consumed in `protocol/frame_transaction.go:118-120`).
- EIP-7702 delegation detection helpers already exist (`GetDelegatedDesignation`, used in `vm/frame_transaction.go:246`).
- Fork gating: rules flag (Bogota or a dedicated timestamp — open question §16).

---

## 8. EIP-8298 Audit — SETCODEFROM Code Reuse Instruction

**Status: NOT IMPLEMENTED** (no upstream Erigon work found; explicitly out of Bogota devnet-1 scope).

### Evidence of absence
- No `0xa7` opcode in `execution/vm/opcodes.go`; no `SETCODEFROM`/`SetCodeFrom` identifiers anywhere; no code-hash-adoption logic in `execution/state/`.
- All prerequisites **are** present: EIP-3607 (sender-with-code rejection), EIP-6780 (created-in-tx tracking used by SELFDESTRUCT semantics), EIP-7702, EIP-7928 BAL, EIP-8037/8038 (gas constants incl. `AccountWriteCostEIP8038=9000`).

### Phase 2 impact
- New opcode `SETCODEFROM (0xa7)` in `opcodes.go`/`jump_table.go` + implementation touching: source validity rules (exists, non-empty code hash, non-`0xEF` code, not created in current tx), static-context halt, system-contract (`0xff…fffe`) halt, gas per EIP-8038 components, warm/cold source access, BAL recording.
- State layer: set current account's code **hash** without a code write. Erigon stores code by hash (`IntraBlockState.SetCodeByHash`/`CodeByHash` indirection, `execution/state/intra_block_state.go:457`; `GetCodeHash` :920; `SetCode` :1637) — adoption semantics must guarantee the referenced bytecode remains available (code-store retention/GC, snapshots, reorgs).
- Contract-creation completion changes: if the created account's code hash is non-empty after initcode, skip return-data install and code-deposit gas (`CREATE`/`CREATE2` paths in `execution/vm/`), plus interaction with traces/`eth_call` reporting.
- Companion interaction with EIP-8151 (8298's security section) and with EIP-7906 (code changes must surface in the transaction diff).

---

## 9. Dependency Matrix

| EIP | Spec `requires` | Status of prerequisites in Erigon main |
| --- | --- | --- |
| 8141 | 1559, 2718, 2780, 3529, 3607, 4844, 7594, 7702, 7708, 7778, 7825, 7976, 8037 | All present (8037/8038/7843 in Amsterdam instruction set, `jump_table.go:119-127`; 2780 constants `params/protocol.go:258-261`; 7825 cap :33; 7976 floor in `mdgas/intrinsic_gas.go`; 7778 semantics in settlement `protocol/frame_transaction.go:245-251`) |
| 8250 | 7928, 7976, 8037, 8038, **8141** | All present incl. 8141 (merged) and 7928 BAL (`types/block.go:114`; recording paths) |
| 8272 | 7843, **8141** | Present (SLOTNUM; frame txs) |
| 7906 | 2929, **8141** (+ EIP-8253 soft prerequisite per PR #25602) | 2929/8141 present; **8253 absent** |
| 8151 | 3607, 7702, 8038 (+7928 BAL interaction) | All present |
| 8298 | 3607, 6780, 7702, 7928, 8037, 8038 | All present |

Inter-EIP dependencies among the six:
- 8250 → 8141 (hard; payload + approval hook).
- 8272 → 8141 (hard; canonical VERIFY frame + mempool prefix).
- 7906 → 8141 (hard; new frame mode + tx-level diff).
- 8151 → none of the other five (companion relationship **from** 8298's security considerations).
- 8298 → none of the other five; interacts with 7906 (code changes in diffs) and 8151 (migration path for ECDSA disablement).

---

## 10. Source File and Function Impact Matrix (Phase 2)

| EIP | Files likely to change | Key functions/types |
| --- | --- | --- |
| 8141 re-alignment (if targeting live draft) | `execution/types/frame_transaction.go`, `execution/protocol/frame_transaction.go`, `execution/vm/frame_instructions.go`, `execution/protocol/mdgas/intrinsic_gas.go`, `txnprovider/txpool/frame_transactions.go`, RPC marshal/unmarshal | `FrameFees`, `SigningHash`, `Validate`, `executeFrameTransaction` settlement, `opTxParam` map, pool reservation math |
| 8250 re-alignment | same core files | `validateNonceKeys` (empty-list legacy), single-use `MAX_NONCE_SEQ` semantics, `ErrNonceMax` removal/adjustment, `consumeFrameNonce` |
| 8272 | `execution/protocol/frame_validation.go`, `txnprovider/txpool/frame_transactions.go`, `frame_remote.go`, `execution/types/frame_transaction.go`, `params/protocol.go`, devnet genesis/chainspec | prefix recognition, `SLOTNUM` exception, root-dependency invalidation/revalidation |
| 7906 | `execution/types/frame_transaction.go`, `execution/protocol/frame_transaction.go`, `execution/vm/{opcodes,jump_table}.go` + new instructions, `execution/state/` diff substrate, `execution/tracing/`, `rpc/jsonrpc/`, `tools/eest-spec-shards.yml` | new frame mode, assertion rollback, `TXTRACE`/`EVENTDATACOPY` (or devnet-1 `TXDIFF`), tx-diff enumeration |
| 8151 | `execution/vm/contracts.go`, `execution/vm/evm.go` (precompile dispatch), `params/protocol.go`, possibly `execution/state/` BAL hooks | `ecrecover.Run` → stateful path; gas 6100 cold / 3200 warm; raw-code check; BAL read record |
| 8298 | `execution/vm/{opcodes,jump_table,instructions...}.go`, `execution/state/intra_block_state.go` (code-hash adoption), creation paths in `execution/vm/`, `params/protocol.go` | new 0xa7 handler; `GetCodeHash`/code-store retention; creation completion skip of code deposit |

Fork activation: all six currently conceptually ride `BogotaTime`/`IsBogota` (`execution/chain/chain_config.go:81,403-405,939`; `execution/vm/evmtypes/rules.go:48`). Whether 8151/8298 get their own fork flag is an open question (§16).

---

## 11. Existing Test Coverage

- Unit: `execution/types/frame_transaction_test.go` (23), `execution/protocol/frame_transaction_test.go` (27), `execution/protocol/frame_validation_test.go` (~15), `execution/protocol/frame_introspection_test.go`, `execution/protocol/mdgas/*_test.go`, `txnprovider/txpool/frame_transactions_test.go` (62) + `frame_remote_test.go`, `rpc/ethapi/frame_transaction_test.go`, `rpc/jsonrpc/frame_tracing_test.go` + receipts tests, engine API Bogota gate tests (`engine_server_test.go`).
- Integration: `execution/tests/frame_transaction_test.go` (8, incl. activation-boundary and insert-chain), `execution/tests/frame_pool_test.go`.
- EEST: `tools/eest-spec-shards.yml` + `tools/run-eest-spec-test.sh`, fixtures pinned to `tests-bogota-devnet@v1.1.1`; devnet shards with 274/279 failure budgets (all attributed to EIP-7906); Hive Bogota budgets per #25241.
- Fork configs: `execution/tests/testforks/forks.go:220-225` (`AmsterdamToBogotaAtTime15k`, `Bogota`).

## 12. Missing Test Coverage

- EIP-8272: nothing on main (pool prefix recognition, slot-window expiry, reorg invalidation, SLOTNUM-gating).
- EIP-7906: the entire surface (currently the 274/279 budgeted failures); budgets must go to zero after implementation.
- EIP-8151: none in-tree; upstream EEST fixtures exist post-`v1.1.1` pin (`execution-specs#3860`) — fixture refresh needed.
- EIP-8298: none anywhere (no devnet, no fixtures yet).
- Spec-drift re-alignment vectors for 8141/8250 if the live drafts are targeted (fee model, sig-hash length commitment, `[]` vs `[0]`, single-use keys).

## 13. Security and Compatibility Risks

1. **Spec drift is consensus-critical.** The merged code implements devnet-1 pins; live drafts differ in hash- and gas-visible behavior. Phase 2 must pin a target revision before touching code.
2. **Nonce-manager predeploy.** Keyed txs require the manager account to exist; Erigon rejects keyed txs otherwise (`protocol/frame_transaction.go:63-69`) — devnet genesis must include it (devnet-1 does).
3. **ecrecover statefulness (8151)** breaks precompile purity assumptions (parallel execution, tracers, L2 fault proofs per the EIP's own security section) and changes gas costs — `staticcall(3000, 1, …)` patterns break post-fork.
4. **SETCODEFROM (8298)** breaks deployed-code immutability assumptions: code-by-hash storage/retention, caches, `eth_getCode`, tracers, and Erigon's parallel execution (`VersionMap`) must be audited.
5. **7906 diff enumeration** is a memory/performance surface; assertion OOG must equal assertion failure.
6. **Mempool DoS:** bounded by `MAX_VERIFY_GAS` today; 8272 adds slot-advance revalidation triggers and root-dependency indexing (the open review findings on PR #25515 concern exactly this area).
7. **Cross-client:** Erigon is not yet listed on bogota-devnet-1 (geth/reth/ethrex pass all four EIPs; besu lacks 8250 access cost and 8272/7906; nethermind has APPROVE edge cases in review).

## 14. Recommended Implementation Order

0. **Decide the target spec revision** (devnet-1 pins vs live drafts) and, if needed, re-align 8141/8250 first — every other EIP builds on the frame core.
1. **EIP-8272** (complete/land upstream draft PR #25515) — mempool-only extension of the frame core.
2. **EIP-7906** (complete/land #25602, stacked on 8272) — largest execution-side item; resolve the EIP-8253 prerequisite question first.
3. **EIP-8151** — independent, small surface, consensus-critical; can proceed in parallel with 1-2 by a separate workstream (different files).
4. **EIP-8298** — independent; schedule after 8151 (companion semantics) and coordinate with 7906's diff surface.

## 15. Phase 2 Implementation Roadmap

- **Workstream A (frame core):** re-baseline 8141/8250 to the chosen spec revision → 8272 → 7906. Sequential, same files.
- **Workstream B (account-code EIPs, parallel-safe):** 8151 (precompile interface + gas + BAL) → 8298 (opcode + code adoption + creation paths). Independent of A except shared fork-config and shared `execution/vm` files — coordinate merges.
- **Workstream C (test/infra):** fixture refresh (`tests-bogota-devnet` ≥ version covering 8151/8298 when available), zero-out 7906 budgets, Hive Bogota runs, devnet participation (Erigon is not on devnet-1 yet), chainspec/devnet genesis with the three predeploys.

## 16. Unverified Areas and Open Questions

1. Target spec revision for Phase 2 (devnet-1 pins vs live drafts of 8141/8250/7906) — **must be answered before implementation**.
2. Fork naming/mapping: task and XDC docs say "Hegotá"; Erigon code says "Bogota". Confirm whether Hegotá is the XDC bundle name mapping onto Erigon's Bogota fork gate, or whether a separate fork timestamp is expected for 8151/8298.
3. Whether to port/complete upstream draft PRs #25515/#25602 or reimplement; both carry unresolved review findings.
4. EEST fixture release covering 8151/8298 (8298 has no devnet coverage yet); upstream spec skew between live 8141 (2 fee fields) and live 8250 (3 fee fields) payload sections.
5. EIP-8253 (creation-over-existing-storage) — required by PR #25602's design; not present on main; inclusion decision pending.
6. Exact Bogota-level behavior of EIP-7708 transfer logs within frames was not line-by-line verified (7708 exists in-tree; referenced by `params/protocol.go:259` and state tests).
7. No builds or test runs were performed (audit-only phase); test counts quoted are from CI configuration and the merged PR's own reported numbers, not from local execution.

## 17. Final Compatibility Summary

| EIP | Classification | Notes |
| --- | --- | --- |
| EIP-8141 Frame Transactions | **IMPLEMENTED** | Merged (#25243), `IsBogota`-gated, devnet-1 pin; re-alignment vs live draft pending |
| EIP-8250 Keyed Nonces | **IMPLEMENTED** | Same pin; `[0]`-sentinel + no single-use semantics vs live draft |
| EIP-8272 Recent Roots | **NOT IMPLEMENTED** | Draft PR #25515; prerequisites (8141, SLOTNUM) in place |
| EIP-7906 Transaction Assertions | **NOT IMPLEMENTED** | Draft PR #25602; all devnet fixtures currently budget-fail |
| EIP-8151 Restricted ecRecover | **NOT IMPLEMENTED** | No upstream Erigon work; stateless precompile interface must change |
| EIP-8298 SETCODEFROM | **NOT IMPLEMENTED** | No upstream work; all prerequisites present |

---
*Audit performed 2026-11-12 against `/home/tanmay/erigon-hegota-audit` @ `087aa1c5b6`. Evidence: repository code, Git history, eips.ethereum.org (live drafts), pinned EIPs-repo revisions, ethpandaops bogota-devnet-1 notes, erigontech/erigon PRs #25243/#25515/#25602 and issue #25241, ethereum/execution-specs#3860.*
