<!-- Requested by Andrew 2026-12-05 as a v0.5.0 task that comes before Themis ingestion. Drafted by a DeepSeek subagent, citations spot-checked; preliminary until a v0.5.0 grill-me locks it. -->
# v0.5.0 preliminary plan — repeatable Tier 0 upgrade path (ships before Themis ingestion)

Status: preliminary, pre-grill-me. No checkpoints, no code. Grounded in `docs/roadmap.md`,
`docs/v0.4.0/checkpoints/M3.md` (CP 3.12), `internal/contract/{lock,manifest,ratchet}.go`,
`Makefile:56-76`, `internal/version/version.go`, `docs/manifest.md`.

## 1. Goal and the invariant

Tartarus gains **one repeatable upgrade path** for its own Tier 0 code, applied on every release
step (0.5.0 → 0.5.1 → 0.6.0 → 0.6.1 …), not a one-shot script. This implements roadmap rule 5
("every release upgrade raises all C code Tartarus relies on to that release's quality bar",
`docs/roadmap.md`, axiom 5) and is the on-ramp to v0.6.0, where Tartarus itself becomes Tier 0 C89
(`docs/roadmap.md`, "v0.6.0 — Ascension") and must be upgraded by the same machinery it uses on others.

**Invariant (release-blocking):** after upgrading to release N, every Tier 0 slice passes release
N's *full* gate set with **zero deviations**, or release N does not ship. No "we'll fix it in N+1".

Today's baseline is not clean: the in-repo cores still carry 0.3.0 locks
(`core/t_json/.tartarus-lock.json:2-4`: `schema_version: 1`, `tartarus_version: "0.3.0"`,
`rulebook_rev: 3`) because CP 3.12 explicitly refused to upgrade the in-repo cores
(`docs/v0.4.0/checkpoints/M3.md:564`). So the first application of this path is real work, not a
no-op — and the tool it builds is a generalization of CP 3.12's `tartarus upgrade --to 0.4.0`
(`M3.md:515`), which only accepts `0.4.0` and only migrates v1→v2.

## 2. Inventory — what "all Tier 0 code" is

Enumerated, not hand-listed, and versioned in the release:
- `core/*` — 8 slices as of CP 6.4 (`t_u64` added; the v0.4.1 runtime split would make 10), each with a
  `.tartarus-lock.json`. The count is never hand-written into a gate: the inventory is generated from the
  `Makefile` dogfood list, and the gate fails on a slice the inventory misses.
- `examples/*` — the slices under `examples/` (5 as of 2026-12-08; counted by the generator, never by hand); only those whose manifest declares (or defaults
  to) `compliance: portable` are Tier 0 (`internal/contract/manifest.go:37-50,112`).
- shared runtime/headers in `include/` and `tools/tartarus-lint`, which are stamped too.
- **future self-hosted Tartarus** (v0.6.0): the C89 rewrite of `cmd/` + `internal/`. [**Dropped (Andrew, 2026-12-16, Go until Ambrosia):** no C89 rewrite; the path applies to the C slices, Themis and the seed path, and to the Ambrosia host after Ascension.]

Proposed: `upgrade/tier0-inventory.json` (new) records slice roots + required tier per release; a
gate fails if a slice exists on disk that the inventory does not cover, so the set can only be
extended deliberately, never silently shrink.

## 3. The migration unit: ordered, chained N → N+1

- One migration **per release step**, `N → N+1` only, chained; skipping is refused. `--to N+2`
  runs the chain N→N+1→N+2 and reports each step.
- A migration is **data, not code**: `upgrade/migrations/<from>-to-<to>.json` (new) with two lists.
- **Class A, mechanical** (safe, byte-verified): version bump (`VERSION` → `go generate` →
  `internal/version/version.go:9`), manifest `schema_version` + `tartarus_version`
  (`manifest.go:101-102`), stamp first-line `version=`/`schema=` rewrite (`docs/manifest.md:56`),
  lock re-pin.
- **Class B, needs judgment**: source changes required by new gates/rules. Never auto-applied —
  emitted as a per-slice work list in the dry-run plan.
- Same safety shape CP 3.12 proved: dry-run by default, `--apply`, idempotent, refuse and write
  nothing if a locked file differs beyond the verified stamp-only substitution (`M3.md:531`).

## 4. Locked contracts, handled honestly

- **Old locks stay verifiable.** Migration order: validate against the *old* lock first (header,
  tests, formal harnesses, manifest must hash exactly as locked, `internal/contract/lock.go:331-352`),
  then rewrite, then re-pin. The previous digest lands in the amendment's `prev_digest`
  (`lock.go:52-57`), so the audit trail survives.
- **Two distinct mechanisms, never mixed:** (a) per-slice `amend` with a recorded reason, which
  consumes `max_amendments` (default 3, `manifest.go:16-17,130`); (b) a **release-level
  re-baseline** — one logged, release-scoped re-lock for the mechanical part, flagged
  `mechanical: true` and budget-free, exactly as CP 3.12 established (`M3.md:531(d)`, `M3.md:543`).
- **Honesty limits:** a mechanical re-lock may only change manifest version fields, stamp lines and
  lock digests. Any other byte difference must refuse and fall through to (a) with a real reason.
  A re-baseline is recorded in the release plan with the per-slice list, never silently.

## 5. Verification gate: release-blocking `upgrade-dogfood`

- Extends `Makefile:56-76` (`dogfood`, which today copies each `core/*` slice to a temp dir and
  verifies it with the *same* release's binary) with a chain lane: take the **previous release's
  Tier 0 tree** (checked-in fixture of tag N), run the N→N+1 migration with the new binary, then
  that release's full gate set. Zero deviations.
- A second, separate lane runs the new binary on the **old, unmigrated** locks to prove old locks
  still verify (or fail loudly with `T-L0-VERSION-SKEW`, `M3.md:533`) — separating "lock still
  valid" from "migration required".
- **Ratchet, shrink-only.** `internal/contract/ratchet.go:41-50` only ratchets L1 style/MISRA/AST,
  so Tier 0 correctness gates are already a hard floor (`ratchet.go:156-169`). Add a release-level
  ratchet over per-slice deviation counts and tier claims: the bar may only rise
  (auto-shrink pattern, `ratchet.go:226-231`). A new release may not lower any slice's bar.

## 6. Where new rules come from

Every new rule or gate ships with (a) its Class A migration, and (b) an explicit **manual-fix list**
in the release plan with a count ("N slices × M findings"), so the work is visible at plan time and
cannot be absorbed silently. A rule with a manual-fix list that is not burned down by the release
blocks the release (§1). `rulebook_rev` is not bumped by migrations; it gets its own migration
`10.1`, as CP 3.12 deliberately did not touch it (`M3.md:527,564`).

## 7. Open questions for the grill-me

1. Does the release-level re-baseline live in `.tartarus-state.json` amendments, or in a new
   release-scoped file? (Budget interaction is the deciding factor.)
2. Is the previous release's Tier 0 tree a checked-in fixture, or rebuilt from the git tag at gate
   time? (Fixture = reproducible offline; tag = no duplication.)
3. Should `examples/*` be held to the full Tier 0 gate set, or to a reduced "example" bar?
4. Does a new rule that needs judgment ever get a temporary recorded deviation with an expiry
   release, or is zero deviations absolute?
5. Convergence for self-hosted Tartarus at v0.6.0: does the C89 rewrite get upgraded by the [**Moot (Andrew, 2026-12-16, Go until Ambrosia):** no C89 rewrite.]
   *bootstrapped* binary (self-hosting from birth) or by the last Go binary once?
6. Do patch releases (0.5.0 → 0.5.1) take the full chain lane, or only minors?

### Recommended answers (2026-12-08, for the grill-me)

- Q3: `examples/*` slices whose manifest is `compliance: portable` are Tier 0 and take the full gate set.
- Q4: no deviations, ever; an item with an expiry release is a scheduled rule change in the migration registry, not a deviation.
