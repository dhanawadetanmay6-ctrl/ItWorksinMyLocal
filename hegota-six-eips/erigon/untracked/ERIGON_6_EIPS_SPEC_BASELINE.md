# ERIGON 6-EIP SPECIFICATION BASELINE — Phase 2, Step 0

**Purpose:** fix the exact specification revision Erigon must follow for the XDC Hegotá implementation, before any code is written.
**Nature:** investigation only. No source code, configuration, tests, or fixtures were modified. No commits/branches/patches. The Phase 1 report (`ERIGON_6_EIPS_PHASE1_AUDIT.md`) was not overwritten.
**Repository examined:** `/home/tanmay/erigon-hegota-audit` @ `087aa1c5b637215511b34f7fd402b2922af1568b` (main, 2026-11-12).
**Protected paths:** `/home/tanmay/xdc-fix-work/go-ethereum` and the XDC Geth EIP worktrees were not accessed.

---

## 1. Task 1 — EIP-8141 / EIP-8250: merged implementation vs pinned vs current spec

### 1.1 Verified implementation baseline

Erigon main implements EIP-8141 + EIP-8250 via PR #25243 (commit `2e2fea3e29`, merged 2026-11-04). The commit message pins the exact spec revisions implemented:

- **EIP-8141 @ `af3a7802c8ea516f717c6013e27d0f529046f007`** (2026-10-09, "define the validation prefix and execution body under Behavior")
- **EIP-8250 @ `e32850647e72d6287b7778c6899007abd1a78b1d`** (2026-10-08, "record keyed nonces in the block access list and price them")

These are the **Bogota devnet-1 pins** (confirmed against the ethpandaops bogota-devnet-1 page, which pins the same hashes; fixtures `tests-bogota-devnet@v1.1.x` match them).

Code-level verification that Erigon matches its pins exactly:

| Spec element | Pinned spec says | Erigon main does | Match |
| --- | --- | --- | --- |
| Fees payload | `fees = [max_priority_fee_per_gas, max_fee_per_gas, max_fee_per_blob_gas]` | `FrameFees{TipCap, FeeCap, BlobFeeCap}` (`execution/types/frame_transaction.go:93-97`) | YES |
| TXPARAM map | `0x04` MAX_FEE_PER_GAS, `0x05` MAX_FEE_PER_BLOB_GAS, `0x06` MAX_COST | `execution/vm/frame_instructions.go:45-52` returns exactly these | YES |
| Signature hash | empty-`msg` signatures elided to `Bytes()` (empty) | `SigningHash()` sets them to `nil` (`frame_transaction.go:594-599`) | YES |
| Legacy nonce selector | `nonce_keys == [0]` | `UsesLegacyNonce()` = `[0]` sentinel (`frame_transaction.go:510-512`) | YES |
| Nonce validity | `nonce_seq == current_nonce_seq(sender, key)` per key | `execution/protocol/frame_transaction.go:79-90` | YES |
| Nonce consumption | keyed: `slot = nonce_seq + 1` at payment approval; `[0]`: increment current account nonce | `execution/vm/frame_transaction.go:105-158` | YES |
| Legacy nonce overflow | payment APPROVE halts if increment would exceed `MAX_NONCE_SEQ` | `ErrNonceUintOverflow` (`vm/frame_transaction.go:117-119`) | YES |
| Keyed intrinsic cost | 12,100 execution gas per non-zero key (EIP-8038 values), incl. floor | `mdgas/intrinsic_gas.go:66,71` | YES |
| First-use state gas | 64 bytes × CPSB 1530 = 97,920 per fresh key | `params.StateGasPerStorageSet` at approval (`vm/frame_transaction.go:143-146`) | YES |

One deliberate guard difference, behaviorally equivalent: Erigon rejects `tx.Nonce == math.MaxUint64` for **all** frame transactions up front (`ErrNonceMax`, `execution/protocol/frame_transaction.go:57-59`); the pin guarantees `nonce_seq < MAX_NONCE_SEQ` for keyed transactions via validity and handles the legacy case at approval. Both paths make such a transaction invalid; only the rejection stage differs. Flag for exact-alignment review if byte-identical error behavior is desired.

### 1.2 Current upstream drafts vs the pins (consensus-visible drift)

EIPs-repo commit history for the two files since the pins:

**EIP-8141 (pin af3a7802, 2026-10-09 → current `dc5d5fa688`, 2026-11-01):**
- `f1bcca1b56` (2026-10-22) "specify GASPRICE under the max_fee budget"
- `67d3e90ce4` / `7372d10a45` (2026-10-25) "charge the EIP-8037 legacy share as extra execution gas"
- `dc5d5fa688` (2026-11-01) "Transaction nonce check boundary"
- Plus the aggregate-fee-model rewrite present in the current draft.

Consensus-visible deltas (pin → current draft):
1. **Fee model / payload:** `fees = [tip_cap, fee_cap, blob_fee_cap]` → `fees = [max_fee, max_priority_fee_per_gas]`. RLP list length changes; `max_fee` is a single aggregate budget across execution + state + blob gas; `max_cost` is computed against the *including block's* base fees; the transaction is invalid if `max_fee < required_max_fee`. This changes hashing, decoding, admission, pool reservation, and settlement math.
2. **Signature hash:** elided empty-`msg` signature bytes are now committed **by byte length** (`signature = len(sig.signature)`), not elided to empty. Different `compute_sig_hash` output for the same transaction → incompatible signatures across revisions.
3. **TXPARAM:** `0x04` becomes `TXPARAM_MAX_FEE` (aggregate budget); `0x05`/`0x06` (`MAX_FEE_PER_BLOB_GAS`, `MAX_COST`) are removed from the table. Wallet/paymaster contracts written against devnet-1 indices break.
4. **GASPRICE semantics:** now `base_fee + max_priority_fee // max_gas` (a lower bound under the aggregate budget), per the 2026-10-22 update.
5. **EIP-8037 legacy-share accounting** charged as extra execution gas (2026-10-25) — affects intrinsic/gas accounting of legacy-envelope content interacting with the two-dimensional model.
6. **Nonce check boundary** clarified against actual pre-state within block execution order (2026-11-01).

**EIP-8250 (pin e3285064, 2026-10-08 → current `1a086d5c67`, 2026-10-19):**
- `56b645be8a` (2026-10-16) "mark single-use keys with MAX_NONCE_SEQ"
- `1a086d5c67` (2026-10-19) "exempt single-use sequence from data pricing"

Consensus-visible deltas (pin → current draft):
1. **Legacy selector encoding:** `nonce_keys == [0]` → `nonce_keys == []`. Payload encoding and all decoding rules change (`[]`+`MAX_NONCE_SEQ` is invalid; key list may be empty; zero key no longer special).
2. **Single-use keys:** `nonce_seq == MAX_NONCE_SEQ (2^64-1)` now means "every selected key must be unused; consumption exhausts each key" (slot set to MAX, never reusable). The pin has no such semantics.
3. **Pricing exemption:** single-use transactions skip `nonce_seq` data pricing (`priced_nonce_seq = b""`); the pin always prices it.
4. Note: the current 8250 payload section still shows the **3-field** fee list — it has not been re-synced to the current 8141 aggregate-fee model. The upstream pair is internally skewed today; whichever baseline is chosen, this inconsistency must be tracked.

**Conclusion for Task 1:** Erigon's merged code is a faithful implementation of the devnet-1 pins, but the live drafts have since moved in consensus-visible ways on exactly the four points called out in the task (aggregate max_fee, sig-hash length commitment, `[]` vs `[0]`, single-use MAX_NONCE_SEQ) plus three more (TXPARAM indices, GASPRICE, legacy-share accounting).

---

## 2. Task 2 — The remaining four EIPs

### 2.1 EIP-8272 — Recent Roots for Frame Transactions
- **Authoritative source:** https://eips.ethereum.org/EIPS/eip-8272
- **Revision:** current master = `5e32ce9abb` (2026-10-08, "deploy recent root contract as standard contract") — **identical to the Bogota devnet-1 pin. No drift.** (Older commits this cycle: 824cbc0b0e gas counting, 20fb52b9b2 canonical-frame design.)
- **Dependencies:** EIP-8141 (hard), EIP-7843 SLOTNUM (hard; Erigon has it in the Amsterdam instruction set).
- **Upstream review state:** no spec-level open issues found; the open review findings are on Erigon's draft implementation PR #25515 (pool head-selection/stale-view handling, activation transitions across reorgs, gossip buffering) — implementation review, not spec ambiguity.
- **Draft ambiguities / consensus-visible notes:** none outstanding between pin and master. The contract is ordinary EVM bytecode (no new opcode), which is why devnet consensus fixtures already pass on main; the work is mempool-prefix policy + slot-aware revalidation + genesis predeploy.

### 2.2 EIP-7906 — Transaction Assertions via State Diff Opcode
- **Authoritative source:** https://eips.ethereum.org/EIPS/eip-7906
- **Revisions:** devnet-1 pin `4be9e59ff8` (2026-10-09, "specify block-level access list recording for TXDIFF and POST_TX"); current master `9099f412d2` (2026-10-27, "say where storage-kept nonce changes appear"). Post-pin commits: `845c9c8cfb` (nonces_changed scoping), `614ed450d0` (authors), `25ac2920ea` (remove TXPARAM 0x06 reference — follows the 8141 fee-model change), `9099f412d2`.
- **Consensus-visible drift (pin → current):** frame mode renamed `POST_TX` → `ASSERT`; `TXDIFF` (0xb7) **dropped entirely**; `EVENTDATACOPY` renumbered 0xb8 → **0xb7**; TXPARAM 0x06 reference removed. Erigon draft PR #25602 implements the **pin** (POST_TX + TXTRACE + TXDIFF + EVENTDATACOPY), so landing it as-is would target an obsolete revision.
- **Dependencies:** EIP-2929, EIP-8141 (hard). 
- **EIP-8253 prerequisite investigation:** the pinned spec's State Difference Semantics contain a *storage-wipe* edge case: a `CREATE` onto an address holding only storage (only possible for pre-EIP-161 zero-nonce/empty-code/non-empty-storage accounts) clears slots the transaction never wrote; enumeration (`TXTRACE`) cannot list them (unbounded prestate iteration), so they are silently absent from `slots_changed`. **EIP-8253** ("Bump nonce of zero-nonce storage accounts", current draft, requires EIP-161/684) retires exactly that account shape via a one-time nonce bump at the fork, restoring "zero nonce + empty code ⇒ empty storage" so no creation can ever inherit storage. PR #25602 states the implementation relies on 8253 being in effect; bogota-devnet-1 sidesteps it by genesis configuration (`DEPLOY_EIP8253_PRESTATE=false`). For XDC this is chain-specific: if EIP-161 rules have been active since XDC genesis and no such genesis allocations exist, the 8253 account list is empty and the EIP is a no-op — but that **must be derived from XDC state, not assumed**.
- **Upstream review state:** PR #25602 carries open review findings (JSON decoder rejecting valid POST_TX frames, TXDIFF prestate gaps after account wipes, nested assertion read-error propagation, access-list gating). All are moot or rewritten if the ASSERT-model draft is targeted instead.

### 2.3 EIP-8151 — Account-Code-Restricted ecRecover
- **Authoritative source:** https://eips.ethereum.org/EIPS/eip-8151
- **Revision:** no devnet pin exists. Current master `af5ea76669` (2026-11-05; note the commit message references an EIP-7851 sync — 7851 is *Declined* for Hegotá per EIP-8081, and 8151 is the surviving standalone mechanism). Last substantive content change: `e2fad38cfe` (2026-10-18, "empty failure output and EIP-8038 access gas") — this is the behavior captured in Phase 1 (empty output on rejection, 6100/3200 gas, BAL read record).
- **Dependencies:** EIP-3607, EIP-7702, EIP-8038 (all present in Erigon main); EIP-7928 BAL interaction (present).
- **Upstream review state:** spec-side fixtures merged in `ethereum/execution-specs#3860` (2026-10-22). The magicians thread shows one open design discussion (CALLER-carve-out vs separate code-less address for hedge wallets) — not a blocker, but watch for late changes.
- **Consensus-visible notes:** gas cost change breaks `staticcall(3000, 1, …)` call patterns post-fork; precompile becomes state-dependent (L2/fault-proof implications documented in the spec).

### 2.4 EIP-8298 — SETCODEFROM Code Reuse Instruction
- **Authoritative source:** https://eips.ethereum.org/EIPS/eip-8298
- **Revision:** no devnet pin exists (explicitly out of bogota-devnet-1 scope). Current master `f4a9f9655e` (2026-10-22, "Add adoption guidance to Security Considerations"). Recent hardening commits: `9bff5ef106` (BAL records adopted code as hash; reject same-tx-created sources), `c2471607ae` (public mempool rules), `fa39156740` (spec gaps found writing tests; opcode assigned `0xA7`).
- **Dependencies:** EIP-3607, EIP-6780, EIP-7702, EIP-7928, EIP-8037, EIP-8038 (all present in Erigon main).
- **Upstream review state:** no Erigon-side work found; spec recently stabilized after test-writing gaps were closed; no execution-spec fixture release known to cover it yet.
- **Consensus-visible notes:** companion relationship with 8151 (8298's security section); interaction with 7906 (code changes must surface in the transaction diff); mempool code-immutability assumptions section added by `c2471607ae`.

---

## 3. Task 3 — XDC Hegotá compatibility

- "Hegotá" is the **Ethereum** upgrade name: **EIP-8081 (Hardfork Meta — Hegotá)**, combining the **Bogotá** execution-layer fork and the **Heze** consensus-layer fork (ethereum.org roadmap: expected mainnet ~Q2 2027, scope unsettled). In EIP-8081, of our six EIPs only **EIP-8141 is "Scheduled for Inclusion"**; **EIP-8250, EIP-8272, EIP-7906, EIP-8151, EIP-8298 (and EIP-8253) are "Considered for Inclusion"** — i.e., not finally scoped even for Ethereum.
- Ethereum ↔ Erigon naming check: Erigon's code-level fork gate is `BogotaTime`/`IsBogota`; "Hegota" appears only in one commit message. So Ethereum-Bogotá (EL) is the Erigon-relevant half of Hegotá.
- **XDC-specific approved specification snapshot or mapping: NOT FOUND.** The authorized audit materials (the Erigon audit clone, the Phase 1 report) contain no XDC specification. Public sources show only the Ethereum Hegotá meta documents above; no XDC Foundation document pinning Hegotá EIP revisions was locatable via public search. Per task rules I did not access local XDC worktrees or project directories.
- **Therefore: the approved XDC Hegotá specification revisions are UNAVAILABLE and require team confirmation.** This report does not assume XDC Hegotá ≡ Ethereum Bogotá/Hegotá and does not select an XDC revision. All recommendations below are conditional on that confirmation.

---

## 4. Task 4 — Baseline matrix

| EIP | Authoritative URL | Exact current revision | Erigon baseline today | Proposed target | Consensus-visible differences (Erigon baseline → target) | Dependencies | Confidence / open questions |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 8141 Frame Tx | eips.ethereum.org/EIPS/eip-8141 | `dc5d5fa688` (2026-11-01) | Merged @ pin `af3a7802` (2026-10-09) | **Current master `dc5d5fa688`**, re-confirmed at implementation start | Aggregate `max_fee` payload+settlement; sig-hash length commitment; TXPARAM 0x04–0x06; GASPRICE formula; EIP-8037 legacy-share charge; nonce-check boundary | 1559, 2718, 2780, 3529, 3607, 4844, 7594, 7702, 7708, 7778, 7825, 7976, 8037 (all present) | High on facts; decision gated on XDC snapshot + devnet interop choice |
| 8250 Keyed Nonces | eips.ethereum.org/EIPS/eip-8250 | `1a086d5c67` (2026-10-19) | Merged @ pin `e3285064` (2026-10-08) | **Current master `1a086d5c67`** (moves with 8141) | `[]` vs `[0]` legacy encoding; single-use `MAX_NONCE_SEQ`; single-use pricing exemption; (upstream 8250/8141 fee-section skew) | 7928, 7976, 8037, 8038, 8141 (all present) | High; must move in lockstep with 8141 decision |
| 8272 Recent Roots | eips.ethereum.org/EIPS/eip-8272 | `5e32ce9abb` (2026-10-08) | Absent (draft PR #25515) | **`5e32ce9abb` = current = devnet-1 pin** | None — pin and master identical | 7843 (present), 8141 | Highest of the six; no drift |
| 7906 Assertions | eips.ethereum.org/EIPS/eip-7906 | `9099f412d2` (2026-10-27) | Absent (draft PR #25602 implements the Oct-09 pin) | **Current master `9099f412d2`** (ASSERT model), re-check at start | Pin→master: POST_TX→ASSERT rename; TXDIFF dropped; EVENTDATACOPY 0xb8→0xb7; TXPARAM-0x06 reference removed; nonces_changed scoping | 2929, 8141; EIP-8253 soft prerequisite (chain-state-dependent; likely no-op on XDC, must be derived) | Medium-high; spec still receiving semantic edits (Oct 27) |
| 8151 Restricted ecRecover | eips.ethereum.org/EIPS/eip-8151 | `af5ea76669` (2026-11-05); content @ `e2fad38cfe` (2026-10-18) | Absent | **Current master `af5ea76669`** | N/A (greenfield in Erigon); gas 6100/3200; empty-output rejection; BAL read | 3607, 7702, 8038, (7928 BAL) (all present) | High; watch magicians carve-out discussion |
| 8298 SETCODEFROM | eips.ethereum.org/EIPS/eip-8298 | `f4a9f9655e` (2026-10-22) | Absent | **Current master `f4a9f9655e`** | N/A (greenfield); opcode `0xA7`; BAL-as-hash adoption record; same-tx-source rejection; mempool rules | 3607, 6780, 7702, 7928, 8037, 8038 (all present) | Medium-high; no devnet/fixture coverage yet |

### Recommendations (per EIP)
1. **8141/8250: re-baseline from the devnet-1 pins to current EIPs master.** Rationale: Hegotá mainnet is ~Q2 2027 and devnet-1 is transient; the merged code is architecturally compatible (frame engine, pool, receipts all carry over; the changes are localized to payload/fees/hash/nonce encoding). Re-confirm the exact master hash at implementation start because both files are receiving weekly consensus-visible edits.
2. **8272: target `5e32ce9abb`** (= devnet-1 pin = current master). Zero drift; complete/land PR #25515.
3. **7906: target current master `9099f412d2` (ASSERT model)**, not the pin that PR #25602 implements; resolve the EIP-8253 question for XDC state first.
4. **8151: target current master `af5ea76669`.** Independent, smallest surface.
5. **8298: target current master `f4a9f9655e`.** Independent; no devnet exists, so XDC-side test vectors will be needed.

### Decisions requiring explicit team approval
1. **XDC Hegotá spec snapshot:** none was found in authorized materials or public sources. Confirm the approved XDC revisions (or confirm that current EIPs master, gated behind an XDC fork timestamp, is the intended target). *Blocker for all six.*
2. **Baseline policy:** current-master tracking (recommended) vs staying on bogota-devnet-1 pins for devnet interop. Affects 8141, 8250, 7906.
3. **Fork gating on XDC:** whether all six ride one Hegotá/Bogotá-equivalent timestamp or 8151/8298 get separate gates (Erigon main today has only `BogotaTime`).
4. **EIP-8253 on XDC:** adopt-with-derived-list vs rely on EIP-161-since-genesis (after verifying against XDC state) vs implement 7906's storage-wipe handling without it.
5. **Upstream reuse:** port/complete Erigon draft PRs #25515 (8272) and #25602 (7906, needs ASSERT-model rework) vs fresh implementation in the XDC tree.

### Unresolved questions
- Whether a bogota-devnet-2 with updated pins is imminent (would shift recommendations 1-3).
- Whether EIP-8141's fee model stabilizes before Hegotá SFI freeze (it changed as recently as 2026-10-22/11-01).
- Whether the 8250 payload section gets re-synced to the 8141 aggregate fee model upstream.
- Fixture availability for 8151/8298 in a `tests-bogota-devnet` (or successor) release; 8151 spec-side fixtures already merged (`execution-specs#3860`), 8298 none known.
- XDC chain-state facts needed for 8253 (pre-EIP-161-shaped accounts) and for genesis predeploys (expiry verifier, nonce manager, recent-root contract).

---
*Prepared 2026-11-12. Evidence: Erigon main @ `087aa1c5b6`; ethereum/EIPs pinned and current revisions (hashes above); ethpandaops bogota-devnet-1 notes; EIP-8081 Hegotá meta; ethereum.org/roadmap/hegota; erigontech/erigon PRs #25243/#25515/#25602, issue #25241; ethereum/execution-specs#3860. Investigation only — no code modified.*
