# xr0 — findings, status and ingestion plan

Permanent record for Tartarus v0.5.0. Upstream xr0 (github.com/xr0-org/xr0) is
near-abandonware, so this document is written to stand alone: it summarises what xr0
is, what it actually does today, where it is unsound, and what Tartarus takes from it.
Sources: the upstream repository, the 23 dev-update posts, and Tartarus's own
`docs/v0.5.0/vision.md`, `docs/roadmap.md`, `docs/v0.4.0/questions_decisions.md`.
Where a claim is inferred rather than read, it is marked *(unverified)*.

---

## 1. Status and provenance

| Item | Value |
|---|---|
| Repo | `github.com/xr0-org/xr0`, Apache-2.0 (`README.md:37`) |
| Master HEAD | `cd306c2`, 2026-06-11, "linearise declarations" — the **only** commit after 2025-03-01 |
| Branch state | `dev` and feature branches last touched 2025-04-18 (`feat/unipath`); ~110 remote branches, mostly unmerged |
| Last blog post | #22, "On to the local-constant index case"; page stamp Aug 28, 2024, content after #21 (Sep 07, 2024) |
| Last words | "See you on Oct 5." No Oct 2024 post exists; no hiatus, handover or post-mortem post |
| Size | 36 `.c` files, ~12,250 lines hand-written; ~14,500 with headers; 8.4k of it in four modules |
| Language/build | C at `-std=gnu11 -pedantic -Werror` (`scripts/tmpl.mk:5-8`); flex + bison (`LEX=lex`, `YACC=bison -yvd`, `tmpl.mk:10-11`); bash `configure` generating `Makefile` |
| Prover | none — no SMT, no solver, no external prover anywhere in the build |
| Pull requests | not accepted ("early stage", `README.md:31`) |

**Health.** The blog reads as an active, hopeful dev log that simply stops: cadence was
weekly Nov 2023–Jan 2024, then irregular; two-month gaps precede #12 and #20; every
deadline slipped at least once; loops were never solved; the four-case bounds roadmap
shipped one and a half of four cases. No funding, grant, hiring or team-size language
appears anywhere. Treat upstream as frozen: read-only reference, not a dependency.

**Consequence for Tartarus.** Anything we rely on must be in this repository, in our own
C89 slices, under our own tests. The upstream repo is used as (a) a design specification,
(b) a behavioural oracle (the v0.4.0 E4 baseline of exactly 160 cases, `M14.md:266`), and
(c) a source of test material — never as a build dependency.

---

## 2. What xr0 is — the design is the asset

xr0 is a static checker for a subset of C whose source carries *abstracts*. You write the
program, and next to each function you write what the function is allowed to do to memory
and what it promises on return. xr0 then symbolically executes every function and checks
that the body stays inside its abstract. It is compositional and works per function, so
cost grows with program size, not with execution depth.

The design elements worth keeping, in the order they matter:

- **`~[ … ]` abstracts.** A bracketed block following a function signature (and a loop
  head, and usable as a bare mid-body assertion) stating preconditions and the effect on
  state. `~` was chosen because the sequence `~[` cannot occur in valid C, so annotations
  are removed by find-and-replace — no modified C grammar, and annotated source still
  compiles unmodified (post #8). This is the single best idea in the project.
- **`setup:` blocks.** The precondition part of an abstract, executed before either the
  body or the abstract during verification (`setup: .clump i; *i = 1;`). Not even a
  keyword upstream: it is an ordinary label, so the annotation surface is smaller than it
  looks.
- **Ownership vocabulary: `.clump`, `.alloc`, `.free`, `@e`.** `.clump p` = parameter is
  dereferenceable and may point into a caller's frame; `.alloc` = heap-owned and must be
  freed; `.free e` = release; `@e` = "e is a live deallocand". `.alloc result` expresses
  "the return value is owned by the caller". This is an ownership algebra for C, and it is
  what gives leak, double-free and use-after-free checking for free.
- **Range constants (`rconsts`) and `[a?b]` ranges.** An integer value is a pair (x, X)
  where X is the set of values x may take at a sequence point, normally a union of
  half-open ranges `[a?b]` (`a ≤ x < b`); an unconstrained parameter is `[?]` =
  INT_MIN…INT_MAX. Narrowing is the programmer's job (`setup: i = [0?5];`).
- **`axiom`.** Marks a function whose body is *assumed* rather than verified (used for the
  standard-library model). Whatever xr0 relies on as given, it can at least name.
- **Symbolic state, and lvalues vs rvalues.** Verification simulates execution and
  maintains "what is knowable at this line". The rule: an lvalue needs a defined location;
  an rvalue needs a defined location *and* a value (post #12). That one rule yields
  uninitialised-read, use-after-free and dangling-frame detection.
- **Actual vs abstract state, run one by one.** The body is simulated to check the
  abstract; in a caller, the *callee's abstract* is simulated instead ("the only way to
  simulate its effect in the caller's state", post #9). Each function is verified once,
  against its own abstract, then callers see only the abstract.
- **One-by-one verification plus propagation.** After the "Copernican revolution" (post
  #14), progress through a function is simulated on a real stack machine: a call stack
  with a per-frame program counter, the body as the bottom frame, each callee's abstract
  as a higher frame.
- **Topological order.** Functions are sorted by call graph so callees verify first
  (`src/ast/topological.c`, 119 lines) — per translation unit only.
- **0db, the static debugger.** A GDB-style REPL over *all* possible executions: traverse
  line by line and interrogate the symbolic state, "sub specie aeternitatis" (posts
  #13–#15). Upstream itself doubted its long-term value except as a teaching tool.
- **The stripper.** `-s` mode deletes every `~[ … ]` so annotated sources compile as plain
  C (`main.c:495-563`). This is what makes one annotation surface serve both the checker
  and the compiler.

The engine is bespoke abstract interpretation plus case splitting: a value/range lattice,
abstract-vs-actual comparison, path splitting with re-merge, and a hand-rolled range
arithmetic — no decision procedure. Its philosophy is explicitly "not the impossible
abstract comparison problem, but the concrete, manageable scenarios".

---

## 3. What works today vs not

Status is what master actually does, not what the blog promised.

| Construct | Status | Evidence |
|---|---|---|
| `if`/`else`, `else if` | verified | `gram.y:816-821`; `tests/0v/01-branches/*` |
| `for` with a range invariant `~[ i = [0?10] ]` | verified, constant bound only | `gram.y:839-841`; `02-loops/000-loop.x` |
| `for` with symbolic bound | red, permanently ignored | `02-loops/100-variable-limit.x` in `tests/wmw-www:3` |
| `while`, `do…while` | **not parsed** (rules commented out) | `gram.y:836-838` |
| `switch` | **parsed, then `assert(false)` → abort** | `gram.y:822-823` |
| `case`/`default` | parsed as no-op labels | `gram.y:764-767` |
| `goto`, `continue` | not parsed | `gram.y:844-845` |
| `break` | supported | `gram.y:846-847` |
| `return expr;` / bare `return;` | only the first | `gram.y:848-850` |
| `int char void struct union typedef` | only these types | `gram.y:520-533` |
| `short long unsigned signed float double enum` | commented out | `gram.y:523-531` |
| `sizeof(type)` | **constant 1** (`/* XXX */`) | `gram.y:296-298` |
| casts | **dropped** (commented out) | `gram.y:310-313` |
| `*`, `/`, `%` | **no action → `a * b` evaluates to `a`** | `gram.y:315-320` |
| `<<`, `>>`, `&`, `^`, `|`, `&&`, `?:` | **no action → left operand kept** | `gram.y:352-356,382-395,397-400,407-410` |
| `+=`, `<<=`, … | operator ignored: `a += b` checked as `a = b` | `gram.y:412-415` |
| `a[i]`, multi-dimensional arrays | verified (sugar for `*(a+i)`, scaled) | `gram.y:249-254`; posts #17, #18 |
| Bounds: local-const size + const index | verified, incl. at call sites | post #17, #22 |
| Bounds: local-const index; general case | **open** (2 of 4 cases) | posts #16, #22 |
| Brace initialisers `int a[3]={1,2,3}` | not parsed | `gram.y:738-747` |
| Variadic functions | not parsed (param rule commented) | `gram.y:678` |
| `union` as overlapping storage | not modelled (flag dropped) | `gram.y:536-539` |
| `malloc` failure / `NULL` branch | **not modelled**; allocation always succeeds | `gram.y:238-245` |
| `.malloc .free .clump @e`, `[a?b]`, `axiom` | lexed and parsed | `lex.l:43-48,140`; `gram.y:238-245,281-286,330-350,901-918` |
| Topological verification order | works, per translation unit | `src/ast/topological.c` |
| 0db debugger, stripper | work (`-d`, `-s` modes of `0v`) | `main.c:81-99,495-563` |
| Recursion | no support (topological order implies acyclic) | `topological.c`; post #0 |
| Tartarus's own Tier 0 C | **cannot be parsed** — `while` at `core/t_cscan/t_cscan_lex.c:393`, `switch` at `core/t_json/t_json.c:389` | both confirmed in-tree |

The last row is the decisive one: xr0 as shipped cannot read Tartarus's own source. Any
self-hosting claim (RSI rule) therefore requires the fixed constructs first, not after.

---

## 4. Soundness holes, ranked

Ranked by "can this make a wrong program look verified?" — a silent false pass is worse
than a crash or a refusal.

1. **Arithmetic operators are dropped** (`gram.y:315-320,352-356,382-395,397-400,407-410`).
   `a * b` is verified as `a`; `a && b` as `a`; `a ? b : c` as `a`. Every value computed
   with them is wrong, so every downstream range claim is unchecked while reporting
   success. Division by zero cannot even be seen.
2. **Compound assignment ignores the operator** (`gram.y:412-415`). `a += b`, `a <<= b`,
   `a *= b` are all verified as `a = b`. Same failure mode, on the mutation path.
3. **`sizeof` is the constant 1** (`gram.y:296-298`, `/* XXX */`). Object sizes, offsets,
   allocation sizes and therefore every bounds obligation are computed from a wrong size.
4. **Casts dropped and declaration specifiers discarded** (`gram.y:310-313`, `gram.y:481-483`).
   `unsigned`/`long`/`short` are commented out, and a stray specifier is silently thrown
   away, so a program's arithmetic width is not what is verified.
5. **Allocation failure is not modelled** (`gram.y:238-245`). Every `.malloc` is assumed to
   succeed; a caller that must handle `NULL` is verified against a world where it cannot.
   No test, branch or grammar path exists (a `feat/failalloc` branch exists by name only).
6. **`assert`/`exit` as control flow on user input** (`gram.y:822-823` and ~10 other sites,
   `main.c:101-107,192-200`). A `switch` in the input aborts the tool; under `NDEBUG` the
   same paths are silent undefined behaviour. No diagnostics-as-data.
7. **`setup:` is one-directional.** Upstream flags this itself (post #3): a function may
   verify under its setups yet not perform what its abstract states, so callers inherit an
   effect that was never checked.
8. **"Silence is golden" test oracle** (`tests/run:51`). Only `FAIL`-named cases get a
   golden-output diff; the rest pass by producing no output. A checker that verifies
   nothing passes them. Nine cases are permanently ignored (`tests/wmw-www:1-9`) including
   the flagship matrix demo and the variable-based bounds case.
9. **Unions are not overlapping storage** (`gram.y:536-539`: the `union` flag is never
   passed to the type constructor), so aliasing through a union is invisible.
10. **Loops outside one shape** (posts #0, #22). Only `for` plus a hand-written range
    invariant; no inference; `while` absent. Mutual exclusion between the invariant and the
    body is only as strong as the invariant the user guessed.

Items 1–4 are the ones that must not survive into any port. They are not stylistic: a
transliteration of `gram.y` imports unsound semantics into a tool whose output Tartarus
wants to trust.

---

## 5. Blog history (condensed)

Dates are the post-page dates; the index page repeats the previous post's date for #12–#20
and is unreliable. **There is no post #19.**

| Posts | Date | What shipped or changed |
|---|---|---|
| #0 | Nov 15, 2023 | First update, 59 days after launch; memory model overhauled; loops declared out of scope ("Screw loops (for now)") |
| #1 | Nov 17, 2023 | Self-hosting abandoned as a goal; new target: a matrix program with loops excluded |
| #2 | Dec 02, 2023 | Matrix program verifies; `setup:` added to model destructors; 6,800 lines "with 55kB worth of" leaks |
| #3–#4 | Dec 09–15, 2023 | Refactors; `value` vs `variable` kept distinct; doubt raised about verifying via setups; next goal = the `malloc`/`free` callers |
| #5–#7 | Dec 22, 2023 – Jan 05, 2024 | 9 of 12 memory functions verified (goal missed); aim restated as verifying a real parser; zero-order functions done |
| #8 | Jan 08, 2024 | C code generation; `~[ … ]` introduced so annotations strip by find-and-replace; preprocessor delegated to `cc -E` |
| #9–#11 | Jan 12–27, 2024 | Linkage rules v1 (abstracts must match by string equality); topological sort; splitting moves from syntactic to semantic |
| #12 | Mar 29, 2024 | Use-after-free and uninitialised reads rejected; `.clump` introduced; mid-body verification blocks |
| #13–#15 | Apr 24 – Jun 01, 2024 | 0db announced (4 May target), slips (18 May); "Copernican revolution": AST traversal → stack machine; debugger shipped; no size tracking yet |
| #16–#18 | Jun 08–22, 2024 | Four-case buffer-access taxonomy; 1D bounds for constant size + constant index; multi-dimensional arrays; declarations and statements converged |
| #20 | Aug 28, 2024 | Relational operators via "reduction to perfect overlap"; `==`/`!=` converged; multiplication over ranges flagged as unfinished |
| #21–#22 | Sep 07, 2024 (+stale Aug 28 stamp) | Refactor: test harness, generated Makefile, modules re-cut; then local-constant size finished with caller-side bounds; "See you on Oct 5." — never came |

Topic sweep across all 23 posts: **zero** occurrences of threads, atomics, memory models,
concurrency, races, SMT, model checking, CBMC, any other verifier, Rust, C++, wasm, or
C99+. C89 is the only standard cited. The blog's stated scope is single-threaded C.

---

## 6. Ingestion strategy: clean-room Tier 0 reimplementation (Andrew, 2026-12-05)

**Decision: clean room, no baggage.** Tartarus reimplements xr0's *published design* from
scratch as Tier 0 C89 slices. No upstream code is carried: no fork, no port of `gram.y`,
`lex.l`, flex/bison output or any xr0 `.c` file. The design (abstracts `~[ ]`, `setup:`,
`.clump`, one-by-one verification with propagation, topological order) is the
specification; the upstream test corpus (160 cases at `cd306c2`) is **behavioural
reference data only**: its expectations are re-expressed as Tartarus's own tests, and a
slice is accepted when it matches those expectations for its area *and* passes new tests
that upstream fails (the soundness holes of section 4).

| Option | Verdict | Reason |
|---|---|---|
| Fork and harden | reject | The blockers are semantic, not stylistic: operator-dropping actions, `assert`/`exit` control flow, file-scope parser state, `popen`/`tmpfile`/`/dev/tty`, recursion in the traversal core. The source is `gnu11`. |
| Port the code slice by slice ("transplant") | reject | Still inherits upstream's structure and its unsound choices; translation invites copying the holes. |
| **Clean-room reimplementation** | **keep (decided)** | No inherited defects; every slice is born Tier 0 C89 and MISRA-clean; the design and the corpus expectations survive as spec and test data, which is all of upstream's value. |

Slice order (value → state → verify → ast → front end; upstream module sizes below are for scale only, no code is reused), each under the 8 files / 2,500
line caps, because each slice is then able to check the next one:

1. value/range arithmetic (upstream `value/` 2,011 + `math/` 439 lines) — self-contained;
   it is the arithmetic that will verify everything else, so correctness there is the seed
   of the self-hosting rule. Range multiplication gets fixed here.
2. symbolic state (upstream `state/` 3,753) — lvalue/rvalue definedness, heap, object
   identity, and the object sizes upstream never tracked.
3. verifier (upstream `verifier/` 1,124) — paths, branch merge, splitting, rconst keys.
4. AST/abstracts (upstream `ast/` minus generated parser) — abstracts, topological order,
   linkage; abstract identity by digest, not string equality.
5. front end (upstream `gram.y` 974 / `lex.l` 397) — **last**, with explicit actions for
   every operator, real `sizeof`, casts, `switch`, `while`/`do`, typed ranges. This is one
   front end used twice: here, and as the replacement for libclang in `tartarus-lint`.

Acceptance gate per slice: (a) upstream verdict parity on the cases in its area, with
explicit expected verdicts written out (upstream's silence-is-golden driver is not
sufficient); (b) the upstream-failing fixtures for the §4 holes that the slice closes;
(c) self-verification by slices already accepted. Upstream stays read-only at
`build/xr0-adopt/`.

---

## 7. Verdicts on the four ideas

| # | Idea | Verdict |
|---|---|---|
| 1 | xr0 abstracts → CBMC function contracts so each function is proved once | **amend** |
| 2 | `t_lower` lowering GNU C and C99–C23 sugar to C89 before any prover | **keep, scoped** |
| 3 | C++ verified only at a modelled `.hpp` boundary, kernels collapse to Tier 0 | **amend** |
| 4 | weak memory designed out: DRF-SC + confinement + `t_threads` + herd7 | **amend** |

**1 — contracts projection.** The right instinct with the wrong arithmetic of work: xr0
abstracts are two different things. They carry an *ownership face* (`.clump`, `.alloc`,
`@e`, leak/UAF/double-free) and a *functional face* (`[a?b]` ranges, claims). CBMC
`requires`/`ensures` are side-effect-free boolean expressions and cannot spell ownership
without ghost variables. So xr0 keeps the ownership face; the functional face is projected
into CBMC contracts by one pass with pinned digests, so a function is proved once and the
call site only checks the local claim. **Blockers:** CBMC contract-clause support on the
pinned image (Debian trixie apt) is **unprobed** — no `--enforce-contract` or contract
string exists anywhere in the repo, so probe before promising; and a contract substituted
at the call site is an *assumed* contract, so it must be entered in the axiom ledger or
Q13's non-axiomatic rule is silently broken.

**2 — `t_lower`.** It is not optional: with `sizeof`=1, casts dropped, `* / %` dropped and
`unsigned`/`long` swallowed, anything not lowered into that narrow shape is silently
mis-verified, and CBMC 6.6 mis-modelling GNU range designators is a known false-failure
class. Order the passes **UB normalisation first** (lowering must not preserve a UB meaning
the source does not have), never lower `volatile`, atomics, or code inside audited
`t_threads` primitives, and give it a **declared-gap list** it refuses loudly instead of
approximating. It is an in-tree Tier 0 slice on the shrink-only ledger, not a foreign tool.
The lowered artifact is a proof input, never the source of truth.

**3 — C++ boundary models.** The shape is right (xr0's own `libx/` is six headers of
signatures only, justified because the library is reasoned about from the Standard's rules,
not from an implementation). Three corrections: STL is the worst first target, since CBMC
crashes on STL containers and stops at C++11, so start with the C-style models that already
exist (`t_vec`, `t_map`, `t_sb`); "verify only the boundary" turns the models into
unverified axioms, which Q13 forbids, so split into an axiomatic model layer (counted and
reported) plus a verified Tier 0 implementation that must refine it (differential test);
and rename — one `libx` is enough, call it `t_model` / `t_model_cxx`.

**4 — weak memory designed out.** Two of the four legs have no evidence behind them: xr0
has *zero* concurrency content in 23 posts, and the engine is single-threaded symbolic
simulation with a call stack, so "xr0 ownership abstracts prove race freedom" is a new
semantics project, not a port, and must not appear in a v0.5.0 exit criterion. `--mm` and
`goto-instrument` appear nowhere in the repo. herd7 is a brand-new OCaml dependency and the
foreign-dependency ledger is **shrink-only (Q26)**, whose only admissible category is "keep
as an independent oracle, with the reason" — that needs Andrew's explicit decision, not a
plan assumption. What survives and is true today: DRF-SC as the design law, atomics confined
to audited `t_threads`/`t_atomic_u32` primitives with static ordering rules always on, and a
Tier 0 `t_litmus` generator turning each primitive's contract into an allow-set of
observable outcomes, executed on already-ledgered lanes and diffed like every other
accelerator. No new dependency, and the audit line becomes "DRF-SC enforced structurally;
N litmus cases green on M lanes" instead of "weak memory: not model checked".

---

## 8. How Andrew's vision is served

The vision (`docs/v0.5.0/vision.md`) names three goals — xr0 for C++, xr0 for every C user,
and xr0-and-CBMC — and says to follow xr0's own vision. All three are **kept**, but none of
them is delivered by extending xr0's parser:

- **xr0 for C++.** Not "parse C++". Verify the Tier 0 kernel plus the model library, and
  prove the boundary contract that a conforming C++ caller must satisfy. That turns
  "collapse the pieces to Tier 0" from a slogan into a testable theorem, and it is the only
  version deliverable in v0.5.0. The C++-language subset (templates, classes, references
  at ISO C++17) is a later, low-confidence item.
- **xr0 for every C user.** Carried by `t_lower` (UB normalisation, then GNU C and
  C99–C23 sugar, with a declared-gap list) so every prover sees a subset it can prove
  honestly, plus the ownership abstracts doubling as the checker for GNU
  `__attribute__((cleanup))` RAII — real value for C users without changing their standard.
- **Lighter CBMC.** Not xr0 replacing CBMC's arithmetic; xr0 replaces CBMC's *scope*. xr0
  discharges the ownership family (leak, double free, use-after-free, uninitialised read,
  null deref, clump discipline) compositionally at function boundaries, and the functional
  face of each abstract is projected to a CBMC contract so a function is proved once and
  replaced at its call sites. Harnesses shrink from whole-slice unwinding to one function
  plus contract. KPI already in the roadmap: the `t_json` proof that needs
  `TARTARUS_FORMAL_TIMEOUT=120` today. Bit-precise arithmetic, overflow, floats and deep
  induction stay CBMC's.

The common thread: xr0's *design* — abstracts, the lvalue/rvalue rule, actual-vs-abstract
propagation, one-by-one verification in topological order — is carried onto a
Tartarus-owned front end and `t_lower`. The parser is the part we rewrite, not the part we
inherit.

---

## 9. Novel ideas

All ten come from the ingestion brainstorm; confidence and target release as assessed there.

| # | Idea | Confidence | Release |
|---|---|---|---|
| N1 | Soundness ratchet as an exit gate: each §4 hole becomes a positive test that upstream must *fail* | high | 0.5.0 |
| N2 | Two-engine cross-check (`verify --cross`): xr0 vs CBMC disagreement is a *prover* bug with a minimised witness | high | 0.5.0 |
| N3 | Verdict fingerprint cache: digest(abstract, body, deps, engine, options) → verdict, so re-verification is incremental | high | 0.5.0 |
| N4 | Trace-first debug artifact instead of rebuilding 0db's REPL: versioned all-paths JSON trace, agent-exposed | medium-high | 0.5.0 |
| N5 | Annotation inference as a patch (`guess-annots`): conjectures with fingerprints, never silently consumed | high | 0.5.0–0.6.0 |
| N6 | Ownership abstracts as the GNU `cleanup`/RAII checker, verified on every exit path | high | 0.5.0 |
| N7 | Axiom ledger (Q13 made mechanical): `axiom` functions, model signatures, malloc-succeeds, replaced contracts, lowering gaps — one artifact with digests, counted by `tartarus audit` | high | 0.5.0 |
| N8 | "Collapse to Tier 0" as a theorem: prove the boundary contract, not the language | medium-high | 0.5.0 (claim) |
| N9 | `t_litmus` instead of herd7: Tier 0 allow-set generator, same source emits the statically forbidden set | medium | 0.5.0 v0 |
| N10 | Tartarus is canonical from day one: the clean-room engine is the reference; where it disagrees with upstream's corpus expectations, the disagreement is triaged as an upstream bug or a recorded design change (no upstream code to sync) | high | 0.5.0 |

Three more that are small but disproportionately useful: loop invariants by interval
analysis over the guard plus the path conditions already computed at the loop head (affine
case only, no SMT, high confidence, 0.5.0); `.clump`/`.alloc` inferred from pointer
provenance (high, 0.5.0); and refusing loudly — a declared gap per function, surfaced by
`tartarus explain` (high, 0.5.0).

---

## 10. Risks and open questions

Risks, in order of severity:

1. **v0.5.0 over-commits** (ingest xr0, C++, every C user, lighter CBMC — four large
   promises in one release). Cut in this order under pressure: C++ language subset (keep
   N8's boundary claim) → full `t_lower` (keep v0) → non-affine loops (keep affine). Never
   cut the soundness queue; cutting it makes every other claim unsound.
2. **Silent unsoundness while "finishing features".** Operator semantics, `sizeof`, casts
   and `switch` land before any new capability, each with a fixture, and N1 makes the
   regression impossible to reintroduce quietly.
3. **The 160-case oracle is weaker than it looks**: non-`FAIL` cases pass on silence and 9
   are permanently ignored, including the flagship matrix demo. Parity is necessary, not
   sufficient; explicit expected verdicts are part of the slice gate.
4. **Two-engine drift** (one abstract, two projections): digest-pinned projection, the
   axiom ledger, and `--cross` on every verify.
5. **DRF-SC as a promise before it is a proof**: do not print "race-free" until `t_litmus`
   is green on at least two primitives across at least two lanes.
6. **The clean-room engine must avoid recursion from the start** (Tiers 0–3 ban it): an
   explicit worklist plus the N4 trace format keeps the traversal observable and testable.
7. **Upstream abandonment** — no maintainer, no PRs accepted. Irrelevant to the code
   (clean room, nothing carried), but the design record lives only in archived blog posts:
   this file plus §11 is the durable copy, and N10 states the canonicity rule.

Open questions for Andrew (do not assume an answer):

- May `t_lower` ever emit a Tier 0 *copy* of user code that is treated as canonical?
  (Recommendation: never — proof input only, digest-labelled.)
- Does herd7 enter the foreign-dependency ledger at all, given Q26 is shrink-only?
- Does "xr0 for C++" mean the boundary theorem (N8) or a C++ front end? Only the first is
  deliverable in v0.5.0.
- Is the 1500-line advisory target per slice waivable in writing for the front end, or does
  the front end ship in two slices?

Correction to record here: earlier Tartarus notes describe xr0 as "loops not yet
verified". That is wrong. The `for` + `~[ i = [a?b] ]` form *is* verified and green; what is
red is non-constant loop bounds, `while`/`do`, and any inferred invariant.

---

## 11. Reproduce

```sh
# Repo and status
git clone https://github.com/xr0-org/xr0.git
cd xr0 && git log -1 --format='%H %ad %s' --date=short    # cd306c2, 2026-06-11
git branch -r | wc -l                                     # ~110 remote branches
git log -1 --format='%ad %s' --date=short origin/feat/unipath
awk -F: '/CFLAGS/,/Wstrict/' scripts/tmpl.mk              # -std=gnu11, LEX/YACC

# Build and run the oracle (needs cc, flex, bison, bash, bc, valgrind)
./configure && make && ./tests/run        # 160 cases; see tests/wmw-www for ignored ones

# Blog posts (23 of them; there is no post 19), via the Wayback snapshot
BASE='https://web.archive.org/web/20250617112121id_/https://xr0.hyloblog.com/updates'
curl -s "$BASE/index" | head -100
for s in 00-we-thought-wed-be-further 01-slight-change-of-plans \
         02-the-matrix-program-verifies 03-one-week-early 04-one-day-early \
         05-vincemus 06-new-year 07-the-end-to-end-in-sight 08-tilde 09-linkage \
         10-topological-sort-and-a-speebump 11-one-last-thing \
         12-solved-use-after-frees 13-were-making-xr0-into-a-static-debugger \
         14-progress-on-the-debugger-but-not-there-yet \
         15-debugger-done-next-stop-buffer-overflows \
         16-steps-rather-than-leaps-into-bounds 17-1d-bounds \
         18-multi-dimensional-arrays-and-bounds 20-reduction-to-pefect-overlap \
         21-refactoring-with-great-zeal 22-on-to-the-local-constant-index-case ; do
  curl -s "$BASE/$s" > "post-$s.html"
done

# Specific claims in this document
sed -n '294,322p;816,846p' src/ast/gram.y     # sizeof=1, casts, * / %, switch, while
sed -n '481,483p;523,533p' src/ast/gram.y     # specifier discarded, types commented
sed -n '5,11p' scripts/tmpl.mk                # gnu11, lex, bison, valgrind
sed -n '43,53p' tests/run                     # silence-is-golden oracle
sed -n '419,563p' src/main.c                  # main/verify/strip entry points
```

Tartarus-side cross-check: `while` at `Tartarus/core/t_cscan/t_cscan_lex.c:393` and
`switch` at `Tartarus/core/t_json/t_json.c:389` — the two constructs xr0 cannot parse.
