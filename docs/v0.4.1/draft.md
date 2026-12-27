# v0.4.1 draft plan: prove the guards, then catch every bug class

> **Preliminary (2026-12-19).** The scope is decided; the order is the agent's proposal. Andrew settles it in the follow-up grill-me when v0.4.0 closes, and the plan pack is written after that. Nothing here changes v0.4.0.
>
> - Open questions: [`grill_me_questions.md`](grill_me_questions.md). Rulings: [`grill_me_questions_decisions.md`](grill_me_questions_decisions.md).
> - Reasons and acceptance checks: [`details.md`](details.md). The "Detail" column names its section by the code in "Where the details are".
> - A name such as `gate:vacuity` is the item's id in [`docs/bug-classes.json`](../bug-classes.json), which records the bug class it catches.

## What this release is for

v0.4.0 ships the gates. v0.4.1 does three things, in this order:

1. **Trust:** prove that every guard fires, and measure where we stand (m0 to m4).
2. **Cheaper, sharper checks:** cut proof cost, give agents better tools, and push harder on the machines we already run (m5 to m8).
3. **New machines:** run Tier 0 C89 on every legal shape of machine, so that every bug class is caught before the v0.5.0 Windows C runtime pilot (m9 to m13).

The guards stay until Ambrosia can do their job, whether or not they find anything today (Andrew, 2026-12-19).

## The milestones at a glance

| Milestone | Theme | Why it sits here |
| :- | :- | :- |
| Before m0 | Plan format | Every later card is written in it |
| **m0** | Prove the guards | Every later result relies on the gates telling the truth |
| **m1** | Early answers | Small yes-or-no trials that could change the plan, before anything is built on them |
| **m2** | Runtime split and function shape | Changes code and its proofs, so it comes before the baseline |
| **m3** | Types and machine tables | Every new lane is built from these tables |
| **m4** | Baselines | Measures the code after it has settled |
| **m5** | Proof cost and behaviour checks | Judged against the m4 baseline |
| **m6** | Agent tools and a simpler process | The larger milestones after it benefit |
| **m7** | Push the machines we have | New bug classes with no new machine |
| **m8** | Library | New lanes should test the finished library |
| **m9** | New machines, ready-made emulators | The cheapest new lanes first |
| **m10** | New machines, our own simulators | Needs compilers shown to work in m1 |
| **m11** | CHERI, the BSDs and macOS | The largest tools, in their own image |
| **m12** | C semantics and front end | Kampe and the interpreter stand on it |
| **m13** | Kampe and the evaluation-order interpreter | Catches what no real machine shows |
| **m14** | Release | Full run, published numbers, sign-off |

## Before m0: the plan format

| Item | Done when | Detail |
| :- | :- | :- |
| Plan pack as structured files | One small file per card holds status, dependencies, evidence and decisions. The index, counts, done log and review page are generated, and the same input gives the same bytes. A note with no owner fails a check | GUARD 5 |

## m0: prove the guards

| Item | Done when | Detail |
| :- | :- | :- |
| Guard-fire tests | Every own rule that a tool can check has a small bad file that makes it fire. The list of rules without one only shrinks. A rule that does not fire is fixed. The MISRA rows moved to v0.4.0, CP 13.6a to 13.6e (Andrew, 2026-12-22) | GUARD 1 |
| Known holes | The sparc64 user lane runs on the core slices; 9.4 and 18.8 apply on Tiers 1 to 3; the linter's self-test rules leave the release image | GUARD 2 |
| Leak baseline of `tartarus adopt` | A leak count that a person wrote into `.tartarus-adopted.json` is no baseline: the tool that made the entry signs for it, or the count comes from a build of the last commit (`docs/v0.4.0/research/verdict-integrity-2026-12-22.md`, below row 31) | GUARD 2 |
| Completeness of the class list (`gate:class-sources`) | Every entry of the pinned CWE copy (not only those that name C), every behaviour that the C standard leaves open, every CERT C rule and every fault that we found ourselves names a class of the register, or a reason why Tier 0 cannot have it. One without either fails. A class found this way gets its catcher in this release. The first draft of the table proposes 42 classes; Andrew decides them together when this release starts (2026-12-24). An exception that reopens on a condition shows when that was last looked up | GUARD 6 |
| Same checks in C23 and C++ (`rule:c23-parity`) | A rule that ends at C17 because the guideline has no text for C23 or C++ has a twin under an id of our own there; `TestClassCatchers` covers the C++ tiers as well, and each hole that it shows is closed. About three to five checkpoints | GUARD 1 |
| Catchers that really ran | The bug-class register fails if a catcher marked `exists` did not run on a core slice in the last full run | GUARD 2 |
| Layer-skip audit (`audit:mode-aware`) | Each run samples the layers it really executes | RULINGS |
| Honest verdicts | Every result is proved, refuted or not checked with a reason, and records what settled it. No gate reports `skipped` without a recorded reason | COST, EARLY |
| Gap ledger (`rule:gap-ledger`) | Each unproven path has an owner, a release and a containment claim; a stale row fails | RULINGS |
| Gate defects left from v0.4.0 | The remaining rows of "Candidate scope" items 1 to 4 are closed, each with a regression fixture | SCOPE 1-4 |
| Retries and timeouts | An infrastructure failure spends no retry, and no gate or test subprocess runs without a bound | LATER, EARLY |
| Gaps in what is checked | Exported code is linted; C++ `new` and `delete` follow the memory policy; the analyzer knows `t_assert_fail` does not return; a sanitizer finding names our file, not the compiler's | LATER, SPLIT, LAST |
| Names of the system that slip through | A slice that declares a listed function by hand in a header of another slice is refused; code that clang cannot read is judged by the import table of its object file, against the same table (`diag.HiddenStates`) | HIDDEN 6, 7 |
| Calls that the compiler adds (`gate:added-calls`; proposed 2026-12-27) | For each lane, every call in the finished object file that the source does not name (a 64-bit division, floating point without hardware, a block copy, a stack guard) is listed with where it comes from; a new one fails until it is declared. Today only functions marked as hot are held to that (`T-L4-ASM-CALL-CLIFF`) | ADDED |
| Checks on the tools | TySan's false alias (a static struct that holds an array or another struct) has a recorded skip and fixture; `tartarus doctor` tests CBMC's float model against hardware | LATER, NEW |
| Process cost, first measurement | The cost of closing a card is recorded, to compare at m14 | GUARD 4 |

## m1: early answers

Each trial is small and ends in yes or no. A "no" comes back to Andrew before its milestone starts.

| Trial | Question it answers | For | Detail |
| :- | :- | :- | :- |
| Darling host safety (first part of `probe:darling`) | Does it run our macOS programs with no privileged container and no host setting changed? | m11 | RULINGS |
| CHERI tool size | Do both toolchains fit the image limit? | m11 | CHERI |
| ARMv5 emulator | Does it rotate misaligned loads as the real CPU does? | m9 | RULINGS |
| C3x compiler | Does an old GCC with the `c4x` back end build and compile a Tier 0 slice? | m10 | DSP |
| SHARC compiler | Does `g21k` build and compile a Tier 0 slice? | m10 | DSP |
| C2000 compiler | Does Andrew accept TI's licence, and does `cl2000` compile a slice? | m10 | NEW |
| Kampe tax (`test:kampe-tax`) | What does code that is safe on every legal machine cost on GCC and Watcom? | m8, m13 | RULINGS |

## m2: runtime split and function shape

| Item | Done when | Detail |
| :- | :- | :- |
| Runtime split (A9) | `t_rtmath`, `t_wire` and `t_bits` are separate slices, one function per translation unit, each with its own lock | SPLIT |
| Generated export runtime | No hand-written helper copies remain. Tests fail on a missing function, file or marker. Asserting inline bodies export inline | SPLIT, EARLY |
| Amendment budget (A10) | The formula is in the schema and the spent count is in the lock | SPLIT, LATER |
| Function size (A14, A18) | 60 lines, complexity 10 and nesting 3 hold on every core slice and are switched on when m2 closes | SHAPE |
| Assertion strength (A18) | An assertion that cannot fail does not count. Functions that promise nothing about their result are listed for v0.5.0 | SHAPE |
| Small runtime leftovers | `t_bits_args_ok` is proven; `restrict` is placed from the syntax tree; the `t_u64` leftovers land as one amendment | EARLY, LATER |

## m3: types and machine tables

| Item | Done when | Detail |
| :- | :- | :- |
| Minimum-width types (`types:min-width`, B1) | Lane headers assert at-least sizes | NEW |
| Byte-width rule and audit (`rule:byte-width-lint`, B2) | Every core slice is checked, with the 16-bit-int, 16-bit-pointer model as an audit target | NEW |
| Address kinds (`rule:address-kinds`) | A physical, a user and a device address each have a type of their own; mixing two does not compile, and the rule reports a conversion outside a declared place. Each has a failing example | GUARD 7 |
| Representation rules (`rule:repr-reliance`, `rule:no-long-double`) | Both rules are on in Tier 0, each with a failing example | RULINGS |
| C89 limits (`rule:c89-limits`, B13) | Names at 31 characters, strings at 509 and nesting at 15 are enforced | NEW |
| Binary32 `t_f64` | `t_f64` passes where `double` is 32 bits | MCU |
| `heap` memory value (B7) | Tiers 1 to 3 and adopted code may declare it; Tier 0 refuses it | LATER |
| Lane tiers (B5) | A new lane lands in the full tier and leaves `check --fast` unchanged | SCOPE |
| Arch facts: startup and memory map (`card:arch-facts`, `rule:port-kit-startup`) | Startup code and linker scripts are generated from tables for every bare lane, LEON3 included, with trap order as a generator rule | ARCH |
| Lane facts carried through | Runtime selection, exported assembly and OS wrappers come from the lane tables, with one compile-command builder per driver | LATER |
| Repeatable generation (Q20a) | Every generator and the host binary give the same bytes twice, with no network | REV83 |
| Image split (`images:split`) | A base image and an extended image, each with a size limit, pinned QEMU packages and a slimmer 32-bit kernel layer | RULINGS, NEW, LAST |

## m4: baselines

| Item | Done when | Detail |
| :- | :- | :- |
| Per-harness unwind, then the frozen L5 baseline | `docs/bench/l5-baseline.json` lists every proof with its time and settling method | HORKOS |
| Multiplier curve | The proof limit for multiplies is measured and recorded | HORKOS |
| TartarusBench v1 and the write-loop benchmark (A4, A5) | Both baselines are published for the pinned agent | RSI |
| Rule guidance and gate health | Every rule has a fix or an example; pass and flake history is kept nightly | RSI |
| Bench-verdict tool (C6) | One tool decides every timing comparison | SCOPE 6 |
| Pipeline model (`gate:pipeline-model`) | Short-routine verdicts come from instruction counts and a static model | RULINGS |
| Size and cost rows | Unused runtime bytes, the 32-bit DOS binary and verification time per slice are reported, and cores added since the old baselines get their own. Each lane of a core gets a digest of its own in `docs/core-size.json`. An author may declare an instruction count, which then blocks | SPLIT, NEW, EARLY |
| Fault log of the stress tests (E13) | Each fault that a stress test finds is logged with its bug class, the core and the check that should have caught it. Kampe is the first stress test in it | GUARD 6 |
| Extra scoreboard rows | The self-hosting row and the archived open-weights row are recorded. The open-weights row may slip | REV9 |

## m5: proof cost and behaviour checks

| Item | Done when | Detail |
| :- | :- | :- |
| Proof budgets (A12) | A proof over its budget fails by name; exploratory proofs run nightly | COST |
| Cheaper proofs | Small-domain enumeration runs before CBMC; the limb-multiply identity is proven once; equivalence proofs use the target's own structure; loops carry their own bounds; `t_map` gets its held-pin fast path | SCOPE, COST, CONTORT, LATER |
| Better models | Register operations have a C model; pointers and structs can be symbolic inputs | LAST, LATER |
| Vacuity gate (`gate:vacuity`, A13) | A site no proof reaches reports `not_checked`. CP 9.13m asks for an input that enters each exported function and one that ends each proof; what is left stands under A13 | LATER |
| Work growth (`gate:work-growth`, A19) | Hostile input of doubling size stays within each slice's declared bound | GUARD 3 |
| State on failure (`gate:state-on-failure`, A19) | A failed call leaves the state its header names | GUARD 3 |
| Call order (`gate:call-order`, A19) | Every forbidden order is refused | GUARD 3 |
| Bounds of a member (`rule:member-bounds`) | A count that goes with the address of one member or one row is held against the size of that part, across functions and files. Failing example: the bytes of a name of 8 are written with a count of 12, into the number that stands behind it | PADDING 1 |
| Bytes that were filled (`rule:filled-count`) | A buffer that another function filled leaves only with the count that this function gave back. Failing example: a short read, then the whole buffer is sent | PADDING 2 |
| Hidden state across functions (`rule:hidden-fill`) | An address that leaves a function is held against every write of the slice, also behind a function pointer. Failing example: `set_name()` fills a static buffer, `name()` hands it out | HIDDEN 1, 2 |
| Settings of the process (`rule:process-settings`) | Each setting has one owner, named in the manifest. Failing example: two functions change the rounding mode, and neither puts it back | HIDDEN 4 |
| Ready for Horkos | One abstract is carried as a header comment (A16) and the claim schema exists as data only | HORKOS |

The resource, work, state and call-order checks come after the vacuity gate, so their proofs cannot pass empty.

## m6: agent tools and a simpler process

| Item | Done when | Detail |
| :- | :- | :- |
| Next-action errors and escalation reports | An error says what to do next; a tripped breaker says why no edit can fix it and lists the options | SCOPE 7, REV83 |
| `amend` guards | An amendment is refused while its review or L1 is stale | LAST |
| Generator help | `gen container` checks the name first, and every container kind shares one line wrapper | LATER |
| Shorter guidance | Rule text has word limits, and hints live only in the rule registry | COST, LATER |
| Simpler process | New process machinery replaces old machinery. Own-findings re-sync, rehearsal and amendment hygiene are scripts or one written rule | GUARD 4, LATER, EARLY |
| Desktop reserve | Andrew's answer on the default for other users is applied | LAST |

## m7: push the machines we have

| Item | Done when | Detail |
| :- | :- | :- |
| DOS memory-model matrix (`gate:dos-model-matrix`) | Tiny to huge all run | CONTORT |
| Hostile OS seam (`gate:hostile-os-seam`) | Every OS call fails once, reads come back short and the clock misbehaves | CONTORT |
| Poison fill (`gate:poison-fill`) | Outputs match whatever unset memory holds | CONTORT |
| Reproducibility (`gate:repro-contortion`) | Verdicts match across locales, time zones, paths and CPU counts | CONTORT |
| Unsigned `char`, zero-fill, rounding modes and floating-point traps (`gate:L4-unsigned-char`, `rule:T-L1-MEMSET-NONZERO-REP`, `gate:L4-fp-modes`) | Each gate runs and has a failing example; `t_f64` passes with the traps on, or its contract says that the caller switches them off | `docs/roadmap.md`, "Bug-class closure gates" |
| Constant time (`gate:constant-time`, B15) | A branch or index that depends on a marked secret fails | NEW |
| Shared memory read twice (`gate:shared-refetch`) | Each read of memory that another program can write gives a new value in the proof; the example that checks a value and reads it again fails, the one that copies it first passes | RV32 |
| Memory ordering (`lane:litmus`) | The concurrency primitives pass on the x86, ARMv8, RISC-V and POWER models | CONTORT |
| Memory ordering in the cores (`gate:L4-weak-order`) | The tests of every concurrent core pass when a thread may read any old value that the rules allow; a core with one order weakened fails | RV32 |
| Other compilers (`lane:tinycc`, `gate:mixed-link`) | TinyCC output matches, and mixed-compiler programs link and agree | RULINGS |
| Fuzz and test hygiene | Generators seed exact limits and special bytes; containers test odd sizes | LATER |
| Binary hardening and format strings | Release binaries are audited for hardening flags; format-string misuse has a rule | DOMAIN |

## m8: library

| Item | Done when | Detail |
| :- | :- | :- |
| Safe numeric primitives (`lib:total-numeric`) | Division, shifts and float-to-integer conversion are defined for every input | CONTORT |
| Idiom catalogue, generators and lane primitives | The forms every later slice uses are recorded and generated, using the Kampe tax numbers. The generators may slip | REV9 |
| Text while a program runs (`lib:utf8`, `rule:text-kinds`, `gate:text-contortion`) | `t_utf8` checks, reads, writes, cuts and converts text and agrees with an independent decoder on every character and on every kind of broken text; raw bytes, checked text and UTF-16 units do not mix; no slice that handles text gives out broken text at any buffer size or chunk border. Each of the seven classes has a failing example | TEXT |
| Port capabilities (Q13) | Process control, canonical JSON output and a Tier 0 test harness exist | REV83 |
| Names and the public map | Every public name is reviewed; `README.md` shows the layers; internal slices are marked | NAMES |
| Library rules (Part E) | Andrew's answers on admission, kits and stability are written into the roadmap | LIBRARY |

The other seven new primitives (checked arithmetic, CRC and others) wait for question E7, which recommends v0.5.0.

## m9: new machines, ready-made emulators

| Item | Done when | Detail |
| :- | :- | :- |
| 32-bit bare x86 (`lane:L2-x86-bare32`) | Runs under stock QEMU with generated startup; `t_ctx` has a row without `MXCSR`, for a processor without SSE | NEW, CTX |
| AVR (`lane:L3-avr`) | Runs with 16-bit pointers and a 32-bit `double` | NEW, MCU |
| ppc64 big-endian (`lane:ppc64be`) | Runs with function descriptors and double-double `long double` | RULINGS |
| UEFI start on a PC (`lane:uefi-x64`) | UEFI firmware in QEMU starts our program with nothing under it. The core tests pass, then the program takes the machine over from the firmware and passes them again | FIRMWARE |
| Legacy BIOS start on a PC (`lane:bios-x86`) | A PC BIOS in QEMU loads our generated boot sector, which starts the same 32-bit program as `lane:L2-x86-bare32`; the core tests pass on an emulated 486 | FIRMWARE |
| The switch of `t_ctx` on each machine of m9 and m10 | Each lane that runs freestanding slices brings its row of `arch/abi/conventions.json`; `core/t_ctx`, `testdata/ctx_clobber` and `testdata/ctx_hosted` pass there, `TestCtxLostRow` catches each lost row, and no lane reports `skipped (no <arch> variant)` | CTX |
| ARM64 Linux programs (`lane:L3-aarch64-user`) | CP 12.5's card, brought back: every slice that runs freestanding passes on an emulated ARM64 processor that enforces landing marks, `t_atomic`, `t_spinlock` and `t_ctx` included, and `L4-diff-exec` compares the lane | ARM64 |
| RISC-V 64 and Thumb-2 Linux programs (`lane:L3-riscv64-user`, `lane:L3-thumb2-user`) | CP 12.7 and 12.6, brought back: the same as for ARM64, on its runner; on Thumb-2 the startup provably runs in Thumb state | ARM64 |
| 32-bit RISC-V without a system (`lane:L3-riscv32-bare`) | Every slice that runs freestanding passes under stock QEMU, with multiply, divide and floats in software; its startup is a row of the startup table | RV32 |
| Memory that is switched off (`rule:reach-offline`) | What an interrupt handler can reach, constants included, lies in memory that stays on; a handler with a jump table in flash fails, by the rule and in a run of `lane:L3-riscv32-bare` | RV32 |
| ARMv8-M with its two sides (`lane:L3-armv8m`) | Every slice that runs freestanding passes on a Cortex-M33; an unchecked pointer from the less trusted side, a secret left in a register and a length read twice are each caught at the border | RV32 |
| ARMv5 bare (`lane:armv5`) | A misaligned load returns wrong data and the lane catches it | RULINGS |
| SPARC follow-ups | LEON Linux boots or the reason is recorded; SPARC float modes have an independent check | RISKS, LAST |
| Device register order and barriers | A rule and a failing example cover register byte order and missing barriers | DOMAIN |

## m10: new machines, our own simulators

| Item | Done when | Detail |
| :- | :- | :- |
| TMS320C3x (`lane:c3x`) | Runs with a 32-bit byte and non-IEEE floats; its stack grows upwards, and a stack that overflows on purpose is caught | DSP, RV32 |
| SHARC gen 1 (`lane:sharc`) | Runs through our own assembler, linker and simulator | DSP |
| C2000 compile lane (`lane:cl2000`) | Opt-in; compiles every slice with a 16-bit byte | NEW |
| C28x (`lane:c28x`) | Opt-in; runs on our simulator | NEW, DSP |

Each simulator also carries programs that must fail, so we can tell when it stops catching something.

## m11: CHERI, the BSDs and macOS

| Item | Done when | Detail |
| :- | :- | :- |
| CHERIoT and Morello (`lane:cheriot`, `lane:morello`) | Forged, byte-copied and out-of-bounds pointers trap at both pointer shapes | CHERI |
| `t_os` through the C library (`os:t_os-libc`) | One backend calls the system's own C library and takes every number from its headers. The BSDs and macOS use it, so it comes first | FIRMWARE |
| BSD lanes (`lane:bsd-exec`) | All cores and their tests run on OpenBSD, FreeBSD and NetBSD in QEMU, once with two processors and once with one. | FIRMWARE |
| macOS backend and runtime (`os:t_os-macos`, `rt:macho`) | `t_os` works through libSystem on x86_64 and arm64, with its numbers taken from the system's headers and a thread handle that may be a pointer | RULINGS, FIRMWARE |
| Atomics and `t_ctx` for macOS (`asm:macho-variants`) | Both cores pass on x86_64 and arm64, generated from the tables of CP 9.14 and 12.8, so every core exports for macOS. The arm64 instructions are those of `lane:L3-aarch64-user` (m9); only the object format and the names differ | FIRMWARE |
| Darling lane (rest of `probe:darling`, `lane:darling`) | macOS programs run in the extended image, with its size measured | RULINGS |
| Mach-O checks and remote Mac (`check:macho-static`, `remote:macos-ssh`) | Static checks pass; running on the user's own Mac is off by default | RULINGS |

## m12: C semantics and front end

| Item | Done when | Detail |
| :- | :- | :- |
| Semantics document (`doc:semantics`) | Tier 0's integer, pointer and object rules are in one document | REV9 |
| Regex core and scanner generator (Q14) | Generated scanners match Go's `regexp` | REV83 |
| Front end stage 1 (`fe:stage1`) | Reads every core slice, with its lexer from the scanner generator; passes the table of C text examples of CP 9.13j and replaces the hand-written readers of `t_cscan` and `t_pcheck` | RULINGS |

## m13: Kampe and the evaluation-order interpreter

| Item | Done when | Detail |
| :- | :- | :- |
| Kampe (`lane:kampe`) | Core slices run on 21 machine profiles every run and 72 at milestone close | CONTORT, RULINGS |
| Kampe's other worlds (`kampe:charset`, `kampe:ext6`, `kampe:os-side`) | EBCDIC, 6-character names and three OS personalities run | RULINGS |
| Evaluation-order interpreter (`gate:L4-eval-order-diff`) | Names each expression whose result depends on evaluation order (about 6 to 8 checkpoints) | RULINGS |

## m14: release

| Item | Done when | Detail |
| :- | :- | :- |
| Full suite at the release commit | Green, with no fixture failing since an earlier release | SCOPE |
| Release checklist (A17) | About 20 items, done by hand | SCOPE 5 |
| Survival documents | Written. They may slip | REV9 |
| Horkos behavioural spec (A15) | Ready and private. It can be written at any point before this | HORKOS |
| Process cost, second measurement | Compared with m0 | GUARD 4 |

## Exit criteria

1. Every guard that a tool can check has a failing example that makes it fire.
2. Every bug class in the register has a catcher that has run, or an exception Andrew ruled on.
3. No gate skips without a recorded reason, and no gate or test runs without a bound.
4. Every gate defect found in v0.4.0 is closed, each with a regression fixture.
5. The L5 baseline, TartarusBench v1 and the write-loop baseline are published. They report and do not block (A6).
6. No slice links runtime code it does not use, and the export's runtime section is generated.
7. Every rule has a fix, or a hint with an example.
8. The full suite is green at the release commit.

## Review of 2026-12-22 (inputs for the grill-me's follow-up, nothing decided)

An adversarial review asked how this release could pass and still miss a class of bug.

**Work that v0.4.0 does already.** m0 "Exported code is linted" is CP 9.13f; the size of every core in m4 starts from CP 9.13g's table (unused runtime bytes and 32-bit DOS stay here); m0 "9.4 and 18.8 apply on Tiers 1 to 3" is CP 13.6d. When those cards are closed, the rows here use their evidence and nothing is built twice. CP 9.13m does the first half of the vacuity gate: a function that no input of a proof enters fails, and so does a harness that no input brings to its end, that enters no exported function or that checks nothing of its slice. `gate:vacuity` still asks it of every assertion (`details.md`, A13).

**Holes found on 2026-12-24** (CP 9.13m). Ways past a gate, right programs that fail, slips in the cores and limits of the prover's model, each with its way out, stand in `details.md` ("Holes found while a function without a proof became a failure"). Proposed for m0, one card for the gates and one for the cores. The row about assembly functions and the one about repeated backends are CP 9.14a (Andrew, 2026-12-25).

**"Has a catcher that has run" is weaker than it reads.**

- *It ran* is not *it compared*. The register said that `L4-diff-exec` compares the `-O0` and `-O2` outputs; only the `-O2` builds record a trace (`internal/gates/layer4.go`), and the gate passes when it compared nothing. The text is corrected; the `-O0` runs join at CP 12.22, or earlier if Andrew takes the card proposed in `docs/v0.4.0/research/guard-holes-2026-12-22.md`. The same question belongs to every row: which two things were compared, and how many?
- *On a core slice* is too little where a lane skips almost every slice, as sparc64 does today. A row should name the slice and the lane that showed it.
- *A guard with a lower and an upper bound* is accepted before a narrowing conversion without comparing the bounds with the target's range (`tools/tartarus-lint/src/checks_misra25.cpp`). A guard that lets 100000 through before a 16-bit conversion belongs among the guard-fire tests.
- *Thin contracts* pass every gate. A function that returns a value and promises nothing about it is a report today (`docs/v0.4.1/details.md`). Proposed: every important postcondition is refuted by at least one wrong body, and the abstract shows what was refuted.
- *A tool that failed quietly* passes in 17 gates and 7 scripts or tests; the list, with what was run and what was only read, is `docs/v0.4.0/research/guard-holes-2026-12-22.md`. m0's guard-fire tests should cover the tool wrappers too.

**A test of the completeness claim (one day; proposed as exit criterion 9).** Someone who has not read the register gets only the headers of ten small public functions, chosen by a fixed rule, and writes 30 wrong bodies, at least one per function being a believable misreading of its text. Each runs through the full check. One fault that no class covers fails the claim "every class is known". One that a class covers and nothing catches fails that class. 30 catches prove nothing for good, but they are the first evidence that does not come from the register's own authors.

**Measuring agents.** Fewer than about 100 seeded tasks cannot show a change of 10 points, so the 12 tasks of TartarusBench v1 can report and not compare. Record the number of repair rounds: published trials gain most of what they gain in the first five.

## Rules for this release

- No guard is removed or loosened without Andrew's signed ruling.
- If the release is too big, only these slip, in this order: the open-weights row, the survival documents, the generators. A catcher never slips.
- v0.4.1 writes no Horkos code, no libc, and no assembly outside the lanes' own runtime and startup.
- No speed, size or agent score blocks a build (A6), except an instruction count an author declares (B8).

## Left out of v0.4.1 on purpose

| Item | Where it goes |
| :- | :- |
| Filesystems, storage engines, networking stacks | Kits, if Andrew agrees (E5). The primitives they need are in E7 |
| Power-fail and flash behaviour | The crash model in v0.7.0 |
| Worst-case timing, safety certification, deeper HPC and OS work, garbage collectors | No release yet (question A21) |
| `tartarus new`, the L1 preview, `relock`, `mutate`, `--type-header` | After v0.6.0, in C (Q9) |

## Already done in v0.4.0

Recorded so nobody plans them twice: 32-bit DOS execution (6.12a), the E2E time bound (PR #13), the `L4-asm-check` fallback (5.10), per-harness proof caching (7.17a), the real-kernel and sparc64 lanes (7.13d, 7.13e), and the message for a prover killed by lack of memory. The plan pack checks every other item against the tree again before its card is written.

## Old milestone numbers

Rulings before 2026-12-19 use the old numbers.

| Old | Now |
| :- | :- |
| m0 gate truth | m0; its compiler trials are in m1 |
| m1 runtime split | m2 |
| m2 freeze-safety | m3 |
| m3 C3x and the other DSP lanes | m10 |
| m4 baselines | m4 |
| m5 proof cost | m5 |
| m6 agent tools | m6 |
| m7 caps and polish | Size caps m2, C89 limits m3, prose limits m6, constant time m7 |
| m8 CHERI | m11 |
| m9 release | m14 |

## Where the details are

| Code | Section of `details.md` |
| :- | :- |
| ARCH | Arch facts: startup and memory map |
| ARM64 | The ARM64, RISC-V 64 and Thumb-2 lanes |
| CTX | The rows of `t_ctx` that come with new machines |
| CHERI | CHERI lanes |
| CONTORT | Every bug class caught: the contortion scope |
| COST | Proposals from the verification-cost research |
| DOMAIN | Domain-coverage gaps |
| FIRMWARE | Firmware start, macOS and the BSDs |
| DSP | DSP lanes on our own simulator |
| EARLY | Proposals from the CP 6.1–6.4 leftovers |
| GUARD | Prove the guards, simplify the rest |
| HIDDEN | Hidden state: what the checks of CP 9.18 do not see |
| ADDED | Calls that a compiler adds |
| HORKOS | Proposals that prepare Horkos and the speed priority |
| LAST | Proposals from the CP 7.13c–7.16 findings |
| LATER | Proposals from the CP 6.5–7.13 findings |
| LIBRARY | The standard library's scope |
| MCU | Proposals from the MCU 16-bit pointer side quest |
| NAMES | Follow-up card to B13 |
| NEW | New lanes and gates decided at the grill-me |
| PADDING | Old bytes: what the checks of CP 9.17 do not see |
| REV83 | Rev 8.3 changes |
| REV9 | Rev 9 changes |
| RISKS | Proposals from the CP 7.13 risk review |
| RSI | RSI thread |
| RULINGS | CP 8.21g rulings |
| RV32 | RISC-V 32, ARMv8-M and the bug classes that were missing |
| SCOPE | Candidate scope |
| SHAPE | Function size and assertion strength |
| SPLIT | Proposals from the CP 6.2 side quest |
| TEXT | Text while a program runs |
