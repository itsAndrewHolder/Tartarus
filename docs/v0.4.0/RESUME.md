# How to resume Tartarus v0.4.0 work from a clean context

This file is for **any model** (Claude, Gemini, or another) starting with an empty context window. Andrew starts a session with something like:

> `/goal Complete CP <id>: <title>`

Follow this procedure exactly. Do not read the whole plan; it is not needed.

## 1. Orient (2 minutes, read-only)

0. Check that `STATE.md` records Andrew's sign-off of the plan revision. If it doesn't, stop and ask; no checkpoint starts before sign-off.
1. Read `STATE.md` (same folder). It names the **current** checkpoint (in progress, if any) and the **next** checkpoint.
2. Tell Andrew in one line: **"We are on CP <id>: <title>. Next after it: CP <id>: <title>."**
3. Open the card for that checkpoint: `checkpoints/M<n>.md`, heading `### CP <id>:`. Read **only** that card, plus the milestone header at the top of the same file. Then look your checkpoint id up in `STATE.md` → *Notes for later* → "Carry-forward index": notes written after the card was frozen (rulings, findings from earlier checkpoints) are listed there by checkpoint, and they override the card where they differ.
4. If the card's *Depends on* lists a checkpoint that `STATE.md` does not show as done, stop and tell Andrew which dependency is missing.

## 2. Work the checkpoint

- Do the card's **Do** steps in order, inside the Tartarus repo (`~/Work/Tartarus`, GitHub `itsAndrewHolder/Tartarus`).
- Stay inside the card. Anything outside its scope goes into `STATE.md` → *Notes for later*, not into the code.
- Never reopen a locked decision. The decision log is `questions_decisions.md`; the card quotes what you need.
- **Earlier checkpoints are already done.** When a card names an earlier checkpoint's artifact ("the registry from 6.5", "`kt_run_ref` (12.27)", "field names per 10.12"), that artifact exists in the repo. Read its code, and if needed the earlier card in `docs/v0.4.0/checkpoints/M<n>.md`, before building on it. Don't re-implement it. A card restates decisions and numbers; it does not repeat earlier checkpoints' designs.
- **Undecided details:** if the card leaves a name, path or field to you, choose one, record it in the card's **Files** evidence and in `STATE.md` → *Notes for later*, and keep it consistent. If a choice would change a locked decision or the card's scope, stop and ask Andrew.
- **Scope guard:** if a step turns out much larger than the card suggests (for example "fix every slice below 80%" finds more than 3 slices), finish what fits, record the remainder as a proposed new checkpoint in *Notes for later*, and stop with a report. Never silently grow a checkpoint.
- **Delegate by default.** If your harness has the read-only `subagent` MCP (DeepSeek), send it discovery, cross-file tracing, test design, failure diagnosis and the first-pass diff review (`subagent_start`, at most 2 jobs at once; wait on the job's done file instead of polling). Keep for yourself: edits, builds, gates, verification, commits and the report. Verify a decisive claim from each job against code or output before acting. No subagent MCP: say so once and continue.
- Split a DeepSeek review of a large change into two jobs: a parser/slice job and a callers job. One whole-diff job timed out after 23 min (CP 4.0c).

## 3. Verify

- Run the card's **Verify** block as one script under `set -euo pipefail` (conventions in `checkpoints/_TEMPLATE.md`: `! grep … || false` for expected-empty searches, exact `-run 'Test/subtest'` filters confirmed by `--- PASS`, Docker only via `scripts/docker-bounded.sh`).
- Run every command in the card's **Verify** block. All must pass, and every **Done when** box must be checked with evidence (command output, file, JSON field).
- If a check fails twice for the same reason, stop and report the failure with its output. Do not weaken a test, a gate or a rule to make it pass.
- Keep a `--json` output file valid: timing wrappers inside a Verify script print their timings to stderr, never to a stdout that is redirected into the JSON file.

## 4. Record and stop

1. Update `STATE.md`: move the checkpoint to *Done* with today's date and a one-line result; set **Current** to none and **Next** to the card's *Next*, and flip the checkpoint's row in `checkpoints/index.md`.
2. Commit the checkpoint changes, `STATE.md` and `checkpoints/index.md` together under the milestone go-ahead. Put **"Done CP <id>. Next: CP <id>: <title>."** in report part 2 and list anything placed in *Notes for later*.
3. End the report with all three, never skipped (agent-brain PROCEDURES §5.3/§5.5):
   - **Your steps** for anything Andrew must do (exact `!`-prefixed commands or click steps), or the line `Your steps: none`.
   - **One fenced block whose first line is `/goal Complete CP <next id>: <title>.`**, the full recipe for the next checkpoint.
   - The final line `Goal condition met: CP <id> (<commit>)`.
4. Stop. One `/goal Complete CP <id>: <title>` = one checkpoint.

**Out of quota mid-checkpoint:** before the window closes, write a "CP <id> in progress — handoff" note at the top of *Notes for later* (state of the tree, evidence paths, open items in order, approvals pending from Andrew) and give the handoff report (PROCEDURES §5.4) with a `/goal` block that resumes from that note.

**Switching harness** (Claude Code, Gemini/Antigravity or another): nothing here changes. The global `AGENTS.md` "Harness handoff" section sets the shared report shape and goal handling; run the session preflight first if the harness has no hook for it. Only Claude Code republishes the review page; it picks up stale pages on its own, so reports carry no republish line.

## Standing rules (always apply)

| Rule | What it means |
| :- | :- |
| **Git go-ahead** | Ask Andrew for an explicit "go-ahead" before `git add/commit/tag/push` or any GitHub write on the Tartarus repo. One go-ahead per milestone covers that milestone's checkpoint commits (D1). Tags, pushes and PRs require separate confirmation. Without a go-ahead, stop after the work is verified and uncommitted. |
| **Milestone CI gate** | (Andrew, 2026-12-04; branch naming updated 2026-12-06) Remote CI never blocks a checkpoint. Work each milestone on one local version-prefixed branch (`<version>-m<N>`, e.g. `0.4.0-m4`); a checkpoint closes on its local Verify. Any Done-when/Verify item that needs a pushed workflow or a remote run (`gh run list`, "after Andrew's push", `workflow_dispatch`) is recorded in `STATE.md` under *Deferred to the milestone CI gate* and checked off there. At the milestone's last checkpoint, the final report ends with Andrew's single push command (`! git -C ~/Work/Tartarus push -u origin <version>-m<N>`); Andrew pushes and opens the milestone PR. After the PR's `ci` is green, the agent checks the deferred items and tags and merges only with Andrew's explicit go-ahead. After the merge, follow agent-brain PROCEDURES §6.6. No push commands for Andrew between milestones. |
| **Host safety** | Every Docker run or build is bounded: timeouts, `--init`, CPU/RAM/PID caps and a cleanup trap. After any Docker use, `./bin/tartarus cleanup --json` must report 0 orphans. An orphaned container is a critical failure. |
| **MISRA licence** | Andrew owns a licensed MISRA C:2025 PDF. Never copy its text into code, docs, commits, memory, prompts or subagent tasks. Use guideline numbers, categories and Tartarus's own paraphrase only. The facts table `c2025-table.json` (from CP 2.5) is the only source of rule facts in the repo. |
| **No secrets** | Never write API keys, tokens, private keys, `.env` files or hostnames into the repo or into a subagent task. |
| **Zero deviations** | Tier 0 is MISRA C:2025 compliant with **zero deviations and no permits**. Capability comes from compliant mechanisms (see `plan.md` §3, Axiom 11), never from suppressing a finding. |
| **Tier 0 is the source of truth** | Every new C core is born Tier 0 (D20): all gates, CBMC, bench and fuzz harness. |
| **Clean-room is for Tartarus and Andrew's Tier 0 repos** | (Andrew, 2026-12-06; scope restated 2026-12-06, CP 4.0c) Tier 0 code does not have to be clean-room in itself. The Tartarus project and Andrew's Tier 0 repos (`tartarus-json`, `tartarus-sha256`, ...) take only clean-room code, whatever the upstream licence, so the licence Andrew chooses covers every line; foreign code is never ported or ratcheted into them. A user's Tier 0 slice may be ported or ratcheted, and the clean-room tooling is offered to users, never required. A redo of an existing fork is specified from the original upstream, never from our derived code, and the implementer sees neither. A clean-room slice must beat upstream on capability and performance (1.0x or better). Never claim clean-room without evidence (session log; from Rev 8.2 a locked `clean_room` entry and the similarity gate). See `skills/tartarus/SKILL.md` §6 and STATE.md "Notes for later". |
| **Rebuild before verify** | Since CP 7.19d the runner is not in the image: `make build` rebuilds it on the host and pins it in `bin/tartarus`, and every sandbox mounts it read-only from `~/.cache/tartarus/runner/<sha256>/` (`docs/gate-keys.md`). Run `make build` after changing `cmd/tartarus-runner`, `internal/*` or a generator template; `make image` only for toolchain, `docker/`, `include/` or `arch/` changes the image copies. A runner file changed under its digest path fails loudly (re-hashed at every sandbox start), but a `bin/tartarus` not rebuilt still pins and mounts its old, intact runner: only `make build` picks up a source change. Before CP 7.19d a stale `tartarus:dev` passed CP 4.0b's slice while the runner bug was still there. |
| **Loud verify steps** | Each Verify step prints `<step> FAILED` before exiting; `set -e` alone stopped a CP 4.0b verify script silently at the failing step. |
| **One verification on the real image** | (CP 7.15a, replaces "Rehearse before the rebuild") When a card changes the image, start with `scripts/image-rollback.sh begin <cp>` (tags the current `tartarus:dev` as `tartarus:pre-<cp>`), run `make image` once the DeepSeek review's fixes are in, and verify once on `tartarus:dev` with a fresh gate cache, dogfood included: `make verify-run` runs `make dogfood` then `make test-e2e` on **one** fresh `TARTARUS_CACHE_DIR` (CP 7.17a: L1–L4 reuse results only within that one verification; nothing from an earlier run counts), and a lone `check` takes `--no-cache`. **L5 proofs** are the exception (CP 7.17a, Andrew's grill-me Q2): a CBMC program whose inputs (staged sources and headers, dependencies, flags, unwind, formal timeout, image ID, prover version) match a stored proof exactly is replayed from the persistent proof store (`~/.cache/tartarus/proofs`, `TARTARUS_PROOF_DIR`; never `/tmp` or `TARTARUS_CACHE_DIR`; `TARTARUS_PROOF_CACHE=off` turns it off); failures are never stored, and the milestone close and the nightly run cold. Any change after that verification, however small, means `make image` again and the full verification again, on a fresh run cache; `STATE.md` and the report are written last. Pass: `scripts/image-rollback.sh pass <cp>` (removes the rollback tag and prunes the labelled dangling images at once). Given up: `scripts/image-rollback.sh abandon <cp>`. "Timing inconclusive" (A/A spread above 5% after one retry) holds the card until `make test-timing` passes on a quieter host; no rebuild. No throwaway rehearsal image and no second full run. Never `make image` or any `docker-bounded.sh build` beside a live tartarus docker job: its exit trap runs `cleanup`. |
| **Desktop headroom** | (Andrew 2026-12-11, enforced by CP 7.15a) Tartarus never uses CPUs 12-15: every container is pinned to the island (`--cpuset-cpus`, `docker.ContainerRunArgs` or `scripts/docker-bounded.sh run`, never a bare `docker run`), the BuildKit builder too, and every `make` recipe runs through `scripts/host-bounded.sh` (island, nice 10, a 4 GiB scope). Run a bare `go test` as `scripts/host-bounded.sh go test ...`. Timing tests run alone with `make test-timing` (the e2e one is the last step of `make test-e2e`); the bench CPU is `TARTARUS_BENCH_CPU`, default 11. |
| **Both lint targets, every checkpoint** | Run `make lint-go` and `make lint-runtimes` with every checkpoint that touches Go, `include/` or a runtime file. `lint-runtimes` is otherwise seen only by the nightly: it went red at CP 7.9 and no card noticed until 7.13d. |
| **A new gate moves the counts** | Adding or removing a verify gate changes the gate counts hard-coded in `internal/e2e/e2e_test.go` and the frozen `selection_golden.json` rules for new lanes (`selectionLaterLanes`). Figures written into `STATE.md` and reports are copied from the command output (`make dogfood` runs 19 slices and two red-phase copies, not "21 slices"). |
| **Read gate output whole** | (CP 7.13e) Read each changed gate's whole summary on a slice with more than one test program (`core/t_os`), not a line cut for the terminal: a third `(unlabelled)` entry in `L4-diff-exec` was on screen, was missed, and could then only be fixed by a second image rebuild. A hosted-only gate runs on no core slice (all 19 are freestanding): its proof is in `make test-e2e`, so say that in the card. |
| **E2E needs its flag** | Plain `go test ./...` skips the E2E suite (it needs `TARTARUS_E2E`); a card that changes C fixtures in `internal/e2e` must also run `make test-e2e`. |
| **E2E: parallel, affected-only per checkpoint** | (CP 7.19b) `make test-e2e` runs independent tests in parallel; a run-wide lock caps the sandbox containers at `TARTARUS_E2E_CONTAINERS` (default 2, Andrew 2026-12-12: two 6-CPU sandboxes, 1239 s to 752 s with the same verdicts; at most what the host budget holds, the island and memory split between them; 1 keeps one full-size sandbox; `internal/e2e/run_test.go`). `go test` runs with `-count=1`: its cache cannot see the image or the sandboxes and would replay a pass, and shared fixtures are copied once per run. A checkpoint may run `make test-e2e-affected BASE=<previous checkpoint's commit>` where its card or the gate scope asks for `make test-e2e`: it runs the tests the change reaches (`internal/e2e/affected.json`; a path no rule covers, or gate, image or binary code, selects the whole suite). **Never** at a milestone close or inside `make verify-run`: both run the whole suite. A new E2E test or a test reading a new repo path adds its rule (`TestAffectedMap/every_test_named` fails otherwise); a test that fails in the full suite after the affected set skipped it is a map bug, fixed with a case in `TestAffectedMap`. |
| **New E2E tests are transcripts** | (CP 7.19c, Rev 8.3 Q13) A new E2E test is a transcript file in `internal/e2e/transcripts/` (format and normalizer: `docs/transcripts.md`), replayed by `TestTranscripts` in `make test-e2e`; write a Go test only when the check needs logic a transcript cannot express, and say why in its comment. `scripts/host-bounded.sh make transcripts-regen` rewrites the expected blocks and prints the diff to review; on a clean tree it changes nothing. The normalizer strips only report fields marked `"x-tartarus-timing": true` in `schemas/report.v2.json` (listed in `transcripts/normalize.json`) and the run's own paths; never binaries, locks, hashes or generated code. A transcript with a new fixture adds an `affected.json` rule naming `TestTranscripts`. |
| **Loud recipe steps** | Makefile recipe steps chained with `;` need `|| exit 1`; a recipe fails silently otherwise (`make dogfood` hid a broken copy that way). |

## Where things are

| File | Purpose |
| :- | :- |
| `STATE.md` | Progress pointer, done log, notes for later. **Workers update this file and `checkpoints/index.md` with each checkpoint.** |
| `checkpoints/index.md` | One line per checkpoint: id, title, dependencies, decisions, status. |
| `checkpoints/M<n>.md` | The self-contained cards, one file per milestone. |
| `checkpoints/milestones.md` | Purpose, entry and exit condition of each milestone. |
| `plan.md` | Overview, exit criteria, axioms, risks, scope. Read only when a card points to it. |
| `questions_decisions.md` | The locked grill-me decisions (authoritative). |
| `mission.md`, `evidence.md` | Background: mission statement and the audits behind the plan. |

The pack lives in the Tartarus repo at `docs/v0.4.0/`; this copy is canonical. (The build folder `~/Work/tries/tartarus-v040-review/` is superseded since CP 0.0.)
