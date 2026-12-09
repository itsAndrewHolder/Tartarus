# v0.4.1 rough draft — cleanup release: trustworthy gates and the first RSI baseline

> Preliminary rough draft (2026-12-08). It is not a plan and not locked; it is an input for the v0.4.1 grill-me. Canonical direction: `docs/roadmap.md`, including "RSI scoreboard" and "C mastery before the unknown".

## Theme

v0.4.0 ships the gates. v0.4.1 makes them trustworthy and measurable before v0.5.0 builds on them. It applies roadmap axiom 8 (handhold harder) to Tartarus's own gates, and it records the first RSI baseline: how well a mediocre agent writes C through the gates today.

## RSI thread

Without a baseline, "self-improvement" is only change. v0.4.1 adds the instruments every later release is judged by:
- **TartarusBench v1, agent runs.** v0 (CP 14.5) measures detection without a model. v1 runs a pinned, deliberately mediocre agent through the existing command hook on the 12 tasks. It records pass rate, retries per task, circuit-breaker trips, loops (repeat-fingerprint streaks) and escalations.
- **Rule guidance coverage.** A generated table of every rule id: does it carry a mechanical fix, a hint plus a minimal example, or neither?
- **Gate health.** The full suite (unit, `make test-e2e`, every negative fixture) runs at every milestone close and nightly, and its pass/flake history is kept.

## Candidate scope

1. **Gate defects from CP 5.10:**
   - a noise band for the head-to-heads, which also report absolute throughput;
   - `L4-asm-check` follows the 16→32 DOS fallback;
   - fixture `33_size_budget` derives its budget from a measured run;
   - a 60-minute E2E bound;
   - the full suite at every milestone close;
   - one image and spec source for the bench scripts;
   - card Verify regexes tested on the live tree.
2. **From CP 4.0b:**
   - `L5-cbmc` reports the failing property and its line;
   - a `FileSHA256` path guard;
   - the `t_wrap_add_u32` form that folds to one `add`;
   - the DOS lane's 15 s budget documented.
3. **M4 close polish:**
   - `check --fast` applies the tier matrix;
   - the compliance claim reads `L1-gnu-inventory`;
   - the MCP `triage` tool takes `compdb`.
4. **Leftovers from CP 3.8 and 3.9:**
   - a `T_FEAT_C23_ONLY` bit in `t_cscan`;
   - one normalisation helper shared by stamp `reason` and `compliance_reason`;
   - exported `t_rtmath` restamped for v2.
5. **Process hooks from the SQLite lessons:**
   - Team A originates oracle assertions and negative fixtures;
   - a ~20-item release checklist.
6. **Escalation reports as a product (axiom 8e).** When the breaker trips, the report names what failed, why no slice edit can fix it, and the options for the human.

## Out of scope

New gates, new lanes, Zeus, anything assembly or libc.

## Exit criteria (draft)

- TartarusBench v1 baseline published: model, version and numbers pinned in `tartarusbench/RESULTS.md`.
- Rule guidance coverage at 100% (every rule has a fix, or a hint plus an example).
- The full suite is green at the release commit, and no fixture has been failing since an earlier release.
- Every CP 5.10 gate defect is closed, each with a regression fixture.

## Open questions

1. Which model and version is the "mediocre agent", and is it frozen across releases so the numbers compare?
2. Should TartarusBench agent runs gate the release, or only report?
3. What cadence keeps gates healthy: every milestone close, or nightly?
