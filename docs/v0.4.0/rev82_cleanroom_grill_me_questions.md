# Grill-me: Rev 8.2 enforced clean-room process (2026-12-06)

Plan of attack: `docs/v0.4.0/plan.md` (Rev 8.1 -> Rev 8.2), `docs/v0.4.0/STATE.md` (Next, Notes for later), `docs/v0.4.0/checkpoints/M4.md`, `M5.md`, `M13.md`, `M14.md`, `index.md`, `milestones.md`.
Decision log: `docs/v0.4.0/rev82_cleanroom_grill_me_questions_decisions.md`.
Weighing: enforceable clean-room provenance for every Tier 0 slice (no honour system), zero-deviation MISRA C:2025, zero performance penalty (>= 1.00x upstream), and shrink-only foreign dependencies (Q26).

Facts found before asking:
- Upstream clones currently sit inside `~/Work` (e.g. `~/Work/<checkout>`), which is mounted read-only into the `subagent` MCP jail as `/workspace`. Any implementer subagent can read them today.
- `core/t_json` (and `tartarus-json`) is confirmed derived from the reference JSON tokenizer (MIT); `THIRD-PARTY-NOTICES.md` and `tartarus-json` commit `cf442dd` carry the MIT notice until the clean-room redo lands. `t_json_escape_str` has no counterpart in the reference implementation.
- `core/t_sha256` claims clean-room against the reference SHA-256 (public domain) and FIPS 180-4, and has not been mechanically audited.
- `L4-bench` (CP 5.5) lands in M5, after M4. Q16 and CP 5.5 / 13.11 / 13.13 currently set `0.95x` for cores and `1.00x` only for forks (CP 14.3 / 14.4).
- M13 currently schedules four `core/t_json` upgrade cards (CP 13.8 status enum, 13.9 escape required-capacity, 13.10 64-level depth limit, 13.11 table-driven scanning at `>= 0.95x` of the reference implementation) and four `core/t_sha256` cards (CP 13.12–13.15).
- Already locked (Andrew, 2026-12-06; not re-asked): all Tier 0 code in Tartarus or a Tartarus Tier 0 repo must be clean-room regardless of upstream licence; redos are specified from the original upstream (never our derived code); clean-room acceptance must beat upstream on capability and performance (`>= 1.00x`); no clean-room claim without locked evidence and a passing similarity gate.

## Questions

### Q1. Visibility boundary for upstream reference checkouts (spec role vs implementer role)
Where should upstream reference checkouts live so the implementer cannot read them?
- **A (Recommended):** Move all upstream reference checkouts out of `~/Work` to a dedicated host directory (e.g. `~/Reference/`) never mounted into the implementer's subagent jail; add a clean-room pre-check that fails if any declared upstream path is inside `~/Work`. Only the spec-extractor role (or a dedicated read-only upstream mount) reads it.
- **B:** Keep clones in `~/Work` and mask them with `--tmpfs` overlays in the subagent container.
- **C:** Fetch upstream only as a temporary `/tmp` checkout during spec extraction and delete it before implementation.
- **D:** Question / comment

### Q2. Code-free spec format and mechanical spec gate
What format should clean-room spec documents use, and what should `L0-cleanroom-spec` reject?
- **A (Recommended):** Structured Markdown (`spec.md`: Purpose, Public Contract & Invariants, Edge Cases & Error Semantics, Black-Box Test Vectors, Out-of-Scope / Upstream Gaps) checked by a pure-Go gate `L0-cleanroom-spec` (`T-L0-CLEANROOM-SPEC`) that rejects fenced C/C++ code blocks, C statement/preprocessor syntax (`#include`/`#define`, `{ ... ; }`), and non-generic internal identifiers extracted from upstream (e.g. `toksuper`, and any helper carrying the upstream project's own prefix).
- **B:** Structured Markdown rejecting only fenced C code blocks and exact multi-line upstream substrings (no identifier denylist).
- **C:** Machine-readable JSON/YAML spec schema instead of Markdown.
- **D:** Question / comment

### Q3. Locked `clean_room` manifest field shape
How should `tartarus.json` (schema v2) and `.tartarus-lock.json` record clean-room provenance?
- **A (Recommended):** Optional manifest v2 object `clean_room: { "spec": "<rel-path>", "upstream": { "name", "url", "commit", "license" }, "evidence_log": "<rel-path>" }`, locked in `.tartarus-lock.json` (`clean_room_spec_hash` beside the digest + manifest fields in `manifest_hash`); required whenever a slice or its docs claim clean-room against an upstream; rejected in schema v1.
- **B:** Required on every Tier 0 slice (with `"upstream": null` for original greenfield slices like `t_rtmath`).
- **C:** Minimal `clean_room: { "spec", "upstream_commit" }` without locking the evidence log path in the manifest.
- **D:** Question / comment

### Q4. `T-L0-CLEANROOM-SIMILARITY` gate algorithm and threshold
How should the similarity gate detect both verbatim copies and translated clones (like current `core/t_json` vs the reference implementation)?
- **A (Recommended):** Pure-Go dual-metric gate (`L0-cleanroom-similarity`, rule `T-L0-CLEANROOM-SIMILARITY`): (1) winnowed normalized C token n-grams (k=5, w=4; comments/whitespace stripped, identifiers/literals normalized) for structural clones, AND (2) non-generic identifier overlap (excluding C keywords, `t_*` prefixes, 1–2 char loop vars) for translated names. Calibrated empirically so current `core/t_json` vs the reference implementation FAILS and independent C / FIPS-discounted `t_sha256` PASSES (starting thresholds: token containment `>= 0.25` OR non-generic identifier Jaccard `>= 0.20`).
- **B:** Winnowed token n-grams only (threshold `0.30`), no identifier overlap check.
- **C:** External plagiarism/AST tool in the Docker image.
- **D:** Question / comment

### Q5. Clean-room evidence log format and enforcement
How should spec handoffs, implementer sessions, and similarity/parity runs be logged and audited?
- **A (Recommended):** Versioned JSON log (at `clean_room.evidence_log`, e.g. `docs/cleanroom/<slice>.json`) recording `spec_sha256`, spec-role session metadata, implementer-role session metadata + visibility attestation (`upstream_outside_workspace: true`), similarity-gate scores/verdict, and parity + benchmark summary; validated by `L0-cleanroom-spec` and `tartarus audit --clean-room`.
- **B:** Plain Markdown log checked only for presence and non-emptiness.
- **C:** Embed the evidence log directly inside `.tartarus-lock.json`.
- **D:** Question / comment

### Q6. Beat-upstream acceptance (`>= 1.00x`) and raising M13's `0.95x` target
Andrew's 2026-12-06 rule requires clean-room acceptance to beat upstream on capability and performance (`>= 1.00x`). How should we update Q16, CP 5.5, and M13?
- **A (Recommended):** Raise the `bench_oracle` default and floor from `0.95x` to `1.00x` everywhere (amend Q16, CP 5.5 default `min_throughput_ratio: 1.00`, CP 13.11 `t_json` vs the reference implementation `>= 1.00x`, CP 13.13 `t_sha256` vs the reference SHA-256 `>= 1.00x`), and require explicit upstream-failing capability tests in clean-room acceptance.
- **B:** Raise clean-room slices and M13 (`t_json`/`t_sha256`) to `>= 1.00x`, but keep `0.95x` as the generic `L4-bench` default in CP 5.5.
- **C:** Keep `0.95x` in M13 and enforce `>= 1.00x` only at M14 fork release (CP 14.3 / 14.4).
- **D:** Question / comment

### Q7. Card placement relative to CP 4.1 and CP 13.8–13.14
Where should the clean-room enforcement card, `t_sha256` audit, and `t_json` redo sit?
- **A (Recommended):** Insert all three at the start of M4 before CP 4.1: **CP 4.0a** (clean-room enforcement: visibility, spec gate, `clean_room` manifest/lock, `T-L0-CLEANROOM-SIMILARITY`, evidence log), **CP 4.0b** (`core/t_sha256` similarity audit against the reference SHA-256), and **CP 4.0c** (clean-room redo of `core/t_json` specified from a fresh behavioural spec, built directly with the status enum, required-capacity escaper, 64-level depth limit, RFC 8259 fixes, and table-driven scanning at `>= 1.00x` the reference implementation via a standalone h2h bench — collapsing CP 13.8–13.11 into one M13 card that wires `L4-bench` and v0.4.0 rulebook/coverage verification).
- **B:** Put CP 4.0a and CP 4.0b before CP 4.1, and schedule the `t_json` redo in M13 (replacing 13.8–13.11) after `L4-bench` (CP 5.5) lands; add MIT notice carriage to `tartarus export` until then.
- **C:** Put all three before CP 4.1 (`4.0a`, `4.0b`, `4.0c`), keep `t_json`'s v0.3 API in `4.0c`, and leave CP 13.8–13.11 unchanged for M13.
- **D:** Question / comment

### Q8. `t_json` redo scope (`t_json_escape_str`, `THIRD-PARTY-NOTICES.md`, `tartarus-json` repo)
How should the `t_json` redo handle `t_json_escape_str`, the temporary MIT notice, and the public `tartarus-json` repo?
- **A (Recommended):** Redo the parser clean-room from a fresh behavioural spec (Team A sees the reference implementation only, never `core/t_json`; Team B sees only `spec.md`); keep `t_json_escape_str` as Tartarus's original code (upgraded with required-capacity status return); update `core/t_lock` and `tools/tartarus-core`; delete `THIRD-PARTY-NOTICES.md` once the new `core/t_json` passes similarity + parity + `>= 1.00x` + all 24 gates; sync the public `tartarus-json` repo after CP 4.0c (with go-ahead) and again on the fork template in CP 14.3.
- **B:** Redo both the parser and `t_json_escape_str` from scratch inside the clean room so 100% of `core/t_json` shares one evidence log.
- **C:** Keep `THIRD-PARTY-NOTICES.md` in Tartarus until CP 14.3 releases `tartarus-json` on the fork template.
- **D:** Question / comment

### Q9. `core/t_sha256` similarity audit outcome handling
How should CP 4.0b audit `core/t_sha256` against the reference SHA-256 and handle a pass vs fail?
- **A (Recommended):** Run `T-L0-CLEANROOM-SIMILARITY` against the pinned reference `sha256.c`/`sha256.h` plus a provenance review, discounting FIPS 180-4-mandated constants (`K[64]`, `H0[8]`) and round algebra. On pass: record the audit, `clean_room` entry, and evidence log, and keep CP 13.12–13.15 (with `>= 1.00x` in 13.13). On fail: immediately run a clean-room redo specified from FIPS 180-4 (the reference as oracle only) before CP 4.1.
- **B:** Redo `core/t_sha256` clean-room from FIPS 180-4 unconditionally without auditing first.
- **C:** Exempt FIPS-dictated cryptographic primitives from `T-L0-CLEANROOM-SIMILARITY`.
- **D:** Question / comment
