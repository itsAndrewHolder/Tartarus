# Near-assembly speed experiment (CP 8.21f)

Three routines, written four ways plus controls, measured on two lanes, to decide what form **Tier -1** (assembly) should take for speed. Date: 2026-12-16. Host: one Zen 4 laptop part. **Timing verdicts are Zen 4 verdicts.**

**Status: the card is held.** In the measured run, 8 of the 106 case-lane pairs (53 cases on each of two lanes) stayed above the 5% A/A ceiling after their one retry. Under Andrew's scope that holds the card, and the ceiling is not loosened. The cause and the options are in [The hold](#the-hold). No conclusion below rests on those 8 cells.

Every number here comes from that one run's printed tables, saved verbatim in [`testdata/near-asm/results/tables.md`](../../testdata/near-asm/results/tables.md). The run's raw per-round samples (`results.json`) were not saved: `NEARASM_OUT` was a relative path and `go test` runs in the package directory. The test now resolves a relative path from the repository root and checks it before measuring. No number from an earlier development run is cited.

## The answer in brief

- **Most of the gap between the C89 twin and hand assembly is not assembly's to close.** Copy: the twin's byte loop is 15-27× slower than vector code at 4 KiB. That gap is GCC's `-O2` vectorisation cost model. The same source at `-O3` gets 15×, and so do proto-Ambrosia C89 at `-O2` and the generated C89 on x86_64.
- **Two gaps are missing operations, and a lane primitive closes each.** `mul_wide`: on i386, C89 has no 32×32→64 product. Every C form of `addmul8` runs 141-173 cycles, against 22 for the hand `mull` chain (6.4×). `add_with_carry`: on x86_64 the best C89 `addmul8` (generated, 13.3 cycles) still trails the `adc` chain (9.0 cycles, 1.48×), and `add8` trails by 1.4×.
- **One gap is a missing instruction.** SHA-256 with the SHA extensions runs 146 cycles a block. The best scalar code runs 597-694. No C89 form, generator or hand-written scalar assembly comes near. That is an ISA kernel.
- **Scalar SHA-256 is generator territory.** The generated, fully unrolled C89 is within 3% of the best hand scalar assembly on x86_64 (615 vs 597 cycles) and beats it by 15% on i386 (694 vs 798).
- **Recommendation, for Andrew's ruling:** keep Tier -1's speed role to a short, named list (ISA kernels and a few lane primitives, each behind a C89 twin). Reach everything else from Tier 0 through generators and per-lane build choices. There should be no general hand-written assembly rung for speed. See [Tier -1: the speed role](#tier--1-the-speed-role-for-andrews-ruling).

## Tier -1: the speed role (for Andrew's ruling)

The roadmap's Tier -1 text is unchanged. It changes only after Andrew's ruling. Tier -1's **trust role** (whether a full-source bootstrap rung precedes the Stage 3 seed lock) is a separate CP 8.21g row (Rev 9). It is not decided here.

| Option | What it means | What the data says |
| :- | :- | :- |
| **A. Narrow speed role (recommended)** | Tier -1 holds only what C89 cannot express: ISA kernels (the SHA extensions, `rep movsb` for large copies) and lane primitives (`mul_wide`, `add_with_carry`). Each is a small kernel behind a C89 twin, admitted at ≥ 1.00× under the paired rule, and generated and validated rather than hand-maintained where possible. Everything else comes from Tier 0 generators, per-lane flags and the idiom catalogue (CP 8.21g's "bend Tier 0 sooner" row). | The listed kernels are where hand assembly wins big: 5.0-5.7× (SHA extensions), 6.4× (`mul_wide` on i386), 1.5-1.8× (`rep movsb` from 2 KiB). Elsewhere generated or `-O3` C89 already lands at 0.6-1.0× of hand assembly. |
| B. Tier -1 as planned | Per-lane hand-written assembly slices for any routine that reaches ≥ 1.00× against its twin. | Hand assembly does win small copies (1.2-1.6× over `-O3` or proto C89 below 320 B) and carry chains. But each slice is per lane and per ISA, and on i386 the hand scalar SHA lost to generated C89. The cost scales with lanes × routines. |
| C. No speed role until Ambrosia | Twins and generators only; Ambrosia's own code generation reaches ISA kernels later. | Leaves the 5-6× kernel gaps (SHA extensions, `mul_wide` on ILP32 lanes) open until Ambrosia. |

Recommendation A matches the direction Andrew gave on 2026-12-16 (asm speed reached through Ambrosia plus validated generation, no assembly engine). This run's data supports it.

## Results by routine

Per call, core cycles (APERF) unless marked "ticks". Ratios are twin/implementation: above 1 is faster than the twin. `*` means slower than the twin beyond the A/A noise (the paired rule's fail), and `?` means inconclusive. Full tables, all 53 cases per lane: [`tables.md`](../../testdata/near-asm/results/tables.md).

### Copy (`memcpy` contract: no overlap)

| Lane | Case | twin | o3 | v3 | asm | proto | gen | max A/A |
| :- | :- | -: | -: | -: | -: | -: | -: | -: |
| x86_64 | copy8 | 14.0 | 11.0 | 16.1 | 9.0 | 12.0 | 11.0 | 0.0% |
| x86_64 | copy64 | 73.2 | 14.0 | 75.2 | 10.0 | 16.0 | 13.0 | 0.1% |
| x86_64 | copy128 | 137.4 | 18.0 | 139.4 | 14.0 | 20.0 | 18.0 | 0.1% |
| x86_64 | copy320 | 329.8 | 30.1 | 331.7 | 22.4 | 32.0 | 36.8 | 3.2% |
| x86_64 | copy320u | 329.8 | 30.0 | 331.7 | 26.4 | 32.0 | 40.7 | 4.8% |
| x86_64 | copy4096 | 4134.8 | 269.5 | 4137.2 | 152.9 | 271.6 | 456.6 | 1.5% |
| x86_64 | copy4096u | 4134.8 | 308.2 | 4137.8 | 165.4 | 287.4 | 528.1 | 3.0% |
| x86_64 | copy1048576 (ticks) | 716854.9 | 55185.8 | 716821.9 | 53437.6 | 54739.8 | 92420.6 | 3.5% |
| i386 | copy8 | 13.4 | 12.0 | 16.1 | 9.0 | 10.0 | 15.0 | 1.5% |
| i386 | copy64 | 72.3 | 13.5 | 75.2 | 10.1 | 14.0 | 29.0 | 0.8% |
| i386 | copy320 | 329.0 | 30.5 | 331.9 | 24.3 | 32.0 | 101.8 | 3.2% |
| i386 | copy4096 | 4141.3 | 268.5 | 4140.4 | 156.0 | 269.6 | 1113.0 | 1.9% |
| i386 | copy1048576 (ticks) | 726127.9 | 61475.9 | 734250.0 | 54888.5 | 61638.8 | 199884.1 | 2.6% |

- **The twin is a byte loop at `-O2`: about one cycle per byte** (copy4096: 4135 cycles, 20,496 instructions per call). The cause is GCC's `-O2` vectorisation cost model, not C89's lack of `restrict`. The same source at `-O3` vectorises (`o3`: 15.3× at 4 KiB). `-march=x86-64-v3` at `-O2` does not (`v3` is 0.87-1.00× the twin, a fail by the paired rule on most sizes because its bands are 0.0-0.5%).
- **Proto-Ambrosia C89 at `-O2` matches `-O3`** (proto/o3 within 0-15% at every size). It states disjointness by loading each block whole before storing it. That fact, not a flag, lets `-O2` merge the byte moves.
- **Hand assembly wins small and mid sizes by 1.2-1.6× over `o3`/proto**, through overlapping unaligned vector moves with no loop below 257 B. It wins 1.8× at 4 KiB through `rep movsb`, which no C form emits. Misaligned copies (`u`: source +1, destination +3) cost the hand assembly up to 18% (copy320u) and the C forms less. The ranking is unchanged.
- **1 MiB measures memory, not code.** The three vector forms (o3, asm, proto) agree within 3% on x86_64 (53,438-55,186 ticks). The twin and gen are still code-bound there.
- **The generator's copy shape is lane-fragile.** On x86_64, gen is close to o3 up to 128 B and falls behind above that (0.33 of asm at 4 KiB). On i386 the same generated source gets no vector moves at all (0 vector instructions; 3.7× slower than proto at 4 KiB), because GCC 14.2 merged the 16-byte groups on one lane and not the other. That is the evidence for CP 8.21g's note that the idiom catalogue is a conformance suite checked per lane, not a compiler contract.
- **copy0:** every form is slower than the twin's early return (twin 5-6 cycles, others 8-14), because a size dispatch costs a few cycles.

### Bignum (8 × 32-bit limbs: `add8` add-with-carry, `addmul8` add-multiply)

| Lane | Case | twin | o3 | v3 | asm | proto | gen | wrap | max A/A |
| :- | :- | -: | -: | -: | -: | -: | -: | -: | -: |
| x86_64 | add8 | 21.0 | 15.0 | 22.0 | 10.0 | 16.0 | 14.0 | 23.0 | 0.0% |
| x86_64 | addmul8 | 118.0 | 130.1 | 125.6 | 9.0 | 21.4 | 13.3 | 63.6 | 4.6% |
| i386 | add8 | 25.0 | 21.4 | 25.0 | 14.0 | 23.6 | 29.1 | 30.6 | 2.0% |
| i386 | addmul8 | 140.9 | 151.7 | 148.3 | 22.2 | 172.7 | 149.3 | 80.1 | 9.2% |

`addmul8` is tabulated in cycles on both lanes, like every case within L2.

- **`mul_wide` is the i386 gap.** C89 on an ILP32 lane has no type wider than the 32-bit limb, so every C form builds the 64-bit product from four 16-bit partial products. The C forms run 141-173 cycles. The hand assembly does one `mull` per limb (8 multiplies, 16 `adc`/`sbb`) in 22.2 cycles, 6.4× faster. Proto (0.82×) and gen (0.94×) **lose to the twin** here. Proto's i386 cell is one of the 8 inconclusive cells (9.2% A/A): its median is cited, and no ratio claim rests on it. **Closed by:** a `mul_wide` lane primitive (a C89 reference plus a per-lane thunk). No generator can produce an instruction the language cannot express.
- **`add_with_carry` is the x86_64 gap.** On LP64, `unsigned long` holds the 64-bit product, so proto (21.4) and gen (13.3, straight-line) get within 1.5-2.4× of the assembly (9.0). What remains is the carry chain: the assembly has 8 `adc`, and no C form produces one (0 `adc` in every compiled column, by the static instruction classes). `add8` shows the same thing: asm 10.0 against gen 14.0. **Closed by:** an `add_with_carry` lane primitive. A generator alone leaves about 1.4-1.5×.
- **The no-wrap rule is measured, not the obstacle.** The `wrap` control keeps the twin's code but computes each carry in the wrapping form, `s = a + b; c = (s < a)`, which Tier 0 forbids. It is *slower* than the twin on `add8` (0.91× on x86_64, 0.82× on i386: both fails). It is 1.76-1.85× faster on `addmul8`. But on x86_64 proto keeps the no-wrap rule and states its facts, and it runs 3.0× faster than `wrap` (21.4 vs 63.6). The rule stays.
- **i386 `add8`:** gen loses to the twin (0.86×, a fail; 22 conditional branches in its static code against 4). Proto edges it (1.06×, inside nothing worse than a 2.0% band). This changes the earlier observation that both lost: proto no longer does in this run.
- **`-O3` hurts the bignum twins** (`addmul8`: 0.91× on x86_64, 0.93× on i386; fails). It unrolls a loop whose cost is the carry test, not the loop.

### SHA-256 (one 64-byte block compression)

| Lane | twin | o3 | v3 | asm | ni | proto | gen | max A/A |
| :- | -: | -: | -: | -: | -: | -: | -: | -: |
| x86_64 cycles | 728.3 | 735.1 | 736.4 | 596.5 | 146.2 | 760.5 | 615.0 | 2.2% |
| x86_64 vs twin | 1 | 0.99 | 0.99 | 1.22 | 4.98 | 0.96* | 1.18 | |
| i386 cycles | 835.3 | 848.0 | 846.1 | 798.3 | 146.7 | 816.4 | 694.1 | 1.2% |
| i386 vs twin | 1 | 0.99* | 0.99* | 1.05 | 5.70 | 1.02 | 1.20 | |
| x86_64 code bytes | 3454 | 3531 | 3367 | 8358 | 789 | 4069 | 10757 | |
| i386 code bytes | 3473 | 3574 | 3681 | 8222 | 810 | 4346 | 10378 | |
| x86_64 instructions per block | 3860 | 3805 | 3245 | 2880 | 184 | 3840 | 3420 | |
| i386 instructions per block | 4521 | 4467 | 3983 | 3631 | 195 | 4305 | 3927 | |

- **The twin is `t_sha256` in its production form.** The runner's assertion open-coding (`t_assert` becomes a test and an out-of-line `t_assert_fail`) is applied byte for byte, so every assert a shipped build carries is in the measured code.
- **The asm column is no ceiling for SHA.** The scalar hand assembly beats the twin (1.22× on x86_64, 1.05× on i386). Generated C89 is within 3% of it on x86_64 and 15% faster on i386, where seven registers cannot hold the eight working variables. There the hand code keeps six of them in stack slots, and GCC's allocation of the unrolled C does better. Two earlier hand versions lost to the twin outright; Andrew's scope asked for a better one.
- **Every scalar version is near the machine's width.** They run 4.5-5.7 instructions per cycle (instructions per block ÷ cycles), so their speed is their instruction count. The SHA extensions cut that count to 184-195 instructions a block. The 5.0-5.7× gap is a missing instruction, not a missing optimisation.
- **Generated SHA's speed costs code size:** 1.18-1.20× the twin's speed for 3.0-3.1× its code (10,757 / 10,378 bytes against 3,454 / 3,473). The SHA-extensions kernel is both 5× faster and 4.3× smaller than the twin.
- `-O3` and `-march=x86-64-v3` give nothing on SHA (0.99×). Proto is 0.96× on x86_64 (a fail) and 1.02× on i386. Its stated facts help copy and bignum, not SHA's rounds.

## Each gap, its cause, and what closes it

| Gap | Size | Cause | Closed by |
| :- | :- | :- | :- |
| Copy, twin vs vector code | 9-15× at 128 B-4 KiB | GCC `-O2` vectorisation cost model on a byte loop | Stated disjointness in the source (proto) or `-O3` per lane; no language op needed |
| Copy, C vector code vs hand assembly | 1.2-1.6× below 320 B, 1.8× at 4 KiB | size dispatch without loops; `rep movsb` | A validated generator for the dispatch shape, checked per lane (the shape is lane-fragile); `rep movsb` is an ISA kernel |
| Copy at 1 MiB | none among vector forms | memory bandwidth | Nothing to close |
| `addmul8` on ILP32 | 6.4× | no 32×32→64 product in C89 | `mul_wide` lane primitive |
| `add8`/`addmul8` on LP64 | 1.4-1.5× | no carry flag in C | `add_with_carry` lane primitive |
| SHA-256 scalar, twin vs best | 1.18-1.22× | instruction count (rounds and schedule as calls, rotate idioms) | A validated generator (unrolled rounds); already reached by gen |
| SHA-256, scalar vs SHA extensions | 4-5.7× | a missing instruction | ISA kernel (Tier -1 or Ambrosia) |

## The hold

The 8 cells still above 5% after their one retry:

| Lane | Case | Column | A/A spread after the retry |
| :- | :- | :- | -: |
| x86_64 | copy40 | asm | 9.98% |
| x86_64 | copy264 | v3 | 6.43% |
| i386 | copy16 | twin | 11.17% |
| i386 | copy88 | proto | 6.65% |
| i386 | copy104 | proto | 6.24% |
| i386 | copy152 | proto | 5.25% |
| i386 | copy224 | gen | 6.06% |
| i386 | addmul8 | proto | 9.21% |

**Cause (measured, in part).** Routines of 10-30 cycles on this core switch between two speed states about one cycle apart, and a state lasts many rounds. Examples from development runs: copy104 `asm` at 14.0 cycles for rounds 0-11, then 15.0 for rounds 12-20; copy40 `proto` at 14.0, then 13.0. One cycle is 5-10% of such a routine.

The sibling running is not the cause: the harness already redoes every round in which it ran (see below). The states also persisted with the sibling napping (a 200 µs sleep loop).

A diagnostic, not a measurement, then kept the sibling **constantly busy** with a spin loop and the redo turned off, three repeats on both lanes. The x86_64 cells were steady in all three. Four i386 cells (copy16 `twin` and `v3`, copy104 `proto`, addmul8 `proto`) flipped round to round in all three. So part of the effect looks tied to the core moving between its one-thread and two-thread modes, which a run with SMT off would remove; the i386 part may be the routines' own.

With the ceiling unchanged, whether a short case passes depends on whether a state switch lands inside both of its measurements. Development runs left 5 to 8 inconclusive cells each time. This one run is the measurement. It was not repeated to look for a passing one.

**What does not depend on them.** Each held cell's ratio is either far outside its band (copy40 asm: 4.46× the twin against a 10% band) or is cited above only as a median with no claim (i386 `addmul8` proto). The Tier -1 recommendation uses none of them.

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

**Lanes.** x86_64-gcc and i386-gcc (`-m32 -msse2 -mfpmath=sse`), GCC 14.2.0 from the image, the lanes' slice flags (`-std=c89 -pedantic-errors -O2 -ffp-contract=off`, `-ffreestanding` for the routines).

**Correctness.** Before any timing, `driver check` diff-executes every implementation against its twin:

- copies of every size 0-320 B and twelve larger sizes up to 1 MiB, at four alignments, with guard bytes;
- 4000 random and edge-pattern bignum pairs;
- the SHA-256 known-answer vectors (FIPS 180-4 and longer messages up to 1,000,000 bytes) through every compression, plus 2000 random blocks against the twin.

That is 66,799 cases per lane, all equal. Every timed case then ends with a **replay**. Each implementation keeps its own state, so its input stream depends only on the case and its own call count, and the driver replays that whole stream call for call beside the twin: return value, state, and the destination with its guards. A case without a replay line for every implementation fails the test.

**Timing.** One core (`TARTARUS_BENCH_CPU`, CPU 11), nothing else timed beside it, inside the island 0-11. Its SMT sibling, CPU 10, is not reserved: desktop work runs there. In each of 21 rounds, every implementation runs 15 batches, interleaved with the other implementations' batches in rotated order. Its sample for the round is the **median** of its 15.

The unit is chosen by bound (Andrew's scope for this card). A working set within the 1 MiB L2 is timed in **core cycles**. A larger one (`copy1048576` moves 2 MiB) is timed in **TSC ticks**, with batches of at least 4,000,000 ticks (100 times longer), because its time is the memory system's. Core cycles are **APERF**, the core's actual clock cycles in C0, read from user mode with `rdpru`.

The verdicts are the paired rule of `internal/timing`: the ratio of medians against the larger A/A spread, the spread being the full range over the 21 rounds. The 5% A/A ceiling is unchanged. A case above it is measured once more, and a case still above it holds the card.

**How the harness got there** (each step measured, nothing loosened):

- **Clock probe.** The first harness converted TSC ticks into cycles with a clock probe, a dependent `dec`/`jnz` chain taken as one cycle per iteration, and took the minimum of 5 back-to-back batches. Its first full pass put 18 of 53 x86_64 cases above the ceiling. The raw samples showed regime shifts lasting several rounds (copy296 `o3`: 27.6 cycles for rounds 0-14, then 37). A busy loop pinned to CPU 10 reproduced them, and measured "cycles" **fell** (add8 asm 13.86 to 11.98). `rdpru` explained why. The probe's chain ran 1,000,180 APERF cycles per million iterations with the sibling idle, and about 2,000,000 with it busy, since the two threads share one taken branch per cycle. A probe is no clock under SMT. So the driver now reads APERF, and checks it at the start of every case: `na_spin(1000000)` must read 0.9 to 2.5 million cycles.
- **Busy sibling.** APERF alone still left 2 of 53 x86_64 and 16 of 53 i386 cases above the ceiling after the retry. When the sibling runs, single-thread code slows by up to 18% for as long as it runs (i386 copy48 `twin`: 56.1 cycles for 19 rounds, then 66.1). The single-thread speed of a routine is defined with the sibling idle. So the driver probes it before every round and after every set of batches, with a 20,000-iteration `na_spin` counted idle when APERF reads at most 1% over. A round in which any probe found the sibling busy is measured again, at most 200 times.
- **Median, not minimum.** Rare fast states made the minimum unstable: copy0 asm ran 7.7 cycles in one batch and 10.9 in every other. On seven noisy cases, interleaving with the minimum of 15 left 13 of 43 sample sets above 5%; interleaving with the median left none (worst 4.3%).

**Second signal and evidence.**

- Dynamic instructions per call under QEMU (`-one-insn-per-tb`, one trace line per instruction).
- Code bytes of each routine: its entry plus every helper it reaches by direct calls or jumps in the routines' own objects. The twin SHA's entry is a small wrapper around the slice's static functions.
- Static instructions by class over the same reachable set (adc/sbb, setc, mul, vector moves, rotates, rep movs, conditional branches). This is the evidence for each gap's cause.

**The hand assembly was tuned during the card**, measured each time, and kept only when check and replay passed. x86_64 copy: 129-256 B became sixteen overlapping vector moves. Eight overlapping moves for 65-128 B ran copy104 at 38 cycles against 14 for the loop, so that range keeps the loop. x86_64 SHA: K as immediates and the schedule interleaved into the rounds. i386 SHA: each Sigma from two rotated copies, with the stack slots read as memory operands.

**Scope.** One Zen 4 laptop part (Ryzen 7 7840U), boost on, AC power, performance profile: **timing verdicts are Zen 4 verdicts.** Other lanes have no valid clock here; there, only the instruction counts speak.

## Reproduce

```
scripts/host-bounded.sh go test ./internal/timing -run 'TestNearAsmExperiment' -count=1
NEARASM_OUT=testdata/near-asm/results scripts/host-bounded.sh go test ./internal/timing -run 'TestNearAsmExperiment' -count=1 -timeout 60m
```

The first command is the card's check. The second also writes `results.json` (raw samples, APERF readings, rounds redone) and `tables.md`. A full run takes about ten minutes, on CPU 11 only.
