# Near-assembly speed experiment (CP 8.21f, re-measured at CP 8.21k)

Three routines, written four ways plus controls, measured on two lanes, to decide what form **Tier -1** (assembly) should take for speed. Date: 2026-12-16 (Alaska time; `results.json` records the UTC date, 2026-12-17). Host: one Zen 4 laptop part. **Timing verdicts are Zen 4 verdicts.**

**Status: re-measured at CP 8.21k on the fixed harness (2026-12-17).** Every implementation's round now runs in a process of its own after a discarded warm-up round, each case's rounds are spread over at least three sandbox runs, and the timing step runs alone on a quiet host. The final run held 260 of 644 cells, mostly routines under 50 cycles. Getting there found two regimes the CP 8.21f harness could not see: the *first-runner* effect and *run-wide* regimes. **How held cells are judged from now on (Andrew, 2026-12-17):** they stay reported with no verdict (ledger L-050 unchanged), and the harness times one implementation per process. See [Re-measured at CP 8.21k](#re-measured-at-cp-821k).

**CP 8.21f's status (kept as that card's record): closed with its held cells reported (Andrew's ruling, 2026-12-16).** The experiment was measured twice. Each run left a few of its 642 implementation cells (every implementation of 53 cases on two lanes) above the 5% A/A ceiling after their one retry: 8 with CPU 10 (the bench core's SMT sibling) online, 10 with it offline. Only 2 cells held in both runs. The ceiling is not loosened. A held cell is inconclusive, and no conclusion here rests on one. Andrew ruled that the card closes with them reported (ledger entry L-050). See [Held cells and the two runs](#held-cells-and-the-two-runs).

**Numbers.** The CP 8.21k section cites the CP 8.21k run, as it saved itself in `testdata/near-asm/results/`:

- [`tables.md`](../../testdata/near-asm/results/tables.md): the printed tables, with the held cells listed;
- `results.json`: every round's sample, each process's stack offset (`stack_offsets`), the APERF readings and the rounds redone.

Every other section cites CP 8.21f's run with CPU 10 offline (the **cited run**). Its tables are kept as [`tables-cp8.21f.md`](../../testdata/near-asm/results/tables-cp8.21f.md), and its `results.json` stays in the history (`git show 9723497:testdata/near-asm/results/results.json`). The **first run's** tables, saved verbatim from its log, are in [`tables-run1.md`](../../testdata/near-asm/results/tables-run1.md). That run saved no raw samples because of a path bug, since fixed. The layout diagnostic's output is in [`diag-layout-sha.txt`](../../testdata/near-asm/results/diag-layout-sha.txt). Where the two CP 8.21f runs disagree, both values are given.

## Re-measured at CP 8.21k

**The final harness** (CP 8.21k; nothing loosened):

- **One process per implementation and round** (Andrew's ruling, 2026-12-17). `run.sh` calibrates each case's batch sizes once (`driver calls`). Then, for every round, it starts one process per implementation, in an order the round rotates (`driver time <case> <round> <slot> <calls>...`). Each process runs one warm-up round, timed exactly like the measured one and thrown away. It then runs the measured round and, unless it timed the twin, replays every call it made beside the twin.
- **Rounds spread over sandbox runs.** A sandbox run (a fresh container and build) takes at most 7 rounds of a case, so each case's 21 rounds come from at least three runs. The 1 MiB copy takes 2 rounds a run: each of its rounds replays about 2 GiB beside the twin's byte loop (12-28 s a round, measured in the image), and docker gives a run 180 s. The first run's batch sizes are passed to the later runs, so a case keeps one calibration.
- **Layouts are recorded and checked.** Each process prints its stack offset within the page (`stack_offsets`, per case and implementation). The test requires one offset per round and at least 4 distinct offsets among 21. The final run saw 17-21 distinct offsets per implementation.
- **Same patience for a busy sibling.** A try now times one implementation, about 1/6 of the old try. After a busy try, the driver waits as long as the other implementations' batches would have taken, so the unchanged 200 tries still cover as much time as before. One run failed before this, when the sibling stayed busy for about 4 s.
- **The APERF check re-reads a high reading, at most three reads.** APERF counts the core's cycles while an interrupt or another task runs on it, so a working clock can read too high once but never too low. One run failed on a single reading of 8,742,797 cycles (bound 2,500,000), in about 6,900 processes. A low reading still fails at once, and the bounds are unchanged.
- **Quiet mode.** The run went through `scripts/run-alone.sh`, which now also waits until no registered host work (`scripts/host-bounded.sh`) is running and holds new work back until it ends.
- **One measurement row** (century-path review D3): `ll`, `addmul8` with one C99 `unsigned long long` product per limb (`ll.c`). It is a data point only; no dialect changes.

**Three runs, one finding each.** All used `TARTARUS_IMAGE=tartarus:dev` (built 2026-12-17), CPU 10 online and AC power. Diff-exec cases: 70,799 per lane (66,799 plus 4,000 for `ll`), all equal, and every timed input stream was replayed beside the twin.

| Run | Harness | Held | What it found | Tables |
| :- | :- | -: | :- | :- |
| shared | one process per round, all implementations in it | 358 | the first-runner effect | [`tables-cp8.21k-shared.md`](../../testdata/near-asm/results/tables-cp8.21k-shared.md) |
| one run | one process per implementation and round, each case in one sandbox run | 231 | a run-wide regime (i386 SHA extension) | [`tables-cp8.21k-onerun.md`](../../testdata/near-asm/results/tables-cp8.21k-onerun.md) |
| **final** | the same, rounds over at least three sandbox runs | 260 | (the run cited below) | [`tables.md`](../../testdata/near-asm/results/tables.md) |

**The first-runner effect** (found by the shared run; the mechanism is not measured).

- In a fresh process, the implementation that runs first in the rotation reads about 3 cycles a call faster than in the other processes, for the whole process. The samples show it as a period: on x86_64 `copy0`, the twin read 6.0 cycles in rounds 0, 6, 12 and 18 (where it ran first) and 9.0 in the rest, o3 6.0 in rounds 1, 7, 13 and 19, and so on.
- It explained most of that run's x86_64 held cells: without each implementation's first-runner processes, 56 of the 212 would still have been held. On i386 it explained part (105 of 146).
- **It biased the CP 8.21f run.** There all rounds shared one process, and the twin, calibrated first, kept the edge in every round. So CP 8.21f's short-routine ratios against the twin are skewed by a few cycles, on routines of 6-30 cycles.
- **One implementation per process removes it:** each implementation is always its process's first and only runner. In the final run, x86_64 `copy0` reads 6.0 cycles for twin, o3 and v3 alike (the median of 21 processes each).

**Run-wide regimes** (found by the one-run run; the mechanism is not measured).

- In that run, the i386 SHA-extension kernel read 192.5 cycles in all 21 of its processes. In eight later sandbox runs of the same source, it read 146-147.
- One probe run read generated SHA at 988 cycles in every process, against about 690 in every other run.
- Every build put the functions at the same addresses (the driver is not position-independent, and the build is deterministic), so the code's addresses are not the cause.
- Such a regime holds for every process of one sandbox run, so per-process spreading cannot see it. Spreading each case over at least three runs turns it into A/A spread: a held cell, not a verdict.

**What stands** (medians; spread = the cell's A/A spread over its 21 processes):

| Lane | Cell | CP 8.21f cited run | CP 8.21k one run | CP 8.21k final (spread) | Held |
| :- | :- | -: | -: | -: | :- |
| x86_64 | sha ni | 146.2 | 145.5 | 145.5 (0.18%) | no |
| x86_64 | sha twin | 727.9 | 727.9 | 727.4 (1.53%) | no |
| x86_64 | sha asm | 596.5 | 595.8 | 595.8 (0.73%) | no |
| x86_64 | sha gen | 763.0 | 610.2 | 610.9 (1.11%) | no |
| i386 | sha ni | 146.7 | 192.5 | 146.7 (1.02%) | no |
| i386 | sha twin | 834.8 | 832.2 | 832.9 (0.54%) | no |
| i386 | sha asm | 798.2 | 798.7 | 797.7 (1.99%) | no |
| i386 | sha gen | 694.2 | 690.6 | 690.4 (0.81%) | no |
| i386 | addmul8 twin | 141.9 | 127.7 | 127.7 (20.84%) | yes |
| i386 | addmul8 asm | 22.2 | 22.2 | 22.2 (2.60%) | no |
| i386 | addmul8 ll | | 33.0 | 33.0 (0.28%) | no |
| i386 | addmul8 gen | 150.8 | 139.7 | 139.5 (2.94%) | no |
| x86_64 | addmul8 asm | 9.0 | 8.8 | 8.8 (9.17%) | yes |
| x86_64 | addmul8 gen | 13.8 | 13.3 | 13.3 (3.75%) | no |
| x86_64 | addmul8 ll | | 21.4 | 21.4 (25.11%) | yes |
| x86_64 | add8 asm | 10.0 | 7.0 | 7.0 (0.01%) | no |
| x86_64 | add8 gen | 14.0 | 14.0 | 14.0 (0.01%) | no |

- **SHA-256: every cell is clean, and both layout questions are settled.**
  - The SHA extensions run 5.00× (x86_64) and 5.68× (i386) faster than the twin.
  - On i386, generated C89 beats the hand scalar assembly by 13.5% (690.4 against 797.7).
  - On x86_64, generated SHA ran 610.9 cycles across 21 processes in three sandbox runs, within 2.5% of the hand assembly. CP 8.21f's 763 was one slow process, and the one-run run's i386 `ni` at 192.5 was one slow sandbox run.
- **`mul_wide` and `add_with_carry`: the gaps hold, with verdicts where the cells are clean.**
  - i386 `addmul8`: the hand `mull` chain runs 22.2 cycles (2.60% spread), against 139.5 for generated C89. The twin's cell is held: 127.7 in 20 processes and 152.5 in one.
  - x86_64 `add8`: asm runs 7.0 against generated C89's 14.0, 2.00×, both clean.
  - x86_64 `addmul8`: asm runs 8.8 against generated C89's 13.3, 1.51×, but the asm cell is held (one process at 9.5).
  - The Tier -1 ruling (Andrew, 2026-12-16) is not reopened here.
- **D3: C99 `long long` on i386.** One `unsigned long long` product per limb runs `addmul8` in 33.0 cycles (0.28% spread), 3.87× faster than the twin by medians. That is no verdict, because the twin's cell is held. The hand `mull` chain is 1.49× faster again. On x86_64, `ll` runs 21.4 cycles, as fast as proto there (held: its processes ran 19.5-24.4).
- **What the held cells are now.** Leaving out the 1 MiB copy, 255 cells are held in the final run. 250 of them have spread inside a sandbox run, and only 5 differ just between runs. Mostly that is one process of 21 reading high: x86_64 `copy0` twin 9 cycles in 2 processes and 6.0 in the rest, i386 `copy4096u` proto 391.2 in one and about 296 in the rest. 224 of the 260 are routines under 50 cycles. On this host, wall-clock timing of short routines is decided by single processes, which is the case for the static pipeline model in v0.4.1 milestone 4.

**Every paired-rule timing, and its process model** (Do step 1). `internal/timing/processmodel_test.go` (`TestTimingProcessModels`) lists them, with the reason each cannot keep a layout regime, and fails when a timing check appears that is not in the list:

| Check | Process model |
| :- | :- |
| near-assembly experiment (`judge`) | one process per implementation and round, warm-up discarded, rounds over at least three sandbox runs (this card) |
| L4-bench (`RunBench`, `measureBenchAA`, `compareBench`, `compareBenchSources`) | one sandbox and bench process per sample; the source-form oracle now runs one process per round with an ordered warm-up pair (this card) |
| `TestBenchRepeatStability`, `TestBenchRatioStability` | one bench process per run |
| `TestObjConstZeroCostE2E`, `TestInlineParity`, `TestRestrictParity`, `checkSiteAssertCore` | one bench process per round and side; `TestRestrictParity`'s bench gained an untimed warm-up block (this card) |
| `TestSlowSyntheticCoreFails` | a planted 2× slowdown in both sides of each process: common-mode, no layout can hide it |
| `TestPairedVerdict`, `calibrateBenchTicks` | time no code (fixed samples; the TSC against wall time) |

**Host note.** NVMe queue 8 and the audio controller deliver their interrupts on CPU 11, the bench CPU (about 30,000 NVMe interrupts by this card's end). Moving them needs root; it is in STATE.md's notes for later.

## The answer in brief

- **Most of the gap between the C89 twin and hand assembly is not assembly's to close.**
  - The twin's byte-loop copy is 15-27× slower than vector code at 4 KiB.
  - The cause is GCC's `-O2` vectorisation cost model, not C89's lack of `restrict`.
  - The same source at `-O3` gets 15×, and so does proto-Ambrosia C89 at `-O2`.
- **Two gaps are missing operations, and a lane primitive closes each.**
  - **`mul_wide`:** on i386, C89 has no 32×32→64 product. The C forms of `addmul8` run 142-174 cycles. The hand `mull` chain runs 22.2, 6.4× faster than the twin.
  - **`add_with_carry`:** on x86_64 the best C89 `addmul8` (generated, 13.8 cycles) trails the `adc` chain (9.0 cycles) by 1.53×, and `add8` trails by 1.4× (14.0 vs 10.0).
- **One gap is a missing instruction.**
  - SHA-256 with the SHA extensions runs 146 cycles a block, 5.0-5.7× faster than the twin.
  - The best scalar code runs 597 cycles (x86_64, hand assembly) and 694 (i386, generated).
  - No C89 form, generator or hand-written scalar assembly comes near it.
- **Scalar SHA-256 is generator territory, with a layout caveat.**
  - On i386, generated, fully unrolled C89 beats the best hand scalar assembly by 15% (694 vs 798 cycles, in both runs).
  - On x86_64 it ran within 3.1% of the hand assembly (615.0 vs 596.5) in the first run and within 3.0-4.1% in each of six fresh diagnostic processes.
  - In the cited run it ran 28% slower (763), in a slow regime that lasted that process's whole life. The evidence points to memory layout; the mechanism is not measured. [**CP 8.21k:** 615.5 cycles in all 21 fresh processes, 0.04% spread.]
- **Tier -1's speed role is ruled narrow (Andrew, 2026-12-16).**
  - Tier -1 gets a short, named list: ISA kernels and a few lane primitives, each behind a C89 twin.
  - Everything else is reached from Tier 0 through generators and per-lane build choices.
  - The roadmap's Tier -1 text is rewritten at CP 8.21g; this card's Do-not keeps it unchanged here.
- **The timing rule has a blind spot, which this card found.**
  - All A/A rounds of a case share one process. So a layout regime that lasts the whole process never shows in the spread.
  - Example: x86_64 generated SHA was a 0.95× "fail" with a 0.9% band in one run, and 1.18× faster than the twin in the other.
  - CP 8.21g plans the fix: rounds spread across fresh layouts, plus deterministic verdicts for short routines. [**Spread across fresh processes at CP 8.21k**, which found the first-runner effect: see [Re-measured at CP 8.21k](#re-measured-at-cp-821k).]

## Tier -1: the speed role (ruled)

**Andrew chose option A on 2026-12-16.** The roadmap's Tier -1 text changes at CP 8.21g, not here. Tier -1's **trust role** (whether a full-source bootstrap rung precedes the Stage 3 seed lock) is a separate CP 8.21g row (Rev 9) and is not decided here.

| Option | What it means | What the data says |
| :- | :- | :- |
| **A. Narrow speed role (chosen)** | Tier -1 holds only what C89 cannot express: ISA kernels (the SHA extensions, `rep movsb` for large copies) and lane primitives (`mul_wide`, `add_with_carry`). Each is a small kernel behind a C89 twin, admitted at ≥ 1.00× under the paired rule, and generated and validated rather than hand-maintained where possible. Everything else comes from Tier 0 generators, per-lane flags and the idiom catalogue (CP 8.21g's "bend Tier 0 sooner" row). | The listed kernels are where hand assembly wins big: 5.0-5.7× over the twin (SHA extensions), 6.4× (`mul_wide` on i386), 1.7-1.8× over the best C at 4 KiB (`rep movsb`, used from 2 KiB). Elsewhere the best C89 form is 1.05-1.6× slower than hand assembly (copies up to 320 B), 1.4-1.5× slower (carry chains, which `add_with_carry` closes), or faster (i386 SHA). |
| B. Tier -1 as planned | Per-lane hand-written assembly slices for any routine that reaches ≥ 1.00× against its twin. | Hand assembly does win small copies and carry chains. But each slice is per lane and per ISA, and on i386 the hand scalar SHA lost to generated C89. The cost scales with lanes × routines. |
| C. No speed role until Ambrosia | Twins and generators only; Ambrosia's own code generation reaches ISA kernels later. | Leaves the 5-6× kernel gaps (SHA extensions, `mul_wide` on ILP32 lanes) open until Ambrosia. |

## Results by routine

Per call, core cycles (APERF) unless marked "ticks". Ratios are twin/implementation: above 1 is faster than the twin. In ratios, `*` means slower than the twin beyond the A/A noise (the paired rule's fail), and `?` is the rule's inconclusive. `?` after a value marks a held cell: its A/A spread stayed above 5% after the retry, and no conclusion here rests on it. The paired rule tests for a fail before the ceiling, so a held cell whose gap is wider than even its noise still carries `*` in the full tables (i386 `addmul8` proto, 0.81*). The report treats it as held all the same. The full tables cover all 53 cases per lane: [`tables.md`](../../testdata/near-asm/results/tables.md).

### Copy (`memcpy` contract: no overlap)

| Lane | Case | twin | o3 | v3 | asm | proto | gen | max A/A |
| :- | :- | -: | -: | -: | -: | -: | -: | -: |
| x86_64 | copy8 | 14.0 | 11.0 | 16.1 | 9.0 | 12.0 | 11.0 | 0.0% |
| x86_64 | copy64 | 73.2 | 14.0 | 75.2 | 10.0 | 16.0 | 13.0 | 0.1% |
| x86_64 | copy128 | 137.4 | 18.0 | 139.4 | 14.0 | 20.0 | 18.0 | 0.1% |
| x86_64 | copy320 | 329.8 | 30.1 | 331.7 | 22.4 | 32.0 | 37.0 | 3.4% |
| x86_64 | copy320u | 329.8 | 30.1 | 331.7 | 26.1? | 32.0 | 40.7 | 10.8% |
| x86_64 | copy4096 | 4135.2 | 269.5 | 4137.6 | 152.3 | 271.5 | 456.4 | 1.5% |
| x86_64 | copy4096u | 4135.1 | 304.8 | 4136.7 | 166.4 | 287.4 | 527.2 | 2.3% |
| x86_64 | copy1048576 (ticks) | 716743.5 | 55136.6 | 716681.6 | 54428.6 | 54127.5 | 92692.9 | 3.8% |
| i386 | copy8 | 13.4 | 12.0 | 16.1 | 9.0 | 10.0 | 15.0 | 1.5% |
| i386 | copy64 | 72.3 | 13.5 | 75.2 | 10.1 | 14.0 | 29.0 | 0.5% |
| i386 | copy320 | 329.0 | 30.5 | 331.9 | 24.3 | 30.0 | 101.8 | 3.0% |
| i386 | copy4096 | 4140.6 | 268.5 | 4140.4 | 155.8 | 269.6 | 1112.4 | 1.6% |
| i386 | copy1048576 (ticks) | 724345.9 | 62088.2? | 739855.9 | 54943.5 | 61254.4? | 198928.1 | 13.6% |

- **The twin is a byte loop at `-O2`: about one cycle per byte.** On x86_64, copy4096 takes 4135 cycles and 20,496 instructions per call.
  - The cause is GCC's `-O2` vectorisation cost model, not C89's lack of `restrict`.
  - The same source at `-O3` vectorises: `o3` is 15.3× faster at 4 KiB.
  - `-march=x86-64-v3` at `-O2` does not vectorise. `v3` runs 0.87-1.00× the twin on x86_64 and 0.83-1.04× on i386. Its bands are tight, so the paired rule fails it at 36 of the 41 aligned sizes on x86_64 and 34 on i386.
- **Proto-Ambrosia C89 at `-O2` is in `-O3`'s class.**
  - At every size up to 4 KiB, in both runs, proto's time is 0.75-1.30× o3's. It is slower at 16-32 B on x86_64 and faster at 24 B on i386.
  - The one exception is i386 copy272 in the cited run (+38%), a cell that moved between runs.
  - Proto states disjointness by loading each block whole before storing it. That fact, not a flag, lets `-O2` merge the byte moves.
- **Hand assembly wins small and mid sizes, and wins at 4 KiB.**
  - Held cells left out, it beats the better of o3 and proto by 1.09-1.62× on x86_64 and 1.05-1.37× on i386, at aligned sizes 8-320 B. It does this with overlapping unaligned vector moves (on x86_64, straight-line code up to 64 B and from 129 to 256 B).
  - In the first run the x86_64 range was 0.85-1.56×. Its copy136 assembly ran 21.2 cycles there and 16.3 here, one of the cells that moved between runs.
  - At 4 KiB it wins 1.77× (x86_64) and 1.72× (i386) over o3 through `rep movsb`, which no C form emits.
- **Misaligned copies (`u`: source +1, destination +3)** cost the hand assembly up to 25% (i386 copy320u) and 8-9% at 4 KiB. They cost o3 up to 17% and proto up to 8%. The ranking is unchanged.
- **1 MiB measures memory, not code.**
  - On x86_64 the three vector forms (o3, asm, proto) agree within 1.9% (54,128-55,137 ticks).
  - On i386, o3 and proto are held cells (13.6% and 11.7%). Both ran about 10% faster in the same rounds (10, 14 and 19), which points to the memory system's speed changing, not the code. asm ran 54,944.
  - The twin and gen are still code-bound at this size.
- **The generator's copy shape is lane-fragile.**
  - On x86_64, gen is close to o3 up to 128 B and falls behind above that: at 4 KiB it runs at 0.33× the hand assembly's speed.
  - On i386 the same generated source gets no vector moves: 0 vector instructions in its reachable code, and 4.1× proto's time at 4 KiB. GCC 14.2 merged the 16-byte groups on one lane and not the other.
  - That is the evidence for CP 8.21g's note that the idiom catalogue is a conformance suite checked per lane, not a compiler contract.
- **copy0:** every form is slower than the twin's early return (twin 5-6 cycles, others 8-14), because a size dispatch costs a few cycles.

### Bignum (8 × 32-bit limbs: `add8` add-with-carry, `addmul8` add-multiply)

| Lane | Case | twin | o3 | v3 | asm | proto | gen | wrap | max A/A |
| :- | :- | -: | -: | -: | -: | -: | -: | -: | -: |
| x86_64 | add8 | 21.0 | 15.0 | 22.0 | 10.0 | 16.0 | 14.0 | 23.0 | 0.0% |
| x86_64 | addmul8 | 117.8 | 130.4 | 125.6 | 9.0 | 21.4 | 13.8 | 63.6 | 4.1% |
| i386 | add8 | 25.0 | 21.3 | 25.0 | 14.0 | 23.6 | 29.1 | 30.6 | 0.3% |
| i386 | addmul8 | 141.9 | 153.0? | 151.9 | 22.2 | 174.2? | 150.8? | 80.3 | 8.5% |

`addmul8` is tabulated in cycles on both lanes, like every case within L2. No bignum cell moved between the runs beyond its band.

- **`mul_wide` is the i386 gap.**
  - C89 on an ILP32 lane has no type wider than the 32-bit limb, so every C form builds the 64-bit product from four 16-bit partial products.
  - The twin runs 141.9 cycles, and o3, v3, proto and gen run 150.8-174.2.
  - The hand assembly does one `mull` per limb (8 multiplies, 16 `adc`/`sbb`) in 22.2 cycles, 6.4× faster than the twin.
  - The C forms **lose to the twin** here. v3 loses beyond its band (0.93×, a fail).
  - Proto and gen sit below the twin in both runs (0.81-0.94×). In the cited run they are held cells, as is o3, so this stays an observation about medians, not a verdict.
  - **Closed by:** a `mul_wide` lane primitive (a C89 reference plus a per-lane thunk). No generator can produce an instruction the language cannot express.
- **`add_with_carry` is the x86_64 gap.**
  - On LP64, `unsigned long` holds the 64-bit product, so proto (21.4) and gen (13.8, straight-line) get within 1.5-2.4× of the assembly (9.0).
  - What remains is the carry chain. By the static instruction classes, the assembly has 8 `adc`/`sbb`. The twin, o3, v3, proto and gen have none; the `wrap` control has 2.
  - `add8` shows the same thing: asm 10.0 against gen 14.0.
  - **Closed by:** an `add_with_carry` lane primitive. A generator alone leaves about 1.4-1.5×.
- **The no-wrap rule is measured, and it is not the obstacle.**
  - The `wrap` control keeps the twin's code but computes each carry in the wrapping form `s = a + b; c = (s < a)`, which Tier 0 forbids.
  - On `add8` it is *slower* than the twin: 0.91× on x86_64 and 0.82× on i386, both fails.
  - On `addmul8` it is 1.77-1.85× faster.
  - But on x86_64 proto keeps the no-wrap rule and states its facts, and it runs 3.0× faster than `wrap` (21.4 vs 63.6). The rule stays.
- **i386 `add8`: gen loses to the twin, proto does not.**
  - Gen runs 0.86× the twin, a fail. Its static code has 22 conditional branches, against the twin's 4.
  - Proto is 1.06× faster than the twin, with a 0.3% band.
  - Both runs agree. The card's correction list expected both to lose; the measured runs show only gen losing.
- **`-O3` hurts the bignum twins.** On `addmul8`, o3 runs 0.90× on x86_64 (a fail) and 0.93× on i386 (held). It unrolls a loop whose cost is the carry test, not the loop.

### SHA-256 (one 64-byte block compression)

| Lane | twin | o3 | v3 | asm | ni | proto | gen | max A/A |
| :- | -: | -: | -: | -: | -: | -: | -: | -: |
| x86_64 cycles | 727.9 | 728.2 | 732.9 | 596.5 | 146.2 | 763.8 | 763.0 | 0.9% |
| x86_64 vs twin | 1 | 1.00 | 0.99* | 1.22 | 4.98 | 0.95* | 0.95* | |
| x86_64 cycles, first run | 728.3 | 735.1 | 736.4 | 596.5 | 146.2 | 760.5 | 615.0 | 2.2% |
| i386 cycles | 834.8 | 842.8 | 848.3 | 798.2 | 146.7 | 815.0 | 694.2 | 0.5% |
| i386 vs twin | 1 | 0.99* | 0.98* | 1.05 | 5.69 | 1.02 | 1.20 | |
| x86_64 code bytes | 3454 | 3531 | 3367 | 8358 | 789 | 4069 | 10757 | |
| i386 code bytes | 3473 | 3574 | 3681 | 8222 | 810 | 4346 | 10378 | |
| x86_64 instructions per block | 3860 | 3805 | 3245 | 2880 | 184 | 3840 | 3420 | |
| i386 instructions per block | 4521 | 4467 | 3983 | 3631 | 195 | 4305 | 3927 | |

- **The twin is `t_sha256` in its production form.** The runner's assertion open-coding (`t_assert` becomes a test and an out-of-line `t_assert_fail`) is applied byte for byte. So every assert a shipped build carries is in the measured code.
- **The asm column is no ceiling for SHA.**
  - The scalar hand assembly beats the twin: 1.22× on x86_64 and 1.05× on i386.
  - On i386, generated C89 is 15% faster than the hand assembly (694 vs 798, both runs). Seven registers cannot hold the eight working variables, so the hand code keeps six of them in stack slots, and GCC's allocation of the unrolled C does better.
  - Two earlier hand versions lost to the twin outright, and Andrew's scope asked for a better one.
- **Generated SHA on x86_64 is layout-sensitive.**
  - In the cited run it ran 763-764 cycles in all 21 rounds, a 0.95× "fail" against the twin with a 0.9% band. The twin, the hand assembly and the other columns in the same process ran at their usual speed.
  - The first run measured 615.0, and six fresh processes ran at per-process medians of 615.0-621.5 ([`diag-layout-sha.txt`](../../testdata/near-asm/results/diag-layout-sha.txt)).
  - So the regime was set when the process started and lasted its whole life.
  - The driver is a static binary, so its code addresses are the same in every process. What changes per process is where the stack and heap land, under address-space randomisation.
  - Which placement trips it (a 4 KiB alias between the stack-resident schedule and the block, or a cache-set conflict) is a hypothesis; it was not measured.
  - The hand assembly did not move in either run or in the six processes: 596-601 cycles.
- **Every scalar version runs near the machine's width.**
  - They run 4.4-5.7 instructions per cycle (instructions per block ÷ cycles), so their speed tracks their instruction count.
  - The SHA extensions cut that count to 184-195 instructions a block. The 5.0-5.7× gap is a missing instruction, not a missing optimisation.
- **Generated SHA's speed costs code size.** It has 3.0-3.1× the twin's code (10,757 and 10,378 bytes, against 3,454 and 3,473).
  - For that it is 1.20× faster than the twin on i386. On x86_64 it is 1.18× faster or 0.95× (slower), depending on layout.
  - The SHA-extensions kernel is both 5× faster than the twin and 4.3× smaller.
- **The controls and proto give nothing on SHA.** `-O3` and `-march=x86-64-v3` run 0.98-1.00×. Proto is 0.95× on x86_64 (a fail) and 1.02× on i386. Its stated facts help copy and bignum, not SHA's rounds.

## Each gap, its cause, and what closes it

| Gap | Size | Cause | Closed by |
| :- | :- | :- | :- |
| Copy, twin vs vector code | 7.6-15× at 128 B-4 KiB (o3) | GCC `-O2` vectorisation cost model on a byte loop | Stated disjointness in the source (proto) or `-O3` per lane; no language op needed |
| Copy, C vector code vs hand assembly | 1.05-1.6× up to 320 B, 1.7-1.8× at 4 KiB | size dispatch without loops; `rep movsb` | A validated generator for the dispatch shape, checked per lane (the shape is lane-fragile); `rep movsb` is an ISA kernel |
| Copy at 1 MiB | none among vector forms on x86_64 (on i386, o3 and proto are held) | memory bandwidth | Nothing to close |
| `addmul8` on ILP32 | 6.4× | no 32×32→64 product in C89 | `mul_wide` lane primitive |
| `add8`/`addmul8` on LP64 | 1.4-1.5× | no carry flag in C | `add_with_carry` lane primitive |
| SHA-256 scalar, twin vs best | 1.20-1.22× | instruction count (rounds and schedule as calls, rotate idioms) | A validated generator (unrolled rounds): reached by gen on i386; on x86_64 only in the fast layout |
| SHA-256, scalar vs SHA extensions | 4-5.7× | a missing instruction | ISA kernel (Tier -1 or Ambrosia) |
| Timing, one process per case | up to 24% (x86_64 gen SHA, 615 vs 763) | memory layout fixed per process, invisible to the A/A spread | CP 8.21g's two timing items (below) |

## Held cells and the two runs

| Run | CPU 10 | Held after the retry (A/A spread) |
| :- | :- | :- |
| first ([`tables-run1.md`](../../testdata/near-asm/results/tables-run1.md)) | online; rounds with a busy sibling redone | x86_64 copy40 asm 9.98%, copy264 v3 6.43%; i386 copy16 twin 11.17%, copy88 proto 6.65%, copy104 proto 6.24%, copy152 proto 5.25%, copy224 gen 6.06%, addmul8 proto 9.21% |
| cited ([`tables-cp8.21f.md`](../../testdata/near-asm/results/tables-cp8.21f.md)) | offline (Andrew's ruling) | x86_64 copy152 asm 6.06%, copy320u asm 10.77%; i386 copy16 twin 8.60%, copy128 gen 6.73%, copy152 asm 51.87%, copy1048576 o3 13.56% and proto 11.67%, addmul8 o3 7.79%, proto 6.79%, gen 8.53% |

**SMT is not the cause.** With the sibling offline, 10 cells held instead of 8, and only i386 copy16 twin and i386 addmul8 proto held in both runs. The sibling probe still flagged rounds with CPU 10 offline: 164 rounds redone on x86_64 and 178 on i386, over 53 cases each. So the probe also catches slow readings that have nothing to do with a sibling.

**What the held cells are** (the raw samples are in the cited run's `results.json`):

- **A slow first round.** On i386 `addmul8`, every column ran slower in round 0 (twin 144.4 cycles, then 140.9-143.5; proto 184.6, then 172.8-176.9). The spread is round 0 against the rest.
- **One-cycle flips, or one odd round, in short copies.**
  - i386 copy16 twin ran 23.1 or 25.1 cycles.
  - x86_64 copy320u asm ran 26.0 in most rounds and up to 28.8 in others.
  - i386 copy152 asm had one round at 19.5 cycles and the rest at 28.2-29.6.
- **Memory speed at 1 MiB.** On i386, o3 and proto both ran about 10% faster in the same rounds. That points to the memory system, not the code.

**Between the runs: the A/A rule's blind spot.**

- **How many cells moved.** 29 of the 642 cells moved by more than either run's band (the case's max A/A), and 17 of them by more than 5%.
- **Which cells.** The 17 are 16 copies of 80-320 B, plus x86_64 generated SHA (615.0 → 763.0). The largest copy moves:

  | Lane | Cell | First run | Cited run |
  | :- | :- | -: | -: |
  | i386 | copy152 asm | 17.0 | 28.7 |
  | i386 | copy272 proto | 27.0 | 38.1 |
  | i386 | copy248 gen | 77.9 | 105.2 |
  | x86_64 | copy136 asm | 21.2 | 16.3 |

- **Why the A/A spread misses them.** Each case runs in its own process, and all 21 rounds of a case share that process's memory layout. So a regime set by the layout repeats in every round and never widens the spread.
- **The SHA evidence.** For x86_64 generated SHA, six fresh processes all ran at 615-622 cycles, so the slow regime came with one process, not with the time of the run.

**The ruling (Andrew, 2026-12-16).** The card closes with its held cells reported.

- **Ledger entry L-050:** `TestNearAsmExperiment` now logs a cell that is still held after the retry instead of failing on it. The ceiling, the paired rule, the retry and every correctness check are unchanged.
- **The two timing-method items CP 8.21g plans** (Andrew: both) [**Placed (Andrew, 2026-12-17, CP 8.21g P8):** layout spread and a quiet mode in CP 8.21k; the static pipeline model in v0.4.1 milestone 4]:
  1. Spread every paired-rule timing's rounds across fresh layouts, with a warm-up round, so a layout regime shows as noise instead of as a verdict.
  2. Judge short routines deterministically, from instruction counts and a static pipeline model. Measurement checks the model on lanes that have a clock, and a disagreement between them is reported as a finding. Such a model is also the first piece of the machine model Ambrosia's code generator needs.
- **Acceptance test:** re-running this experiment on the fixed harness. This report is updated then. [**Done at CP 8.21k (2026-12-17):** [Re-measured at CP 8.21k](#re-measured-at-cp-821k).]

**What does not depend on held or moved cells.**

- The Tier -1 ruling rests on gaps of 5-6.4× (SHA extensions, `mul_wide`) and 1.4-1.5× (`add_with_carry`). Both runs measured all of them within their bands.
- Each copy range above is stated for the cited run, with the first run's range where it differs.

## How it was measured

**Implementations** (sources in `testdata/near-asm/`; none shipped, per the card's Do-not):

| Suffix | What it is |
| :- | :- |
| `twin` | (a) the Tier 0 C89 reference: `twin.c` for copy and the bignum kernels (no unsigned operation wraps); for SHA-256 the `t_sha256` slice itself in its **production form**, `t_sha256_open.c`, which is the runner's assertion open-coding of `core/t_sha256/t_sha256.c` byte for byte, with `t_assert_fail` out of line in another translation unit as the runtime keeps it. `TestNearAsmExperiment/open_coded` compares the copy with the runner's output. |
| `asm` | (b) hand-written assembly on the lane's own instruction set: scalar, no ISA extension the lane's C may not use (`asm_x86_64.S`, `asm_i386.S`). |
| `proto` | (c) proto-Ambrosia C89: the facts Ambrosia would state, written out by hand (stated widths and wrap mode, disjointness by load-before-store, bounded loops, explicit `add_with_carry` and `mul_wide` helpers). |
| `gen` | (d) C89 emitted by a generator in `internal/timing/nearasm_test.go`: a size-table copy, a straight-line carry chain, a fully unrolled SHA-256 (`t_sha256` has no generator of its own). |
| `o3` | control: the twin's own source at `-O3`. |
| `v3` | control: the twin's own source at `-O2 -march=x86-64-v3` (on i386 too: GCC 14 accepts the level with `-m32`). |
| `ni` | control: SHA-256 with the SHA extensions (`sha256rnds2`), an ISA kernel. |
| `wrap` | control: the bignum twins with each carry in the wrapping form `s = a + b; c = (s < a)`, which the Tier 0 no-wrap rule forbids; everything else as the twin. |

**Lanes.** x86_64-gcc and i386-gcc (`-m32 -msse2 -mfpmath=sse`), with GCC 14.2.0 from the image. Each lane uses its slice flags: `-std=c89 -pedantic-errors -O2 -ffp-contract=off`, plus `-ffreestanding` for the routines.

**Correctness.** Before any timing, `driver check` diff-executes every implementation against its twin:

- copies of every size 0-320 B and twelve larger sizes up to 1 MiB, at four alignments, with guard bytes;
- 4000 random and edge-pattern bignum pairs;
- the SHA-256 known-answer vectors (FIPS 180-4 and longer messages up to 1,000,000 bytes) through every compression, plus 2000 random blocks against the twin.

That is 66,799 cases per lane, all equal, in both runs. Every timed case then ends with a **replay**:

- Each implementation keeps its own state, so its input stream depends only on the case and its own call count.
- The driver replays that whole stream call for call beside the twin, comparing the return value, the state, and the destination with its guards.
- A case without a replay line for every implementation fails the test.

**Timing.**

- **Where it runs.** On one core (`TARTARUS_BENCH_CPU`, CPU 11), with nothing else timed beside it, inside the island 0-11. In the cited run, its SMT sibling CPU 10 was offline (Andrew took it offline and back, since that needs root). In the first run it was online and ran desktop work.
- **Processes.** `run.sh` starts the driver once per case, and once more for a retry. [**CP 8.21k:** one process per implementation and round, over at least three sandbox runs; see [Re-measured at CP 8.21k](#re-measured-at-cp-821k).]
- **Rounds.** In each of 21 rounds, every implementation runs 15 batches, interleaved with the other implementations' batches in rotated order. Its sample for the round is the **median** of its 15.
- **Unit, chosen by bound** (Andrew's scope for this card):
  - A working set within the 1 MiB L2 is timed in **core cycles**: APERF, the core's actual clock cycles in C0, read from user mode with `rdpru`.
  - A larger one (`copy1048576` moves 2 MiB) is timed in **TSC ticks**, because its time is the memory system's. Its batches run at least 4,000,000 ticks, 100 times longer.
- **Verdicts.** They follow the paired rule of `internal/timing`: the ratio of medians, judged against the larger A/A spread, where the spread is the full range over the 21 rounds.
  - The 5% A/A ceiling is unchanged.
  - A case above it is measured once more.
  - A cell still above it is reported as held, and the report draws no conclusion from it (Andrew's ruling; ledger L-050). Its ratio keeps whatever mark the paired rule gives.

**How the harness got there.** Each step was measured, and nothing was loosened. The development runs behind these steps are not cited, because their numbers were not saved.

- **Clock probe.** The first harness converted TSC ticks into cycles with a clock probe: a dependent `dec`/`jnz` chain, taken as one cycle per iteration.
  - Read with `rdpru`, the chain ran one APERF cycle per iteration with the sibling idle and about two with it busy, because the two threads share the taken-branch path.
  - So a probe is no clock under SMT, and the driver now reads APERF directly.
  - It checks APERF at the start of every case: `na_spin(1000000)` must read 0.9 to 2.5 million cycles. The cited run read 1,000,170-1,116,034.
- **Busy sibling.** When the sibling runs, single-thread code slows for as long as it runs. A routine's single-thread speed is defined with the sibling idle.
  - So the driver probes the sibling before every round and after every set of batches, with a 20,000-iteration `na_spin`. The sibling counts as idle when APERF reads at most 1% over.
  - A round in which any probe found it busy is measured again, at most 200 times.
- **Median, not minimum.** Rare fast batches made the minimum of the 15 batches unstable, so each round's sample is their median.
- **SMT off.** After the first run held 8 cells, Andrew ruled for one run with CPU 10 offline. It held 10 cells, and that settled that SMT is not the cause.

**Second signal and evidence.**

- Dynamic instructions per call under QEMU (`-one-insn-per-tb`, one trace line per instruction).
- Code bytes of each routine: its entry plus every helper it reaches by direct calls or jumps in the routines' own objects. The twin SHA's entry is a small wrapper around the slice's static functions.
- Static instructions by class over the same reachable set: adc/sbb, setc, mul, vector moves, rotates, rep movs and conditional branches. These counts are the evidence for each gap's cause.

**The hand assembly was tuned during the card.** Each version was measured, and kept only when check and replay passed.

- x86_64 copy: 129-256 B became sixteen overlapping vector moves. The same shape for 65-128 B was slower than the loop, so that range keeps the loop.
- x86_64 SHA: K as immediates, with the schedule interleaved into the rounds.
- i386 SHA: each Sigma computed from two rotated copies, with the stack slots read as memory operands.

**Scope.** One Zen 4 laptop part (Ryzen 7 7840U), boost on, AC power, performance profile: **timing verdicts are Zen 4 verdicts.** Other lanes have no valid clock here, so there only the instruction counts speak.

## Reproduce

```
scripts/run-alone.sh TestNearAsmExperiment -- scripts/host-bounded.sh go test -v ./internal/timing -run '^TestNearAsmExperiment$' -count=1 -timeout 60m
NEARASM_OUT=testdata/near-asm/results scripts/run-alone.sh TestNearAsmExperiment -- scripts/host-bounded.sh go test -v ./internal/timing -run '^TestNearAsmExperiment$' -count=1 -timeout 60m
```

`scripts/run-alone.sh` holds the timing lock (CP 8.21j), so the measurement never runs beside a trailing verify-run. The saved results are checked without the image by `TestNearAsmSavedResults` (plain `go test ./...`); `TestNearAsmSmoke` builds, diff-executes and times three rounds of `add8` per lane, and its diff-exec case count must equal the saved one.

- **The first command** is the card's check.
- **The second** also writes `results.json` (raw samples, APERF readings, rounds redone) and `tables.md`. From this card's close on, both also list the held cells. The cited run predates that field, so its held cells were derived from its samples.
- **Run time:** a full run takes about 26 minutes (CP 8.21k: one process per round, a warm-up round and a replay in each), on CPU 11 only. The CP 8.21k run used `TARTARUS_IMAGE=tartarus:dev`.
- **For the cited run's condition:** before starting, take CPU 10 offline with `echo 0 | sudo tee /sys/devices/system/cpu/cpu10/online`. Afterwards, bring it back with `echo 1`.
