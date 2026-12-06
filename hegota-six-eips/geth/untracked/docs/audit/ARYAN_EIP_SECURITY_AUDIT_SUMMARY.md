# Aryan EIP Security Audit: Summary

Date: 2026-12-04

- Repository: `/home/tanmay/xdc-fix-work/geth-six-eips`
- Base commit: `b45b2bc48d3c6be29700b5579f4a2defe3c3def2`
- Audit branch: `fix/aryan-eip-audit-findings`
- Full report: `docs/audit/ARYAN_EIP_SECURITY_AUDIT_FINAL_REPORT.md`

## Finding table

| ID | Severity | Finding | Verification | Resolution | Regression test |
| --- | --- | --- | --- | --- | --- |
| F-01 | Critical | Signature-hash elision and intrinsic-gas mismatch | Elided empty-`msg` signatures commit only length; intrinsic prices those bytes at floor rate | Already fixed | `TestFrameTxSigHashElision`, `TestFrameTxIntrinsicGas` |
| F-02 | Critical | APPROVE / atomic-batch approval leakage | Batch frames reject approval scope; approval context journaled; batch rollback restores batch entry | Already fixed; batch-terminator skip bug fixed now | `TestFrameTxAtomicBatch`, `TestFrameTxAtomicBatchTerminatorFailure` |
| F-03 | High | Execution and state gas pools can mix | Separate `Execution`/`State` limits; no-spill budget; strict state charging | Already fixed | `TestFrameTxStateGasSeparation`, `TestFrameTxCrossFrameStateRefund` |
| F-04 | High | EIP-7825 cap bypass | Cap checked in `ValidateStatic`; checked addition now rejects overflow; `MaxGas` saturates instead of wrapping | Fixed; overflow hardening added now | `TestFrameTxValidateStatic` (`gas cap`, `execution gas overflow`, `state gas overflow`) |
| F-05 | High | TXPARAM selector table wrong | `0x04` MAX_FEE, `0x05`/`0x06` halt, `0x0c` STATE_GAS_LEFT; EIP-8250 `0x0d`-`0x10` | Already fixed | `TestOpcodeTxParamBasics`, `TestOpcodeTxParamUndefinedHalts`, new fee/reserved tests |
| F-06 | High | Recent-root policy enforced in wrong layer | Canonical shape/position/budget enforced by public-mempool `ValidateFrameRecentRootPolicy`, not `core/types` consensus validation | Already fixed | `TestCheckRecentRootPreInclusion`, `TestPoolRecentRoot*` |
| F-07 | Medium | Recent-root envelope field / `RECENTROOTREFLOAD` opcode | Neither exists; tuples are carried in verifier frame calldata and bounded by `MaxRecentRootReferences` | Not applicable; design superseded | `core/types/recent_root_test.go`, recent-root execution tests |
| F-08 | Medium | APPROVE invalid scope halts instead of reverting | Invalid/out-of-mask scope, non-sender target, and >uint64 scope revert; outside-frame APPROVE halts | Already fixed | `TestFrameTxApproveInvalidScopeReverts` |
| F-09 | Medium | Blob-carrying frame transaction accounting | Frame engine charged blob gas, but generic blob accessors, block validation, and receipts did not expose/account it consistently | Partially mitigated: block path and receipts fixed; public-mempool admission remains blocked pending sidecar/blobpool support | `TestFrameTxBlobReceiptAccounting`, `TestDeriveFieldsFrameTxBlob`, existing rejection test |
| F-10 | Low | Recent-root RPC argument field | No `RecentRootReferences` field; tuples travel in frame calldata | Not applicable; design superseded | Recent-root RPC/encoding tests |
| F-11 | Low | Only one pending keyed frame per sender | Pool keeps one pending keyed frame per sender; same-identity replacement only | Intentional EIP-8141 public-mempool policy; documented | `TestKeyedFramePoolReplacement`, `TestKeyedFramePoolAdmission` |

## Outcome counts

- Already fixed / design superseded: 7 (F-01, F-03, F-05, F-06, F-07, F-08, F-10)
- Fixed with additional hardening in this review: 2 (F-02, F-04)
- Partially mitigated with documented blocker: 1 (F-09)
- Intentional policy documented and tested: 1 (F-11)

No Critical or High finding remains open.

## Code changes

| File | Change |
| --- | --- |
| `core/frame_transition.go` | Do not skip frames outside a batch when the batch terminator fails. |
| `core/types/tx_frame.go` | Reject overflowing gas sums; saturate `MaxGas` on overflow. |
| `core/types/transaction.go` | Include frame transactions in `BlobGas`/`BlobHashes`. |
| `core/state_processor.go` | Set receipt blob gas fields for blob-carrying frame transactions. |
| `core/types/receipt.go` | Derive frame blob fields when reconstructing receipts. |
| `core/frame_tx_test.go` | Added blob-receipt, invalid-APPROVE-scope, and batch-terminator tests. |
| `core/frame_tx_opcode_test.go` | Added MAX_FEE and reserved TXPARAM tests. |
| `core/types/tx_frame_test.go` | Added gas-overflow cases. |
| `core/types/receipt_test.go` | Added frame blob derivation test. |

## Tests

Passing:

- `go test ./core/types -run 'TestFrameTx|TestDeriveFieldsFrameTxBlob' -count=1`
- `go test ./core -run 'Frame|RecentRoot|Opcode' -count=1`
- `go test ./core/txpool/... -count=1`
- `go vet ./core/types ./core`

Pre-existing failures, reproduced at base commit `b45b2bc`:

- `go test ./core/types`: `TestBlockEncoding`, `TestEIP1559BlockEncoding`,
  `TestEIP2718BlockEncoding`, `TestEIP4844BlockEncoding`.
- `go test ./core`: `TestProcessUBT` (`unknown ancestor` during block import)
  and `TestProcessParentBlockHash` (UBT nil-pointer panic in
  `AccessEvents.Merge`).

## Blockers

1. The requested audit bundle `/tmp/opencode/eip_review_bundle/` and Aryan's
   original report were not present; findings were reconstructed from the task
   brief and verified against the integrated tree.
2. F-09 is partially mitigated: blob-carrying frame transactions are blocked in
   the public mempool until a frame-aware blob sidecar/blobpool design exists.
   Block execution and receipt accounting are now consistent.
