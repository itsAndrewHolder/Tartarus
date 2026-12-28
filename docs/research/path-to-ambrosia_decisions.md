# Rev 9: the path to Ambrosia (2026-12-16)

## Mandate and method

Andrew, 2026-12-16 (during CP 8.21f): "rework the future plans in a way that is cohesive, and gets us to Ambrosia with
grace and peace of mind. Do adversarial reviews on your plans, and section them piece by piece. 0.4.0 is within scope.
Do whatever it takes to get us to Ambrosia."

Method:
- An inventory of all 118 remaining v0.4.0 cards.
- A per-release inventory, v0.4.1 to Ambrosia.
- Three adversarial reviews, sectioned: v0.4.0 and the principles; v0.4.1 to v0.6.1; the spine to Ambrosia (the
  last from the current plan's side).
- A second round: a fidelity check of all 30 severity 4-5 findings, and a re-judgment of the spine.

Working files: `~/Work/.research/ambrosia-olympos/rev9/` (private).

## Result

The roadmap was mostly right. It had one serial dependency that was not real, and text left stale by the 2026-12-16
rulings (Go until Ambrosia, the century-path review).

## Decisions

| # | Decision | Option | Notes |
| :- | :- | :- | :- |
| R1 | **Ambrosia Stage 1 no longer waits for Tier -1, `tplibc` and the owned compiler to be finished.** Its entry needs three things: (1) the C mastery gate holds, unchanged: five criteria for two consecutive releases [**Changed (Andrew, 2026-12-23, E13):** six; the sixth says that C has been stressed enough] [**Confirmed (Andrew, 2026-12-27):** "C mastery is required for Ambrosia. We can't just skip to it."]; (2) v0.8.0 "Firewall" has landed; (3) the Ambrosia readiness set is done (below). The compiler, the C89 libraries and any Tier -1 rung still start at the gate, as ruled. They run beside Stages 1-2 and must be finished before the Stage 3 seed lock. | Rec. (Andrew, 2026-12-16: accepted) | **Reverses:** `docs/roadmap.md` "order of work" step 6, the "later" row of the release table, and the "Ambrosia, OlympOS" start row; the 2026-12-10 direction "Ambrosia after C and assembly mastery", for the assembly part (Tier -1 follows its own decisions, below). **Does not reverse:** axiom 10, including the compiler's start at the gate; the C mastery gate (v0.4.1 grill-me C7); the rejection of shipping Ambrosia early (Stage 1 is internal and nothing is frozen until the lock); the Go-until-Ambrosia decisions Q1-Q12. **Cost:** the readiness set (one grill-me session, two milestones, one card) takes serial goal time and Andrew's review time out of v0.7.x-v0.8.x. Its slip never delays a C release's exit; Stage 1 waits instead. **Gain:** Ambrosia starts after the gate, Firewall and the readiness set, not after Tier -1, the libraries and the compiler, which are several releases each. |
| R2 | **C89 is a floor for reach, never a ceiling for the language.** Ambrosia is its own language, not shaped to fit C89: a feature that cannot be lowered to C89 still ships, and the C89 emitter reports it per lane as "not available here" or "available at speed X" (hardware changes speed, never verdicts). C89 keeps three jobs: the bootstrap and trust root (the seed, built by many independent C89 compilers for diverse double-compiling); the off-ramp, Ambrosia emitting C89 for any machine or qualified toolchain that has only a C89 compiler; and the on-ramp, Tartarus verifying existing C89 before it is translated. It is no longer the language new code is written in. | Rec. (Andrew, 2026-12-16: "I agree that C89 is a floor for reach, never a ceiling") | **Context:** CP 8.21f's measured gaps (copy, `mul_wide`, `add_with_carry`, the SHA extensions) are language and compiler limits, not hardware ones; see `docs/research/near-asm-experiment.md`. **Consequences:** the core specification gives every feature a C89 lowering or a per-lane "not available" verdict (readiness item 2); concurrency on multicore C89-only lanes needs lane primitives, since C89 has no memory model. **Does not change:** the Stage 3 seed lock, the Tier 0 no-break promise, axiom 10's reach, or the byte-width rulings (24 and 9 out for the C89 backend only). |
| R3 | **[Superseded by R4, Andrew 2026-12-16]** **Three verifiers, three names, one name per codebase.** **Zeus** is the verifier of C from v0.5.0 on, at every stage. **Omphalos** is the C89 proof core that proves Ambrosia programs at compile time: built from Stage 1, frozen into the seed at the Stage 3 lock, changed only by a relock, and kept as the archived oracle after Stage 4. **Hermes** is Ambrosia's own verifier, written in Ambrosia from Stage 4: the sub-second, per-function "superpowered typechecker". | Rec. (Andrew, 2026-12-16: chosen) | Omphalos is the stone given to Cronus in Zeus's place and later set at Delphi as the fixed centre of the world: a frozen stand-in that every later build is measured against. Hermes is the god of speed and of boundary stones; the function interface is the proof boundary. Each name means one language and one set of rules. Zeus's v0.5.0 three-valued verdict is the shape Omphalos inherits (gate G1.5) |
| R4 | **Zeus is Ambrosia's own verifier; Themis verifies C (supersedes R3).** **Themis** is the verifier of C from v0.5.0 on, at every stage (R3's "Zeus"; the v0.5.0 release is "Themis"). **Omphalos** is unchanged: the C89 proof core that proves Ambrosia programs at compile time, built from Stage 1, frozen into the seed at the Stage 3 lock, changed only by a relock, and kept as the archived oracle after Stage 4. **Zeus** is Ambrosia's own verifier, written in Ambrosia from Stage 4: the sub-second, per-function "superpowered typechecker" (R3's "Hermes"). **Hermes** is reserved, unassigned, for a later codebase that carries verdicts fast (an editor daemon, say) if one is ever split out. One name per codebase still holds. | Rec. (Andrew, 2026-12-16: "Zeus, as the God of Olympus, ought to be in the final Ambrosia version"; chose Themis and "Reserve it") | The myth runs in plan order: Cronus swallows his children; Rhea gives him the Omphalos stone in Zeus's place; Zeus grows up, frees his siblings, locks the Titans in Tartarus and rules from Olympus (OlympOS); he sets the stone at Delphi beside the oracle (the archived oracle after Stage 4). Themis, Titaness of divine law and right order, held the Delphic oracle before Apollo and sits beside Zeus as his counsellor: the C verifier is never replaced and keeps judging C beside Ambrosia's. Themis's v0.5.0 three-valued verdict is the shape Omphalos inherits (gate G1.5) and Zeus after it. **Names in older text:** in rows R1-R3, in dated research, decision logs and done-log rows written before this row, "Zeus" means the verifier of C (now Themis) and "Hermes" means Ambrosia's verifier (now Zeus); living plans were renamed the same day, except two comments in `core/t_topo` ("Zeus-shaped DAG"), renamed when that slice is next changed. |
| R5 | **Ambrosia fixes meaning, never format.** The language and its core specification define typed values and what they mean; how a value is written down (JSON or anything after it) is a replaceable library, not part of the language. Each format's library proves that writing a value and reading it back gives the same value. One official format per purpose at a time, and at least one real artefact (the gate report) exists in two formats from the first release that has one, so the swap is tested and not only promised. Every stored hash and signature names the format and the algorithm it covers. Source text works the same way: the specification names the characters the language needs and the encoding is declared, never assumed. | Andrew, 2026-12-18 ("I'd like if Ambrosia was agnostic to JSON and open to alternatives that could be swapped in"; "I generally want Ambrosia to be flexible, because as the improved base layer of the computing world, that's what it has to be") | **Context:** C left byte size and character set open and outlived the machines it started on, but left the differences silent (code that assumes consecutive letters breaks on EBCDIC with no warning); Ambrosia keeps the openness and makes each assumption a checked fact, as already ruled for byte widths. JSON also cannot carry every Ambrosia value: many readers lose integers above 2^53, and it has no raw bytes. **Consequences:** two more items in the core specification (readiness item 2); the seed pins the report's value schema and names its encoding instead of pinning JSON. **Does not change:** Tartarus's own files stay strict JSON (`data-formats-json-yaml-msgpack.md`), the canonical JSON writer of v0.4.1 (Go until Ambrosia Q6), and every v0.4.0 card. **Cost:** nothing before the core specification; after it, a second format library with its proof. |
| R6 | **Ambrosia ranks above Tier 0.** When Tartarus is improved with Ambrosia code, that code counts as "Tier 0 or better": `portable_ratio` (CP 11.8) rises with it and never falls. In the first stages Ambrosia writes C89, and that C89 passes the Tier 0 gates like any other. When Ambrosia code stands on its own proof alone is not decided: the proposal is, once its checker proves at least what those gates prove. | Andrew, 2026-12-22 ("Ambrosia is a purity above Tier 0 ... when we recursively improve Tartarus with Ambrosia code, that trumps Tier 0") | The last sentence of the decision is a question for the Ambrosia grill-me. |
| R7 | **A charter that can say no: nine rules for the language, as a direction.** Ambrosia is meant to be the portable assembler, and a language grows too large one reasonable feature at a time. (1) **One size budget** in things a tool can count: grammar rules, types, kinds of statement, forms of contract, proof rules and the words of the core library. The first count is taken from the core specification, and it rises only with a signature. (2) **A feature comes in only if** it closes a bug class or states a machine fact, cannot be a library or a generator, and has one way to write it. A better score or an easier move of old code is no reason. (3) **It reads downwards:** each construct shows what it becomes, in C89 or in a named machine operation; where a lane has neither, it says "not available" (R2). (4) **Nothing hidden:** no allocation, call, jump, lock, conversion or kept state that the source does not show. What a compiler below us adds is listed for each lane, with where it comes from. (5) **The bare machine first:** ordinary code needs no runtime and no operating system, and Ambrosia does not know OlympOS. (6) **There is a way down, and it is said out loud:** an allocator over raw memory, a byte copy near assembly speed, a page-table change with its fence, an interrupt entry and a context switch can be written in it, and the gate for the language is that they are. A program may depend on a machine; the source then says on which machines it runs, which operation it uses and what that does. A program that says nothing uses only what every lane has, and runs everywhere. (7) **Safety is paid at compile time:** proved, disproved or unknown. Unknown builds and runs, is marked and counted, never passes as evidence, and ships only by signature. How clever a prover is never changes what a program means. (8) **C's calling convention, never C's source.** (9) **Things may leave:** an edition can remove a feature, and a checked rewriter carries old code over. | Andrew, 2026-12-27 ("All nine as direction (recommended) makes sense. We can adjust course when we reach the interlude on where we feel C mastery has been sufficiently established.") | **Direction, not law:** it binds each draft from now on. Each rule is open again in the Ambrosia grill-me, which comes with the readiness set, and changes there with a reason. **Why now:** R2 took away the only veto (what does not lower to C89 stays out) and left a report in its place, and a report stops nothing. **Consequences:** three items in the core specification (readiness item 2) and four questions for the grill-me (item 1). **Proposals of ours that follow from it, not ruled:** a list of the calls that a compiler adds, already for C in v0.4.1 (`gate:added-calls`, from rule 4); a first rule for our own compiler (`owned-compiler-inputs.md`); what rule 5 means for the rights of OlympOS (`olympos-poc-inputs.md`). **Does not change:** R1 to R6, any card, the order of the releases. **Cost:** none before the core specification. |

## Ambrosia readiness

Interleaved with v0.7.x-v0.8.x, one goal at a time:
1. An Ambrosia grill-me with Andrew (one session).
   Questions already waiting for it (Andrew, 2026-12-18; open, nothing decided):
   - **Weak contracts.** A proof shows that the code keeps its contract, not that the contract says what was meant,
     and an agent that writes both can promise almost nothing. Should a contract be refused when a deliberately broken
     body also passes it (mutation testing of contracts)? Should every contract-only change need a reviewer other than
     its author, and not only a change to a trusted component?
   - **Distinct types.** Should the language let two types with the same representation refuse to mix (metres and
     seconds, a user ID and a file ID)? It catches a swapped argument with no contract written. What does it cost in
     explicit conversions, and how does it lower to readable C89?
   - **When Ambrosia stands on its own proof** (Andrew, 2026-12-22, R6). It ranks above Tier 0. While it writes C89, that
     C89 passes the Tier 0 gates. From which point is its own checker enough, so that those gates are no longer the judge?
   - **The nine rules of R7** (Andrew, 2026-12-27): does each still hold, now that C has been bent every way?
   - **How a program says that it depends on a machine** (R7, rule 6). Proposal: a marked block at the place of use that
     names its machines, `on target {riscv64, x86_64} { ... }`, so that nothing in a second place has to be kept in step.
   - **Who may hold an address, and for how long.** Regions that exist only in the proof, or loans that end where the text
     ends? The second is easier to check and is the kind of feature that makes a language large (R7, rules 1 and 2).
   - **What counts for a part that belongs to one machine.** A page-table change in Ambrosia is good code and not
     portable. Proposal: it counts as Ambrosia, and is listed with its machines instead of in `portable_ratio` (R6).
   - **What rule 8 means for headers** (Andrew, 2026-12-27). A header is C source. Proposal: the language never accepts C,
     and a tool outside of it may read a header and write the declarations.
   - **Is a language still needed?** (Andrew, 2026-12-27) Which classes of mistakes are left that no rule, proof or test for
     C closes, and that a language would close? The lists of what the checks do not see (`docs/v0.4.1/details.md`) are the
     evidence: from CP 9.19 on, each row says whether a tool or only a language closes it.
2. The Ambrosia core specification (one milestone). It covers:
   - the memory model, before any syntax;
   - the Stage 1 subset grammar;
   - types and alias rules;
   - status totality;
   - the Ambrosia-to-Tier-0 runtime boundary (I/O, memory), frozen before the self-hosted compiler is written;
   - for every feature, its lowering to C89 or its per-lane "not available" verdict (R2: C89 is a floor for reach, never a ceiling for the language);
   - the data model: typed values and their meaning, apart from any format they are written in (R5);
   - source text: the characters the language needs, and how a file declares its encoding (R5);
   - the first count of the size budget (R7, rule 1), Omphalos included;
   - the five programs of R7, rule 6, each written out in the drafted grammar: they show where raw memory, a fence, an
     interrupt entry and a context switch fit. Memory rules cannot be added later. Stage 1 may still leave some of them to
     the registry in C89, and then says which;
   - the language written in itself: its own compiler needs constant tables, so the Stage 1 grammar has them;
   - the interface to C (Andrew, 2026-12-27): how a C header becomes declarations (a tool that reads it with the owned front
     end, compares them at every build and lists each name it cannot take over, with the reason), what a C function counts
     for in a proof, and what happens with unions, bit fields, variable argument lists, `long double`, thread-local and
     `volatile` objects, macros and inline functions.
3. An independent oracle for the subset (one milestone), built after Firewall lands.
   - The author and oracle roles are separated, as in Tartarus's strictest procedure.
   - Andrew reviews the specification and a sampled test corpus himself; that review is the part no agent wrote.
   - Anything less is labelled weak independence.
4. The archived pre-project compiler binary, pinned with Andrew's legal sign-off (one card).
5. The v0.5.0 certificate checker, listed in the trusted-base manifest.

## The spine

| Step | When | What |
| :- | :- | :- |
| v0.7.0 "Crucible", v0.7.1 | unchanged | All four gates; C mastery criterion 5, not narrowed. **Subject:** the C slices and the seed path, then user slices; the Go host is excluded (Go until Ambrosia Q5). |
| v0.8.0 "Firewall" | unchanged | Test provenance, tautology detection, independent spec oracles, `repro` negative fixtures, `review --adjudicate`, the "spec from behaviour" descent check. Lands before any agent writes seed code or the Ambrosia oracle. |
| v1.0 | unchanged content | The attested checklist and our own C89 corpus through the full pipeline. No promise attaches to v1.0. It is not a prerequisite of Stage 1. |
| Ambrosia Stage 1 | the R1 entry | The C89 seed bootstraps the language: owned front end, checker, canonicaliser, C89 emitter, scanner generator, and Omphalos, the proof core with Themis's three-valued verdicts (R4). Exits on gates G1.1-G1.6, including a self-hosted Ambrosia compiler rebuilding byte-identical, with the archived binary as a partner from day one. Internal: no users. |
| Owned C89 compiler | at the gate (axiom 10, unchanged) | Seed-first: its first goal is rebuilding the seed. Axiom 10's reach is unchanged: every place C89 exists, replacing MSVC and `cl2000`. Its own diverse double-compiling (gcc, clang, the archived binary) runs before it partners the lock. It shares the owned lexer and scanner generator with the seed, so it counts as a weak diversity partner. Seed changes from Stage 2 are not backported into it. |
| C89 libraries and backends | at the gate (unchanged) | `tplibc-core`, `tplibc-hosted`, `tglibc` and the Windows backends are built in C89, Kampe-hard. Each is ABI- and behaviour-frozen before any Ambrosia code is written against it, and before Stage 4. They then serve as oracles. |
| Tier -1 | its own decisions | **Speed role:** CP 8.21f's report decides between hand kernels behind the full C mastery gate and Ambrosia machine operations by validated generation (Andrew's 2026-12-16 preference, pending). **Ruled (Andrew, 2026-12-16, CP 8.21f): narrow.** Tier -1 holds only ISA kernels and lane primitives, each behind a C89 twin; everything else comes through generators; the roadmap's Tier -1 text is rewritten at CP 8.21g. **Trust role:** whether a full-source bootstrap rung precedes the lock is a separate row in CP 8.21g's decision pack. |
| Stage 2 | as many releases as needed | Bounded self-improvement into the C89 seed, under its exit criteria. The second round-trip decision is taken when Stage 1's gates are green. |
| Hardening release | before the lock | The future-lowering dry run. Diverse double-compiling of the seed, varying the compiler (gcc, clang, the owned compiler, the archived binary) and the libc (glibc, musl, `tplibc-core`). The promise's scope is defined. The v0.5.1 deprecation windows close through an X.Y.1. Themis's open items (recursion, `t_lower`, byte widths, constant time) get their homes. |
| Stage 3: the lock | gate-driven | The convergence point: Stage 2, the hardening release, the compiler's own double-compiling, the C89 freezes, and the bootstrap rung if ruled in. The C89 seed is locked. **The Tier 0 no-break promise starts here** (2026-12-16). |
| Stage 4 | after the lock | First, Ascension (Go until Ambrosia Q10): Tartarus rewritten in Ambrosia passes the asymmetric dual-run (the harness and its corpus, moved from v0.5.1), the host-speed rule moves to the Ambrosia host, and Go retires. Then the product libraries in Ambrosia, then Ambrosia's own promise. |

**One goal at a time.**
- After the gate, each release names at most one Ambrosia milestone and one C-track milestone (compiler, libraries,
  Tier -1 rung).
- The lock is where they converge.

## What else Rev 9 settles

These follow from the 2026-12-16 rulings and change no gate.

**Principles**
- **Stages run by gates, not version numbers.** Releases keep their numbers and the X.Y.1 pattern.
- **Double builds only where they buy trust.** The Go host is ported once, at Ascension. The C89 libraries are frozen,
  remade in Ambrosia, and kept as archived oracles.
- **Speed stays a first-class Tier 0 goal** (axiom 1, unchanged). It comes through catalogue shapes, generators, lane
  primitives, and recorded per-lane flags if CP 8.21f's controls justify them.
  - C89 has no SIMD or ISA-extension path, so that speed is outside Tier 0 by nature: that is why Tier -1 exists.
  - No ceiling is declared on Tier 0.

**v0.4.0**
- **No card moves.** Every remaining card serves a mission exit criterion (E1-E10); moving one would narrow the
  mission and bring Ambrosia no closer.
- **Two re-cuts.** CP 12.22's lane matrix and CP 12.33's done-when and templates shrink to the lanes v0.4.0 keeps,
  following Rev 8.3 Q2's lane moves.

**v0.4.1**
- **Unchanged goal.** Every bug class is caught before the stress test.
- **Kept in v0.6.x**, each with a covering catcher recorded in CP 8.21g's table:
  - `L4-eval-order-diff` [**Moved to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P12):** built as a C89 interpreter on the owned front end] (it needs the owned front end's IR; CP 8.32 covers the class);
  - SHARC gen 1 [**Returned to v0.4.1 (Andrew, 2026-12-17, CP 8.21g P3)**] (it needs our own assembler);
  - `L3-kernel-y2038` (the hostile OS seam's past-2038 clock covers the class);
  - `L5-weak-mm` (the litmus lane covers the class).
- **Added, each with a budget in the plan pack:**
  - the semantics document, as its own milestone and the root of Kampe, scoped to Tier 0's integer, pointer and
    object rules;
  - the idiom catalogue, generators and lane primitives;
  - the Kampe-tax test;
  - the unverified-path rule;
  - survival documents;
  - an archived open-weights scoreboard row;
  - the self-hosting scoreboard row (Go until Ambrosia Q5).
- **Slip order if over capacity** (to v0.5.0's first milestone, rows kept): the open-weights row, the survival
  documents, the generators. A catcher, Kampe, the semantics document, the catalogue and the lane primitives never
  slip.
- **The regex gate.** Its comparison against Go's `regexp` is an external oracle, outside the generator's own suite,
  and runs until Ascension, not "until v0.6.0 deletes Go".

**v0.5.0**
- **Certificates** (ruled 2026-12-16), in the smallest scope:
  - They cover what the per-function rungs settle at Z6, as a per-function verdict record plus a digest chain.
  - The checker is a small Tier 0 C89 program, so Go never enters the proof trust root.
  - It re-checks obligations and recomputes digests; it never re-proves.
  - CBMC-settled residue gets `not_checked` certificates.
  - A wrong accept blocks Z6, and a fault-injected checker must yield `not_checked` (that fixture moves here from v0.6.1).
  - The three-valued verdict is the shape the Ambrosia Stage 1 checker inherits (gate G1.5).
  - Budget: at most one milestone, and it never delays Z6's speed exit.
- **Three-valued verdicts.**
- **Speed-loss cause tags in the stress test's failure register:**
  - our deferral goes to the Tier -1/Ambrosia list;
  - a true C89 gap gets a lane primitive;
  - a design fault becomes a v0.6.0 lesson.

**v0.5.1**
- **Kept:** the internal freeze and all speed items, including the on-the-spot micro-benchmarks and per-lane loop
  latency.
- **The dual-run harness and its corpus** move to Ascension as one tool with the twin comparator (Go until Ambrosia
  Q5); they are not deleted.
- **Added:** the refinement check (weaker precondition, stronger postcondition) at the freeze.

**v0.6.0 / v0.6.1**
- **Removed:** the remaining C89-host lines.
- **Re-scoped:** `L0-reproducible` and attestation cover the C slices and the seed path. The Go host is excluded
  (Go until Ambrosia Q5).
- **Fault sweeps** cover the C slices and Themis.

**OlympOS**
- **The microkernel proof of concept** stays at v0.6.x (Go until Ambrosia Q4).
- **Before it starts:** an OlympOS grill-me that locks its own axiom set, then the abstract specification of the
  kernel objects and revocation.

**Process**
- A cost line (cost, what it pushes back, rulings it touches) before every new ruling.
- A placement-ledger script, which only flags.
- `plan-coherence.sh` at every release close; CP 8.21g builds it.
