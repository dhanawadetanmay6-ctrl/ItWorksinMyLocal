# Aryan EIP Security Audit: Final Verification Report

Date: 2026-12-04

## Scope

Independent verification, repair, and regression testing of the 11 findings from
Aryan's EIP security audit covering:

- EIP-8141 frame transactions
- EIP-8250 keyed nonces
- EIP-8272 recent roots

The review also covered the integrated EIP-7906 ASSERT, EIP-8151, and EIP-8298
code paths where they intersect the audited EIPs.

## Repository and environment

| Item | Value |
| --- | --- |
| Repository | `/home/tanmay/xdc-fix-work/geth-six-eips` |
| Base commit | `b45b2bc48d3c6be29700b5579f4a2defe3c3def2` |
| Base branch | `feat/xdc-hegota-six-eips` |
| Audit branch | `fix/aryan-eip-audit-findings` |
| Go toolchain | `go1.26.8 linux/amd64` |
| Spec snapshots | `/home/tanmay/xdc-fix-work/eip-8141-spec-snapshot.md`, `/home/tanmay/xdc-fix-work/eip-8272-spec-snapshot.md` |

The source bundle named in the task, `/tmp/opencode/eip_review_bundle/`, was not
present on this machine. No Aryan report file or audit patch series was found.
Verification therefore used the canonical integrated worktree above as the
authoritative source. The finding descriptions below are reconstructed from the
task brief; every disposition is backed by direct code and test evidence in the
current tree.

## Executive summary

All 11 findings were checked against the integrated tree. The tree is
substantially newer than the legacy port the original audit reviewed, so most
findings were already fixed.

| Outcome | Count | Findings |
| --- | --- | --- |
| Already fixed / design superseded | 7 | F-01, F-03, F-05, F-06, F-07, F-08, F-10 |
| Additional edge-case fixes made in this review | 2 | F-02, F-04 |
| Partially mitigated with a documented blocker | 1 | F-09 |
| Intentional policy, documented and tested | 1 | F-11 |

No Critical or High finding remains open. The only open item is the public-mempool
admission path for blob-carrying frame transactions (F-09), which is gated
conservatively while blob sidecar/blobpool support is designed; block execution
and receipt accounting for such transactions are now consistent.

## Findings

### F-01 Critical: signature-hash elision and intrinsic-gas mismatch

Status: already fixed.

Verification:

- `FrameTx.sigHashPayload()` elides the raw bytes of signatures with an empty
  `msg` and commits only their length. Length changes alter the signature hash;
  same-length byte changes do not. See `core/types/tx_frame.go:523`.
- `FrameTx.IntrinsicGas()` prices those elided bytes uniformly using the calldata
  floor token rate, so an attacker cannot make the committed hash cheap while
  retaining large uncharged signature bytes. See `core/types/tx_frame.go:840`.
- Explicit-`msg` signatures are committed in full.

Regression tests:

- `TestFrameTxSigHashElision` in `core/types/tx_frame_test.go:149`.
- `TestFrameTxIntrinsicGas` in `core/types/tx_frame_test.go:265`.

### F-02 Critical: APPROVE and atomic-batch interaction

Status: fixed, with one additional edge-case fix in this review.

Verification:

- Static validation rejects approval-scope flags on every frame of an atomic
  batch, including the terminating frame that carries no `ATOMIC_BATCH_FLAG` but
  follows a flagged frame. See `core/types/tx_frame.go:721`.
- Approval context (`SenderApproved`, `Payer`, `PayerSet`) and frame receipt state
  gas are journaled, so a batch rollback restores the batch-entry approval
  context instead of leaking an approval from inside the batch. See
  `core/state/statedb_frame.go:166` (journaled at 170).
- Additional defect found and fixed: when the failing frame was the batch
  terminator, `unrollBatch` incorrectly marked the first frame after the batch as
  skipped. That frame is outside the failed batch and must execute. The guard
  is in `core/frame_transition.go:616` (function at 607).

Regression tests:

- `TestFrameTxAtomicBatch` in `core/frame_tx_test.go:475`.
- New `TestFrameTxAtomicBatchTerminatorFailure` in `core/frame_tx_test.go:521`.

### F-03 High: execution/state gas pool separation

Status: already fixed.

Verification:

- `FrameGasLimits` carries separate `Execution` and `State` budgets. See
  `core/types/tx_frame.go:151`.
- `vm.GasBudget` uses a no-spill construction for frame pools; execution gas
  cannot pay state charges and state gas cannot pay execution charges.
- `ChargeStateStrict` enforces state-pool accounting for approval-time state
  charges. See `core/vm/frame.go:244`.
- Frame receipts report execution and state gas separately.

Regression tests:

- `TestFrameTxStateGasSeparation` in `core/frame_tx_test.go:609`.
- `TestFrameTxCrossFrameStateRefund` in `core/frame_tx_test.go:574`.

### F-04 High: EIP-7825 transaction gas cap

Status: fixed, with additional overflow hardening in this review.

Verification:

- `ValidateStatic` enforces `intrinsic + sum(frame.limits.execution) <=
  TX_MAX_GAS_LIMIT` and checks the calldata floor against the same cap. State
  gas is excluded, matching EIP-8141. See `core/types/tx_frame.go:758-769`.
- Additional defect found and fixed: the cap sum was performed with unchecked
  `uint64` addition. A frame limit near `math.MaxUint64` could wrap the sum and
  bypass the cap. The check now uses checked addition and rejects overflow.
- `MaxGas()` now saturates at `math.MaxUint64` on overflow instead of wrapping to
  a small fee budget, and `ValidateStatic` rejects state/execution sums or
  `floor + state` sums that overflow. See `core/types/tx_frame.go:910`.

Regression tests:

- `TestFrameTxValidateStatic` cases `gas cap`, `execution gas overflow`, and
  `state gas overflow` in `core/types/tx_frame_test.go:223`.
- Existing frame execution path also validates statically before gas pricing in
  `core/frame_transition.go:109`.

### F-05 High: TXPARAM selector table

Status: already fixed.

Verification:

- `0x04` is `MAX_FEE`; `0x05` and `0x06` are reserved and halt; `0x0c` is
  `STATE_GAS_LEFT`.
- EIP-8250 adds `0x0d` legacy nonce, `0x0e` nonce-key count, `0x0f` nonce-key
  hash, and `0x10` first nonce key. See `core/vm/instructions_frame.go:34` and
  `core/vm/instructions_frame.go:168`.
- Selectors that are undefined in the active fork halt rather than returning
  attacker-controlled data.

Regression tests:

- `TestOpcodeTxParamBasics` in `core/frame_tx_opcode_test.go:80`.
- `TestOpcodeTxParamUndefinedHalts` in `core/frame_tx_opcode_test.go:126`.
- New `TestOpcodeTxParamFees` and `TestOpcodeTxParamReservedHalts` in
  `core/frame_tx_opcode_test.go`.
- EIP-8250 selectors are covered by `core/frame_tx_keyed_test.go:309`.

### F-06 High: recent-root policy placement and shape

Status: already fixed.

Verification:

- The recent-root canonical shape, fixed position, uniqueness, verifier budget,
  and validation-prefix rules are enforced only in the public-mempool path by
  `ValidateFrameRecentRootPolicy`, not as a stateless `core/types` consensus rule.
  See `core/txpool/validation_frame.go:168`.
- The consensus shape helpers live in `core/types/recent_root.go`, including
  `IsRecentRootVerifyFrame` at line 222 and `RecentRootVerifyFrameIndexes` at
  line 258.
- The miner performs pre-inclusion dependency checks before selecting a block in
  `miner/worker.go:387`.

Regression tests:

- `TestCheckRecentRootPreInclusion` in `core/recent_root_miner_test.go:43`.
- `TestPoolRecentRootAdmission` at
  `core/txpool/legacypool/recent_roots_test.go:180`,
  `TestPoolRecentRootAdmissionRejections` at line 215, and the related
  replacement/reorg/activation tests in the same file.

### F-07 Medium: recent-root envelope field / RECENTROOTREFLOAD opcode

Status: not applicable in the current design; no vulnerable code remains.

Verification:

- There is no `RecentRootRefs` envelope field.
- There is no `RECENTROOTREFLOAD` opcode.
- Recent-root tuples are carried in the verifier frame calldata. The tuple count
  and shape are bounded by `MaxRecentRootReferences` in
  `core/types/recent_root.go:40`; `ParseRecentRootTuples` validates the calldata
  at lines 195-205 and `IsRecentRootVerifyFrame` validates the frame shape at
  line 238.
- This avoids a second, divergent encoding path and keeps the transaction hash
  covering the tuple data through the frame data.

### F-08 Medium: APPROVE failure semantics and scope overflow

Status: already fixed.

Verification:

- APPROVE outside a frame transaction still halts, as required.
- Invalid scope, scope outside the frame's allowed mask, non-sender execution
  approval, already-set approval, or insufficient payer balance return a revert,
  not an exceptional halt. See `core/vm/frame.go:153`.
- A scope value that does not fit in `uint64` is rejected with
  `ErrExecutionReverted` before conversion. See
  `core/vm/instructions_frame.go:408` (opcode at 400).
- State-gas failure during approval is a halt with no approval effects, which is
  distinct from a scope/authorization revert.

Regression tests:

- New `TestFrameTxApproveInvalidScopeReverts` in `core/frame_tx_test.go:362`
  covers both an out-of-mask scope and a 65-bit scope value, and asserts the
  frame reverts without consuming the entire execution pool.
- Existing fee/approval/keyed-nonce tests cover the payment and payer paths.

### F-09 Medium: blob-carrying frame transactions

Status: partially mitigated; block execution and receipt accounting are fixed,
but public-mempool admission remains intentionally blocked.

Verification:

- Static validation rejects invalid blob hash versions
  (`core/types/tx_frame.go:628`); frame execution enforces the per-transaction
  blob count (`core/frame_transition.go:149`), charges blob gas, and includes it
  in the fee budget (`core/frame_transition.go:237`).
- Block validation counts `tx.BlobHashes()` against the header's `BlobGasUsed`;
  after the accessor fix below, that check now includes frame blobs
  (`core/block_validator.go:93-107`).
- Defects found and fixed in this review:
  - `Transaction.BlobHashes()` and `Transaction.BlobGas()` returned values only
    for `BlobTx`, so frame blobs were invisible to the block validator, receipt
    derivation, and RPC. Both now cover `FrameTx`. See
    `core/types/transaction.go:460` and `core/types/transaction.go:481`.
  - `MakeReceipt` did not set `BlobGasUsed`/`BlobGasPrice` for frame
    transactions. Because block builders and chain makers sum receipt blob gas
    into the header, a block containing a blob-carrying frame transaction could
    be produced with an inconsistent header. This is fixed in
    `core/state_processor.go:392`.
  - `Receipt.DeriveFields` now derives the same blob fields for frame
    transactions when receipts are reconstructed from chain data. See
    `core/types/receipt.go:381`.
- The public mempool still rejects blob-carrying frame transactions until a blob
  sidecar/blobpool representation exists. This is a conservative admission-only
  restriction and cannot admit an invalid transaction. See
  `core/txpool/validation.go:247`.

Regression tests:

- New `TestFrameTxBlobReceiptAccounting` in `core/frame_tx_test.go:287`.
- New `TestDeriveFieldsFrameTxBlob` in `core/types/receipt_test.go:357`.
- Existing negative admission test `TestValidateFrameTransaction`
  (`core/txpool/validation_frame_test.go:99`; blob rejection at line 142).
- The new tests cover the accessor and receipt layers. Header consistency relies
  on the existing receipt-summing paths in `miner/worker.go:426` and
  `core/chain_makers.go:136-137`, which were inspected but not exercised
  end-to-end for frame blobs.

Remaining blocker:

- Full public-mempool support requires deciding how frame transactions carry and
  propagate blob sidecars, plus blobpool accounting and replacement rules. That
  is a cross-cutting networking/storage change and was intentionally not forced
  into this audit fix.

### F-10 Low: recent-root transaction arguments / RPC field

Status: not applicable in the current design.

Verification:

- There is no `RecentRootReferences` field in
  `internal/ethapi/transaction_args.go`, and none is required: recent-root tuples
  travel inside frame calldata and are committed by the frame data.
- This keeps the RPC surface aligned with the canonical encoding and avoids an
  alternate field that could disagree with the signed payload.

### F-11 Low: one pending keyed frame transaction per sender

Status: intentional public-mempool policy, documented and tested.

Verification:

- The pool keeps at most one pending keyed frame transaction per sender and
  allows replacement only for the same keyed identity with a sufficient fee bump.
  See `core/txpool/legacypool/legacypool.go:275` and
  `core/txpool/legacypool/legacypool.go:1132`.
- EIP-8141's public-mempool rule limits a sender to one pending frame transaction,
  with same-identity replacement; EIP-8250 does not require relaxing that rule.
- This is admission policy, not consensus. A local or private pool may choose to
  be more permissive without changing block validity.

Regression tests:

- `TestKeyedFramePoolReplacement` in
  `core/txpool/legacypool/legacypool_keyed_frame_test.go:211`, including the
  different-identity rejection at line 223.
- `TestKeyedFramePoolAdmission` at line 175.

## Code changes in this review

| File | Change |
| --- | --- |
| `core/frame_transition.go` | Fixed atomic-batch unroll when the failing frame is the batch terminator. |
| `core/types/tx_frame.go` | Added checked gas-sum overflow rejection and made `MaxGas` saturate on overflow. |
| `core/types/transaction.go` | `BlobGas` and `BlobHashes` now include frame transactions. |
| `core/state_processor.go` | Receipts now report blob gas for blob-carrying frame transactions. |
| `core/types/receipt.go` | `DeriveFields` now reconstructs blob fields for frame transactions. |
| `core/frame_tx_test.go` | Added blob-receipt, invalid-APPROVE-scope, and batch-terminator tests. |
| `core/frame_tx_opcode_test.go` | Added MAX_FEE and reserved-selector TXPARAM tests. |
| `core/types/tx_frame_test.go` | Added gas-cap overflow cases. |
| `core/types/receipt_test.go` | Added frame blob receipt-derivation test. |

## Verification commands and results

Run from `/home/tanmay/xdc-fix-work/geth-six-eips`:

| Command | Result |
| --- | --- |
| `go test ./core/types -run 'TestFrameTx|TestDeriveFieldsFrameTxBlob' -count=1` | PASS |
| `go test ./core -run 'Frame|RecentRoot|Opcode' -count=1` | PASS |
| `go test ./core/txpool/... -count=1` | PASS |
| `go vet ./core/types ./core` | PASS |

Known pre-existing failures, reproduced on an unmodified worktree at the same
base commit `b45b2bc`, so they are unrelated to this review:

- `go test ./core/types` fails `TestBlockEncoding`,
  `TestEIP1559BlockEncoding`, `TestEIP2718BlockEncoding`, and
  `TestEIP4844BlockEncoding` on block RLP/withdrawal fixtures.
- `go test ./core` fails `TestProcessUBT` (`unknown ancestor` during block
  import) and `TestProcessParentBlockHash` (UBT path nil-pointer panic in
  `AccessEvents.Merge`).

## Blockers and limitations

1. The requested audit bundle and Aryan's original report were absent. Finding
   descriptions were reconstructed from the task brief and verified directly
   against code and tests.
2. Blob-carrying frame transactions are partially mitigated: block execution
   and receipts are consistent, but they remain rejected by the public mempool
   until a frame-aware blob sidecar/blobpool design exists.
3. The pre-existing block-encoding and UBT test failures prevent a clean
   whole-package run; targeted suites for the audited code pass.

## Recommendations

- Add execution-specification vectors for atomic-batch terminator failure,
  blob-carrying frame receipts, and gas-sum overflow rejection.
- Design the frame-aware blob sidecar and blobpool admission path, then remove
  the public-mempool rejection in `core/txpool/validation.go`.
- Keep the one-pending-keyed-frame rule documented as public-mempool policy so
  future pool work does not accidentally treat it as consensus.
