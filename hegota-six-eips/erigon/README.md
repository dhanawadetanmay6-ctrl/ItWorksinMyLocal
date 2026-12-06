# Erigon — six-EIP implementation (uncommitted)

Source: `/home/tanmay/erigon-hegota-audit`
Remote: `origin` → `https://github.com/erigontech/erigon` (no fork remote configured)
Branch: `feat/xdc-hegota-six-eips`, **same commit as local `main`**
HEAD: `087aa1c5b6` — *cl/beacon/handler: return 404 for unavailable randao mixes (#26152)* (2026-11-12)

All six-EIP work in this client exists **only as uncommitted changes** on top of `087aa1c5b6`.
There is no Erigon commit containing it, and no stash.

## What is here

`uncommitted-tracked.patch` — 50 tracked files, 1026 insertions / 316 deletions. Main areas:

| Area | Files |
|---|---|
| Frame transactions (8141) | `execution/protocol/frame_transaction.go`, `execution/protocol/frame_validation.go`, `execution/types/frame_transaction.go`, `execution/types/frame_transaction_json.go`, `execution/vm/frame_instructions.go`, `execution/vm/frame_transaction.go`, `execution/state/frame_context.go` |
| Keyed nonces (8250) | `execution/state/intra_block_state.go`, `txnprovider/txpool/frame_transactions.go`, `txnprovider/txpool/pool.go`, `txnprovider/txpool/pool_txn_parser.go` |
| Opcode / gas wiring | `execution/vm/jump_table.go`, `execution/vm/opcodes.go`, `execution/vm/gas_table.go`, `execution/vm/memory_table.go`, `execution/vm/evm.go`, `execution/vm/operations_acl.go`, `execution/protocol/params/protocol.go` |
| RPC / API surface | `rpc/ethapi/api.go`, `rpc/ethapi/gen_rpctransaction_json.go`, `rpc/jsonrpc/graphql_api.go`, `node/privateapi/ethbackend.go` |
| Tests | 20 `*_test.go` files across `execution/`, `rpc/`, `txnprovider/`, `cl/` |

`untracked/` — 13 files:

- New source: `execution/vm/instructions_setcodefrom.go` (8298), `execution/vm/tx_trace.go` (7906),
  `execution/state/tx_diff.go` (7906), `execution/types/recent_roots.go` (8272)
- New tests: `execution/vm/eip8151_test.go`, `execution/vm/instructions_setcodefrom_test.go`,
  `execution/protocol/frame_assert_test.go`, `execution/protocol/recent_roots_validation_test.go`,
  `txnprovider/txpool/recent_roots_test.go`
- Reports: `ERIGON_6_EIPS_PHASE1_AUDIT.md`, `ERIGON_6_EIPS_SPEC_BASELINE.md`,
  `ERIGON_6_EIPS_PHASE2_IMPLEMENTATION.md`, `HEGOTA_FIVE_CLIENT_FINAL_REPORT.md`

## Status

All six EIPs are represented in the diff. EIP-8141 and EIP-8250 already exist in upstream Erigon
(PR #25243, *execution, txpool: replace AA with EIP-8141 frames and EIP-8250 keyed nonces*); the
local diff extends them and adds 8272, 7906, 8151 and 8298.

Integration-level verification is outstanding: the recorded build/test evidence covers focused
packages only. Apothem (Chain ID 51) chainspec and activation timestamps are not added — the
client has no XDC Apothem genesis in tree.

## Notes

- Because the work is uncommitted, this patch is the only durable copy outside the local
  working tree. `git apply --check --reverse` confirms it exactly describes that tree.
- The four Markdown reports are untracked in the source repository and are included verbatim.
