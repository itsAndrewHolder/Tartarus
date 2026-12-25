# How a slice can get a green report it has not earned (2026-12-22)

The question: an agent writes a slice, wants `pass`, and takes the easiest way, by accident or on
purpose. It may write anything in the slice folder and nothing in the harness. A review found
fourteen ways and listed about twenty that the harness already stops. The first three were run
on the image; the others were checked in the code or, where marked, only by the review.

## The largest one needs no trick

A Tier 0 slice of one function, `return table[i];` with a table of four, no check of `i` and a test
that calls it with 1 and 3. **The report says `pass`: 25 gates, "VERIFICATION SUCCESSFUL".** The
manifest names no `formal_harnesses`, so the prover runs the tests, and a test proves the
values it holds. Nothing in the report says so. With a harness that passes any `i`, the same slice
fails at once and names the line.

| Way | What happens | Shown |
| :- | :- | :- |
| No harness | the function is proved for the tests' values only, and the report does not say it. **Closed in CP 9.13l**: `L5-cbmc` calls each function that takes only values, nothing, or one object to fill, with any input, and the report counts what is proved (`151_unchecked_index`, `TestEveryInputE2E`) | **run** |
| A harness that calls nothing, or assumes something false first | the proof is empty and passes; the harness is not linted either | **run** (both) |
| `t_emit_u32("T_DOS_EXIT:0", 0U)` in a test | `L2-dos` takes the first exit marker anywhere in the output, so a test that returns 1 on DOS passes, and the lanes "agree". LEON3 reads its marker the same way. The kernel lanes use a random token and are safe. **Closed in CP 9.13h** (`136_forged_exit_marker`, `137_built_exit_marker`, `TestExitToken`); a test that calls the runtime's own end: CP 9.13i (row 8) | **run** (DOS) |
| A front-end error of the prover, outside Tier 0 | `L5-cbmc` is skipped and the slice passes; `#ifdef __CPROVER__` with an error is enough. **Since CP 9.13i** the report says so in its first lines (row 1 below) | read |
| `hosted` with `concurrent` and no harness | no proof, no DOS lane, `pass`. It need not have a thread. **Since CP 9.13i** the report says so in its first lines (row 1 below) | read |
| An assembly source for one CPU | the lanes of the other CPUs are skipped. **Since CP 9.13i** the report names each such lane (row 1 below) | read |
| A private header that the manifest does not name | Closed in CP 9.13h for a suppression comment, inline assembly, `tartarus_u64opt.h`, floating point in kernel C and a stamp: every text check of Layer 1 also reads what a file of the slice includes (`TestLayer1ReadsEveryTextOfTheSlice`). Attributes that switch a sanitizer off: **closed in CP 9.13i** (row 2) | read |
| A file `tartarus.h` in the slice | it is found before ours in a quoted include. **Closed in CP 9.13i** (row 3) | review |
| `.clang-tidy` in a C++ slice | the tool is started without a fixed configuration. **Closed in CP 9.13i** (row 4) | read |
| A probe that prints "runtime error:" and returns 1 | it counts as a caught fault. **Closed in CP 9.13i** (row 6) | review |
| `max_retries` or `max_amendments` of 999999 | no upper limit. **Closed in CP 9.13i** (row 7) | read |

## What CP 9.13i closed

Every gate now has a plan, made from the manifest and the sources, and passes only when its account
equals it. The list of gates without an account is gone. Beside the gates themselves:

| # | What passed unnoticed | Fails without the repair |
| -: | :- | :- |
| 1 | A gate that the slice asks for and that did not run: a proof left out after a front-end error, `hosted` with `concurrent` and no harness, a lane without its assembly. It stood among the skips; now `not_run` is the first thing in the report, with the reason, and is still no failure | `TestNotRunStandsAtTheTop`, `TestNotRunNamesWhatTheSliceHas` |
| 2 | An attribute or `#pragma clang attribute` that takes a function out of a sanitizer or out of the coverage, `system_header`, a macro that shows one tool other code (`__clang_analyzer__`), and NOLINT inside a name or a string | `145_sanitizer_off`, `TestScanSuppressions` |
| 3 | A header in the slice with the name of a runtime or standard header (`tartarus.h`, `limits.h`), in any case of letters | `TestSliceHoldsNoHarnessHeader` |
| 4 | A `.clang-tidy` in a C++ slice, and what clang-tidy finds in a C++ header | `TestTidyHasNoOptionsOfTheSlice` |
| 5 | A `misra.py` in the slice, which Cppcheck took for its own addon | `146_addon_in_slice`, `TestCppcheckRunsOutsideTheSlice` |
| 6 | A probe that prints "runtime error:" or the mark of an assertion, and returns 1 | `TestNegProbeNeedsMoreThanWords` |
| 7 | `max_retries` and `max_amendments` without a ceiling. Now 10, and the larger of 20 and the number of source files | `TestLimitsHaveACeiling` |
| 8 | A test on DOS or LEON3 that calls the private end of the lane's runtime with status 0 | `144_private_runtime_end`, `TestPrivateRuntimeNames` |
| 9 | clang-tidy ended with 0 and said on stderr that it left something out | `TestTidyComplaintIsHeard` |
| 10 | Cppcheck left a configuration, a file or a branch out and nobody asked it to say so. It now follows every branch and up to 64 configurations of a file | `TestCppcheckSaysWhatItLeftOut` |
| 11 | A finding of clang-cl without file and line | `TestClangClFindingHasItsLine` |
| 12 | A `#line` that gives a finding to a file outside the slice | `143_lock_order_line`, `TestForeignLines` |
| 13 | An amended test that ends in `return r + 0;` or `return (int)r;` with `r` always zero | `TestAmendedTestThatOnlyReturnsZeroIsVacuous` |
| 14 | A compiler that ends with 0, says nothing and read nothing, or read a file that no gate for text knows, also under a name in `/proc` | `TestCompilerListsWhatItRead` |
| 15 | `check --only L4-size` with a lane that did not build | `TestSizeNeedsEveryLane` |
| 16 | A test program that ran on one lane only, beside another that was compared | `TestDiffExecNeedsEveryRun` |
| 17 | A runtime file that `scripts/lint-runtimes.sh` does not lint (both `t_os_uart.c`) | `TestLintRuntimesNeedsAnAnswer` |
| 18 | `tartarus doctor` took any output of a tool for its version | `TestToolBanner` |
| 19 | A guard script whose list of inputs is empty | `test-strictness-check.sh`, `test-drift-check.sh` (test 18), `plan-coherence.sh --self-test`, `test-image-tests.sh` |
| 20 | `strictness-check.sh` on `main` took any local tag as its base; a file off `plan_files` and a row off `risks` were free | `test-strictness-check.sh`, sections 2b and l |
| 21 | `shellcheck` did not run and nobody said so | `test-shellcheck.sh`; `card-preflight.sh` runs it at every close |
| 22 | A miss that a gate had noted, beside a list on which nothing was missing | `TestAccountIsExact` |
| 23 | Code in a header of the slice that no test reaches; the coverage now also names the C that only other lanes build | `147_untested_header_code`, `TestReportSaysWhatWasLeftOut` |
| 24 | A test that configures its own sanitizer, so that the report goes to `/dev/null`, or switches it off | `148_sanitizer_hook`, `TestSanitizerHookIsTheSlices`, `TestScanSuppressions` |
| 25 | `tartarus adopt`: a `test_cmd` that builds the program anew, runs none, or throws its output and status away | `TestAdoptShowsThatTheSanitizedProgramRan` |
| 26 | A 16-bit compile error taken for "too large", because the name of a file or symbol holds `segment` | `TestDOS16FallbackRule` |
| 27 | A test that is expected to end with 1, which is how a failed test ends | `TestTestPrograms` |
| 28 | Events that a helper in a header should send, and that no run sent | `TestEventsOfAHeaderCount` |
| 29 | CBMC's "successful" without one property listed for a file that it was given. The runtime's files count, so a proof with no property of the slice still passes (CP 9.13m) | `TestProofNamesItsProgram` |
| 30 | A brownfield slice whose lock holds no event, on which no lane recorded one either | `TestSilentLockFailsWithoutALane` |
| 31 | `check --fast` passed and did not say in `not_run` that Layers 2 to 5 did not run | `TestReportSaysWhatWasLeftOut` |

Rows 22 to 31 are from the second review of the card, which attacked it with 40 slices. Three of its ways are still
open and have a card: a proof that assumes the impossible, calls nothing or holds no property of the slice (CP 9.13m), `_Pragma` (closed in CP 9.13l: `154_pragma_operator`),
and a leak count written into `.tartarus-adopted.json` by hand (v0.4.1, m0).

## Proposal

Andrew agreed (2026-12-22): item 1 and 3 are CP 9.13l, item 2 is CP 9.13m, item 4 is CP 9.13h, item 5 and the
small rows are CP 9.13i.

1. **Harnesses made by the tool.** `internal/hotproof` already writes one: `L5-cbmc` calls every
   exported function that takes only numbers with any value, but only for a slice that uses
   `t_hot_assert`. Run it for every slice. The slice above then fails without its author doing
   anything, and the fix is the bounds check that it lacks. This is the cheapest large step to
   "mediocre agents write good C": the tool asks the question the author forgot.
2. **Reach** (also in [core-contract-holes](core-contract-holes-2026-12-22.md)): an exported
   function that no harness calls, and a harness that ends before its last line for every input, are
   not a pass. v0.4.1 plans this as the vacuity gate; the simple half fits CP 9.13h.
3. **Say what was proved.** `L5-cbmc` names the number of functions proved for all inputs, for the
   tests' values only, and not at all. One line, today.
4. **Markers:** whole lines only, the last one counts, and a random token as on the kernel lanes.
5. **A required gate that was skipped** is listed at the top of the report, with its reason.

Every core needs a look before item 1 is switched on, because a precondition that only a comment
states will fail.

## What generated harnesses find in today's cores

Tried on the 51 exported functions in 11 cores that take only values (numbers, or a small struct
passed whole); the calls into the operating system were left out. One proof each, with
the flags of `L5-cbmc`:

| Result | Functions |
| :- | -: |
| proved for every input | 42 |
| stop at an assertion that states the caller's duty (a shift of 64 bits, a division by zero) | 6 |
| a duty that nothing states: `t_threads_next` adds 1 to a number that may be the largest | 1 |
| no answer: 60 s (`t_f64_div_ref`), or a loop longer than the 40 steps tried (`t_f64_mul_ref`) | 2 |

So the check would cost little here, and a report must tell the second row from a bug: an
assertion at the start of a function about its own parameters is a promise asked of the caller, and is listed, not
failed. **The limit is pointers.** Of the 397 exported functions 64 take only values and 10 take
nothing. A pointer to one number that the function fills (28 functions take no other pointer) is as easy: any object, or NULL. The other
295 need more: a buffer with its length, or an object that its own `init` has
made. Those stay with hand-written harnesses and the reach check until contracts arrive in v0.5.0.

**Since CP 9.13l** these programs run for every slice; what they prove of each exported function of our cores,
with the reason where they do not, is in [function-proofs-2026-12-24](function-proofs-2026-12-24.md).
