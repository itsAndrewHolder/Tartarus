# Dogfood / e2e speed: first profile (CP 7.17 verification, 2026-12-11)

Source: ~/Work/.research/cp717/dogfood.log (make dogfood, tartarus:dev 9e42c09a3ce0,
TARTARUS_FORMAL_TIMEOUT=120, fresh TARTARUS_CACHE_DIR). Wall 9m47.988s, 19 slices,
21 verifications (red-phase rehearsals of t_cscan and t_json verify a stub-locked copy fully; t_rtmath is not rehearsed, corrected after DeepSeek job 43934fd7f2).

Summed gate time 1132.5 s (gates within a slice already run in parallel):
L5-cbmc 515.7 s (46%), L2-dos 104.3, L4-tysan 55.4, L1-clang-tidy 54.7, L4-asan-ubsan 48.9,
L4-msan 48.4, L1-cppcheck-misra 44.0, L4-clang-O2 39.1, L4-clang-O0 31.2, L4-coverage 29.6,
L3-kernel 28.0, L4-gcc-O2 26.9, L4-musl 26.8.
CBMC per slice (top): t_rtmath 58.4 s, t_str 57.4, t_u64 56.2, t_arena 44.6, t_map 40.6, t_pcheck 38.6.

Ideas (untested hypotheses, ranked):
1. Pipeline slices in one tartarus process: start the next slice's L1-L4 while the current
   slice's CBMC runs (estimate 588 s -> ~350-400 s).
2. Red-phase rehearsals: verify the green copy with --fast / L0+L1 only (~60-90 s).
3. One fresh cache shared by dogfood and e2e within one verification (needs Andrew's ruling:
   touches "gate cache off").
4. e2e tests that only assert summary strings read dogfood reports instead of re-running gates
   (e.g. TestThunkSanitizerE2E). To confirm: e2e per-test profile (pending).
5. CBMC goto-binary cache per harness (profile cbmc phases first).
6. One booted DOS guest per run; one container per slice, not per gate (measure startup first).

## Constraints the plan must respect (Andrew, 2026-12-11: "reaper, sync, future plans")
Next card: CP 7.17a (speed-up), inserted after CP 7.17; grill-me before the card is written.
- Reapers: docker-bounded.sh exit trap (tartarus cleanup), auto-tidy.sh + RAM guard, session-preflight
  orphan count, "0 orphans" Verify line; "one tartarus docker job at a time" rule (RESUME/PROCEDURES).
- Host: island CPUs 0-11 + bench CPU 11, never 12-15 (host-bounded.sh); desktop memory headroom;
  /tmp is RAM; make test-timing paired same-session, never beside parallel work.
- Sync/handoff: backup-sync.sh, git-app.sh, PROCEDURES 5/6, RESUME.md, /goal recipes, agy/Codex parity;
  CI workflows are Andrew's (propose only).
- Verification policy: one verification on the real image, image-rollback.sh, gate cache key and
  staleness, "cache off" ruling (shared cache needs Andrew), milestone-close full checks (L5 ruling).
- Future: Zeus replaces CBMC in 0.5.0, but that is far off (165 v0.4.0 checkpoints plus v0.4.1 to go;
  Andrew 2026-12-11): CBMC-specific caching is in scope; judge it by payback over the runs left
  before Zeus, and keep the cache key engine-neutral so Zeus can reuse the layer; v0.4.1 lanes (C2000, C3x,
  SHARC sim) and freestanding lanes multiply gates (scale per lane); v0.6.0 deletes Go; axiom 8.

## Findings, DeepSeek jobs a01769106c (CBMC/cache) and 43934fd7f2 (dogfood/e2e), spot-checked 2026-12-11
- Dogfood is a serial shell loop, Makefile:87-111 (19 slices + 2 rehearsals); gates within a slice run in
  parallel (internal/gates/verify.go:145-163). No cross-slice scheduler.
- L5: per program = backend x harness (layer5.go:133-160), up to L5Jobs = min(programs, CPUs/2, mem/2GiB)
  = 4 (envcfg.go:354-363). Every program re-stages runtime/model/harness files and re-parses all sources
  (no asm: one cbmc call; asm: goto-cc -> goto-instrument -> cbmc, layer5.go:756-805); .gb discarded.
  Temp dir os.MkdirTemp("") = /tmp = RAM (layer5.go:73). Timeout per command (envcfg.go:14-44).
- Gate cache (internal/gates/cache.go): key = version 4, tree digest, image ID, flags, host binary sha256,
  sandbox CPUs/memory, L5Jobs, island, bench CPU; whole-layer granularity (one L5 entry per slice);
  caches only pass/keyed-skip. No per-harness layer exists; the natural place is
  (*CBMCVerifier).Verify, layer5.go:50.
- e2e: 59 test funcs, zero t.Parallel. TestNegativeFixturesE2E (:651) and TestReportSchemaE2E (:1786)
  both run a full verify of the same 58 negativeFixtures: each fixture verified twice per make test-e2e.
  ~15 tests need their own run (edit slice/manifest/profile); ~28 only assert on an unchanged slice.
  --no-cache in 7 funcs (TestKernelLanesE2E, TestThunkSanitizerE2E, TestOsThunksSparcE2E, ...).
- Risk: pipelining two slices doubles concurrent CBMC: 4 x 2 GiB already equals the 8 GiB sandbox cap.
Next measurements: front-end vs solver split for one heavy slice (t_rtmath); e2e per-test times from
the CP 7.17 e2e log; container lifecycle + cleanup (job pending).
- Containers (job 2de11899c4, spot-checked): one container per `check` invocation (all gates inside
  tartarus-runner; main.go:1520-1591); cache hit = 0 containers. CleanupOrphanedContainers
  (runner.go:93-128) does `docker ps -aq --filter label=tartarus.ephemeral=true` + `rm -f`: it kills
  RUNNING containers of any process (constant label, runner.go:21). Called by `tartarus cleanup` and
  every docker-bounded.sh EXIT trap (verify_zero_orphans). This is the mechanism behind "one tartarus
  docker job at a time". Two concurrent checks also oversubscribe the island (each believes it owns
  it: HOST_RESERVE_CPUS=0, L5Jobs passed through; no lock/mutex). Global time-based sweeps (AutoTidy
  main.go:1571, cleanup sweeps 2807-2808) can evict another live run's cache entries / temp dirs.
  Cache writes are temp+rename (safe). Fix direction for any concurrency: scope the cleanup label per
  run (e.g. tartarus.run=<id>) and only reap containers whose owner pid is dead; one shared CPU/L5
  budget (lock file) across processes.
- Workflows: nightly.yml (cron 03:17 UTC, workflow_dispatch, PR on its own path) runs make dogfood
  (:89) and make test-e2e (:100) with timeout 3600; ci.yml runs go test only. Workflow edits are
  Andrew's push.
- e2e profile (CP 7.17 run, 21m54s wall, 60 pass): TestReportSchemaE2E 260.9 s, TestNegativeFixturesE2E
  244.0 s (same 58 fixtures verified twice: 504.9 s = ~38%), TestObjConstZeroCostE2E 200.8 s (+59.6 s in
  test-timing-e2e), TestThunkSanitizerE2E 123.6, TestKernelLanesE2E 61.6, TestTestProgramsE2E 40.5,
  TestRatchetLifecycleE2E 36.0, TestDogfoodSelfVerifyE2E 24.9 (repeats dogfood's rehearsals).
