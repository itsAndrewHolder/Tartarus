# Checkpoint card template and conventions (Rev 8)

Every checkpoint in v0.4.0 has exactly one card, in `checkpoints/M<n>.md`. A card must be **self-contained**: a model with an empty context window (Claude, Gemini or any other) reads `RESUME.md`, then `STATE.md`, then **only this card** and the files it names, and can finish the checkpoint without reading the rest of the plan.

## Rules for writing cards

1. **Atomic:** one card = one reviewable change (one commit or a short series) that leaves the repo green. If a card needs more than ~7 "Do" steps or touches two unrelated subsystems, split it (`7.5a`, `7.5b` are not allowed; renumber in the index instead).
2. **Self-contained:** restate the facts the worker needs (decision outcomes, numbers, names, paths). Never write "as discussed" or "see Q21" without also stating what Q21 decided in one line.
3. **Grounded:** paths are relative to the Tartarus repo root (`~/Work/Tartarus`, GitHub `itsAndrewHolder/Tartarus`). Name the function or type in an existing file, never a line number. Mark a path that does not exist yet as *(new)*. `scripts/plan-coherence.sh` checks both for every open card (CP 9.13d).
4. **Acceptance is objective:** commands and observable results only (exit codes, JSON fields, fixture outcomes, numbers). Axiom 9: acceptance uses only gates and tools that exist at this point in the order.
5. **Licence-clean:** no MISRA text. Guideline numbers, categories and Tartarus's own paraphrase only. Workers never open the MISRA PDF unless Andrew is present and the card says so.
6. **Host-safe:** every Docker or long-running command in "Verify" is bounded (timeouts, `--init`, CPU/RAM/PID caps, cleanup trap) and followed by `tartarus cleanup --json` reporting 0 orphans.

**Verify conventions (all cards):**
- Run the block as one script under `set -euo pipefail`, from the Tartarus repo root. Every line must succeed, and the last one must be reached (CP 9.19a): no `exit 0`, no `exec`, no `set +e` that stays on. `card-verify.sh` looks at the exit code after each command of the block, so a line `a && b` or `! a` fails too when it is false. Before anything runs, it refuses what bash would pass over: such a line inside a loop, an `if` or a function, or in front of another command on the same line (write `if ...; then ...; exit 1; fi`); a failure that only prints (`|| true`, `|| echo ...`, `|| cat log`, a group `|| { ... }` that does not leave, an `if` that only prints: end it with `exit 1`); a `|| rc=$?` that nothing reads; a command in a `( )`, a `{ }` or a loop in front of `||` or `&&` that is not its last one (bash looks at the last one only: end each with `|| exit 1`); a job in the background (`&`); a `go test -run` name that no test has; and a file that git ignores and no check writes. An expected failure is `rc=0; cmd || rc=$?; [ "$rc" -eq 1 ]`, or `set +e; cmd; rc=$?; set -e` on one line.
- Run it with `scripts/card-verify.sh <id>` (CP 8.21d): it runs the spine first (`scripts/card-preflight.sh <id>`, `make image`, `make build`, `make test-e2e-affected`; with `--full` `VERIFY_RUN_KEEP=1 make verify-run`), then the block's lines, and leaves the stamp that the close asks for; a block line that repeats a spine command is reported "done by the spine". The block still lists every command it relies on; per-line wall time, island CPU use and gate-cache reuse land in `~/.cache/tartarus/card-timing/<id>-<date>.json`.
- Expected-empty searches are written `! grep … || false` or `test "$(… | grep -c …)" -eq 0`, never a bare `grep` that exits 1 on success. The `|| false` is for a block that is pasted into a shell: bash never applies `set -e` to a `!`-negated pipeline.
- Go fixture tests are selected as `go test ./internal/e2e -run 'TestName/<exact subtest>' -v` and confirmed with `grep -q -- '--- PASS: TestName/<exact subtest>'`, so a filter that matches nothing cannot pass silently.
- `tartarus` commands bound their own containers (`internal/docker`: `--init`, memory, CPU and PID limits); wrap them only in `timeout`. Any *raw* Docker build or run goes through `scripts/docker-bounded.sh` (added in CP 0.2): `timeout`, `--init`, `--cpus`, `--memory` and `--pids-limit` for runs; cgroup-limited builds; and a cleanup trap. Before CP 0.2 exists, use those flags directly.
- The last line is always the orphan assertion: `./bin/tartarus cleanup --json | jq -e '.status == "pass" and (.gates[0].summary | startswith("removed 0 "))'`. The command removes orphans and reports how many it removed, and a nonzero count means the checkpoint leaked a container (fix the leak; never ignore it). CP 0.12 or later may replace this with a dedicated `orphans` field.
- A command that only exists after a later checkpoint is never used (Axiom 9).
- Every **Done when** box has at least one Verify line that proves it.
- A gate's result is in `.gates[]` under `name` and `status`; a diagnostic has `gate` and `rule_id` and no status. A fixture that the block checks in place needs its own committed `.tartarus-lock.json` (CP 9.13d).
- A command that must fail is written `if <cmd>; then echo "expected failure"; exit 1; fi`, optionally followed by a check of the reported rule id.
7. **Git:** cards never commit, tag or push on their own. The worker asks Andrew for the milestone go-ahead (D1). If the milestone has no go-ahead yet, it stops after the work is staged and verified.
8. **Language:** plain, direct English. Short sentences. No filler.

## Card format (copy exactly)

```markdown
### CP <M>.<k>: <short imperative title>

| Field | Value |
| :- | :- |
| Milestone | M<n>: <milestone name> |
| Previous / Next | <prev id or "start of milestone"> / <next id or "milestone tag v0.4.0-m<n>"> |
| Depends on | <checkpoint ids that must be done first, or "none"> |
| Decisions | <Q#/D#/GPU/FFI ids, each with a 3–10 word outcome> |
| Rev 7 source | <Rev 7 id(s), "new in Rev 8", or "modified from Rev 7 x.y"> |
| Serves | <exit criterion>; <step>.<need>: <why, one line> |

**Goal.** One or two sentences: the observable outcome.

**Context for a cold start.** Two to five sentences: why this exists, what already exists in the repo (paths), and the facts from the decisions that constrain it.

**Do.**
1. …
2. …

**Files.** `path/a.go`, `path/b.c` *(new)*, …

**Done when.**
- [ ] objective check 1
- [ ] objective check 2

**Verify.**
```bash
scripts/card-preflight.sh <id>    # always first (CP 8.21d): stops a run that would fail
go test ./...                     # always
<checkpoint-specific commands, bounded>
./bin/tartarus cleanup --json     # must report 0 orphaned containers
```

**Do not.** Guardrails: what is out of scope, which locked decision must not be reopened, which shortcut is forbidden.

**On completion.** Run `scripts/checkpoint-close.sh <id> --next <next id>` (with `--summary` / `--current`, and `--image-budget --image-reason` if the image was rebuilt) to update `STATE.md` (Current → this id done, Next → `<next id>`, Plan revision counts, Done log row) and flip the checkpoint's row and counts in `checkpoints/index.md`; confirm `git diff` shows only the expected lines. Put "Done CP <id>. Next: CP <next id>: <title>." in report part 2. End with `Goal condition met: <id> (<commit>)` (agent-brain PROCEDURES §5.3).
```

`Serves` names the exit criterion (`plan.md`) and the need in `docs/path.json` the card meets, for example `E2; olympos-poc.switch: …`. A card that serves no later step says `none` and cites Andrew's ruling, `(Andrew, YYYY-MM-DD)`. `scripts/plan-coherence.sh` checks it.

## Milestone file format

Each `checkpoints/M<n>.md` starts with:

```markdown
# M<n>: <name>

**Purpose.** <2–3 sentences>
**Entry condition.** <what must be true before CP <n>.1>
**Exit condition.** <what must be true to tag v0.4.0-m<n>>
**Checkpoints.** <n>.1 … <n>.<last> (<count>)
```

…followed by the cards in order, and ends with a **Milestone close** card-like section: run local verification and the walkthrough, then end the local close with Andrew's single push command. Andrew opens the milestone PR. After its `ci` is green, tag and merge with his explicit go-ahead, then follow agent-brain PROCEDURES §6.6.
