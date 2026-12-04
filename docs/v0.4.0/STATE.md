# v0.4.0 progress state

> Read `RESUME.md` first. This file is the single progress pointer. Workers update it at the end of every checkpoint.

| Field | Value |
| :- | :- |
| Plan revision | Rev 8.1 (Rev 8 + Q43/Q44 preprocessor-free Tier 0, 279 checkpoints), signed off by Andrew 2026-12-04 |
| Milestone | M0: Trust baseline and repo hygiene (in progress) |
| **Current** | none |
| **Next** | **CP 0.1: Generate the version from one `VERSION` file** |
| Milestone go-ahead (D1) | given for M0 (Andrew, 2026-12-04; local commits only, pushes and tags confirmed separately) |
| Last tag | `v0.3.0` |

## Done log

| Date | CP | Result |
| :- | :- | :- |
| 2026-12-04 | 0.0 | Plan pack installed at `docs/v0.4.0/` (19 checkpoint files); repo copy is canonical. |

## Notes for later

- CP 0.0 card: Do step 3 (edit repo `RESUME.md`) conflicts with Verify (repo `RESUME.md` byte-identical to the pack). Resolved by applying the same one-paragraph edit to the pack's `RESUME.md`; no test weakened. The pack folder is superseded.
- CP 0.0: `evidence.md` §4.3 still named the removed Rev 7 permits (Done-when bullet 5 failed). Replaced the 6 permit answers and the 19.2 "permit" row with the Rev 8 compliant mechanisms from `plan.md` §1, in both the pack and the repo copy (still byte-identical).
- **Plan-wide Verify defect (RESOLVED 2026-12-04, see the next note):** under `set -euo pipefail`, a `! cmd` line never aborts the script (bash ignores errexit for `!`-negated pipelines), so every `! grep …` expected-empty check in the cards passes even when it matches. `_TEMPLATE.md` line 16 prescribes this form. Proposed fix: one sweep rewriting each `! grep …` Verify line to `! grep … || false` (or `test "$(… | grep -c …)" -eq 0`), plus the template rule. Until then, workers append `|| false` when running Verify (stricter, never weaker). CP 0.0 was verified that way.
- 2026-12-04, plan fix applied at Andrew's request: all 72 negated Verify checks in `M*.md` now end in `|| false`; `_TEMPLATE.md` and `RESUME.md` state the rule. Also fixed 3 M10 Verify blocks (10.x cards at M10.md lines ~281/333/385) where a check had been spliced inside the `trap '…cleanup…' EXIT` string; all 279 Verify blocks now pass `bash -n`.
