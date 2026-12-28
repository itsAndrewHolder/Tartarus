# The path to Ambrosia and OlympOS

<!-- Generated from docs/path.json and the cards by scripts/plan-coherence.sh --write-md; do not edit. -->

The path from v0.4.0 to OlympOS: each step, what it needs, and what gives it that. Only ruled things are here; undecided OlympOS questions are listed as open. Checked by scripts/plan-coherence.sh; docs/path.md is the generated view.

## Steps

### `v0.4.0`: Foundry: the building blocks, gates, lanes and agent interface

Source: [`docs/v0.4.0/plan.md`](v0.4.0/plan.md)

### `v0.4.1`: Prove the guards, then catch every bug class

Source: [`docs/v0.4.1/draft.md`](v0.4.1/draft.md)

| Need | What | Given by |
| :- | :- | :- |
| `release` | v0.4.0 is released and one command checks the whole tree | `card:13.22`; `card:14.9`; `card:14.10`; `card:14.11` |
| `guards` | Every guard fires on a failing example, and every verdict is honest | `docs/v0.4.1/draft.md`: Guard-fire tests; `item:gate:vacuity`; `item:rule:gap-ledger`; `card:9.13d`; `card:9.13h`; `card:9.13i`; `card:9.13l`; `card:9.13m`; `card:9.14a`; `card:9.19a` |
| `classes` | Every known bug class has a catcher (docs/bug-classes.json) | `item:gate:poison-fill`; `item:gate:hostile-os-seam`; `item:lane:kampe`; `card:9.15`; `card:9.16`; `card:9.17`; `card:9.19`; `card:9.20`; `card:9.21`; `card:9.27`; `card:9.28`; `card:9.29`; `card:12.19` |
| `lanes` | A new machine is a row in the lane table, with its own linker script and runtime | `item:card:arch-facts`; `card:12.22` |
| `baseline` | Proof time, size and agent results have a recorded baseline | `docs/v0.4.1/draft.md`: Per-harness unwind, then the frozen L5 baseline; `docs/v0.4.1/draft.md`: TartarusBench v1 and the write-loop benchmark; `card:9.13g`; `card:14.5` |
| `speed` | A checkpoint closes fast enough to run many of them | `card:9.13a`; `card:9.13e` |

### `v0.5.0`: Horkos, our own proof engine for C

Source: [`docs/v0.5.0/draft.md`](v0.5.0/draft.md)

| Need | What | Given by |
| :- | :- | :- |
| `inventory` | The building blocks cover all that a verifier of C needs | `card:14.6` |
| `front-end` | Our own C89 front end reads every core slice | `item:fe:stage1` |
| `contracts` | Functions state what they promise in a form a tool can read | `docs/v0.4.1/draft.md`: One abstract is carried as a header comment (A16); `card:10.5` |
| `semantics` | Tier 0's integer, pointer and object rules are written down | `item:doc:semantics` |
| `upgrade` | Every slice can be moved to the next release's rules by a tool | `docs/v0.5.0/draft.md`: **Upgrade path first:** |
| `windows` | The Windows C runtime pilot has lanes that run on Windows | `card:12.8`; `card:12.9`; `card:12.10`; `card:12.12`; `card:12.13`; `card:12.13a` |

### `v0.5.1`: The core APIs are frozen and the verify loop is fast

Source: [`docs/v0.5.1/draft.md`](v0.5.1/draft.md)

| Need | What | Given by |
| :- | :- | :- |
| `engine` | Horkos proves the cores, function by function | `step:v0.5.0`; `item:horkos:z2-canonical`; `item:cache:per-function` |
| `apis` | The core APIs are worth freezing: one convention for results, lengths, names and headers | `docs/v0.4.1/draft.md`: Names and the public map; `card:10.1`; `card:10.2`; `card:10.3`; `card:10.4`; `card:10.6`; `card:10.7` |
| `cores` | Every core meets the current rules | `docs/v0.4.1/draft.md`: Runtime split (A9); `card:9.13j`; `card:13.6`; `card:13.7`; `card:13.8`; `card:13.12`; `card:13.16`; `card:13.17`; `card:13.18`; `card:13.19` |
| `replay` | The pilot's failures are fixed and replayed | `item:pilot:msvcrt` |

### `v0.6.0`: Tempering: the stress test's lessons, and our front end replaces libclang

Source: [`docs/v0.6.0/draft.md`](v0.6.0/draft.md)

| Need | What | Given by |
| :- | :- | :- |
| `freeze` | The core APIs are frozen and changes to them are refinements | `step:v0.5.1`; `item:check:refinement` |
| `front-end` | The front end is ready to take over the lint | `item:fe:stage1` |
| `lint` | Today's lint can be trusted as the reference: every rule has a fixture, and its own code is checked | `docs/v0.4.1/draft.md`: Guard-fire tests; `card:13.6a`; `card:13.6b`; `card:13.6c`; `card:13.6d`; `card:13.24` |

### `v0.6.x`: Breadth and hardening: more lanes and domains, fault sweeps, an automatic scoreboard

Source: [`docs/v0.6.1/draft.md`](v0.6.1/draft.md)

| Need | What | Given by |
| :- | :- | :- |
| `base` | The front end is ours | `step:v0.6.0` |
| `lanes` | Lanes, tools and examples exist for the wave 2 work to extend | `item:card:arch-facts` |
| `faults` | The cores can be driven through every failure of the system under them | `item:gate:hostile-os-seam` |
| `workspace` | Many slices and programs are checked as one tree | `card:11.1`; `card:11.6`; `card:13.4` |

### `olympos-poc`: The microkernel proof of concept, built in C89 from the v0.4.0 blocks on riscv64-virt (in v0.6.x)

Source: [`docs/research/go-until-ambrosia_decisions.md`](research/go-until-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `axioms` | OlympOS has its own axiom set, locked in its own grill-me | `docs/v0.6.1/draft.md`: The OlympOS grill-me |
| `model` | The kernel objects and revocation have an abstract specification | `docs/v0.6.1/draft.md`: The abstract specification of the kernel objects |
| `switch` | One thread can hand the processor to another | `card:9.14` |
| `threads` | Threads, locks and queues are ready to use | `card:9.12`; `card:9.5`; `card:11.7` |
| `memory` | Pages and pools are ready to use without a C library | `card:7.5`; `card:9.13k`; `card:12.4`; `card:13.3` |
| `interrupts` | Interrupt handlers are checked for what they share, call and use on the stack | `card:9.18`; `card:9.22`; `card:9.23`; `card:12.16`; `card:13.2` |
| `devices` | Drivers reach device registers without casts from numbers | `card:12.14`; `card:12.15`; `card:12.17`; `card:12.18`; `card:12.21` |
| `machine` | A 64-bit machine boots our code with nothing under it | `item:card:arch-facts`; `card:12.20` |
| `image` | A kernel image is linked and exported by a tool | `card:11.9` |
| `ordering` | Memory ordering is checked on weakly ordered machines | `item:lane:litmus`; `item:gate:L5-weak-mm` |
| `proof` | Horkos can prove the kernel's functions | `step:v0.5.1` |

**Open, not decided:**

- Which axioms OlympOS holds, and what budget it gets
- How processes talk to each other: the shape of a message and who may block
- Whether the proof goal is full refinement of the abstract specification, or a direction to work towards
- Which result would end the proof of concept

### `v0.7.0`: Crucible: what ships is what was verified

Source: [`docs/v0.7.0/draft.md`](v0.7.0/draft.md)

| Need | What | Given by |
| :- | :- | :- |
| `base` | The v0.6.x scoreboard and fault sweeps | `step:v0.6.x` |
| `coverage` | Branch coverage is measured, so MC/DC has a floor to start from | `docs/v0.7.0/draft.md`: Defensive-site classification (prerequisite); `card:10.8` |
| `export` | The exported code is checked like the code it came from | `docs/v0.4.1/draft.md`: Gaps in what is checked |
| `binaries` | Builds by different compilers and options are shown to be equal | `item:gate:L4-objequiv` |

### `v0.8.0`: Firewall: tests written by agents can be trusted

Source: [`docs/roadmap.md`](roadmap.md)

| Need | What | Given by |
| :- | :- | :- |
| `base` | Crucible has landed | `step:v0.7.0` |
| `tests` | A test that cannot fail is found | `docs/roadmap.md`: `T-L4-TAUTOLOGY`; `card:10.9`; `card:10.12`; `card:10.13` |
| `inputs` | Inputs no author thought of are tried on every change | `docs/roadmap.md`: independent-spec-oracle requirement; `card:10.10` |

### `v1.0`: The attested release checklist and our own C89 through the full pipeline

Source: [`docs/roadmap.md`](roadmap.md)

| Need | What | Given by |
| :- | :- | :- |
| `base` | Firewall has landed | `step:v0.8.0` |
| `attest` | A release carries signed evidence for what it claims | `docs/roadmap.md`: structured JSON-attested human release checklist; `card:14.1` |

### `c-mastery-gate`: The C mastery gate: six criteria, for two releases in a row

Source: [`docs/roadmap.md`](roadmap.md)

| Need | What | Given by |
| :- | :- | :- |
| `seed` | 1. The seed path builds and tests itself in Tier 0 C89 with no Go in the loop | `docs/v0.4.1/draft.md`: Port capabilities (Q13); `docs/v0.6.1/draft.md`: Self-upgrade drill, v0.6.0; `card:11.8`; `card:13.21` |
| `scoreboard` | 2. No scoreboard row regresses, and the handholding row improves | `docs/v0.6.1/draft.md`: Automated scoreboard and release comparison |
| `agents` | 3. A mediocre agent passes TartarusBench at a set rate | `docs/v0.4.1/draft.md`: Next-action errors and escalation reports; `card:12.36`; `card:14.7`; `card:14.8` |
| `defects` | 4. No gate defect or stale fixture reaches an agent | `docs/v0.4.1/draft.md`: Rule guidance and gate health |
| `crucible` | 5. The Crucible gates are green on our own release | `step:v0.7.0` |
| `stress` | 6. The stress tests find nothing new, and faults that somebody else planted are caught | `docs/v0.4.1/draft.md`: Fault log of the stress tests; `docs/v0.5.0/draft.md`: Planting round |

### `ambrosia-ready`: The Ambrosia readiness set, beside v0.7.x and v0.8.x

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `grill-me` | An Ambrosia grill-me with Andrew | `docs/research/path-to-ambrosia_decisions.md`: An Ambrosia grill-me with Andrew (one session) |
| `specification` | The Ambrosia core specification | `docs/research/path-to-ambrosia_decisions.md`: The Ambrosia core specification (one milestone) |
| `way-down` | Five programs written out in the drafted grammar: an allocator, a byte copy, a page-table change, an interrupt entry, a context switch | `docs/research/path-to-ambrosia_decisions.md`: the five programs of R7, rule 6 |
| `oracle` | An independent oracle for the Stage 1 subset, built after Firewall | `step:v0.8.0`; `docs/research/path-to-ambrosia_decisions.md`: An independent oracle for the subset (one milestone) |
| `archive` | An archived compiler binary from before the project, with Andrew's legal sign-off | `docs/research/path-to-ambrosia_decisions.md`: The archived pre-project compiler binary |
| `checker` | A small checker for Horkos's proof certificates | `item:horkos:certificates` |

**Open, not decided:**

- Whether each of the nine rules of R7 still holds once C has been bent every way; they are a direction until then
- How a program says that it depends on a machine (proposal: a marked block at the place of use that names its machines)
- Who may hold an address, and for how long: regions that exist only in the proof, or loans that end where the text ends
- Whether a part that belongs to one machine counts in portable_ratio, or is listed with its machines (R6, R7)

### `owned-compiler`: Our own C89 compiler; starts at the mastery gate

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `gate` | The C mastery gate holds | `step:c-mastery-gate` |
| `front-end` | The lexer and front end it shares with the seed | `item:fe:stage1`; `docs/v0.4.1/draft.md`: Regex core and scanner generator (Q14) |
| `programs` | Real programs to compile and compare | `item:lane:tinycc`; `item:gate:mixed-link`; `card:12.37` |

**Open, not decided:**

- Whether its first rule is that it never exploits undefined behaviour (proposal, from R7)
- Which release gives what the compiler needs before it: a preprocessor, the semantics of all of C89 with each machine's calling convention, a fixed typed intermediate form, an object writer, a linker, the arithmetic helpers, and a test corpus. No release has them today (docs/research/owned-compiler-inputs.md)
- Whether the first compiler covers one machine and one core only (proposal: riscv64, 64-bit integers, no floating point, t_rtmath and then t_arena, its objects linked with tests built by GCC and Clang)

### `c89-libraries`: Our own C89 libraries and Windows backends; start at the mastery gate

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `gate` | The C mastery gate holds | `step:c-mastery-gate` |
| `headers` | Tier 0 code asks only for what C89 headers give | `card:9.13f` |
| `windows` | The Windows floor is measured on real systems | `item:pilot:msvcrt` |

### `tier-1`: Tier -1: instructions C89 cannot express, each behind a C89 twin; starts at the mastery gate

Source: [`docs/roadmap.md`](roadmap.md)

| Need | What | Given by |
| :- | :- | :- |
| `gate` | The C mastery gate holds | `step:c-mastery-gate` |
| `generators` | Assembly is written by generators and counted | `docs/v0.4.1/draft.md`: Idiom catalogue, generators and lane primitives; `card:12.33` |
| `speed` | A kernel is compared with its C89 twin by one timing rule | `item:gate:pipeline-model`; `docs/v0.4.1/draft.md`: Bench-verdict tool (C6) |

### `ambrosia-stage1`: Ambrosia Stage 1: a C89 seed bootstraps the language

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `gate` | The C mastery gate holds | `step:c-mastery-gate` |
| `firewall` | Firewall has landed, before any agent writes seed code | `step:v0.8.0` |
| `ready` | The readiness set is done | `step:ambrosia-ready` |
| `proof-core` | Omphalos, the seed's proof core | `item:omphalos` |
| `runtime` | The seed's programs run on our own Tier 0 runtime and tools | `docs/v0.4.1/draft.md`: Port capabilities (Q13); `card:13.20` |

### `stage2`: Ambrosia Stage 2: bounded self-improvement into the C89 seed

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `stage1` | Stage 1's gates are green | `step:ambrosia-stage1` |

### `hardening`: The hardening release before the lock

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `stage2` | Stage 2 has met its exit criteria | `step:stage2` |
| `compilers` | Several unrelated compilers can build the seed | `step:owned-compiler`; `step:ambrosia-ready` |
| `libraries` | Several C libraries can run it | `step:c89-libraries` |

### `stage3-lock`: Ambrosia Stage 3: the seed is locked, and Tier 0's no-break promise starts

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `hardening` | The hardening release is done | `step:hardening` |
| `bootstrap` | A bootstrap from a seed a person can read, on one machine | `item:bootstrap:rung` |
| `freezes` | The compiler, the libraries and any Tier -1 rung are finished and frozen | `step:owned-compiler`; `step:c89-libraries`; `step:tier-1` |

### `stage4`: Ambrosia Stage 4: Tartarus in Ambrosia, Go retires, then the product libraries

Source: [`docs/research/path-to-ambrosia_decisions.md`](research/path-to-ambrosia_decisions.md)

| Need | What | Given by |
| :- | :- | :- |
| `lock` | The seed is locked | `step:stage3-lock`; `item:lock:stage3` |
| `go-host` | The Go host stays correct and testable until its replacement matches it | `docs/research/path-to-ambrosia_decisions.md`: passes the asymmetric dual-run; `card:13.23` |

### `olympos`: OlympOS: an operating system whose main language is Ambrosia

Source: [`docs/roadmap.md`](roadmap.md)

| Need | What | Given by |
| :- | :- | :- |
| `language` | Ambrosia, with its product libraries | `step:stage4` |
| `kernel` | The lessons of the microkernel proof of concept | `step:olympos-poc` |
| `axioms` | Its own axiom set | `step:olympos-poc` |
| `firmware` | A PC can start it, with UEFI firmware or a legacy BIOS | `item:lane:uefi-x64`; `item:lane:bios-x86` |

**Open, not decided:**

- The kernel's permanent language: C89, or Ambrosia from some point on
- Whether the kernel waits for the owned compiler
- Which machines it runs on after the proof of concept, and whether one with a byte wider than 8 bits is among them
- How a program starts another: spawn only, or fork as well
- Which existing programs it runs first: Linux, Windows or neither, and which class of them
- Whether a compatibility layer may hold direct rights to hardware
- Where drivers come from
- How a right that a program holds looks as a value in Ambrosia (R7, rule 5: it is no word of the language)
- Where the agent service lives

## Open cards and what they serve

| Card | Title | Exit criterion | Serves | Why |
| :- | :- | :- | :- | :- |
| 9.19a | Close five holes in the scripts that close a card | E1 | `v0.4.1.guards` | a card that says it was verified was verified |
| 9.20 | Add `T-L1-NULL-ARITH` | E2 | `v0.4.1.classes` | it catches arithmetic on a null pointer |
| 9.21 | Add `T-L1-SECRET-WIPE` | E2 | `v0.4.1.classes` | it catches a secret left in memory |
| 9.22 | Add `T-L1-ISR-SHARED-STATE` | E3 | `olympos-poc.interrupts` | what a handler shares with other code is checked |
| 9.23 | Add `T-L1-ISR-REACHABLE` | E3 | `olympos-poc.interrupts` | what a handler calls, and its stack, are checked |
| 9.24 | Read a folder without hidden state (`core/t_dir`) | E2 | `none` | a user of `readdir()` gets a verified function in its place; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 9.25 | Look up users and groups without hidden state (`core/t_user`) | E2 | `none` | a user of `getpwnam()` or `getlogin()` gets a verified function in its place; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 9.26 | Write and read network addresses as text (`core/t_addr`) | E2 | `none` | a user of `inet_ntoa()` gets a verified function in its place; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 9.27 | Close what two attacks found in the checks of resources and old bytes | E2 | `v0.4.1.classes` | a handle that is not given back, and old bytes that leave the program, are caught in the shapes that pass today |
| 9.28 | Fix three known faults in the cores | E2 | `v0.4.1.classes` | three faults that every gate passed are fixed, and each says which check should have seen it |
| 9.29 | Report a cast that can cut a number off (`T-L1-CAST-CUT`) | E2 | `v0.4.1.classes` | the class `INT-NARROW` has a check that sees a written cast |
| 10.1 | Add `T-L1-API-STATUS-ENUM` and the result convention; bump `rulebook_rev` to 4 with migration fixtures | E2 | `v0.5.1.apis` | every function reports its result the same way before the freeze |
| 10.2 | Add `T-L1-API-PTR-LEN` with views and `opt_diag` | E2 | `v0.5.1.apis` | every pointer to many elements travels with its length before the freeze |
| 10.3 | Check API const-correctness | E2 | `v0.5.1.apis` | a function that only reads says so in its type before the freeze |
| 10.4 | Extend the type and macro prefix check | E2 | `v0.5.1.apis` | names are settled before the freeze |
| 10.5 | Require `INVARIANT` comments | E2 | `v0.5.0.contracts` | a stated invariant is something the proof engine can check |
| 10.6 | Check header hygiene | E2 | `v0.5.1.apis` | headers stand on their own before the freeze |
| 10.7 | Add module cohesion caps with the advisory KPI | E2 | `v0.5.1.apis` | a module that is too large is split before the freeze |
| 10.8 | Add branch coverage and the coverage floors | E2 | `v0.7.0.coverage` | MC/DC starts from measured branch coverage |
| 10.9 | Add `T-L4-DIFF-NONEMPTY` | E2 | `v0.8.0.tests` | a test that prints nothing to compare is found |
| 10.10 | Add `L4-fuzz`, the full `audit --fuzz`, and a corpus replay and short fuzz pass on every verify | E1 | `v0.8.0.inputs` | every core has a harness that tries inputs no author wrote, on every change |
| 10.12 | Add the full `audit --mutate` | E1 | `v0.8.0.tests` | a test that no broken body can fail is found |
| 10.13 | Mutate changed functions on every verify and track verify time | E1 | `v0.8.0.tests` | each change shows that its own tests can fail |
| 11.1 | Add `tartarus.workspace.json` with the five workspace rules | E6 | `v0.6.x.workspace` | one file lists the slices, their order and layers, and every C file and lock in the tree is accounted for |
| 11.6 | Schedule workspace slices with a 2-job default | E9 | `v0.6.x.workspace` | many slices are checked at once within the computer's limits |
| 11.7 | Aggregate stack and lock order across the workspace | E2 | `olympos-poc.threads` | stack use and lock order are checked across slices, as a kernel needs |
| 11.8 | Report the workspace `portable_ratio` | E6 | `c-mastery-gate.seed` | it measures how much of the tree is Tier 0 |
| 11.9 | Export executables and kernel images | E3 | `olympos-poc.image` | it links and exports the kernel image |
| 12.4 | Share freestanding `memcpy`/`memset`/`memmove` across runtimes | E6 | `olympos-poc.memory` | a kernel copies memory without a C library |
| 12.8 | Add the `L4-win-exec` Wine lane (lane record) | E3 | `v0.5.0.windows` | it runs Windows programs under Wine with msvcrt.dll |
| 12.9 | Accept the Win32 `t_os`/`t_host` backend under `L4-win-exec` | E3 | `v0.5.0.windows` | our system layer works on Windows |
| 12.10 | Add the `--allow-paid-runners` cost guard and `tartarus ci init --forge` | E3 | `v0.5.0.windows` | it writes the Windows job that 12.13 runs, refused where it would cost money |
| 12.12 | Classify Wine-only failures and confirm them with `tartarus remote windows --ssh` | E3 | `v0.5.0.windows` | it tells a fault of Wine from a fault of ours |
| 12.13 | Run Tartarus's own CI on the free real-Windows runner | E3 | `v0.5.0.windows` | the program that ran under Wine also runs on a real Windows, with msvcrt.dll only |
| 12.13a | Compare one build on six real Windows versions | E3 | `v0.5.0.windows` | the pilot starts on six guests that already run our programs |
| 12.14 | Accept per-slice linker scripts in HAL slices | E3 | `olympos-poc.devices` | a slice places its registers with its own linker script |
| 12.15 | Map registers with linker-placed `extern volatile` structs | E3 | `olympos-poc.devices` | registers are structures placed by the linker |
| 12.16 | Wire the sync hook contract to the real HALs | E3 | `olympos-poc.interrupts` | locks turn off real interrupts on real hardware layers |
| 12.17 | Add `T-L0-CORE-DEPENDS-ON-HAL` | E6 | `olympos-poc.devices` | cores stay free of hardware code, so a kernel can use them |
| 12.18 | Add `T-L1-MMIO-OUTSIDE-HAL` | E3 | `olympos-poc.devices` | registers are reached only through drivers |
| 12.19 | Add the `L3-armv6m` strict-alignment lane (lane record) | E3 | `v0.4.1.classes` | it runs our code where a misaligned load traps |
| 12.20 | Add the `L3-riscv64-virt` bare-metal lane (lane record) | E3 | `olympos-poc.machine` | the proof of concept boots on this lane |
| 12.21 | Add fixmap windows for runtime-discovered devices | E3 | `olympos-poc.devices` | a device found at run time is reached without a cast |
| 12.22 | Run diff-exec across every execution lane v0.4.0 keeps and re-baseline `t_u64` (final lane differential) | E3 | `v0.4.1.lanes` | every lane gives the same answers before new ones join |
| 12.33 | Generate the call-gate and thunk family | E2 | `tier-1.generators` | calls between ABIs are generated from tables |
| 12.34 | Add call-plan dispatch for runtime-known signatures | E2 | `none` | calls C functions whose signature is known only at run time; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 12.35 | Support Docker Desktop on macOS and Windows | E10 | `none` | macOS and Windows users get the sandbox; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 12.36 | Guide `check` on a plain folder to init, triage or adopt | E7 | `c-mastery-gate.agents` | an agent in a plain folder is told the next step |
| 12.37 | Add the `tartarus cc` driver | E1 | `owned-compiler.programs` | real projects build through it, as they will through our own compiler |
| 13.2 | Build `examples/embedded_m0` | E3 | `olympos-poc.interrupts` | the first program that joins handlers, registers and a linker script |
| 13.3 | Build `examples/kernel_frames` on `L3-riscv64-virt` | E3 | `olympos-poc.memory` | a page-frame allocator on the machine the proof of concept uses |
| 13.4 | Build `examples/workspace_pipeline` | E3 | `v0.6.x.workspace` | the first program of several slices |
| 13.6 | Add the `make self-audit` driver | E6 | `v0.5.1.cores` | one command shows where each core stands |
| 13.6a | Prove the 56 MISRA rules that only the Cppcheck addon reports | E8 | `v0.6.0.lint` | 56 rules gain a failing example, so today's lint can judge our own front end |
| 13.6b | Prove the 27 MISRA rules that a compiler or one of our own checks reports | E8 | `v0.6.0.lint` | 27 rules gain a failing example, so today's lint can judge our own front end |
| 13.6c | Name the evidence for the 20 MISRA guidelines no single check decides | E8 | `v0.6.0.lint` | what a check cannot decide names the run, proof or review that covers it |
| 13.6d | Cover the 35 MISRA guidelines for C99 and C11 code that have no coverage row | E8 | `v0.6.0.lint` | every one of the 223 guidelines has a check or named evidence, and an example, so today's lint can judge our own front end |
| 13.7 | Bring `t_rtmath` to v0.4.0 | E6 | `v0.5.1.cores` | t_rtmath meets the current rules |
| 13.8 | Wire `core/t_json` into `L4-bench` (>= 1.00x the reference tokenizer) and v0.4.0 rulebook/coverage | E6 | `v0.5.1.cores` | t_json meets the current rules at full speed |
| 13.12 | Wire `core/t_sha256` into `L4-bench` (>= 1.00x the reference SHA-256) and v0.4.0 rulebook/coverage | E6 | `v0.5.1.cores` | t_sha256 meets the current rules at full speed |
| 13.16 | Bring `t_cscan` and its CLI to v0.4.0 | E6 | `v0.5.1.cores` | t_cscan meets the current rules |
| 13.17 | Bring `t_diff` to v0.4.0 | E6 | `v0.5.1.cores` | t_diff meets the current rules |
| 13.18 | Bring `t_pcheck` to v0.4.0 | E6 | `v0.5.1.cores` | t_pcheck meets the current rules |
| 13.19 | Bring `t_lock` to v0.4.0 | E6 | `v0.5.1.cores` | t_lock meets the current rules |
| 13.20 | Bring every runtime (`arch/dos`, `arch/leon3`, `include/tartarus_runtime.c`, new lane runtimes) to Tier 0 with zero deviations | E6 | `ambrosia-stage1.runtime` | the seed's programs start and stop on these runtimes |
| 13.21 | Rebuild `tartarus-core` as a `kind: executable` on `t_host` | E6 | `c-mastery-gate.seed` | our own C tool runs on our own system layer, with no C library calls |
| 13.22 | Add the root workspace and `make check-all` with full fuzz (10 s/slice) and mutation (≥ 80% kill) in nightly CI | E1 | `v0.4.1.release` | one command checks the whole tree |
| 13.23 | Add the Go hygiene gate (gofmt, vet, staticcheck-class checks; fixed fixture) | E1 | `stage4.go-host` | the Go host is the reference its replacement must match |
| 13.24 | Add the C++ hygiene gate for `tartarus-lint` (fixed warning set) | E1 | `v0.6.0.lint` | the C++ lint is the reference our front end must match |
| 14.1 | Add `tartarus attest` | E5 | `v1.0.attest` | it writes the signed evidence a release carries |
| 14.2 | Build the standalone fork template | E5 | `none` | the template a finished slice is released on; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 14.3 | Release `tartarus-json` on the template | E5 | `none` | users get our JSON core on its own; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 14.4 | Release `tartarus-sha256` on the template | E5 | `none` | users get our SHA-256 core on its own; serves no later step; v0.4.0 also serves every C user in its own right (Andrew, 2026-12-22) |
| 14.5 | Publish TartarusBench v0 | E7 | `v0.4.1.baseline` | v1 of the benchmark is measured against it |
| 14.6 | Adopt the reference verifier read-only: the Tartarus building-block gap list must be empty | E4 | `v0.5.0.inventory` | it lists what a verifier needs and we lack |
| 14.7 | Add `tartarus agent install <harness>` | E7 | `c-mastery-gate.agents` | an agent gets the rules without being told |
| 14.8 | Update SKILL.md, README, persona guides and the rule index | E7 | `c-mastery-gate.agents` | the guidance an agent reads matches the tool |
| 14.9 | Run the README commands verbatim in CI | E10 | `v0.4.1.release` | a release installs with the commands it prints |
| 14.10 | Sync EverOS and run the release walkthrough | E1 | `v0.4.1.release` | the release walkthrough |
| 14.11 | Re-run the full `check-all`, then tag and push `v0.4.0` after the go-ahead | E1 | `v0.4.1.release` | the tag |

## Lanes, gates and moved cards after v0.4.1

Read this list at every close: what stands here waits for a later release, and nothing else says so.

| Item | Card | What | Release | Decided by |
| :- | :- | :- | :- | :- |
| `check:refinement` |  | S5(d): refinement-only contract changes from the freeze | v0.5.1 | `cp821g-P10`: S5 unverified-path rule, S7 Kampe-tax test, R1 owned compiler role, R2 caller preconditions ([source](research/cp8.21g-plan-coherence_decisions.md)) |
| `lane:ebpf` |  | the kernel's verifier as a second judge of our proofs; whether it is worth it is asked at the v0.5.1 grill-me | v0.5.1 | `ebpf-with-horkos`: eBPF is asked at the v0.5.1 grill-me ([source](v0.4.1/grill_me_questions_decisions.md)) |
| `example:gpu-map` | 13.5 | Build `examples/gpu_map` | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `example:hpc-fir-filter` | 13.1 | Build `examples/hpc_fir_filter` (scalar, SIMD `.S`, NEON, `t_threads`) | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `gate:L0-reproducible` |  | a release built twice is the same, bit for bit | v0.6.x | `rev9-reproducible`: L0-reproducible covers the C slices and the seed path, in v0.6.0 / v0.6.1 ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:L1-kt-opencl` | 12.28 | Add the `L1-kt-opencl` OpenCL C validity check for map-lane kernels | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `gate:L3-kernel-y2038` |  | system calls and times after 2038 on 32-bit kernels | v0.6.x | `rev9-v041`: Rev 9 v0.4.1 placements: kept-in-v0.6.x items with covering catchers; additions ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:L4-accel-diff` | 12.23 | the triage hpc_accel, held to a plain C89 reference | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `gate:L4-faultsweep` |  | the N-th allocation, file or process call fails, for every N | v0.6.x | `rev9-faultsweep`: the fault sweeps cover the C slices and the prover, in v0.6.0 / v0.6.1 ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:L5-weak-mm` |  | memory order of ARM64, RISC-V and POWER, which x86 hides | v0.6.x | `rev9-v041`: Rev 9 v0.4.1 placements: kept-in-v0.6.x items with covering catchers; additions ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:spirv-val` | 12.29 | SPIR-V from the kernel subset, judged by spirv-val | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `gate:wasm-second-interpreter` | 12.2 | a second interpreter tells a fault of the first from one of the slice | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `lane:L2-x86-bare16` |  | 16-bit x86 without DOS; the boot takes 0.10 s | v0.6.x | `bare16-later`: L2-x86-bare16 stays in v0.6.x ([source](v0.4.1/grill_me_questions_decisions.md)) |
| `lane:L4-wasm32` | 12.1 | Add the `L4-wasm32` lane (lane record) | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `lane:gpu-opencl` | 12.30 | kernels run on a real GPU, for those who have one | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `lane:neon-accel` | 12.25 | hpc_accel with NEON under qemu-aarch64 | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `library:cuda-wrapper` | 12.32 | Add the CUDA/NVRTC wrapper in `hpc_accel` (ledger entry, scalar-reference diff) | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `library:opencl-wrapper` | 12.31 | Add the OpenCL wrapper in `hpc_accel` (ledger entry, scalar-reference diff) | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `library:simd-kernels` | 12.24 | hand-written SIMD kernels as Tier 0 | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `library:t_os-mpi` | 12.26 | the MPI adapter of t_os | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `tool:audit-ai-trace` | 8.43 | the report of which code an agent wrote | v0.6.x | `rev83-Q6`: audit --tiers and audit --ai-trace (CP 8.42, 8.43) move past v0.6.0 ([source](v0.4.0/STATE.md)) |
| `tool:audit-tiers` | 8.42 | the report of tiers and of what one tier spreads to another | v0.6.x | `rev83-Q6`: audit --tiers and audit --ai-trace (CP 8.42, 8.43) move past v0.6.0 ([source](v0.4.0/STATE.md)) |
| `tool:export-wasm` | 12.3 | Add `export --wasm` | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `tool:gen-kernel` | 12.27 | the GPU kernel subset and its generator | v0.6.x | `rev83-Q2`: 18 breadth cards (WASM, user-mode lanes, HPC/GPU) to wave 2 ([source](v0.4.0/STATE.md)) |
| `gate:L0-export-parity` |  | what is exported behaves as the slice that was verified | v0.7.0 | `rev9-crucible`: all four gates of v0.7.0 stay there; their subject is the C slices and the seed path, then user slices ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:L4-crash` |  | a crash at any point leaves the saved state whole | v0.7.0 | `rev9-crucible`: all four gates of v0.7.0 stay there; their subject is the C slices and the seed path, then user slices ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:L4-mcdc` |  | every condition alone decides an outcome in some test, on what is exported | v0.7.0 | `rev9-crucible`: all four gates of v0.7.0 stay there; their subject is the C slices and the seed path, then user slices ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:L4-objequiv` |  | the builds of GCC and Clang at every level do the same | v0.7.0 | `closure-gates-2026-12-13`: bug-class closure gates table ([source](roadmap.md)) |
| `gate:L0-test-provenance` |  | who wrote a test, and from what | v0.8.0 | `rev9-firewall`: test provenance, tautology detection and the other checks of v0.8.0 stay there ([source](research/path-to-ambrosia_decisions.md)) |
| `gate:T-L4-TAUTOLOGY` |  | a test that cannot fail | v0.8.0 | `rev9-firewall`: test provenance, tautology detection and the other checks of v0.8.0 stay there ([source](research/path-to-ambrosia_decisions.md)) |
| `lane:L3-xtensa` |  | Xtensa: register windows, code in flash or in RAM | c-mastery-gate | **no ruling** |
