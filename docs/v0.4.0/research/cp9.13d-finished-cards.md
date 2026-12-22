# CP 9.13d: the finished cards on the path to Ambrosia and OlympOS

Andrew asked on 2026-12-22 whether the finished work is tied to the path as well. CP 9.13c had checked the finished cards against their own promises, not against the path. This table does the second. `docs/path.md` is the path; an open card carries its own `Serves` row, and so does every card closed from CP 9.13d on.

| How | Cards | Meaning |
| :- | -: | :- |
| direct | 163 | a later step or an open card runs, extends or ships what the card built |
| indirect | 60 | it keeps the project correct, fast or in order for the steps after it; nothing builds on it by name |
| none | 8 | live code or a record that serves the users of v0.4.0; no later step names it |

231 finished cards. Four reviewers proposed the rows; every `none` was searched for in the open cards and the later drafts, every claim that a card works against a later step was read at its source, and 11 rows were corrected. A reading aid, not a gate: nothing tests it.

**No finished card works against the path.** Two were questioned. The generated-source support of CP 4.7 brought bison and flex into the image: the v0.5.0 draft replaces them or asks Andrew for a reason (`docs/v0.5.0/draft.md`). Three automatic fixes (CP 8.18, 8.40) act on findings only Cppcheck reports: they need our own rules before Cppcheck retires, which v0.6.0 decides (`docs/research/go-until-ambrosia_decisions.md`, Q4).

| Card | What it built | Criterion | Serves | How | Why |
| :- | :- | :- | :- | :- | :- |
| 0.0 | Install the Rev 8.1 plan pack into the Tartarus repo at `docs/v0.4.0/` (plan.md, RESUME.md, STATE.md, checkpoints/); needs Andrew's go-ahead | E1 | v0.4.1.release | indirect | the plan pack is still the record later card files and STATE.md are read from |
| 0.1 | Generate the version from one `VERSION` file | E10 | v0.5.0.upgrade | direct | upgrade and version-skew compare a slice's version with the CLI built from VERSION |
| 0.2 | Pin base images by digest and checksum toolchain downloads | E1 | v0.4.1.release | indirect | the image every later gate runs in stays pinned and checksum-verified |
| 0.3 | Add the CI pull-request job | E1 | v0.4.1.release | indirect | the PR job still runs the gates of every later card |
| 0.4 | Add the nightly image CI job | E9 | v0.4.1.release | direct | card 13.22 puts make check-all, fuzz and mutation into this nightly job |
| 0.5 | Report image layer sizes and enforce the 4.5 GB cap with a per-release ratchet | E9 | v0.4.1.release | indirect | keeps every later image addition measured and under the 4.5 GB cap |
| 0.6 | Publish the digest-pinned GHCR image with an SBOM | E10 | v0.4.1.release | direct | card 14.9's README first-check pulls this published image by its digest |
| 0.7 | Auto-pull the pinned image from the CLI | E10 | v0.4.1.release | direct | card 14.9's first-check command relies on the auto-pull of the pinned image |
| 0.8 | Ship release binaries with `install.sh` and `go install` | E10 | v0.4.1.release | direct | card 14.9 runs install.sh verbatim in a clean container in CI |
| 0.9 | Commit the foreign-dependency ledger with a shrink-only CI check | E11 | v0.6.0.front-end | indirect | its replace-by-v0.6.0 rows name what our own front end must replace |
| 0.10 | Fix the uninitialized `res` read in `cmd_diff` | E1 | v0.5.1.cores | indirect | the fix and fixture 65_ stay in t_diff, which card 13.17 re-locks |
| 0.11 | Check the ignored `fwrite`/`putchar` returns in `tartarus-core` | E6 | c-mastery-gate.seed | indirect | the tartarus-core card 13.21 rebuilds keeps checking its write returns |
| 0.12 | Rename `t_cscan`'s `T_TIER_*` constants to triage classes | E8 | c-mastery-gate.seed | indirect | keeps tier meaning compliance tier, as the Tier 0 seed assumes |
| 0.13 | Make the runtime UART output iterative and put the runtimes under L1 | E6 | ambrosia-stage1.runtime | direct | card 13.20 brings these same runtimes to Tier 0 with zero deviations |
| 1.1 | Define Diagnostic v2 and report schema 2 | E7 | v0.4.1.classes | direct | every new bug-class catcher must emit these v2 diagnostics and fingerprints |
| 1.2 | Add diagnostic budgets and fingerprint grouping | E7 | v0.4.1.classes | indirect | caps and groups the larger finding sets each new catcher adds |
| 1.3 | Feed repeated fingerprints into the circuit breaker | E7 | c-mastery-gate.agents | direct | the escalation report extends this breaker message and its repeat counts |
| 1.4 | Emit SARIF 2.1.0 | E7 | v0.4.1.release | indirect | card 13.22 validates the format and 12.11 uploads it from CI |
| 1.5 | Add the `tartarus fix` engine | E7 | v0.4.1.classes | indirect | the fixes each new catcher's rule declares still run through this engine |
| 1.6 | Gate every rule on `TestEveryRuleIsAgentNative` | E7 | v0.4.1.classes | direct | every rule the later catchers add must pass this gate |
| 1.7 | Attach a `repro` command to every failing gate | E7 | v0.4.1.classes | direct | gates the later catchers add must carry a repro; the schema test checks |
| 1.8 | Serve `tartarus mcp` over stdio with `--print-config` | E7 | c-mastery-gate.agents | direct | card 14.7 installs this server in each agent's harness |
| 2.1 | Symbolize sanitizer traces to `file:line:col` | E7 | v0.4.1.classes | direct | the sanitizer catchers the bug-class sweep adds report through this parser |
| 2.2 | Parse guest assert markers into `file`/`line` fields | E7 | v0.4.1.lanes | direct | a new lane's runtime must keep this marker grammar the parser reads |
| 2.3 | Locate LEON3 traps with addr2line and an objdump excerpt | E7 | v0.4.1.lanes | indirect | keeps LEON3 lane failures located in the all-lane differential |
| 2.4 | Locate DOS crashes through the Watcom map file | E7 | v0.4.1.lanes | indirect | keeps 16-bit DOS failures located in the all-lane differential |
| 2.5 | Commit the facts-only MISRA C:2025 table | E8 | v0.5.1.cores | direct | pins the 223/173 guideline facts every later MISRA table and claim rests on |
| 2.6 | Add the opt-in licence-holder text hook | E8 | none | none | front door only: a licence holder's own rule notes; no later step names it |
| 2.7 | Build the guideline coverage table and `explain --misra` | E8 | v0.5.1.cores | direct | cores in v0.5.1 are brought to the v0.4.0 coverage this table classifies |
| 2.8 | Re-key the legacy Cppcheck map to 2025 numbering | E8 | v0.6.0.front-end | indirect | keeps user-facing guideline numbers 2025 until Cppcheck retires at the v0.6.0 front end |
| 2.9 | Write the enforcement plan and the Tier 0 GRP: every C90 Required → Mandatory, Advisory → Required, 19.2 Disapplied | E8 | v0.5.1.cores | direct | the Tier 0 categories the GRP resolves are the rules each core is brought to |
| 2.10 | Generate the Dir 1.1 implementation-defined profile per lane | E3 | olympos-poc.machine | direct | card 12.20's new riscv64 lane must ship its own probed Dir 1.1 profile |
| 2.10a | Ship Watcom's own 16-bit math libraries so `L2-dos` really runs in 16-bit mode | E2 | v0.4.1.lanes | indirect | the 16-bit DOS lane it made real still runs in the lane differential |
| 2.11 | Fail unrecorded suppressions and enforce zero deviations in Tier 0 | E8 | v0.5.1.cores | indirect | every core brought to v0.4.0 must still show no suppression to the GCS |
| 2.12 | Baseline Tartarus's own pre-existing findings (shrink-only) | E8 | v0.5.1.cores | indirect | the shrink-only check holds the later core rewrites to no new own findings |
| 2.13 | Add `tartarus audit --gcs` | E8 | v0.5.1.cores | direct | cards 13.7, 13.8 and 13.12 verify each core with audit --gcs |
| 2.14 | Publish the compliant-mechanism catalogue | E8 | v0.5.1.cores | indirect | the catalogue is the reasoning behind the compliance each core is brought to |
| 2.15 | Build the C90 undefined-behaviour ledger | E8 | v0.5.0.semantics | direct | the residual undefined-behaviour list is what the Tier 0 semantics rules must close |
| 2.15a | Add the `L1-c23-forward` gate | E2 | v0.5.1.cores | indirect | every core brought to v0.4.0 must still compile as strict C23 |
| 2.16 | Record compiler-enforced guidelines with fixtures | E8 | v0.5.1.cores | indirect | the compiler-evidence fixtures back the enforced rows the later cores must keep |
| 2.17 | Add locked per-slice review attestations | E8 | v0.5.1.cores | indirect | later cores carry the .tartarus-review.json attestations that audit --gcs reads |
| 2.18 | Give every C90 directive an owner and an evidence kind | E8 | v0.5.1.cores | indirect | the directive owners and evidence kinds the later GCS rows still read |
| 3.1 | Introduce manifest schema v2 | E8 | c-mastery-gate.seed | direct | card 13.21 declares tartarus-core kind: executable, a manifest v2 field |
| 3.2 | Define the tier × gate matrix | E8 | v0.4.1.classes | indirect | each new bug-class catcher's gate needs a row in this matrix |
| 3.3 | Add the lane registry with toolchain provenance | E3 | v0.4.1.lanes | direct | a new machine is a row in this lane table, with provenance |
| 3.4 | Accept isolated `.S` files in Tier 0 slices | E2 | tier-1.generators | direct | generated Tier -1 assembly is written into the .S slices this card made legal |
| 3.5 | Replace the runtime assert with `write` + trap in isolated `.S` | E8 | ambrosia-stage1.runtime | direct | card 13.20 brings this shared runtime assert to Tier 0 with zero deviations |
| 3.6 | Add `fault_class` with signal-status decoding | E7 | v0.4.1.guards | indirect | keeps a guard's verdict honest by naming the fault class, not exit -1 |
| 3.7 | Contract-lock `negative_probes` | E2 | v0.4.1.guards | direct | locked negative probes are the failing examples each guard must reject |
| 3.8 | Ship Provenance Stamp v2 | E8 | c-mastery-gate.seed | indirect | every Tier 0 file the seed adds must carry a v2 stamp |
| 3.9 | Add `T-STAMP-UNJUSTIFIED` | E8 | v0.5.0.windows | indirect | the Windows pilot's non-portable files must prove their stamps are justified |
| 3.10 | Add the `T-L0-TIER-CONTAGION` firewall | E8 | v0.5.0.windows | indirect | the Windows pilot's non-portable slices must not leak into Tier 0 |
| 3.11 | Report non-portable code loudly | E8 | v0.5.0.windows | indirect | the Windows pilot's slices print this NON-PORTABLE banner and ratio |
| 3.12 | Add `tartarus upgrade --to 0.4.0` | E1 | v0.5.1.apis | direct | card 10.1 bumps rulebook_rev to 4 with migration fixtures run through upgrade |
| 4.0a | Enforce the clean-room process (visibility boundary, `L0-cleanroom-spec`, locked `clean_room`, `T-L0-CLEANROOM-SIMILARITY`, JSON evidence log & `audit --clean-room`) | E5 | v0.4.1.guards | direct | clean-room rules and evidence claims join the guard-fire and honest-verdict sweep |
| 4.0b | Clean-room redo of `core/t_sha256` from FIPS 180-4 | E6 | v0.5.1.cores | direct | card 13.12 re-wires this clean-room core into L4-bench and the v0.4.0 rulebook |
| 4.0c | Clean-room redo of `core/t_json` (parser + escaper) as Tartarus's own, per RFC 8259 | E6 | v0.5.1.cores | direct | card 13.8 re-wires this clean-room core into L4-bench and the v0.4.0 rulebook |
| 4.1 | Add Tier 1 `c89_lp64` with the `tartarus_u64opt.h` operator header | E2 | v0.4.1.guards | direct | T-L1-TIER0-U64OPT and the non-portable-64-bit skip reason must fire honestly |
| 4.2 | Parameterize the gates by `c99`/`c11`/`c17` | E8 | olympos-poc.image | direct | card 11.9 defaults export --std from StdFlag's per-compliance answer |
| 4.3 | Apply the per-dialect MISRA floor | E8 | v0.4.1.guards | direct | each dialect's MISRA floor rows are claims the honest-verdict sweep must cover |
| 4.4 | Carve out `c23_strict` with no MISRA claim | E8 | olympos-poc.image | direct | card 11.9 takes -std=c23 from this tier and keeps the no-claim banner |
| 4.5 | Add the `gnu*_linux` Tier 3 with `-fanalyzer` and GNU inventory | E8 | v0.4.1.guards | direct | L1-gnu-inventory counts and the analyzer fixture must keep firing honestly |
| 4.6 | Add the `gnu11_kernel` profile | E8 | v0.4.1.classes | direct | KERNEL-FLOAT's only registered catcher is this profile's T-L1-KERNEL-NO-FLOAT |
| 4.6a | Add the C++ tiers `cxx17_strict`, `cxx20_strict`, `cxx23_strict` and the GNU C++ tiers `gnu++17_linux`, `gnu++20_linux`, `gnu++23_linux` to the contract | E8 | v0.4.1.guards | direct | six C++ tiers' no-claim and skipped-gate reasons must stay honest |
| 4.6b | Compile and check C++ slices with C++ drivers | E2 | v0.6.0.lint | direct | card 13.24's C++ hygiene gate reuses the C++ driver and lint modes |
| 4.6c | CBMC best effort for C++ and GNU, with honest skips | E1 | v0.4.1.guards | direct | CBMC's C++/GNU skips must name construct and file:line, never silently skip |
| 4.6d | A C++ reference slice, C++-aware triage and teaching text | E7 | c-mastery-gate.agents | direct | card 14.8 rewrites the persona, guide and README text this card wrote |
| 4.7 | Verify generated sources at their declared tier (pinned bison/flex: ledger entry + measured image delta) | E11 | olympos-poc.memory | direct | kernel pool and container slices' generated tables verify through generated[] |
| 4.8 | Import `compile_commands.json` in `triage --compdb` | E7 | v0.5.0.inventory | direct | card 14.6 adopts the reference verifier from its compile_commands.json |
| 4.9 | Add adopted mode, with C++ TUs as `cxx*_strict` slices (pre-C++17 TUs as passengers) | E4 | v0.5.0.inventory | direct | card 14.6 adopts the reference verifier as-is with this adopted mode |
| 4.10 | Add the per-rule, per-leak adopted ratchet | E4 | v0.5.0.inventory | direct | card 14.6 records its LSan leak baseline through this ratchet |
| 4.11 | Add `exec_oracle` | E4 | v0.5.0.inventory | direct | card 14.6 runs the reference test command as an exec_oracle |
| 4.12 | Add `tartarus migrate` with the shrink-only `TierRatchet` | E6 | v0.5.0.upgrade | direct | the upgrade path chains migrate one rung per step under TierRatchet |
| 4.13 | Add `tartarus build` | E3 | none | none | front door only: compile-only builds per lane; no later step names it |
| 4.14 | Add persona guides | E7 | c-mastery-gate.agents | direct | card 14.8 updates the ten persona guides and the rule index |
| 4.15 | Add the `tartarus gen` code-generator framework with `gen check` | E2 | tier-1.generators | direct | card 12.33's generated call gates and thunks use this gen framework |
| 5.1 | Read a cycle counter from isolated `.S` per lane | E2 | tier-1.speed | direct | the one timing rule's kernels and C89 twins read this cycle counter |
| 5.2 | Add the C89 bench harness and `tartarus bench` | E2 | tier-1.speed | direct | the one timing rule measures kernels through this bench harness |
| 5.3 | Add `L4-size` budgets | E2 | v0.4.1.baseline | direct | card 9.13g records every core's per-lane size from L4-size |
| 5.4 | Add `L4-asm-check` | E2 | v0.4.1.classes | direct | ABI-ASM's registered catcher in bug-classes.json is this gate |
| 5.5 | Add `L4-bench` against `bench_oracle` | E5 | tier-1.speed | direct | the one bench-verdict timing rule reuses its ratio and A/A rounds |
| 5.6 | Add the content-addressed gate-result cache | E1 | v0.4.1.speed | direct | cards 9.13a and 9.13e extend this content-addressed gate cache |
| 5.7 | Record the macro baseline, add hidden-site-ID `t_assert` with production open-coding, and pass the zero-penalty gate | E2 | v0.7.0.coverage | direct | open-coded macro-free asserts are the defensive sites classified per site id |
| 5.8 | Add deterministic site ids, the per-build site table, per-site CBMC properties over every input, guest decoding and `T-L1-ASSERT-FORM` | E2 | v0.7.0.coverage | direct | v0.7.0 keys its defensive-site classification on CP 5.8's hidden site ids |
| 5.9 | Replace `T_STATIC_ASSERT` with manifest `static_checks` probed per selected lane and delete it | E2 | olympos-poc.devices | direct | card 12.21's fixmap window slots hold their 0x1000 size with static_checks |
| 5.10 | Migrate every `T_ASSERT` to `t_assert`, delete the macro and enforce `T-L1-NO-FN-MACRO` on all Tartarus-owned C with an empty allow-list | E8 | v0.6.0.lint | direct | T-L1-NO-FN-MACRO with an empty allow-list is reference lint behaviour |
| 5.11 | Replace the `extern "C"` blocks and the dual-mode inline switch with export-generated `.hpp` wrappers and per-target headers | E2 | v0.5.0.upgrade | direct | the ladder's C++ re-parent keeps its shell on the exported .hpp |
| 5.12 | Remove the remaining conditional directives and enforce `T-L1-PP-ALLOWLIST` with its `explain`/`guide` teaching | E8 | v0.6.0.lint | direct | T-L1-PP-ALLOWLIST and the one-guard rule stay reference lint behaviour |
| 5.12a | Convert the Tier 0 object-like constants to typed `enum`/`const`, `gen table` output and `t_const`, and enforce `T-L1-OBJ-MACRO-ENUM` | E8 | v0.6.0.lint | direct | T-L1-OBJ-MACRO-ENUM and enum/const forms stay reference lint behaviour |
| 6.1 | Add the CBMC nondet helpers to the toolchain-injected verification header | E2 | v0.4.1.guards | direct | the sweep's harnesses take t_nondet_ and t_assume from this injected header |
| 6.2 | Add the wire primitives | E2 | v0.5.1.cores | direct | card 13.7 brings t_rtmath, which holds these wire primitives, to v0.4.0 |
| 6.3 | Add the bit primitives | E2 | v0.5.1.cores | direct | card 13.7 brings the t_rtmath functions holding these bit primitives |
| 6.4 | Add the opaque `t_u64` API with the 32-bit pair backend | E2 | v0.5.1.apis | direct | the opaque t_u64 call set is one of the core APIs the freeze reviews |
| 6.5 | Add the native LP64 `t_u64` backend, selected per lane | E2 | v0.5.1.apis | direct | both backends answer one t_u64 API, the thing the freeze reviews |
| 6.6 | Forbid dependence on the `t_u64` representation | E8 | v0.6.0.lint | direct | T-L1-U64-OPAQUE is a libclang AST rule the owned front end must match |
| 6.7 | Add the non-aliasing promise: entry non-overlap assert plus opt-in export `restrict` | E2 | v0.5.1.cores | direct | t_ranges_disjoint and its restrict export are re-verified with t_rtmath |
| 6.8 | Add `t_hot_assert`, removed only by `export --release-hotpath` after a fresh per-site CBMC proof | E2 | v0.5.0.inventory | indirect | card 14.6 counts the hot-assert conditions the verifier must prove |
| 6.9 | Add word-wise `t_secure_zero_u32` | E2 | v0.5.1.cores | direct | core/t_sha256, wired by card 13.12, wipes its schedule word-wise with this |
| 6.10 | Add `t_emit_f64_bits` and the `-ffp-contract=off` policy | E2 | v0.4.1.classes | direct | L4-fp-modes and the fused-op rule close the x87 rounding class |
| 6.10a | Add the `t_f64` reference multiply and its lane twins | E2 | v0.4.1.classes | direct | per-lane multiply targets proven equal close the double-rounding class |
| 6.10b | Add the `t_f64` reference divide and route Tier 0 multiply and divide through `t_f64` | E2 | v0.4.1.classes | direct | correctly rounded divide and T-L1-F64-OP close the same class |
| 6.10c | Shrink runtime assembly to the minimal port kit | E6 | tier-1.generators | direct | Tier -1 admits only the irreducible assembly the port kit enumerates |
| 6.11 | Add compensated summation `t_f64_sum` | E2 | v0.5.1.cores | direct | t_f64_sum lives in the t_rtmath files card 13.7 brings to v0.4.0 |
| 6.12 | Add saturating `t_q15`/`t_q31` fixed point | E2 | olympos-poc.interrupts | direct | card 13.2's filter runs on t_q15 beside its interrupt handler |
| 6.12a | Run slice tests on 32-bit DOS too | E3 | v0.4.1.lanes | direct | card 12.22's lane differential runs the 32-bit DOS lane this card executes |
| 7.1 | Declare the storage policy without allocation | E2 | v0.4.1.release | indirect | memory policy and stamp checked by every later gate; no later step extends it |
| 7.2 | Build `t_arena` over caller-supplied storage | E2 | v0.7.0.binaries | direct | roadmap v0.7.0 L4-objequiv adds t_arena rewind/reset effective-type canaries; slice still live |
| 7.3 | Add `t_arena_add_chunk` | E2 | v0.7.0.binaries | direct | t_arena chain stays live; same rewind/reset gates and v0.6.x fault sweep run it |
| 7.4 | Build the resident paged-storage core | E2 | olympos-poc.memory | direct | page space under every paged container and 13.3's frame allocator |
| 7.5 | Build `t_pool` on paged storage with packed handles | E2 | olympos-poc.memory | direct | path.md names card 7.5; 13.3 builds examples/kernel_frames on t_pool |
| 7.6 | Build `t_vec`, the sanctioned worklist | E2 | v0.5.0.inventory | direct | built as the worklist a verifier uses instead of recursion; card 14.6 ticks it off |
| 7.7 | Enforce the Rule 17.2 recursion ban in Tiers 1–3 with a `t_vec` worklist fix hint | E8 | v0.4.1.guards | indirect | recursion ban fires in every tier with its t_vec hint; keeps later code clean |
| 7.8 | Build `t_map` with byte-string and `u32` keys | E2 | v0.5.0.inventory | direct | built for a verifier's identifier tables; card 14.6 ticks it off |
| 7.9 | Add `t_str` views and the cursor reader | E2 | c-mastery-gate.seed | direct | t_opt depends on t_str; 13.21 ships tartarus-core on t_opt |
| 7.10 | Add `t_str` number parsing | E2 | v0.4.1.lanes | direct | card says 12.22 re-runs its diff-exec on later lanes; no callers today |
| 7.11 | Build the `t_sb` string builder on static or paged storage | E2 | v0.6.x.workspace | direct | 13.4's report slice formats output with t_fmt; t_sb paged builder still live |
| 7.12 | Add the `t_os` core adapter for I/O and exit status (POSIX and UART backends) | E2 | olympos-poc.threads | direct | 9.12's t_threads creates threads through the t_os thread adapters |
| 7.12a | Cut L5-cbmc wall time with no loss of assurance | E1 | v0.4.1.speed | indirect | parallel L5 jobs and --no-formal only cut check time |
| 7.13a | Fold per-lane implementation selection into one selection model | E1 | v0.4.1.lanes | direct | one predicate over lane facts; later lane rows add data to it |
| 7.13b | Make each test its own program, selected per lane, with an expected exit status | E1 | v0.4.1.release | indirect | per-program tests and test_exit are the test model everywhere; no step names it |
| 7.13 | Add the generated `.S` OS-call thunk fallback for lanes whose headers lack strict-C89 declarations | E2 | v0.4.1.release | indirect | thunk fallback serves OS calls on lanes lacking declarations; arch code still live |
| 7.13c | Make the sanitizers see the memory a thunk's system call reads and writes | E1 | v0.4.1.guards | indirect | sanitizer hooks keep thunk gates honest; nothing later builds on them |
| 7.13d | Run OS-calling slices on real Linux kernels: SPARC (sun4u) and native i386 | E2 | v0.4.1.lanes | direct | kernel rows make a CPU family a lane-table row; 12.22 re-runs every lane |
| 7.13e | Add the sparc64 (LP64 big-endian) lane, its thunks and its kernel row | E2 | v0.4.1.lanes | direct | sparc64 lane and kernel row are lane-table rows; 12.22 compares every lane |
| 7.14 | Add `t_os` clocks and wait/notify | E2 | olympos-poc.threads | direct | t_threads parks on t_os_wait and wakes with t_os_notify |
| 7.15 | Add `t_os` signal flags | E2 | none | none | library only: signal flags for hosted programs; no later step names it |
| 7.15a | Faster iteration with zero capability or accuracy loss | E1 | v0.4.1.speed | indirect | one verification, keyed cache and CPU headroom only cut check time |
| 7.16 | Add `t_os` floating-point environment control | E2 | v0.4.1.classes | indirect | sets the rounding modes that the v0.4.1 floating-point rerun needs |
| 7.17 | Add `t_os` sockets and event polling | E2 | none | none | library only: sockets and poll; no later step names it |
| 7.17a | Faster `make dogfood` and `make test-e2e` with zero capability or accuracy loss | E1 | v0.4.1.speed | indirect | proof cache and scoped cleanup only make verification faster |
| 7.18 | Add the spill adapter and the lane paging policy | E2 | v0.6.x.faults | direct | roadmap v0.6.x L4-faultsweep drives t_spill through every file failure |
| 7.19 | Add the `L4-spill` fault-injection lane (lane record: `doctor` probe, Dir 1.1 profile; no new tool, image delta 0) | E2 | v0.6.x.faults | direct | its fault backend is what the v0.6.x fault sweep extends |
| 7.19a | Page `t_map` and `t_sb` through the spill store and pass `L4-spill` on them | E2 | none | none | library only: paged map and string builder; no later step names it |
| 7.19b | Run the E2E suite in parallel, build each fixture once, and select affected tests per checkpoint | E1 | v0.4.1.speed | indirect | parallel E2E, shared fixtures and affected selection only cut suite time |
| 7.19c | Write new E2E tests as transcripts replayed by a small runner | E1 | v0.4.1.release | indirect | transcript runner keeps new E2E tests as data; C-runner replay plan moved with Go |
| 7.19d | Mount the runner from the host and settle the gate key design | E1 | v0.4.1.speed | indirect | host-mounted runner and gate-key design only shorten the verify loop |
| 7.19e | Key each gate on its own code closure | E1 | v0.4.1.speed | indirect | per-gate code-closure keys only cut cache misses |
| 7.19f | Give every L5 harness its own time budget and name slow harnesses | E1 | v0.4.1.speed | indirect | per-harness L5 timing budgets only make L5 visible and faster |
| 7.19g | Choose the L5 assert form per program by measurement | E1 | v0.4.1.speed | indirect | measured assert-form table only makes L5 proofs faster |
| 7.19h | Add `scripts/checkpoint-close.sh` | E1 | v0.4.1.release | indirect | close script keeps index, STATE and budget counts honest; still used |
| 7.19i | Generate the skill command list and the rule docs | E1 | v0.4.1.release | indirect | generated skill commands and rules keep agent docs in step; still checked |
| 7.19j | Add `scripts/drift-check.sh` for every remaining sync edge | E1 | v0.4.1.release | indirect | drift-check reports sync edges in session preflight, not in a step |
| 7.19k | Add `scripts/card-verify.sh` | E1 | v0.4.1.release | indirect | card-verify runs a card Verify block; used by closes only |
| 7.19l | Print report figures and the next `/goal` block by script | E1 | v0.4.1.release | indirect | report and goal-block scripts serve reports only; no step uses them |
| 7.20 | Build `t_host` on `t_os` (POSIX and UART; the Win32 fixture lands in M12) | E2 | c-mastery-gate.seed | direct | 13.21 builds tartarus-core as an executable on t_host; t_cscan CLI too |
| 7.21 | Add `t_opt` over `t_host` argv | E2 | c-mastery-gate.seed | direct | 13.21's tartarus-core parses its arguments with t_opt |
| 7.22 | Add `t_topo` | E2 | v0.5.0.inventory | direct | built for a verifier's symbol order; card 14.6 ticks it off |
| 7.23 | Promote `examples/ringbuf` to `core/t_ring` | E2 | olympos-poc.threads | direct | t_threads worked example queues on t_ring; need says queues ready |
| 7.24 | Add `t_list` over `t_pool` | E2 | olympos-poc.threads | indirect | built for run queues, which a kernel needs; no ruling says the proof of concept takes it |
| 7.25 | Add `t_sort` | E2 | none | none | library only: replaces qsort and bsearch for users; no later step names it |
| 7.26 | Add `t_prng` on `t_u64` | E2 | v0.4.1.lanes | direct | card says 12.22 re-runs its 1,000-output diff-exec on every lane |
| 7.27 | Enforce the replacement invariant | E8 | v0.4.1.guards | indirect | replacement invariant keeps rule hints honest; amended 2026-12-19, no step extends it |
| 8.1 | Scaffold `checks_misra25.cpp` and the rule test harness | E8 | v0.6.0.lint | direct | the rule table, dialects and fixture harness every trusted lint rule is built on |
| 8.2 | Extend the tentative-definition check to Rules 8.18 and 8.19 | E8 | v0.6.0.lint | direct | T-L1-NO-TENTATIVE-DEF's 8.18 and 8.19 fixtures are reference lint behaviour |
| 8.3 | Check Rule 11.11 with a `!= NULL` fix-it | E8 | v0.6.0.lint | direct | T-M25-R11-11 with its != NULL machine fix is a reference rule |
| 8.4 | Check Rule 17.7 with a `(void)` fix-it | E8 | v0.6.0.lint | direct | T-M25-R17-7 and its suggested (void) fix stay in the reference lint |
| 8.5 | Check Rule 19.3 | E8 | v0.6.0.lint | direct | T-M25-R19-3 is the reference detector the 19.3 coverage row rests on |
| 8.6 | Add the Tartarus tagged-union rule that replaces Rule 19.2 | E8 | v0.6.0.lint | direct | T-L1-TAGGED-UNION replaces disapplied 19.2; the reference lint keeps both |
| 8.7 | Check Rule 11.4 everywhere in Tier 0 | E8 | v0.6.0.lint | direct | T-M25-R11-4, with no MMIO exception, is a reference rule |
| 8.8 | Check Rules 18.2 and 18.3 | E8 | v0.6.0.lint | direct | T-M25-R18-2 and R18-3 keep their fixtures in the reference lint |
| 8.9 | Check Rule 18.6 | E8 | v0.6.0.lint | direct | T-M25-R18-6 escape detector and its fixtures stay the reference |
| 8.10 | Guard float boundaries (Dir 4.15) | E8 | v0.6.0.lint | direct | T-M25-D4-15 guard check and its UBSan note are reference behaviour |
| 8.11 | Track taint at `t_os` and `t_host` boundaries (Dir 4.14) | E8 | v0.6.0.lint | direct | T-M25-D4-14 taint rule and taint_sanitizers manifest field remain reference behaviour |
| 8.11a | Guard against loosening: strictness ratchet with Andrew-signed ledger | E1 | v0.4.1.guards | direct | the honest-verdict step runs under this ratchet; a weakened guard needs Andrew's signature |
| 8.11b | Replace the `t_f64` Dir 4.15 exemptions with a detected mechanism | E8 | v0.6.0.lint | direct | pos_checked_div and the removed t_f64 exemption are the reference Dir 4.15 behaviour |
| 8.11c | `L4-win-llp64` drops only the diagnostics located in mingw headers | E1 | v0.4.1.guards | indirect | L4-win-llp64 now keeps the slice's own error, so its verdict is honest |
| 8.11d | A Tier 0 slice that CBMC cannot read fails `L5-cbmc` | E1 | v0.4.1.guards | direct | a Tier 0 slice with no proof now fails; the guard fires |
| 8.12 | Check typographically ambiguous identifiers (Dir 4.5) | E8 | v0.6.0.lint | direct | T-M25-D4-5 look-alike finding with related locations is reference rule behaviour |
| 8.13 | Require sized numeric typedefs (Dir 4.6) | E8 | v0.6.0.lint | direct | T-M25-D4-6 sized-typedef rule and its fixtures stay in the reference |
| 8.14 | Check struct hiding (Dir 4.8) | E8 | v0.6.0.lint | direct | T-M25-D4-8 opaque-header rule is reference behaviour with fixtures |
| 8.15 | Register Dir 4.9 on the function-like-macro check | E8 | v0.6.0.lint | direct | Dir 4.9 rides T-L1-NO-FN-MACRO, which the reference lint still reports |
| 8.16 | Expand the legacy `misra_map` to the remaining rules | E8 | v0.6.0.lint | direct | its map and three Mandatory fixtures are what let v0.6.0 retire Cppcheck |
| 8.17 | Tag guidelines with Addendum 5 CWE ids | E7 | v0.4.1.classes | direct | the release review reads the CWE table beside the bug-class table |
| 8.18 | Wire the fix-producer registry into `tartarus fix` with the 10.3 producer | E7 | v0.5.1.cores | direct | card 13.6 self-audit runs tartarus fix --apply over every core |
| 8.19 | Extend `tartarus audit` with the contract-lock report (`--locks`) | E8 | none | none | report only: list of contract locks at a close; no later step names it |
| 8.20 | Complete the banned-library table | E8 | v0.6.0.lint | direct | T-L1-BANNED-HEADER and BANNED-LIBC tables with replacement rows are reference behaviour |
| 8.21 | Confine OS interfaces to `t_os` and ban `<stdio.h>`/`<time.h>` in Tier 0 | E8 | v0.6.0.lint | direct | T-M25-OS-CONFINE and the stdio/time ban are reference lint behaviour |
| 8.21b | One system-call stub per CPU: shrink the hand-written assembly | E6 | olympos-poc.machine | direct | the one per-CPU stub file carries the kernel init's t_kernel_sys labels |
| 8.21d | Verify fast: one fresh run feeds the rest, a five-minute preflight, a guarded amend | E1 | v0.4.1.speed | direct | every later card close runs the five-minute preflight and one fresh-run spine |
| 8.21e | Hecatoncheires: verify faster with binary-keyed results and slices side by side on the island | E1 | v0.4.1.speed | direct | binary-keyed reuse and the slice scheduler run in every later verify and dogfood |
| 8.21h | The strictness guard sees names held in constants | E1 | v0.4.1.guards | direct | kind g now catches const-held names, so the ratchet no longer needs L-017's convention |
| 8.21i | Slice tests out of `internal/gates`: a gate edit re-tests only gate code | E1 | v0.4.1.speed | direct | internal/slicetest keeps slice tests out of the preflight's gate-code re-test |
| 8.21f | Near-assembly speed experiment: three routines, four ways | E5 | tier-1.speed | direct | its measured ratios set Tier -1's narrow form and twin admission rule |
| 8.21j | Close on a fast check; the full fresh run trails one card behind | E1 | v0.4.1.speed | direct | the close runs the fast check; the trailing full run gates the next card |
| 8.21g | Plan coherence: every bug class caught in v0.4.1, every item in one place | E1 | v0.4.1.classes | direct | docs/bug-classes.json and plan-coherence.sh are the class-gap tool that step checks |
| 8.21c | DOS without assembly, and a smaller LEON3 crt0 | E6 | v0.4.1.lanes | direct | the lane-table step's startup generator regenerates this LEON3 crt0 for every lane |
| 8.21k | Timing you can trust: rounds in fresh processes and a quiet host | E5 | tier-1.speed | direct | fresh-process rounds and quiet mode make the one timing rule's A/A band honest |
| 8.21l | Timing follow-ups: quiet mode everywhere, one paired rule, interrupts off the bench CPUs | E5 | tier-1.speed | direct | JudgeWithRetry's 5% ceiling and quiet mode everywhere back every paired timing |
| 8.21a | Resource balance: handle-leak gate and Dir 4.13 | E8 | v0.4.1.classes | direct | bug-classes.json names card 8.21a catcher for RES-HANDLE-LEAK (gate, L5, Dir 4.13) |
| 8.22 | Close the essential-type gaps (10.2, 10.5, 14.1) | E8 | v0.6.0.lint | direct | the shared essentialType helper and 10.2/10.5/14.1 rules stay reference behaviour |
| 8.23 | Check pointer conversions and decays (11.1, 11.2, 17.12, 18.9) | E8 | v0.6.0.lint | direct | T-M25-R11-1, R11-2, R17-12, R18-9 fixtures remain the reference lint's rules |
| 8.24 | Check Rule 17.13 | E8 | v0.6.0.lint | direct | T-M25-R17-13 with its machine fix is a reference rule |
| 8.25 | Check Rule 21.15 | E8 | v0.6.0.lint | direct | T-M25-R21-15 pointee-compatibility rule and fixtures stay in the reference |
| 8.26 | Close the preprocessor gaps (20.1, 20.2, 20.6, 20.8) | E8 | v0.6.0.lint | direct | the four preprocessor-callback rules are reference behaviour with fixtures |
| 8.27 | Check reserved names and macros (20.15, 5.10) in source | E8 | v0.6.0.lint | direct | reserved-name table and 20.15/5.10 rules stay in the reference lint |
| 8.27a | Faster card close: slices side by side in the preflight, Go tests once | E1 | v0.4.1.speed | direct | the preflight's slices step now runs side by side and Go tests replay |
| 8.27b | Faster card close, part 2: the preflight test in its own package, the E2E suite without its long tail | E1 | v0.4.1.speed | direct | TestCardPreflight moved out and the E2E tail runs in parallel |
| 8.28 | Cap external identifiers at 31 significant characters (Rule 5.1) | E8 | v0.6.0.lint | direct | T-M25-R5-1 and --ext-ident-limit stay in the reference lint |
| 8.28a | Recognize live trailing verification across PID namespaces | E1 | v0.4.1.speed | direct | the trailing run's liveness signal is what every later close waits on |
| 8.28b | Raise this repo's own proof time limit to 210 s | E1 | v0.4.1.baseline | indirect | keeps sound L5 proofs from failing on battery; the cold times feed the baseline |
| 8.29 | Check unused labels and objects (2.6, 2.8) | E8 | v0.6.0.lint | direct | T-M25-R2-6 and R2-8 unused-label/object rules stay reference behaviour |
| 8.30 | Check escape-sequence termination (4.1) | E8 | v0.6.0.lint | direct | T-M25-R4-1 escape termination and its suggested fix stay reference behaviour |
| 8.31 | Forbid bit-fields in unions (6.3) | E8 | v0.6.0.lint | direct | T-M25-R6-3 union bit-field ban stays in the reference lint |
| 8.32 | Check evaluation order (13.2) with dynamic evidence | E8 | v0.6.0.lint | direct | T-M25-R13-2 with its diff-exec fixture is reference; it also catches the class |
| 8.33 | Check `sizeof` on array parameters (Mandatory 12.5) | E8 | v0.6.0.lint | direct | Mandatory 12.5 rule and Tier 0 and 1 fixtures stay in the reference |
| 8.33a | Warm the bench CPU until its clock is up | E5 | tier-1.speed | direct | bench timings start after this clock warm-up, so a battery climb is not measured |
| 8.34 | Check overlapping copies and assignments (Mandatory 19.1) with CBMC evidence | E8 | v0.6.0.lint | direct | T-M25-R19-1 and its CBMC overlap harness stay the reference |
| 8.35 | Check `<string.h>` size arguments (Mandatory 21.18) with ASan/CBMC evidence | E8 | v0.6.0.lint | direct | T-M25-R21-18 with ASan and CBMC fixtures stays reference behaviour |
| 8.36 | Check library-returned pointers (Mandatory 21.19, 21.20) | E8 | v0.6.0.lint | direct | R21-19/20, the tier0 bans and mech-explicit-state examples stay reference behaviour |
| 8.37 | Check that only allocated memory is freed (Mandatory 22.2) | E8 | v0.6.0.lint | direct | T-M25-R22-2 and the tightened T-L1-NO-MALLOC stay reference behaviour |
| 8.38 | Check stream lifecycle (Mandatory 22.4–22.6) | E8 | v0.6.0.lint | direct | T-M25-R22-4 to R22-6 stream rules stay in the reference lint |
| 8.39 | Gate C90 Mandatory coverage: every Mandatory rule has an enforcing owner (verification only, no new detector) | E8 | v0.4.1.guards | direct | its Mandatory-owner gate with a failing fixture each is the guard-fire model |
| 8.40 | Add the brace-structure fix producers (15.6, 15.7) | E7 | v0.5.1.cores | direct | the 15.6 and 15.7 producers run in card 13.6 self-audit fix --apply |
| 8.41 | Add the line-wrap fix producer (`T-L1-LINE-LEN` comments) | E7 | v0.5.1.cores | direct | the comment line-wrap producer runs in card 13.6 self-audit fix --apply |
| 8.44 | Reject feature-test macros in manifests and build flags (`T-L0-FEATURE-MACRO`) | E8 | v0.6.0.lint | direct | features.go and feature_macros_gen.h keep one list the lint also uses |
| 9.1 | Track mutex identity inter-procedurally | E8 | olympos-poc.threads | direct | its lock identities reach 11.7's workspace lock-order aggregate for a kernel |
| 9.2 | Build the cross-TU lock-order graph (Dir 5.2) | E8 | olympos-poc.threads | direct | 11.7 aggregates its lock_order graph across slices, giving olympos-poc.threads |
| 9.3 | Check Rules 22.11–22.15 | E8 | v0.4.1.guards | indirect | 22.11-22.15 enforced on c11 and c17 slices; fixtures fire, no step extends |
| 9.4 | Check Rules 22.16–22.20 | E8 | v0.4.1.guards | indirect | 22.16-22.20 and 21.26 enforced on c11 and c17 slices |
| 9.5 | Build `t_atomic_u32` on isolated `.S` and publish `t_ring` with acquire/release | E2 | olympos-poc.threads | direct | path.md names card 9.5; t_atomic_u32 and published t_ring are used |
| 9.6 | Add static atomic-ordering rules and the weak-memory limitation | E8 | olympos-poc.ordering | indirect | static ordering rules and the stated weak-memory limitation; that step adds the real check |
| 9.7 | Check the C11 atomics Rules 12.6 and 11.10 | E8 | v0.4.1.guards | indirect | 12.6 and 11.10 enforced on c11 and c17 slices; no step uses them |
| 9.8 | Build `t_spinlock` and `t_irq_save/restore` against a hook contract | E2 | olympos-poc.interrupts | direct | 12.16 wires its arch hook contract to real HAL bodies |
| 9.9 | Guard paging-container handles and pins with `t_spinlock` across threads (cross-thread spill, invalidation; TSan + CBMC) | E2 | none | none | library only: containers shared by threads; no later step names it |
| 9.10 | Add the cumulative stack call graph | E2 | olympos-poc.threads | direct | 9.12 picks t_threads stack classes from its stack.by_entry[] output |
| 9.11 | Add `t_os` thread primitives: create/join, affinity and NUMA placement | E2 | olympos-poc.threads | direct | 9.12's t_threads creates and places threads through these t_os adapters |
| 9.12 | Build the `t_threads` parked pool | E2 | olympos-poc.threads | direct | path.md names card 9.12; t_threads is the kernel thread pool |
| 9.13 | Check Dir 5.3 thread creation against `t_threads` | E8 | v0.4.1.guards | indirect | Dir 5.3 enforced on tiers 0-3, info for quarantine; no step extends it |
| 9.13a | Keep each slice's amendment count in its committed lock | E1 | v0.4.1.speed | direct | path.md names card 9.13a; every close reads the lock's spent count |
| 9.13b | Stop repeating work inside one checkpoint | E1 | v0.4.1.speed | indirect | one sandbox size and real E2E selection only make closes faster |
| 9.13c | Check every finished card against today's code | E1 | v0.4.1.guards | indirect | audit table of every finished criterion; TestFinishedCards keeps it honest |
