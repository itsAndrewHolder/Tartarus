# Holes in guards we trust (2026-12-22)

Two reviews looked for checks that pass although their tool failed, found nothing to read, or
compared nothing; a third checked their rows. **CP 9.13h closed the 17 rows, the 7 script rows and
the first two runtime rows** (row 1 was already closed in CP 9.13f); the last column names the test
that fails without the repair. No core changed its verdict. "Run" means the hole was shown by
running our code on a small input; "read" means the lines were read and say so.

## The gates

| # | Where | What passed unnoticed | Shown by | Who else would see it | Fails without the repair |
| :- | :- | :- | :- | :- | :- |
| 1 | `tools/tartarus-lint/src/main.cpp`: the result of `Tool.run` is dropped | A file that does not compile gives an empty list of findings and exit 0 (findings made before the error are kept) | run | The compilers, for that file; nobody for the lint's own rules | `TestLintFaultIsAFinding` (CP 9.13f), `TestLayer1ToolsMustAnswer` |
| 2 | `ParseCppcheckXMLForSlice` (`internal/diag/diag.go`) with `L1-cppcheck-misra` | Exit 0 without the XML result, as when an addon dies: no finding, no error | run (parser), read (gate) | Partly the lint and clang-tidy | `TestCppcheckWithoutResultFails`, `TestCppcheckAnswerMustBeWhole` |
| 3 | `testFileLooksNonVacuous` (`internal/gates/layer0.go`) | On a greenfield slice, an amended test that is only `int result = 0; return result;` counts as a test | run | Nobody, if the test still calls every function | `TestAmendedTestThatOnlyReturnsZeroIsVacuous` |
| 4 | `RunDiffExec` (`internal/gates/diff.go`) | One trace "compared with nothing" is a pass, and two empty traces agree; the `-O0` builds record no trace at all | read | A lane that fails by itself | `TestDiffExecTracesEveryHostedLane`, `TestDiffExecLoneTraceIsNoPass` |
| 5 | `BuildRatchetBaseline` (`internal/contract/ratchet.go`) | On brownfield code a timeout of the lint, cppcheck or clang-tidy is stored as old debt, and later runs turn that gate to pass | read | Nobody | `TestRatchetRefusesToolFailure`, `TestKilledToolIsNoStaticFinding` |
| 6 | Brownfield baseline (`internal/gates/layer0.go`, `verify.go`) | A legacy program that emits no event is accepted, and the comparison with it is left out | read | An oracle, if one is configured | `TestBrownfieldSilentBaselineFails` |
| 7 | `adopt-gcc-analyzer` (`internal/gates/adopted.go`) | The analyzer is killed or times out: the gate passes with the findings it had, perhaps none | read | Sanitizers, on the paths that run | `TestAdoptAnalyzerKilledFails` |
| 8 | `runL4GCCAnalyzer` (`internal/gates/layer4.go`) | On GNU tiers, every analyzer warning except four kinds, when GCC exits 0 | read | MSan and others, on the paths that run | `TestGCCAnalyzerEveryWarningCounts` |
| 9 | `ParseLSanLeakCount` (`internal/gates/adopted.go`) | Two leak reports, of 1 and of 100 blocks, count as 1, so a stored debt of 1 hides the 100 | run | Nobody | `TestLSanCountsEveryReport` |
| 10 | `audit.Build` (`internal/audit/gcs.go`) | A gate that failed because its tool failed, and said so in a finding, is evidence if the rule's name does not end in one of five words (`T-CLANG-TIDY` for a timeout) | read | The check itself still fails | `TestGCSToolFaultByClassIsNoEvidence` |
| 11 | `audit --gcs --report` | A saved report that was cut at `--max-diagnostics` is accepted, although it says that it was cut | read | A live audit | `TestAuditRefusesTruncatedReport` |
| 12 | `LoadReview` (`internal/contract/review.go`) | A review attestation with empty evidence | read | Nobody; writing one is refused, reading is not | `TestLoadReviewRefusesEmptyEvidence` |
| 13 | `buildSummaries` (`tools/tartarus-lint/src/concurrency.cpp`) | A lock taken more than eight calls deep; the lint stops without saying so. The thread rules (`checks_threads.cpp`) had the same limit | read | TSan, on the paths that run | `TestNegativeFixturesE2E/135_lock_depth` and `/142_c11_init_depth` |
| 14 | `runLockOrderMerge` (`internal/gates/lockorder.go`) | No lock-order file at all is an empty, clean result | run | TSan, on the paths that run | `TestLintMergeNeedsAFileForEverySource` |
| 15 | `scanKernelFloat` (`internal/gates/kernel_float.go`) | `1e3`, `.5`, `2.` and `0x1p4` are not seen as floating point; `1.5` is | run | The compiler flag, unless the value is folded away | `TestScanKernelFloatForms` |
| 16 | `redPhaseProgram` (`internal/gates/layer0.go`) | A stub test that never started counts as a failing test | read | Layer 4, when the program still does not start | `TestRedPhaseProgramThatNeverStarted` |
| 17 | `buildFaultClass` (`internal/gates/faultclass.go`) | A negative probe that must not compile is "caught" when the compiler is missing | read | The normal build, when the compiler is always missing | `TestBuildThatNeverRanIsNoCompileFault` |

Two more were not confirmed on that day. Both were real and are closed too: the stack merge with a
missing file (`internal/gates/stackgraph.go`; `TestLintMergeNeedsAFileForEverySource`), and the
filter that took any word in a header for an exported function (`internal/diag/diag.go`;
`TestOnlyADeclarationIsAnExport`).

### Found by the reviews of the repair (2026-12-23)

One review attacked the new account with commands, another the last repairs and the guard script. What
they got through is closed in the same card:

| What passed unnoticed | Fails without the repair |
| :- | :- |
| Text in a file that no manifest list names (a private header, an included `.c`): a suppression, inline assembly, `tartarus_u64opt.h`; also an `#include` written with a comment, a spliced line, a digraph, a vertical tab, a byte order mark or a macro | `TestLayer1ReadsEveryTextOfTheSlice`, `TestIncludesOf` |
| Inline assembly in a generated header, a proof harness, a benchmark or a spill program of a Tier 0 slice | `TestLayer1ReadsEveryTextOfTheSlice` |
| A static check whose `when` fits no lane, and every one of a `foreign_quarantine` slice | `TestStaticCheckNeedsALane`; the manifest refuses the second |
| A stored result, or a whole report, in which a planned gate is missing, was skipped or has another account | `TestEveryReportNeedsAccounts`, `TestEveryGateHasAPlanOrIsListed`, `TestCleanSliceOfEveryTier` |
| A second list or a second name in `docs/gates-without-account.json` that only Go reads, a list that moved, and a gate that left the list and came back, also through a merge | `test-strictness-check.sh`, kind h |
| The first repair of `strictness-check.sh` compared `main` with the last release only: a gain made since then could be taken back, and the signer's key was the old one | the same, section 2b |
| `scripts/lint-runtimes.sh`: `null`, another file's answer, exit 1 without a finding, and a Cppcheck answer that could not be read | `TestLintRuntimesNeedsAnAnswer` |

## The same question for our scripts

| Where | What passed unnoticed | Shown by | Fails without the repair |
| :- | :- | :- | :- |
| `scripts/plan-coherence.sh`, the register check | Without the key `releases` in `docs/bug-classes.json`, jq fails, the pipe hides it, and no class is checked: "pass" | run | `plan-coherence.sh --self-test`, cases `no-releases` to `broken-row` (every key of the register, `risks`, `stale_phrases` and `release_tokens` too) |
| `scripts/plan-coherence.sh`, the plan files | Without the key `plan_files` the loop reads nothing: "pass" | run | the same, cases `no-plan_files` and `empty-plan-files` |
| `internal/e2e/affected.json` | A change of `testdata/misra25/expect.json` does not select `TestCWEClaimFixturesPinned`, which reads it | run | `TestAffectedPinnedFixtures` |
| `scripts/strictness-check.sh` | On `main` the default base is `HEAD`, so a committed loosening is not in the difference | read | `test-strictness-check.sh`, the cases on `main` |
| `scripts/lint-runtimes.sh` | A listed runtime file that gives no output is passed over | read | `TestLintRuntimesNeedsAnAnswer` |
| `scripts/checkpoint-close.sh` | `docs/path.md` that could not be written again does not stop the close (the next drift check does) | read | `test-checkpoint-close.sh`, test 13b |
| `assertHasDiag` (`internal/e2e/e2e_test.go`) | A fixture passes when its rule fires on another file or line than the planted one; five fixtures check the place | read | `TestPlantedSites`; the function is gone, `assertFinding` wants the file, the line and the text |

## The runtimes under the verdicts

Read on the same day: what in `arch/` and `include/` could turn a failing test into a pass. The
first row was run on the image, the others were checked in the code. CP 9.13h closed the first two
(`138_dos_halt_canary`; `139_tsan_failed_cas` and `140_tsan_plain_atomic`); the others are open.

| Where | What happens | Weight |
| :- | :- | :- |
| `arch/dos/t_os_uart.c`, `t_rt_halt` | A DOS program that ends through `t_os_halt` leaves before the canaries are looked at. A copy of `testdata/os_bare_ok` that overwrites the canary passes `L2-dos`; the same write followed by a return from `main` is caught | **run**; a missed overwrite |
| `arch/linux/san/t_atomic_tsan.c` | A compare-and-swap that fails still tells ThreadSanitizer "released", and a relaxed access tells it nothing. A race behind either is not reported | a missed race |
| `arch/leon3/crt0.S`, `_trap_win_ovf` | The window-overflow handler compares and returns without restoring the condition codes, so a program that compares, saves a window and then branches can take the wrong way. Compilers rarely order it so | wrong run, rare |
| `arch/leon3/leon3.ld`, `crt0.S` | The trap stack lies below the stack limit, so an overflow while a trap is being reported replaces the first report with "stack overflow". One frame larger than the rest of the stack is not seen at all; for a slice's own code the stack budget refuses it first, for a test nothing does | a wrong report; a missed overflow in tests |
| `include/tartarus_runtime_verify.c` | In a proof, a path that reaches `t_rt_trap` or `t_rt_report_site` ends silently. `t_assert` does fail there | a proof may leave out a trap |
| `include/tartarus_sync_pthreads.c` | Unlocking a mutex that is not locked passes on the Linux lanes and stops the program on the others | lanes differ |
| `include/tartarus_rt_assert.c` | A `T_DIFF` tag over 441 bytes is cut on Linux and printed whole on DOS and LEON3 | false alarm |
| `t_rt_halt` on DOS and LEON3 | A negative code prints as a large unsigned number; today only 0 to 255 arrive | none yet |

Home: the first two rows are of the kind of CP 9.13h; the rest fits CP 13.20, which reads every
runtime anyway. The condition codes are two instructions and need a failing example in `.S` first.

## Three causes

1. **Silence is taken for "nothing found"** (rows 1, 2, 4, 6, 7, 14 and most scripts). A check has
   to ask first whether its tool ran to its end, and on how much.
2. **A failure of the tool is filed as something else** (rows 5, 10, 16, 17): as old debt, as
   evidence, as the failure that was wanted.
3. **The check itself says too little** (rows 3, 8, 9, 11, 12, 13, 15): each needs its own fix.

## The cards: CP 9.13h and 9.13i

Andrew chose two cards before 9.14 (2026-12-22): 9.13h closes the rows above and moves Layer 1, 9.13i moves every other gate, lane, proof and script. The proposal they came from:

- Every row of both tables gets its failing example first, then the fix.
- A gate result says how many inputs were eligible, how many ran and, for a comparison, how many
  pairs were compared. Zero is a failure only where something was eligible. A lane or gate that a
  slice cannot use stays a skip with its reason, as today: every freestanding core skips
  `L3-sparc64-user`, and `t_arena` skips the kernel lanes.
- `L4-diff-exec` compares the `-O0` builds. Their runs exist; their traces are not read today.
- Every tool wrapper is fed a program that exits 0 and prints nothing, one that is killed, and one
  that prints rubbish. None may pass, unless silence is the tool's way to say "no error"
  (a compiler's syntax check). A new wrapper joins by standing in the table that runs it.

- An exported function that no proof reaches, an empty harness and a forged exit marker are the same
  kind; they are listed in [verdict-integrity](verdict-integrity-2026-12-22.md) and
  [core-contract-holes](core-contract-holes-2026-12-22.md).

### How: four ways compared

| Way | Catches | Misses | Cost |
| :- | :- | :- | :- |
| **Evidence:** a list of what must be looked at is made before the tool runs, and the result must account for each entry | nearly every row of both tables | what a lint rule misreads (float literals, a declaration that is only a name, the eight rounds) | counting; more code in every wrapper |
| **Typed result:** a pass cannot be built in Go without the ended process and that account | a tool that never started, was killed, or failed with its error dropped | a tool that ran on the wrong files | almost none at run time |
| **Canary:** a planted fault beside the real input, each run | a tool that answers "fine" to everything | a tool that skips the real input only | one more run per tool |
| **Second parser** for the output | lost warnings, half a file | a perfect report about the wrong files | much code |

Recommendation: the first two as one mechanism. The canary exists already as the negative probes
and the fixtures; run it when the image changes, not on every check. No second parser: a strict
one that must use up all its input does the same.

1. The plan comes from the manifest and the sources, never from the results: files, lanes,
   programs, pairs, properties. An account with the right count but another file is refused.
2. Only the plan can say that nothing was eligible, with its reason. A wrapper cannot.
3. A stored pass keeps its account, and a replay checks it against today's plan. Without an
   account it is a miss, so a fresh run.
4. Gates move over one family at a time. A table lists those that have not, and it only shrinks;
   a new gate cannot enter it.

The three misread rules get their own fixes, since no account of work shows them. The first step
(the plan, the type, the process record, the Layer 1 wrappers) is one card; the lanes, the
proofs and the scripts can follow in the cards that touch them, or as a second one.

Why now: every later card adds gates and lanes, and would copy the pattern. Against it: one more
card before `t_ctx`; the cores are covered by other gates today.

## Where a first-time author gets stuck

From a second review, for the write-loop work (`docs/v0.4.1/draft.md`, m6). The first was tried, the others are read from the code.

| What happens | Better |
| :- | :- |
| A new slice has no lock yet. `check --phase verify` says so, but its hint offers `tartarus amend` | A rule of its own that names `check --phase contract` |
| The hint of `T-L4-GCC-O2` recommends `memcpy(&v, u8_ptr, sizeof(v))`; `T-M25-R21-15` refuses that line | Recommend the byte reads that `T-L4-TYSAN`'s example shows |
| The contract phase locks a header and a test that Layer 1 has not seen; the first finding in them costs an amendment | Run Layer 1 before the lock is written ("pre-lock L1 preview", today later than v0.6.0). The review names it the change that would save the most failed rounds |
| The example of `T-L1-PROVENANCE-STAMP` shows `schema=1`; `tartarus init` writes `schema=2` slices | Show the stamp for the slice at hand |
