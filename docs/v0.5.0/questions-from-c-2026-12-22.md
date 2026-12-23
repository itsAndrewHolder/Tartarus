# Who writes the questions? (2026-12-22)

Input for the grill-me, nothing decided. It follows [what Horkos must do to be fast](speed-2026-12-22.md), which
ended with: the list of questions must come from the C text, by machine. This page is the first try.

A proof engine only answers what it is asked. For the seven loops of the speed note the questions were written by hand,
and a review found some missing. The incomplete lists were all reported as "proved".

**The answer in one line:** a machine can list every question about a function from its C text. It cannot know
what the function is *for*; that has to be written once, on the prototype.

## Measured on one function

`t_page_pick_victim` (`core/t_page/t_page.c`), a scan of a table of any length, with a prototype in Python:

- **120 questions** came out of the C text, all proved, in about one second: 11 reads inside the table, 13 sums that do not
  wrap, 4 at the loop's start, 52 after a turn, 13 for the loop's end, 1 assertion, 1 output pointer, 25 about the result.
- **13 short formulas were still written by hand:** 4 definitions, 4 facts that stay true around the loop, 5 about the result.
- **82 small faults were planted in the C,** 72 of which change something a caller can see:

| Who looks | Found, of 72 |
| :- | -: |
| questions from the C text alone | 21 |
| the same with the 13 formulas | 72 |
| the tests written by hand | 68 |

- **A generator that forgets a kind of question is as blind as a person.** One kind was left out at a time, beside a wrong C
  file that this kind is there to catch. In 2 of 5 cases the wrong file was "proved".

**What this does not show.** One function, without writes through pointers that may overlap, calls with contracts or
threads. The facts around the loop were given, not found.

## What follows (proposals)

1. **Never take an expected value from the function under test.** Such a test agrees with the fault, and refuses the repair.
2. **A second, separate reader of the C counts what the list must hold.** A construct without its question is
   `not_checked`, never `proved`.
3. **The promise is approved apart from the code.** Whoever writes the body does not also bend its contract.
4. **Planted faults measure a promise:** each must be refused by a promise, and the report names which one.
5. **Order:** first the questions, then the solver. CP 9.13l and 9.13m of v0.4.0 already generate a call for every
   public function and count what the proofs reach. For v0.4.1: a counterexample of today's prover becomes a test
   that runs. For v0.5.0: the generator in C89 with its second reader, before Z1.
6. **Hand-written tests stay** beside it until a blind trial shows that nothing is lost.

An estimate for the size of the prize: by a reading of 12 cores (9,847 lines of tests and proofs), about a third
follows from the C text alone, about three quarters with contracts on the prototypes, and 17% is intent that stays
written: models and deliberately hard inputs.
