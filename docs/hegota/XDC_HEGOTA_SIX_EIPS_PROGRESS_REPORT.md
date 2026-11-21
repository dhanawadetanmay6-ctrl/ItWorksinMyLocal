# XDC Hegotá Six-EIP Implementation — Progress Report

**Author:** Tanmay Dhanawade (XDCIndia)
**Date:** 2026-11-21
**Status:** Work in progress — this document records implementation work that has been
completed and verified so far. Source code, patches, and raw test evidence are being
prepared for follow-up contributions; see section 10.
**Companion documentation:** the seven-file Hegotá audit record proposed in PR #223
(branch `docs/hegota-cross-client-implementation`). This report is the
progress-report companion to that audit set.

---

## 1. Context

Hegotá is a proposed Ethereum execution-layer fork. Within XDCIndia we have been
assessing and implementing six Hegotá execution EIPs for the XDC execution
environment, accounting for XDC-specific execution rules and XDPoS consensus
constraints. The work has three strictly separate tracks, which must not be
conflated:

1. **XDC Go-Ethereum reference implementation** — the primary codebase. Each EIP
   was implemented in its own git worktree of the same fork, on a shared baseline.
2. **Erigon implementation** — a second, independent implementation effort on an
   upstream Erigon clone (Phase 1 audit, then staged implementation).
3. **Independent cross-client validation** — a port of the pinned EIP-8141/8250
   semantics to an ethrex (LEVM) clone, exercised against a 29-vector
   cross-client suite generated from the reference tree.

A note on the status words used below:

| Term | Meaning here |
|---|---|
| Implemented in reference worktree | code exists in the named worktree only |
| Tested | the named test commands were run and produced the stated output |
| Cross-implementation validated | executed and matched against a second, independent client |
| Integrated | merged into a single branch or release line — **not currently true for any EIP** |
| Published | pushed to a public source repository — **not currently true for any EIP** |
| Production-ready | deployed/activatable on a live network — **not claimed for anything here** |

## 2. The six EIPs

| EIP | Subject | Purpose (one line) | Frozen spec revision used |
|---|---|---|---|
| 8141 | Frame Transactions | Native tx framing: VERIFY/EXECUTE frames, sponsor payment, aggregate `max_fee` budget | `dc5d5fa688` (2026-11-01) |
| 8250 | Keyed Nonces | Independent nonce lanes keyed by (sender, key); `[]` = legacy nonce; single-use MAX_NONCE_SEQ | `1a086d5c67` (2026-10-19) |
| 8272 | Recent Roots | Recent-block-root ring contract + canonical VERIFY-frame grammar | `5e32ce9abb` (2026-10-08) |
| 7906 | Transaction Assertions | ASSERT frame mode + TXTRACE/EVENTDATACOPY opcodes over per-tx state diffs | `9099f412d2` (2026-10-27) |
| 8151 | Restricted ecRecover | ecRecover rejects accounts with code (anti-impersonation), BAL-visible | `af5ea76669` (2026-11-05) |
| 8298 | SETCODEFROM | Opcode 0xA7: adopt code by hash reference instead of re-deploying bytecode | `f4a9f9655e` (2026-10-22) |

Spec revisions were frozen and content-verified on 2026-11-12
(`ERIGON_6_EIPS_SPEC_BASELINE.md` in the Erigon repo). One cross-reference
finding: approved EIP-8141 cites an EIP-8037 "legacy share" section that exists
only in open upstream PR ethereum/EIPs#12581; the amounts used are recorded in
the baseline doc.

## 3. Implementation architecture

**Shared baseline.** All six geth worktrees branch from the same XDC
go-ethereum fork baseline `48a7727` (Go 1.26.8). The fork already contains the
Hegotá dependency stack (EIP-8037 two-dimensional gas, EIP-2780 intrinsic
decomposition, EIP-7976 calldata floor, EIP-7825, EIP-7708, P256VERIFY,
EIP-7928 BAL, EIP-7843 SLOTNUM), gated on Amsterdam/Bogota rules that are **not
scheduled on any XDC chain config** — no activation parameters were invented
anywhere.

**Dependency order.** 8141 is the foundation. 8250 is a delta on 8141. 8272 and
7906 each build on the 8141 work (their worktrees = baseline + the 8141 M10
cumulative patch + the EIP's own staged changes). 8151 is independent (pure
baseline). 8298 was built on the stacked tree (baseline + 8141 + 8250 + 8151 +
its own changes).

**No-commit rule.** All implementation work is intentionally **uncommitted**:
each worktree holds staged changes only, and every milestone is snapshotted as
a cumulative patch under `/home/tanmay/xdc-fix-work/backups-*/`. Recovery and
integrity are therefore verifiable by construction (section 9).

## 4. Individual progress — the six EIPs

### 4.1 EIP-8141 — Frame Transactions — *implemented and tested in the reference worktree; cross-implementation validated*

- **Worktree / branch / base:** `/home/tanmay/xdc-fix-work/frame-tx-8141`,
  branch `feat/eip-8141-frame-transactions`, base `48a7727`. 37 staged files,
  no commits.
- **What was built (M1–M10, 2026-10-28/29):** frame tx type `0x06` and signer;
  frame execution engine and settlement (`core/frame_transition.go`); all seven
  frame opcodes; frame receipts across consensus/storage/eth-69-wire/RPC;
  txpool admission policy; activation design D1–D4 (nothing activated); M10
  independent audit with four fixes (VERIFY→precompile dispatch order, EIP-7594
  blob cap in the engine, pool reservation `max(·, calldata floor)`,
  overflow-checked fee math).
- **Tests:** 49+ targeted frame tests green (e.g. `core/frame_tx_test.go`
  13/13, `core/frame_tx_opcode_test.go` 12/12). Regression method: full
  base-vs-worktree failure-set diff — the 13 pre-existing baseline failures
  (block-encoding vs upstream fixtures, FuzzJournal, TestProcessParentBlockHash,
  TestProcessUBT, 5 internal/ethapi, eth TestMessages) are byte-identical by
  name; zero new failures.
- **Known issue (disclosed):** the later cross-client vector run exposed one
  atomic-batch terminator defect ("G1"). The fix lives in a separate worktree
  (`cross-client-geth-final`, patch
  `backups-cross-client/geth-final-8250-plus-g1-20261102.patch`) and is
  **pending review; it has not been applied to the frame-tx-8141 worktree**.
- **Recovery:** `backups-frame-tx/M10-audit-hardening.patch` — verified
  byte-identical to the staged tree on 2026-11-21.
- **Independent validation:** yes — see section 5 (29-vector suite incl. the
  ethrex port).

### 4.2 EIP-8250 — Keyed Nonces — *implemented and tested in the reference worktree; cross-implementation validated*

- **Worktree / branch / base:** `/home/tanmay/xdc-fix-work/frame-tx-8250`,
  branch `feat/eip-8250-keyed-nonces`, base `48a7727` + the 8141 M10 patch
  (sha256-verified equal to the 8141 worktree's staged tree). 46 staged files,
  no commits.
- **What was built:** dual-form payload decode (legacy `[]` vs keyed list) with
  an unexported form marker; `KeyedNonceTime` fork gate hard-requiring Bogota;
  `consume_nonce_set` inside the payment APPROVE; keyed side-pool in legacypool
  (admission, same-identity replacement, head-change revalidation,
  fork-boundary eviction); single-use MAX_NONCE_SEQ.
- **Tests:** 16 keyed engine tests + keyed types round-trip/static-validation
  tests + 2 validation tests + 7/7 keyed legacypool tests green; full txpool
  suites green; 7-package regression sweep byte-identical by failure name to
  the pristine base. Exact commands and outputs are tabulated in
  `FINAL_VERIFICATION.md` in the worktree.
- **Documented open items (not blockers):** NONCE_MANAGER predeploy is a
  chain-ops precondition; blob-carrying frame txs are pool-rejected;
  MAX_VERIFY_* policy caps unenforced; no validation-prefix mempool simulation.
- **Recovery:** `backups-frame-tx-8250/final-20261029.patch` — verified
  byte-identical to the staged tree on 2026-11-21.
- **Independent validation:** yes — the 29-vector suite includes keyed-nonce
  vectors and the ethrex port implements keyed nonces.

### 4.3 EIP-8272 — Recent Roots — *implemented and tested in the reference worktree*

- **Worktree / branch / base:** `/home/tanmay/xdc-fix-work/eip-8272-recent-roots`,
  branch `feat/eip-8272-recent-roots`, base `48a7727` + the 8141 M10 patch
  (sha256-verified). 50 staged files, no commits.
- **What was built:** recent-root ring contract deployment and engine
  integration (`core/recent_root.go`, `core/types/recent_root.go`), SLOTNUM
  (0x4b, EIP-7843) interplay, canonical VERIFY-frame prefix grammar, mempool
  dependency tracking with revalidation on head change and fork flip
  (`core/txpool/legacypool/recent_roots.go`), miner propagation.
- **Tests:** 41 top-level tests green — 19 core (incl. the spec reference
  vector, deployment-sheet verification, gas exactness, pre-inclusion,
  introspection), 7 types, 4 txpool with 37 grammar subtests, 11 legacypool
  (dependency lifecycle, slot advance, reorg, activation flip). Zero new
  failures vs the M10 base.
- **Verification highlight:** the spec's deployment sheet (tx hash, sender
  recovery, CREATE address) was re-derived and matches the spec exactly.
- **Recovery:** `backups-eip-8272/M3-final-implementation.patch` — verified
  byte-identical to the staged tree on 2026-11-21.
- **Independent validation:** no — reference implementation only. (Erigon-side
  work started, see section 6.)

### 4.4 EIP-7906 — Transaction Assertions — *implemented and tested in the reference worktree*

- **Worktree / branch / base:** `/home/tanmay/xdc-fix-work/eip-7906-assertions`,
  branch `feat/eip-7906-tx-assertions`, base `48a7727` + the 8141 M10 patch
  (sha256-verified). 46 staged files, no commits.
- **What was built:** ASSERT frame mode 3; TXTRACE (0xb6) and EVENTDATACOPY
  (0xb7) opcodes; per-tx state-diff builder sourced from the state journal
  (`core/state/txtrace.go`) — no new tracking machinery; BAL interaction
  semantics (assertion-failed body treated as reverted calls).
- **Tests:** 25 core tests (13 subtests) + 9 core/types subtests green,
  executing ~98 in-EVM assertions via hand-assembled fixture contracts. Zero
  new failures vs the M10 base (full-coverage core sweep and a 9-package
  adjacent sweep, both name-diffed).
- **Documented scope calls:** EIP-8253 deliberately not implemented (the
  approved spec handles the CREATE-wipe edge by omission; reasoning recorded);
  EIP-7819 indicator path absent in this fork — marked not applicable.
- **Recovery:** `backups-eip-7906/FINAL-eip-7906.patch` — sha256 sidecar
  verified and patch byte-identical to the staged tree on 2026-11-21.
- **Independent validation:** no — reference implementation only. (Erigon-side
  work started, see section 6.)

### 4.5 EIP-8151 — Restricted ecRecover — *implemented and tested in the reference worktree*

- **Worktree / branch / base:** `/home/tanmay/xdc-fix-work/eip-8151-ecrecover`,
  branch `feat/eip-8151-account-code-ecrecover`, base `48a7727` (pure — no
  8141-family dependency). 6 staged files, no commits.
- **What was built:** stateful precompile dispatch in `core/vm/contracts.go` —
  after the unchanged base charge, a successful recovery from an account that
  carries code is rejected; delegation parsing is exact (raw `GetCode` +
  `ParseDelegation`); empty-success rejection; BAL read retained across
  rejection/revert. Gas constants re-derived from this fork's Amsterdam
  parameter schedule (values recorded in the worktree report, not copied from
  the spec text's example arithmetic).
- **Tests:** 6 VM top-level tests (28 named subtests) + 1 block-level test
  (5 subtests) green; full `core/vm`, build, vet, gofmt checks green; adjacent
  package failure sets name-identical to the clean base.
- **Recovery:** `backups-eip-8151/FINAL-eip-8151.patch` — sha256 sidecar
  verified and patch byte-identical to the staged tree on 2026-11-21.
- **Independent validation:** no — reference implementation only.

### 4.6 EIP-8298 — SETCODEFROM — *implemented and tested in the reference worktree*

- **Worktree / branch / base:** `/home/tanmay/xdc-fix-work/eip-8298-setcodefrom`,
  branch `feat/eip-8298-setcodefrom`, base `48a7727` + the 8250 and 8151 staged
  trees (stacked). 69 staged files, no commits.
- **What was built:** opcode 0xA7 with staged in-handler charging (the spec's
  charge order cannot be expressed by the interpreter's constant/dynamic gas
  sequence); hash-only code adoption (`SetCodeHashReference` + a three-field
  journal entry — no bytecode re-deposit, the content-addressed code store is
  written once by the origin); BAL optional `new_code_hash` tail (rlpgen +
  gencodec regenerated); mempool eviction on adoption. "Adoption kills ECDSA
  origination" required no new consensus code — the existing
  sender-must-be-EOA precheck already enforces it (grep-verified).
- **Tests:** 35 test functions green; `go test ./core/vm/ -count=1` ok;
  zero-new-failure re-proof vs baseline. Spec revision SHA-pinned **and**
  content-verified (`f4a9f9655e…`, snapshot hash match).
- **Recovery:** `backups-cross-client/EIP-8298-final.patch` (+ sha256 sidecar
  verified). The worktree's staged tree hash equals the recorded final tree
  hash `ef2f38e0b9d40e85c39d2d1dd25364adc1c6929d` (git `write-tree`, checked
  2026-11-21).
- **Independent validation:** no — reference implementation only.

## 5. Cross-implementation validation

**Harness.** `/home/tanmay/xdc-fix-work/cross-client-final/` — 29 conformance
vectors generated from the reference geth tree, an independent ethrex/LEVM
clone (`cross-client-final/ethrex`, base `780ca58c1d78`) ported to the pinned
8141/8250 semantics, and a pristine `48a7727` worktree as negative control.

**Results (closure mission, 2026-11-03):**

- 29/29 vectors pass on the ethrex port (incl. single-transaction `kind=tx`
  vectors through the real single-tx path — the harness's earlier vacuous-pass
  hole was found and fixed); 4/4 legacy-diff vectors pass.
- `cargo test -p ethrex-levm` 29/29; `cargo test -p ethrex-common` 210/210.
- The negative control correctly rejects all 24 frame/keyed vectors at decode
  and passes the 4 legacy vectors — the suite discriminates.
- `CROSS_CLIENT_PINNED_CONFIG_AUDIT.md`: field-by-field chain-config, fork-gate,
  and constants audit — PASS on all items (one unreachable-but-mismatched
  compound fork gate was found and hardened during the audit).
- Porting surfaced real divergences that were fixed against the reference tree
  (wire format, sighash elision, five EIP-8038 constant values, empty-code
  system-contract rule, any-success receipt rule, dual-form RLP
  discrimination).

**Status:** technical work complete; `CROSS_CLIENT_MATRIX_SIGNOFF.md` records
the proposed matrix and remains **AWAITING mentor confirmation D1–D3** (client
matrix, sign-off threshold, constant-surface policy). The G1 reference fix is
part of the same pending review.

## 6. Erigon implementation status

**Repo:** `/home/tanmay/erigon-hegota-audit` — upstream `erigontech/erigon`
clone, branch `feat/xdc-hegota-six-eips`, baseline `087aa1c5b6` (main,
2026-11-12). All work uncommitted (47 modified + 6 untracked files at audit
time). Phase documents: `ERIGON_6_EIPS_PHASE1_AUDIT.md`,
`ERIGON_6_EIPS_SPEC_BASELINE.md`, `ERIGON_6_EIPS_PHASE2_IMPLEMENTATION.md`.

- **EIP-8141 + EIP-8250 re-baseline (Stage A) — complete and tested.** Upstream
  Erigon main already contained a devnet-1-era 8141/8250 implementation; Stage A
  re-baselined it to the frozen approved revisions: aggregate `max_fee` model,
  signature-hash length commitment, TXPARAM 0x04=MAX_FEE, `[]`-legacy keyed
  nonces + single-use MAX_NONCE_SEQ, EIP-8037 legacy-share charging, pool
  reservations re-denominated in `max_fee` with a per-gas ordering key, RPC
  `maxFee` shape. Suite evidence (exact commands in the phase doc):
  `execution/types`, `execution/state`, `execution/protocol(+/mdgas/misc)`,
  `execution/vm`, `execution/builder`, `txnprovider/txpool`,
  `execution/engineapi/...`, `execution/execmodule`, `execution/tests/...`,
  `node/privateapi`, `rpc/ethapi`, `rpc/jsonrpc`, `cl/phase1/forkchoice` — all
  reported ok at the Stage-A checkpoint.
- **EIP-8272 (Stage B) — in progress, partially landed.** Core types exist
  (`execution/types/recent_roots.go`, untracked, 156 lines).
- **EIP-7906 (Stage C) — in progress, partially landed.** Opcodes TXTRACE /
  EVENTDATACOPY are registered (`execution/vm/opcodes.go`); the diff/trace
  builders exist (`execution/state/tx_diff.go`, `execution/vm/tx_trace.go`,
  untracked).
- **Honest tree state (verified 2026-11-21):** the tree was left mid-fix.
  `execution/vm` — and everything importing it, e.g. `execution/protocol` —
  **does not currently compile**: duplicate `gasCodeCopy` / `gasExtCodeCopy` /
  `gasReturnDataCopy` declarations in `gas_table.go`, undefined
  `memoryEventDataCopy` in `jump_table.go`, and geth-style `.Bytes()` calls on
  Erigon's array-based `common.Address`/`Hash` in `tx_trace.go`.
  `execution/types` and `execution/state` build clean. The phase doc's status
  board ("NOT STARTED" for 8272/7906) lags the actual tree; this report
  supersedes it on that point.
- **EIP-8151 / EIP-8298 — not started** in Erigon.

## 7. Five-client compatibility status

No claim is made that all five clients support all six EIPs — they do not.
Verified evidence (fleet census and audits, 2026-11-06, full recipe and sources
in `arch-audit/DAY5_XDC_VALIDATOR_FLEET_AND_EIP8141_SCOPE.md`):

- **XDC mainnet validator fleet:** 491/491 reporting nodes run the **legacy
  XDPoSChain client** (v2.6.8–v2.7.1). Zero GP5-geth, Erigon, Nethermind, Reth,
  Besu, or Xone validators were observed. The modern geth line's entire mainnet
  presence was six telemetry/explorer nodes, none sealing.
- **Nethermind / Reth** validator modes exist only as experimental nodes on the
  private net2040 devnet; **Besu/Xone**: sync-only local evidence; the legacy
  repo's own Amsterdam program has no EIP-8141 footprint as of the audit date.
- Consequence recorded in the validator matrix audit: with today's fleet, a
  frame-transaction block could not be imported — let alone voted on — by any
  observed production validator. Six-EIP support exists today **only** in the
  uncommitted worktrees described above.
- Architecture compatibility assessment
  (`XDC_HEGOTA_ARCHITECTURE_COMPATIBILITY_REPORT.md`): all six EIPs assessed
  SUITABLE-with-modifications for XDC and consensus-untouching; FOCIL
  (EIP-7805) is a separate heavy-adaptation research track (Phase 1 gap
  analysis only, `FOCIL_XDC_GAP_ANALYSIS.md`).

## 8. Testing and verification evidence (how to reproduce)

- Every geth worktree ships a milestone patch series under
  `/home/tanmay/xdc-fix-work/backups-*/`; the FINAL patches for 8250, 8272,
  7906, 8151, 8298 were re-verified **byte-identical to their staged trees** on
  2026-11-21 (`git diff --cached --binary | cmp`), and the 7906/8151/8298/ethrex
  sha256 sidecars pass `sha256sum -c`. The 8298 staged tree hash matches its
  recorded `git write-tree` hash.
- Per-worktree test logs and sweep comparisons are archived beside the patches
  (e.g. `backups-frame-tx/base-sweep-log.txt` vs `final-test-log.txt`;
  `backups-eip-8151/M4-*-{base,feature}.log`).
- Regression claims are always base-vs-worktree failure-set diffs — the
  baseline has 13 known pre-existing failures and no worktree was ever claimed
  "all green".
- Erigon Stage-A commands and outputs are listed in
  `ERIGON_6_EIPS_PHASE2_IMPLEMENTATION.md` §Test evidence.
- Cross-client evidence: vector set, runner, compare driver, and run logs under
  `cross-client-final/`; closure patch
  `backups-cross-client/ethrex-port-FINAL-closure-20261103.patch` (sha256
  verified).

## 9. Known limitations and incomplete work

- Nothing is committed, integrated into one branch, or published. All six geth
  worktrees and the Erigon tree hold uncommitted work; recovery depends on the
  archived patches (verified, section 8).
- The G1 atomic-batch terminator fix is not yet applied to the 8141 worktree
  (pending review).
- The Erigon tree is mid-Stage-B/C and its `execution/vm` package does not
  compile (section 6); Erigon 8151/8298 are not started.
- Pre-existing baseline failures (13) are documented, not fixed by this work.
- No devnet soak / long-run multi-sealer testing exists for this work — an
  earlier planning document implied otherwise; the Day-3 audit refuted that and
  this report makes no such claim.
- Mempool/policy surfaces are conservative approximations where recorded
  (pool ordering keys, unenforced MAX_VERIFY_* caps, blob-carrying frame txs
  pool-rejected).
- No activation is scheduled or proposed; no production chain config was
  modified; mainnet isolation was absolute throughout.

## 10. Next steps and upstream contribution plan

The harness repository (this repo) remains documentation-only. The source code
lives in two separate source trees and will be contributed separately, in
reviewable units:

1. **XDC go-ethereum fork (six EIPs).** The local fork has no remote by design;
   the plan is to attach a fork remote and push **one branch per EIP in
   dependency order** — 8141 first (including the reviewed G1 fix), then 8250,
   then 8272 and 7906, then 8151, then 8298 — opening one PR per EIP with its
   milestone patch series, test logs, and worktree reports attached. No
   combined multi-EIP mega-commit: 8272/7906/8298 PRs will restate their
   dependency on the 8141/8250 base patches until those land.
2. **Erigon (erigontech/erigon).** Complete Stages B–F (8272, 7906, 8151, 8298,
   integration) on `feat/xdc-hegota-six-eips`, restore a compiling tree first,
   then propose the re-baseline and the new EIPs as separate upstream PRs.
3. **Cross-client artifacts.** The 29-vector suite, the ethrex port patch, and
   the config-audit document accompany the 8141/8250 PRs as conformance
   evidence once mentor sign-off D1–D3 is recorded.
4. **Original worktrees, patches, and commit history are preserved as-is**; the
   patch archives under `backups-*/` remain the byte-exact recovery record.

---

*Every claim above is backed by named worktrees, branches, patches with sha256
sidecars, archived test logs, or dated fleet/audit captures. Where work is
partial, broken, or unvalidated, this report says so explicitly. Verification of
the git states quoted here was re-run on 2026-11-21 (patch↔tree byte
comparisons, sha256 checks, tree-hash match, scoped Erigon builds).*
