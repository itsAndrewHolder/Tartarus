# Plan of attack: reorganizing Tartarus for rapid iteration (proposal, 2026-12-12)

Status: **proposal**. Nothing here changes a card, an index row or a release
draft until Andrew decides the block it belongs to (section 9). Decided blocks
are applied as plan revisions in `STATE.md` (Rev 8.3 onward) and in the
release drafts; cards stay frozen and deferred cards move to the draft of the
release that takes them.

Written during CP 7.19a. Andrew's rulings that frame it (same day):

- "Stay the course" is retired: iterate as rapidly as possible toward the end
  goal; the hard part is deciding what goes where.
- Breadth work comes after the speed levers and the parts of Zeus that make
  verification fast.
- Speed problems other than CBMC count too.
- Ceremony stays where it holds state (agents lose state); handholding stays.
- Mechanical over inference: a recurring step that can be derived becomes a
  script; inference is kept for judgment.
- Scripts agents depend on must survive a host migration.
- The sync between copies of the same truth ("the delicate dance") needs an
  owner per edge.
- API and standard library freeze in v0.5.1; v0.6.0 is the point of no return
  (all Tartarus code becomes Tier 0 C89).
- Versioning may change; Andrew calls it cosmetic.

Evidence: read-only analysis jobs run on 2026-12-12 by the delegated model
(DeepSeek) over this repository only, never `~/Reference/`: cost and value of
every remaining v0.4.0 card, dependency and promise consequences, v0.4.1 and
v0.5.0 item classes, Zeus critical path, v0.6.0 port sizing, speed levers,
bookkeeping and sync inventory, and an independent review of this draft. Each
decisive claim was checked against the files by the frontier model; the raw
job outputs are kept outside the repo.

Andrew added on the same day: every facet of the plan gets at least one
creative option that changes the shape of a cost (the way content-addressed
site IDs did), judged against the zero-assurance-loss rule. Each section ends
with one.

## 1. The end state and the critical path

The end goal: a C toolchain we own (compiler, libc, standard library),
compatible everywhere C89 runs, with no capability loss (speed included),
zero or near-zero bugs, a Tier -1 assembly harness, and later Ambrosia and
OlympOS built on it.

Everything on the way serves one critical path:

1. **v0.4.0 tag**: the verified C89 core, slices and gates as product.
2. **Speed**: verification fast enough that iteration is cheap.
3. **Zeus core**: the stages that make L5 fast and let Zeus verify the host.
4. **v0.5.1 freeze**: API and standard library, including every C capability
   the host port needs.
5. **v0.6.0 self-host**: Tartarus in Tier 0 C89, Go deleted.
6. **Then breadth and the owned toolchain**: lanes, GPU, dialects, Tier -1,
   own compiler and libc, Ambrosia and OlympOS.

## 2. Placement rules

A work item goes in the earliest release whose goal it serves, and no
earlier:

1. **Build once.** Go written now is ported in v0.6.0. Today Tartarus has
   **63.6K non-test Go lines plus 39.6K test lines (103K)**; the v0.6.0 draft
   (line 38) guessed about 43K. Even the 63.6K non-test lines are half again
   that guess. Every Go card before v0.6.0 adds port cost.
   New capability lands as a C slice where it can (slices survive), and Go
   only when the gate itself needs it before v0.6.0.
2. **Speed before breadth.** A lever that shortens every later checkpoint goes
   first. Breadth (lanes, GPU, dialects, domains) multiplies verification time
   on every slice, so it waits until verification is cheap.
3. **Baselines before what they judge.** The frozen L5 baseline and per-harness
   timings land before Zeus, so Zeus's speed claims are measured.
4. **Depth before breadth.** A promise is kept on one lane before it is spread
   to ten.
5. **Mechanical over inference.** Bookkeeping that can be derived becomes a
   script before the next milestone, not after.
6. **No silent drops.** A deferred item keeps a row (release draft or
   carry-forward), with the owner decision it reverses named.

## 3. Rest of v0.4.0 (163 cards after CP 7.19a)

Remaining after CP 7.19a by milestone: M7 8 · M8 44 · M9 23 · M10 13 · M11 9
· M12 37 · M13 18 · M14 11. At the M7 pace (3 to 8 cards a day) this is 5 to
8 weeks.

**The v0.4.0 mission sets the bar.** v0.4.0 is "Foundry" (mission.md:57):
every building block the toughest C domains need, proven by one reference
build per domain (hosted CLI, embedded, OS kernel, HPC, WASM), which plan.md
exit criterion E3 (line 46) makes binding, GPU map lane included. Deferring
GPU, SIMD/HPC, WASM or the embedded and OS lanes is therefore a **change to
the v0.4.0 mission**, not a card shuffle: only Andrew can make it, and the
tables below name the promise each one reverses.

### Keep (product promises and the release spine)

- **M7** (9 left): `t_host` and the standard library slices. They are on the
  v0.6.0 critical path (`t_map`, `t_sb`, `t_vec`, `t_str`, `t_fmt`, `t_os`,
  `t_json`, `t_sha256`, `t_diff` cover most of the host's data needs).
- **M8 8.24 to 8.40 and 8.44**: lint detectors and the Mandatory-coverage gate.
  Their fixtures and specs survive the port. 8.44 (feature-macro hole) is the
  best value per cost in M8.
- **M9** best value per cost: 9.5 and 9.8. Keep the rest of M9 except the
  deferrals below.
- **M10, M11**: rules, benchmarks, fuzz and mutation (10.1 unblocks both
  benchmark cards; 11.1 and 11.9 feed the release).
- **M12 12.4** (arch/common C, needed by the runtimes' Tier 0 in 13.20).
- **M13** runtime and slice Tier 0 cards (13.6 to 13.8, 13.12, 13.16 to 13.21)
  and **13.22** re-cut (below).
- **M14** release spine (14.1 to 14.4, 14.6 to 14.11).

### Defer (proposal; each names what it reverses)

| Group | Cards | Why | Reverses | Lands in |
|---|---|---|---|---|
| GPU and accelerators | 12.23, 12.27 to 12.32, 13.5 | Breadth; one serial chain whose only consumer is 13.22; adds GPU runner and SwiftShader layers | E3 GPU map lane (plan.md:46) | breadth release after v0.6.0 |
| SIMD, HPC and MPI | 12.24 to 12.26, 13.1 | Breadth; 12.26 adds an MPI layer | E3 HPC build; Foundry HPC domain (mission.md:57) | breadth release after v0.6.0 |
| Go-only polish | 8.41 to 8.43, 10.7, 11.3, 11.4, 14.5 | Presenters on Go that v0.6.0 deletes; no dependents | check each against mission.md:47 (design enforced as gates) | after v0.6.0, written in C |
| Gate hygiene on doomed code | 13.23 (adds staticcheck), 13.24 | Polices Go and C++ lint code that v0.6.0 deletes | none found | drop; v0.6.0 brings its own hygiene |
| Low value per cost in M9 | 9.15, 9.17 to 9.20; 9.9 | Cheapest to defer with least loss | none found | v0.4.1 or after v0.6.0 |

9.2 (a Go graph merge) is not deferrable alone: kept 9.13 and 11.7 depend on
it.

Open questions, not proposals (Andrew's call, section 9):

- **Windows** (12.8, 12.9, 12.12, 12.13, 13.4): meeting users where they are
  argues for keeping it; the Wine and MinGW layer and the msvcrt-only ruling
  (2026-12-12) bind it. Keep, or move to the breadth release?
- **Embedded and other architectures** (12.5 to 12.7, 12.14 to 12.21, 13.2,
  13.3): QEMU lanes for aarch64, arm, riscv, armv6m and the HAL slice.
  Compatibility everywhere is a core promise, but each lane adds image bytes
  and verification time on every slice. Keep a minimal set (one 32-bit MCU,
  one 64-bit non-x86) or defer all?
- **WebAssembly** (12.1 to 12.3): hard dependencies of 12.22 and the M12 close;
  12.3 is the only WASM domain proof. Deferring needs the M12 close re-cut.
- **12.10** owns axiom 13 (plan.md:70); 12.35 to 12.37 are handholding (12.36
  feeds 14.9). Keep 12.36; ask about the rest.

### Closes that must be re-cut with any deferral

- **13.22** (root workspace, `make check-all`, nightly full fuzz and mutation)
  depends on 16 cards (index.md:394), including the examples 13.1 to 13.5. It
  keeps its job and drops the deferred dependencies; 14.11 re-runs it.
- **13.20** (every runtime to Tier 0) depends on the lane cards 12.15, 12.16,
  12.19 and 12.20 (index.md:392). If those lanes move, 13.20 covers the
  runtimes that exist.
- **12.22** (diff-exec across every execution lane) depends on ten lane cards
  (index.md:352). It runs across the lanes that remain.

### Creative option for section 3: keep the promises, shrink their cost

Instead of deferring whole domains, keep each Foundry promise with **one
minimal proof per domain** run on demand: a domain reference build is a
content-addressed artifact (sources, lane, toolchain ID) verified once and
re-verified only when one of those inputs changes. A domain lane then costs
nothing on checkpoints that do not touch it. This keeps E3 whole while taking
breadth off the critical path's clock; its cost is the content-addressed
result store of section 6, which the speed levers build anyway.

## 4. v0.4.1: narrow it to speed, scripts and scope

Today v0.4.1 holds nine milestones (A3 amended), with "everything" in scope
(A1): lanes (bare32, AVR and I16P16, the C2000 spike and `cl2000`), the QEMU
C28x machine, the executed TMS320C3x lane, CHERI, and the agent tools.

Proposal: v0.4.1 becomes **the speed and scope release**:

- The speed levers of section 6 not already in v0.4.0.
- The bookkeeping and drift scripts of section 7.
- The frozen L5 baseline, per-harness timings and three-valued verdicts
  (already m0/m4; move them first).
- Zeus preparation: the private behavioural spec (A15), the abstract-carrier
  dry run (A16), and the one-function-per-TU runtime split (A9).
- Standard library scope (Part E), extended with the capabilities the port
  needs and Part E lacks (section 5).

Move after v0.6.0 (they are breadth; the C runner takes lanes as table rows):
`L2-x86-bare32` (B4), `L3-avr` and I16P16 (B3), `cl2000` (B2a), the DSP
simulator lanes (B9, B2b), CHERI (B12), and most of the m4 agent-tool set (A7:
`tartarus new`, the L1 preview before the lock, `relock`, `mutate`,
next-action errors, the `gen container` name check, `--type-header`; its
milestone is m4), which is Go surface that v0.6.0 deletes. Next-action errors
and the name check are handholding (axiom 8): keep those two, move the rest. Each reverses an owner decision made in the v0.4.1 grill-me;
the DSP simulators are already C89, so for them the reason is focus, not
double cost. (SHARC is already a late gate after C and assembly mastery, B9.)

### Creative option for section 4: grow the library by demand

Let the v0.6.0 port itself pick the standard library: run a used-symbol scan
over the Go host (which C capabilities each package would call) and admit a
Part E slice only when some port step needs it. The library is then the
smallest set that self-hosts Tartarus, and the v0.5.1 freeze has a measured
reason for every row.

## 5. v0.5.0 to v0.6.0: Zeus core first, then the freeze, then the port

### Zeus stage order (fast L5 first)

The smallest order that delivers fast L5:
front end stage 1 → abstract carrier → Z1 parity → Z2 checked preconditions
→ Z3a loops (nullness and extents) → one function per TU as proof unit → Z6
projection (callees replaced by contracts; the only stage with an L5
wall-time exit, v0.5.0 draft line 107). Then Z3b (C2 keeps all of Z3 in the
v0.5.0 exit) and Z5, then "Zeus verifies the host" prerequisites (per-function
verdict cache, derivation-first template).

The v0.5.0 draft (line 123) estimates that Zeus removes about 10 to 25% of
today's L5 time and that harness structure, per-harness unwind and caching
remove about 30 to 50% more: the harness levers are cheaper and should not
wait for Zeus.

### Zeus items to move after v0.6.0 (none is needed by the port)

| Item | Reverses |
|---|---|
| `t_lower` for C99 to C23, GNU and kernel C; C++ through `t_lower` | C3 |
| Byte-width checking under other byte widths | B2 amended |
| Constant-time property | B15 |
| `t_hot_assert` removal by non-axiomatic proof | none |
| Cppcheck replace, fork or keep | none |
| Reference/target twins as second projection customer | none |
| Microkernel proof of concept Zeus-verified | none |

**Z4 recursion** is Andrew's own value for Zeus (all of C, recursion
included). The v0.6.0 draft (line 61) says recursion is not on the port path.
Proposal: keep it in v0.5.x after Z6, not as a v0.6.0 blocker.

### Capabilities the v0.6.0 port needs that no plan holds yet

- **Process plane**: spawn, timeout, kill and output capture (needed by gates,
  docker, the CLI, the runner, upgrade and MCP). Only a pointer exists
  (v0.6.0 draft line 55).
- **JSON writer**: `t_json` parses; about 16 packages emit reports, SARIF and
  manifests.
- **Regex**: Part E excludes it (v0.4.1 draft line 344), yet sanitizer and
  marker parsing need matching. Revisit the exclusion or specify a small
  matcher.
- **A Tier 0 test harness**: 39.6K lines of Go tests and the E2E suite need a
  home after Go is deleted.
- Already foreseen and cheap: durable write (fsync and rename), calendar time,
  `t_sort`, `t_opt`.

Proposal: these join Part E now and are frozen in v0.5.1 with the rest of the
library. The v0.6.0 size estimate is redone from the measured 63.6K non-test
lines (and, separately, what replaces the 39.6K test lines).

### Creative option for section 5: port by translation, verify by twins

Port the Go host mechanically where it is mechanical (table-driven gates,
manifest schemas, report writers) with a generator that emits Tier 0 C89 from
the Go tables, and keep hand-porting for logic. Each ported package runs as a
twin of its Go original on the whole E2E corpus (byte-identical reports),
the reference/target twin idea applied to the host itself. The port then
proceeds package by package with a proof of equivalence at each step instead
of one cut-over.

## 6. Speed: every lever, not only CBMC

Measured costs: cold dogfood about 600 s, one-edit rerun about 77 s, cold E2E
about 1215 s, any image change about 30 to 35 minutes of machine time. CBMC's
worst cost is cliffs (sudden timeouts that need redesign), not steady time.

| # | Lever | Cost | Effect | Status |
|---|---|---|---|---|
| 1 | Formal asserts end the path on failure (L5 rewrite matched native trap semantics) | done | `t_map` byte-key proofs from over 280 s to 3 to 6 s; all slices' L5 likely faster | CP 7.19a |
| 2 | Runner out of the image: built on the host, mounted read-only, verified by hash; the image keeps only pinned toolchains | 1 to 2 cards | A Go-only change no longer rebuilds the image or invalidates every cache | propose v0.4.0 M7 or first in v0.4.1 |
| 3 | Per-gate code keys (each gate keyed on its own package closure, checked against `go list -deps`) | 1 card | An edit re-runs only the gates it touches | with 2 |
| 4 | E2E: run independent tests in parallel (none do today), build each fixture once (`t_os` is built 6 times), affected-only at checkpoints with the full suite at milestone close | 1 to 2 cards | Cold E2E well under its 20 minutes | propose with 2 |
| 5 | L5 per-harness time budget: warn at a share of the deadline, and a sandbox timeout names the slow harness | 1 card | Cliffs show up early and are actionable | propose v0.4.0 |
| 6 | Harness structure and caching (v0.5.1 draft line 73) | milestone | 30 to 50% of L5 time | pull earlier, ahead of Zeus |
| 7 | Zeus Z6 projection | release | Small residual proofs | v0.5.0 |

Creative options (detailed in the research seeds, to be tested against the
code before any card): **counted, not timed** benchmarks (deterministic
instruction or simulated-cost counts make ratio gates exact and cacheable on
any machine, with wall time only as a milestone cross-check); **prove a
generator template once** with symbolic geometry so new container instances
cost no L5 time; **semantic proof keys** (a normalized program hash of a
harness's callees, so comment and layout edits never re-prove);
**negative fixtures memoized** by (fixture, runner, toolchain) hash.

Lever 2 is the largest non-CBMC multiplier: today the runner is the only Go
artifact in the image (Dockerfile lines 103 and 250) and it links the
generator, so even a template fix forces `make image` and a cold
re-verification (it happened twice in CP 7.19a).

## 7. Ceremony and scripts

Keep the state-holding ceremony (STATE.md, cards, carry-forward, goal
reports). Script the bookkeeping:

- **`scripts/checkpoint-close.sh <cp>`**: derives and writes the index status,
  Current and Next, counts, the done-log row skeleton, the image budget entry
  (bytes measured, never typed), and carry-forward row removal; refuses on any
  cross-file mismatch; never writes prose it was not given; never runs git.
  Its test runs it on a copy with planted drift (today's M7 heading says 29
  cards where the totals say 36).
- **`scripts/drift-check.sh`**: one line per sync edge, OK, DRIFT or
  UNCHECKED; wired into `make check-all` and the session preflight.
- **Rehearsal and Verify runners**: the per-checkpoint scripts written by hand
  every card (amend and full `--no-cache` check on fresh copies; run the
  card's Verify list; regenerate generated instances) become one repo script
  each, taking slice names as arguments.

Rule: a scratch script used in two checkpoints graduates into `scripts/`.

Creative option: **STATE.md as a rendered view**. Counts, Current, Next and
status flips are generated from the index and the done log; people and
agents write only prose and decisions. Cards carry a machine-readable Verify
block (fenced commands with the expected last line), so one
`scripts/card-verify.sh <cp>` replaces every hand-written per-card script.

## 8. Backups and sync

**Backups.** What an agent needs to work survives a host migration:
agent-brain (AGENTS.md, skills, scripts, templates, private archives) is on
GitHub; the project repos are on GitHub with the milestone branch
backup-pushed daily; `backup-sync.sh` mirrors machine state and
`~/Work/.research` daily. Scratch (`~/.cache/agent-scratch`) is throwaway by
design, which is why scripts graduate (section 7). Large project files
(images, caches, build trees) are rebuilt, not backed up.

**Sync edges** (one owner script and one drift check each):

| Edge | Owner today | Drift check today |
|---|---|---|
| index.md ↔ cards ↔ STATE.md counts and Next | by hand | none (proposed `checkpoint-close.sh`) |
| image-budget.json ↔ measured image | by hand | `make image-report` |
| SKILL.md ↔ CLI help | by hand | none |
| docs/manifest.md ↔ contract fields | by hand | none |
| rule docs ↔ registered rule ids | by hand | none |
| foreign-deps ledger ↔ Dockerfile | generator | test |
| Tartarus slice ↔ standalone `tartarus-*` repo | PROCEDURES §2 by hand | none |
| agent-brain ↔ ~/.agents links | `bootstrap.sh` | `bootstrap.sh --check` |
| subagent backend per harness | `subagent-use.sh` | none |
| review page ↔ published copy | `artifact-status.sh` | preflight |
| three memory stores (harness memory, EverOS, AGENTS.md and skills) | judgment | none |

Proposal: fewer edges first (generate one copy from the other where possible:
SKILL.md command list from CLI help, rule docs from the registry), then one
check per remaining edge in `drift-check.sh`, surfaced by the preflight.

Creative option: **one source, many renderings**. Each fact that lives in two
places gets a single owner file and every other copy carries the owner's
content hash in a header comment; the drift check is then one hash compare
per copy, and a stale copy names its owner and the command that regenerates
it.

## 9. Decisions for Andrew, in order

1. **Rest of v0.4.0**: keep the Foundry mission whole with the creative
   option of section 3, or change it (the deferral table, with the E3 and
   mission promises it reverses), plus the Go-only polish, hygiene and M9
   deferrals and the 13.22, 13.20 and 12.22 re-cuts.
2. **Rest of v0.4.0, open questions**: Windows, embedded/other architectures,
   WebAssembly, 12.10 and 12.35/12.37.
3. **Speed levers 2 to 5**: insert them into v0.4.0 now (before CP 7.20) or as
   the first milestone of v0.4.1.
4. **v0.4.1**: narrow to speed, scripts and scope; move the breadth lanes and
   the m6 agent-tool set after v0.6.0.
5. **v0.5.0**: Zeus stage order with fast L5 first; move the listed items after
   v0.6.0; Z4 recursion in v0.5.x.
6. **Part E**: add the process plane, JSON writer, regex decision and Tier 0
   test harness.
7. **Versioning**: keep the numbers (renumbering touches hundreds of
   references for no gain) and give each release a one-line goal:
   v0.4.0 verified core · v0.4.1 speed and scope · v0.5.0 Zeus core ·
   v0.5.1 freeze · v0.6.0 self-host · v0.6.x and later breadth and the owned
   toolchain.
