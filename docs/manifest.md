# tartarus.json manifest reference

Every slice has one `tartarus.json` at its root. `schema_version` picks the
shape: **1** (shipped through v0.3.0) or **2** (v0.4.0, M3 CP 3.1). A v1
manifest loads and hashes exactly as it did before v2 existed; v2 only adds
optional fields, so upgrading is a one-line change.

See [C identifier conventions](identifier-naming.md) for source and generator naming, spelling checks and target limits.

## Common to v1 and v2

| Field | Meaning |
| :- | :- |
| `schema_version` | `1` or `2`. |
| `tartarus_version` | Optional; the Tartarus release that wrote the file. |
| `name` | Slice identifier. |
| `mode` | `greenfield`, `brownfield`, or `adopted` (`adopted` requires `schema_version: 2`, CP 4.9). |
| `triage` | `tartarus_core`, `extract_core` or `foreign_quarantine`. |
| `purpose` | One sentence stating the slice's exact responsibility. |
| `env` | `freestanding` or `hosted`. |
| `concurrency` | `pure` or `concurrent`. |
| `memory` | Storage policy (CP 7.1, Q39: no heap, no permits): `no_alloc` (fixed arrays only, no containers), `static` (typed static-capacity containers and `t_arena` over caller-supplied storage, resident only) or `paged` (`static` plus page spaces that may spill on hosted lanes under the lane policy). Stamp v2 repeats it as `mem=`, the lock pins it, and a `no_alloc` slice may not depend on a `static` or `paged` one (`T-L0-MEMORY-POLICY`). The removed `explicit_allocator`, `arena` and `pool` are refused with a pointer to [`mech-static-containers`](misra/mechanisms.md#mech-static-containers); `tartarus upgrade <dir> --to 0.4.0` rewrites them to `static`. Adopted projects (no compliance claim) may still declare `explicit_allocator`. |
| `header` | The single public `.h`, relative to the slice. No path in the manifest may hold a colon. |
| `sources`, `tests` | Relative `.c` files (`.cc`/`.cpp` only when quarantining). Each test defines `main`. In a v2 greenfield slice each test is its own program (see "Test programs" below); otherwise every test links into one program. |
| `deps`, `formal_harnesses`, `cbmc_unwind` | Optional dependency paths, CBMC harnesses and unwind bound. A proof that fails only because a loop needs more steps than `cbmc_unwind` is asked once more with 70, and the report says so, also when 70 do not help (CP 9.13m). Dependencies obey the tier firewall (below). |
| `proof_gaps` | Exported functions that no proof can reach, and what checks each one instead (CP 9.13m). See "Functions outside every proof" below. |
| `asm_writes` | What each assembly function of the slice may write, which is what a proof takes for true (CP 9.14a): `{"<function>": {"<pointer>": "<size>"}}`. See "What assembly may write" below. |
| `unverified_boundary` | What the slice assumes the caller guarantees. |
| `max_retries`, `max_amendments` | Loop limits; default 10 and 3. |
| `foreign_dialect` | Quarantine only. One of `c89 c99 c11 c17 c23 gnu99 gnu11 gnu17 c++17`. |
| `quarantine_caps` | Quarantine only; thin-shell limits below the hard ceilings. |
| `legacy_oracle` | Brownfield only: `dialect` (same enum), `sources`, `include_dirs`, `cflags`. |
| `static_checks` | Optional compile-time constant expressions checked per lane: `[{"expr", "why", "when"}]`. A `when` that fits no lane of the slice fails `L1-tartarus-lint`; a `foreign_quarantine` slice cannot have them. |
| `site_salts` | Optional per-file hidden assert-site salt overrides (`{"<file>": <int>}`, CP 5.7). |

## v2 only

Any of these in a `schema_version: 1` file is an error, not a silent ignore.

| Field | Meaning |
| :- | :- |
| `compliance` | The declared tier: `portable` (default), `c89_lp64`, `c99_strict`, `c11_strict`, `c17_strict`, `c23_strict`, `gnu99_linux`, `gnu11_linux`, `gnu17_linux`, `gnu11_kernel`, `cxx17_strict`, `cxx20_strict`, `cxx23_strict`, `gnu++17_linux`, `gnu++20_linux`, `gnu++23_linux`. |
| `compliance_reason` | Required (at least 10 characters) when `compliance` is not `portable`; forbidden when it is. |
| `kind` | `library` (default), `executable` or `kernel_image`. |
| `targets` | Lane names, each matching `^[a-z0-9][a-z0-9_-]*$`. Unknown lanes are rejected from 3.3 on. |
| `include_dirs` | Relative directories that must stay inside the slice. |
| `defines` | `NAME` or `NAME=VALUE`, NAME a C identifier. |
| `negative_probes` | Deliberately faulty programs a gate must reject (CP 3.7, see below): `[{"id", "file", "gate", "expect_fault_class"}]`. |
| `clean_room` | Locked clean-room provenance metadata (CP 4.0a, Rev 8.2): `{"spec", "upstream": {"name", "url", "commit", "license"}, "evidence_log"}`. |
| `exec_oracle` | Locked executable-level differential oracle (CP 4.11): `{"reference_cmd", "candidate_cmd", "corpus_dir", "normalize"}`. Not allowed in `mode: adopted`. |
| `size_budget` | Optional byte ceilings checked by `L4-size`. Set any of `text`, `rodata`, `data`, `bss`, and `regions`. Requires a contract-locked slice. |
| `stack_budget` | Optional per-slice cumulative stack ceiling in bytes checked by `T-L1-STACK-CALLGRAPH` (CP 9.10, Q27). Must be a positive integer at most the profile ceiling (`4096` freestanding/kernel, `16384` hosted); slices may only lower their budget. |
| `source_when` | Per-lane implementation selection (CP 6.5, CP 7.13a): `{"<listed source, tree source or test>": {"<fact>": "<value>", ...}}`. See "Selecting an implementation per lane" below; a test may carry a predicate only in a greenfield slice (CP 7.13b). |
| `tree_sources` | Isolated assembly in the Tartarus arch tree that the slice links on the lanes its `source_when` predicate selects (CP 7.13): `["arch/<os>/<name>.<arch>.S", ...]`. See "Tree sources" below. |
| `test_exit` | The exit status a test program must end with (CP 7.13b): `{"<listed test>": <0..255>}`, default 0. Not 1, which is what a failed test returns (CP 9.13i). Greenfield only. See "Test programs" below. |
| `open_at_halt` | How many t_os handles a test program leaves open on purpose at `t_os_halt` (CP 8.21a): `{"<listed test>": <1..13>}`, default 0. A run whose `T_OS_LEAK:<n>` line disagrees is `T-L4-HANDLE-LEAK`. Schema v2, greenfield, per-program only. |
| `spill` | The `L4-spill` lane's files (CP 7.19): `{"workload", "generated", "deps"}` on a paged container slice, `{"fault"}` on the spill store slice. See "The L4-spill lane" below. |
| `formal_models` | Optional C89 sequential reference models for isolated assembly slices (CP 9.5): `["<file>.c", ...]`. Locked beside the digest, linted by Layer 1, and compiled into `L5-cbmc` on lanes where the slice or dependency selects assembly. |
| `generated` | Code-generator declarations verified at the slice's tier with no per-file exemption (CP 4.7, Q7): `[{"tool", "version", "inputs", "outputs", "command"}]`. |
| `benches` | Relative `.c` benchmark harnesses run by `L4-bench` (CP 5.5). |
| `bench_oracle` | Reference benchmark comparator for `L4-bench` (CP 5.5): `{"sources", "command", "min_throughput_ratio", "workload"}`. |
| `taint_sanitizers` | Optional validators for the Directive 4.14 taint check (CP 8.11): `["<function>", ...]`, 0 to 64 unique C identifiers, default `[]`. Each must be a function declared in the slice header or in a direct dependency's header, or the contract phase fails with `T-L0-MANIFEST` naming the entry; the lock covers the field. A value read through a `t_os_`/`t_host_` function stays tainted until a dominating comparison or a call to a listed function, which clears its first pointer or integer argument and its out-parameters; `T-M25-D4-14` reports a tainted array index, copy or fill length, loop bound, shift count or divisor. The check is intraprocedural (`partial`). |
| `adopted` | Whole-project adopted-mode verification settings (`mode: "adopted"`, CP 4.9, Q8): `{"build_cmd", "compdb", "test_cmd", "env"}`. `test_cmd` begins with the path of the program that the project builds, such as `./test_kv`, and does not build it again: the sanitizers judge that program, and `adopt-sanitizers` fails when it did not run (CP 9.13i). |

### Functions outside every proof (`proof_gaps`)

`L5-cbmc` fails a Tier 0 slice with `T-L5-UNREACHED` for every exported function that no
proof reaches on each of its backends, that is: no input of a harness, of a test that runs
as a proof, or of the program that the gate makes for the function gets into it. A program
of the gate that has no answer in its time counts as none. A program counts only when some
input brings it to the end of `main` with 0 as its result (a test: with the one that
`test_exit` gives it): one that ends before that, or always with another result, proves
nothing (`T-L5-EMPTY-PROOF`). The answer is a harness.
An entry is only for what the prover cannot see:

```json
"proof_gaps": [
  {
    "function": "t_asm_add32",
    "unseen": "assembly",
    "covered_by": "test_asm_ok.c",
    "why": "its body is x86-64 assembly, which the prover replaces by any result"
  }
]
```

- `unseen` is `assembly` (the body of the function is assembly), `os` (the operating
  system) or `threads` (other threads; only with `"concurrency": "concurrent"`). What the
  function itself does decides, not what else is in the slice: with `os` it makes a system
  call, with `threads` it touches a lock, an atomic object or a thread, in its own body or
  in a function that it calls. A proof that is slow or hard is none of them.
- `covered_by` is a file listed under `tests` that calls the function, a gate of layers 2
  to 4 that runs these tests for the slice, when one of them calls the function, or
  `review: ` and a text (`.md` or `.txt`) of the slice that names the function. A gate that
  only compiles, measures or reads covers nothing.
- `why` says in at least 10 characters why no proof can reach it.
- A function that is assembly on some backends and C on others needs its entry with
  `assembly`, and a proof on each backend where it is C: there the entry excuses nothing.
  Another reason is refused for it. A function with a C model (`formal_models`) can be
  reached by a harness, so it takes no entry at all.
- The contract refuses an entry beside a boundary that says there is none (`"none"`, "no
  known gaps"), a function that is listed twice, and the key in adopted or quarantined
  code. The gate refuses an entry
  (`T-L5-PROOF-GAP`) for a function that a proof reaches, that the slice does not export,
  that the gate can make a program for, that has none of what `unseen` says, or whose
  cover does not exist. For a function that is assembly on some backends only, the first and
  the third of these are asked of the backends where it is C, and there a proof is needed.
- The entries are part of the lock, and the report names each one with its cover. In this
  repository a new or changed entry of a core or an example also needs a signature in
  `docs/loosening-ledger.json` (`scripts/strictness-check.sh`, kind `e`).
  `tartarus export` leaves them out.

### What assembly may write (`asm_writes`)

The prover reads no assembly. For each assembly function that a proof meets, the
slice says here how much it may write behind each of its pointers, or gives the
prover a C model (`formal_models`). Without either the proof fails with
`T-L5-ASM-FRAME`, and the hint is the line to add:

```json
"asm_writes": {
  "t_x_fill": { "dst": "n" },
  "t_x_read": { "record": "2", "text": "*len bytes" }
}
```

- The names are those of the function and of its parameters in the slice header. A
  pointer to `const` needs none: nothing is written behind it. A function without a
  pointer that it can write through needs no entry.
- A size counts elements of what the pointer points to. Behind a `void *`, or with
  `bytes` at its end, it counts bytes. It is a number, an integer parameter (`n`), the
  value behind another pointer before the call (`*len`) or the size of an address
  (`word`), joined with `*` and `+`: `"2 * n + 1"`.
- In a proof the call then leaves any value in the whole frame and any result, and what
  stands outside the frame stays as it was. The proof also shows that the caller's object
  holds the frame. A frame that is larger than what the function writes is safe but makes
  the proof weaker; one that is smaller makes it wrong.
- So the machine is asked too, once for each lane: on `L2-dos`, the `L3` gates, `L4-gcc-O2`,
  `L4-clang-O2` and `L4-musl` the tests run once more, and the function gets memory that
  holds its frame and nothing else, with a pattern on both sides. A write outside is
  `T-ASM-FRAME`. The report names the frames that the tests kept to, and each frame that no
  test has asked about with its reason: no test calls the function, no lane of the slice
  runs that file, the pointer is `volatile`, or one call may write more than 512 bytes. The
  frames of a dependency are asked about in the dependency's own check.
- What this cannot see: a write to an object that the function reaches by name, or through
  an address that stands in memory or in an integer. Such a function needs a C model. The
  second run does not notice a write more than 64 bytes outside a frame of 512, nor a byte
  that is by chance the one that stood there (one in 128, and another one in the next call).
- Every size is part of the lock and of each proof's key, so a changed frame proves again
  what meets the function. In this repository a new or changed entry of a core or an
  example also needs a signature in `docs/loosening-ledger.json`
  (`scripts/strictness-check.sh`, kind `e`). `tartarus export` leaves the key out.
- System calls need no entry: their frames stand beside their prototypes in
  `internal/osgen/seam.go`, and a generated program asks each lane about them.

### Selecting an implementation per lane (`source_when`)

Every build in every gate, and the export, picks a slice's files (and its
dependencies' files) with one rule over the lane's **facts** (CP 7.13a). A
lane's facts are its record in `arch/lanes.json` plus one derived fact per
function of the lane's `arch/<lane>/os_decls.json` table. There is no
`#ifdef` and no run-time lane test: one file per implementation, chosen by
the lane.

A `source_when` predicate names a listed source and a set of facts, all of
which must hold for the lane to compile or link it. A source with no
predicate is on every lane. The keys a predicate may name are the
**selection facts** only:

| Fact | Values | Meaning |
| :- | :- | :- |
| `u64_backend` | `native`, `pair` | The lane's `t_u64` backend (CP 6.5). |
| `float_eval` | `binary64`, `x87` | How the lane evaluates `double` (CP 6.10a). |
| `os_backend` | `posix`, `uart`, `none` | The lane's `core/t_os` backend (CP 7.12). |
| `asm_arch` | `x86_64`, `i386`, `sparc`, `sparc64`, `dos16`, `dos32` (empty: the lane assembles nothing) | The arch token of the assembly the lane links. The two DOS tokens are two calling conventions: the 16-bit large model and the 32-bit flat model (CP 9.14). |
| `os_decl.<fn>` | `libc`, `thunk` | Whether the lane's headers declare `<fn>` under strict C89 (`libc`) or not (`thunk`), for each `<fn>` the `os_decls.json` tables list: the system calls of `core/t_os` (`open`, `read`, …, `futex`, `poll`). Empty on a lane with no table, so a predicate on it never holds there. |

A lane's name, toolchain, emulator and other identity fields are not
selection facts: a slice selects by what a lane is, never by which lane it
is. A value may list alternatives with `|`: `"asm_arch": "dos16|dos32"` is one
C file for both DOS conventions. Each value must be nonempty, and each
predicate, with each alternative on its own, must hold on at least one
executing lane, or the manifest is refused at load time. For assembly this
check reads the predicate without the arch term, so assembly for an arch no
lane has yet (`aarch64`, `riscv64`, `thumb`) may still carry a predicate; no
lane links it until a lane with that `asm_arch` exists. The check also reads
the predicate without its `os_decl.<fn>` terms (CP 7.13), whose values must be
`libc` or `thunk`: no shipped lane marks a function `thunk`, but a test-only
lane profile (`tartarus check --lane-profile <dir>`, below) may give any posix
lane either value.

**Assembly.** An isolated assembly file (`<name>.<arch>.S`, on the DOS lanes
`<name>.dos16.asm` and `<name>.dos32.asm`, CP 3.4 and CP 9.14) is already
selected by the arch token in its name: its
effective predicate is `asm_arch=<token>` AND its own `source_when`, if it
has one. An explicit `asm_arch` that contradicts the file name is an error.
The two DOS files come together, because `L2-dos` runs every slice in both
conventions, and they need a `<name>.<arch>.S` beside them unless `targets`
names DOS lanes only: code that exists on DOS alone is no code for the others.
The export still ships every arch's assembly whose own predicate holds, so an
exported tree can be built for any arch; only the lane's builds link just
their own.

**Tree sources (CP 7.13).** `tree_sources` lists files of the Tartarus arch
tree, outside the slice. No core lists one today: the system calls of
`core/t_os` are in one file per CPU, `arch/linux/t_os_sys.<cpu>.S`, which the
lane's runtime links (`docs/port-kit.md`). Each entry must be a
clean `arch/...` path to isolated GNU assembly with a valid arch token, must
exist in the arch tree built into Tartarus, must not share a file name with a
slice source, and must have a `source_when` predicate: a tree source is never
linked by default. It is selected by the same decision as a slice source
(the arch token plus its predicate). The lock pins each file's SHA-256 in
`tree_source_hashes` (beside the digest), a review attestation's `covers`
includes it, `L1-asm-isolation` checks its `@tartarus-asm` header against the
slice's headers, and the export copies the files the lane's set selects.
`core/t_os` pairs each thunk (`{"os_backend": "posix", "os_decl.<fn>":
"thunk"}`) with a generated libc wrapper (`{"os_backend": "posix",
"os_decl.<fn>": "libc"}`), so exactly one of the two serves each function on
each posix lane.

**Lane profiles (CP 7.13, tests only).** `tartarus check <dir> --lane-profile
<profile-dir>` reads `<profile-dir>/os_decls.json` (the committed table form)
and gives every posix lane those `os_decl.<fn>` facts for the run, so every
gate builds the thunk version of each function the profile marks `thunk`
(`testdata/lane_nodecl_write` marks `write`; `testdata/lane_all_thunk` marks
every function, and the sanitizer gates then wrap each thunk in compiler-rt's
system-call hooks, CP 7.13c, `docs/port-kit.md`). The facts are applied in one
place, the gates' lane resolver; shipped lanes never change. A profile run is
never cached, consumes no retry, writes no `assert_sites.json`, and its report
names the profile (`lane_profile`).

### Test programs (`tests`, `test_exit`)

In a v2 greenfield slice each listed test is its own program with its own
`main` (CP 7.13b). Every gate that links and runs the tests (L0 contract
compile, red phase and amend; L2 DOS; L3 SPARC; the L4 profiles and
coverage) builds one binary per program the lane selects:

- **Per lane.** A test may carry a `source_when` predicate, decided by the
  same selection facts and the same rule as a source's. A program that tests
  code only some lanes have (the posix backend of `core/t_os`, a thunk) runs
  only on those lanes; a predicate that holds on no lane is refused, and so
  is a set of tests none of which runs on `x86_64-gcc`, the lane where L0,
  the L4 profiles and `L4-coverage` judge the slice. Test predicates never
  create L5 backend variants.
- **Expected status.** `test_exit` gives a program the status it must end
  with (default 0; not 1, which is what a failed test returns), for a
  program that ends the process itself, such as
  through `t_os_halt`. A clean run (no signal, sanitizer report, assert or
  timeout) that ends with another status fails with `T-TEST-EXIT`; without a
  `test_exit` entry the gates' own diagnostics stay as they are. The red
  phase passes when a program run against the stub ends with any status
  other than its expected one.
- **Results.** One program reports exactly as before. With several, each
  gate's summary lists them, and each diagnostic starts with `[<test>]`.
  `L4-diff-exec` compares each program only with its own runs on other lanes;
  a program that ran on one lane is compared with nothing, and the summary
  says so. `L4-coverage` builds every program with continuous-mode profiling,
  so a program that ends with `_exit` still counts, merges all of them, and
  judges the totals (100% of functions, 85% of lines).
- **L5.** With no `formal_harnesses`, CBMC uses the tests as harnesses: one
  CBMC program per test program.

Schema v1, brownfield and adopted slices and `foreign_quarantine` shells keep
one program of every test, exit 0, on every lane, and refuse `test_exit` and
test predicates: a brownfield slice compares that one program with one
recorded oracle trace.

```json
"tests": ["test_tp.c", "test_tp_halt.c"],
"source_when": {"test_tp_halt.c": {"os_backend": "posix"}},
"test_exit": {"test_tp_halt.c": 3}
```

`portable` (Tier 0) slices reject feature-test macros (`_POSIX_C_SOURCE`,
`_GNU_SOURCE`, `_XOPEN_SOURCE`, `_DEFAULT_SOURCE`, `_BSD_SOURCE`,
`__STDC_WANT_*`, `_ISOC*`, and the rest of `contract.FeatureTestMacros`) in
`defines`, `cflags`/extra-flag fields, and `compile_commands.json` imports with
`T-L0-FEATURE-MACRO` (CP 8.44, Q39b): capabilities come from the lane
qualification probe (`arch/<lane>/os_decls.json`) and `core/t_os`. Other
`defines` on `portable` slices are rejected under `T-L0-MANIFEST` (CP 5.12a).
Tiers 1–3 keep their `defines` and feature-test flags.

### Provenance stamps (Stamp v2)

Line 1 of every `.c` and `.h` file in a v2 slice declares its compliance
(CP 3.8, the first of the D2 non-portability locks):

```c
/* @tartarus-file version=<v> schema=2 env=<env> mem=<mem> compliance=portable */
/* @tartarus-file version=<v> schema=2 env=<env> mem=<mem> compliance=non_portable profile=<compliance> reason=<why> */
```

`L1-tartarus-lint` checks it against the manifest: a stamp whose compliance
or profile disagrees with `compliance`, or a non-portable stamp with an empty
reason, is `T-STAMP-TIER-MISMATCH`; a missing or malformed stamp, or a
`schema=1` stamp in a v2 slice, is `T-L1-PROVENANCE-STAMP`. The stamp line is
exempt from the 100-column limit. v1 slices keep the `schema=1` form.
`tartarus fix --apply` writes a missing stamp from the manifest (the reason is
`compliance_reason`).

A non-portable stamp must be earned (CP 3.9): `L1-stamp-justified` runs
`t_cscan` once on each non-portable file and fails `T-STAMP-UNJUSTIFIED` when
the file has none of its profile's minimum evidence. `c89_lp64` needs an
`#include` of `tartarus_u64opt.h` or a use of `t_u64n` in code;
`c99_strict`, `c11_strict` and `c17_strict` need scanner class `MODERN_C` with
no GNU, OS or C++ evidence (a GNU extension fails a strict dialect instead of
justifying it); `c23_strict` needs `nullptr` or `constexpr` in code,
confirmed by the scanner (other C23 constructs are not detected yet and fail
closed); `gnu*_linux` and `gnu11_kernel` need GNU extensions, modern C or OS
headers, and no C++. Portable files are never scanned; with no non-portable
stamp the gate is skipped with the reason.

### Upgrading a slice

`tartarus upgrade <dir> --to 0.4.0` migrates a v0.3 slice (CP 3.12, D15):
manifest `schema_version` 1 to 2 with `tartarus_version` 0.4.0 and
`compliance: portable`, every header, source and test stamp from `schema=1`
to `schema=2`, and a lock re-pin. It is a dry run that prints the plan and a
diff unless `--apply` is given, and running it again changes nothing. The
slice must first match its current lock (a slice with no lock is migrated
but not locked: run `check --phase contract` next); a locked header, test or
legacy oracle source may change only by exactly the expected line 1 stamp, the manifest only in those three keys, formal
harnesses and negative probes not at all, or `upgrade` refuses and writes
nothing. A failure while writing restores every file already replaced, and
the lock keeps its `oracle_diff_lines`. The re-pin is logged as an amendment with `mechanical: true`, which
never counts against `max_amendments`. `--renames` applies
`internal/upgrade/renames.json` (empty in 0.4.0). `check` and `amend` compare
`tartarus_version` (major.minor) with the CLI before the sandbox and fail
`T-L0-VERSION-SKEW` on a mismatch (and when the CLI's own version is not a
release version); a manifest without `tartarus_version` is not judged.

### Re-pinning after a dependency amends

A slice pins the `lock_digest` of each dependency in its lock (`dep_locks`),
so when a dependency is amended every slice above it fails
`T-L0-DEP-DRIFT` until it re-pins. `tartarus repin <dir> --deps --reason
"<why>"` (CP 8.13) re-locks the slice on its dependencies' current locks
without spending its own `max_amendments`, and refuses, writing nothing,
unless all of this holds:

- the slice's own contract (manifest, header, tests, harnesses, oracle,
  bench, spill and tree sources, generated files, probes, pins) matches its
  lock byte for byte: only `dep_locks` may move;
- every dependency matches its own lock;
- each moved pin is reached from the old one through that dependency's
  logged amendment chain (`prev_digest` to `new_digest`): its budgeted
  amendments, mechanical stamp migrations (`tartarus upgrade`) or its own
  guarded re-pins. A pin with no logged path to it is refused;
- the lock's schema, `tartarus_version` and `rulebook_rev` stay as locked
  (moving those is `upgrade`'s or `amend`'s job).

Re-pin bottom-up: a slice whose dependency still pins an older lock below it
is refused. The re-pin is logged as an amendment with `mechanical: true` and
`dep_refresh: true`, and the lock records it in `dep_refresh` (the replaced
digest and the moved dependencies; beside the digest, never inside it). After
re-pinning, `check` re-verifies the slice on the new dependency in full.
`scripts/strictness-check.sh` prints a `REPIN` line for every new
`dep_refresh` record since the base and for every lock whose pins moved while
nothing it owns changed (record or not), the checkpoint report's Loosening
figure names each one, and a moved pin that does not equal its dependency's
current lock is a kind e loosening.

### Spent amendments

The lock also records how many budgeted amendments the slice has used, in
`amendments_spent` (CP 9.13a; beside the digest, never inside it, so no digest
and no `dep_locks` pin depends on it). The history itself is in
`.tartarus-state.json`, which git ignores. `max_amendments` is checked against
the larger of the two numbers, and every report shows that number, so deleting
the state file resets nothing. When the state file is missing or behind the
lock, `amend` adds a `T-L0-STATE` warning to its report and `check` prints the
same line on stderr; both name the two numbers.

Only `amend` raises the count. `repin --deps`, `upgrade`, `migrate`, `gen` and
a repeated contract phase carry it forward unchanged, and Tartarus refuses to
write a lock that would lower or drop it, or to replace a lock it cannot read.
A lock without the field (older than CP 9.13a) still verifies, and only the
state file counts for it until the next amendment or contract phase records the
number; a new slice starts at 0. `scripts/strictness-check.sh` compares every
lock with the base and with every commit since: a count that is lower, gone, or
lost when a lock was deleted or its slice moved is a kind e loosening.

### Non-portability is loud

`check` and `amend` attach `compliance_report` to every contract and verify
report (CP 3.11): the tier, the claim state (C++ tiers claim nothing under
MISRA C:2025; GNU C tiers claim it only while the extension inventory counts
zero uses), `portable_ratio` (`.c`/`.h` sources stamped portable, or stamped
`schema=1`, over all of them; tests, harnesses and assembly excluded; computed
from stamps alone), the non-portable files with their profile and reason, and
the gates the tier matrix skips. A slice that is not fully portable prints a
`⚠ NON-PORTABLE COMPLIANT` banner before the report; a portable slice prints
`portable_ratio=100%`. A `c23_strict` banner states that C23 constructs are
expected for the tier. `tartarus export` of a non-portable slice (or one with
non-portable dependencies) opens every file and a dist `README.md` with a
banner naming the tier, reason and files; a portable export is unchanged. The
export is compiled and tested in the tier's own standard (CP 9.13h); kernel C
is refused, since the host's compiler cannot build it.

### Tier firewall

A slice may depend only on slices that are at least as portable as itself,
checked on every edge of the dependency graph before any gate runs (CP 3.10,
D2 lock 4). The ladder, most portable first: `portable` 0 < `c89_lp64` 1 <
`c99_strict`, `c11_strict`, `c17_strict`, `c23_strict` 2 < `gnu99_linux`,
`gnu11_linux`, `gnu17_linux`, `gnu11_kernel` 3 < `cxx17_strict`,
`cxx20_strict`, `cxx23_strict` 4 < `gnu++17_linux`, `gnu++20_linux`,
`gnu++23_linux` 5 (the C++ tiers become valid in CP 4.6a). So a C slice never
depends on a C++ slice. Only a `foreign_quarantine` shell (and, from M4, an
adopted-mode slice) may depend on quarantine code. A breach fails
`T-L0-TIER-CONTAGION`, one diagnostic per offending edge; there is no
override.

### Negative probes

A negative probe proves a gate really catches a bug class for this slice. Each
entry names a `.c` file inside the slice with its own `main` (not listed in
`sources`, `tests` or `formal_harnesses`), a native L4 gate (`L4-gcc-O0`,
`L4-gcc-O2`, `L4-clang-O0`, `L4-clang-O2`, `L4-asan-ubsan`, `L4-msan`,
`L4-tysan`, `L4-musl`, or `L4-tsan` for `concurrent` slices) and the
`fault_class` the run must fail with. Ids are unique and match
`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`. `foreign_quarantine` slices cannot declare
probes.

On every verify the `L4-negprobe` gate builds each probe with the slice
sources (never the slice's tests) in the named gate's profile and runs it. A
probe that passes fails verify with `T-L4-NEGPROBE-PASSED` (the gate is
blind); one that fails with another class fails with
`T-L4-NEGPROBE-WRONG-CLASS`. A plain non-zero exit is `test_failure`, a
compile error `compile`. The gate's `negative_probes` array in the report
lists each probe's expected class, decoded class and outcome. When the tier
matrix skips the named gate the probe is `skipped`; when it makes the gate
advisory, a probe failure is a warning.

```json
"negative_probes": [
  {"id": "stack-oob", "file": "probe_stack_oob.c", "gate": "L4-asan-ubsan", "expect_fault_class": "sanitizer"}
]
```

`testdata/negprobe_ok/` is a complete example.

### Clean-room provenance (`clean_room`)

Any Tier 0 slice reimplemented from an upstream project's behaviour declares
`clean_room` in `tartarus.json` (schema v2 only; see `docs/cleanroom.md`):

```json
"clean_room": {
  "spec": "docs/specs/my_slice.md",
  "upstream": {
    "name": "example",
    "url": "https://example.invalid/repo",
    "commit": "abcdef0",
    "license": "MIT"
  },
  "evidence_log": "docs/cleanroom/my_slice.json"
}
```

`tartarus audit <dir> --clean-room [--upstream <path>] [--json]` checks the
code-free Markdown spec (`L0-cleanroom-spec` / `T-L0-CLEANROOM-SPEC`), the
versioned JSON evidence log (`T-L0-CLEANROOM-EVIDENCE`), workspace visibility
(upstream clones must live outside `~/Work`, e.g. `~/Reference/`), and
dual-metric source similarity (`L0-cleanroom-similarity` /
`T-L0-CLEANROOM-SIMILARITY`). `testdata/cleanroom_ok/` is a complete example.

### Executable oracle (`exec_oracle`)

`exec_oracle` compares a candidate executable with a reference executable
inside the Docker sandbox over a locked corpus of case directories (CP 4.11).
Each direct subdirectory of `corpus_dir` is one case holding a regular `args`
file plus optional `stdin` and input files. Both commands run in isolated
per-case work directories; normalized `stdout`, `stderr`, and exit status must
match (timing is never compared). Supported normalizers are `strip_ansi`,
`sort_lines`, and `mask_paths`. Mismatches fail `L0-exec-oracle` with
`T-L0-EXEC-ORACLE-DIFF` naming the case and first differing line.

```json
"exec_oracle": {
  "reference_cmd": "sh \"$TARTARUS_SLICE_DIR/run_ref.sh\"",
  "candidate_cmd": "sh \"$TARTARUS_SLICE_DIR/run_cand.sh\"",
  "corpus_dir": "corpus",
  "normalize": ["strip_ansi", "mask_paths"]
}
```

`testdata/exec_oracle/pass/` and `testdata/exec_oracle/diff/` are complete
examples.

### Linked size budgets

A full verify reports section sizes in `gates[].sizes` for the lanes that link.
For example, `"size_budget": {"text": 32768, "bss": 4096, "regions": {"RAM": 65536}}`
caps linked text and BSS on every measured lane and caps RAM on the lane
whose linker script declares it. An omitted ceiling leaves that size uncapped.
Zero is a ceiling of zero bytes. A size equal to its ceiling passes.
Section families include split subsections and per-instance TLS storage
(`.tdata` in data and `.tbss` in BSS).

Linux uses its uninstrumented optimized binaries. DOS reports the linked
16-bit program or its 32-bit fallback from the Watcom segment map. SPARC uses
the linked executable for the slice's environment. These artifacts include
the tests and their linked runtime. Windows is a compile-only lane and
reports a relocatable COFF link of its compiled inputs. Use the lane name
when comparing results across runs.

Region budgets count allocated output section bytes in each named
`MEMORY` region. Initialized sections with distinct runtime and load
regions count toward both. Extra address space reserved by a linker symbol
outside output sections is excluded. Every configured region must appear
in a measured link map. Ambiguous overlapping memory regions fail measurement.
The bundled LEON3 script declares `RAM`.

### The L4-spill lane (`spill`)

`L4-spill` proves that paging never changes what a container does. A slice
with `memory: paged` that generates a pool or vec container declares:

- `workload`: one C program, `spill_<name>.c`, driven by argv: `all` or `min`,
  then optionally a fault plan of three words (`open-fail`, `read-fail`,
  `write-fail`, `short-write` or `disk-full`; the call number, from 1; and
  `transient` or `permanent`). It prints a `T_DIFF` trace, retries an
  operation that reports a page fault a bounded number of times, and on a
  fault that outlasts the retries prints `T_DIFF:fault=5`, degrades the
  paging policy and prints `T_DIFF:check=1` once its invariant check
  passes. Its exit status is 0 only when that check passes.
- `generated`: the generator entries (as in `generated`) of the workload's
  own two container instances: one with a resident cap of 1 and the spill
  codec (`min`), one whose cap holds every page (`all`). `tartarus gen check`
  regenerates them; they never become slice sources.
- `deps`: the slices only the workload program links, normally
  `../t_spill` (resolved with the slice's deps, mounted by the CLI and
  passed to the runner as `--spill-dep`; the slice's own deps are
  unchanged).

The spill store slice declares `fault`: the test-only fault backend
(`core/t_spill/t_spill_fault.c`, which brings its same-named header). The gate links it into the workload
program and renames the calls to `t_os_temp_open`, `t_os_read` and
`t_os_write` in every dependency object except `t_os`'s own (the spill
store and the paging probe among them) to the backend's functions
(`objcopy --redefine-sym` on those objects), so no production source holds
fault injection.

The gate runs `all`, then `min`, then `min` under each fault kind, once
transient and once permanent (call 2, since call 1 is the paging probe's
own). It fails with `T-L4-SPILL-DIVERGENCE`, naming the first differing
`T_DIFF` line, when the minimum-cache or a transient run's trace differs
from the all-resident one, or a permanent run diverges before its fault,
does not end with `fault=5` and `check=1`, or does not report
`DEGRADED_RESIDENT_ONLY`; with `T-L4-SPILL-VACUOUS` when nothing spilled or
a fault never fired; and with `T-L4-SPILL-NO-WORKLOAD` when a slice that
generates a paged container (pool, vec, map or sb) declares no workload.
Every spill file is checked by Layer 1 as test code and pinned in the lock (`spill_hashes`, beside the digest).

## Locking

The contract lock (`.tartarus-lock.json`) pins the manifest hash, which covers
every field above. For v2 manifests it also records `compliance`; changing the
tier after locking fails with `T-L0-CONTRACT-DRIFT` and the message
`tartarus.json changed since contract lock: compliance <old> -> <new>`.

Negative probes are locked too: `negative_probe_hashes` pins each probe's
declaration and file bytes by id, beside the digest like `attestation_hash`.
Editing, removing or adding a probe after locking fails with
`T-L0-CONTRACT-DRIFT` naming the probe (`locked negative_probe "<id>" modified
after contract lock`); adding one needs `tartarus amend`.

When `clean_room` is declared, `clean_room_spec_hash` pins the SHA-256 of
`clean_room.spec` beside the digest (never inside it, so v1 and non-clean-room
locks stay byte-identical). Editing the spec after contract lock fails
`T-L0-CONTRACT-DRIFT` (`locked clean_room spec <path> modified after contract lock`).

When `exec_oracle` is declared, `exec_oracle_corpus_hashes` pins the SHA-256 of
every file under `exec_oracle.corpus_dir` beside the digest (never inside it).
Editing, adding, or removing a corpus file after contract lock fails
`T-L0-CONTRACT-DRIFT` (`locked exec_oracle corpus file <path> modified|added|removed after contract lock`);
updating the corpus requires `tartarus amend`.
