# CP 9.13b: what repeated work cost, before and after

Measured on one machine (16 CPUs, 12 of them the build island; 27 GiB usable
memory; power-saver profile) on 2026-12-21 and 2026-12-22. "Before" is commit
`0d3fd11` (CP 9.13a), "after" is the tree of CP 9.13b, each in its own clone.
Each column is one run of four steps in this order on one fresh gate cache:
two single checks without the cache, the slices step of the preflight, `make
dogfood`, the whole E2E suite with 3 sandboxes. Short compile jobs ran beside
part of both columns. The same suite at `0d3fd11` took 980 s in `card-verify.sh`
and 899 s in the trailing run, so 876 s is a fair "before". One test of the
"before" run, `TestCppcheckMisraRekeyE2E`, failed by chance and is fixed: the
random name of its temporary directory held the digits it searches for.

**The change.** A check, the preflight, dogfood and each E2E sandbox now have one
size: 4 CPUs and 4352 MiB on this machine. Before, a check and dogfood had
6 CPUs and 6.6 GiB, and an E2E sandbox 4 CPUs and 4.4 GiB. The size is in every
gate key, so nothing the first two passed could be reused by the third. The
memory is now a whole number of 256 MiB steps, because the kernel's total moves
by a few pages at each boot.

## Wall time and reused gates

| Step | Before | After |
| :- | -: | -: |
| One full check of `t_os`, alone, no cache | 90 s | 105 s |
| One full check of `t_vec`, alone, no cache | 24 s | 27 s |
| Preflight, Layer 1 of 32 slices | 84 s | 58 s |
| Preflight, Layer 3 of 32 slices | 202 s, 128 checks | 146 s, 64 checks |
| Dogfood | 303 s | 238 s |
| Dogfood, gates reused | 288 of 937 | 288 of 937 |
| E2E suite | 876 s | 646 s |
| E2E suite, gates reused | 825 of 9067 | 954 of 9183 |
| **Slices, dogfood and E2E together** | **1465 s** | **1088 s** |

## Core slices inside the E2E run

Gates reused of gates reported, over all checks of that slice in the run.

| Slice | Checks | Before | After |
| :- | -: | -: | -: |
| `t_cscan` | 1 | 0 of 29 | 29 of 29 |
| `t_diff` | 2 | 13 of 58 | 13 of 58 |
| `t_json` | 1 | 0 of 29 | 29 of 29 |
| `t_lock` | 1 | 0 of 29 | 29 of 29 |
| `t_os` | 7 | 0 of 70 | 0 of 70 |
| `t_spill` | 1 | 0 of 29 | 15 of 29 |
| `t_threads` | 3 | 19 of 90 | 19 of 90 |
| all | 16 | 32 of 334 | 134 of 334 |

`t_cscan`, `t_json`, `t_lock` and `t_spill` are checked with the bytes and the
lock dogfood checked. The rows of the other three are other bytes:
changed copies of `t_os`, a copy of `t_threads` with a new lock, and the
negative fixtures `65_diff_uninit_res` and `132_thread_create_late`, whose
slices carry the names `t_diff` and `t_threads`. `t_spill`
reused 15 of 29 because the result of its Layer 4 was never stored. A layer is
stored only when every skip in it is on a list of skips that follow from the
manifest alone, and two were missing: "no paged container" (4 paged slices) and
"no win-llp64 variant" (the 8 slices with assembly; the pattern did not allow
the hyphen). So Layer 4 of 12 of the 32 slices ran again on every check,
whatever had passed before. Both are fixed after the run above, which therefore
does not show their effect. Every core slice checked twice on one fresh cache,
after the fix:

| Pass | Wall time | Gates reused |
| :- | -: | -: |
| first | 253 s | 0 of 937 |
| second | 8 s | 937 of 937 |

The reports of the two passes are equal in every gate, size, summary, finding and
paging state; only durations and the "cached" mark differ.

## E2E tests selected for the last ten commits

`make test-e2e-affected` with each commit's parent as the base; both selectors
run on the same checkout.

| Commit | Subject | Before | After |
| :- | :- | -: | -: |
| `0d3fd11` | CP 9.13a: keep each slice's amendment count in its committed | 77 of 77 | 70 of 77 |
| `39dadfb` | CP 9.13: Check Dir 5.3 thread creation against t_threads | 77 of 77 | 77 of 77 |
| `8a7922b` | CP 9.12: build core/t_threads parked pool and lane stack flo | 76 of 76 | 76 of 76 |
| `96171ea` | CP 9.11: add t_os thread primitives, affinity masks and NUMA | 76 of 76 | 76 of 76 |
| `c62dae4` | CP 9.10: add cumulative stack call graph (T-L1-STACK-CALLGRA | 76 of 76 | 76 of 76 |
| `e5c7d36` | docs(ledger): Andrew's signature on L-079 | 76 of 76 | 0 of 76 |
| `eae815e` | docs(v0.4.0): keep CP 9.9's base Verify lines; stage L-079 | 76 of 76 | 0 of 76 |
| `b7a2ce6` | docs(v0.4.0): CP 9.9 Done-when boxes and evidence | 0 of 76 | 0 of 76 |
| `78efde7` | CP 9.9: guard shared paging containers with t_page_shared en | 76 of 76 | 76 of 76 |
| `fb59913` | chore(dev): default local make build to tartarus:dev and aut | 76 of 76 | 76 of 76 |

Before, `internal/gates/closure_gen.go` (written on every Go change) and
`docs/loosening-ledger.json` had no rule, and a path without a rule selects
everything. The commits that still select the whole suite change the Makefile,
the lint tool, `arch/` or `docker/image-budget.json`: every test depends on those.

## L3 lanes per slice in the preflight

All 32 core slices are freestanding. Before, each was asked for four gates; the
runner ran the slice's own 32-bit lane for two of them.

| Asked for | Before | After |
| :- | :- | :- |
| `L3-sparc-leon3` | runs LEON3 | runs LEON3 |
| `L3-sparc-user` | runs LEON3 again, result dropped, "gate does not run for this slice" | not asked |
| `L3-kernel` | runs, or skips a slice without OS calls | the same |
| `L3-sparc64-user` | "skipped (hosted lane: ...)", nothing runs | not asked |

`TestPreflightL3Gates` compares the script's list with the runner's lanes for
every core slice, and for a hosted, a kernel and an undeclared `env`.

## The close itself

`scripts/card-verify.sh`, from the preflight to the last Verify line.

| Step | CP 9.13a | CP 9.13b |
| :- | -: | -: |
| Preflight | 680 s | 402 s |
| `make image` | 13 s | 185 s: Docker compiled the lint tool again, which this card does not change |
| E2E, with the timing test that runs alone | 980 s | 814 s |
| Everything | 1891 s | 1690 s |
