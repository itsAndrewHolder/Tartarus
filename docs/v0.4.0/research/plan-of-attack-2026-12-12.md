# Plan of attack: reorganizing Tartarus for rapid iteration (rev 2, decided as Rev 8.3, 2026-12-12)

Status: **decided** (grill-me 2026-12-12, applied as plan revision Rev 8.3; see section 16 for each decision and where it landed). Where section 16 or the decision rows in `STATE.md` ("Rev 8.3 decisions", Q1–Q20) differ from the proposal text below, they win; the text below is kept as the reasoning. Earlier status: **proposal, rev 2**. Rev 1 (committed with CP 7.19a, 2d1175f) was reviewed
adversarially; rev 2 fixes the errors that review confirmed (section 15) and adds what rev 1
lacked (the freeze question, per-program assert forms, the port of `tartarus-lint`'s C++, the
report shape, yardsticks, the review-page cleanup). Nothing here changes a card, an index row
or a release draft until Andrew decides it in the grill-me on this plan. Decided blocks are
applied as plan revision **Rev 8.3** (`STATE.md`, `checkpoints/index.md`, the release drafts and
the v0.4.0 review page); cards stay frozen, and moved cards go to the draft of the release
that takes them.

## 0. Rulings that frame it

From `STATE.md`, "Andrew's direction during CP 7.19a" (2026-12-12), and his notes after the
CP 7.19a report:

- **Stay the course is retired.** Iterate as fast as possible toward the end goal; the hard
  part is deciding what goes where.
- **Best in the world, across the full breadth of C domains, in every aspect** of the project.
  "No capability loss, including speed" means product capability: the project as a whole keeps
  the toughest C domains possible, with zero runtime penalty for users. Verification time is a
  net trade-off, not that axiom.
- **Breadth after the speed levers and the Zeus core** (proof caching, Z6 contract projection).
  Speed costs outside CBMC count too.
- **Mechanical over inference.** A recurring step that can be derived becomes a script.
- **Ceremony that holds state stays, and so does handholding.** Checkpoint reports are messy
  but keep state: tidy their shape, never cut them.
- **Agent scripts survive a host migration. Every sync edge has an owner.**
- **Creative options in every facet**, each with its failure mode and guard.
- **The four speed cards are approved for insertion**; where they go is a grill-me decision.
- **API and standard library freeze in v0.5.1; v0.6.0 is the point of no return** (all of
  Tartarus in Tier 0 C89). Versioning may change; Andrew calls it cosmetic.

**Evidence.** Read-only analysis jobs by the delegated model over this repository only (never
`~/Reference/`), each attacked by a second job, then reviewed by the frontier model. Every
citation in this file was opened in the tree on 2026-12-12. Delegated output proved unreliable
in every class (invented citations, wrong "corrections", stale line numbers), so nothing here
rests on a delegated claim alone. The speed figures are from the CP 7.19a verify run, after
the assert-form change. Raw job outputs and the review stay outside the repository.

## 1. The end state and the critical path

The end goal: a C toolchain we own (compiler, libc, standard library), compatible everywhere
C89 runs, with no product capability lost, zero or near-zero bugs, a Tier -1 assembly harness,
and later Ambrosia and OlympOS built on it.

The critical path:

1. **v0.4.0 tag**: the verified C89 core, slices and gates as a product.
2. **Speed**: verification cheap enough that iteration is cheap.
3. **Zeus core**: the stages that make L5 fast and let Zeus verify the host.
4. **v0.5.1 freeze**: API and standard library, including every capability the host port needs.
5. **v0.6.0 self-host**: Tartarus in Tier 0 C89; no Go left (`v0.6.0/draft.md:31`).
6. **Breadth, then the owned toolchain**: lanes, GPU, dialects; then Tier -1, `tplibc` and
   the owned compiler behind the C mastery gate (`roadmap.md:50`); then Ambrosia and OlympOS
   (`roadmap.md:51`).

**Hard constraint: no domain made impossible.** Moving work later is a schedule choice.
Making a domain unreachable (an API frozen in a shape a domain cannot use, a data model
hard-coded, a capability dropped without a home) is not allowed.

## 2. Placement rules (rev 2)

1. **Admissible first.** Every move names its new home and the owner decision it reverses.
   A move past the v0.5.1 freeze is admissible only if the freeze allows later additions
   (decision 1, section 14) or the item shapes no frozen API.
2. **Freeze-safe.** Whatever a frozen API must be correct for lands before v0.5.1: byte widths
   8, 16 and 32 (`roadmap.md:27`), 16-bit `int` (the DOS 16-bit lane keeps it under test), the
   Win32 backend of `t_os` and `t_host` (msvcrt only, `STATE.md:294`, `:354`), the HAL and MMIO
   conventions, and the lane the v0.6.0 proof of concept runs on.
3. **Net trade.** An item costs its one-time work, plus its recurring cost on every later
   checkpoint, plus its port cost. It is weighed against the capability it buys. Verification
   time is a cost to weigh, never a veto.
4. **Build once.** Go written now is written again in v0.6.0: today **63,605 non-test Go lines
   plus 39,599 test lines** (`internal/gates` alone 24,772; the v0.6.0 draft guessed about 43K in
   all, `v0.6.0/draft.md:38`, and 18.3K for gates, `:23`). `tartarus-lint` is **3,607 lines of
   C++** on libclang (`checks_ast.cpp` 1,749), replaced by the owned front end in v0.6.0
   (`v0.6.0/draft.md:24`), and M8 adds 44 cards to it. New capability lands as a C slice where it
   can; Go or C++ only when a gate needs it before v0.6.0.
   [**Changed (Andrew, 2026-12-16, Go until Ambrosia; Rev 9):** Go written now is written again
   once, in Ambrosia at Ascension, not in C89 in v0.6.0. The rule still holds: new capability
   lands as a C slice where it can, and Go only where the host needs it.]
5. **Split the gate from its encoding.** A gate's specification, fixtures and negative fixtures
   survive the port; its Go or C++ code does not. A gate needed now is written so its durable
   part is data.
6. **Speed before breadth.** A lever that shortens every later checkpoint goes first; breadth
   multiplies verification time on every slice.
7. **Baselines before what they judge.** `docs/bench/l5-baseline.json` (it does not exist yet)
   lands before Z6, whose exit is measured against it (`v0.5.0/draft.md:107`).
8. **Freeze before port; port in import-graph order.**
9. **Mechanical over inference.**
10. **No silent drops.** A moved item keeps a row in its new release draft.

**Creative option: a placement ledger.** Each pending item gets one machine-readable row (size
band, recurring cost, port cost, freeze-shaping flag, domain, the decision it reverses), and a
script flags every row that breaks a rule above. Andrew then rules on the rules and the flagged
rows, not on 300 items one by one. *Failure mode:* false precision in the bands. *Guard:* the
script only flags; it never places anything.

## 3. Rest of v0.4.0 (163 cards after CP 7.19a)

Counted from `checkpoints/index.md` rows: 133 done, 163 to do, 6 superseded. To do by
milestone: M7 8 · M8 44 · M9 23 · M10 13 · M11 9 · M12 37 · M13 18 · M14 11. Every one of the
163 pays the per-checkpoint cost of section 7, which is why speed goes first.

**The mission sets the bar.** v0.4.0 is "Foundry" (`mission.md:57`): every building block the
toughest C domains need, proven by one reference build per domain. Exit criterion E3
(`plan.md:46`) binds seven builds: hosted CLI, embedded (Cortex-M0), OS (RISC-V virt), HPC,
the GPU map lane, WASM and Windows (Wine). Moving any of them is a **mission change**, which
only Andrew can make.

### 3.1 Keep (the release spine and the product promises)

- **M7 (8): 7.20 to 7.27.** `t_host`, `t_opt`, `t_topo`, `t_ring`, `t_list`, `t_sort`, `t_prng`
  and the replacement invariant: E2 building blocks (`plan.md:45`) and the v0.6.0 host's data
  structures.
- **M8 (44).** The MISRA C:2025 engine. E8 (`plan.md:51`, zero deviations) needs it; 8.41 is a
  fix producer (handholding, axiom 8). Its encoding is decision 7 (section 3.4).
- **M9 (23), all of it.** Rev 1's deferral of 9.15 and 9.17 to 9.20 is withdrawn: these close
  bug classes (Unicode bidirectional text, padding leaks, non-reentrant calls, `INT_MIN / -1`,
  null arithmetic; `index.md:285-290`). 9.9 makes paging containers safe across threads
  (`index.md:279`); the index narrative puts it before `t_threads` (`index.md:25`).
- **M10 (13), M11 (9).** 10.7, 11.3 and 11.4 are design-as-gates promises (`mission.md:47`),
  not polish. 10.1 unblocks the benchmark cards.
- **M12 kept set:** 12.4 (shared freestanding `memcpy` family, needed by 13.20); Windows
  12.8 to 12.13 (the Win32 `t_os`/`t_host` backend is freeze-shaping, and 12.10 owns axiom 13,
  `plan.md:70`); embedded and OS 12.14 to 12.21 (HAL and MMIO conventions are freeze-shaping;
  `L3-riscv64-virt` carries the v0.6.0 proof of concept, `v0.6.0/draft.md:26`); 12.22 re-cut
  (below); call gates and call plans 12.33 and 12.34 (E2); 12.35 to 12.37 (onboarding and
  `tartarus cc`; 12.36 feeds 14.9).
- **M13 kept set:** 13.2 to 13.4 (embedded, OS and Windows examples), 13.6 to 13.8, 13.12,
  13.16 to 13.21, 13.22 re-cut, 13.24.
- **Tension, named.** Keeping Windows, embedded and OS in v0.4.0 puts three domains ahead of
  Z6, against the letter of "breadth after the speed levers and the Zeus core". The reason is
  freeze-safety; they still follow the speed cards. Decision 3 asks Andrew, with the v0.5.1
  alternative and a creative split (the C side now, the executed lanes later).
- **Every existing gate and lane stays**: L0 to L5, DOS 16 and 32, LEON3 and the real-kernel
  lanes. Lane tiers decide which of them run on each checkpoint.
- **M14 (11), all of it.** Rev 1's deferral of **14.5 is withdrawn**: v0.4.1 A5 measures
  detection against TartarusBench v0, which 14.5 publishes (`v0.4.1/draft.md:35`).

### 3.2 Recommended move: breadth domains to the first breadth release after v0.6.0

| Group | Cards | Why it can move | Reverses | Lands in |
|:-|:-|:-|:-|:-|
| WebAssembly | 12.1 to 12.3 | No frozen API depends on it (ILP32 is already covered by the DOS 32-bit and LEON3 lanes) | E3 WASM build; Foundry WASM domain (`mission.md:57`) | wave 2 (v0.6.x, `roadmap.md:262`), as a table row (`v0.6.0/draft.md:23`) |
| User-mode lanes | 12.5 to 12.7 | 64-bit and 32-bit non-x86 coverage stays through `L3-riscv64-virt`, `L3-armv6m`, LEON3 and the real-kernel lanes | none of E3 by itself; 12.22's lane list | wave 2 |
| HPC and GPU | 12.23 to 12.32 | A chain whose only consumers are 13.1 and 13.5 (12.26, the MPI adapter, has none); adds GPU runner layers; GPU evidence needs a real GPU machine (`plan.md:195`) | E3 HPC and GPU map lane; Foundry HPC domain | wave 2 |
| Their examples | 13.1, 13.5 | Consumers of the moved chain | E3 | wave 2 |

18 cards, about a ninth of what is left. Admissible only if the freeze allows later additions
(decision 1): `hpc_accel` and the GPU kernel subset would then join the library after the
freeze instead of shaping it. Hand-written SIMD `.S` kernels (12.24) are not Tier -1
(`roadmap.md:185`), so nothing there conflicts with the mastery gate.

### 3.3 Small trims

| Cards | Proposal | Why | Reverses |
|:-|:-|:-|:-|
| 8.42, 8.43 | After v0.6.0, written in C | `audit --tiers` and `--ai-trace` are Go presenters with no dependents and no exit criterion naming them | none found |
| 13.23 | Re-cut: the gate runs the existing `lint-go` checks (`gofmt -s`, `go vet`, `Makefile:51-53`), no staticcheck | A new foreign tool for code v0.6.0 deletes | 13.23's staticcheck clause |

9.2 (the Go lock-order merge) cannot move alone: 9.13 and 11.7 depend on it.

### 3.4 Build-once risk in M8

M8's 44 cards are C++ checks in `tartarus-lint` (8.1 scaffolds `checks_misra25.cpp`). At
today's density (3,607 lines for about 37 rule ids) they could roughly double the C++ that the v0.6.0
front end must replace (an estimate; measure after 8.1). The rule specifications and fixtures
survive; the C++ does not. The v0.6.0 draft already asks whether libclang may stay one release
longer, with a recorded reason (`v0.6.0/draft.md:40`).

### 3.5 Closes to re-cut with any move

- **13.22** (root workspace, `make check-all`, nightly full fuzz and mutation) depends on 16
  cards (`index.md:394`), including 13.1 to 13.5. It keeps its job over the examples that remain.
- **13.20** (every runtime to Tier 0) depends on 12.15, 12.16, 12.19, 12.20 (`index.md:392`); all
  kept under the recommendation.
- **12.22** (diff-exec across every execution lane) depends on ten lane cards (`index.md:352`);
  under the recommendation it keeps 6.5, 12.8, 12.9, 12.12, 12.19 and 12.20. 12.33 depends on it.

### 3.6 Creative option: lane tiers now, keep every domain

Pull the lane tiers decided for v0.4.1 (B5: the inner profile walks only inner-tier lanes,
`roadmap.md:141`) into v0.4.0 and land every domain as a full-tier lane: domain lanes run at
milestone close and on edits that touch them, never on the per-checkpoint inner loop. E3 stays
whole and per-checkpoint cost stays flat as domains are added. *Failure mode:* a domain bug
surfaces only at milestone close. *Guard:* affected-only selection (S.3's dependency map) runs a
full-tier lane whenever an edit reaches code that lane covers. It does not remove the one-time
build cost or the Go port cost of the 18 cards; it removes their recurring cost.

## 4. v0.4.1: gate truth, baselines, freeze-safety and the speed tail

Today: ten milestones `0.4.1-m0` to `m9` (A3 reordered, `v0.4.1/grill_me_questions_decisions.md:101`,
the authority): m0 gate truth plus two 32-bit-byte compiler spikes; m1 runtime split and export
truth; m2 lanes (lane tiers, port-kit startup rule, B1, byte-width lint and audit,
`L2-x86-bare32`, the `t_f64` binary32 arm and `I16P16` row, `L3-avr`, the C2000 spike and
`cl2000`); m3 the DSP lanes on our own simulator (C3x, SHARC gen 1 with our own assembler and
linker, the executed C28x; `:99`, `:100`); m4 measurement and baselines; m5 proof cost; m6 agent
tools; m7 caps, budgets, translation limits, the constant-time gate and polish; m8 the
capability-hardware lane (CHERIoT first, `:102`); m9 release. A1 put everything in scope (`:25`).

### 4.1 Recommended shape

Keep, in this order: m0 gate truth; m1 runtime split and export truth; **freeze-safety** (lane
tiers; the port-kit startup rule, which settles whether boot stubs are port-kit files or Tier -1,
with `arch/leon3/crt0.S` as the precedent, `roadmap.md:248`; B1's minimum-width types; the
byte-width lint rule and core-slice audit; the `I16P16` data-model row as an audit target; the
`t_f64` binary32 arm); m4 measurement and baselines
(per-harness unwind first, then the frozen L5 baseline); m5 proof cost; m6 the handholding part
of the agent tools (decision 9); m7 caps and polish; the bench-verdict tool (C6, `:86`; the
earlier re-cut dropped it silently); the speed cards not done in v0.4.0; the checkpoint scripts
(section 9); Part E plus the port capabilities (section 6.3); m9 release.

Move to wave 2 after v0.6.0, as table rows: `L2-x86-bare32` (B4, `:45`), the executed `L3-avr`
lane (B3, `:44`), the C2000 spike and `cl2000` (B2a, `:55`), the two compiler spikes, the DSP
lanes and the SHARC tools (B9, `:68`, `:100`; executor `:99`), the C28x machine (B2b, `:56`) and
CHERIoT (B12, `:71`, `:102`). Each reverses the decision named, plus A1 and A3 (reordered).

Why this is admissible: the 16- and 32-bit-byte domains stay reachable, because the lint and
the audit keep every API the freeze locks correct for `CHAR_BIT` 8, 16 and 32 (B2 amended,
`:54`), and the data model is a target row the front end reads (`v0.6.0/draft.md:46`). The
executed lanes then arrive as rows, written once.

### 4.2 Creative option: simulators as slices, lanes as rows later

The DSP simulators are C89 already (`v0.6.0/draft.md:23`), so they need no port. Build the C3x
simulator now as an ordinary Tier 0 slice with its own tests and no Go lane wiring; the lane
becomes one table row in v0.6.0. The asset grows with zero double cost. *Failure mode:* a
simulator nobody runs rots. *Guard:* its own slice gates (L0 to L5) run on every verify like any
slice, and one fixture program executes on it in its test.

## 5. v0.5.0: the Zeus speed core first

### 5.1 Stage order (fast L5 first)

Front end stage 1 (`v0.5.0/draft.md:37`) → abstract carrier → Z1 parity (`:102`) → Z2 checked
preconditions → Z3a loops, nullness and extents (`:104`) → one function per translation unit
as the proof unit (`:67`) → **Z6 projection** (`:107`, the only stage whose exit is L5 wall time,
measured against `l5-baseline.json`). Then Z3b (C2 keeps all of Z3 in the v0.5.0 exit,
`decisions.md:82`) and Z5 (`:106`), then the per-function verdict cache (`:122`) and the "Zeus
verifies the host" prerequisites (`v0.6.0/draft.md:61-62`).

The v0.5.0 draft estimates that Zeus removes about 10 to 25% of today's L5 time, and harness
structure, per-harness unwind and caching about 30 to 50% more (`:123`, an estimate to be
measured; the v0.5.1 draft places those levers ahead of the engine, `v0.5.1/draft.md:73`).
They are cheaper and do not wait for Zeus (section 7).

### 5.2 Speculative Zeus features: where they go

| Item | Proposal | Reverses |
|:-|:-|:-|
| Z4 recursion and adopted code (`:105`) | v0.5.x, after Z6; not a v0.6.0 blocker (recursion is not on the port path, `v0.6.0/draft.md:61`) | none (Andrew's value for Zeus, all of C, is kept) |
| `t_hot_assert` removal by non-axiomatic proof (`:42`, exit `:49`) | v0.5.x, after Z6. No core has a site yet (only the runtimes and `include/`), so the exit needs a named core first | the v0.5.0 exit at `:49` |
| `t_lower` for C99 to C23, GNU and kernel C; C++ through lowering (`:43`) | after v0.6.0 | C3 (`decisions.md:83`) |
| Checking code under other byte widths (`:10`) | after v0.6.0; the lint and audit stay in v0.4.1 | B2 amended (`decisions.md:54`) |
| Constant-time property (`:12`) | after v0.6.0 | B15 (`decisions.md:74`) |
| Reference and target twins as a second projection customer | with `tplibc`, behind the mastery gate | none (`STATE.md:809`, a direction, not a release decision) |
| Cppcheck: replace, fork or keep (`:44`) | re-target the ledger row from v0.5.0 with a recorded reason (decision 12) | `docs/foreign-deps.json:185-191` (`replace`, `v0.5.0`), under E11 (`plan.md:54`) |

The microkernel proof of concept is **not** moved: it is the v0.6.0 mission
(`mission.md:59`; `v0.6.0/draft.md:26`, `:33`). Rev 1 listed it as "reverses none"; that was wrong.

### 5.3 Creative option: Z6 on the containers first

The four generated containers (`t_sb`, `t_map`, `t_pool`, `t_vec`) are 201 of 881 L5 seconds
(23%) after CP 7.19a, and `t_sb` is the largest L5 slice (136 s). All four come from one
generator (`tartarus gen container --kind sb|map|pool|vec`), so their code follows shared
templates. Run Z6's first projection on the templates: one abstract per template function,
generated into every instance with its code. *Failure mode:*
instance geometry (page size, resident cap) feeds arithmetic the abstract cannot carry, so
instances still need value proofs. *Guard:* per-instance residual proofs stay, and the exit is
the measured L5 drop per container against the baseline, not an assumption.

## 6. v0.5.1 freeze and the v0.6.0 port

### 6.1 What the freeze locks

`roadmap.md:137` freezes "the public C API of the core slices and the contents of the
Tartarus Standard Library" in v0.5.1. It does not say whether slices or functions may be added
afterwards. Decision 1 asks; the recommendation is **additive after the freeze**: frozen
signatures and semantics never break, new slices and new functions may be added in any later
release, and a breaking change needs a recorded deprecation across one X.Y.1. Without that,
every move in sections 3.2 and 4.1 would make its domain impossible.

### 6.2 The port, sized and ordered

- **Size**: 63,605 non-test Go lines, 39,599 test lines, 3,607 C++ lines plus M8's additions.
  The v0.6.0 size estimate is redone from these numbers.
- **C++ too**: front end stage 2 replaces libclang in `tartarus-lint`, with lint output
  identical on the fixture corpus (`v0.6.0/draft.md:24`). A slip needs a recorded reason (`:40`).
- **Order from the import graph, by script**: the hand-written order in the research job broke
  real imports (`internal/contract` imports `internal/diag`; `internal/compliance` imports both:
  `internal/contract/negprobe.go:11`, `ratchet.go:13`, `internal/compliance/report.go:11-12`).
  A script derives the order from `go list -deps`.
- **A frozen oracle image** of the Go host stays runnable for the whole port.

### 6.3 Capabilities the port needs that no plan holds yet

- **Process plane**: spawn, timeout, kill and output capture. Gates, the Docker layer, the
  CLI, the runner, upgrade and MCP all need it; only a pointer exists (`v0.6.0/draft.md:55`).
- **JSON writer**: `t_json` parses; reports, SARIF and manifests are written by many packages.
- **Regex**: 49 non-test Go files import `regexp` (26 in `internal/gates`), 155 non-test
  compile sites (153 `MustCompile`, 2 `Compile`; 213 with tests; recounted for Rev 8.3, rev 2
  said 211 compiled patterns). Part E excludes regex (`v0.4.1/draft.md:344`). Decision 14.
- **A Tier 0 test harness**: the 39,599 test lines and the E2E suite need a home once Go is gone.
- Already foreseen: durable write (`v0.4.1/draft.md:338`), calendar time, `t_sort`, `t_opt`.

These join Part E in v0.4.1 and freeze in v0.5.1 with the rest of the library.

**Library floor, not demand alone.** Rev 1's creative "grow the library by demand" made port
need the only admission test. The floor is E2's building blocks (`plan.md:45`) plus Part E's
domain clauses; the port's used-symbol scan adds to that floor and never removes from it.

### 6.4 Creative option: port by translation, checked by twins

Port mechanically where the Go is mechanical (table-driven gates, schemas, report writers) with
a generator that emits Tier 0 C89 from the Go tables, and hand-port the logic. Each ported
package runs beside its Go original over the whole E2E corpus. Reports compare **after a
normalizer strips timing fields** (`duration_ms` is required in every gate result,
`schemas/report.v2.json:125`), so "byte-identical" means identical after normalization.
*Failure mode:* the normalizer hides a real difference. *Guard:* it strips only fields the schema
marks as timing, and the strip list is itself a reviewed file.

A second creative option, cheaper and immediate: **write new E2E tests as transcripts**
(command, normalized expected output) run by a small runner, so tests written from now on are
data the C harness replays in v0.6.0 instead of Go to port. *Failure mode:* brittle transcripts.
*Guard:* the same normalizer and a regenerate command that shows the diff.

## 7. Speed: every lever, not only CBMC

### 7.1 Measured after CP 7.19a

From the CP 7.19a verify run (2026-12-12, after the assert-form change; sandbox 8 CPUs, one L5
program at a time, CPUs 0 to 11). A plain `check` runs up to four L5 programs at once
(`internal/envcfg/envcfg.go:354-362`), so its L5 wall time is below the summed figure:

| Item | Seconds |
|:-|-:|
| `make verify-run`, total | 2196 |
| E2E suite | 1164 (plus the timing bench, 60) |
| Dogfood, 21 slices, all gates summed | 1606 |
| of which L5 (CBMC) | 881 (55%) |
| Largest L5: `t_sb` 136, `t_str` 129, `t_u64` 109, `t_rtmath` 96, `t_f64` 63, `t_fmt` 54, `t_os` 43, `t_arena` 42, `t_map` 39 | |

Rev 1's figures (cold dogfood about 600 s, one-edit rerun about 77 s, E2E about 1215 s, an
image change about 30 to 35 minutes) **predate the CP 7.19a assert form** and are superseded
here except the image-change figure, which was not re-measured.

### 7.2 The halting assert form, judged as a net trade

CP 7.19a's form (`internal/opencode/asserts.go:142`) ends a path at a failed assertion. It made
`t_map` provable (165 s to 39 s) and costs other slices: `t_os` about 1.8× (17.5 s to 37 s,
paired), `t_fmt` +27%, `t_pool` +26%, `t_str` +17%, `t_sb` +8% (`STATE.md`, "Found during
CP 7.19a"). Rev 1's "all slices' L5 likely faster" was wrong.

**Per-program form selection is sound for the verdict.** If every assertion holds on every path
under the bare form, the added assumptions never prune anything, so the halting form passes too.
If the bare form fails, take the first failing assertion on that path: every earlier assertion
held, so the same path exists under the halting form and fails there too. Pass and fail
agree; only the list of failing sites can differ, because the bare form keeps running after the
first failure and may report later sites the program could never reach. So: choose the
faster form per harness, put the form in the proof key, and re-run any failure under the
halting form to name the site. (The double-evaluating variant was measured to fail on side
effects and is never used.)

### 7.3 The speed cards (approved; placement is decision 4)

| Card | What | Guards from review, checked in code | Size |
|:-|:-|:-|:-|
| **S.1** runner out of the image | Host-built runner mounted read-only; the image keeps only pinned toolchains (today the runner is built and copied in, `docker/Dockerfile:103`, `:250`) | Mount from a content-addressed path, so the file read is the file hashed; the digest is of the file, never embedded in it; proof keys already hash the generated files (`internal/gates/proofcache.go:376-389`), so they need no runner field | 1 to 2 cards |
| **S.2** per-gate code keys | Each gate keyed on its own package closure (`go list -deps`), not the whole binary (`HostBinary` sits in every gate key today, `internal/gates/cache.go:41`, `:81`) | Settle the key with S.1 in one design; MISRA tables come in as package `docs/misra` (`docker/Dockerfile:93-94`); do not reuse the tree walker that skips `tartarus.json` and `assert_sites.json` by name | 1 card |
| **S.3** E2E | Parallel independent tests, each fixture built once (at least three tests copy and build `t_os` separately), affected-only per checkpoint and the full suite at milestone close | Use the existing `TestMain` (`internal/e2e/upgrade_test.go:27`); a sandbox container takes the whole island, so the parallel cap counts containers, not tests | 1 to 2 cards |
| **S.4** L5 per-harness budget | Warn at a share of each harness's own deadline; a sandbox timeout names the slow harness and its time | Stdout is dropped on a timeout (`internal/docker/runner.go:418-424`), so timings need their own channel; a report with any diagnostic is never cached (`cache.go:300-310`), so warnings are not diagnostics | 1 card |
| **S.4b** per-program assert form | Section 7.2 | Form in the proof key; failures re-run under the halting form | 1 card |

Together about 5 to 7 cards. Each card measures its own before and after in the same session,
paired, and reports the saving as seconds or as "within the A/A band".

### 7.4 The other levers

| Lever | Where | Status |
|:-|:-|:-|
| Skip unreached harnesses, run up to four L5 programs at once | CP 7.12a: 924 s to 467 s, cold, all cores (`STATE.md:570`) | done |
| Exact CBMC proof reuse and verified-gate reuse | CP 7.17a (`internal/gates/proofcache.go`) | done |
| Per-harness unwind, then the frozen L5 baseline | v0.4.1 m4 | planned |
| Harness structure and caching, ahead of the engine (`v0.5.1/draft.md:73`) | pull into v0.4.1 m5 | proposal |
| Lane tiers (B5) | v0.4.1, or v0.4.0 under the section 3.6 option | decided for v0.4.1 |
| Zeus Z6 projection | v0.5.0 | planned |

### 7.5 Creative options (each with its failure mode and guard)

- **Portfolio race of assert forms.** For a harness with no recorded winner, run both forms at
  once and take the first pass; pin the winner for that harness. *Failure mode:* double CPU per
  harness. *Guard:* race only unpinned harnesses, inside the same island budget.
- **Counted, not timed, benchmarks.** Ratio gates on deterministic counts (instructions on our
  own simulator or an emulator's instruction counter) are exact and cacheable on any machine.
  `perf_event` is blocked by the sandbox's seccomp profile, so counts cannot come from
  hardware counters. *Failure mode:* counts stop tracking real speed. *Guard:* a wall-time
  cross-check at milestone close.
- **One dependency map, two consumers.** S.2's per-gate closure map also drives S.3's
  affected-only E2E selection, so it is built and tested once. *Failure mode:* a missed edge
  skips a test that should have run. *Guard:* the full suite runs at milestone close, and a test
  that fails there after being skipped becomes a map bug with a regression test.

## 8. Speed and breadth beyond v0.6.0

- **Wave 2 (v0.6.x, `roadmap.md:262`)**: the lanes moved from v0.4.0 and v0.4.1, as table rows
  (`v0.6.0/draft.md:23`). **Wave 3** follows the mastery gate (`roadmap.md:268`).
- **Tier -1, `tplibc` and the owned compiler** wait until the C mastery gate has held for two
  consecutive releases (`roadmap.md:50`); the Tier -1 tooling decision exists (`roadmap.md:192`),
  and its admission rules are at `roadmap.md:217-221`. They are registered, not scheduled.
- **Ambrosia and OlympOS** wait for C and assembly mastery and an owned compiler and libc
  (`roadmap.md:51`). **No item for them lands before v0.6.0 unless it has its own C-side
  reason.** Items that qualify, all already planned: the data model as a target row
  (`v0.6.0/draft.md:46`, decided), the front end's target-neutral boundary (`:45`, needed by the
  owned compiler), Zeus abstracts on the host (`:61-62`), and the microkernel proof of concept
  (`mission.md:59`).
- **Byte widths**: 8, 16 and 32 only; 24 and 9 are out (`roadmap.md:27`).

## 9. Ceremony and scripts

Keep the ceremony that holds state: `STATE.md`, cards, the carry-forward, one commit per
checkpoint, the report. Script the bookkeeping.

### 9.1 Report shape: three parts

1. **Outcome and figures**: one line (checkpoint, commit, verdict), then a figures block that a
   script prints from command output (counts, verify times, image delta, orphans, top L5).
2. **Findings and decisions**: only what is new, each linked to its `STATE.md` row instead of
   repeated.
3. **Handoff**: "Your steps", one short `/goal` block, the `Goal condition met:` line.

The `/goal` block is **generated** from `STATE.md` Next and the card: target, one pointer to the
standing recipe (`RESUME.md` §4 and PROCEDURES §5.5), any goal notes recorded in `STATE.md`,
and the end line. The long boilerplate lives once in the recipe. This changes PROCEDURES §5.3
(six parts today) and the Stop hook's checks in agent-brain, so it lands only once decided. The
hook's false trigger on a quoted end line is already fixed (agent-brain e848d7d).

### 9.2 Scripts

- **`scripts/checkpoint-close.sh <cp>`**: writes the index status, Current, the done-log skeleton,
  counts and headings, and the image-budget entry from measured bytes. Fixes from review of the
  draft: refuse a duplicate budget entry, no early-budget bypass flag, Next taken from an
  explicit argument (never from file order, which would have overwritten a commanded Next),
  writes to a temporary file then renames, and its own test green before first use.
- **`scripts/drift-check.sh`**: one line per sync edge (OK, DRIFT, UNCHECKED), a non-zero exit on
  DRIFT, section-aware parsing (the draft took the first matching number and so reported
  retracted counts).
- **`scripts/card-verify.sh <cp>`**: cards carry a machine-readable Verify block (commands and the
  expected last line), so one script replaces the per-card scripts written by hand.
- **Graduation rule**: a scratch script used in two checkpoints moves into `scripts/` (project)
  or agent-brain `scripts/` (agents); scratch is throwaway by design.

**Creative option: `STATE.md` as a rendered view.** Counts, Current, Next and status flips are
generated from the index and the done log; people and agents write only prose and decisions.
*Failure mode:* a renderer bug corrupts the one file every session resumes from. *Guard:* the
renderer writes only between generated-section markers, and `drift-check.sh` re-derives and
compares before every commit.

## 10. Versioning

Keep the numbers: renumbering touches hundreds of references for no gain, and the X.Y.1
hardening pattern (`mission.md:61`) already says what a number promises. Give each release a
one-line goal: v0.4.0 verified core · v0.4.1 gate truth, baselines and freeze-safety · v0.5.0 Zeus
speed core · v0.5.1 freeze and speed · v0.6.0 self-host · v0.6.x harden and breadth (wave 2) ·
v0.7.0 as-deployed verification · then the mastery gate, Tier -1 and the owned toolchain.

**Creative option: readiness-gated tags.** A release's exit criteria are a script; the tag is
cut when the script passes, not when a list of cards is ticked. *Failure mode:* a release ships
with thin criteria. *Guard:* the criteria are the RSI scoreboard rows, reviewed in each
release's grill-me.

## 11. Yardsticks (counts and bands the code can express)

The timing code cannot express "≥ 1.00×": a comparison passes when the ratio is at least
1 minus the measured noise, with noise up to 5% (`internal/timing/timing.go:6`, `:21`, `:68-72`).
Every yardstick here is a count or a band.

| Aspect | Yardstick |
|:-|:-|
| Speed | Seconds per checkpoint (verify total, E2E, dogfood, L5), each change reported as seconds or "within the A/A band (≤ 5%)"; re-verify of an unchanged slice under 60 s (v0.6.0 entry, `roadmap.md:46`) |
| Gates L0 to L5 | Rules with negative fixtures (count); Mandatory MISRA rules without an enforcing owner = 0 (8.39); deviations = 0 (E8) |
| Lanes | Lanes live (count); defects caught by only one lane (count, from the findings log; new data to collect) |
| Zeus | L5 wall time against `l5-baseline.json` beyond the A/A band; functions proved per stage (count) |
| Containers and library | E2 blocks passing every Tier 0 gate (count); L5 seconds per slice (cost ledger) |
| Sandbox | Orphans = 0; image bytes against the cap (E9) |
| Handholding | Attempts and retries per benchmark task (count, with the model recorded; pass rates are not deterministic, A4); TartarusBench v0 detections (14.5) |
| Port | Go lines left and C++ lines left (counts) |

E5, cards 13.8 and 13.12, and the first Tier -1 admission rule (`roadmap.md:217`) say "≥ 1.00×";
the gate enforces "within the A/A band". Rev 8.3 aligns the words with the code.

## 12. Backups and sync edges

**Backups.** agent-brain (AGENTS.md, skills, scripts, templates, private archives) is on GitHub;
project repos are on GitHub with the milestone branch backup-pushed daily; `backup-sync.sh`
mirrors machine state and `~/Work/.research` daily. Scratch is throwaway, which is why scripts
graduate. Images, caches and build trees are rebuilt, not backed up.

**Sync edges** (one owner and one drift check each):

| Edge | Owner today | Check today | Proposal |
|:-|:-|:-|:-|
| index ↔ cards ↔ `STATE.md` counts and Next | hand | none | `checkpoint-close.sh` + `drift-check.sh` |
| index headings ↔ row counts | hand | none | same; the M7 heading said 29 for 36 rows (fixed with this revision) |
| index narrative ↔ dependency cells | hand | none | `drift-check.sh` (9.9 is in the narrative, not in 9.12's cell) |
| `roadmap.md` brackets ↔ decision logs | hand | none | `drift-check.sh` (the roadmap still freezes the L5 baseline "at m2"; A3 reordered moved it to m4) |
| card wording ↔ timing code | hand | none | Rev 8.3 wording |
| image budget ↔ measured image | hand | `make image-report` | `checkpoint-close.sh` writes measured bytes |
| SKILL.md ↔ CLI help; rule docs ↔ rule registry | hand | none | generate one from the other |
| `docs/manifest.md` ↔ contract fields | hand | none | `drift-check.sh` |
| foreign-deps ledger ↔ Dockerfile | generator | test | keep |
| slice ↔ standalone `tartarus-*` repo | PROCEDURES §2 by hand | none | `drift-check.sh` compares content hashes |
| agent-brain ↔ `~/.agents` links | `bootstrap.sh` | `bootstrap.sh --check` | keep |
| subagent backend per harness | `subagent-use.sh` | none | preflight line |
| review page ↔ published copy | `artifact-status.sh` | preflight | keep |
| three memory stores | judgment | none | pointers only (rule exists) |

**Creative option: one source, many renderings.** Each fact that lives in two places gets one
owner file; every copy carries the owner's content hash in a header comment, so the drift
check is one hash comparison per copy and a stale copy names the command that regenerates it.
*Failure mode:* hand edits to a generated copy. *Guard:* the check fails on any copy whose body
no longer matches its recorded hash.

## 13. The v0.4.0 review page: cleanup plan

Lands in the plan-revision goal after the grill-me (Andrew, 2026-12-12), through Claude Code
only (agent-brain PROCEDURES §1):

- Moved cards get an index status the page counts like superseded rows. Today the page counts
  superseded rows as open, so M13 (6 superseded) can never show as closed; the parser excludes
  both statuses.
- The progress line and lede move from "Rev 8.2" to Rev 8.3; the narrative stays version-level.
- The decided plan of attack becomes a linked document or a tab (the page's own add-a-tab steps
  and index check).
- Mission, plan and roadmap tabs follow their sources automatically once Rev 8.3 edits them
  (E3's domain list, the retired "stay the course" text at `roadmap.md:32`).
- The v0.4.1 page starts with its own plan pack (one page per version).

## 14. Decisions for Andrew, in order

The grill-me asks these one at a time (the question pack lives outside the repo):

1. What the v0.5.1 freeze locks (additive after it, or closed).
2. Rest of v0.4.0: move WASM, the user-mode lanes, HPC and GPU (18 cards) to wave 2, or keep
   every domain (section 3.6), or keep all as planned.
3. Windows, embedded and OS: in v0.4.0 after the speed cards, in v0.5.1 after the Zeus core, or
   the C side now and the executed lanes later.
4. Where the speed cards go (before CP 7.20, or v0.4.1 m0).
5. Per-program assert form (measured selection, or the halting form everywhere).
6. Small trims (8.42, 8.43, 13.23's staticcheck).
7. M8's encoding (C++ now, or the creative split of facts and rules).
8. v0.4.1 lanes (move the executed lanes to wave 2, keep freeze-safety).
9. v0.4.1 agent tools (keep the handholding part).
10. Zeus stage order (speed core first).
11. Which speculative Zeus features leave v0.5.0.
12. Cppcheck's ledger target.
13. Port capabilities into Part E.
14. Regex.
15. Report shape and generated `/goal` blocks.
16. When the checkpoint scripts land.
17. Sync edges: generate copies or check them.
18. Versioning.
19. Review-page cleanup.

## 15. What changed since rev 1

- **Withdrawn**: deferral of 14.5 (v0.4.1 A5 needs TartarusBench v0); deferral of 10.7, 11.3,
  11.4 and 8.41 (design gates and a fix producer); deferral of 9.9, 9.15, 9.17 to 9.20 (bug-class
  closure); "microkernel proof of concept: reverses none" (it is the v0.6.0 mission); "lever 1
  makes all slices faster" (it costs some, section 7.2).
- **Corrected**: M7 has 8 cards left, not 9; the Cppcheck row names its ledger target
  (`foreign-deps.json:185-191`, v0.5.0) and E11; `t_hot_assert` removal names its v0.5.0 exit;
  the agent tools are v0.4.1 m6, not m4, and SHARC gen 1 with our own assembler and linker is in
  v0.4.1 m3 (rev 1's "corrections" there were wrong); E3 has seven builds including Windows;
  speed figures re-measured after CP 7.19a.
- **Added**: the "no domain made impossible" constraint and the freeze question; freeze-safety
  and its named tension with the breadth ruling (decision 3);
  the gate-versus-encoding split; the port of `tartarus-lint`'s C++ and M8's build-once risk;
  the import-graph port order; the regex count; per-program assert forms; guards on every speed
  card; yardsticks as counts and bands; the three-part report and generated `/goal` blocks; new
  sync edges; the review-page cleanup; failure modes and guards on every creative option.
- **Rejected creative options** (they failed review): mutation score over equivalence classes,
  lane aliasing by fact tuple, a lane that emits its own goldens, proving the container template
  once with symbolic geometry, re-proving only harnesses whose reached sites changed, gates as data
  rows replayed only at v0.6.0, and the cached-Foundry store as proposed.

## 16. Decided as Rev 8.3 (Andrew, 2026-12-12)

Each row: the decision in one line, and where the plan revision put it. The full rows, with conditions and Andrew's reasons, are in `STATE.md`, "Rev 8.3 decisions".

| # | Decision | Applied in |
|:-|:-|:-|
| Q1 | Two-stage, additive freeze in v0.5.1; a strict no-break promise starts when Tartarus accepts users (named Andrew, 2026-12-16: the Ambrosia Stage 3 seed lock; Rev 9) | `roadmap.md` v0.5.1; `v0.5.1/draft.md` |
| Q2 | Move the 18 breadth cards (12.1–12.3, 12.5–12.7, 12.23–12.32, 13.1, 13.5) to wave 2; E3 and Foundry narrowed (mission change) | `checkpoints/index.md` (status `moved`), the cards, `mission.md`, `plan.md` E3, `v0.6.1/draft.md`; 12.22 and 13.22 re-cut |
| Q3 | Windows, embedded and OS stay in v0.4.0 after the speed cards; 12.8 gains an msvcrt conformance check | `STATE.md` carry-forward (12.8) |
| Q4 | Speed cards before CP 7.20: S.3, S.1 with S.2, S.4, S.4b | CP 7.19b, 7.19d–7.19g |
| Q5 | Assert form per L5 program by measurement; form in the proof key; failures re-run halting | CP 7.19g |
| Q6 | 8.42, 8.43 past v0.6.0 in C; 13.23 re-cut to `lint-go` | index, cards, `v0.6.1/draft.md`, carry-forward |
| Q7 | M8 in C++ on libclang now, specs and fixtures encoding-independent | carry-forward (M8); `v0.6.0/draft.md` |
| Q8 | v0.4.1: one executed lane per uncaught bug class; C3x kept, the other lanes to wave 2 | `v0.4.1/draft.md` and its decision log; `roadmap.md` lane waves |
| Q9 | v0.4.1 m6 keeps the handholding tools; the rest past v0.6.0 in C | `v0.4.1/draft.md`; `v0.6.1/draft.md` |
| Q10 | Zeus speed core first in v0.5.0 | `v0.5.0/draft.md`; `roadmap.md` |
| Q11 | Speculative Zeus features leave v0.5.0, annotation slots kept | `v0.5.0/draft.md`, `v0.5.1/draft.md`, `v0.6.1/draft.md` |
| Q12 | Cppcheck's ledger row to v0.6.0 | `docs/foreign-deps.json` (and the generated `.md`) |
| Q13 | Port capabilities into Part E; new E2E tests as transcripts | `v0.4.1/draft.md`; CP 7.19c |
| Q14 | Regex: one Tier 0 automaton core, build-time scanner generator first | `v0.4.1/draft.md` Part E |
| Q14+ | Whole plan re-checked against the Ambrosia notes 05 and 06: no decision reopens | `STATE.md`, "Rev 8.3 applied" |
| Q15 | Three-part reports with script-printed figures and a generated `/goal` block | CP 7.19l (with the agent-brain edit) |
| Q16 | Checkpoint scripts before CP 7.20 | CP 7.19h, 7.19j, 7.19k |
| Q17 | Sync edges: generate first, then check; the four drifts fixed | CP 7.19i, 7.19j; drift fixes in index, `M9.md`, `roadmap.md`, `plan.md` E5 |
| Q18 | Keep the version numbers; one-line goal per release | `roadmap.md` |
| Q19 | Review page cleaned in the plan-revision goal | the private review page |
| Q20 | Trust chain: reproducible and hermetic (v0.4.1); diverse double-compiling (v0.6.0); room for proof certificates (v0.5.0) | `v0.4.1/draft.md`, `v0.6.0/draft.md`, `v0.5.0/draft.md` |

