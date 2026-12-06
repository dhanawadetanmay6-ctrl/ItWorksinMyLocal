# Nethermind — six EIPs inherited from upstream, XDC changes local

Source: `/home/tanmay/nethermind-upstream`
Remote: `origin` → `https://github.com/NethermindEth/nethermind` (partial clone, `blob:none`)
Branch: `xdc/apothem-legacy-peering` (same commit as local `master`, absent from `origin`)
HEAD: `58b2fb13a` — *fix(tracing): align 4byteTracer and callTracer rejected-call, stack-overflow and SELFDESTRUCT diagnostics with Geth (#16023)* (2026-11-23)

## Upstream vs local — read this first

**The six EIPs are upstream Nethermind code.** This working tree contains no local commit and no
local modification implementing 8141, 8250, 8272, 7906, 8151 or 8298. They arrive with the
upstream history this branch is based on:

- `Nethermind.Core/Specs/IReleaseSpec.cs` declares `IsEip8141Enabled`, `IsEip8250Enabled`,
  `IsEip8272Enabled`, `IsEip7906Enabled`, `IsEip8151Enabled`, `IsEip8298Enabled`.
- Release-spec prototypes: `Nethermind.Specs/Forks/Eip8141Prototype.cs`, `Eip8250Prototype.cs`,
  `Eip8272Prototype.cs`, `Eip7906Prototype.cs`.
- Implementation and tests across `Nethermind.Evm`, `Nethermind.Consensus`,
  `Nethermind.Blockchain`, `Nethermind.TxPool`, e.g. `Eip8151Tests.cs`, `Eip8298Tests.cs`,
  `RecentRootStoreTests.cs`, `FrameTxProcessorTests.cs`, `FrameTxValidationPrefixSimulationTests.cs`.
- Representative upstream commits already in this HEAD history:
  - `2818877f0` feat!: add EIP-8141 max_fee budget for frame transactions (#14374)
  - `ad9f8ca65` feat(eip-8250): select the account nonce with empty nonce_keys and add single-use keys (#14791)
  - `d4b4a577d` test(ethereum-tests): cover EIP-7906 assert frames in state tests (#15210)
  - `3bbe00a60` feat(txpool): track EIP-8151 ecrecover signers as frame-tx code dependencies (#15252)
  - `9fa98b951` fix(rpc): report the EIP-8141 GASPRICE as a frame tx's gas price (#15760)

**The local modifications are XDC plumbing, not EIP work.** `uncommitted-tracked.patch` contains
exactly two files:

- `src/Nethermind/Nethermind.Xdc/XdcModule.cs`
- `src/Nethermind/Nethermind.Xdc.Test/XdcChainSpecTests.cs`

## Contents

| File | Meaning |
|---|---|
| `uncommitted-tracked.patch` | the only local changes: 2 XDC module/test files |
| `upstream-eip-commits.txt` | 72 commits from this HEAD history whose subject matches the six EIP numbers (subject grep, so a few incidental hash matches are included) |
| `source-state.txt` | branch, HEAD, diffstat, file list |

## Status

All six EIPs are present and buildable in this tree per the 2026-11-23 evidence recorded in
`../erigon/untracked/HEGOTA_FIVE_CLIENT_FINAL_REPORT.md`, which also notes focused tests passing
(8151/8298, recent-roots/assertions, frame/8141/keyed-nonce, XDC suites). Those runs were not
repeated while collecting this archive.

## Limitations

- Apothem (Chain ID 51) activation timestamps for the six forks are not set locally.
- Nethermind's remote feature branches for these EIPs are not merged into this local branch by
  this work; the branch is a plain upstream snapshot plus the two XDC file edits.
- The local clone is `blob:none`; older blobs are fetched on demand from `origin`.
