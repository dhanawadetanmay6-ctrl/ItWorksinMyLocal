# Geth — six-EIP implementation

Source: `/home/tanmay/xdc-fix-work/geth-six-eips` (worktree of `/home/tanmay/xdc-fix-work/go-ethereum`)
Remote: `fork` → `https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota.git`
Branch: `fix/aryan-eip-audit-findings` (identical to `feat/xdc-hegota-six-eips`)
HEAD: `b45b2bc` — *core: merge EIP-8272 and EIP-7906 onto the 8141/8250/8151/8298 stack* (2026-11-27)
Base: `48a7727` (XDC fork branch `xone-fix-20261025`)

## What is here

`committed-eip-commits.patch` — 7 commits, 91 files, ~19.8k insertions:

| Commit | Subject |
|---|---|
| `b3643d4` | feat: implement EIP-8141 frame transactions (Hegota) |
| `83a6285` | feat: implement EIP-8250 keyed nonces (Hegota) |
| `5f72b85` | feat: EIP-8151 account-code restricted ecRecover (restated on 8250) |
| `e523fcf` | feat: implement EIP-8298 SETCODEFROM (Hegota) |
| `5417f3b` | feat: implement EIP-8272 recent roots (Hegota) |
| `2f42965` | feat: implement EIP-7906 transaction assertions (Hegota) |
| `b45b2bc` | core: merge EIP-8272 and EIP-7906 onto the 8141/8250/8151/8298 stack |

`uncommitted-tracked.patch` — 9 tracked files still modified in the worktree
(`core/frame_transition.go`, `core/state_processor.go`, `core/types/transaction.go`,
`core/types/tx_frame.go`, `core/types/receipt.go` and 4 test files).

`untracked/` — `cmd/hdump/main.go`, `cmd/hegota-lab/main.go`,
`docs/audit/ARYAN_EIP_SECURITY_AUDIT_SUMMARY.md`, `docs/audit/ARYAN_EIP_SECURITY_AUDIT_FINAL_REPORT.md`.

## Status

All six EIPs implemented in this branch, with focused tests present in the patch
(`core/frame_tx_*_test.go`, `core/recent_root_test.go`, `core/eip8298_frame_test.go`,
`core/vm/eip8298_test.go`). Build and focused test runs for this branch were recorded as passing
in `../../erigon/untracked/HEGOTA_FIVE_CLIENT_FINAL_REPORT.md`; they were not re-run while
collecting this archive.

Apothem (Chain ID 51) activation timestamps are not set for these forks in `params/config.go`.

## Notes

- The six per-EIP branches (`feat/eip-8141-frame-transactions` … `feat/eip-8298-setcodefrom`)
  also exist locally and on `fork`; this patch is the combined stack that supersedes them.
- Unrelated worktrees in the same repository (`cross-client*`, `tmp-8298-baseline`) sit on the
  pre-EIP base `48a7727` and are not part of this material.
