# CP 8.21g: plan coherence and the bug-class decision pack (2026-12-17)

Card: `docs/v0.4.0/checkpoints/M8.md` CP 8.21g. Rulings: `docs/research/cp8.21g-plan-coherence_decisions.md`.

> **Read the rulings first.** This file is the pack as put to Andrew. Where his rulings differ from a recommendation here, the rulings file is the plan. For example, P3 returns all five lanes to v0.4.1, where this pack recommended keeping some in wave 2.

The counts below are from before the rulings: 77 classes then, 82 after.

## What exists now

- `docs/bug-classes.json` is the source of truth. It lists 77 bug classes on 18 axes. For each class it gives the catchers (gates, lanes, rules and cards, each with the release it lands in) and the items that need the class caught first, such as the v0.5.0 Windows C runtime pilot. It also lists every decision a placement cites, with the anchor of its source row. `docs/bug-classes.md` is generated from it (`scripts/plan-coherence.sh --write-md`).
- `scripts/plan-coherence.sh` checks the table, the decisions and the plan files (the roadmap and the v0.4.1 to v0.7.0 drafts). It fails in these cases:
  - a class has no catcher in or before v0.4.1 and no ruled exception;
  - an item that needs a class lands before the class's first catcher, or before an item it must follow;
  - an item has two homes (a duplicate id or name, or a plan sentence that places it in another release without a pointer marker);
  - a placement or an exception cites a superseded decision;
  - a superseded Go-era phrase (the C89 host port, the after-Go-retirement gate hold) appears with no marker;
  - the Rev 9 spine rows are out of order;
  - the generated Markdown is stale.

  `--self-test` seeds each defect type into a fixture repository and checks that each one is caught (25 cases, including the risk-owner check added with P11 and two marker cases added after review).
- Applied under existing rulings while building the table:
  - Go until Ambrosia markers on six unmarked lines: roadmap 12 and 199; v0.5.1 70 and 73; v0.7.0 58;
  - the `L5-weak-mm` closure row now points to v0.6.x and to its v0.4.1 catcher, the litmus lane.

## Where the check stands

Before the rulings, `plan-coherence.sh` failed with 20 findings:
- 14 classes had no catcher in or before v0.4.1;
- 4 wave-2 lanes were still placed by the superseded Rev 8.3 Q8;
- 1 AVR sentence had no pointer;
- 1 class was caught only by a candidate.

After Andrew's rulings (`docs/research/cp8.21g-plan-coherence_decisions.md`) were applied to the plan files, it passes: 82 classes, 124 items, 49 decisions and 4 risks. Every class is caught by v0.4.1 except three ruled exceptions: Harvard memory, Cell-style local store, and unratified RISC-V CHERI, which reopens on ratification. The self-test seeds 25 defect cases and catches each one.

## The Kampe probe

Evidence (private): `~/Work/.research/plan-coherence/01-kampe-probe-2026-12-17.md`.

**Cerberus** (executable C semantics; image 3.18 GB, of which 794 MB is not shared):

- On planted programs it catches out-of-bounds access, provenance laundered through integers, oversized shifts, signed overflow, uninitialised reads, unsequenced modification, and cross-object pointer comparison (with `--iso`). Its exhaustive mode runs both evaluation orders.
- It misses reliance on two's complement, an all-zero NULL, byte-copied pointers, plain-char sign and byte order. It has one machine shape (x86_64, 8-bit bytes, two's complement) and no knob for byte width, integer representation or NULL.
- Its struct-padding memcmp model crashed.
- On real slice tests:
  - t_diff passes in 0.65 s (2.9 s with `--iso`);
  - t_u64 passes in 2.3 s (16 s with `--iso`);
  - t_fixed passes in 10.5 s (57 s with `--iso`);
  - t_prng hits a Cerberus internal error;
  - t_sort and t_opt were not run (the probe left out their t_u64 dependency);
  - exhaustive mode does not finish t_diff in 10 minutes.

**CBMC configuration sweep:**

- Setup: 3 slices × 10 profiles, covering 16-, 32- and 64-bit widths, LLP64, big-endian at 32 and 64 bits, unsigned char, and a hostile 16-bit big-endian unsigned-char profile.
- Speed: every profile that ran was within noise of the base proof (t_u64 58–64 s; t_prng and t_diff a few seconds).
- No finding in the slices. Two probe-setup limits:
  - the injected CBMC model header assumes a 32-bit `unsigned int`, so 16-bit-int profiles need a model header per profile;
  - the native t_u64 backend exists only on LP64 lanes.
- CBMC's knobs are the axes our real lanes already execute (dos16, i386, the Windows LLP64 lanes, both SPARC lanes, the DOS unsigned char).

**Conclusion.** Neither tool covers Kampe's own knobs:

- ones' complement and sign-magnitude;
- padding bits;
- non-zero NULL;
- `CHAR_BIT` 9, 16 and 24;
- word-addressed `char` pointers;
- middle-endian byte order.

Under Andrew's conditional ruling (contortion scope, 2026-12-16), the compiled transform is built in v0.4.1. Profiles with no exact-width 32-bit type need the B1 minimum-width types first: today's lane headers assert exact sizes.

## Decision rows

Costs are at agent speed (checkpoints, not calendar time). "Image" is against the 4.5 GB cap: 3.68 GB is used today, so about 820 MB is left before the accepted CHERI toolchains. "Verify" is time added to a full-tier run. A "[estimate]" is not measured.

### P1. Kampe's shape

Classes: INT-ONES, INT-PAD, INT-NOEXACT, BYTE-ODD, PTR-NULLREP (executed), PTR-WORDADDR, END-MIDDLE.

| Option | What | Cost | Pushes back |
| :- | :- | :- | :- |
| **A (recommended)** | Compiled transform as a libclang rewriter beside `tartarus-lint` (C++). It rewrites Tier 0 so that integers go through representation helpers, `char` lives in a wider cell, pointers become (base, offset, provenance) records with a non-zero NULL, and evaluation order is seeded. A small C89 helper library per profile, and a Go runner on the table-driven lane runner. | 4–6 checkpoints [estimate]; image 0 (libclang is already there); verify: one build and test per slice per profile, a few to tens of times native [estimate]. Debt: one more libclang tool, rewritten over the owned front end with the lint checks (Rev 8.3 Q7), plus a small Go runner. | the v0.4.1 milestone that holds it |
| B | The same transform in Go with its own Tier 0 parser | 7–10 checkpoints [estimate]; image 0; Go debt: a parser to retire at Ascension | more than A |
| C (unconventional) | The transform as a Tier 0 C89 slice (`t_kampe`, on `t_cscan`'s lexer), verified by Tartarus itself. No host debt; it is the seed of Ambrosia's odd-width C89 backend. | 12–18 checkpoints [estimate]; image 0; its own L0–L5 proofs | most of v0.4.1's slack |
| D | A Cerberus lane as well as A (exhaustive evaluation order, ISO pointer rules) | +794 MB of image (over the cap together with CHERI); exhaustive mode does not finish one slice test in 10 minutes | the image cap |

Rulings it touches: the contortion scope's Kampe bullet; Rev 8.3 Q7 (libclang tools); Go until Ambrosia (the runner ports at Ascension); R3 (Kampe implements the semantics document, so the document comes first).

### P2. Kampe's profiles

Profiles are chosen by pairwise covering. The traits are:

- `CHAR_BIT` 8, 9, 16, 24 or 32;
- integer representation: two's complement, ones' complement or sign-magnitude;
- padding bits;
- NULL representation;
- byte order: little, big or middle;
- plain-char sign;
- integer width: smallest legal, as wide as `char`, or wide;
- word-addressed `char` pointers;
- evaluation order: left to right, right to left, or seeded.

| Option | Profiles | What it adds | Cost |
| :- | :- | :- | :- |
| **A (recommended)** | 19, four of them `CHAR_BIT` 24 | 24 is the only shape where a byte that is not a power of two meets a `char` as wide as `int` (no 32-bit type at all, `long` 48 bits); 9 covers the first trait alone and the C3x the second alone | about +27% of Kampe's run time over B |
| B | 15, without 24 | every pair except those with 24 | — |

Zero capability loss either way. A slice that fails a profile is a bug to fix, or a class for Andrew to rule on; the profile is never removed.

### P3. The wave-2 lanes Rev 8.3 Q8 moved

The contortion scope superseded Q8's speed reason, so each of these lanes needs a new placement:

| Lane | Only catcher of | Recommendation | Cost |
| :- | :- | :- | :- |
| `L3-avr` (executed) | FLT-DBL32: `double` is 32 bits under avr-gcc; nothing else executes the `t_f64` binary32 arm. Also 16-bit pointers on real hardware, and Harvard memory. | **Return to v0.4.1** | 2–3 checkpoints; image about 100–150 MB (avr-gcc, avr-libc, the QEMU AVR target) [estimate]; one table-driven lane runner (Go) |
| C2000 spike, `cl2000`, executed C28x | nothing (16-bit bytes: the byte-width lint and the C3x shape now; Kampe `CHAR_BIT` 16 if P1 passes) | stay in wave 2, placed by this ruling | 0 now |
| `g21k` spike, SHARC gen 1 | nothing (32-bit bytes: the C3x) | stay in wave 2 (Rev 9 already kept it there) | 0 now |
| `L2-x86-bare32` | nothing (the bare classes run on LEON3, dos32 and the kernel lanes) | stay in wave 2, placed by this ruling | 0 now |

Alternatives: all five lanes return to v0.4.1 (+8–12 checkpoints; the cl2000 lane stays opt-in on the user's toolchain), or none return (FLT-DBL32 then needs a Kampe float-format profile, which costs more than the AVR lane, or an exception).

### P4. macOS

OS-MACOS covers:

- Mach-O symbol names;
- no raw system calls (libSystem only);
- a case-insensitive file system;
- signed `char` on Apple arm64;
- Apple's variadic convention (Tier 0 has no varargs, so this one is moot).

| Option | Cost | Notes |
| :- | :- | :- |
| **A (recommended): a GitHub macOS runner job** | image 0; one workflow job plus a small Go runner piece; free minutes on a public repository | Runs only in remote CI, so macOS verdicts arrive per milestone, not per checkpoint. The workflow push is Andrew's. |
| B: an owned Mac | hardware; local runs every checkpoint | the fastest feedback |
| C: osxcross, compile only | image about 300 MB [estimate] | executes nothing; "real lanes over proxies" (2026-12-15) argues against it |
| D: exception | 0 | the class stays uncaught until Ambrosia |

### P5. ppc64 big-endian, ARMv5, and POWER ordering

| Class | Cheapest catcher | Cost |
| :- | :- | :- |
| FLT-LDBL-DD (IBM double-double `long double`) | **A Tier 0 rule: no `long double`.** No Tier 0 code uses it today (one comment in `t_os.h`), so nothing breaks. | a fraction of a checkpoint |
| PTR-FUNCDESC (function descriptors) | CP 8.23 (no function-pointer conversions, so a descriptor is never observed): already planned | 0 |
| ALIGN-SILENT (ARMv5 loads that return wrong data) | The LEON3 and SPARC lanes trap on the same access, and UBSan checks alignment on every executed path. QEMU's fidelity for the pre-ARMv6 rotate is unverified. | 0 |
| ORD-NMCA (POWER, not multi-copy atomic) | the herdtools7 litmus lane (already in scope) | 0 more |

Recommended: the rule, and no ppc64 or ARMv5 lane in v0.4.1. Alternative: a ppc64 BE user-mode lane (about 150–250 MB of image, 2–3 checkpoints [estimate]). It executes double-double and descriptors, and resolves wave 3's "ppc64 BE or MIPS64" slot early.

### P6. Classes for Andrew to rule on

| Class | Standing ruling | Cheapest catcher | Recommendation |
| :- | :- | :- | :- |
| CS-EBCDIC | B10: Tier 0 assumes ASCII | a Kampe character-set profile (+1 profile; the transform must remap literals) | keep B10 as an exception |
| LIM-EXT6 (external names unique in 6 case-blind characters) | B13: a recorded gap (227 of 255 names collide) | a rename of every slice's API | keep B13 as an exception |
| MEM-HARVARD | MCU ruling (b): constants stay in RAM | executed AVR with constants in RAM (P3) | exception, under ruling (b) |
| MEM-LOCALSTORE (Cell SPU) | none | no lane can run it in v0.4.1 | exception (Ambrosia era) |
| PTR-CAP-RVY (unratified RISC-V CHERI) | CHERI ruling: frozen specifications only | none until ratified | exception |
| TC-LINEAGE | B11: no small-compiler lane | a TinyCC diff-exec lane (a few MB of image, under 1 checkpoint [estimate]); Open Watcom is already a third lineage | **reopen B11: add the TinyCC lane** |
| ABI-NARROWARG (two compilers disagree on who extends a narrow argument) | none | mixed-compiler link diff-exec (slices from one compiler, tests from the other): no image, about 1 checkpoint [estimate] | **add the gate** |

### P7. A check silently skips a whole layer

Catchers today:

- the frozen gate selection test;
- the E2E gate counts;
- the objconst "gate missing from the report" test;
- `tartarus audit`'s missing-evidence check.

All are test-time or on demand. No per-run catcher exists before the pilot: a normal run that drops a layer is not flagged during that run.

The planned tightening is mode-aware audit sampling: the audit samples only the layers the run's mode executes, and the L-049 skip is removed. Recommended: land it in v0.4.1's first milestone, before the pilot, about 1 checkpoint [estimate]. Alternatives: a v0.4.0 card now, or v0.5.0.

### P8. Timing

The three items:

- layout spread: rounds across fresh processes, with a warm-up round;
- the short-routine verdict: instruction counts plus a static pipeline model;
- a quiet mode: a timing step waits for host-bounded work to finish and blocks new work.

**Recommended:**

- a v0.4.0 card right after 8.21c, with layout spread and quiet mode (2 checkpoints [estimate]). Acceptance: re-run the CP 8.21f experiment with `-timeout 60m`, which updates `docs/research/near-asm-experiment.md`. That card decides how held cells are judged (ledger L-050).
- the pipeline model in v0.4.1 m4 (proof and bench cost), as the seed of Ambrosia's machine model (3–4 checkpoints [estimate]).

Alternative: all three in v0.4.1 m4. Until then, a busy host can fail a timing step as inconclusive and reopen a card (CP 8.21j's known limit).

### P9. Tier -1's trust role (Rev 9 row)

Does a full-source bootstrap rung precede the Stage 3 seed lock? That rung would start from a tiny audited seed, then a minimal assembler and a C subset compiler, up to the owned C89 compiler, on one ISA.

- A: yes, on one ISA. The lock is permanent, and diverse double-compiling then rests on a seed a person can read.
- B: no. Diverse double-compiling with diverse compilers (Go until Ambrosia Q5) and Omphalos are enough.
- C: decide it in the Tier -1 grill-me.

Cost of A: a Stage 2 release's worth of work [estimate]. It pushes the lock back by that much.

### P10. Review proposals

From the century-path review, private note 22:

- **S5, one rule for the unverified path.** (a) Nothing unvalidated ships. (b) Validated-but-unproven code is counted per component and only grows through the signed ledger. (c) Every gap row has an owner, a release-keyed date and a containment claim, and stale rows fail. (d) Contract changes are refinement-only from the v0.5.1 freeze. (e) Escape hatches carry a ratio cap that Andrew sets.
  - Recommended: adopt it, with (c) in v0.4.1 and (d) at the v0.5.1 freeze.
- **S7, the Kampe-tax test.** Compile Kampe-hard and current forms of a few slices on a GCC lane and a Watcom lane, and diff the instructions with L4-asm-check.
  - Recommended: make it the first step of the Kampe card in v0.4.1, because it decides how wide the reference/target split is.
- **R1, what the owned compiler is for.**
  - Recommended: provenance and correctness on every lane, and the speed promise where foreign compilers are liabilities (DSP and vendor toolchains). GCC and Clang stay as binary-validated fast paths, and as diff oracles.
- **R2, caller preconditions.**
  - Recommended: a target may exploit a fact only for internal callers proven at the call site. Exported APIs behave the same on every input, invalid ones included.
- **D3, the `long long` multiply on i386.**
  - Recommended: one measurement row in the P8 timing card. No dialect change.

### P11. Proof latency toward Zeus

Proposed homes for the per-function figures (cache hit, one-function re-proof, cold; p50 and p95, on Tier 0 slices), set beside Zeus's budget of 100 ms / 500 ms / 2 s:

- v0.5.0 Z6's speed exit;
- the v0.5.1 loop-latency item;
- a scoreboard row in every release.

Owners of the four latency cliffs before Omphalos:

| Cliff | Owner |
| :- | :- |
| a module-wide alias summary inside a function key | the v0.5.0 per-function verdict cache, keyed by abstract, body and callee-abstract digests (v0.5.0 draft) |
| contract digests over a non-canonical form | Themis Z2 (checked preconditions in a canonical form) |
| solver-encoding instability | the v0.5.0 proof certificates: the checker judges the certificate, not the solver run |
| global settings inside a per-function key (`internal/gates/proofcache.go`: `ImageID`, `FormalTimeout`) | the same v0.5.0 cache: settings move to a per-run key, so a new image does not invalidate every proof |

Recommended: adopt these homes and owners as written.

## Follow-up for Andrew's questions (2026-12-17)

### Kampe and Themis

- **Themis and the owned front end are Tier 0 C89** (Go until Ambrosia Q1). A transform written as a Tier 0 slice therefore runs on the same front end Themis needs in v0.5.0 (its milestone 2, "front end stage 1"). Building that front end in v0.4.1 for Kampe pulls work forward; it does not add work. The libclang rewriter (A) and the Go transform (B) would both be thrown away at the seed path.
- **The most thorough design has three layers, each checking the others:**
  1. **Static rules (v0.4.1).** These flag source that relies on a representation:
     - reading an object's bytes outside a plain copy;
     - bitwise operations on values that may be negative and signed;
     - zero-filling aggregates that hold pointers or floats (already planned);
     - byte-width constants (already planned).
  2. **Kampe, the dynamic layer (v0.4.1).** It runs every test on hostile machines, so a bug shows as a wrong result.
  3. **Themis with a symbolic target model (v0.5.0).** Byte width, integer widths and representation are parameters of the abstract carrier, not fixed values. Range and overflow proofs (Z1 and Z2) are proved at the C89 minimum widths for every `CHAR_BIT` of 8 or more. Evaluation-order independence reuses CP 8.32's analysis.
- **Themis's Kampe mode and Kampe test each other.** Themis proves "every input on every machine shape"; Kampe shows "these inputs on these machines". A disagreement is a finding in one of them. CBMC cannot take this role, because its bit-vector model fixes two's complement and the byte width per architecture.
- **Costs:**
  - the Tier 0 transform: about 4–6 checkpoints for the rewriter, its C89 helpers and the runner, plus front end stage 1 moved from v0.5.0 m2 to v0.4.1 (a move, not an addition);
  - Themis's symbolic target model: a v0.5.0 requirement placed on the carrier from day one (small now, expensive to retrofit);
  - the static rules: about 1 checkpoint.

### Byte widths

- **What C89 allows.** `CHAR_BIT` is at least 8 and may be any larger value. `char` is the unit `sizeof` counts in. `int` has at least 16 value bits and `long` at least 32. Types other than `unsigned char` may have padding bits.
- **Real lanes.**
  - 8 bits: every lane today;
  - 16 bits: C2000 and C28x, in v0.4.1 now (P3);
  - 32 bits: C3x and SHARC gen 1, both v0.4.1.

  24 and 9 stay out for the C89 backend's real lanes only (2026-12-10); Ambrosia keeps any width.
- **Kampe.** The byte width is a free number. Five values cover the distinct shapes:

| `CHAR_BIT` | Shape | Catches | Real precedent |
| :- | :- | :- | :- |
| 8 | the usual byte, with hostile traits | ones' complement, padding, non-zero NULL, middle-endian on a familiar width | none with all of these |
| 9 | not a power of two, narrower than `int` | "a byte is 8 bits": shifts by 8, `0xFF` as a byte mask, sizes as bits / 8, two hex digits per byte | 36-bit machines |
| 16 | `char` as wide as `int` (`sizeof(int)` is 1) | no 8-bit type; a character value can equal `EOF` | C2000 (lane) |
| 24 | not a power of two, and as wide as `int` | no 32-bit type at all, `long` 48 bits: every "uint32" assumption | 24-bit audio DSPs |
| 32 | `char`, `int` and often `long` all one size | no 8- or 16-bit type | C3x, SHARC (lanes) |

  Other values fall into these shapes: 12 behaves like 9, and 64 like 32. 36 (36-bit machines, Ambrosia's any-width backend) is the one candidate for a sixth value.
- **Profiles.** A profile is one complete machine: one `CHAR_BIT` value plus one choice for every other trait. Every slice's tests run on every profile. Profile counts by coverage:

| Byte widths | Every pair of traits | Every triple of traits |
| :- | :- | :- |
| 8, 9, 16, 32 | 15–16 | 50 |
| 8, 9, 16, 24, 32 | 19 (each width in 3–4 of them) | 61 |
| 8, 9, 16, 24, 32, 36 | 21 | 72 |

  Three integer representations, three byte orders and three evaluation orders must each meet every width, so each width needs at least three profiles.
- **Creative option.** Run the pairwise set on every full-tier run. Each run also adds a few seeded random profiles, and any profile that ever fails is kept as a fixed profile. Coverage of triples grows across runs while the cost per run stays flat.

### macOS without GitHub

- **Darling** is the Wine-like layer: it runs macOS command-line programs on Linux. Its own pages call it early stage. It has a kernel component, and ARM64 support is still in progress. It is a proxy (macOS's system library rebuilt from Apple's open-source parts), and building Mach-O binaries for it normally needs Apple's SDK, whose terms limit it to Apple-branded computers [verify]. It is a research item, not a lane.
- **macOS in a VM on Linux** (QEMU or KVM) breaks Apple's licence: macOS runs only on Apple-branded hardware, with up to two extra VMs per Mac. That is not by the books, so it is out.
- **Forge-agnostic routes** (G1):
  - **An owned Mac** (an Apple-silicon Mac mini) as a lane host. Our own Go runner drives it over SSH on the tailnet, so no CI service is involved. The licence allows two macOS VMs on it, for example the newest macOS and an older one. Rosetta 2 also runs x86_64 Mach-O builds. Cost: one purchase. Verdicts arrive per checkpoint.
  - **Rented Apple hardware** reached by the same runner, as the fallback: a monthly fee and the same code.
  - **Linux-side catchers, now and with no Mac:**
    - a case-insensitive directory (Linux casefold) for every file test, a variant of the hostile OS seam;
    - Mach-O objects and leading-underscore symbols checked by building with clang's Mach-O targets and the LLVM Mach-O linker. No SDK is needed for freestanding objects, but nothing executes.
  - The plain-char sign of Apple's arm64 is already executed: unsigned on the DOS lanes, signed on x86.
- **The part only a real Mac catches** is Tier 0's OS seam on libSystem (no raw system calls).

## Rulings already made, now placed

- **(0) Tier -1 speed role, narrow.** The roadmap's Tier -1 section is rewritten to say so.
- **(1) The catalogue, generators and lane primitives** are in `docs/v0.4.1/draft.md`, Rev 9 section.
- **(2) Proof certificates** are in the v0.5.0 draft (Q20b).
- **(3) The semantics document** comes before the Kampe lane: `docs/bug-classes.json` puts the Kampe lane "after" it, and the check enforces the order.
- **(4) Outside users.** The roadmap gets the line "0.x releases are for early adopters; the Tier 0 promise starts at the Stage 3 seed lock and the Stage 4 reverse port".
- **Go until Ambrosia.** No item may depend on a C89 host port, the v0.6.0 Go deletion or the after-retirement hold. The check enforces this through its stale-phrase list.
