# v0.5.1 rough draft — Go retirement prep: a fast rewrite loop and an exact oracle

> Preliminary rough draft (2026-12-08). It is not a plan and not locked. Canonical direction: `docs/roadmap.md` → v0.5.1, including "RSI scoreboard".

## Theme

v0.6.0 rewrites the Go host as Tier 0 C89. As of 2026-12-08 the host is about 42.7K non-test lines in `cmd/` and `internal/`, 18.3K of them in `internal/gates`, plus about 23K test lines. v0.5.1 makes that rewrite fast, safe and checkable, and it does not attempt the rewrite itself.

## RSI thread

- **Speed is the RSI multiplier.** Every second taken out of the verify loop pays back thousands of times during the rewrite. The work:
  - verification profiles (`verify --profile t0..t4` from the tier matrix);
  - content-digest verdict caches, keyed by slice, deps, toolchain and image;
  - gate parallelism;
  - cheaper image rebuilds;
  - incremental re-verify in under 60 s.
- **Tartarus is the oracle for its own replacement.** A dual-run harness runs the Go host and a candidate C89 host on the same inputs and requires byte-identical JSON reports (status, gates, diagnostics, fingerprints).
- **Handholding the port.** The rewrite is done by agents, so Tartarus guides it:
  - a port order (leaves first);
  - per-package equivalence fixtures;
  - a documented mapping of Go idioms (maps, slices, `encoding/json`, `os/exec`, goroutines) to Tartarus mechanisms (`t_vec`/`t_map`, `t_json`, `t_os`, `t_threads`).

## Rough milestones

1. Verdict cache and profiles, with the cache format designed to carry over unchanged into the C89 host.
2. Loop latency: measure (end-to-end check per core, image rebuild), then cut.
3. Port inventory: every package with its size, dependencies and the Tier 0 building block it maps to, plus the gaps (process control, Docker API, filesystem walk, regexp, JSON-schema validation).
4. The dual-run harness and its fixture corpus, built from the existing E2E and negative fixtures.
5. Port pilots: one leaf package each from `diag`, `contract` and `fix`, ported and proven report-identical. Proof of method, not the migration.
6. The `go-toolchain` replace target added to the ledger.

## Exit criteria (draft)

- Incremental re-verify of an unchanged slice takes under 60 s (the number is set in the grill-me).
- The dual-run harness passes on the pilot packages across the full corpus.
- The port inventory has no gap without a planned Tier 0 mechanism.
- Scoreboard: verify wall time is down against v0.5.0, and handholding does not regress.

## Open questions

1. Regexp, JSON schema and Docker control have no Tier 0 equivalent yet: a new slice each, or a call-plan FFI boundary for one release?
2. Does the C89 host shell out to `docker`, or speak the API over a socket through `t_os`?
3. Can goroutine-based gate parallelism map onto the `t_threads` parked pool with zero deviations?
