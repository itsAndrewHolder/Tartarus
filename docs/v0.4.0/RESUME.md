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
| **Rebuild before verify** | After changing `cmd/tartarus-runner`, `internal/contract` or anything else the image embeds, run `make image` before trusting a verify: a stale `tartarus:dev` passed CP 4.0b's slice while the runner bug was still there. |
| **Loud verify steps** | Each Verify step prints `<step> FAILED` before exiting; `set -e` alone stopped a CP 4.0b verify script silently at the failing step. |
| **E2E needs its flag** | Plain `go test ./...` skips the E2E suite (it needs `TARTARUS_E2E`); a card that changes C fixtures in `internal/e2e` must also run `make test-e2e`. |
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
