# XDC Hegotá — Six EIPs Across Five Clients (source archive)

Collected source material for EIP-8141, EIP-8250, EIP-8272, EIP-7906, EIP-8151 and EIP-8298
targeting XDC **Chain ID 51 (Apothem)** across five execution clients.

This directory is **not** a monorepo and contains no build system. Each client keeps its own
directory with patches against a named upstream base commit plus the new files that never
existed in Git. Applying a client's directory to the matching upstream checkout reproduces the
working tree it was collected from.

| Client | Base | Collected from branch | HEAD | Work state |
|---|---|---|---|---|
| Geth | `48a7727` (XDC fork `xone-fix-20261025`) | `fix/aryan-eip-audit-findings` | `b45b2bc` | 7 committed commits + 9 modified + 4 untracked |
| Erigon | `087aa1c5b6` (`erigontech/erigon` main) | `feat/xdc-hegota-six-eips` | `087aa1c5b6` | uncommitted: 50 modified + 13 untracked |
| xOne-rs | `ba5f5fb` (`xOneSH/xone-rs` main) | `feat/eip-8272-recent-roots` | `ad4f850` | 2 committed commits, clean tree |
| Besu | `3021947` (`XDCIndia/besu-xdc` main) | `main` | `3021947` | uncommitted: 24 modified + 14 untracked — **IN PROGRESS** |
| Nethermind | `58b2fb13a` (`NethermindEth/nethermind`) | `xdc/apothem-legacy-peering` | `58b2fb13a` | 2 modified XDC files; six EIPs come from upstream |

## Status matrix

`local` = this work adds or changes implementation code for that EIP.
`upstream` = the EIP is already present in the client's upstream base; this work adds nothing.
`in progress` / `partial` = code exists but is incomplete or not verified. No cell is marked
complete without code that is present in this archive.

| EIP | Geth | Erigon | xOne-rs | Besu | Nethermind |
|---|---|---|---|---|---|
| 8141 Frame transactions | local (committed) | local (uncommitted; 8141/8250 also present upstream, extended here) | upstream | **in progress** — untracked frame-tx stack written 2026-12-06, not built or tested | upstream |
| 8250 Keyed nonces | local (committed) | local (uncommitted) | upstream | **in progress** — nonce-key fields carried inside the frame-tx stack only | upstream |
| 8272 Recent roots | local (committed) | local (uncommitted) | local (committed) | **partial** — derivation helper, constants and 9 Geth-cross-checked tests; on-chain path blocked on 8141 | upstream |
| 7906 Transaction assertions | local (committed) | local (uncommitted) | upstream | **partial** — `TxTraceOperation` / `EventDataCopyOperation` added; ASSERT-frame gating unverified | upstream |
| 8151 Restricted ecRecover | local (committed) | local (uncommitted) | upstream | local, 6 focused tests | upstream |
| 8298 SETCODEFROM | local (committed) | local (uncommitted) | upstream | local, 7 focused tests | upstream |

## Layout

```
geth/
  committed-eip-commits.patch   # 7 commits (b3643d4..b45b2bc) on base 48a7727, 91 files
  uncommitted-tracked.patch     # 9 tracked files still modified in the worktree
  untracked/                    # cmd/hdump, cmd/hegota-lab, docs/audit
  source-state.txt              # branch, HEAD, diffstat, file list
erigon/
  uncommitted-tracked.patch     # 50 tracked files
  untracked/                    # 13 files: new EIP source + tests + 4 audit/report docs
  source-state.txt
xone-rs/
  committed-eip-commits.patch   # 2 commits (444bcc3, ad4f850) on base main, 8 files
  uncommitted-tracked.patch     # empty — tree was clean
  source-state.txt
besu/
  uncommitted-tracked.patch     # 24 tracked files
  untracked/                    # 14 files: frame-tx stack, SETCODEFROM, ecRecover, recent roots
  source-state.txt
nethermind/
  uncommitted-tracked.patch     # 2 XDC files (XdcModule, XdcChainSpecTests) — not EIP work
  upstream-eip-commits.txt      # 72 upstream commits that carry the six EIPs
  source-state.txt
```

## Applying a patch

Geth — the six-EIP work starts at `48a7727` (parent of `b3643d4`):

```bash
git checkout -b hegota-six-eips 48a7727
git am hegota-six-eips/geth/committed-eip-commits.patch
git apply hegota-six-eips/geth/uncommitted-tracked.patch
cp -a hegota-six-eips/geth/untracked/. .
```

Erigon — on `erigontech/erigon` at `087aa1c5b6` (all work is uncommitted in the source):

```bash
git checkout 087aa1c5b6
git apply hegota-six-eips/erigon/uncommitted-tracked.patch
cp -a hegota-six-eips/erigon/untracked/. .
```

xOne-rs — on `xOneSH/xone-rs` `main` at `ba5f5fb`:

```bash
git checkout -b hegota-six-eips ba5f5fb
git am hegota-six-eips/xone-rs/committed-eip-commits.patch
```

Besu — on `XDCIndia/besu-xdc` `main` at `3021947`:

```bash
git checkout 3021947
git apply hegota-six-eips/besu/uncommitted-tracked.patch
cp -a hegota-six-eips/besu/untracked/. .
```

Nethermind — local modifications are XDC plumbing on top of `58b2fb13a`; the six EIPs are
already in upstream history (`upstream-eip-commits.txt` lists them):

```bash
git checkout xdc/apothem-legacy-peering   # 58b2fb13a
git apply hegota-six-eips/nethermind/uncommitted-tracked.patch
```

## Verification performed while collecting

- Every `uncommitted-tracked.patch` was checked with `git apply --check --reverse` against the
  live source working tree it was taken from, so each patch is an exact description of that
  tree, not a re-generated approximation.
- Every file under `untracked/` was compared with `sha256sum` against its source path:
  31 files, 0 mismatches.
- Tracked file counts were reconciled with `git diff HEAD --name-only`:
  Erigon 50/50, Besu 24/24, Geth 9/9, Nethermind 2/2.
- The Geth and xOne-rs commit patches were produced by `git format-patch`, so they replay the
  original commits with their messages and authorship.

Collection was read-only. No source repository was reset, cleaned, checked out, staged or
otherwise modified while gathering this material.

## Known gaps

- **Apothem activation timestamps are not set on any client.** No `bogotaTime` / `eip<NNNN>Time`
  value has been committed anywhere; GenesisConfigOptions plumbing exists in Besu but reads
  only what a genesis file supplies.
- **Cross-client end-to-end conformance is not verified.** The strongest existing artefact is
  the EIP-8272 canonical bytecode/vector comparison in `erigon/untracked/HEGOTA_FIVE_CLIENT_FINAL_REPORT.md`.
- **Besu is in progress.** 8141/8250/7906 are not complete; the frame-tx stack added on
  2026-12-06 has not been compiled or tested.
- **xOneGo has no source.** `github.com/XDCIndia/xOneGo` returns *Repository not found*; only a
  binary exists locally, so the Go xOne client could not be updated.
- **Reth is excluded** by request and appears nowhere in this archive.
