# Clean-Room Enforcement (Rev 8.2 / CP 4.0a)

Tartarus offers optional, mechanically enforced clean-room verification controls
(`tartarus audit --clean-room`) for projects that want reproducible clean-room
auditing. Tier 0 code does not have to be clean-room in itself: a user's Tier 0
slice may be ported or ratcheted, and the controls below are opt-in.

> **Publication & archiving policy (2026-12-06):** Clean-room behavioral specs
> and JSON evidence logs are retained privately (not published in public
> repositories). After Team A/B/C verification passes, archive the spec and
> evidence log privately, remove the temporary `clean_room` manifest stanza from
> the public tree, re-lock and re-verify, keep `BENCH.md` public, and keep
> public `README.md` files focused strictly on the library's own capabilities
> and performance.

## Choosing the route: spec build, clean room, private reference (2026-12-10)

Three separate things, easily confused:

1. **Spec build.** A public specification defines the behaviour: a standard, an RFC, a vendor's
   instruction-set manual. The implementer works from that specification and never reads another
   implementation's source. No behavioural spec has to be extracted from code. Typical fits: a hash
   defined by a standard, a C library function defined by the C standard, a CPU simulator written
   from the vendor's manual.
2. **Clean room (Teams A, B and C; sections 1 to 5).** Required when the aim is to match one
   particular implementation beyond what any public specification says (its API, edge cases,
   error behaviour, performance), or when our code, or a session that will write it, has already
   seen that implementation (for example a fork being replaced). Team A reads the implementation
   and writes the code-free behavioural spec; Team B implements from it behind the visibility wall;
   Team C checks mechanically.
3. **Private reference (black-box oracle).** An existing implementation that is run, never read by
   implementers: parity vectors, differential tests, head-to-head benchmarks. It is never vendored,
   linked or named in the public tree (`BENCH.md` says "the reference implementation"). It is a
   testing aid, allowed in either route, never a way to write code: reading an implementation in
   private does not make code written after it independent.

Both routes keep the same wall: the implementing session never opens `~/Reference/` or the code
being replaced. When a spec build has a private reference, the similarity audit (section 4) runs
against it before the slice is published. When a specification leaves a gap that only an
implementation answers, that part takes the clean-room route: a Team A session reads the
implementation and specifies the gap alone. The Tartarus project's own code always takes one of
the two routes; users' slices may also be ported or ratcheted.

## 1. Visibility boundary (Q1)

Upstream reference checkouts (`the reference JSON tokenizer`, `the reference verifier`, `the reference SHA-256`, etc.) live **outside**
`~/Work` in `~/Reference/`, which is never mounted into the implementer's
`subagent` MCP jail (`/workspace`).

- Host pre-check: `scripts/check-cleanroom-visibility.sh [--workspace <dir>] [--upstream <path>]...`
- Integrated into `tartarus doctor` (`doc-cleanroom-visibility`) and `tartarus audit --clean-room`.
- Any declared upstream path or known upstream clone directory inside `~/Work` fails the check.

## 2. Code-free behavioural spec (`L0-cleanroom-spec` / `T-L0-CLEANROOM-SPEC`, Q2)

Team A (Spec Extractor) writes a structured Markdown spec containing five
mandatory H2 sections:

1. `## Purpose`
2. `## Public Contract & Invariants`
3. `## Edge Cases & Error Semantics`
4. `## Black-Box Test Vectors`
5. `## Out-of-Scope / Upstream Gaps`

A spec that lists heavy vectors (MiB-scale) says where each one runs: the locked unit test must fit the 16-bit DOS lane's 15 s budget (about 64 KiB of work), so heavy vectors go to the host parity tool (kept in the private benchmark harness), checked against an independent oracle.

`L0-cleanroom-spec` rejects:
- Fenced C/C++/header code blocks (```` ```c ````, ```` ```cpp ````, ```` ```h ````, etc.) or unlabeled code blocks containing C syntax.
- C preprocessor directives (`#include`, `#define`, `#ifdef`, `#pragma`, etc.).
- C control-flow/statement syntax (`typedef struct`, `for (...;...;...)`, `switch (...) {`, `return ...;`).
- Coined upstream internal identifiers extracted from `--upstream` (e.g. `toksuper`, `alloc_token`).

## 3. Locked `clean_room` manifest field (Q3)

Manifest schema v2 accepts an optional `clean_room` object (rejected in v1):

```json
"clean_room": {
  "spec": "docs/specs/<slice>.md",
  "upstream": {
    "name": "<project>",
    "url": "https://...",
    "commit": "<sha>",
    "license": "<spdx>"
  },
  "evidence_log": "docs/cleanroom/<slice>.json"
}
```

`.tartarus-lock.json` pins `clean_room.spec` in `clean_room_spec_hash` beside
the lock digest (just like `attestation_hash` and `negative_probe_hashes`), so
v1 and non-clean-room locks stay byte-identical while spec drift fails
`T-L0-CONTRACT-DRIFT`.

## 4. Dual-metric similarity gate (`L0-cleanroom-similarity` / `T-L0-CLEANROOM-SIMILARITY`, Q4)

Pure-Go (zero new foreign dependencies, Q26) comparison of candidate `.c`/`.h`
files against `--upstream`:

1. **Winnowed normalized C token n-grams** (`k=5`, `w=4`, comments/whitespace stripped, identifiers/literals normalized, long constant tables collapsed to `CONST_TABLE`): fails at containment `>= 0.25`.
2. **Non-generic identifier Jaccard** (C keywords, Tartarus primitives, 1–2 char loop vars, and ultra-generic C names excluded; dominant project prefix stripped): fails at Jaccard `>= 0.12`.

Calibrated empirically so pre-redo `core/t_json` vs the reference JSON tokenizer header in `~/Reference/<json-ref>/`
fails (`id_jac = 0.167`, 13 shared identifiers) while independent C slices
(`core/t_rtmath` vs the reference JSON tokenizer header) pass (`id_jac = 0.000`).

## 5. Validated JSON evidence log (`T-L0-CLEANROOM-EVIDENCE`, Q5)

No slice or README may claim clean-room without a locked `clean_room` block and
a valid schema v1 JSON evidence log at `clean_room.evidence_log`:

```json
{
  "schema_version": 1,
  "slice": "<name>",
  "spec_path": "<rel-path>",
  "spec_sha256": "<hex>",
  "upstream": {"name": "...", "url": "...", "commit": "...", "license": "..."},
  "spec_role": {"agent": "...", "session_id": "...", "date": "YYYY-MM-DD"},
  "implementer_role": {"agent": "...", "session_id": "...", "date": "YYYY-MM-DD"},
  "upstream_outside_workspace": true,
  "similarity_check": {
    "tool_version": "0.3.0",
    "upstream_commit": "...",
    "token_containment": 0.05,
    "ident_jaccard": 0.00,
    "status": "pass"
  },
  "parity_and_bench": {
    "parity_passed": true,
    "upstream_failing_cases_passed": true,
    "min_throughput_ratio": 1.05
  }
}
```

Run `tartarus audit <dir> --clean-room [--upstream <path>] [--json]` to verify.

## 6. Copies of a clean-room slice (CP 4.0c)

A copy of a clean-room slice needs a git repo holding `docs/specs` and `docs/cleanroom`:
the e2e helper `cleanRoomCoreDir` and the dogfood copies under `core/red_*` build one.
The manifest's `../../docs/...` paths resolve from the repo root, so without that layout
they escape the repository boundary and the copy fails. Copy the directory tree, not the
slice folder alone.
