# XDC Hegotá — Six EIP Implementation Branches (Source Code)

Publication date: 2026-11-21.
Repository: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota (public).
Baseline branch: `xone-fix-20261025` @ `48a77271314293cdf057bc05d2c1624c3645a4d0`
(XDC go-ethereum fork, GP5 lineage; includes the XDPoS V2 QC'd shadow-sibling fix).

Every branch below was committed from its audited worktree (byte-exact trees,
verified against the recovery patch archives), validated on 2026-11-21 with
go1.26.8, pushed without force, and the remote SHA was verified against the
local commit via the GitHub API after the push.

## Branch table

| EIP | Name | Branch | Commit | Depends on |
|---|---|---|---|---|
| 8141 | Frame Transactions | `feat/eip-8141-frame-transactions` | `b3643d4b67100f2cd21bef631cc048746fc603a5` | baseline |
| 8250 | Keyed Nonces | `feat/eip-8250-keyed-nonces` | `83a62855f1053fa24fe3713667c0cef91f2e8be2` | 8141 (parent commit) |
| 8272 | Recent Roots | `feat/eip-8272-recent-roots` | `2500812059e3424f17d91e4f631e1cfcdc34d069` | 8141 (parent commit) |
| 7906 | Transaction Assertions | `feat/eip-7906-tx-assertions` | `087746ba7fbf5af08d00b534ec49b00339a2b5fa` | 8141 (parent commit) |
| 8151 | Account-Code Restricted ecRecover | `feat/eip-8151-account-code-ecrecover` | `7ec22e158b6ed34ef7d3abf77a9eb1f451f10487` | none (standalone on baseline) |
| 8298 | SETCODEFROM | `feat/eip-8298-setcodefrom` | `e523fcf1523541b63537755282e4298fb195850a` | 8141 + 8250 + 8151 (parent chain) |

## Direct links

EIP-8141 — Frame Transactions
- Branch: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/tree/feat/eip-8141-frame-transactions
- Commit: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/commit/b3643d4b67100f2cd21bef631cc048746fc603a5
- Diff vs baseline: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/compare/xone-fix-20261025...feat/eip-8141-frame-transactions

EIP-8250 — Keyed Nonces
- Branch: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/tree/feat/eip-8250-keyed-nonces
- Commit: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/commit/83a62855f1053fa24fe3713667c0cef91f2e8be2
- EIP-8250 delta only: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/compare/feat/eip-8141-frame-transactions...feat/eip-8250-keyed-nonces

EIP-8272 — Recent Roots
- Branch: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/tree/feat/eip-8272-recent-roots
- Commit: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/commit/2500812059e3424f17d91e4f631e1cfcdc34d069
- EIP-8272 delta only: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/compare/feat/eip-8141-frame-transactions...feat/eip-8272-recent-roots

EIP-7906 — Transaction Assertions
- Branch: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/tree/feat/eip-7906-tx-assertions
- Commit: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/commit/087746ba7fbf5af08d00b534ec49b00339a2b5fa
- EIP-7906 delta only: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/compare/feat/eip-8141-frame-transactions...feat/eip-7906-tx-assertions

EIP-8151 — Account-Code Restricted ecRecover
- Branch: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/tree/feat/eip-8151-account-code-ecrecover
- Commit: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/commit/7ec22e158b6ed34ef7d3abf77a9eb1f451f10487
- Diff vs baseline: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/compare/xone-fix-20261025...feat/eip-8151-account-code-ecrecover

EIP-8298 — SETCODEFROM
- Branch: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/tree/feat/eip-8298-setcodefrom
- Commit: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/commit/e523fcf1523541b63537755282e4298fb195850a
- EIP-8298 delta only: https://github.com/dhanawadetanmay6-ctrl/xdc-go-ethereum-hegota/compare/feat/eip-8250-keyed-nonces...feat/eip-8298-setcodefrom (includes the byte-identical EIP-8151 restate commit `5f72b85`)

## Tests executed (2026-11-21, go1.26.8, on the exact committed trees)

All commands exited 0 on 2026-11-21. The same commands and results are
recorded in each branch's commit message; per-EIP evidence documents live
inside the branches (`docs/hegota/<eip>/TEST_EVIDENCE.md` where present, and
the root-level implementation reports on the 8250/8298 branches).

- All six branches: `go build ./...` — OK.
- 8141: `go test -count=1 -run 'TestFrameTx|TestOpcode|TestFrameReceipt|TestSignFrameTx|TestValidateFrameTransaction|TestFrameReceiptTrieRoot|TestFrameReceiptWireHash' ./core/ ./core/types/ ./core/txpool/ ./eth/protocols/eth/` — OK (49 tests across the new frame suites).
- 8250: same pattern plus `TestNonceSlotAndKeysHash`; `go test -count=1 -run TestKeyedFramePool ./core/txpool/legacypool/`; full packages `go test -count=1 ./core/txpool/ ./core/txpool/legacypool/` — all OK.
- 8272: `go test -count=1 -run 'RecentRoot|ClassifyFrameValidationPrefix' ./core/ ./core/types/ ./core/txpool/ ./core/txpool/legacypool/` (41 tests incl. the spec reference vector and deployment-code re-derivation) plus the frame regression run — OK.
- 7906: `go test -count=1 -run 'TestFrameTxAssert|TestTxTrace|TestEventDataCopy|TestFrameTxValidateStatic' ./core/ ./core/types/` — OK (26 core assertion/trace test functions + types subtests).
- 8151: `go test -count=1 -run TestEIP8151 ./core/ ./core/vm/` — OK (7 tests / 28+ subtests).
- 8298: `go test -count=1 -run 'TestSetCodeFrom|TestFrameTxSetCodeFrom|TestEIP8298' ./core/vm/ ./core/ ./core/txpool/legacypool/ ./core/types/bal/` — OK (35 test functions).
- Earlier recorded evidence (base-vs-worktree sweeps with zero new failures; 29/29 ethrex cross-client vectors for 8141/8250 semantics) is archived in the project workspace and cited in the per-EIP reports inside each branch.

## Limitations (stated plainly)

- Research implementation on a private-lineage XDC fork snapshot (2-commit
  monorepo baseline); not upstream go-ethereum history, not reviewed by
  upstream maintainers, not merged anywhere except this fork.
- No chain-config activation values are set anywhere (D1–D4 pending); nothing
  here is scheduled for production activation.
- EIP-8141 has a known pending review item: the G1 atomic-batch terminator
  fix (`unrollBatch` skip-loop guard) is deliberately NOT included, pending
  the author's review; the published tests pass without it.
- The Erigon port is a separate, incomplete effort (8141/8250 re-baselined;
  8272/7906 partially landed with a mid-fix, currently non-compiling
  `execution/vm`; 8151/8298 not started) and is intentionally not published.
- Full-package regression sweeps beyond the listed runs were executed in
  earlier project milestones (archived logs), not re-run on publication day;
  the listed targeted/package runs were executed on the committed trees on
  2026-11-21.
