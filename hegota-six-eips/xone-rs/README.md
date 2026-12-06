# xOne-rs — EIP-8272 recent roots

Source: `/home/tanmay/src/xone-rs`
Remote: `origin` → `https://github.com/xOneSH/xone-rs`
Branch: `feat/eip-8272-recent-roots` (local only, not pushed)
HEAD: `ad4f850` — *evm: invalidate a failed ASSERT frame with no payer* (2026-11-30)
Base: `ba5f5fb` (`main`, *v0.2.10 sync*)

Working tree was **clean** at collection time; everything is committed on the branch.

## What is here

`committed-eip-commits.patch` — 2 commits, 8 files, 517 insertions / 14 deletions:

| Commit | Subject |
|---|---|
| `444bcc3` | evm, txpool: implement EIP-8272 recent roots |
| `ad4f850` | evm: invalidate a failed ASSERT frame with no payer |

Files: `crates/xone-evm/src/recent_roots.rs` (new, 320 lines), `crates/xone-builder/src/txpool/frame.rs`,
`crates/xone-builder/src/txpool/mod.rs`, `crates/xone-evm/src/{frame_exec,frame_sim,lib}.rs`,
`crates/xone-executor/src/frame_sim.rs`, `crates/xone-node/src/services/pool.rs`.

## Status

**EIP-8272 is the local contribution.** The other five EIPs are already present in upstream
`main` of `xOneSH/xone-rs` and are **not** modified by this branch:

| EIP | Where it lives |
|---|---|
| 8141 | upstream `crates/xone-builder/src/txpool/frame.rs`, `crates/xone-evm/src/frame.rs` |
| 8250 | upstream `crates/xone-builder/src/txpool/{frame,validate}.rs`, `crates/xone-evm/src/frame.rs` |
| 7906 | upstream `crates/xone-evm/src/{frame_exec,frame_ops}.rs` (local commit `ad4f850` touches frame invalidation) |
| 8151 | upstream `crates/xone-evm/src/precompiles.rs` |
| 8298 | upstream `crates/xone-evm/src/{bogota,journal}.rs`, `crates/xone-executor/src/bal.rs` |

Library-level tests for the branch were recorded as passing in
`../erigon/untracked/HEGOTA_FIVE_CLIENT_FINAL_REPORT.md`; they were not re-run for this archive.

## Limitations

- No Apothem (Chain ID 51) activation timestamps are set.
- xOne distributed as a Go binary (`github.com/XDCIndia/xOneGo`) has no public source, so only
  the Rust client (`xone-rs`) is covered here.
- Binary parity between xOneGo and xone-rs is unproven.
