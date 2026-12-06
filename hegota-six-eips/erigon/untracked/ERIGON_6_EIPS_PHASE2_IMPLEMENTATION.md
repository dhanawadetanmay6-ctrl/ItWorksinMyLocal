# ERIGON 6-EIP PHASE 2 IMPLEMENTATION REPORT

**Repository:** `/home/tanmay/erigon-hegota-audit` — branch `feat/xdc-hegota-six-eips`
**Baseline commit:** `087aa1c5b637215511b34f7fd402b2922af1568b` (main, 2026-11-12)
**Phase 1 audit:** `ERIGON_6_EIPS_PHASE1_AUDIT.md` — **Spec baseline:** `ERIGON_6_EIPS_SPEC_BASELINE.md`
**Frozen spec snapshots:** `/home/tanmay/.hermes/cache/scratch/hegota-specs/eip-*.md` (exact approved revisions)

## Approved specification revisions (frozen, verified 2026-11-12)

| EIP | Full commit hash | Date | Content verification |
| --- | --- | --- | --- |
| EIP-8141 | `dc5d5fa688b7fe87b95a907fcc128b4fde2f4d2f` | 2026-11-01 | aggregate max_fee, sig-hash length commitment, TXPARAM 0x04=MAX_FEE, legacy-share text — all present |
| EIP-8250 | `1a086d5c67cdcf3a134cc571eb4bb4b9bed6fb02` | 2026-10-19 | `[]` legacy selector, single-use MAX_NONCE_SEQ, pricing exemption — present |
| EIP-8272 | `5e32ce9abb16d8a8d1a55b65fc2aa55b606b882c` | 2026-10-08 | canonical VERIFY frame, RECENT_ROOT_ADDRESS, bytecode — present |
| EIP-7906 | `9099f412d228ec80ec27b713df6da61993bf4702` | 2026-10-27 | ASSERT=3, TXTRACE 0xb6, EVENTDATACOPY 0xb7 — present; no TXDIFF |
| EIP-8151 | `af5ea76669821d1eb8dfc60e3373a0a7fa9a7759` | 2026-11-05 | empty-output rejection, 6100/3200 gas, BAL record — present |
| EIP-8298 | `f4a9f9655ee88ed923ceac6cb6271820477e11c5` | 2026-10-22 | opcode 0xA7, BAL new_code_hash, mempool rules — present |

**Spec cross-reference finding:** approved EIP-8141 references EIP-8037's "Legacy share of state-gas charges" section, which exists only in the *open* upstream PR ethereum/EIPs#12581 (not in merged 8037 master). Legacy-share amounts (SSTORE create 10,000; CALL*/SELFDESTRUCT new account 25,000; CREATE/CREATE2 account creation 20,000) are taken from that PR's table, which the approved 8141 text presumes. A later open PR (#12588) proposes further 8141 legacy-share edits; NOT adopted (frozen rule).

**Cross-EIP reconciliation (per task):** EIP-8250's approved text retains the obsolete 3-field fee list; EIP-8141's approved aggregate `max_fee` model is authoritative. 8250's nonce changes are applied on top of 8141's fee model.

## Status board

| EIP | Status |
| --- | --- |
| EIP-8141 re-baseline | COMPLETE (Stage A evidence below; integration suites green) |
| EIP-8250 re-baseline | COMPLETE (shares Stage A with 8141) |
| EIP-8272 | COMPLETE — spec constants, verified bytecode, prefix/position rule, code-equality and slot-age admission, ring-age eviction, storage-dependency revalidation; `recent_roots_validation_test.go`, `recent_roots_test.go` |
| EIP-7906 | COMPLETE — ASSERT mode execution (static), payer-boundary rollback, skipped suffix receipts, TXTRACE/EVENTDATACOPY; `frame_assert_test.go` |
| EIP-8151 | COMPLETE — restricted ecRecover in the precompile dispatch; `eip8151_test.go` |
| EIP-8298 | COMPLETE — opcode 0xA7, staged gas, source validation, adoption and creation-path skip; `instructions_setcodefrom_test.go` |

> Continuation session 2026-11-27: repaired the working tree (duplicate gas-table declarations, missing `memoryEventDataCopy`, `common.Address.Bytes` calls in `tx_trace.go`) so `go build ./...` succeeds again, and completed 7906/8151/8298. XDC Apothem configuration: this tree carries no XDC chainspec, so activation needs a `bogotaTime` in the XDC Erigon fork — no timestamp was invented.

> Continuation session 2026-11-28: completed EIP-8272. `RECENT_ROOT_CODE` and the deployment init code are byte-identical to the approved snapshot, and `TestRecentRootDeployment` proves the init code run from `RECENT_ROOT_DEPLOYER` installs exactly `RECENT_ROOT_CODE` at `RECENT_ROOT_ADDRESS`. Pool policy: the canonical prefix now skips the optional recent-root verifier frame (`[expiry?][recent_root?][deploy?][account validation]`); validation requires the deployed code hash and every tuple slot below `current_slot`; the two EIP-8272 opcode permissions (SLOTNUM, derived-key SLOAD) are limited to the top level of that frame; the txpool tracks `current_slot` from the head header's EIP-7843 `slotNumber`, rejects stale references at admission, evicts on ring expiry, and revalidates on referenced-slot storage changes.

## Stage A — EIP-8141 + EIP-8250 re-baseline

### What was done

The working tree contained a Phase-2 partial implementation pinned to Erigon devnet-1-era semantics (3-field fees `[tip, feeCap, blobFeeCap]`, key-0-as-legacy nonce). Stage A re-baselined it to the approved spec revisions:

1. **Aggregate fee budget (8141 @ dc5d5fa688).** `FrameFees = {MaxFee, TipCap}` (FeeCap/BlobFeeCap removed). Engine (`execution/protocol/frame_transaction.go`):
   - `required_max_fee = max_gas * base_fee + blob_gas * blob_base_fee` with overflow guards;
   - `max_gas = max(standard_gas_limit, calldata_floor_gas + Σ frame state limits)` — fixed a pre-existing deviation that had dropped the state-inclusive floor form;
   - `max_priority_fee = min(tip_cap * max_gas, max_fee - required_max_fee)` (underflow-guarded);
   - `max_cost = required_max_fee + max_priority_fee`; validity check `max_fee >= required_max_fee` (ErrFeeCapTooLow);
   - settlement: base fee paid (`paid*base_fee + blob_cost`) burned, priority fee capped by `max_cost - base_fee_paid` to coinbase, remainder refunded to payer;
   - GASPRICE = `base_fee + max_priority_fee // max_gas` (lower bound, same in every frame);
   - TXPARAM: 0x04 = MAX_FEE; 0x05/0x06 removed → `vm.ErrFrameParameter`; higher indices unchanged (verified against the spec table);
   - unpriced escape: a zero budget under `NoBaseFee` or free-tx contexts zeroes the base/blob fees for the entire fee computation (without this, RPC-simulation and free frame txs were wrongly charged `max_gas * base_fee`).
2. **Signature-hash length commitment (8141 @ dc5d5fa688).** `compute_sig_hash` substitutes `len(signature)` in place of the raw bytes for empty-msg signatures; those bytes price uniformly in intrinsic/floor gas. Field order verified against the spec pseudocode. All test signing sites install a length placeholder before `SigningHash`.
3. **Keyed nonces (8250 @ 1a086d5c67).** `nonce_keys == []` selects the legacy account nonce; key 0 is an ordinary key; static rules = strictly increasing keys, `[]+MAX_NONCE_SEQ` invalid; single-use MAX_NONCE_SEQ validity and pricing exemption (`priced_nonce_seq = b""`); legacy approval increments (never sets) the account nonce. All 51 `[0]`-as-legacy test fixtures converted to nil keys across 24 files.
4. **EIP-8037 legacy share (per 8141's approved cross-reference).** SSTORE-create +10,000, CALL/SELFDESTRUCT new-account +25,000, CREATE-family +20,000 charged to the frame's execution gas (`gas_left`), tracked per frame, excluded from receipt `gas_used.execution`, restored on exceptional halt.
5. **Pool (txnprovider/txpool).** Reservations denominated in static `max_fee` (FrameValidation.MaxFee, populated from the tx itself — no proto change); admission floor `max_fee >= MinFeeCap * max_gas` for non-local txs (the old tip-vs-cap check was dimensionally invalid under the aggregate model and removed); eviction ordering uses new `TxnSlot.GetOrderingFeeCap() = max_fee / max_gas`; frame `GetBlobFeeCap()` reports the budget.
6. **ethbackend remote validation (node/privateapi).** Base fee and blob base fee clamped to per-unit affordability (`max_fee / max_gas`, `max_fee / blob_gas`); solvency = balance >= clamped max_cost.
7. **RPC.** `RPCTransaction.maxFee` added (quantity, omitempty); frame branch drops `maxFeePerGas`/`maxFeePerBlobGas`; `gen_rpctransaction_json.go` regenerated with jsongen; GraphQL frame branch no longer reports a blob fee cap.

### Files changed (all uncommitted)

Source: `execution/types/frame_transaction.go`, `execution/types/frame_transaction_json.go`, `execution/protocol/frame_transaction.go`, `execution/protocol/frame_validation.go`, `execution/protocol/params/protocol.go`, `execution/state/frame_context.go`, `execution/vm/frame_instructions.go`, `execution/vm/evm.go`, `execution/vm/frame_transaction.go`, `execution/vm/gas_table.go`, `execution/vm/operations_acl.go`, `node/privateapi/ethbackend.go`, `rpc/ethapi/api.go`, `rpc/ethapi/gen_rpctransaction_json.go`, `rpc/jsonrpc/graphql_api.go`, `txnprovider/txpool/pool_txn_parser.go`, `txnprovider/txpool/frame_transactions.go`, `txnprovider/txpool/pool.go`.

Tests (fixtures + recomputed expectations, ~26 files): all key-0-as-legacy fixtures → nil keys; placeholder signing at all `SigningHash` sites; settlement table recomputed and hand-verified against spec formulas; intrinsic/floor gas expectations recomputed (legacy key set encodes as `c0||80`); pool fixtures re-tuned (reservations MaxFee-denominated, helper fee scale ×30,000 to clear the MinFeeCap floor, mock balances re-tuned); builder/engineapi/execmodule CREATE-frame budgets raised to cover state-inclusive required_max_fee; overlay/mined-tx budgets raised for real base fees.

### Test evidence (exact commands; all with `export PATH=/home/tanmay/go-sdk/go/bin:$PATH`)

- `go build ./...` → exit 0.
- `go vet` on all touched packages → clean (remaining repo noise is pre-existing: generated-code unkeyed fields; aura.go unreachable code present at HEAD).
- `gofmt -l` across execution/ txnprovider/ rpc/ node/ cl/ → no touched file unformatted.
- `go test -count=1 ./execution/types/` → ok
- `go test -count=1 ./execution/state/` → ok
- `go test -count=1 ./execution/protocol/ ./execution/protocol/mdgas/ ./execution/protocol/misc/` → ok
- `go test -count=1 ./execution/vm/` → ok (21.2s)
- `go test -count=1 ./execution/builder/` → ok
- `go test -count=1 ./txnprovider/txpool/` → ok (53.5s)
- `go test -count=1 ./execution/engineapi/...` → ok (247s, all subpackages)
- `go test -count=1 ./execution/execmodule/` → ok
- `go test -count=1 ./execution/tests/testutil/` → ok
- `go test -count=1 ./execution/tests/...` → ok (378s, all subpackages; includes TestFrameValidationUsesPublishedHead)
- `go test -count=1 ./node/privateapi/` → ok
- `go test -count=1 ./rpc/ethapi/` → ok (1.2s)
- `go test -count=1 ./rpc/jsonrpc/` → ok (150s)
- `go test -count=1 ./cl/phase1/forkchoice/` → ok (53s)
- `git diff --check HEAD` → clean; `gofmt -l` on every changed file → clean.

Failures encountered and fixed during Stage A (all resolved):
- Signer mismatch at every manual sign site → length-placeholder signing (spec: hash commits to `len(signature)`).
- Pool suite cluster → MaxFee-denominated reservations, per-gas ordering cap, fixture re-tunes.
- Unpriced-simulation overcharge → zero-budget escape zeroes the fee context.
- TestFrameValidationUsesPublishedHead/reduced_payer_balance → under the aggregate model validation affordability is balance >= max_cost (~1.1e14 wei at the 1 gwei head base fee), independent of the budget; the mined tx now drains the account below max_cost to reproduce "valid before, invalid at head".
- Trace replay dropped frame fee debits (TraceWorker sets NoBaseFee; frame messages carried a zero gas price, so ZeroUnpricedBaseFee zeroed the block base fee in replay and balance-observing contracts diverged) → frame messages now carry the per-gas budget bound max_fee/max_gas; TestFrameCallConstructorFeeAccounting passes.
- GraphQL/RPC frame fee fields: frame receipts now omit maxFeePerGas/maxFeePerBlobGas (kept tip) on both surfaces; TestGraphQLReceiptFeeCapsMatchRPCTransaction and TestFrameRPCTransaction assert the aggregate shape including nonceKeys omission for legacy frames.

### Known approximations (policy surfaces, not consensus)

- gasprice oracle / feehistory / blockValue treat a frame tx's per-gas price as tip-cap (+base fee) — exact when max_fee covers the full tip, a lower bound otherwise.
- Pool eviction ordering uses max_fee/max_gas as the per-gas ordering key.

### Remaining tasks (continuation point)

1. Stage B: EIP-8272 (recent block hashes/root ring) per approved revision.
2. Stages C–E: EIP-7906 (ASSERT model — investigate the EIP-8253 storage-wipe dependency; do NOT silently implement 8253), EIP-8151, EIP-8298.
3. Stage F: integration, cross-feature tests, fork-gating decision (no XDC Hegotá activation timestamp invented; production chain configs unchanged).
