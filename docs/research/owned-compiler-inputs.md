# Inputs for the owned C89 compiler

Collected on 2026-12-22 for the planning of our own C89 compiler (`docs/path.md`, "owned-compiler",
which starts at the C mastery gate). **Nothing here is decided.** Sizes and quotes come from the
projects' own pages; our own guesses say so.

## Proposed first rule: it never exploits undefined behaviour

It deletes or moves code only because of a fact that is proved or that the source states, never because "a right program
would not do that". Mature compilers turn `x + 1 > x` into the constant 1 and remove a null check that stands behind a read
(both tried with GCC at `-O2`, 2026-12-27). This is where C stopped being an assembler, and our own compiler is the place to
win it back. It follows from ruling R7 of `path-to-ambrosia_decisions.md` (nothing hidden, and it reads downwards), which is
about Ambrosia. For this compiler it is a proposal for its own grill-me.

What it costs: some speed where today's compilers use that licence. How much is measured with the first compiler, by
building the cores with and without such rewrites (GCC and Clang: `-fwrapv`, `-fno-strict-aliasing`,
`-fno-delete-null-pointer-checks`).

## What it needs and no release has yet

| Need | Today |
| :- | :- |
| A preprocessor | A candidate without a release (`docs/roadmap.md`). Tier 0 needs only `#include` and one guard |
| The meaning of all of C89, and each machine's calling convention | `doc:semantics` (v0.4.1) covers Tier 0's integers, pointers and objects |
| A fixed typed form between the parser and the code generator | An open proposal in `docs/v0.6.0/draft.md` |
| An object writer and a linker | Only the simulator lanes of v0.4.1 bring an assembler, for one machine |
| The arithmetic helpers a compiler calls | CP 12.4 gives the memory functions only |
| A corpus of programs, right ones and wrong ones | The cores and their tests; no wrong programs, no struct passing |

Proposal: name the release of each before the v0.6.0 grill-me, so that none is found missing at the
gate.

## What others needed

- Published small C compilers that build themselves have about 7,000 to 20,000 lines. The smallest
  do no optimisation and serve one machine. (Lines estimated from the size of the sources.)
- A public suite of 220 small programs exists for C89 to C11. It checks results only: no refused
  programs, no linking, no calls between compilers. One other public suite has programs that must
  be refused.
- Random programs without undefined behaviour found more than 325 unknown bugs in mature compilers
  in three years, and every compiler tested produced wrong code silently at least once.
- Building the compiler with a second, unrelated compiler and comparing the results bit by bit
  shows that the binary matches its source. It does not show that the source is right, and it
  needs a compiler that gives the same output twice: no dates, no paths, no random order.

## What our cores really use

Counted on 2026-12-22 in Clang's syntax trees of the 32 cores for the 64-bit GCC lane: 996
functions, tests and harnesses left out.

- **797 functions have no loop, 173 have one, 26 have more.** Ten loops are nested. 187 functions
  call nothing.
- **Nothing to build:** `goto`, bit-fields, comma expressions, variable arguments, a type wider
  than the machine's `long`. One `do`, five `switch`, two `continue`.
- **Rare but there:** calls through a pointer (4: `t_os`, `t_page`, `t_threads`), `volatile`
  (`t_os` only), `double` (`t_f64`, `t_rtmath`), division and remainder (47 places).
- **Everywhere, so needed at once:** structs passed (68), returned (143) and assigned whole (58).
  A first compiler without them builds only `t_rtmath`-like slices.
- At most six parameters, so on riscv64 every argument travels in a register unless it is a struct
  larger than two of them.

## How every compiled function could be checked

Five ways were compared (cost in thousands of lines of C, guesses to a factor of two):

| Way | What it shows | Cost |
| :- | :- | :- |
| A general proof of equality for each function | any optimisation, where the proof ends | 15 to 35 |
| Many tiny passes, each with a checked witness | each step, through forms that must be right | 12 to 30 |
| Running both on many inputs | only what was run: a million random tests miss one bad 32-bit value with 99.98% probability | 2 to 6 |
| A direct compiler and reading its code back into C | that the shape is right; both sides can agree on a wrong instruction | 5 to 12 |
| **A direct compiler and a checker that walks source and machine code together** | each construct is one of a few allowed patterns, whose meaning was proved once | 5 to 10 |

Recommendation: the last one, with the third beside it as an independent test. Loops are the
reason: the checker compares the guard, the body and the way back, so the number of rounds does not
matter, and 797 of 996 functions have none. It trusts the reader of the source, the patterns'
meanings and the checker, and neither the compiler, the assembler nor the linker if it reads the
final file. Any optimisation later brings its own witness.

First experiment, which can end the idea in one checkpoint: `cscan_skip_ws` with its callee
(`core/t_cscan/t_cscan_lex.c`). The checker must accept it for every length and refuse four
planted faults: a load before the bounds check, a wrong jump back, a call to another function, an
overwritten register.

Owner decisions: which events count as behaviour (a trap, never ending), whether the source reader
is trusted, whether the patterns are proved by a machine from the start, and whether one unchecked
function stops a release or only the claim.

## A first compiler small enough to be wrong early (proposal)

One machine, riscv64 with integers only; one core, `t_rtmath`, then `t_arena`; no optimisation.
The 64-bit lane of CP 12.20 runs it.

1. Exit codes of small integer programs, compared with GCC and Clang.
2. **Objects linked with tests that GCC and Clang built.** A compiler that only calls itself hides
   every mistake in the calling convention. The usual ones, from the convention's own text: a
   32-bit value is sign-extended to 64 bits, an unsigned one too; the stack is aligned to 16 bytes
   at every call; the first stack argument is at offset 0; a struct of up to two registers travels
   in registers, a larger one by address; `s0` to `s11` survive.
3. Pointers, arrays, structs by value and as results.
4. Programs that must be refused.
5. The cores' own tests and traces on that lane, equal to the other compilers' traces.
6. Random programs with a time limit, then itself, then the bit-by-bit comparison.
