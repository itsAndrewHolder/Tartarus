# v0.4.1 item details: reasons, acceptance checks and rulings

> This file was `draft.md` until 2026-12-19, and its sections keep their titles. The plan is [`draft.md`](draft.md): it alone says which milestone an item is in. Milestone numbers below are the old ones (the map is in `draft.md`, "Old milestone numbers"); where the two files differ, `draft.md` wins. This text goes into the cards at the plan pack, and then the file retires.

## Decided at the grill-me (2026-12-10)

The grill-me was held 2026-12-10, so this draft is scope-decided; the plan pack is written at the M14 close. Log: `docs/v0.4.1/grill_me_questions_decisions.md`.

- *[Amended by Rev 8.3 Q8, Q9: the lanes and agent tools named in "Rev 8.3 changes" moved out.]* **A1:** scope is everything. Every Must, Should and Could row of the triage and every CP 6.5 to 7.13 item lands in v0.4.1.
- *[Amended by Rev 8.3 Q8, Q9: m2 keeps only freeze-safety, m3 only the C3x, m6 only the handholding tools, m8 goes; see "Rev 8.3 changes".]* **A3 (reordered 2026-12-10), B12:** ten milestones, `0.4.1-m0` to `0.4.1-m9`: m0 gate truth, with the two 32-bit-byte compiler spikes; m1 runtime split and export truth; m2 lanes (lane tiers, the port-kit startup rule, B1's header change, the byte-width lint rule and audit, `L2-x86-bare32`, the `t_f64` binary32 arm and `I16P16` row, `L3-avr`, the C2000 spike and the `cl2000` compile lane); m3 the DSP lanes on our own simulator (the C3x, SHARC gen 1, the executed C28x); m4 measurement and baselines (per-harness unwind first, then the frozen L5 baseline); m5 proof cost (budgets, vacuity gate, the multiply lemma); m6 agent tools; m7 tier caps, prose budget, translation-limit rules, the constant-time gate and the remaining polish; m8 the capability-hardware lane (CHERIoT first, B12 amended); m9 release. The log's "A3 (reordered)" row is the authority and gives the reasons; it supersedes "A3 (final)".
- **A4:** the baseline model is DeepSeek v4.1 Flash as served by OpenCode Go, recorded with every result. No freeze; a forced change is a re-baseline with a recorded reason.
- **A5:** report TartarusBench v1 (12 detection tasks) and the write-loop benchmark (about 8 slice-authoring tasks); the write-loop number is the handholding row.
- **A6:** no measurement fails a build here. Size attribution and the other new rows report only until the v0.6.1 scoreboard.
- **A8:** 8(g) is locked. Axiom 3's ladder text and 8(f) are locked as direction; their gates stay held until after the Go retirement. **Changed (Andrew, 2026-12-16, Go until Ambrosia Q2):** the hold is lifted; each gate lands in Go once its real prerequisite exists.
- **A9:** three runtime slices, `t_rtmath`, `t_wire` and `t_bits`, one function per translation unit.
- **A10:** budgets are 3, plus 1 per source file beyond the first, capped at 8; the spent count lives in the lock.
- **A11:** one pair-against-native harness with two backends covers what the lemma cannot; the residue is a named declared-gap row.
- **A12:** proof budgets: floor 10 s, k = 2, re-tuned once from the frozen L5 baseline.
- **A13:** the vacuity gate: an unreachable site reports `not_checked`, never `pass`.
  - *What CP 9.13m did:* `askReach` (`internal/gates/reachproof.go`) builds a program that passed a second time with `--cover location` and asks for one input that ends it and one that enters each exported function. The same question, asked for the place of each assertion, is this gate; the store, the audit and the memory of a question without an answer (`docs/gate-keys.md`) are there.
  - *What is left:* (1) every `t_assert` and every hot assertion, in each harness that names it: "entered" does not say that an input gets past the first refusal. (2) The answer: a harness that calls a function and compares nothing passes as long as something in the slice can fail; mutation of the function's result (CP 10.12, 10.13) shows it, this gate cannot. (3) A harness that calls a function only with arguments that it refuses still counts as reaching it; the place after the last refusal answers that. (4) The slices of the other tiers, which report a function outside every proof and do not fail.
  - *A stored verdict of `L4-tsan`:* since CP 9.13m no run of a program with threads is stored, but the gate cache still repeats the verdict of the whole gate while nothing in its key changes. Way out: leave `L4-tsan` out of the gate cache too, about half a second for each concurrent slice at each check; recommended, since it only makes a gate stricter.
- **A14:** caps of 60 logical lines, complexity 10 and nesting 3 in m5, measured before and after; the nesting cap is a new lint rule. *[Moved before the m4 baseline by A18, Andrew 2026-12-19.]*
- **A15:** the Horkos behavioural spec is written privately, off the critical path.
- **A16:** abstracts are structured comments in the slice header; one core is the dry run.
- **A17:** the nightly gains a per-fixture pass and flake history; a manual release checklist of about 20 items starts here.
- Parts B and C: see the next new section and the log.

## Rev 9 changes (Andrew, 2026-12-16; path to Ambrosia)

Decisions: `docs/research/path-to-ambrosia_decisions.md`. The goal is unchanged: every bug class is caught before the stress test.
- **Added, each with a budget in the plan pack:**
  - the semantics document, as its own milestone and the root of Kampe, scoped to Tier 0's integer, pointer and object rules;
  - the idiom catalogue, generators and lane primitives;
  - the Kampe-tax test;
  - the unverified-path rule;
  - survival documents;
  - an archived open-weights scoreboard row;
  - the self-hosting scoreboard row (Go until Ambrosia Q5).
- **Slip order if over capacity** (to v0.5.0's first milestone, rows kept): the open-weights row, the survival documents, the generators. A catcher, Kampe, the semantics document, the catalogue and the lane primitives never slip.
- **The regex gate:** the comparison of the generated tables against Go's `regexp` is an external oracle, outside the generator's own suite, and runs until Ascension, not "until v0.6.0 deletes Go". This replaces that wording in the Q14 row below.
- **Kept in v0.6.x, each with a covering catcher recorded in CP 8.21g's table:** `L4-eval-order-diff` (it needs the owned front end's IR; CP 8.32 covers the class) [**Moved to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P12)** as a C89 interpreter, once P1 brought front end stage 1 here], SHARC gen 1 (it needs our own assembler) [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3)** with its own assembler and linker], `L3-kernel-y2038` (the hostile OS seam's past-2038 clock covers the class), and `L5-weak-mm` (the litmus lane covers the class).

## Rev 8.3 changes (Andrew, 2026-12-12; grill-me on the plan of attack)

Decision rows Q1–Q20 in `docs/v0.4.0/STATE.md` ("Rev 8.3 decisions"); plan `docs/v0.4.0/research/plan-of-attack-2026-12-12.md` §4. Where this section and an older line below differ, this section wins; the superseded rows in `grill_me_questions_decisions.md` carry a Rev 8.3 marker.

- **Shape (Q8, Q9; amends A1 and A3 (reordered)).** m0 gate truth, with the C3x compiler spike (old GCC with the `c4x` back end; the `g21k` spike moved); m1 runtime split and export truth; m2 freeze-safety only: lane tiers (B5), the port-kit startup rule (B6, B8), B1's minimum-width types, the byte-width lint rule and core-slice audit (B2 amended), the `I16P16` data-model row as an audit target, the `t_f64` binary32 arm; m3 the C3x lane only, executed before the freeze on our own simulator, built as an ordinary Tier 0 slice with its own tests and full tier (B9 kept for the C3x); m4 measurement and baselines (per-harness unwind first, then the frozen L5 baseline); m5 proof cost; m6 the handholding part of the agent tools only (next-action errors, the `gen container` name check, the amend guards); m7 tier caps, prose budget, translation limits, the constant-time gate (B15's gate stays) and polish; m8 gone (CHERIoT moved); m9 release. The bench-verdict tool (C6) stays. The plan pack may renumber the milestones.
- *[**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3):** every lane in this row; CHERIoT returned on 2026-12-16.]* **Moved to wave 2 (v0.6.x), as lane-table rows (Q8):** `L2-x86-bare32` (B4), the executed `L3-avr` (B3), the C2000 spike and `cl2000` (B2a), the executed C28x (B2b), the `g21k` spike and SHARC gen 1 with our own assembler and linker (B9 SHARC), CHERIoT (B12; *returned to v0.4.1 on 2026-12-16, see "CHERI lanes" below*). Rows: `docs/v0.6.1/draft.md`, "Moved past v0.6.0 by Rev 8.3". Why: speed and build-once; the C3x stays because moving every lane would leave the 32-bit-char runtime class (`unsigned char` promoting to `unsigned int`, byte wraps, `sizeof` arithmetic) without execution evidence before the freeze. A bug-class-to-lane table is reviewed at each release.
- **Moved past v0.6.0, written in C (Q9):** `tartarus new`, the L1 preview before the lock, `relock`, `mutate`, `--type-header` (rows in `docs/v0.6.1/draft.md`).
- **Part E gains the port capabilities (Q13):** a process plane (spawn, timeout, kill, output capture), a JSON writer whose output is canonical and deterministic so reports hash and reproduce, and a Tier 0 test harness (about 3–5 cards); they freeze in v0.5.1 with the library. **Kept (Andrew, 2026-12-16, Go until Ambrosia Q6):** with no host port, all four (with the regex core) stay here, re-justified as the Ambrosia seed path testing and driving itself in C89, with no Go inside the bootstrap.
- **Regex (Q14):** one Tier 0 automaton core, build-time first: it feeds a hermetic, deterministic build-time scanner generator (ROM-able `static const` tables, one verified table walker, a per-pattern state cap with a hand-scanner fallback); every generated table is differential-tested against Go's `regexp` (RE2 semantics), an external oracle outside the generator's own suite that runs until Ascension (Rev 9, Andrew, 2026-12-16). It serves the seed path, the owned front end's lexer (the flex replacement) and later Ambrosia. A runtime matcher over the same core (`tplibc` `regex.h`, OlympOS tools) comes later, additively. About 2–3 cards. Fact behind it: every one of the 155 non-test `regexp` compile sites in the Go host (213 with tests, in 49 non-test files) uses a pattern known at build time; the only non-literal ones are the repo's own JSON Schema `pattern` values, a temp-dir prefix and a package constant.
- **Reproducible and hermetic generation (Q20a, about 1 card):** CP 4.13's reproducibility checks extend to every `tartarus gen` generator (including the Q14 scanner generator: run twice and compare, no network, fixed clock) and to the host binary.
- **Speed cards (Q4):** all of S.1–S.4b land in v0.4.0 (7.19b–7.19g), so none is left here; the checkpoint scripts land in v0.4.0 too (7.19h–7.19l, Q16).

## CHERI lanes (Andrew, 2026-12-16; supersedes Rev 8.3 Q8 for CHERI and B12's "CHERIoT first, CHERI-RISC-V fallback")

- Two full-tier capability-hardware lanes land in v0.4.1, before the v0.5.0 Windows C runtime pilot, which wave 2 would reach too late: **CHERIoT 1.0** (32-bit address, 64-bit capability; ISA frozen since the November 2025 1.0 release) and **Morello** (64-bit address, 128-bit capability; fixed by its 2022 silicon; CheriBSD on the CHERI QEMU fork). Frozen specifications were the selection rule; the RISC-V CHERI standard stays out until it is ratified.
- Both run freestanding first, as the UB oracle beside the Windows guests (the behaviour oracle): out-of-bounds pointers, provenance laundered through integers, tags lost by byte copies, pointer-width assumptions, at two pointer shapes. OS-touching exports on CHERI need a CHERI OS backend and are not in this scope.
- Accepted costs (Andrew: "The Go debt is accepted."): the lane runner written in Go and ported once, at Ascension (Rev 9, Andrew, 2026-12-16); two LLVM forks and the QEMU fork carried in the image. Milestone placement, image budget and simulator speed are settled in the v0.4.1 plan pack. Research (private): `~/Work/.research/arch-lanes/10-cheri-target-for-msvcrt-pilot-2026-12-16.md`.

## Every bug class caught: the contortion scope (Andrew, 2026-12-16)

- **The rule.** "I want all remaining bug classes caught by gates and lanes in 0.4.1." The purpose: "stress test and contort Tier 0 C89 in as many ways as possible to maintain the dream of portable assembler that will dovetail into our greater ambitions with Ambrosia and OlympOS." Everything the v0.5.0 Windows C runtime pilot needs is ready before the pilot; v0.6.0 takes no new capability ("0.6.0 is for the lessons learned after the msvcrt.dll stress test and the retirement of Golang"). This supersedes the speed-driven part of Rev 8.3 Q8. The plan sprawl is accepted as the cost of charting the unknown.
- **How scope is settled.** CP 8.21g (v0.4.0 M8) builds the bug-class-to-lane table (`docs/bug-classes.json`) and `scripts/plan-coherence.sh`, and gives Andrew a decision pack: for each class without a v0.4.1 catcher, the cheapest catcher and its cost. Every item below is in v0.4.1 scope; its milestone, cost and exact shape come from that pack and the v0.4.1 plan pack. A class that cannot be caught in v0.4.1 stays failing until Andrew rules an exception.
- **Kampe, the hostile abstract machine** (named by Andrew, 2026-12-16, after the jailer of Tartarus). Runs Tier 0 C89 on every legal C89 machine shape: ones' complement and sign-magnitude, padding bits and trap representations, NULL not all-bits-zero, `CHAR_BIT` 9 and 16, minimum integer ranges, word-addressed `char` pointers, middle-endian types, every unspecified evaluation order, pointer comparison only within an object. It catches the classes no hardware exhibits; it does not replace lanes ("real lanes over proxies", 2026-12-15). Probe in CP 8.21g (an executable C semantics tool on two or three slices, plus a CBMC configuration sweep); a full-tier lane in v0.4.1 over the slices the Windows runtime stands on; if the probe shows the tools cannot cover the knobs, the compiled transform is built in v0.4.1 too (Go debt for Andrew to accept). In the pilot, the failure register records its catches and misses. Research (private): `~/Work/.research/ambrosia-olympos/18-hostile-abstract-machine-2026-12-16.md`.
- **Contortion gates on what we already have** (cheap): the DOS memory-model matrix on Open Watcom (tiny, small, medium, compact, large, huge: function pointers wider or narrower than data pointers, objects over 64 KiB, 16-bit `size_t` beside 32-bit pointers); a hostile OS seam (a fault-injecting variant of the generated bindings: every call fails once, EINTR, short reads and writes, ENOSPC, EAGAIN, a clock that goes backwards or past 2038 on 32-bit time lanes); poison-fill differential execution (stack and uninitialised storage filled 0x00, 0xFF, 0xAA and seeded random on every lane, outputs equal: uninitialised reads where MemorySanitizer cannot run); a reproducibility contortion (verify under other locales, time zones, path depths, directory orders, CPU counts and host CPUs; verdicts bit-identical). Research (private): `~/Work/.research/ambrosia-olympos/17-tier0-contortions-2026-12-16.md`.
- **Memory ordering.** A memory-model lane on herdtools7 litmus tests (x86-TSO, ARMv8, RISC-V RVWMO and POWER, which is not multi-copy-atomic) for the concurrency primitives; QEMU cannot show weak ordering. This also supplies the weak-ordering `SyncBackend` registry work.
- **Lanes for the remaining axes** [**Decided (Andrew, 2026-12-17, CP 8.21g):** ppc64 big-endian and ARMv5 bare lanes (P5), macOS as a target with the Darling oracle (P4, P4b), the five Q8 lanes returned (P3); see "CP 8.21g rulings"] (candidates; 8.21g picks the cheapest that covers each class): ppc64 big-endian (function descriptors, IBM double-double `long double`, POWER ordering; it resolves wave 3's "ppc64 BE or MIPS64" slot); ARMv5 bare (misaligned loads that return wrong data instead of trapping); macOS (signed `char` on Apple arm64, Apple's variadic convention, Mach-O symbol names, no raw system calls, case-insensitive file system; routes: a GitHub macOS runner, an owned Mac, or compile-only, since macOS cannot run in our image); and the wave-2 lanes Rev 8.3 Q8 moved (`L2-x86-bare32`, executed `L3-avr`, the C2000 spike and `cl2000`, the executed C28x, the `g21k` spike and SHARC gen 1), each returning wherever it is the only catcher of a class. Research (private): `~/Work/.research/arch-lanes/12-power-cell-mips-n64-thought-experiment-2026-12-16.md`.
- **Library and proof items from the same research.** Total numeric primitives in the first tplibc-core work or Part E: checked division and remainder, total shifts, and a checked float-to-integer conversion (today no mechanism covers that class). m5 proof cost gains a counterexample-first small-domain enumeration rung before CBMC. Research (private): `~/Work/.research/libc-future/02-academic-libcs-zero-ub-2026-12-16.md`, `~/Work/.research/ambrosia-olympos/16-plan-postulate-backward-forward-2026-12-16.md`.
- **Earlier rulings this scope may reopen** [**Decided (Andrew, 2026-12-17, CP 8.21g P6a, P6b):** B10 and B11 reopened; B13's 6-character gap is caught by Kampe; the 31/509/15 limits stand] (only by Andrew, through the 8.21g pack): B10 (ASCII promised), B11 (no small-compiler lane), B13 (C89 limits 31/509/15).

## Arch facts: startup and memory map (Andrew, 2026-12-17, assembly rulings A3, A4)

Placed before the first bare lane (bare32, AVR, C28x, C3x, CHERIoT), which moves back by this card (about 1.5 to 2 checkpoints with A4). Ruling: `docs/v0.4.0/STATE.md`, "Assembly path rulings".
- **Startup generator (A3).** Per-lane startup tables in `arch/` (vector layout, reset sequence, stack set-up, trap-enable entry) and one generator in `internal/`. LEON3's hand-written `arch/leon3/crt0.S` (156 lines) is regenerated and checked equal to today's behaviour, so hand-written product assembly goes to 0 (`docs/asm-budget.json` lowers the hand-written count and takes a signed raise of the generated count). Each lane gets a generated startup self-test; B8's trap order is a generator invariant.
- **Memory maps (A4).** Every lane's whole memory map (devices, RAM/ROM regions, stack and trap-stack sizes) in the table, linker scripts generated whole (LEON3's addresses leave `leon3.ld`; `internal/devmap` emits GNU ld as well). CP 9.10's `T-L1-STACK-CALLGRAPH` bound checks against each lane's stack size from the table; LEON3 gets a guard region below the stack.
- **Why (Ambrosia).** One machine description as data: the own compiler, Horkos, OlympOS boot and Ambrosia's memory spaces (P6a) read the same tables, the Stage 3 trust root is generators plus tables, and a new lane costs table rows.

## Memory resource pairs

Moved to v0.4.0, CP 9.16 (Andrew, 2026-12-22, CP 9.13d ruling 3): all pairs, with one check. The two limits of CP 8.21a's lint are lifted there.

## CP 8.21g rulings (Andrew, 2026-12-17)

The bug-class table is `docs/bug-classes.json`, generated as `docs/bug-classes.md` and checked by `scripts/plan-coherence.sh`; every class has a catcher in or before v0.4.1 or a ruled exception. Pack: `docs/research/cp8.21g-plan-coherence.md`. Rulings: `docs/research/cp8.21g-plan-coherence_decisions.md`. The v0.4.1 plan pack places each item below in a milestone; the slip order above does not apply to catchers.
- **Kampe (P1, P2a, P2b, P4b, P6a).**
  - It is built as a Tier 0 C89 slice on the owned front end. Front end stage 1 moves here from v0.5.0 milestone 2, after the semantics document. The Kampe-tax test (S7) is the card's first step.
  - Static representation rules land in the same scope: no reads of an object's bytes outside a plain copy, and no bitwise operations on possibly negative signed values.
  - Machine profiles: byte widths 8, 9, 16, 24, 32 and 36. Pairwise coverage (21 profiles) runs every full run, three-way coverage (72) at each milestone close, and a growing set of commit-seeded random profiles is added each run (a profile that ever fails is kept).
  - An OS side runs macOS-like, Windows-like and DOS-like personalities: 12 profiles every run, 40 at close.
  - A character-set trait catches EBCDIC; this reopens B10, so Tier 0 becomes character-set neutral.
  - A renaming trait proves a generated 6-character map links (B13's gap).
- **The evaluation-order interpreter (P12, ruled after the close).** `L4-eval-order-diff` is built as a C89 interpreter in Tier 0 C89 on the owned front end, as the runnable form of the semantics document. It starts after front end stage 1 and takes about 6–8 checkpoints.
  - It takes Kampe's machine settings as parameters.
  - It records what each operand reads and writes, and flags any conflict between operands whose order C89 leaves open, naming the expression, in one run. It also flags a scalar modified twice, or modified and read, between sequence points.
  - Budget like Kampe: changed slices on every run, every slice at milestone close.
  - Where the interpreter, Kampe or Horkos disagree, one of them has a bug. Its further UB checks, and its later role as the owned compiler's reference, are scoped at the plan pack.
- **The five lanes Rev 8.3 Q8 moved return (P3):** `L2-x86-bare32`; the executed `L3-avr`; the C2000 spike and `cl2000`; the executed C28x; the `g21k` spike and SHARC gen 1, with our own assembler and linker.
- **New lanes and gates (P5, P6b):**
  - a ppc64 big-endian lane;
  - an ARMv5 bare lane, whose card opens with an emulator fidelity probe for the pre-ARMv6 misaligned-load rotate;
  - a Tier 0 rule: no `long double`;
  - a TinyCC diff-exec lane (reopens B11);
  - a mixed-compiler link gate.
- **macOS as a target (P4, P4b, G1):**
  - a Darling probe card;
  - a `t_os` macOS backend on libSystem;
  - a Mach-O assembly runtime for x86_64 and arm64;
  - the Darling oracle lane;
  - static Mach-O checks;
  - an off-by-default `tartarus remote macos --ssh`.

  It is forge-agnostic: no GitHub-only runner.
- **Images (I1):** `tartarus:dev` (base, 4.5 GB cap) plus `tartarus:dev-ext` built `FROM` it, holding CHERI, Darling and the other large lanes; each lane names its image.
- **Harness (P7, P8, P10):**
  - the per-run layer-skip catcher (mode-aware audit sampling, the L-049 skip removed) in the first milestone;
  - short-routine timing verdicts from instruction counts plus a static pipeline model in m4 (layout spread and quiet mode are v0.4.0 CP 8.21k);
  - the unverified-path rule's gap ledger: owner, release, containment claim, and stale rows fail.

## Firmware start, macOS and the BSDs (Andrew, 2026-12-23)

**Ruled.** Portability of the code justifies a place in v0.4.1. A UEFI start is necessary, because running on bare metal needs it. The atomics and `t_ctx` join the macOS plan. OpenBSD, FreeBSD and NetBSD get lanes. A legacy BIOS start is necessary too.

**What was run (2026-12-23, scratch trials, not gates).** The tests were built from the files `tartarus export` writes, with clang 20 and each system's own headers and static C library, and run on the real kernels in QEMU.

| System | Exported cores that compile unchanged | Their test programs | A system call made by our own instruction | A stack in ordinary memory |
| :- | :- | :- | :- | :- |
| OpenBSD 8.0 | 26 of 32 | 32 of 33 pass; one was stopped, see below | **killed** | **killed** |
| FreeBSD 15.2 | 26 of 32 | 33 of 33 pass | works | works |
| NetBSD 11.1 | 26 of 32 | 33 of 33 pass | works | works |
| DragonFly 6.4.2 | 26 of 32 | 33 of 33 pass | works | works |

- **The six others** are `t_os` and the cores on top of it: `t_host`, `t_opt`, `t_page_policy`, `t_spill`, `t_threads`. Their assembly refuses to build, which is right: it holds Linux call numbers, and number 1 means "write" on Linux and "exit" on a BSD.
- **OpenBSD's test that was stopped** is `test_t_ring_tsan`. OpenBSD's installer kernel uses one processor, and the test waits in a loop without giving the processor away. 1,000 items took 2 s and 4,000 took 8 s, so 100,000 would take about 200 s. For the same reason `test_t_atomic_tsan` fails on NetBSD with one processor and passes with two. This is a fault of the tests on a machine with one processor, not of the cores or the systems.

**Two OpenBSD rules touch our design.**
1. **System calls only from the C library.** `t_os` makes its own on Linux. OpenBSD stops such a program (`pinsyscalls`). macOS has no stable call numbers either, so both need the same backend.
2. **A stack must be memory marked as stack.** `t_ctx` (CP 9.14) runs on stacks the caller supplies, and a static array is not marked. Two ways out were run and work: `mmap` with `MAP_STACK`, and `sigaltstack` set and unset on the page-aligned memory, which marks it and clears it. So `t_ctx` stays as planned and `t_os` gets a call that prepares stack memory; on Linux it does nothing.

OpenBSD also wants a landing mark (`endbr64`, `bti c`) as the first instruction of a function called through a pointer, on processors that check it. The compiler writes the mark; our generated assembly has none, so only assembly is affected, and only when it is called through a pointer. The x86 test machine does not check. What was run instead: on an emulated ARM64 processor that checks, a call through a pointer to a function without the mark is stopped (SIGILL), and with the mark, or called directly, it works. The repair is one line in each generator. **Ruled (Andrew, 2026-12-23):** x86_64 gets the marks in v0.4.0, CP 9.14 step 7, with a check of the first instruction in `L4-asm-check`; aarch64 gets them with its first files (`lane:L3-aarch64-user`; changed the same day, before that `asm:macho-variants`), whose tests run under `qemu-aarch64 -cpu max`, which enforces them. The linker's report is not proof: it believes a note in the file. A trial that traps under `qemu-<cpu>` leaves a crash record on the host whatever the core limit is, so the guest must catch the signal.

**One backend for five systems (`os:t_os-libc`).** `core/t_os` has C-library versions of nine calls already (`t_os_sys_*_libc.c`). The rest follows the same pattern:
- Every number comes from the system's headers: the clock ids, `O_TMPFILE`, `MSG_NOSIGNAL` and the signal and socket numbers are Linux values today.
- `t_thread_native_t` is an `unsigned long`; on the BSDs and macOS the thread handle is a pointer.
- Waiting on a word differs: OpenBSD has `futex` in its library, FreeBSD `_umtx_op`, NetBSD a system call without a library function, DragonFly `umtx_sleep`. POSIX mutexes and condition variables work on all of them.
- Binding a thread to a processor: OpenBSD has no such call, so it reports "not supported".

Estimate: about 2 checkpoints for the backend, which the macOS row needs in any case, and 1 to 2 for the lanes. FreeBSD and NetBSD start with a kernel and one small program of ours; OpenBSD starts from its 12 MB installer disk. DragonFly shares FreeBSD's origin, showed nothing new and has only a 505 MB live disk, so it needs no lane of its own: run it by hand at a release. The lanes need two processors, or tests that yield.

**UEFI (`lane:uefi-x64`).** Tried in QEMU with free firmware: a 28,591-byte program with no startup assembly, built by the MinGW compiler that is in the image, ran one million random atomic operations equal to the C model and a correct SHA-256. The firmware is 4.2 MB. The trial stayed inside the firmware's services. Still to do: leave them (`ExitBootServices`), own page tables, an own stack and own fault handlers, all from the arch tables, and the same tests again. Estimate: 1 to 2 checkpoints. It needs CP 12.8 (Windows convention and object format) and the startup generator. ARM64 follows in a later release. Signed start (Secure Boot) is an OlympOS question.

**Legacy BIOS (`lane:bios-x86`).** The DOS lanes start through a BIOS today, but FreeDOS does it, not our code, and `lane:L2-x86-bare32` is loaded by QEMU itself. Tried in QEMU: a 512-byte boot sector of ours loads 6,116 bytes, enters 32-bit mode and calls C; on an emulated 486 with 16 MB, one million random atomic operations equal the C model and the SHA-256 is right. The boot sector is startup code, so the startup generator writes it. Estimate: less than 1 checkpoint after `lane:L2-x86-bare32`. The 64-bit start from a BIOS belongs to OlympOS.

**What `t_ctx` needs on each new machine** is in "The rows of `t_ctx` that come with new machines" below.

**macOS (`asm:macho-variants`).** The x86_64 instructions are the Linux ones; section lines and the leading underscore differ. The arm64 rows of `t_atomic` and `t_ctx` come from the ARM64 lane in m9 ("The ARM64, RISC-V 64 and Thumb-2 lanes" below), where they are tested as Linux files under `qemu-aarch64 -cpu max` in the image. They begin with `bti c` and avoid `x18`. From memory, not checked here: macOS has no `pipe2`, `accept4` or `futex` by those names, and only a hint for binding a thread to a processor. The macOS card checks this against the SDK, and the C-library backend gets a second form for each.

**Does this ever end?** (Andrew's question, 2026-12-23: Plan 9, Haiku and others.) A system differs from the others in four things: how arguments are passed, the file format of assembly, the numbers and calls of the system, and the sizes of the C types. The first three are tables and one backend; the fourth is a generated header. Two systems nobody aimed at were tried the same day:

| System | What was tried | Result |
| :- | :- | :- |
| Haiku (headers of 2026-12-23) | Compile only, with clang | 26 of 32 cores, the same six missing as on the BSDs. It has a POSIX C library, so `os:t_os-libc` should serve it |
| Plan 9 (9front 11952) | Its own compiler and C library, run in QEMU | 19 of the 26 cores are plain C: all 19 build and 18 pass their tests |

Plan 9 needed the type header of the Windows lane (`long` has 32 bits, pointers 64) and the portable `t_u64_pair.c`. `t_f64` stops because Plan 9 turns floating-point traps on for every program. The seven other cores need the atomics in Plan 9's own assembler language. No line of a core was changed.

**A new bug class, `FLT-TRAP`** (Andrew, 2026-12-23): floating-point traps assumed off. No Plan 9 is needed to catch it: `gate:L4-fp-modes` runs the float tests once more on Linux with the traps for invalid, divide-by-zero and overflow switched on. Tried on all 41 test programs: only `test_t_f64` stops, as on Plan 9. Either the core clears the way first, or its contract says that the caller must.

**Rule: when a system gets a lane** (Andrew, 2026-12-23; it applies Rev 8.3 Q8, "one executed lane per bug class nothing else catches", to systems).
1. **A lane:** the system shows a class of bug that no other lane shows, or Andrew names it.
2. **Expected to work, no lane:** it has a POSIX C library. DragonFly, Haiku and illumos belong here. The exported tests are run by hand when someone asks.
3. **A port:** it has its own way in everything, as Plan 9. The port kit says what to supply: a type header, a row in each table and the calls of `t_os` (27 on Linux). The exported tests say when it is done.

## The ARM64, RISC-V 64 and Thumb-2 lanes (Andrew, 2026-12-23)

Rev 8.3 Q2 moved the three lanes out of v0.4.0 (CP 12.5, 12.7, 12.6), and the five lanes that returned on 2026-12-17 (P3) were others. Andrew brought them back on 2026-12-23, by the lane rule: he named them, ARM64 first and the other two because they reuse its runner. WebAssembly stays in v0.6.x. Their place in m9 is the agent's proposal, like the order of the other milestones.

None shows a bug class of its own. Unsigned `char` has the DOS lanes and `L4-unsigned-char`, weak ordering has `lane:litmus`. ARM64 is here because this release writes the first ARM64 assembly anyway, and because phones, Macs and `tglibc` need it.

The specifications are the three cards in `docs/v0.4.0/checkpoints/M12.md`. Since they were written, five things changed:

1. **Assembly is generated.** The bodies of `t_atomic` and `t_ctx` become rows of `arch/ops/atomics.json` and of CP 9.14's table, and each startup a row of the startup table (`card:arch-facts`). The two runtime functions of step 9 are part of the system-call file that `internal/osgen` writes for each processor; it knows four today.
2. **Landing marks.** On ARM64 every entry begins with `bti c`, no file uses `x18`, and the tests run under `qemu-aarch64 -cpu max`. A test that traps catches its own signal, or the host keeps a crash record.
3. **Each gate has an account** (CP 9.13h, 9.13i): it shows which programs it built and ran.
4. **The runner is new, and shared.** CP 12.19 makes `internal/gates/layer3_xarch.go` for ARMv6-M, which boots a whole machine and reads a serial port. These lanes run one program under `qemu-aarch64`, `qemu-riscv64` or `qemu-arm`: one runner, three rows.
5. **`L4-diff-exec` includes each lane when it lands,** since CP 12.22 is finished by then.

| Lane | What v0.4.0 brings already | What is left | Estimate |
| :- | :- | :- | :- |
| ARM64 (12.5), first | nothing | the runner, and the ARM64 rows | 1 to 2 checkpoints |
| RISC-V 64 (12.7) | the `t_atomic` and `t_ctx` rows, with `L3-riscv64-virt` (CP 12.20) | the startup, the runtime functions and the lane record | less than 1 |
| Thumb-2 (12.6) | the divide helpers, with `L3-armv6m` (CP 12.19) | its own rows, since ARMv6-M has no `LDREX`/`STREX`, and a runtime library for float and 64-bit arithmetic | about 1 |

The compilers and emulators are in the image. All three are full tier: they never slow the edit loop, but a close runs them.

What they do not show: the emulator runs on an x86 processor, which orders memory more strictly than these three do, so a missing barrier can pass here; `lane:litmus` is the check for that.

**Open, for the follow-up grill-me: real Linux kernels for them.** By Andrew's rule (CP 7.13 risk review, Q2) a processor family that ships our own system-call code also gets a row in `L3-kernel`. The cards' lanes are freestanding: they write and exit, and run no `t_os`. Two ways: these lanes alone now, and `t_os` with a kernel row for a processor later, at the latest before `tglibc` uses either; or both here. `t_os` with its kernel row is about 1 checkpoint more for each processor, and ARM64 matters most.

## The rows of `t_ctx` that come with new machines (CP 9.14, 2026-12-25)

The switch is written by `internal/ctxgen` from `arch/abi/conventions.json`. A row is a convention, not a processor, and the object format has a table of its own. A lane that runs freestanding slices brings its row, or `testdata/ctx_hosted` and `core/t_ctx` report `skipped (no <arch> variant)` there. What each row needs beyond a list of registers:

| Machine | What is new in the row | Card |
| :- | :- | :- |
| ARM64 | `x19` to `x30`, the low halves of `v8` to `v15`, `FPCR`; every entry begins with `bti c`; `x18` stays free. The return address lies in a register, so the first frame sets `x30`, and the emitter needs that form (SPARC has it) | `lane:L3-aarch64-user` |
| RISC-V 64 | `s0` to `s11`, `ra`, `fs0` to `fs11`, the rounding mode in `fcsr` | `lane:L3-riscv64-user` |
| RISC-V 32 without a system | the same with 4 bytes and no floating-point row | `lane:L3-riscv32-bare` |
| Thumb-2, ARMv6-M, ARMv5 | `r4` to `r11`, `lr`; `d8` to `d15` and `FPSCR` only where the lane has the unit. On ARMv8-M also the stack limit register, which plays the part of the LEON3 limit word | `lane:L3-thumb2-user`, `lane:armv5`, `lane:L3-armv8m` |
| AVR | 16-bit pointers, a stack pointer in two parts that an interrupt must not see half written | `lane:L3-avr` |
| ppc64 big-endian | `r2` and a function descriptor for the entry; the ABI wants a back chain | `lane:ppc64be` |
| C3x, C28x | a stack that grows upwards: the emitter has one direction today | `lane:c3x`, `lane:c28x` |
| x86 without SSE | the `i386` row reads and writes `MXCSR`, which a 486 does not have: the switch would stop there with an illegal instruction. A second i386 convention without that control word, chosen by the lane | `lane:L2-x86-bare32`, needed by `lane:bios-x86` (its tests run on an emulated 486) |
| UEFI | the Windows x64 row of CP 12.8 | `lane:uefi-x64` |

**What the switch does not carry, and the way out** (all [new], none has a user today):

| Limit | Way out | Cost |
| :- | :- | :- |
| A debugger's backtrace ends where a context began, because the assembly has no unwind tables | the emitter writes the `.cfi` lines from the same saved-register rows, and a test compares a backtrace through a switch with the calls that were made | less than 1 checkpoint |
| Position-independent SPARC programs: the limit word of the runtime is read by its address, so our SPARC lanes link at a fixed one | the address through the program's table (GOT), a second form of the same line in the emitter | less than 1, with the first lane that needs it |
| More than eight register windows on SPARC V8 | the count comes from the lane's facts instead of the row (`card:arch-facts`); LEON3 has eight | a line, with `card:arch-facts` |
| The nonstandard-arithmetic bit of the SPARC FSR is carried, and no test looks at it, because a machine need not have it | one test that asks the machine first (write the bit, read it back) and compares when it is there | a line in `testdata/ctx_clobber` |
| A shadow stack (x86-64 `SHSTK`, ARM64 `GCS`). Our files do not claim to support it, so the system leaves it off for the whole program | a pair of instructions in the row and a second stack from the caller | about 1, when a target asks for it |
| The proof does not run two contexts against each other: what another context writes meanwhile is not seen | the user's own proof enters the other side (`t_ctx_enter`), as `testdata/ctx_hosted` does; with Horkos (v0.5.0) a contract on shared memory | none now |

## RISC-V 32, ARMv8-M and the bug classes that were missing (Andrew, 2026-12-23)

A review of the lanes without a ruling found five classes that the register did not have, and a hole in how two others are caught. The first three need no lane of their own; the last two come with `L3-armv8m`.

| Class | The mistake | Caught by | Milestone | Estimate |
| :- | :- | :- | :- | :- |
| `MEM-OFFLINE` | An interrupt handler calls a function, or reads a constant, in flash memory that is switched off while the flash is being written | `rule:reach-offline` | m9 | about 1 checkpoint |
| `TRUST-REFETCH` | A value that the other side can change is checked, and then read again | `gate:shared-refetch` | m7 | about 1 |
| `ABI-STACKUP` | The code assumes that the stack grows towards lower addresses | `lane:c3x`, and `lane:c28x` for those who opt in | m10 | a test on each lane |
| `TRUST-PTR` | A pointer from the less trusted side is used without a check that it points into that side's memory | `lane:L3-armv8m` | m9 | with the lane |
| `TRUST-REGS` | Secrets stay in registers when control goes back to the less trusted side | `lane:L3-armv8m` | m9 | with the lane |
| `ORD-WEAK`, `ORD-NMCA` (known) | The code assumes a stricter memory order than ARM, RISC-V or POWER give | `gate:L4-weak-order`, beside `lane:litmus` | m7 | about 2 |

1. **`rule:reach-offline`.** CP 9.23 lists every function that a handler marked `@tartarus-isr` can reach. The memory map of a lane (`card:arch-facts`) says which memory can be switched off. The rule compares the two in the linked program: each function on the list, and each constant that it reads, the compiler's own jump tables and strings included, lies in memory that stays on. Failing example: a handler with a `switch` whose table the compiler put in flash.
   - `L3-riscv32-bare` shows the fault in a running program too. Tried on 2026-12-23 with stock QEMU 10.0.13 and a function and a constant in the second flash bank of the `virt` machine: once a write has begun, the constant reads as the chip's status word and the call into flash never returns. The lane keeps this as its failing example. No ESP32 is needed for the class, so `L3-xtensa` shows none of its own; what it would add is the reach to ESP32 users.
2. **`gate:shared-refetch`.** Memory that another program, processor or device can write is declared as such. In the proof, each read of it gives a new, arbitrary value. Code that copies the value once and checks the copy passes; code that reads it again fails. Tried on 2026-12-23 with CBMC on two versions of one function: the one that reads twice fails with a write past the end of an array, the other passes, and without this both pass. CBMC's own option for it (`--nondet-volatile`) stopped with an error in the same trial, so the reads go through a function of ours. No core has such memory today: the gate works on examples first, and "copy once, then check the copy" is a form of the idiom catalogue (m8).
3. **Stack direction.** On the C3x the stack grows from low to high addresses (TI's guide for the processor, SPRU031), and on the C28x too. What depends on the direction are the start of a stack (`t_ctx`, the threads), the guard zone and the stack marks of the runtimes. The startup table (`card:arch-facts`) gets the direction as a field, and one test on each of the two lanes overflows a stack on purpose and must be caught.

4. **`gate:L4-weak-order`.** The litmus lane judges small patterns, not the code of the cores, and QEMU on an x86 computer hides the fault. This gate builds the tests of each slice declared `concurrent` (nine cores today) with another `t_atomic`: every atomic word keeps its past values, and a thread may read any value that it need not know to be old. A scheduler of ours picks the thread and the value from a recorded seed, so each failure can be repeated. **Also planted (from CP 9.13j):** a load and a store of one shared word in two statements, where another thread's change between them is lost. The lint reports this only inside one expression; the scheduler of this gate can put the other thread in between, so the gate must fail on it.
   - Tried on 2026-12-23 with small programs: a message sent without order, two flags without a fence and two readers that disagree were each found within 16 runs, and the two correct versions were never blamed; 140,000 runs took 0.7 s.
   - Not shown: a load that moves behind a later store. `lane:litmus` covers that, so both stay.
   - Plain data that needs the missing order is ThreadSanitizer's part (`L4-tsan`), which saw it in the same trial. CBMC's own option (`goto-instrument --mm`) missed the message without order on `pso`, `rmo` and `power`, so `gate:L5-weak-mm` (v0.6.x) must not rest on it untested.
   - Done when each of the three patterns has a failing example, and weakening one order in `t_ring` and in `t_spinlock` makes the gate fail.
5. **`L3-armv8m`.** Cortex-M33 under `qemu-system-arm -M mps2-an505`, after `L3-armv6m` (CP 12.19), which brings the emulator and the bare ARM runner. It is full tier and costs about 2 checkpoints. Every slice runs as on ARMv6-M, now with a divide instruction. The new part is a border: a trusted program that offers functions, and a less trusted one that calls them. Three failing examples: a function that writes through a pointer into its own side's memory, one that returns with a secret left in a register, and one that reads its caller's length twice (`TRUST-REFETCH`, here in a running program).
   - Known on 2026-12-23: clang 20 clears the registers it knows about when a function marked as an entry returns, and lld writes the list of entries that the other side links against. The main files of 28 of 29 cores compile for it; `t_os` has no system-call file for it.
   - The mark for an entry is a compiler attribute, which Tier 0 does not allow, so the entries are generated assembly like the startup.
   - This waits for nothing in OlympOS. The forms it tests are what Ambrosia has to write for a kernel's border.

**`L3-riscv32-bare`.** RV32I under stock `qemu-system-riscv32 -M virt`, after `L3-riscv64-virt` (CP 12.20), whose startup it takes over as a row of the startup table. It has no multiply or divide instruction and no floating point, so the helpers of `arch/` do that work. With clang 20 the main files of 28 of 29 cores compile for it unchanged (2026-12-23); `t_os` stops because it has no system-call file for this processor. Estimate: about 1 checkpoint. It is full tier. It also stands for the newer ESP32 chips, which are 32-bit RISC-V.

## Prove the guards, simplify the rest (Andrew, 2026-12-19)

**Decided (Andrew, 2026-12-19):** the MISRA checks and the other gates are guardrails, because AI-written code cannot be trusted. They stay until Ambrosia can do their job, whether or not they find anything today. v0.4.1 proves that each guard fires and simplifies the process around the guards. v0.4.0 is still being built; where one of its remaining cards owns an item, the card is named.

1. **Guard-fire tests (m0).** The MISRA rows moved to v0.4.0, CP 13.6a to 13.6e (Andrew, 2026-12-22: v0.4.0 covers MISRA C:2025 fully); this card uses their fixture slices and takes our own rules. No test or fixture names six of Tartarus's own rules: `T-L1-FUNC-LEN`, `T-L1-COMPLEXITY`, `T-L1-PARAMS`, `T-L1-FNPTR-CONST`, `T-L1-QUARANTINE-LOC`, `T-L1-QUARANTINE-COMPLEXITY`.
   - Shape: a few slices under `testdata/`, one small bad file per rule, and a table of file, line and expected rule, so one check run proves many rules at once.
   - A test fails when a static rule has no row. The list of rules without one starts measured and only shrinks.
   - Done when every own rule with a static or compiler check has a failing example, and a rule that does not fire is fixed, not excused.
2. **Holes already found (m0).**
   - `#line` hides native findings below Tier 0: on a `c89_lp64` slice the Rule 6.3 finding vanished once `#line 4 "elsewhere.h"` stood above it (run 2026-12-19; another rule still failed the slice). Tier 0 bans `#line`. Fix: decide ownership by the real file.
   - `#pragma GCC system_header` has the same shape in rules that ask clang for system headers (21 uses in `tools/tartarus-lint/src`; shown for `T-M25-R17-12` in CP 8.24's notes; Rule 6.3 is not affected).
   - `L3-sparc64-user` is skipped on all 28 core slices, because they are freestanding, while the bug-class table counts it as the catcher of `END-BE64`. Five slices get 64-bit big-endian runs through `L3-kernel`. Running it on freestanding slices took 0.2 to 0.6 s each when measured in CP 7.13e, with no finding.
   - The register should also check that a catcher marked `exists` really ran on a core slice in the last full run.
   - The drop list for rules that do not apply to C90 (9.4, 18.8) also drops them on Tiers 1 to 3, where they apply.
   - The linter's self-test rules are compiled into the image: the CMake option defaults to on and the Dockerfile does not turn it off.
3. **Nine bug classes added to the register (2026-12-19).** Six have a catcher that exists or a v0.4.0 card: null dereference, lossy conversion, unsigned wrap, overlapping copies (8.34), secrets not wiped (9.21), weak tests (10.12, 10.13). Three had none and get one in v0.4.1 (A19, Andrew 2026-12-19) at roughly 1 to 2 checkpoints each. They land in m5 after A13's vacuity gate, so their proofs cannot pass empty, each with its failing example in the same card, and before the Windows runtime pilot. Their proofs join the frozen L5 baseline as new rows; they do not change the old ones.
   - **Work growth** (`gate:work-growth`). Each slice that takes outside data declares how its work may grow with input size; the gate counts work, not time, on hostile inputs at doubling sizes. `t_map` is the first case: its hash is fixed and public and it probes linearly, so chosen keys can all collide. Whether `t_map` is fixed by a caller-supplied seed or by a documented bound is settled in the card, before the v0.5.1 API freeze.
   - **State on failure** (`gate:state-on-failure`). A call that fails leaves the object unchanged, or in the state its header names. Tests force every failure path and CBMC compares the state before and after.
   - **Call order** (`gate:call-order`). A slice that holds state declares its init, use and close order; each forbidden order must be refused, not merely survive.
   - The last two are written so that v0.5.0's per-function contracts can take the same declarations over.
   - CP 9.13l needs the declaration of the third: `L5-cbmc` calls each exported function on its own, so a function that works only after `init` fails for its first state (`T-L5-EVERY-INPUT`), and no assertion can make that a duty of the caller. Until then such a function has to ask its own state and answer with a status. With the declared order the generated program calls `init` first.
4. **A simpler process (m0 measures, m9 compares).** New process machinery replaces old machinery. The cost of closing a card is measured at the start and the end of the release. No guard is removed or loosened to get there.
5. **The plan pack is data.** v0.4.0's pack grew by hand: `STATE.md` passed 900 KB, about 350 KB of it done log and 520 KB notes, and 172 of 203 done cards still have open "Done when" boxes. From v0.4.1 on:
   - one small structured file per card: status, dependencies, done-when items with their evidence, decisions;
   - the index, counts, current and next card, done log and review page are generated from those files, and the same input gives the same bytes;
   - a changed decision replaces the old text, and git keeps the history; no inline "changed by" markers;
   - every note has an owner card or is closed; a check fails on one that has neither.
   The file format and the generator come first, before the pack's cards are written and before m0 starts. This replaces "in the same shape as v0.4.0's" in `docs/roadmap.md`.

6. **Is the class list complete? (m0, `gate:class-sources`, Andrew 2026-12-23).** `scripts/plan-coherence.sh` proves that every class *in the register* has a catcher that exists or is planned. It cannot see a class that nobody wrote down, and two were missing that day (deadlock, blocking under a spinlock), found by reading one overview of kernel programming.
   - Outside lists: the C weaknesses of the pinned CWE copy (103 in version 5.0; 56 of them are not in `docs/cwe/cwe-ids.json`, counted 2026-12-23; many are surely caught by a MISRA rule, but nothing says so), the 122 CERT C rules (Part F's study), and the faults we found ourselves ("Found during" in v0.4.0's `STATE.md`).
   - A table maps each entry to a class of the register, or to a reason why Tier 0 cannot have it. A check fails on an entry with neither, and on a new version of a list.
   - Ids and our own words only, no text of the lists.
   - The first draft of the table exists (2026-12-24, beside CP 9.13k): 704 rows, 279 with a class, 107 with a reason, 318 with neither. Those 318 are grouped into 42 proposed classes, 12 of them about the harness itself (`~/Work/.research/class-sources/PROPOSALS.md`, private). **Andrew decides all 42 together when v0.4.1 starts** (ruled 2026-12-24), before m0 builds the check: question H1 in `grill_me_questions.md`; until then none is in the register. Faults found after that day are added to the draft first.
   - An exception with a `reopen` condition records the date and the source of its last look-up, and the check fails when that is older than the release before. Until now `scripts/plan-coherence.sh` only printed the condition. First entry: the RISC-V CHERI standard was not ratified on 2026-12-23 (release 0.9.11 of 2026-12-02 still speaks of a coming 1.0; https://github.com/riscv/riscv-cheri/releases).
   - A class found this way gets its catcher in v0.4.1. That is why the table comes in m0, and its first draft can be made earlier, beside a v0.4.0 card. It does not prove that the list is complete; it proves that nothing on the lists we know was overlooked.

7. **Addresses of different memories (m3, `rule:address-kinds`, Andrew 2026-12-23).** A kernel holds addresses that must not be used as its own pointers: physical ones (page tables), those a user program passes in, and those a device sees. The three exceptions of CP 8.21g stand, but no class named this mistake.
   - Types: one struct type with a single member for each kind, so that the compiler refuses to mix them, on every lane. The zero-cost claim is measured on the lanes that pass a struct in memory (i386, SPARC).
   - Rule: the member of such a type is read or written only in functions that the manifest declares as conversions. The integer-to-pointer rule 11.4 stays as it is.
   - A user address also needs its range checked before use. That check belongs in the conversion, so there is one place to prove.
   - Failing examples: a physical address stored through, a user pointer read without conversion, a CPU address handed to a device. Size: about one card (estimate). What a device may touch, and when, is the DMA row of "Kernel topics against the plan".

8. **What "proved for every input" leaves out (proposed for m5; from CP 9.13l's review, 2026-12-24).** The generated programs of `L5-cbmc` ask in one model: 64-bit addresses, 32-bit `int`, the constants of the analysis lane. A slice of three functions passed every gate with "3 of 3 for every input", and each was wrong elsewhere: `a * 2` of a `t_i16` overflows the 16-bit `int` of dos16, an index masked with `T_PAGING_LANE` reads past its table on x86_64, and an element of a local array was read that nothing had set.
   - **One run for each model:** the same programs with `--16` and `--ILP32` and with each lane's `include/lanes/` constants. A function whose text names no lane constant and no type that changes its width needs one run only. Cost: at most the time of the generated programs again for each model that differs (measured in `docs/v0.4.0/research/function-proofs-2026-12-24.md`); recommended, about one card.
   - **Read before it is set:** CBMC does not ask. `goto-instrument --uninitialized-check` does for local objects and is marked experimental; try it on the cores first. MSan asks today, for the tests' values.
   - **Not asked by CBMC at all:** an address that is not aligned, a write to a constant, the order in which the parts of an expression run. Layer 1 refuses the usual forms in Tier 0 (MISRA 11.3, 11.8, 13.2). Horkos (v0.5.0) has to ask them itself: they belong on its list of undefined behaviour.
   - **Loops that no run finishes:** the long divisions `t_u64_divmod_u32` (pair backend) and `t_f64_div_ref` get no answer in 210 s for any two numbers. `goto-instrument --apply-loop-contracts` proves one step for any state instead of all steps at once. Try it on these two; v0.5.0's per-function contracts take the invariants over.
   - Until then the report says "64-bit model" beside the number, and `skills/tartarus/SKILL.md` lists what is left out.

**Load (for the plan pack).** m0 is the fullest milestone: gate truth, the compiler spikes, the layer-skip catcher, the holes above and the guard-fire tests. The lanes that returned on 2026-12-17 have no milestone yet. If m0 is split, the holes and the guard-fire tests go first, because every later check relies on them.

## Holes found while a function without a proof became a failure (CP 9.13m, 2026-12-24)

Found by reading the gates and the cores, not by a failing build. **Read** means that the lines were
checked by hand and say what the row says; **open** means that nobody has checked it yet. None has a
failing example, so each card starts with one. Proposed home: m0 "gate truth", one card for the gates
(about as large as CP 9.13i) and one for the cores, which spends amendments: all raises are asked for
at once (Andrew, 2026-12-25). Rows 14 to 19 of the cores and row 22 of the gates come from a second
round of reading on 2026-12-25.

**Gates**

| # | What gets past | State | Way out |
| :- | :- | :- | :- |
| 1 | `T-L1-PP-ALLOWLIST` holds only for `greenfield` slices. A Tier 0 slice that says `brownfield`, without a `legacy_oracle`, may use any `#if`, and no gate asks why it is brownfield | read (`checks_pp.cpp`, `ppAllowlistApplies`; `manifest.go`) | the allowlist for every Tier 0 slice, and `brownfield` only with an oracle |
| 2 | `"env": "hosted"` with `"concurrency": "concurrent"` leaves out `L2-dos` and the tests as proofs. Nothing asks whether the slice has a thread or calls an OS | read (`manifest.go`) | the same question that `proof_gaps` asks since CP 9.13m (`goesTo`): a slice that touches neither is refused |
| 3 | `L4` sanitizers and coverage build the x86-64 lane only. A C file that `source_when` selects for another lane is named in a note | open | each C backend once under the sanitizers and in the coverage |
| 4 | A loop of more than 70 steps in a function that the gate calls with every input has no answer; the report says so, and nothing fails when a test of three steps enters the function | open | a Tier 0 slice needs a harness for such a function; the function contracts of "Prove the guards", item 8, for the loop |
| 5 | Files under `generated[]` may hold `_Pragma` and a `#line` that names a foreign file | open | the preprocessor's question of CP 9.13m for them too; `#line` only to the entry's own `inputs` |
| 6 | A pasted `_Pragma` inside `#if defined(__GNUC__) && !defined(__clang__)`: the preprocessor that reports pragmas is clang's | read (`checks_pp.cpp`) | compare the `#pragma` lines of `gcc -E` with the reported ones; Tier 0 has row 1 |
| 7 | `L1-asm-isolation` finds exported symbols by a line that starts with `.globl`, `.global` or `public`: `.weak f` and `nop; .globl f` stay unseen | read (`asmcheck.go`, `asmGlobalRe`) | read the symbols of the assembled object, as `L4-asm-check` does |
| 8 | `L2-dos` goes to 32 bits for any message of Open Watcom with a word such as "segment", "too large" or "64-bit" | read (`layer2.go`, `is16BitOverflowOr64BitErr`) | the numbers of the messages in place of words; Tier 0 allows 32 bits only for a slice that says so |
| 9 | A program that defines a sanitizer's hook as a weak function keeps it when clang links the runtime into the program | read (`layer4.go`, `sanitizerMissing`) | compare with the hooks of an empty program: any other one is the slice's |
| 10 | `L4-asm-check` misses the second `@tartarus-hot` of a file when only another lane compiles it | read (`asmhot.go`, `askHotSymbols`) | count the marks of the file against the functions found, on every lane of the slice |
| 11 | A program in `L3-kernel` can read the token of the boot from the kernel's command line and print the end marker itself | read (`kernel.go`, `kernelQEMUArgs`) | hand the token to init through a file that it deletes before the first program |
| 12 | The stack check takes the indirect targets of one file when there are any, and does not look at those of the others | read (`stackgraph.go`, `resolveIndirect`) | always both |
| 13 | `--only L4-diff-exec` on a slice whose lock cannot be read leaves out the comparison with the old program | read (`laneplan.go`, `verify.go`) | a lock that cannot be read is a finding there too |
| 14 | `TARTARUS_L5_ONLY_PROGRAM` on a slice with one program ends as a pass although the questions about each function were not asked | read (`layer5.go`) | such a run is `skipped`, never `pass` |
| 15 | The store of runs treats two programs as one when they differ only in a text that looks like the name of our temporary folder | read (`execcache.go`, `maskTempDirs`) | mask only the names that this run made |
| 16 | An entry of `proof_gaps` counts a test that names the function in a prototype or under `#if 0`, and a file under `review` that only names it: nothing asks what the file says, and the lock does not pin it | read (`proofgaps.go`, `namesFunction`) | the list of functions that `L4-coverage` saw run, and the digest of the review file in the lock |
| 17 | A test that stands for a harness may end with another number than 0 for some input: only one input has to end with 0 | read (`reachproof.go`) | `gate:vacuity` asks it (A13) |
| 18 | The other way round, a right program that fails: Cppcheck's rule 7.4 takes the array of `char name[] = "f";` for a pointer. A source with such a line fails `L1-cppcheck-misra`; tests are not asked, and a proof harness need not keep the rule | read (run on a copy of `testdata/index_ok`) | our own rule for 7.4 in `tartarus-lint`, which knows the type, with a failing and a passing example; then the tool's finding leaves, with Andrew's signature |
| 19 | The test that an entry of `proof_gaps` names may be selected (`source_when`) only for lanes where the function is not assembly: the gate looks for the call in the text, not at the lane | read (`proofgaps.go`, `wrongGap`) | the test has to run on a lane whose build has the assembly |
| 20 | The prover cannot read `examples/cxx_ringbuf`: its C++ parser stops at `noexcept`, so `L5-cbmc` is skipped, with the reason. The example still says `"unverified_boundary": "none"`, and nothing compares the two | read (the report of the example) | the contract refuses "none" where `L5-cbmc` proves nothing; the example says it with its next amendment. A proof of C++ itself needs another front end for the prover, and no card has that yet |
| 21 | Outside Tier 0 the report counts a C++ function that a harness reaches as "nothing proved", because no program is made for C++; and in some C++ bodies, such as one that only deletes an object, the prover names no place, so a harness that reaches nothing else passes without the word "empty" | read (`everyinput.go`, `call`) and seen (`destroy_counter` in `testdata/cbmc_cxx_ok`) | Take the state of a C++ function from what the harnesses reach, and ask for the place of the call where the body has none; with row 20 |
| 22 | The other way round, a right slice that fails: `tartarus export` of a slice with `open_at_halt` keeps the entries of tests that the exported lane does not carry, and the contract refuses the copy | read (`internal/export/check.go`, `unitManifest`; `internal/contract/testprograms.go`). No slice of ours uses the key today | cut `open_at_halt` to the tests of the lane, with a failing example. Eleven more suspected rules of the same kind are not checked yet |

**Cores**

| # | What | State | Way out |
| :- | :- | :- | :- |
| 1 | `t_host_out` and `t_host_err` answer `T_HOST_IO` where there is no OS; every other call of the core answers `T_HOST_UNSUPPORTED` | read (`t_host.c`, `host_send`) | `host_status`, with a line in the header |
| 2 | On DOS, `t_spinlock_lock_irq` followed by the unlock turns interrupts on, also when they were off before. `arch/dos/t_dos_irq.c` says so, the header of `t_spinlock` does not | read | save the flags (`pushf`, `popf`) |
| 3 | On SPARC V8 the operations with acquire and release have no `stbar` before the store. Linux and LEON3 run in the stronger order (TSO), where none is needed | read (`t_atomic.sparc.S`) | `stbar` in `arch/ops/atomics.json`, with a row in the litmus table |
| 4 | `t_threads_init` gives every worker the smallest stack of the lane (`T_LANE_THREAD_MIN_STACK`). The largest class promises a task 16384 bytes, and the C library keeps the data of the thread on the same stack | open: how much is left has not been measured | the class plus what the lane's library takes, measured by the doctor |
| 5 | `t_threads_init` that fails to create one worker and then to join another leaves the pool half open; after `t_threads_reinit_after_fork` the settings are gone; a handle comes back after 4096 uses of its slot | open | three tests with a refusing OS, then the repair |
| 6 | When a program starts with descriptor 0, 1 or 2 closed, the next open gets that number, and what is meant for the console goes into the file | open | `t_os_init` opens `/dev/null` for each one that is closed |
| 7 | `t_os_numa_node_count` says "unsupported" when the process has no descriptor left; `T_OS_ERR_RANGE` is not in its header | read | `T_OS_ERR_IO` for that case, and the header |
| 8 | Statuses that a function returns and its header does not name: `t_page_policy_probe`, `t_page_policy_flags`, `t_json_init`, a refused start in `t_lock` | open | a lint rule: every named status that a function can return stands in its comment (`T-L1-PUBLIC-DOC`) |
| 9 | No test compares the bytes of `t_host_err`, and none shows that `t_spill_close` overwrites its file | read | one test each |
| 10 | No test asks whether the OS gives a new thread the stack and the class that it was asked for; the proof ends at the call of the C library | read (`test_t_os.c`) | a task that uses nearly all of the stack it asked for, and one that reads its own policy and priority back |
| 11 | The `T_TOPO_ERR_ARG` of `t_topo_sort_vec` for a page of the vector that cannot be pinned has no proof and no test, and `t_diff_next_event` is not asked for the end of a list by itself | read | one test with a space whose frames are all pinned, and one assertion |
| 12 | Four texts of `t_os` said more than its proof shows: a take of a signal's flag, the CPUs past 63, wrong values of an enum or a `t_bool`, and the opens of a finished `t_os_t` | closed | **Closed in CP 9.14:** `formal_t_os_flag.c` lets the signal land inside a take (`t_model_signal`), wrong values are any 32-bit value, open, temporary open, socket and pipe are asked after `t_os_fini` (accept has no socket left then), and the sentence about the CPUs says what is shown |
| 13 | The model of the OS said that every call may fail, but `getpid` always gives a number from 1 up | closed | **Closed in CP 9.14:** the sentence in `include/tartarus_cbmc_os.c` |
| 14 | Three headers do not say what the code does, and the code is right. `t_map_u32_get` and `t_map_u32_del` name `RANGE`, which `t_map_u32.c` never returns. `t_list_iter_next` and `t_list_wide_iter_next` can answer `STALE` (an iterator kept over a second `init`), which neither header names, and only the wide one says to drop iterators before an `init`. The generated `t_list_min.h`, `t_list_all.h`, `t_pool_min.h` and `t_pool_all.h` say the same as their sources. A refused write in `t_pool` (`put`, `free`, `get_write` with a stale handle) marks the page as changed; only the wide header says so | read (2026-12-25) | the sentences, in `internal/gen` where a header is generated, with one amendment each for `t_map`, `t_list` and `t_pool`, which have none left. The lint rule of row 8 finds the second one; it should also ask the other way round, for a status that is named and never returned |
| 15 | No test sees these faults: `t_lock` accepts a lock file whose `test_hashes` is empty (no test has an empty one); `t_page` no longer clears its reference marks when a page is evicted (`page_evict`; in the tests with real evictions the same page leaves either way) | read, no mutant was run | one test each; `t_lock` and `t_page` have no amendment left |
| 16 | The same in `t_threads`: a second join while the first one still runs, a priority or a CPU mask outside its range, a task without a function | read, no mutant was run | three refusals in `test_t_threads.c`; one amendment is left |
| 17 | `t_spinlock_lock_irq` that takes the lock before it turns interrupts off: no test, proof or fuzz program sees the order | read, no mutant was run | **CP 10.12**, by hand, because its mutator exchanges no statements |
| 18 | Two calls of `t_threads_init` at the same time share one hand-over slot (`handoff_slot`). A comment in `t_threads.c` and `unverified_boundary` in the manifest say that such calls must not overlap; the header, which a caller reads, does not | read | say it in the header; or give the slot to the new thread as its argument, and the lock beside it (`handoff_lock`) to the pool |
| 19 | `t_f64_sum` of two values whose sum is too large: the header promises NaN, as binary64 gives it. On the DOS lanes the x87 may keep the partial sum in a wider register, and the result would be infinity | open: needs a run on DOS | that vector in `test_t_rtmath.c` (`t_rtmath` has no amendment left); if it differs, store the partial sum before it is used |
| 20 | `t_json` checks since CP 9.13j that a resumed parse stays in its mode; `TestObjConstZeroCostE2E` compared it with a version without that check and passed only while the noise was wider than its price (about 0.7 % of a parse of 67 bytes) | closed | **Closed in CP 9.14:** the test gives both sides the same check, and `jp_link_ok` decides link and mode together with fewer comparisons |

**The prover's model**

| # | What | Way out |
| :- | :- | :- |
| 1 | A proof lets an assembly function answer anything, but write only the first element behind each pointer. The good path of `t_os_pipe` was therefore never proven, and no gate said so. CP 9.13m repaired the five harnesses that this touched with a stand-in that writes what the kernel writes | a stated frame for each assembly function (what it may write, with which size), for `t_os` from `arch/os/syscalls.tbl`; the gate then makes the body from it (`asmBodyArgs` in `internal/gates/layer5.go`). **Done in CP 9.14a:** the frame stands beside the prototype (`internal/osgen/seam.go`) or in the slice's `asm_writes`, the prover's body is made from it, and L4-asm-check asks the machine whether it is true |
| 2 | `pthread_join` in the model does not refuse a thread that it never gave (a harness with one thread can ask, `t_model_same_thread`; the pool of `t_threads` has two), and one entry at most waits for its join | a table of threads in `include/tartarus_cbmc_os.c` |
| 3 | CBMC has no place for `exit` and `abort` in its list, so a function that can call one counts as "the tests' values" since CP 9.13m, also when no input gets there | bodies of our own for both in the prover's runtime |
| 4 | Speed, no hole: `docs/bench/l5-assert-forms.json` (CP 7.19g) names the faster of two assert forms for 92 of the 192 written proofs of today. Since CP 9.13m `t_os` is among them (321 s instead of 469 s) and `t_list` (467 s instead of 483 s, so there the form is not the answer). The other 100 run in the safe default, and 7 rows name programs that no longer exist | `scripts/measure-assert-forms.sh <core>…` for the 30 other cores, alone on the computer (two to three hours; it can go core by core), and a line in `scripts/drift-check.sh` that names a program without a row |
| 5 | Speed, no hole: a check of `t_list` with nothing stored takes 341 s of the 360 s that its sandbox has, `t_os` and `t_f64` 332 s. The question whether an input gets there (CP 9.13m) is a second run of the prover for each program. A check that is cut off fails and sends no finished proof back, so the next one starts from nothing | the runner writes each proof to the store as soon as it ends, so a second check goes on where the first one stopped; then `t_list` in two checks, or a shorter second question. Until then: such a core alone on the computer once after a new image. **Done in CP 9.14a:** each finished proof is stored at once, and a whole check has 480 s (Andrew, 2026-12-25). `t_list` alone with nothing stored takes 416 s |
| 6 | Speed, no hole: a harness that reaches one function which differs between backends is proved on every backend, also on two that differ only in a file it never reaches. In `t_os` 185 of 401 s of written proofs belong to a backend that differs from another one in the `t_u64` or `t_f64` part alone (measured 2026-12-25) | a harness runs once for each set of differing files that it reaches (`l5reach.go` knows them), with a test that every backend's own code is still proved and the reports of all cores compared before and after. **Done in CP 9.14a, step 6,** by comparing what the prover would see, not which files a harness reaches |
| 7 | A frame says what an assembly function writes through its pointers. It cannot say a write to an object by its name, or through an address that it finds in memory or in a whole number. The ones that the runtime has (`t_os_sys_call`, the six signal handlers) fail a proof that calls them (CP 9.14a); in the assembly of a user's slice nothing would see such a write | the test that asks the machine also compares the program's writable data before and after the call, except the frame (start and end from the linker script, or from `/proc/self/maps` on the hosted lanes). For v0.4.1's guards. Until then the page on `asm_writes` says it (`docs/manifest.md`) |
| 8 | Four frames hold for the calls that we make, not for each operation of the kernel: `futex` without priority inheritance and `FUTEX_WAKE_OP`, `fcntl` without the commands that take an address, `getsockopt` without the options that put an address in the value, and `poll` counts the whole record as written | a frame for each operation (`op` as a condition in the row of `internal/osgen/seam.go`), in the card that first uses such an operation; `t_threads` with priority inheritance would be the first |
| 9 | The test of a frame has limits: no frame over 512 bytes, no `volatile` pointer, no pointer to an end, and a function that reads more than it may write needs a test of its own (the report lists each of them); a write more than 64 bytes away from the frame is not seen, and a byte that happens to be equal to the pattern is missed once in 128 | the object at the end of a page that is followed by one without access, on the hosted lanes: then each write behind it ends the test, at any distance. Small, for v0.4.1's guards |
| 10 | A harness may define an assembly function itself, and nobody compares what it writes with the frame. `t_os`, `t_threads` and `testdata/threads_ok` do so | the gate puts a check behind each call of such a stand-in: nothing outside the frame has changed. For v0.4.1's guards, together with row 7 |
| 11 | `t_os_sys_fp_set` changes how the machine rounds, and the prover goes on with the old way. No proof of today works with a float after such a call | the stand-in sets the prover's `__CPROVER_rounding_mode` from the value. Small, in the first card that proves float code behind `t_os_fp_round_set` |
| 12 | Speed, no hole: `goto-cc` builds all files of a slice for each program, although only the harness differs. In `t_os` one build is 1.1 s, and a cold check makes about 200; with everything stored the check still takes 80 s before it comes to an open question. Building each file once and linking them takes 0.23 s for each program (measured 2026-12-25). The functions and checks are the same, but each symbol names another module, so each key changes once | build the files that all programs of a backend share once, in the stage, and link; compare the reports of all cores before and after, as CP 9.14a did. One close with nothing stored pays for the new keys. Expected for `t_os`: about 90 s less of 393 s cold, and 15 s instead of 80 s warm. **Recommended before the baseline of m4** |

## Function size and assertion strength (Andrew, 2026-12-19)

**Decided (Andrew, 2026-12-19; row A18 in `grill_me_questions_decisions.md`).** MISRA C:2025 stays the one standard Tartarus claims. Rules from elsewhere are taken only where they catch something MISRA and the gates do not. Two came out of a comparison with the Power of 10.

Counted on 0de291f with a text script (the slices' own `.c` sources in `core/`, no tests or fuzz drivers; approximate, not the linter's logical lines): 646 functions, the longest 61 lines, one over 60. Of the 295 over 10 lines, 268 have exactly one assertion and 27 have two or more.

- **Caps before the baseline.** A14's caps (60 lines, complexity 10, nesting 3) move from m7 to before m4 freezes the L5 baseline, because splitting functions afterwards changes the proofs under it. Measure in m0, split together with the m1 runtime split where they share a slice, and turn the caps on when m1 closes.
  - Length looks nearly free. Complexity and nesting are not measured yet, and nesting needs a new check. Complexity counts each `&&` and `||`.
  - New helpers stay out of the public headers, so the v0.5.1 API freeze is untouched. A split in a hot loop must hold its benchmark. v0.5.0's one function per translation unit decides how helpers are linked, so split once with that in mind.
- **Assertions: strength, not count.** Two per function would ask for about 268 more, many of them filler, against the ruling "assert only where a real precondition exists" (2026-12-04), and v0.7.0 must classify every site.
  - `T-L1-ASSERT-DENSITY` only looks for a call, so `t_assert(T_TRUE)` or a bare `t_assert_fail` call satisfies it. From m1 neither counts (a changed assertion changes its proof, so this too comes before m4), nor does a condition the compiler can fold to true, nor a repeat of an earlier assertion in the same function.
  - A13's vacuity gate covers sites that are never reached.
  - A report, not a gate, lists functions over 10 lines that check their inputs but state nothing about their result: the work list for v0.5.0's contracts.
- **Long horizon.** What a function promises belongs to v0.5.0's per-function contracts, which Horkos checks and Ambrosia carries on. Letting a proved contract stand in for the assertion rule would loosen a gate, so it needs Andrew's own ruling then.
- **Not adopted:** one pointer level and no function pointers.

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
   - ~~`L4-asm-check` follows the 16→32 DOS fallback~~ (fixed in CP 5.10);
   - fixture `33_size_budget` derives its budget from a measured run;
   - a 60-minute E2E bound (done early: `-timeout 55m` on `main`, PR #13, 8014447);
   - the full suite at every milestone close;
   - one image and spec source for the bench scripts;
   - card Verify regexes tested on the live tree.
2. **From CP 4.0b:**
   - `L5-cbmc` reports the failing property and its line;
   - a `FileSHA256` path guard;
   - the `t_wrap_add_u32` form that folds to one `add`;
   - the DOS lane's 15 s budget documented.
3. **M4 close polish:**
   - `check --fast` applies the tier matrix and the lane tier (only `inner` lanes; see "Architecture lane plan" in `docs/roadmap.md`);
   - the compliance claim reads `L1-gnu-inventory`;
   - the MCP `triage` tool takes `compdb`.
4. **Leftovers from CP 3.8 and 3.9:**
   - a `T_FEAT_C23_ONLY` bit in `t_cscan`;
   - one normalisation helper shared by stamp `reason` and `compliance_reason`;
   - ~~exported `t_rtmath` restamped for v2~~ (replaced by the runtime split in "Proposals from the CP 6.2 side quest" below).
5. **Process hooks from the SQLite lessons:**
   - Team A originates oracle assertions and negative fixtures;
   - a ~20-item release checklist.
6. **Bench and descent tooling, no gates** (proposed, `docs/research/ladder-descent-and-mechanical-precision.md`):
   - one scripted bench-verdict tool (noise band, ratio, verdict) shared by the head-to-heads, the ladder compass and the on-the-spot tier;
   - `docs/bench/*.json` baselines rewritten by script;
   - the rung-layering table in `docs/manifest.md`.
7. **Escalation reports as a product (axiom 8e).** When the breaker trips, the report names what failed, why no slice edit can fix it, and the options for the human. Acceptance: the report schema gains `blocked_reason` and `options[]`; a fixture trips the breaker and asserts both are non-empty and each option is accepted by a dry-run `check`.

- **Prove the limb-multiply identity once (the lemma rung, pulled ahead of Horkos Z6; Andrew 2026-12-09).** CP 6.4 (`t_u64_mul_32x32`) and CP 6.12 (`t_q15_mul`, `t_q31_mul`) prove their multiplies only on bounded input sets, because bit-precise SAT cannot show two multiplier circuits equal (measured: over 400 s at 16 x 16 bits; a same-structure 8-bit-limb reference also times out at 600 s on Q31). The identity they rely on, that the schoolbook sum of limb products equals the product, is algebra: prove it once (a small ring-normalising checker or a recorded deductive proof), prove each limb product exhaustively (8 x 8 bits is 65536 cases), and reduce each multiply's proof to "same limb structure as the lemma", which SAT settles quickly. Done when the declared-gap rows for the three multiplies are closed and `formal_t_u64_mul.c` and `formal_t_fixed.c` prove every input.
- **Execute 32-bit DOS in `L2-dos` for every slice** is done in v0.4.0 as CP 6.12a, not here.
- **Lane tiers (architecture lane plan, 2026-12-09).** `Lane` gains `tier: inner|full`; `check --fast`, `--only` and the later profiles honour it; every new lane lands `full`. Done when adding a full-tier lane leaves the `check --fast` wall time and gate list unchanged (a test adds a dummy full-tier lane and compares).
- *[Moved to wave 2 by Rev 8.3 Q8.]* **`L2-x86-bare32`, decided in v0.4.1 at full tier (Andrew, 2026-12-10, grill-me B4).** Superseded by grill-me B4: the earlier condition, if the spike costs about one checkpoint, becomes a note, because the card is costed when written and Andrew is told if it exceeds that. A 32-bit Multiboot ELF under stock `qemu-system-i386 -kernel`, port-kit crt0 `.S`, full tier; the rung bare16 later falls back to. Proposed, not decided (Andrew decided the spike only, 2026-12-09); weighed by the rule below as the escape hatch of the bare 16-bit lane, which the roadmap names as a goal in its own right.

## New lanes and gates decided at the grill-me (2026-12-10)

- **B1:** Tier 0 integers are minimum-width in storage and exact in value. The lane headers' size asserts become at-least asserts, and the lane types generator loses its `CHAR_BIT == 8` assert.
- *[Rev 8.3 Q11: the Horkos half moved after v0.6.0; the lint rule and audit stay here.]* [**Changed (Andrew, 2026-12-17, CP 8.21g P1):** Horkos carries a symbolic machine model in v0.5.0, so the Horkos half returns to v0.5.0.] **B2 (amended):** the byte-width lint rule and the audit of every core slice stand; checking code under other byte widths becomes a Horkos feature in v0.5.0.
- *[Moved to wave 2 by Rev 8.3 Q8.]* [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3).**] **B2a:** an opt-in, compile-only `cl2000` lane at full tier, opening with a spike, plus a `docs/foreign-deps.json` row with a replace-by target. Precondition: Andrew reads TI's licence in the installer before the lane is built.
- *[The executed C28x moved to wave 2 by Rev 8.3 Q8.]* [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3).**] **B2b (executor changed 2026-12-10):** the C28x runs on our own simulator (next items), built in m3; the executed lane is opt-in and outside CI, because it needs the user's `cl2000`.
- *[Kept by Rev 8.3 Q8, executed before the freeze.]* **B9:** a TMS320C3x lane in CI in m3 on our own simulator; its compiler spike (which old GCC with the `c4x` back end still builds; current binutils still carries the target) moves to m0; `t_f64` gets a non-IEEE arm or a recorded skip.
- **B9 (executor, 2026-12-10):** the DSP lanes run on our own simulator, written clean-room from the vendors' public manuals, in C89 to Tartarus rules, under Tartarus's licence, with a small standalone runner; no QEMU fork (a guest CPU cannot be a QEMU module). MAME is a private black-box oracle.
- *[Moved to wave 2 by Rev 8.3 Q8.]* [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3).**] **B9 (SHARC, changed twice; latest 2026-12-10):** a SHARC gen-1 lane (ADSP-21060/21062) in CI in m3: the `g21k` compiler (spike in m0), our own clean-room assembler and linker, our simulator. ADI's CCES stays an optional late oracle, never a lane dependency.
- *[The executed lane moved to wave 2 by Rev 8.3 Q8; the `I16P16` row stays as an audit target and the `t_f64` binary32 arm stays.]* [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3).**] **B3:** `L3-avr` lands in v0.4.1, with its `I16P16` row and a `t_f64` binary32 arm.
- *[Moved to wave 2 by Rev 8.3 Q8.]* [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3).**] **B4:** `L2-x86-bare32` at full tier: a 32-bit Multiboot ELF under stock `qemu-system-i386 -kernel`, port-kit crt0. [**Changed (Andrew, 2026-12-17, assembly ruling A3):** its crt0 comes from the startup generator ("Arch facts: startup and memory map").]
- **B5:** every lane gains `tier: inner|full` first; `check --fast` runs inner lanes only; a new lane lands full.
- **B6:** a bare lane's crt0, trap table and linker script are port-kit files, not Tier -1 slices. [**Changed (Andrew, 2026-12-17, assembly rulings A3, A4):** still port-kit files, now generated from the `arch/` startup and memory-map tables.]
- **B8 (LEON3 traps):** strict trap ordering is a port-kit rule for every bare lane, with a test per lane. [**Changed (Andrew, 2026-12-17, assembly ruling A3):** the order is a generator invariant and each lane's test is generated.]
- *[Moved to wave 2 by Rev 8.3 Q8.]* **B12 (amended 2026-12-10):** a capability-hardware lane at full tier in m8. Its opening spike tries CHERIoT first (its own simulator, image bytes against the 4 500 000 000-byte cap, four trap canaries); CHERI-RISC-V pure-capability on the CHERI Alliance's QEMU and LLVM is the fallback.
- [**Changed (Andrew, 2026-12-17, CP 8.21g P6a):** the 6-character external-name gap is caught by Kampe's renaming trait.] **B13:** translation limits enforced at 31, 509 and 15 by two new lint rules and fixtures; the z/OS port note says build with `LONGNAME`.
- [new] **Stock QEMU stays for the lanes that have it** (agent's answer to Andrew's question, 2026-12-10, whether the simulator path suits the QEMU lanes too): DOS (`qemu-system-i386`), LEON3, sparc-user, bare32 and AVR keep upstream QEMU, and CHERI keeps the CHERI project's QEMU. Reasons: others maintain it at no cost to us; an emulator we did not write is an independent check, which matters more once the owned compiler arrives (our compiler and our simulator could share one misreading of a manual); and an x86 (real mode plus FreeDOS), SPARC or AVR simulator is large work that adds no bug class. Our own simulator is for CPUs that have no maintained open emulator.
- [new] **Pin the QEMU packages in the image.** `docker/Dockerfile:175-177` installs `qemu-system-sparc`, `qemu-system-x86` and `qemu-user` without version pins (bison and flex are pinned), and the gates depend on emulator behaviour. If the image is ever distributed, its GPL binaries also need a source-availability note; the repository has none today.

### DSP lanes on our own simulator: plan-pack inputs (2026-12-10, not locked)

Decisions: the log's "Later rulings" (B2b, B9 executor; B9 SHARC second change; A3 reordered; B12 CHERIoT first). Research (private): `~/Work/.research/sharc/sharc-open-path-2026-12-10.md`, `~/Work/.research/arch-lanes/09-32bit-byte-gate-candidates.md`, `08-c2000-gate-deep-dive.md`, `11-cheri-status-2026-12-10.md`. Items for the plan pack to turn into cards:

- [new] **Route: spec build.** Each CPU core is written from the vendor's public manuals (TI TMS320C3x user's guide, ADI SHARC ADSP-2106x programming reference, TI C28x CPU and instruction set reference), never from another emulator's source (`docs/cleanroom.md` "Choosing the route"). MAME's C3x and ADSP-2106x cores are private references: run on an instruction corpus and compared, never read by implementers. A gap the manuals leave goes to a Team A session for that gap alone.
- [new] **Shape.** Strict C89 to Tartarus rules, under Tartarus's licence. One core per CPU behind a shared loader and runner: load the linked image, map the lane's UART to stdout, stop on the exit marker, report a trap with the faulting address and instruction, and stop at an instruction budget instead of a wall-clock timeout. Word addressing is native (no byte-address mapping). Open: where it lives (the Tartarus tree or its own repository) and whether each core is itself a Tartarus slice checked by the other lanes; recommended to settle at the follow-up pass.
- [new] **Gate truth for an emulator we wrote.** Each lane carries canaries that must fail (a known-wrong program per bug class: an 8-bit wrap assumed on a 32-bit byte, a non-IEEE float corner on the C3x, a subnormal on SHARC) and one that must pass, so a simulator that stops enforcing a class is caught. Instruction-level differential runs against the private references run at milestone close, not in the edit loop.
- [new] **Compilers and tools in the image, all built from pinned, checksummed sources:** old GCC with the `c4x` back end and current binutils (`tic4x`) for the C3x; `g21k` for SHARC, built on a 32-bit host stage (its sources do not run on 64-bit); our own assembler and linker for SHARC (a spec build from ADI's instruction-set manual, reading the assembly `g21k` emits); `cl2000` stays user-supplied. Each foreign tool gets its `docs/foreign-deps.json` row when its lane lands (the ledger lists every foreign tool in the image, QEMU included). ADI's assembler and linker in the `g21k` tree carry only ADI's copyright, so they never enter the image.
- [new] **Registry rows:** a 32-bit-byte model with a non-IEEE float format (C3x), a 32-bit-byte model with IEEE single, flush-to-zero subnormals and a 32-bit `double` (SHARC; to confirm in the m0 spike), and a 16-bit-byte model (C28x). The runner row names its emulator, so the Go runner gains a non-QEMU path now and the v0.6.0 table-driven runner carries it.
- [new] **What each lane adds:** the C3x, an executed 32-bit byte (`sizeof(long) == 1`, `unsigned char` not promoting to `int`) and a non-IEEE float; SHARC, the same byte width with IEEE single arithmetic that flushes subnormals, which is the flush-to-zero class B14 weighed and left to these lanes; the C28x, an executed 16-bit byte.
- [new] **m0 spike acceptance (both compilers):** the compiler builds in a bounded container stage, compiles one Tier 0 slice at its lane's flags, and its output assembles (current binutils for the C3x; ADI's assembler privately for `g21k`, spike only). If one spike fails, the other 32-bit-byte lane still covers the class; if both fail, Andrew is asked again (B9).
- [new] **Size:** the m3 milestone may split in two at the plan pack (the C3x first; then SHARC and the C28x). SHARC adds about one milestone of work.
- *[Kept by Rev 8.3 Q11; the Horkos constant-time property moved after v0.6.0.]* **B15:** a constant-time gate for secret-dependent branches and array indices, on the abstract's secret marker.
- **B7:** `memory` gains `heap`, for Tiers 1 to 3 and adopted code only.
- **B8 (TySan):** a recorded skip rule with a fixture, re-tested at each compiler update. **Wider than arrays (CP 9.14, 2026-12-25):** a struct inside a static struct is hit too. `s.inner.x = 1` on a static object is reported, the same line on an automatic object and a static struct without an inner one pass (10 lines, clang 20). So a static `t_ctx_coro_t`, which is the usual place for a coroutine, fails `L4-tysan` in a user's slice although nothing is wrong. The fixture has both forms.
- **B8 (`size_budget`):** the 32-bit DOS binary gets its own reported row. **CP 8.21c (Andrew, 2026-12-17) started the runtime half:** `docs/runtime-size-budget.json` holds each lane's runtime size, exact and shrink-only, measured on the probe `testdata/site_assert_bench/t_rtonly`; the site-assert gate measures slice code apart from it. `size_budget` builds on that file rather than measuring the runtime again.
- **B8 (`asm_ops`):** a declared expected instruction count per operation and lane; exceeding it fails.
- **B8 (`t_map`):** the held-pin fast path lands in the proof-cost milestone (m5 after the A3 reorder).
- **Not done:** EBCDIC (B10), a small-compiler lane (B11), a separate flush-to-zero rerun (B14, narrowed 2026-12-15: rounding modes and x87 double rounding are `L4-fp-modes`), `api_prefixes` (B8).

## Out of scope

Horkos code, anything assembly or libc. New gates and lanes are not banned (Andrew, 2026-12-08): holding them back has been pragmatism, not a rule, and the freestanding 16-bit real-mode lane, for one, is a goal. Each new gate is weighed on cost (above all, whether it is worth writing in Go before v0.6.0 ports it) and on release size.

## Exit criteria (draft)

- TartarusBench v1 baseline published: model, version and numbers pinned in `tartarusbench/RESULTS.md` (the directory is created by v0.4.0 M14; it does not exist yet). It reports and does not block until the scoreboard becomes blocking in v0.6.1. **Decided (Andrew, 2026-12-10, grill-me A5):** the write-loop benchmark (about 8 slice-authoring tasks) is reported here too, and its baseline is published with this one; it is the handholding row.
- Rule guidance coverage at 100% (every rule has a fix, or a hint plus an example).
- The full suite is green at the release commit, and no fixture has been failing since an earlier release.
- Every CP 5.10 gate defect is closed, each with a regression fixture.
- Every guard that a tool can check has a failing example that makes it fire, and the list of guards without one is empty (Andrew, 2026-12-19).

## Open questions

Carried, with every later question, in `docs/v0.4.1/grill_me_questions.md`.

1. Which model and version is the "mediocre agent", and is it frozen across releases so the numbers compare? **Answered (Andrew, 2026-12-10, grill-me A4):** DeepSeek v4.1 Flash as served by OpenCode Go. No freeze is promised, because the provider decides which versions stay available; a forced change is a re-baseline with a recorded reason.
2. Should TartarusBench agent runs gate the release, or only report? **Answered (Andrew, 2026-12-10, grill-me A5):** they report until v0.6.1. The one early blocker is the write-loop handholding row from v0.5.0, which blocks only on being no worse than v0.4.1.
3. What cadence keeps gates healthy: every milestone close, or nightly? **Answered (Andrew, 2026-12-10, grill-me A17):** both. The nightly on `main` stays automatic and gains a per-fixture pass and flake history; the full suite runs at every milestone close; a manual release checklist of about 20 items starts with v0.4.1.

## Proposals from the MCU 16-bit pointer side quest (2026-12-10; not locked, for the grill-me)

Andrew asked whether microcontroller lanes with true 16-bit pointers fit the plans. They do: `L3-avr` is already in wave 2 of the roadmap's lane plan [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3).**]. DeepSeek's research is in `~/Work/.research/arch-lanes/07-mcu-16bit-pointer-lanes.md`.

- *Decided (Andrew, 2026-12-10):* stock QEMU is a preference, not a rule. Simulator lanes and a QEMU port of a missing target are admissible on cost; AVR needs neither, because mainline QEMU has an AVR target.
- *Decided (Andrew, 2026-12-10):* the Harvard-constant `PROGMEM` macro is an unknown to explore, not a blocker. Chosen: constants stay in RAM (the toolchain's default copy at startup; no source change). `__flash` and flash mapped into the data space were the alternatives. The zero-macro Tier 0 rule stands.
- [question] What does the lane do with a slice whose constants do not fit the AVR part's SRAM (8 KB on the ATmega2560)? **Answered (Andrew, 2026-12-10, grill-me B3):** it skips with a recorded reason, already ruled; constants stay in RAM.  (acceptance: the impl profile or the build records the slice's RAM need, and the over-budget case skips with a recorded reason, pinned by a fixture)
- **Decided (Andrew, 2026-12-10, grill-me B3):** yes, `L3-avr` moves from wave 2 to wave 1 and lands in v0.4.1 at full tier. It was a [question] because it is the cheapest lane with 16-bit pointers.  (acceptance: one Tier 0 slice runs its tests under `qemu-system-avr` with `sizeof(void *) == 2` recorded by the impl profile)
- **Decided (Andrew, 2026-12-10, grill-me B3):** the `I16P16` data-model row lands with `L3-avr`. Formerly a [question]: land it with AVR, or earlier, so that a `wcc -ms` (near-pointer) DOS16 variant can also use it?  (acceptance: the `I16P16` data-model row exists and the impl probe reports it on the first lane that uses it)
- [question] A slice that overflows 64 KB on AVR has no fallback rung: skip with a recorded reason, or fail? **Answered (Andrew, 2026-12-10, grill-me B3):** it is skipped with a recorded reason, already ruled.  (acceptance: the rule is written down and pinned by a fixture)
- [question] Does `core/t_f64` survive a lane whose `double` is 32 bits, or does it need a binary32 arm first? **Answered (Andrew, 2026-12-10, grill-me B3):** it gets the binary32 arm first, together with the soft-float `FloatEval`.
- *Decided (Andrew, 2026-12-10):* Tier 0 promises `CHAR_BIT >= 8` (roadmap axiom 9). MSP430 is dropped as a lane: AVR covers it. Long-term, Tartarus owns its compiler as well as its libc, and verification-lane targets and reach targets are separate domains (roadmap axiom 10).
- [new] **Byte-width audit of every core slice.** Find each place that assumes an 8-bit byte (wrap at 256, `sizeof` arithmetic, unmasked shifts into `t_u8`).  (acceptance: one list per slice, every finding fixed or recorded; the fix needs no amendment beyond each slice's budget, or the grill-me rules on it)
- [question] C2000 (`CHAR_BIT == 16`): Tier 0 now promises `CHAR_BIT >= 8`. **Answered (Andrew, 2026-12-10, grill-me B2 amended, B2a):** a byte-width lint rule first, then an opt-in compile-only `cl2000` lane, which is the C2000 gate. The CBMC 16-bit-char half is withdrawn, and other byte widths become a Horkos feature in v0.5.0. Which enforcement path comes first: a byte-width lint rule, CBMC with a 16-bit char, an opt-in `cl2000` compile-only lane fetched by the user (the MSVC pattern), or an owned C28x simulator? The brainstorm is in the research file.  (acceptance: the promise is written in the Tier 0 rules, and the chosen first path is pinned by one fixture that fails on an 8-bit-char assumption)

## Proposals from the CP 6.2 side quest (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from the CP 6.2 findings (shared-runtime size tax, hand-written export helpers, amendment budgets, e2e timeout and cleanup reaping, the analyzer and `t_assert`); citations spot-checked by the frontier. Open questions: `## Open questions` in `docs/roadmap.md`.

- [amend] Replace candidate-scope item 4's "exported `t_rtmath` restamped for v2" with: "split the shared runtime into `core/t_rtmath` (arith + rot), `core/t_wire` (the 8 endian read/write primitives) and `core/t_bits` (M6 bit primitives), one function per translation unit, each with its own `tartarus.json`, lock and budget".  (why: object granularity is the only size control that exists on Open Watcom DOS16 and LEON3; the three slices also give each feature its own amendment budget, which fixes finding (c) at the root; source: finding (a), finding (c), `docs/v0.4.1/draft.md:38`, `Makefile:75-80`; acceptance: `make dogfood` verifies the three slices, each with its own lock, and no lane's `L4-size` baseline grows)
- [new] Generate the amalgamated export's runtime section from the `@tartarus-inline` AST scan instead of the hand-written copies: delete the `strings.Contains` detector and the literal helper bodies in `buildRuntimeSection`, emit exactly the `@tartarus-inline` definitions the slice's call set reaches, and cover every `@tartarus-inline` symbol with one golden export test. Corrected count (2026-12-08): `core/t_rtmath/t_rtmath.c` defines 18 functions (5 arith, 8 wire, 5 bit primitives), and a second hand-written copy lives in `internal/export/runtime_assets.go`, which the deletion also covers.  (why: `internal/export/export.go:344-446` hand-writes five helpers found by string search, has none of the eight wire functions, and is already flagged as a "first slice that calls one cannot link" defect; source: finding (b), `internal/export/export.go:344-446`, `docs/v0.4.0/STATE.md:233`; acceptance: the golden test asserts exactly one definition per reachable `@tartarus-inline` symbol across the whole export, and `runtime_assets.go` holds no function body)
- [new] Add a size-attribution report (a report plus one `tartarus audit` row, not a new gate layer): per-symbol `.text` per lane for a slice and its runtime, plus the delta between the used set and the linked set, reusing the existing `L4-size` baselines.  (why: v0.4.1 is a measurement release; without attribution the 64–315 B growth cannot be assigned to a symbol and lands as a fixture re-tune; source: finding (a), `docs/roadmap.md:50`, `docs/v0.4.1/draft.md:21`; acceptance: the report lists every runtime symbol per lane and is attached to `tartarus audit`, where unused linked bytes above 0 are a reported row. **Decided (Andrew, 2026-12-10, grill-me A6):** size attribution and the other new rows report only; they block with the automated scoreboard in v0.6.1.)
- [new] Adopt the amendment-budget formula in the contract schema plus one test: a slice that gains a source file gets `max_amendments` raised mechanically and the state entry names the file; a raise on an unchanged file list needs a recorded reason.  (why: keeps the breaker meaningful and makes the `t_rtmath` 3→7 raise the last human one; source: finding (c), `core/t_rtmath/tartarus.json:24`; acceptance: a fixture slice that gains a file gets its raise mechanically, and a raise on an unchanged file list without a reason fails the schema test)
- [amend] Reword candidate-scope item 1's "a 60-minute E2E bound" to what is actually open: pin the nightly budget (`nightly.yml` e2e step), and make every reaper label-scoped so a cleanup cannot remove a concurrent job's containers.  (why: `make test-e2e` is already `-timeout 55m` at `Makefile:54`, and the CP 6.2 failure was a live container removed by another job's cleanup; source: finding (d), `Makefile:54`, `scripts/docker-bounded.sh:74-86`; acceptance: a cleanup run with a foreign job id removes nothing (negative fixture), and the nightly e2e step carries a pinned budget)
- [new] Close the clang-analyzer false positive with an analyzer-only `noreturn` model, never a Tier 0 attribute: declare the assert-fail contract in the slice manifest (`"noreturn": ["t_assert_fail"]`), have the lint tool check it mechanically (the body has no reachable `return`), and inject an analyzer model header carrying `__attribute__((analyzer_noreturn))` on that symbol only in the analyzer pass.  (why: Tier 0 allows no attributes and no function-like macros, so the contract must live outside the source; today `t_assert(p != NULL)` before a dereference is flagged as null-deref; source: finding (e); acceptance: the analyzer passes on the `t_assert(p != NULL)` fixture, a control without the declaration still fails, and a test asserts no `__attribute__` appears in any locked Tier 0 file or in the Tier 0 include set)
- [new] Add the golden check flagged in the CP 6.2 leftovers: the amalgamated header must declare all 8 wire functions, so a lost `@tartarus-inline` marker fails a test instead of a user's link.  (why: the header's wire API exists only because of the marker scan; a dropped marker is currently silent; source: `docs/v0.4.0/STATE.md:236`, finding (b); acceptance: removing one marker makes the golden test fail by naming the symbol)
- [amend] Exit criteria: add "no slice gains `.text` from an unused runtime function, shown as a zero unused-bytes row in `tartarus audit` on every lane" and "the export's runtime section is generated, with a fixture that fails when a reachable helper is missing".  (why: turns the two mechanical items into release-blocking evidence rather than prose; source: finding (a), finding (b), `docs/v0.4.1/draft.md:57`)

## Proposals from the CP 6.1–6.4 leftovers (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from `docs/v0.4.0/STATE.md` "Notes for later" and the CP 6.4 findings; citations spot-checked by the frontier. Every open leftover up to CP 6.4 is folded here or marked covered, and each item carries its acceptance check. Later findings are in "Proposals from the CP 6.5–7.13 findings" below. Already covered in the CP 6.2 section above and not repeated: the generated export runtime section and the eight-symbol wire golden check, the analyzer `noreturn` contract, the label-scoped reaper and the runtime split (CP 6.3d).

- [new] **A silent `skipped` is a failure, not a pass** (CP 6.1). The assertion open-coding stage copies only the files the manifest lists into its private tree, so a formal harness that includes an undeclared sibling header fails to preprocess, `L5-cbmc` reports `skipped` (frontend skip) and the overall `check` still says PASS. Make a frontend skip fail `L5-cbmc` unless the manifest records an explicit skip reason, and add the negative fixture (a harness including an undeclared `formal/helper.h`).  (why: axiom 8 — a gate that reports PASS on work it did not do is the prison this release exists to remove; source: `docs/v0.4.0/STATE.md` "Found during CP 6.1"; acceptance: the new fixture fails with a rule id naming the undeclared header, and every current slice's `L5-cbmc` detail shows a real verdict or a recorded skip reason)
- [new] **`t_nondet_u64` has no home, and the `t_u64` multiply and divide proofs are scoped** (CP 6.4). `include/tartarus_cprover.h` holds no directive besides its guard, so it cannot name the `t_u64` struct; formal harnesses build a symbolic `t_u64` from two `t_nondet_u32` (`core/t_u64/formal_t_u64.c`, `sym64`). A SAT proof that two different multiplier circuits agree does not finish in the 120 s formal budget above about 4 symbolic bits per operand, so `mul_32x32` is proven for every `a` against every 4-bit `b`, for both operands below 2^8 and for every power of two; `divmod_u32` for every `n` by the constant 3 (exact reconstruction), by every power of two, and for every `n < d`. Candidates: equivalence against the native LP64 backend of CP 6.5 (one harness, two backends), a longer nightly-only CBMC budget, or a per-type symbolic-input convention.  (why: 32×32 products and wide divisors, the case DOS and LEON3 run, rest on test vectors and diff-exec today; source: `include/tartarus_cprover.h`, `core/t_u64/formal_t_u64_mul.c`, `core/t_u64/formal_t_u64_div.c`, `docs/v0.4.0/checkpoints/M6.md` CP 6.5; acceptance: either a nightly-only run proves full 32×32 equivalence at a recorded wall time, or the pair-versus-native harness lands with a written statement of what stays unproven)
- [new] **`t_u64` is not in the macro-era baselines** (CP 6.4). `docs/bench/assert-baseline.json` and `docs/bench/obj-constants-baseline.json` record pre-migration measurements of the seven older cores; `t_u64` was born after both migrations, so the manual `TARTARUS_SITE_ASSERT_ALL_CORES=1` sweep now stops with "missing macro baseline for t_u64" and `TestObjConstZeroCostE2E` does not cover it.  (why: a core outside every size baseline can grow silently; source: `internal/gates/siteassert_test.go` `checkSiteAssertCore`; acceptance: born-after cores are listed as such and skipped by name in the sweep, and they get their own size baseline) **Settled by CP 9.13g (v0.4.0):** the sweep is gone, and `docs/core-size.json` holds the size of every core on every lane, new ones included.
- [new] **One digest for each lane of a core in `docs/core-size.json`** (CP 9.13g; Andrew 2026-12-23).  (why: today one digest covers all lanes, so new code for one lane lets another lane grow with the same written reason and no signature, and a port changes one lane at a time; source: `internal/coresize/digest.go` `Digest`, `scripts/strictness-check.sh` `core_code`; acceptance: the digest of a lane covers the sources `source_when` chooses for it, both programs agree, new code in one lane's file with growth on another lane is a loosening (failing example), and the switch of the table is one signed entry in which no size changes)
- *[Moved to v0.4.0, CP 9.13l, step 8 (Andrew, 2026-12-24).]* **A free re-pin is compared with the last amended lock, not with the start of the branch** (CP 9.13k).
- [new] **Inline bodies that assert cannot be exported inline** (CP 6.3a). C99 and C++ export consumers call `t_bits_get_u32`, `t_bits_set_u32`, `t_clz_u32` and `t_ctz_u32` out of line, because an exported inline body holding a `t_assert` needs the export to open-code the assertion site and declare a slice-scoped `t_assert_fail` in the consumer header; only then can the four carry `@tartarus-inline` again.  (why: the marker is what keeps a primitive inline for consumers, and a dropped marker is silent; source: `docs/v0.4.0/STATE.md` "Found during CP 6.2"; acceptance: a generated C99 consumer compiles and links with the four inline, and no `t_assert` site reaches the consumer header unopened)
- [new] **Two silent completeness gaps in the export** (CP 6.2 leftovers). `stripSourceIncludes` handles quoted includes only, and no test inventories the modular export files, so a file dropped from the manifest ships unnoticed.  (why: the same class as a lost `@tartarus-inline` marker — a missing thing nobody proves present; source: `docs/v0.4.0/STATE.md` "Found during CP 6.2", `internal/export/export.go`; acceptance: an angle-include fixture is stripped, and a golden inventory test fails when a modular export file leaves the manifest)
- [new] **Two unit tests call the host compiler without a bound** (CP 6.3c). `bits_test.go` and `wire_test.go` invoke gcc with no timeout, so a hung compiler hangs the suite instead of failing it.  (why: axiom 8 — the suite must fail fast and honestly; source: `docs/v0.4.0/STATE.md` "Found during CP 6.2"; acceptance: both calls carry a context timeout with a named failure)
- [new] **The unproven out-of-range branch of the field helpers** (CP 6.3b). It is unreachable on every trapping lane and unproven, because CBMC builds only valid pairs; a proven `t_bits_args_ok` predicate would make it checkable without weakening the slice.  (why: an unreachable-and-unproven branch is where a later refactor hides a bug; source: `docs/v0.4.0/STATE.md` "Found during CP 6.2"; acceptance: `t_bits_args_ok` is proven total, the helpers assert it, and the formal harness covers at least one invalid pair)
- [amend] Candidate-scope item 6 also states the amendment-retry hygiene CP 6.2 learned: roll back a failed attempt's lock (`git checkout` the lock, drop the last state entry) and amend once with the finished change, so a checkpoint never spends two.  (why: `t_rtmath` reached 7 of 7 with CP 6.11, so its next change needs a new budget or the split; source: `docs/v0.4.0/STATE.md` "Found during CP 6.2"; acceptance: the guidance is in the agent-facing doc and every spend in the state record names one reason)
- [amend] Candidate-scope item 1 also carries the other half of the CP 6.2 Docker finding: never run `make image` beside another Docker job, and tag the older image when a run needs one.  (why: label-scoped reaping fixes the cleanup, but a concurrent `make image` still replaces the tag a running job started from; source: `docs/v0.4.0/STATE.md` "Found during CP 6.2"; acceptance: one line in the bench-script docs, and a run started before an image rebuild finishes against the tag it started from)
- [amend] Exit criteria: add "no gate reports `skipped` without a recorded reason, and no gate or test subprocess runs unbounded".  (why: the CP 6.1 and CP 6.3c defects are process-shaped, so only an exit criterion keeps them closed; acceptance: both items above closed with their fixtures)

## Proposals from the verification-cost research (2026-12-08; not locked, for the grill-me)

Drafted by DeepSeek from CP 6.4 (multiplier equivalence out of reach of the formal budget; most of the lost time went to *finding* a provable scope, not to the gate) and from a study of Dijkstra's method (derive program and proof together instead of searching for a proof afterwards). Full memos are private research notes. Andrew's priority (2026-12-08): verification must get fast enough for rapid iteration.

- [new] **Proof-cost budget and per-harness timing ledger.** Each formal harness records its wall time per run; a harness over its budget, `max(floor, k × recorded)` with the floor and k set in the grill-me (proposed: 10 s and 2), fails with a named rule instead of eating the global `TARTARUS_FORMAL_TIMEOUT`, and the report says which method settled each property.  (acceptance: a harness slowed past its budget fails with the rule id and its ledger entry; the ledger covers every harness of every core)
- [new] **Same-structure reference rule for equivalence harnesses.** A reference that computes with a different algorithm than the target (16-bit-limb reference against an 8-bit-limb multiplier) is a miter SAT cannot close; equivalence harnesses compare against a reference with the target's own decomposition, plus separate small proofs that the decomposition is right.  (acceptance: a lint or review check flags a different-structure equivalence harness; `core/t_u64` mul proof re-expressed under the rule at no more wall time)
- [new] **Exploratory proofs run off the inner loop.** Scope-finding equivalence attempts move to a nightly-only budget so the inner loop only runs harnesses already known to finish. A harness is exploratory when its manifest entry says so (`"exploratory": true`) or when it has no ledger entry yet.  (acceptance: inner-loop L5 runs only ledgered harnesses; exploratory ones run nightly under their own bound, recorded in the nightly report)
- [new] **Function size caps follow the tier, strictest first.** Tier 0 allows 120 logical lines per function (`T-L1-FUNC-LEN` in `internal/diag/rules.go`: "Function exceeds 120 logical lines") while the `foreign_quarantine` shell is capped at 40 logical lines by default, hard ceiling 60 (same file); the strictest tier should carry the smallest intellectual-manageability budget. Proposed Tier 0 caps: 60 logical lines, complexity 10, nesting 3, each strictly tighter than today's, printed as a per-core table before and after.  (acceptance: the current cores' largest functions are measured first; the new caps hold on every core, or each excess is a named debt row with a target release, and no zero-penalty bench regresses outside its A/A band)
- [new] **Three-valued verdicts and the settling method.** Every gate result is `proved`, `refuted` or `not_checked(reason)`; a pass that checked nothing is never `proved` (generalises the CP 6.1 silent-skip item above). Each formal property also records `settled_by` (which method settled it) in `assert_properties` of `schemas/report.v2.json`, so the cost ladder and the cache key have their field before v0.5.0 adds rungs.  (acceptance: every gate in a report carries one of the three, the CP 6.1 fixture shows `not_checked`, and every L5 property carries `settled_by`)
- [new] **Diagnostic prose budget.** Rule rationale and hint text get a word cap sized for an agent's context (proposed: summary ≤ 25 words, rationale ≤ 60, hint ≤ 40 plus at most 8 example lines), with mechanism detail moved to `tartarus guide`; wording is deterministic and never anthropomorphic ("the function assumes", not "the compiler thinks").  (acceptance: a table test enforces the cap across the rule registry; the longest current rationale is shortened under it)

## Proposals that prepare Horkos and the speed priority (2026-12-08; not locked, for the grill-me)

Drafted by the frontier from the 2026-12-08 Horkos and verification-cost research. v0.4.1 builds no Horkos code ("Out of scope" stands); these items make v0.5.0 measurable and let it open with implementation.

- [new] **The timing ledger is the Horkos baseline.** After per-harness unwind (next item) lands, regenerate and freeze the per-harness L5 wall times (all cores, all harnesses) as `docs/bench/l5-baseline.json`. v0.5.0's speed exit is stated per rung against this file, so it must exist before Horkos lands.  (acceptance: the file lists every formal harness of every core with wall time and settling method, regenerated by one script)
- [new] **Per-harness unwind.** `cbmc_unwind` is one number per slice today (`core/t_u64/tartarus.json` uses 66 for all four harnesses). Let each harness carry its own bound, defaulting to the slice value.  (why: the cheapest measured lever on L5 time, and a precondition for honest per-harness budgets; acceptance: the `t_u64` harnesses take their own bounds and the ledger shows the change)
- [new] **Horkos behavioural spec written ahead, kept private.** The behavioural spec for Z1–Z6 is written during v0.4.1 and kept outside the public tree.  (why: v0.5.0 then opens with implementation instead of spec work; acceptance: one behavioural example per obligation kind, and a fresh implementation session can start from it cold)
- [new] **Abstract carrier decided and dry-run.** Settle where abstracts live in Tier 0 (recommended: structured comments on header prototypes, under the contract lock) and add one hand-written abstract to one existing core as a lint-inert comment, proving it survives every L1 gate and the export unchanged.  (acceptance: all gates green with the comment present; exported headers carry it verbatim or strip it by a recorded rule)
- [moved to v0.4.0, CP 7.17a, 2026-12-11] **Per-harness L5 cache grain, pulled forward?** *Andrew pulled it forward in the CP 7.17a grill-me (Q1, `docs/v0.4.0/research/cp7.17a-speed_decisions.md`): a per-program proof store keyed on the staged inputs, flags, unwind, formal timeout, image ID and prover version, replaying the raw prover output so the API-boundary assert records are recomputed, not lost; it is no longer an m5 item. v0.5.0 keeps the engine-neutral key shape (prover name and version are fields).* Original note: A verdict cache already exists (`internal/gates/cache.go`), but it is keyed per slice and gate on the whole tree digest, so any edit re-runs every formal harness of the slice. Keying L5 per harness (harness file and the sources it reaches, its unwind, engine version, options, toolchain, image) makes an unchanged harness free. It is not a gate. Recommendation: yes, L5 only, keyed with the fields listed here; v0.5.0 then fixes the full key shape (adding per-function Horkos verdicts) and v0.5.1 adds grains, never fields. If declined, the per-harness grain moves to v0.5.1 with the harness concurrency work. **Update 2026-12-10:** the harness concurrency, sandbox resources, reachability skip and `check --no-formal` moved into v0.4.0 as CP 7.12a (Andrew's ruling, `docs/v0.4.0/STATE.md`); it cut the L5 sum over the cores from 924 s to 467 s, so the baseline frozen here is measured after that win. This cache item stays here. Hazard found by the CP 7.12 seam map: `hotAssertRecords` reads `AssertProperties`, so a replayed program must carry its rows, or proven sites become `not_instantiated`.
- [new] **Re-measure the multiplier frontier before planning on it.** CP 6.4's "about 4 symbolic bits per operand" is one afternoon's extrapolation. Run 32×k equivalence for k = 1..8 under a recorded protocol (same image, pinned CPUs, one job at a time) and record the curve.  (why: the v0.5.0 ladder and the twins design both rest on this limit; acceptance: the curve is in its own file, `docs/bench/l5-multiplier-curve.json`, so the baseline keeps one schema)
- [new] **Per-function claim schema, data only.** The manifest gains a `claims` shape (per function: `requires`, `ensures`, `loops[]`) and a schema test; nothing reads it yet. This is the slot Horkos abstracts and the derivation-first template fill in v0.5.0.  (acceptance: the schema validates one hand-written claim on one core and rejects a malformed one; no gate changes)

### Scope reconciliation (2026-12-08)

- *Decided (Andrew, 2026-12-08):* **"No new gates" was never a rule.** Holding gates back has been pragmatism, and goals such as the freestanding 16-bit real-mode lane are gates. The axiom-8 items above (silent skip, proof budget, equivalence structure, prose cap, tier caps) are in scope on their merits; the grill-me weighs each on cost and on v0.4.1's size as a cleanup release.
- [amend] The scoreboard question (open question 2) is answered by the roadmap: from v0.6.1 a regressed row blocks; until then rows report, and v0.5.0's "handholding no worse than v0.4.1" is the one row that blocks early, because it guards the Horkos diagnostics. Two later texts disagree and the grill-me settles it: the roadmap's handholding audit makes the write-loop benchmark a blocking row from v0.5.0, and the 2026-12-09 refinement recommends reporting until v0.6.0. The size-attribution item's "failing row" above is part of the same question.

## Proposals from the CP 6.5–7.13 findings (2026-12-10; not locked, for the grill-me)

Collected on 2026-12-10 from `docs/v0.4.0/STATE.md` "Notes for later" (the "Found during CP …" sections named in each item), from the 2026-12-09 refinement input, and from a DeepSeek cross-check of the notes against this draft. None of these was in the draft before. v0.4.0 is still being built, so each item is checked against the tree again when the session is prepared: some will be done or overtaken by then. Items that need a decision from Andrew are also questions in `docs/v0.4.1/grill_me_questions.md`.

**Gate truth (a verdict that is wrong, or that costs an agent a retry it did not earn)**
- [new] **A site counts as proven only where a coverage run reaches it** (CP 6.8, CP 7.12a). CBMC lists an assertion it never reaches as SUCCESS, so L5 credits ordinary `t_assert` sites from programs that cannot reach them; only hot-assert proofs run `--cover assertion` today.  (acceptance: a fixture with an unreachable site reports it `not_checked`, never `pass`)
- [new] **An infrastructure failure does not spend a retry** (CP 7.12a). An out-of-memory kill or a setup fault counts as an attempt today.  (acceptance: a fixture whose only failing diagnostic is `infrastructure` leaves the attempt and repeat counters unchanged)
- [new] **A killed prover says so** (CP 6.11). An out-of-memory kill in the L5 sandbox reads "VERIFICATION FAILED" with no property.  (acceptance: the report names the signal and says "killed, likely out of memory"; it is `not_checked`, not `refuted`)
- [new] **Timing gates run in their own step** (CP 6.11). Ratio tests inside `go test ./...` flake when Docker jobs share the machine.  (acceptance: the timing tests run alone in `make` and in CI, and the plain suite no longer contains them)
- [question] **TySan reports a false alias on a global struct that holds an array** (CP 7.12) **or another struct** (CP 9.14). Report it to the tool's maintainers, then skip TySan for such objects or document it.
- [new] **The lint emits no hint; the registry fills every hint** (CP 7.7), so a hint change is one edit in one place instead of a C++ edit plus an image rebuild.
- [new] **A CBMC float-model self-test in `tartarus doctor`** (CP 6.10b): the tool's result against hardware on a fixed vector set, since a float proof is only as good as the tool's float model. Reporting the finding upstream needs Andrew's go-ahead.
- [new] **Lint the export** (CP 6.8): the exported copy is not a slice, so L1 never runs on it.
- [new] **`tartarus-lint` checks C++ `new` and `delete` under the memory policy** (CP 7.1); today only the C `malloc` family is covered.
- [new] **A lint rule for an assert on a compile-time constant** (CP 7.12): Open Watcom turns it into `W201 Unreachable code` on L2-dos, so the finding arrives one layer late. (added at the grill-me refresh, 2026-12-10)
- [new] **Rehearsal hygiene becomes a standing rule** (CP 7.10, CP 7.3): scratch copy, named containers removed by name, and L5 timed in the rehearsal before an amendment is spent. (added at the grill-me refresh, 2026-12-10)

**Proof cost**
- [new] **Per-loop unwind bounds, or one CBMC run per proof function** (CP 7.3, CP 7.12a), so one slow loop does not set the whole slice's bound. Extends the per-harness unwind item above.
- [new] **Symbolic inputs for pointers, structs and module state** (CP 6.8). Exports with pointer parameters make every site they reach `not_checked` today.  (v0.4.1 or Horkos)
- [new] **The `t_u64` leftovers as one amendment** (CP 6.4, CP 6.5): a home for `t_nondet_u64`, a hardened `sym64`, the `sizeof(t_u32) == 4U` check (every lane types header already asserts it, `include/tartarus_types.h:36`, so this is covered unless grill-me question B1 changes that assert) and the native compare assert. The `T-L1-U64-OPAQUE` name-matching gaps and the merge of L5 backend variants change a gate's identity and are proposed for v0.5.0.

**Tools an agent needs (axiom 8g: friction the frontier agent met while building v0.4.0)**
- *[Moved past v0.6.0, in C, by Rev 8.3 Q9.]* [new] **`tartarus relock <slice>`** (CP 6.10a). Re-locking a core slice is a hand-run dance today: copy the slice, stub the sources, run the contract phase, copy the lock back. The generated-only variant (lock from a stub, then `gen --force` re-pins) is undocumented (CP 7.11).
- *[Moved past v0.6.0, in C, by Rev 8.3 Q9.]* [new] **`tartarus mutate`** (CP 7.6). L5 mutation testing of a generated slice needs a scratch copy, a stub lock and one `check --only L5-cbmc --no-cache` per mutant.
- [new] **`gen container` refuses a `--name` that does not start with the slice's name** (CP 7.11), so the one-slice-one-prefix rule is met at generation time, not at L1.
- [new] **Two packed pools, or two packed lists, in one slice** (CP 9.13k). Their private names (`pool_nil`, `list_nil`) are the same in every packed instance, so L1 refuses the second one (Cppcheck's report for guideline 5.9). The wide form already starts its private names with the container's name (`internal/gen/handle.go`), as `map` does. The way out is the same for the packed form; it changes the bytes of every packed instance, so it needs one amendment of `t_pool`, `t_list` and every slice that has one. Until then: one packed pool and one packed list for each slice, or `--handle wide` for the second. The same amendment takes over three sentences that the wide header has and the packed one lacks: drop every iterator from before an `init` too (a space set up again starts its epoch at 0), `EPOCH_LIMIT` is checked before `FULL`, and a stale `put`, `free` or `get_write` can mark a page DIRTY. Until then `docs/handles.md` says the first one for both forms. And it gives the wide pool and list their own pair for `L4-spill` (one resident frame against all of them), for which the `spill` block of a manifest takes more than one pair; until then `TestSpillBackedWide` runs them against a resident twin, on the host alone.
- [new] **One shared line-wrapper and test for every generated container kind** (CP 7.8, CP 7.11): `map` and `sb` wrap to the lint's 100 columns, `vec` and `pool` do not.
- [new] **The amendment count lives in the lock** (CP 6.11). `.tartarus-state.json` is git-ignored, so a fresh clone shows 0 spent.
- [new] **A helper that re-syncs the recorded own-findings list** after line numbers move (CP 6.10c).
- [new] **One compile-command builder per driver** (CP 6.10), so a new compile site cannot miss `-ffp-contract=off` or a lane flag.
- *[Moved past v0.6.0, in C, by Rev 8.3 Q9.]* [new] **`gen pool` and `gen container` take `--type-header`** (CP 7.5, CP 7.6), so a struct record type gets its header included. (added at the grill-me refresh, 2026-12-10)

**The 7.13a selection model, carried through** (STATE "v0.4.1 candidates from the CP 7.13 ruling")
- [new] The harness runtime selections (sync backend, cycle sources, runtime assembly, `t_rt_halt`, the CBMC OS model) move onto the lane facts.
- [new] The export ships only the lane's own assembly.
- [new] The gate-to-lane mapping may differ per function once `os_decl` facts are per lane.
- [new] The `.S` and wrapper boilerplate for later OS functions is generated from the same table.

**Fuzz and test hygiene**
- [new] Fuzz generators seed the exact limit texts (±1) and an alphabet with every special byte class (CP 7.10, CP 7.9); small choices use the high bits of the generator, because the low bits cycle (CP 7.4, `fuzz_t_arena.c`).
- [new] Container tests include a non-power-of-two instance (CP 7.8): a mask hid a generator bug at 13 pages.
- [new] `restrict` is placed from the AST, not lexically after `*` (CP 6.7); the export's runtime section includes `t_ranges_disjoint`; the three host-compile tests take their include directory from the lane registry.

**Small decisions** (each is a question in `docs/v0.4.1/grill_me_questions.md`)
- **Decided (Andrew, 2026-12-10, grill-me B7):** `memory` gains a fourth value, `heap`, allowed in Tiers 1 to 3 and for adopted code only; Tier 0 refuses it. The schema, validator and lint policy land in v0.4.1. Formerly a [question]: today every tier accepts only `no_alloc`, `static` or `paged`.
- **Decided (Andrew, 2026-12-10, grill-me B8):** `size_budget` covers the 32-bit DOS binary as its own row, after the lane-tier rule lands, as a reported row (A6). Sizes from the opt-in `cl2000` lane are not budgeted. Formerly a [question].
- **Decided (Andrew, 2026-12-10, grill-me B8):** strict trap ordering becomes a port-kit rule for every bare lane; LEON3's crt0 gains an "enable traps" entry callable from C, and a port-kit test checks the order per lane. Formerly a [question]: it grows the port kit. [**Changed (Andrew, 2026-12-17, assembly ruling A3):** LEON3's crt0 is regenerated by the startup generator; the entry stays.]
- **Decided (Andrew, 2026-12-10, grill-me B8):** a manifest may declare an expected instruction count per operation and lane, and exceeding it fails the gate. Opt-in, in v0.4.1; it is an author's contract, so A6's report-only rule does not apply. Formerly a [question].
- **Decided (Andrew, 2026-12-10, grill-me B8):** dropped, not asked. There is no manifest `api_prefixes` list: one slice, one prefix, and slices are split instead. The 2026-12-09 proposal is retired.

## Proposals from the CP 7.13 risk review (2026-12-10; settled 2026-12-11)

Andrew asked to settle the two risks of the CP 7.13 report before CP 7.14 (decision log `docs/v0.4.0/research/cp7.13-risks_decisions.md`; research and spike notes `~/Work/.research/sparc-os-gate/`). **Settled 2026-12-11 (Q1–Q9):** most of this moved into v0.4.0 as CP 7.13c (sanitizer hooks around thunks), 7.13d (`L3-kernel`: a self-built sun4u SPARC kernel and a native i386 kernel, admitted per kernel ABI) and 7.13e (a sparc64 lane, against the v0.4.1 recommendation); the items below are kept as the record of what was proposed. **What stays for v0.4.1:**
- [new] **Native 32-bit LEON Linux spike (Q5).** A kernel row on `qemu-system-sparc -M leon3_generic` (Gaisler's `mklinuximg` loader; a reported mismatch between the machine's address layout and the kernel's), admitted by the Q2 rule if it boots. It would check the native 32-bit kernel's system-call entry and signal frames (`signal_32.c`), which the sun4u compatibility path does not run, and is what LEON Linux users run.

The proposals as written before the grill-me:
- [new] **Real-kernel run lanes (Andrew wants SPARC OS coverage, for the owned libc).** QEMU user mode re-implements each guest's Linux system calls, signal frames and futex on the host kernel, so `sparc-user` checks our SPARC thunks only against QEMU's model of SPARC Linux; x86_64 and i386 programs run on a real kernel (the host's). Proposal: one table-driven runner boots a pinned kernel under stock `qemu-system-*` with an initramfs of the slice's test programs and a small harness init, reads `T_KERNEL_EXIT:<program>:<status>` and `T_DIFF:` lines from the serial console, and powers off. A lane is a row (kernel image and hash, QEMU machine line, console, boot timeout), never new gate code; one boot runs every program of a slice.
- [new] **Admission rule, so kernels do not multiply (Andrew's concern, 2026-12-10).** The cost unit is one kernel ABI per CPU family, never a thunk or a function: a new OS function is a `syscalls.tbl` row and adds no gate. A lane gets a real kernel only if it ships our own system-call code (thunks today, `tplibc-hosted` later) and no other lane already runs that ABI on a real kernel; reach targets (RTEMS, VxWorks, other kernels) stay port-kit work under axiom 10.
- [new] **Kernels built by us from a pinned kernel.org long-term release**, verified against kernel.org's signed `sha256sums.asc` (autosigner key B886 8C80 BA62 A1FF FAF5 FDA9 632D 3A06 589D A6B1), with a minimal config per lane, in a builder stage of the image (`make`, `bc` and `xz` are not in the image today). Pre-built kernels exist (Debian ports sparc64 7.3.8, Alpine x86 7.3.7; Debian 13 has no i386 kernel) but building gives the exact config, a smaller and faster-booting kernel, and the "we run only what we build" rule. Needs a `docs/foreign-deps.json` row (GPL, run-only oracle, source pinned) and an `image-budget.json` addition; `ArchTimeout` (15 s) is too short for a boot, so the row carries its own budget.
- [new] **SPARC candidates.** (a) sparc64 kernel on `qemu-system-sparc64 -M sun4u` running our 32-bit SPARC programs through its compat layer (QEMU's most mature SPARC Linux machine; the path Debian's 32-bit SPARC userland used for years); (b) a native 32-bit LEON Linux on `leon3_generic` (Gaisler's `mklinuximg` loader, an address-layout report against QEMU's machine, uncertain); (c) sun4m: the kernel is retiring it. The image already has `qemu-system-sparc64` (sun4u, sun4v), OpenBIOS for both, and static 32-bit SPARC glibc. **Spike (2026-12-10): (a) works.** A sparc64 kernel.org 6.18.67 LTS kernel built by us (defconfig without modules, 163 s) boots on `-M sun4u` and runs the static 32-bit all-thunk `core/t_os` trace through the real kernel's 32-bit system-call path: `os_trace_mismatches=0`, exit 3, power-down, 6 s wall (about 5 s of boot); the same boot also runs a 64-bit SPARC program (7 s for both).
- [new] **i386 candidates.** (a) run natively in the container on the host kernel's 32-bit entry (needs only the 32-bit libgcc in the image; host-dependent: some kernels disable 32-bit support, and the kernel is not in the verdict cache key); (b) boot a pinned native i386 kernel on the same runner (deterministic, tests the native 32-bit entry). Today no gate runs an i386 program at all: the image cannot link `-m32`. **Spike (2026-12-10): both work.** A native i386 6.18.67 kernel built by us (253 s) boots under `qemu-system-i386` and runs the i386 all-thunk trace (mismatches 0, exit 3) in 3 s wall; the same trace also passes natively on the host kernel in the container.
- [new] **A sparc64 (LP64 big-endian) hosted lane is nearly free:** `sparc64-linux-gnu-gcc` 64-bit, 64-bit SPARC glibc (`/usr/sparc64-linux-gnu/lib64`) and `qemu-sparc64` are all in the image, and the same sun4u kernel would run it. It fills the empty big-endian 64-bit cell for hosted code with strict alignment, which the roadmap's wave 2 plans to fill with `L3-aarch64be-bare`. [**Dropped (Andrew, 2026-12-23):** that lane is not built.]
- [new] **Long-term reuse.** The runner is the owned libc's system-call oracle (process start, signal trampolines, futex) and the seed of OlympOS's boot-and-test harness.

### Triage, so v0.4.1 stays a cleanup release (2026-12-08; recommendation for the grill-me)

The draft carried about 40 items when this cut was written; the CP 6.5–7.13 section above adds about 30, not yet triaged. Recommended cut:
- **Must (trust and baselines):** the CP 5.10 gate defects; silent `skipped` fails; three-valued verdicts with `settled_by`; bounded subprocesses; label-scoped reaping; per-harness unwind, then the frozen L5 baseline; the multiplier-frontier re-measurement; the export's generated runtime section with its golden checks; TartarusBench v1 baseline.
- **Should:** runtime split and amendment formula; size attribution in `tartarus audit`; proof budgets; ~~per-harness cache grain~~ (done in v0.4.0 CP 7.17a); the analyzer `noreturn` contract; escalation reports; claim schema (data only); the abstract-carrier dry run; the Horkos behavioural spec (kept private).
- **Could, all in v0.4.1 now (grill-me A1):** tier caps, prose budget, same-structure rule, exploratory-proof split, the remaining CP 6.x polish. Nothing moves to v0.5.0 by default.

## Domain-coverage gaps (Andrew's question, 2026-12-10; not locked, for the follow-up pass)

Andrew asked whether Tartarus covers high-performance computing, operating-system development, filesystem development and the other hardest C domains. DeepSeek audited every planning doc (spot-checked; full text in `~/Work/.research/tartarus-domain-coverage/`). Already planned and kept: HPC (M5 performance gates, M9 threads and atomics, M12 SIMD `.S`, NEON, MPI and the GPU map lane, `examples/hpc_fir_filter`), bare-metal OS basics (12.20 RISC-V virt, 12.14–12.21 linker scripts, MMIO and fixmap windows, 9.22–9.23 ISR rules, `examples/kernel_frames`, the v0.6.0 microkernel proof of concept), crypto zeroization and the B15 constant-time gate, fuzzing (10.10, 10.11, 13.22), bit-exact DSP (12.22–12.25), sockets (7.17). Andrew chose to list the gaps here so the plan pack cannot miss them; which become cards, and in which release, is decided at the follow-up pass.

- [new] **Filesystems:** no block-device layer, journal, `fsync` ordering or on-disk format work anywhere; nearest are `t_page`, `t_spill` and v0.7.0 `L4-crash` over spill and VFS state.
- [new] **Power-fail and flash/NVM:** no torn-write model, atomic persistent-record update, wear levelling, bad blocks or brown-out in any release; v0.7.0's crash model (power loss at every write, or sampled) is still open.
- [new] **DMA and cache coherency:** no checkpoint; `t_mmio`'s barrier sentence (12.15) has no detector, rule or negative fixture, and register endianness is never gated.
- [new] **Real-time and certification evidence:** no WCET method or interrupt-latency budget; no DO-178C, ISO 26262 or IEC 61508 evidence path (MISRA C:2025 is the only standard; v0.7.0 MC/DC is a quality floor on host code).
- [new] **Storage engines:** no write-ahead log, durable write ordering or ordered index (B-tree, LSM); `t_map` is a hash map with no recovery story.
- [new] **Binary hardening:** no stack-protector, `_FORTIFY_SOURCE`, CFI, RELRO or PIE audit; no format-string misuse rule; no static signed-overflow rule beyond `T-L1-DIV-INT-MIN` (the sanitizers and CBMC catch overflow at run and proof time).
- [new] **HPC depth:** no BLAS-class or cache-aware kernels, no parallel-scaling benchmark (bench gates are per symbol).
- [new] **OS depth:** no MMU or page-table management beyond the Sv39 PTE codec, no scheduler, no driver model or DMA ownership protocol, no boot loader.
- [new] **Networking depth:** no packet or PDU parser, TCP state machine or buffer-ownership contract; 7.17 stops at a loopback echo.
- [new] **Runtimes:** no garbage collector, bytecode VM or W^X policy for generated code (the static and paged memory design makes GC unstated rather than excluded).

## The standard library's scope (Andrew's question, 2026-12-12; not locked, for the follow-up pass)

Andrew asked whether adding domain after domain (HPC, OS development, filesystems, and next perhaps networking or concurrency) would fill the Tartarus standard library with "primitive spam", and what else is needed as a primitive. Research note (private): `~/Work/.research/tartarus-domain-coverage/stdlib-primitive-scope-2026-12-12.md`; inventory by DeepSeek d0f83df391, citations spot-checked. Questions: `grill_me_questions.md` Part E.

**Terms.** A *slice* is one locked, verified C89 module. A *primitive* is a slice every field needs and that is easy to get wrong in C (64-bit arithmetic without helpers, bit-exact floating point, atomics, byte order, the OS boundary). A *domain* (HPC, filesystems, networking) is served by four things: primitives, gates that prove the domain's correctness (a crash model, WCET, DMA rules), a *kit* (a domain stack such as a TCP state machine or a journal, built on the library in its own `tartarus-*` repo; the standalone mirrors `tartarus-json` and `tartarus-sha256` show the repo pattern exists, though no kit does yet) and a reference build in `examples/`. Most of the 2026-12-10 domain gaps above are gates and kits, not slices.

**Cost of a slice.** Every slice runs on every lane through every gate: CP 7.16 measured `make dogfood` at 579 s for 19 slices (about 30 s each), and v0.4.0 plans about 20 more. Each also carries proofs, an amendment budget, a review attestation, lane twins and golden selection rows. Guards today: one slice, one prefix; split rather than raise; the strictness ladder; the subsumption ruling (`t_extmem` folded into `t_page`). Planned for v0.4.1 (A9): one function per translation unit with a used-symbol link, so unused code costs nothing at run time. No written rule says what qualifies as a slice.

**Proposed admission test (Part E1).** A standard-library slice meets all three: (1) **cross-cutting**: at least two domains need it, or it replaces a C library facility Tier 0 bans; (2) **hard edge**: it sits where C or the machine trips people up (undefined behaviour, width, rounding, memory ordering, the OS); (3) **small and policy-free**: one header, no policy a user would want to tune.

**The v0.4.0 slices against the test** (agent's reading; "internal" means the harness needs it and users do not):

| Slice | 1 cross-cutting | 2 hard edge | 3 small, no policy | Reading |
| :- | :- | :- | :- | :- |
| `t_u64` | yes | yes (no 64-bit type, no compiler helpers) | yes | primitive |
| `t_f64` | yes | yes (x87 double rounding) | yes | primitive |
| `t_fixed` | yes (DSP, control, audio) | yes (saturation, rounding) | yes | primitive |
| `t_rtmath` | yes | yes | no (wrapping, rotate, wire, compensated sum in one) | primitive once split into `t_wire`/`t_bits` (decided A9); where the compensated sum goes is open |
| `t_arena` | yes | yes (lifetimes, alignment) | yes | primitive |
| `t_page` | yes | yes | mostly (pins and epochs are mechanism; eviction is policy) | primitive; keep policy in `t_spill` |
| `t_pool`, `t_vec` | yes | yes (bounds, stale handles) | yes | primitive |
| `t_map` | yes | yes | mostly (hash and load factor fixed) | primitive |
| `t_str`, `t_sb`, `t_fmt` | yes (replace `string.h`, `printf`) | yes | yes | primitive |
| `t_json` | yes (config, protocols, tooling) | yes (classic parser bugs) | yes | primitive; first of a codec family, so siblings are E3 |
| `t_os` | yes | yes | yes per function family | primitive (the OS boundary) |
| `t_sha256` | yes (integrity, locks) | yes (constant-time compare) | yes | primitive; first of an algorithm family, so siblings are E3 |
| `t_lock`, `t_pcheck`, `t_cscan`, `t_diff` | no | n/a | n/a | internal (E2) |
| planned `t_const` | no | n/a | n/a | internal |
| planned `t_spill` | yes | yes | no (lane policy) | primitive mechanism plus a policy record; fine as planned |
| planned `t_host` | yes (replaces stdio, time) | yes | yes | primitive |
| planned `t_opt` | yes (every tool) | weak | yes | borderline: replaces non-C89 `getopt`; keep |
| planned `t_topo` | weak | no | yes | internal or kit (E4) |
| planned `t_ring`, `t_list` | yes | yes (publication order, dangling links) | yes | primitive |
| planned `t_sort` | yes (replaces `qsort`, `bsearch`) | yes (recursion, comparator UB) | yes | primitive |
| planned `t_prng` | yes (replaces `rand`) | yes | yes | primitive |
| planned `t_atomic_u32`, `t_spinlock`/`t_irq`, `t_threads`, `t_ctx` | yes | yes (the hardest edges) | yes | primitive |
| planned `t_os` threads/NUMA, MPI | yes / HPC only | yes | yes | OS boundary; the MPI adapter is a lane record, arguably kit (E4) |
| planned `kt_step` | HPC only | yes | n/a | a lane subset and gate, not a library slice |
| planned `t_lower`, `t_cpp` | no | n/a | n/a | internal (front end) |
| `tplibc-*` | n/a | n/a | n/a | its own product (the owned libc), not `t_*` |

v0.4.0 stays the course: no answer changes a v0.4.0 card, so E2 and E4 decide labels and future homes, not the v0.4.0 cards themselves.

**Primitives that pass the test and are not planned** (candidates for E7, agent's judgement):
1. Checked integer arithmetic (add, subtract, multiply reporting overflow, as C23's `ckd_*`), every width. Every domain; signed overflow is C's classic trap. Nothing in `core/` today.
2. CRC and checksums (CRC-32, CRC-32C, Adler/Fletcher): filesystems, networking, storage, firmware.
3. UTF-8 validate, decode, encode: JSON, command lines, networking, file names.
4. Durable-write calls in `t_os`: `fsync`/`fdatasync`, `rename`, directory sync, `pread`/`pwrite`. The one thing filesystems and storage need from the OS boundary that the plan lacks.
5. Priority queue (binary heap) and bitset: schedulers, event loops, allocators, graphs.
6. Elementary math, staged: `sqrt` first (IEEE requires it correctly rounded), then exp, log and trig with a stated error bound. HPC, DSP, graphics; large, its own slice family after `t_f64`.
7. OS-supplied cryptographic randomness (`getrandom`) beside the non-crypto `t_prng`.
8. Calendar time (days from civil date, UTC breakdown): logs, filesystems, protocols.
9. Our own sleeping mutex, on `t_atomic` with `t_os_wait` and `t_os_notify` (added 2026-12-23, question E12). Today `t_mutex_t` wraps the system's pthread mutex, and on lanes with one thread it is a checked flag.
10. RCU (read-copy-update) or another way to free memory that readers without a lock may still use: kernels, tables that are mostly read (added 2026-12-23, question E12). The publishing half exists (`t_atomic` release and acquire, on a 32-bit word, so an index and not a 64-bit pointer). Missing: knowing that every earlier reader is done, which a kernel usually learns from its scheduler, and a scheduler is in no card (`docs/research/olympos-poc-inputs.md`). It needs `lane:litmus` for its order.
11. Semaphore and read-write lock, on the same calls as 9 (added 2026-12-23, question E12). In no plan before. The hard part is fairness: a writer that waits for ever, a wake-up that goes to nobody.
12. Work handed from an interrupt handler to a thread, the "bottom half" (added 2026-12-23, question E12). `t_ring` can carry it from one producer to one consumer, and CP 9.23 forbids a handler to block; the piece that queues the work and wakes the thread is in no plan.

**Kernel topics against the plan** (from an overview of kernel programming that Andrew sent, 2026-12-23; not locked):

| Topic | Built or planned | In no card |
| :- | :- | :- |
| Atomic operations, barriers | `t_atomic` (32 bits, with a full fence); `lane:litmus` and `gate:L4-weak-order` in v0.4.1 | A 64-bit or pointer-size word |
| Mutex, semaphore, read-write lock, RCU | `t_mutex_t` over the system's own | Candidates 9, 10 and 11 |
| Interrupt context | CP 9.22 (what a handler shares), 9.23 (what it may call, its stack), 12.16 (real interrupt masks) | - |
| Top and bottom halves | `t_ring`, `t_threads` | Candidate 12 |
| Preemption | CP 9.14 switches between threads that agree to it; `t_spinlock_lock_irq` keeps interrupts off while a lock is held | A switch at any instruction, a timer, a scheduler |
| Virtual memory, page tables | CP 13.3: a page-frame allocator and the page-table entries | An address space |
| Kernel and user space, system calls | `t_os` makes Linux's calls; CP 12.20 boots a riscv64 machine | User mode, memory protection, our own system-call entry |
| DMA | The rule for register order and barriers in v0.4.1 | Who owns a buffer while the device uses it, cache flushes, contiguous memory ("DMA and cache coherency" and "OS depth" above) |
| Ring buffer | `t_ring`: one producer, one consumer, no lock | Several producers, as a kernel log or a queue between processors needs; today they share a lock around it |
| Scheduler | Candidate 5 (priority queue, bitset) is what one is built from; `t_threads` on a host | The scheduler itself |
| Choosing a lock | CP 9.23: an interrupt handler never blocks, takes no mutex, and a spinlock only with interrupts off; nothing blocks while a spinlock is held | - |
| Slab allocator | `t_pool` (objects of one size, with checked handles) on the frames of CP 13.3 | A cache for each processor, needed only with several |

Candidates 9 to 12 are library primitives. Preemption, address spaces, user mode and system-call entry are the OlympOS proof of concept itself (`docs/research/olympos-poc-inputs.md`) and wait for its grill-me. The DMA row is mostly a gate: a model of buffer ownership with a failing example.

**Blocking while a spinlock is held** had no rule and no class. CP 9.23 finds it now, and teaches the deadlock rules spinlocks, which they did not follow either (Andrew, 2026-12-23). `t_page_shared` holds its spinlock across spill I/O on purpose; it declares an exception, signed in that card, until it can use a sleeping mutex (candidate 9).

**Not primitives (kits or gates):** TCP/IP, HTTP, DNS, filesystems, journals, B-trees and LSM trees, compression, AES and TLS, garbage collectors and bytecode VMs. *Regex left this list with Rev 8.3 Q14 (2026-12-12): its automaton core and build-time scanner generator are library work in this release (see "Rev 8.3 changes"); regex is a library plus a generator, never syntax.*

## Proposals from the CP 7.13c–7.16 findings (2026-12-12; not locked, for the follow-up pass)

Pointers only; each item's text is in `docs/v0.4.0/STATE.md` under the named section. The full refresh (§2 step 1 of the question list) still reads every "Found during" section at the M14 close.

- **`amend` guards** ("Found during CP 7.16" (c)): refuse an amendment while the 4.2 review attestation is stale or L1 has not passed on the amended files. Both ordering mistakes of CP 7.16 would have been caught; joins the A7 agent tools.
- **A semantic model for `regop` rows** (7.16 (a)): a generated C model of each register read and write that CBMC uses instead of havoc; the seed of "machine sequences as modelled declarations" (private Ambrosia research, 04).
- **A SPARC FP-environment oracle** (7.16 (b)): today only x86_64 and i386 are checked against a C library; SPARC relies on the real-kernel rows and cross-lane comparison.
- **Whole-core desktop reserve and bench CPU** ("Found during CP 7.15a" (a), (b)), and whether the reserve is on by default for other users ((c), Andrew's call).
- **ASan findings inside compiler-rt name compiler-rt's file** ("Found during CP 7.13c", gate code): `inSliceTracePath` should prefer the test frame.
- **Slimmer 32-bit kernel-lane layer** ("Found during CP 7.13d", Image): copy the 32-bit libgcc and start files from a builder stage instead of `lib32gcc-14-dev`'s ~51 MB of unused runtimes.

### Follow-up card to B13 — Audit semantic naming debt (CP 8.12, Andrew 2026-12-14)

**Decided, scope widened (Andrew, 2026-12-15):** this card is scheduled in v0.4.1, before the v0.5.1 freeze, and also covers how the library reads to an outsider: every public slice name and prefix (`t_sb`, `t_rtmath` after its A9 split, `t_pcheck`, `t_cscan`; a rename follows one slice, one prefix and the amendment rules), and a one-page map in `README.md` of the layers: `core/` primitives, internal harness slices (Part E2), domain kits (`tartarus-net`, `tartarus-fs`, `tartarus-store`, Part E5) and the libc layers (`tplibc-core`, `tplibc-hosted`, `tglibc`, which keep the standard C names). `t_os` keeps its name: it is the interface to the host OS, as `os` is in Go, Python, Rust and Zig; operating-system development is the kernel lanes' and OlympOS's domain.

**Goal.** Apply the [C identifier conventions](../identifier-naming.md) before the compatibility freeze. Keep B13's 31-character budget, measured external significance, LONGNAME guidance and recorded six-character gap. No short-name export mode.

**Starting inventory.** Compare the full-capacity outcomes in `core/t_map/t_map.h` (T_MAP_FULL), `core/t_pool/t_pool.h` (T_POOL_FULL) and `core/t_os/t_os.h` (T_OS_ERR_FULL). Classify whether each outcome is expected or an error. Review T_HOST_TOO_BIG, T_HOST_IO and T_HOST_MISSING beside T_HOST_ERR_ARGUMENT in `core/t_host/t_host.h`. These are candidates for review, not automatic violations.

**Work and evidence.**
1. Inventory public identifiers in every core header, private constants and macros, and identifiers emitted by each container, table and constant generator. Count by slice, role and generator, deduplicate generated families, and record the source, meaning, units, consumers and disposition of each ambiguous family. Reconcile the totals against manifests and generated outputs, including spill variants.
2. Review flags, error and status distinctions, count versus capacity, bounds, units, actions and queries. Assign every candidate a justified keep or a migration with owner. Preserve ABI, numeric values and published contracts. Document source changes and migration examples. Require an explicit compatibility decision before breaking a frozen name.
3. Fix confirmed debt at its source. Regenerate every affected variant, update callers, mirrors, docs and locks, and record before/after counts. Add positive and negative fixtures for each mechanically decidable check, including a longest legal generator prefix and one character over budget, confusing spellings and unrelated scopes. Use review evidence for semantic judgements.
4. **Done when** inventory covers every in-scope producer and slice, zero candidates remain unclassified, zero confirmed violations remain unresolved, and all generated names meet the budget. Verify generator reproducibility, B13 and Dir 4.5 fixtures, case sensitivity at character 31 on every supported lane including DOS16, consumer builds, full Go tests, both lints, dogfood and E2E under the standard bounded recipe. Record zero orphans.
