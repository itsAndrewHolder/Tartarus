# CP 7.15a plan v4 — final (2026-12-11). Supersedes v2/v3 where they differ.
Reviews: research 592dca0ff9, 272099f168; adversarial f5b50ad1fb (A, C), af899313db (B), 95c6b8bf9b (D, headroom). Frontier spot-checks: host 16 CPUs / 27 GiB; sandbox default 8 CPUs / 8 GiB; BuildKit builder capped 2 CPUs / 6 GiB at creation (docker-bounded.sh:121-123); system.slice and user.slice cpu.weight both 100 (cgroup v2, systemd driver), so --cpu-shares cannot protect the desktop; STATE.md:717 records 3/12 bench failures when CPU 15 was shared; TempMaxIdle 12 h.
Andrew's rules: zero capability or accuracy loss (R0); cleanup automation reaps everything 7.15a creates (R0); never use all CPUs: Tartarus keeps to 12 of 16, the desktop keeps 4 (R1, "I meant 12, that works").

## A. One verification on the real image (main speed win)
1. `docker tag tartarus:dev tartarus:pre-<cp>` (rollback), `make image` builds tartarus:dev (~1 min cached).
2. Verify once on tartarus:dev with the gate cache off (--no-cache / fresh TARTARUS_CACHE_DIR) for every check, dogfood included.
3. Any change after verification: `make image` again and the full verification again, cache off. No "safe edit" allowlist; STATE.md and the report are written last.
4. Pass: `docker rmi tartarus:pre-<cp>`, then prune dangling images labelled org.tartarus.verify-cache-protocol at once. Abandoned: retag pre-<cp> to dev. A missed rmi is reaped by auto-tidy after 7 days (the tag is never dev).
5. Third outcome "timing inconclusive" (see D): the checkpoint is not done until the timing set alone passes on a quieter rerun (no image rebuild, cheap).
6. Retires the throwaway rehearsal image and the second full run. Lost: only the incidental second run; nightly CI reruns everything per milestone.

## B. Container hygiene only (parallel e2e DROPPED)
With a 12-CPU budget and 8-CPU sandboxes only one sandbox fits, and shrinking sandboxes changes L5 jobs and wall time per gate, so parallel e2e would buy nothing here without changing configs. Dropped, together with owner-scoped cleanup (no concurrency, so the global orphan sweep stays correct and keeps its "removed N" meaning).
Kept as independent fixes: the objconst `docker run` and `docker-bounded.sh run` get the tartarus.ephemeral label (today they leak on timeout); the objconst check/bench, 26_triage_mixed_repo and SARIF output work on TempDir copies (tests stop writing into the repo); objconst `git fetch` becomes a serial pre-step.

## C. Gate-cache key (accuracy gain)
Add: sha256 of the host tartarus binary (mandatory, at key time); sandbox CPUs, memory and L5 jobs; the CPU island and the bench CPU. Cache a skip only for allow-listed reasons derived from keyed inputs (e.g. NoFormalSummary); timing gates are never cached.

## D. Desktop headroom, enforced (R1)
- One host budget in envcfg: TARTARUS_HOST_RESERVE_CPUS default 4 (budget = hostCPUs - reserve = 12; island = CPUs 0..11) and TARTARUS_HOST_RESERVE_MEMORY default 10 GiB. SandboxFor clamps CPUs to the budget; a run refuses to start if the caps it plans exceed the budget, and logs budget, island and caps in its header.
- CPU guarantee by pinning, not priority (no root needed): every Tartarus container gets --cpuset-cpus=<island> through one helper used by all four creation sites (buildSandboxArgs, RunSetupMSVC, docker-bounded.sh run, e2e raw docker runs), with a source-scan guard banning bare `docker run` elsewhere; the BuildKit builder is created with cpuset-cpus=<island> and recreated when its options differ; the systemd-run fallback refuses when a reserve is set. Host-side make targets (build, vet, go test, e2e, dogfood) run through scripts/host-bounded.sh: taskset -c <island>, nice -n 10, GOMAXPROCS=12, systemd-run --user --scope -p MemoryMax=4G. Result: Tartarus can never use CPUs 12-15; the desktop always has 4 whole cores.
- Memory: sandbox 8 GiB + builder 6 GiB never run together in the flow; host scope 4 GiB; sum of live caps <= 27 - 10 = 17 GiB.
- No --cpu-shares (useless across slices, harmful inside system.slice).
- Timing: bench CPU = explicit TARTARUS_BENCH_CPU, default the last CPU of the island (11), recorded in the report and the cache key; timing tests run in their own go test invocation with nothing else of Tartarus running. Pass rule unchanged (same-session paired, ratio >= 1 - noise), plus a ceiling on the objconst A/A spread (objconst_test.go:271-280 metric) of 5%: above it, retry once, then report "timing inconclusive: host too busy, rerun the timing set when quiet" and the checkpoint waits for that rerun. Never a skip, never a silently widened window. A deliberately ~5% slower synthetic core must fail the timing check.
- Deadline rule: report each container's fraction of its deadline; fail only on real expiry (no new 80% failure).

## Cleanup (R0)
rollback tag removed on pass + labelled dangling prune at once; auto-tidy reaps set-aside tags after 7 d; no new host-side files; temp under t.TempDir or tartarus- prefixed dirs (SweepTempDirs, 12 h); gate cache swept by GateCache.Sweep; the BuildKit cache cap (20 GiB) unchanged.

## No-loss proof (Done-when)
Same per-gate results on the same image with the old flow and the new one; broken fixture and slow synthetic core still fail; cache: each new key field changes the key, an edited host binary misses; `tartarus cleanup` 0 orphans; during a full run, no Tartarus thread or container on CPUs 12-15 (sampled from /proc/*/status and docker inspect), memory caps sum <= 17 GiB.

## Estimate (not measured)
A 7.15-sized checkpoint: ~75 min of verification -> ~50 min (one full run instead of two). Cost of 7.15a: about one checkpoint.
