# CP 9.13e: a gate keys on the image files it can open

Design and rules: [gate-keys.md](../../gate-keys.md) §6. This note holds the measurement,
what the traces showed, and what stays as it was.

## A close with a lint-only change, before and after

Measured on one machine (16 CPUs, 12 of them the build island; power-saver profile) on
2026-12-22. "Before" is commit `b8dd124` (CP 9.13d), "after" the tree of CP 9.13e, each in
its own clone with its own image and cache. Each ran `make dogfood` and the whole E2E suite
(without its timing tests, which use no cache) twice on one cache: first with an empty cache,
then after one text in the help of `tools/tartarus-lint` had changed and the image and the
binary were rebuilt. Only the second pass is shown. The unit tests, the lints and the
preflight are not in it; a change to `tools/` selects the whole E2E suite in a close too.

| Pass after the change | Before (CP 9.13d) | After (CP 9.13e) |
| :- | :- | :- |
| `make dogfood`, 32 cores | 195 s, 0 of 937 gates reused | 56 s, 745 of 937 gates reused |
| E2E suite, 570 checks | 767 s, 1,227 of 10,427 gates reused | 725 s, 2,155 of 10,427 gates reused |
| Both | 962 s | 781 s |

The cores gain most: 80% of their gates are reused, and what is left is Layer 1's own half. The
E2E suite gains little, and more keys would not change that. Only a passing invocation is stored,
and most of its checks run a fixture that fails on purpose or exists for that one test: 405 of the
570 checks reuse nothing. "Before", proofs and program runs were already reused (CP 9.13b),
so the 195 s hold no proof that had been done.

The first pass, with every cache empty, took 881 s and 832 s before, 813 s and 874 s after
(the E2E figure of the version before Layer 1 was split). The new keys cost nothing that can be
told from the noise.

## What the traces showed

`TestImageTrace` runs the narrowed invocations of eight slices without their domain and asks
the kernel for every file any process opens. In development the same trace ran on 16 slices
and every invocation.

- The `layer1` half (our own checks) opens Open Watcom and mingw-w64 files on a slice with
  DOS and Windows variants (`t_f64`); the `layer1-tools` half opens neither. The first list, written from the code, did not have them. This is why a list is
  held by a trace, and why the kernel refuses what a list leaves out.
- Layers 2 to 5 open `tartarus-lint` only to ask it questions: which assertions and constants
  the build needs, and which functions are hot. Their results record the answers.
- Taking the DOS disk image off Layer 2's list and Open Watcom off `layer1`'s makes
  `TestImageTrace` fail and name the files (`/opt/tartarus/dos/freedos-boot.img`,
  `/opt/watcom/binl64/wcc` and five more).

## Why Layer 1 is stored in two halves

After the first measurement 173 of the 1534 seconds that tools had run were left, all of them
in Layer 1: clang-tidy 78, cppcheck 60, `tartarus-lint` 24, clang 7. Only `tartarus-lint` had
changed. So the compilers, clang-tidy and cppcheck are an invocation of their own
(`layer1-tools`), and a new `tartarus-lint` leaves it reused. `tartarus amend` still asks for
both halves, and `check --fast` runs or reuses each by itself.

## The audit reads its own log

A test that expects its check to fail cannot see that a compared result differed as well. So
every compared result is written to `gates/audit.jsonl` in the run's cache, and the last step of
`make verify-run` (`scripts/cache-audit-check.sh`) fails if one differs or if none was compared (unless the caller set the rate to 0).
The comparison now holds the traces, the sizes, the lock order and the stack use too, not only
each gate's status: the rest of a check takes them from the stored result.

**At a rate of 100% every reuse was run again: 2,162 compared, none differs.** It took two runs on
one cache, not one. The first ended at 1,884 comparisons, when a test read a line about a busy
sandbox as part of a report (`TestAdoptedFixturesE2E/adopted_newleak`, repaired). The second ran
that test and everything that had not run yet, on the same cache with the same rate, and
`scripts/cache-audit-check.sh` then read the whole log.

## A new rule runs one half of Layer 1 again and nothing else

Before, `internal/diag` wrote defaults into `ruleRegistry` in an `init` function, and
`Report`'s methods looked rules up. Either was enough to put the registry, and with it every
rule, into every gate's code digest. The registry is now complete when it is initialized, and
those lookups are functions that only a whole report calls. The walk then shows that `layer1`
(not `layer1-tools`) is the only invocation that reaches the registry, and that none reaches
`docs/misra/coverage.json`. The text of a rule is in no invocation's key at all.

## What it does not do

- A change to a compiler, a C library, a runtime header or anything else in `base` runs every
  gate again. That is the point of `base`.
- `exec-oracle` and the whole-report entries keep the image's ID. After an image change a
  check therefore starts the runner once, which then reuses the layers.
- One result is stored per narrowed key. Two images whose `tartarus-lint` answers differ and
  that take turns replace each other's entry.
- Program runs and proofs keep their own keys (§5); they also answer when a narrowed gate runs
  again.
- The part table is per file. A change to `clang-20` runs all layers again, also those that
  use only `gcc`.
