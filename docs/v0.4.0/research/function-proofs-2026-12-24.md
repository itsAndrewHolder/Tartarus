# What the proofs say of each exported function (2026-12-24)

CP 9.13l, with the harnesses and the tables of CP 9.13m. `L5-cbmc` calls every exported function that takes only values, nothing, or one object to
fill, in a program of its own: any argument, and any state of the slice's static objects. The
report's line counts the functions in three groups:

- **every input:** the prover finds nothing that fails, for any argument, on every backend;
- **the tests' values only:** a passing proof went through the text of the function, but only with
  what a harness or a test gives it, or with something taken for granted that the reason names;
- **not at all:** no passing proof went through it, or none ended in time.

`skills/tartarus/SKILL.md` ("What the proofs cover") has the words in full, with what the prover's
model leaves out. An assertion at the start of a function that speaks only of its parameters is a
duty of the caller. The last table lists the duties; none is a proof that a caller keeps it.

## What CP 9.13m changed

Since CP 9.13m a function "not at all" fails its slice (`T-L5-UNREACHED`), unless the manifest's
`proof_gaps` names what covers it instead, and a harness that no input brings to the end of its `main`
with 0 as its result, or that checks nothing of the slice, fails too (`T-L5-EMPTY-PROOF`). The gate asks the prover for a run
that gets there; the coverage of lines, which it read before, names a line also when no input reaches
it.

**Both numbers:** all 459 exported functions of our cores are reached by a proof, and 0 have an entry
in `proof_gaps`. Before, 79 were reached by none:

| Core | Functions without a proof before | The harness that reaches them |
| :- | :- | :- |
| `t_diff` | `count_events`, `compare_traces` | `formal_t_diff_count.c`, `formal_t_diff.c`, `formal_t_diff_events.c` |
| `t_f64` | `div`, `div_checked` | `formal_t_f64_div_lane.c`, `formal_t_f64_div_checked.c` |
| `t_host` | `init`, `argc`, `arg`, `getenv`, `out`, `err` | `formal_t_host.c` |
| `t_lock` | `hash_add_entry`, `hash_final` | `formal_t_lock.c` |
| `t_map` | `cap`, `clear`, `u32_cap`, `u32_clear` | `formal_t_map_clear.c`, `formal_t_map_u32_clear.c` |
| `t_os` | `seek`, `unlink`, `sock_listen`, `sock_connect`, `sock_nonblock`, `thread_create`, `numa_node_count` | `formal_t_os_calls.c`, `formal_t_os_threads.c`, `formal_t_os_nodes.c` |
| `t_page` | `pages`, `release`, `secret_init` | `formal_t_page_release.c` |
| `t_pcheck` | `has_safety_comment` | `formal_t_pcheck_safety.c` |
| `t_pool` | the 11 calls of each shared owner, packed and wide | `formal_t_pool_shared.c`, `formal_t_pool_wide_shared.c` |
| `t_prng` | `fill` | `formal_t_prng.c` |
| `t_sb` | `append_u64_dec`, `append_u64_hex` | `formal_t_sb_u64_dec.c`, `formal_t_sb_u64_hex.c` |
| `t_sort` | `perm_i32`, `perm_u32`, `perm_u64` | `formal_t_sort_perm.c` |
| `t_spill` | `encode_u32`, `decode_u32`, `close` | `formal_t_spill.c`, `formal_t_spill_write.c` |
| `t_threads` | `init`, `start`, `join`, `shutdown`, `reinit_after_fork` | `formal_t_threads_life.c` |
| `t_topo` | `node_count`, `edge_count`, `sort_vec` | `formal_t_topo_vec.c` |
| `t_vec` | the 13 calls of the shared owner | `formal_t_vec_shared.c` |

"Reached" is not "proved for every input". What each harness takes, and what it leaves to the tests,
stands in the core's `unverified_boundary`; the largest gaps are these:

- `t_os`: the prover answers for the kernel. The harnesses define the system calls themselves and
  write what the kernel writes; that the real one does the same is the matter of the lane tests.
- `t_pool`, `t_vec`, `t_threads`: one thread. That threads exclude each other is tested under
  `L4-tsan`, and since CP 9.13m by programs that fail when one call of the shared owner lets go of
  its lock too early (26 planted faults, each found).
- `t_f64_div`: every sign and exponent, but written-out patterns of the two significands.
- `t_spill`: the model of the OS keeps no file contents.

A function that can call `exit`, `abort` or another end of the program counts as "the tests' values"
since CP 9.13m, because the prover does not say for which input it ends.

## What CP 9.13m adds to a close

Measured on this computer on 2026-12-25 in the same way as the table of CP 9.13l below: all 32 cores
in full, two at a time, `TARTARUS_FORMAL_TIMEOUT=210`, `TARTARUS_L5_BUDGET_SHARE=28`.

| All 32 cores | Written proofs | The 249 programs for every input | Wall time |
| :- | -: | -: | -: |
| nothing stored, CP 9.13l | 1,451 s | 925 s | 1,347 s |
| nothing stored, CP 9.13m | 2,596 s | 802 s | 1,819 s |
| proofs stored, gate cache new, CP 9.13l | 109 s | 887 s | 713 s |
| proofs stored, gate cache new, CP 9.13m | 181 s | 598 s | 554 s |

- **A close with nothing stored takes 472 s longer (35 %).** 23 harnesses are new, and each proof is
  also asked whether an input reaches its functions and its end.
- **A close with the proofs stored takes 159 s less,** although it has more proofs: a run that ended
  without an answer is remembered. The first such close still had to find some of them out; the next
  one, with every answer known, took 349 s, and 356 s after the last repairs of the gate. With no
  change at all it takes 10 s.
- **The longest single written proof takes 108 s** (`formal_t_list_retire.c`), about half of the limit of
  210 s, which is unchanged.
- **With nothing stored, three cores have no time left for all of their automatic programs:** 65 of 85
  in `t_os`, all 8 in `t_list` and 7 of 18 in `t_f64`. Nine functions then count as "the tests'
  values" and not as "every input" (71 instead of 80), and the report names the reason. No function
  is ever "not at all", and the next check proves the nine, because it finds the written proofs stored.

## How the tables are made

`scripts/function-proofs.sh` prints them from the reports of
`tartarus check core/<slice> --phase verify --only L5-cbmc --json`, and the Verify block of the card
compares its output with this file. The same block counts the exported functions of each core a
second time, with GCC over the headers.

## What CP 9.13l added to a close

Measured on this computer with `TARTARUS_FORMAL_TIMEOUT=210` and
`TARTARUS_L5_BUDGET_SHARE=28`, all 32 cores in full, two at a time:

| All 32 cores | Written proofs | The 249 programs for every input | Wall time |
| :- | -: | -: | -: |
| nothing stored | 1,451 s | 925 s | 1,347 s |
| proofs stored, gate cache new | 109 s | 887 s | 713 s |

The first two columns add up the time of each core's proofs; the wall time has two cores side by
side and all other gates. A core whose inputs did not change is not checked again at all, so this is
what a close pays that changes a gate or the image.

**830 of the 887 s are four cores with a program that has no answer:** `t_f64` 325 s, `t_spill`
218 s, `t_u64` 211 s, `t_os` 76 s. The proof store kept only a run that ended with a proof, so
these ran again; the other 28 cores together needed 57 s. Since CP 9.13m the store keeps "no answer"
as well, with the limit that it was given.

The logs of the programs were at first stored whole. Those of `t_os` alone were 25 MB, more than one
check is sent of a slice's stored proofs (16 MB), so its written proofs ran again each time (179 s
instead of 17 s). A stored program now leaves out the lines of the properties that hold.

## What the programs found

No core gave a wrong answer to a caller that keeps its header. In eleven functions of six cores the
code did not state a duty that the header or the type implies, or stated it only after the first
use:

| Core | Function | Now |
| :- | :- | :- |
| `t_threads` | `t_threads_next` | a generation below 4096 |
| `t_atomic` | `t_atomic_u32_init`, and the relaxed and the releasing store where they are C (DOS and the model) | a word, not NULL |
| `t_spinlock` | `t_spinlock_init` | a lock, not NULL |
| `t_u64` | `t_u64_shl`, `t_u64_shr`, `t_u64_divmod_u32` | a count below 64, a divisor other than 0, a place for the rest: asserted at the start, not after the use |
| `t_rtmath` | `t_bits_get_u32`, `t_bits_set_u32` | the field lies in the word: asserted on the parameters, not on a local |
| `t_f64` | `t_f64_div` | a divisor other than 0: asserted before the two branches |

Five slices that are meant to pass, and one example, failed for some input and were repaired:
`examples/concurrent_counter` stopped the program when `counter_add`, `counter_get` or
`counter_destroy` came before `counter_init` (now `COUNTER_ERR_INIT`), `testdata/lockorder_ok` had
the same shape, `testdata/negprobe_ok` wrapped without a word about it, `testdata/u64_repr_ok` wrote
through NULL, and the bounds of `testdata/stack_ok_freestanding` and `testdata/stack_ok_hosted` were
one step too wide.

## What has no answer

| Function | Counts as | Why | Way out |
| :- | :- | :- | :- |
| `t_u64_divmod_u32`, pair backend | the tests' values | any dividend with any divisor: no answer in 210 s. The written harnesses prove it for every dividend with 3 and with each power of two, for every divisor above the dividend, and for chosen quotients of divisors above 2^31. The native backend is proved whole | a contract for the loop, so that one step is proved for any state (`docs/v0.4.1/details.md`, "Prove the guards", item 8) |
| `t_f64_div_ref` | the tests' values | the loop of the reference division over any two mantissas: no answer in 210 s | the same |
| `t_f64_div`, `t_f64_div_checked`, x87 backend | the tests' values | they call `t_f64_div_ref`. The other backends are proved; on this one the harnesses of CP 9.13m take every sign and exponent and written-out significands | the same |
| `t_spill_open` | the tests' values | divides the limit by any page size and asserts that the product stays below it, for any two numbers: no answer in 210 s. `formal_t_spill.c` proves one geometry, three pages of 2 bytes, and the refused ones | a harness for each page size that callers use |
| `t_os_numa_node_count` | the tests' values | reads the operating system's list of nodes: more memory than one program's share of the sandbox. `formal_t_os_nodes.c` proves short lists: every range "a-b" from node 0 to 3, one of 6 bytes in reads of 1, 2 and 3, and refused ones (CP 9.13m) | a contract for the reading loop, as for `t_u64_divmod_u32` |

No limit was raised for any of them.

<!-- function-proofs -->
| Slice | Exported | Every input | The tests' values only | Not at all |
| :- | -: | -: | -: | -: |
| `t_arena` | 11 | 0 | 11 | 0 |
| `t_atomic` | 23 | 4 | 19 | 0 |
| `t_cscan` | 5 | 4 | 1 | 0 |
| `t_diff` | 4 | 0 | 4 | 0 |
| `t_f64` | 7 | 3 | 4 | 0 |
| `t_fixed` | 10 | 10 | 0 | 0 |
| `t_fmt` | 5 | 5 | 0 | 0 |
| `t_host` | 10 | 1 | 9 | 0 |
| `t_json` | 4 | 2 | 2 | 0 |
| `t_list` | 50 | 8 | 42 | 0 |
| `t_lock` | 6 | 0 | 6 | 0 |
| `t_map` | 20 | 1 | 19 | 0 |
| `t_opt` | 3 | 0 | 3 | 0 |
| `t_os` | 52 | 4 | 48 | 0 |
| `t_page` | 12 | 1 | 11 | 0 |
| `t_page_policy` | 6 | 0 | 6 | 0 |
| `t_page_shared` | 3 | 0 | 3 | 0 |
| `t_pcheck` | 6 | 0 | 6 | 0 |
| `t_pool` | 54 | 8 | 46 | 0 |
| `t_prng` | 5 | 1 | 4 | 0 |
| `t_ring` | 12 | 0 | 12 | 0 |
| `t_rtmath` | 22 | 11 | 11 | 0 |
| `t_sb` | 16 | 0 | 16 | 0 |
| `t_sha256` | 8 | 1 | 7 | 0 |
| `t_sort` | 6 | 0 | 6 | 0 |
| `t_spill` | 6 | 0 | 6 | 0 |
| `t_spinlock` | 8 | 1 | 7 | 0 |
| `t_str` | 28 | 2 | 26 | 0 |
| `t_threads` | 11 | 2 | 9 | 0 |
| `t_topo` | 8 | 1 | 7 | 0 |
| `t_u64` | 11 | 10 | 1 | 0 |
| `t_vec` | 27 | 0 | 27 | 0 |
| **together** | 459 | 80 | 379 | 0 |

| Not proved for every input | Proved | Why |
| :- | :- | :- |
| `t_arena`: `t_arena_add_chunk` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_alloc_aligned` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_alloc_zero` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_alloc` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_init_chain` | the tests' values | it takes more than one pointer |
| `t_arena`: `t_arena_init` | the tests' values | it takes more than one pointer |
| `t_arena`: `t_arena_mark` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_remaining` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_reset` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_rewind` | the tests' values | a points to an object that the function reads |
| `t_arena`: `t_arena_used` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_cas_acqrel` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_exchange_acqrel` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_fetch_add_acqrel` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_fetch_and_acqrel` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_fetch_or_acqrel` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_fetch_sub_acqrel` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_load_acquire` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_model_load_relaxed` | the tests' values | a points to an object that the function reads |
| `t_atomic`: `t_atomic_u32_cas_acqrel` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_exchange_acqrel` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_fence_seqcst` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_fetch_add_acqrel` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_fetch_and_acqrel` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_fetch_or_acqrel` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_fetch_sub_acqrel` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_load_acquire` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_load_relaxed` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_store_relaxed` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_atomic`: `t_atomic_u32_store_release` | the tests' values | its body is assembly, and a proof reads only the C model of it |
| `t_cscan`: `t_cscan_buffer` | the tests' values | buf points to an object that the function reads |
| `t_diff`: `t_diff_compare_traces` | the tests' values | ref_trace points to an object that the function reads |
| `t_diff`: `t_diff_count_events` | the tests' values | buf points to an object that the function reads |
| `t_diff`: `t_diff_next_event` | the tests' values | buf points to an object that the function reads |
| `t_diff`: `t_diff_spans_equal` | the tests' values | a points to an object that the function reads |
| `t_f64`: `t_f64_div_checked` | the tests' values | no answer in the time and memory of a check |
| `t_f64`: `t_f64_div_ref` | the tests' values | no answer in the time and memory of a check |
| `t_f64`: `t_f64_div` | the tests' values | no answer in the time and memory of a check |
| `t_f64`: `t_f64_to_words` | the tests' values | it takes more than one pointer |
| `t_host`: `t_host_arg` | the tests' values | h points to an object that the function reads |
| `t_host`: `t_host_argc` | the tests' values | h points to an object that the function reads |
| `t_host`: `t_host_clock_ns` | the tests' values | every argument holds, but it calls t_os_sys_k_clock_gettime, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_u64_pair.c, t_f64_binary64.c and 28 more) |
| `t_host`: `t_host_err` | the tests' values | data holds an address |
| `t_host`: `t_host_getenv` | the tests' values | h points to an object that the function reads |
| `t_host`: `t_host_init` | the tests' values | argv is an array |
| `t_host`: `t_host_out` | the tests' values | data holds an address |
| `t_host`: `t_host_read_file` | the tests' values | path holds an address |
| `t_host`: `t_host_write_file` | the tests' values | path holds an address |
| `t_json`: `t_json_escape_str` | the tests' values | src points to an object that the function reads |
| `t_json`: `t_json_parse` | the tests' values | p points to an object that the function reads |
| `t_list`: `t_list_first` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_get_copy` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_get_read` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_get_write` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_init` | the tests' values | it takes more than one pointer |
| `t_list`: `t_list_insert_after` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_is_live` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_iter_begin` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_iter_next` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_last` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_len` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_move_to_front` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_next` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_pop_back` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_pop_front` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_prev` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_push_back` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_push_front` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_put` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_release` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_remove` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_first` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_get_copy` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_get_read` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_get_write` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_init` | the tests' values | it takes more than one pointer |
| `t_list`: `t_list_wide_insert_after` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_is_live` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_iter_begin` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_iter_next` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_last` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_len` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_move_to_front` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_next` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_pop_back` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_pop_front` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_prev` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_push_back` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_push_front` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_put` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_release` | the tests' values | l points to an object that the function reads |
| `t_list`: `t_list_wide_remove` | the tests' values | l points to an object that the function reads |
| `t_lock`: `t_lock_digest_equal` | the tests' values | a points to an object that the function reads |
| `t_lock`: `t_lock_hash_add_entry` | the tests' values | h points to an object that the function reads |
| `t_lock`: `t_lock_hash_begin` | the tests' values | manifest_hash points to an object that the function reads |
| `t_lock`: `t_lock_hash_final` | the tests' values | h points to an object that the function reads |
| `t_lock`: `t_lock_is_hex64` | the tests' values | s points to an object that the function reads |
| `t_lock`: `t_lock_verify_json` | the tests' values | json_buf points to an object that the function reads |
| `t_map`: `t_map_cap` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_clear` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_del` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_get` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_hash` | the tests' values | key points to an object that the function reads |
| `t_map`: `t_map_init` | the tests' values | it takes more than one pointer |
| `t_map`: `t_map_iter_begin` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_iter_next` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_len` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_put` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_cap` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_clear` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_del` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_get` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_init` | the tests' values | it takes more than one pointer |
| `t_map`: `t_map_u32_iter_begin` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_iter_next` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_len` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_put` | the tests' values | m points to an object that the function reads |
| `t_opt`: `t_opt_init` | the tests' values | host points to an object that the function reads |
| `t_opt`: `t_opt_next` | the tests' values | st points to an object that the function reads |
| `t_opt`: `t_opt_operand` | the tests' values | st points to an object that the function reads |
| `t_os`: `t_os_addr_pack` | the tests' values | a points to an object that the function reads |
| `t_os`: `t_os_addr_unpack` | the tests' values | k points to an object that the function reads |
| `t_os`: `t_os_addr_v6` | the tests' values | words points to an object that the function reads |
| `t_os`: `t_os_affinity_get` | the tests' values | mask_words points to more than one object, or is kept |
| `t_os`: `t_os_affinity_set` | the tests' values | mask_words points to an object that the function reads |
| `t_os`: `t_os_clock_mono` | the tests' values | every argument holds, but it calls t_os_sys_k_clock_gettime, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_clock_real` | the tests' values | every argument holds, but it calls t_os_sys_k_clock_gettime, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_close` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_cpu_count` | the tests' values | every argument holds, but it calls t_os_sys_k_sched_getaffinity, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_fini` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_flag_take` | the tests' values | flag points to a volatile object |
| `t_os`: `t_os_fp_flags_clear` | the tests' values | every argument holds, but it calls t_os_sys_fp_get, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_fp_flags_get` | the tests' values | every argument holds, but it calls t_os_sys_fp_get, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_fp_ftz_set` | the tests' values | every argument holds, but it calls t_os_sys_fp_get, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_fp_round_get` | the tests' values | every argument holds, but it calls t_os_sys_fp_get, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_fp_round_set` | the tests' values | every argument holds, but it calls t_os_sys_fp_get, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_halt` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_notify` | the tests' values | word points to an object that the function reads |
| `t_os`: `t_os_numa_node_count` | the tests' values | no answer in the time and memory of a check |
| `t_os`: `t_os_numa_node_cpus` | the tests' values | mask_words points to more than one object, or is kept |
| `t_os`: `t_os_open_count` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_open` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_pipe` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_poll` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_raise` | the tests' values | every argument holds, but it calls t_os_sys_k_kill, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_read` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_seek` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_signal_ignore` | the tests' values | every argument holds, but t_os_be_signal reads t_os_sys_sigslot[sig], which another thread or a device can change, and the proof takes it for an ordinary object (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_signal_unwatch` | the tests' values | every argument holds, but t_os_be_signal reads t_os_sys_sigslot[sig], which another thread or a device can change, and the proof takes it for an ordinary object (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_signal_watch` | the tests' values | flag points to a volatile object |
| `t_os`: `t_os_sleep` | the tests' values | every argument holds, but it calls t_os_sys_k_nanosleep, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_sock_accept` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_bind` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_connect` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_error` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_listen` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_nonblock` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_open` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_recv` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_send` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_shutdown` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_temp_open` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_thread_create` | the tests' values | entry holds an address |
| `t_os`: `t_os_thread_join` | the tests' values | th points to an object that the function reads |
| `t_os`: `t_os_thread_set_class` | the tests' values | th points to an object that the function reads |
| `t_os`: `t_os_unlink` | the tests' values | path holds an address |
| `t_os`: `t_os_wait` | the tests' values | word points to an object that the function reads |
| `t_os`: `t_os_write` | the tests' values | os points to an object that the function reads |
| `t_page_policy`: `t_page_policy_degrade` | the tests' values | every argument holds, but it calls t_atomic_u32_store_release, whose body is assembly, and the proof does not see what that does to the slice's objects |
| `t_page_policy`: `t_page_policy_destroy` | the tests' values | every argument holds, but it calls t_atomic_u32_store_release, whose body is assembly, and the proof does not see what that does to the slice's objects |
| `t_page_policy`: `t_page_policy_flags` | the tests' values | every argument holds, but it calls t_atomic_u32_store_release, whose body is assembly, and the proof does not see what that does to the slice's objects |
| `t_page_policy`: `t_page_policy_init` | the tests' values | every argument holds, but it calls t_atomic_u32_store_release, whose body is assembly, and the proof does not see what that does to the slice's objects |
| `t_page_policy`: `t_page_policy_probe` | the tests' values | every argument holds, but it calls t_atomic_u32_store_release, whose body is assembly, and the proof does not see what that does to the slice's objects |
| `t_page_policy`: `t_page_policy_state` | the tests' values | every argument holds, but only in the state that the program starts with |
| `t_page_shared`: `t_page_shared_enter` | the tests' values | guard points to an object that the function reads |
| `t_page_shared`: `t_page_shared_init` | the tests' values | it takes more than one pointer |
| `t_page_shared`: `t_page_shared_leave` | the tests' values | guard points to an object that the function reads |
| `t_page`: `t_page_check_epoch` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_epoch_bump` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_epoch` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_pages` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_pick_victim` | the tests' values | table points to an object that the function reads |
| `t_page`: `t_page_pin` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_release` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_secret_init` | the tests' values | it takes more than one pointer |
| `t_page`: `t_page_space_init` | the tests' values | it takes more than one pointer |
| `t_page`: `t_page_stats` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_unpin` | the tests' values | sp points to an object that the function reads |
| `t_pcheck`: `t_pcheck_check_pp_line` | the tests' values | line points to an object that the function reads |
| `t_pcheck`: `t_pcheck_has_doc_comment_above` | the tests' values | buf points to an object that the function reads |
| `t_pcheck`: `t_pcheck_has_provenance_stamp` | the tests' values | buf points to an object that the function reads |
| `t_pcheck`: `t_pcheck_has_safety_comment` | the tests' values | buf points to an object that the function reads |
| `t_pcheck`: `t_pcheck_parse_stamp` | the tests' values | buf points to an object that the function reads |
| `t_pcheck`: `t_pcheck_scan_file` | the tests' values | buf points to an object that the function reads |
| `t_pool`: `t_pool_alloc` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_free` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_get_copy` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_get_read` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_get_write` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_init` | the tests' values | it takes more than one pointer |
| `t_pool`: `t_pool_is_live` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_iter_begin` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_iter_next` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_live_count` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_put` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_release` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_shared_alloc` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_enter` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_free` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_get_copy` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_init` | the tests' values | it takes more than one pointer |
| `t_pool`: `t_pool_shared_is_live` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_iter_begin` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_iter_next` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_leave` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_live_count` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_put` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_alloc` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_free` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_get_copy` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_get_read` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_get_write` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_init` | the tests' values | it takes more than one pointer |
| `t_pool`: `t_pool_wide_is_live` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_iter_begin` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_iter_next` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_live_count` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_put` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_release` | the tests' values | p points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_alloc` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_enter` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_free` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_get_copy` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_init` | the tests' values | it takes more than one pointer |
| `t_pool`: `t_pool_wide_shared_is_live` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_iter_begin` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_iter_next` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_leave` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_live_count` | the tests' values | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_put` | the tests' values | self points to an object that the function reads |
| `t_prng`: `t_prng_advance` | the tests' values | p points to an object that the function reads |
| `t_prng`: `t_prng_below` | the tests' values | p points to an object that the function reads |
| `t_prng`: `t_prng_fill` | the tests' values | p points to an object that the function reads |
| `t_prng`: `t_prng_u32` | the tests' values | p points to an object that the function reads |
| `t_ring`: `t_ring_capacity` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_commit` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_count` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_elem_size` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_init` | the tests' values | it takes more than one pointer |
| `t_ring`: `t_ring_is_empty` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_is_full` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_peek` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_pop` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_push` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_release` | the tests' values | r points to an object that the function reads |
| `t_ring`: `t_ring_reserve` | the tests' values | r points to an object that the function reads |
| `t_rtmath`: `t_be16_read` | the tests' values | p points to an object that the function reads |
| `t_rtmath`: `t_be16_write` | the tests' values | p points to more than one object, or is kept |
| `t_rtmath`: `t_be32_read` | the tests' values | p points to an object that the function reads |
| `t_rtmath`: `t_be32_write` | the tests' values | p points to more than one object, or is kept |
| `t_rtmath`: `t_f64_sum_lanes` | the tests' values | x points to an object that the function reads |
| `t_rtmath`: `t_f64_sum` | the tests' values | x points to an object that the function reads |
| `t_rtmath`: `t_le16_read` | the tests' values | p points to an object that the function reads |
| `t_rtmath`: `t_le16_write` | the tests' values | p points to more than one object, or is kept |
| `t_rtmath`: `t_le32_read` | the tests' values | p points to an object that the function reads |
| `t_rtmath`: `t_le32_write` | the tests' values | p points to more than one object, or is kept |
| `t_rtmath`: `t_rtmath_vec_add_u32` | the tests' values | dst points to more than one object, or is kept |
| `t_sb`: `t_sb_append_bytes` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_char` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_i32_dec` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_str` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_u32_dec` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_u32_hex` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_u64_dec` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_u64_hex` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_cap` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_clear` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_copy_out` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_init_fixed` | the tests' values | it takes more than one pointer |
| `t_sb`: `t_sb_init_paged` | the tests' values | it takes more than one pointer |
| `t_sb`: `t_sb_len` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_status` | the tests' values | sb points to an object that the function reads |
| `t_sb`: `t_sb_view` | the tests' values | sb points to an object that the function reads |
| `t_sha256`: `t_sha256_equal` | the tests' values | a points to an object that the function reads |
| `t_sha256`: `t_sha256_final` | the tests' values | ctx points to an object that the function reads |
| `t_sha256`: `t_sha256_hash_sched` | the tests' values | data points to an object that the function reads |
| `t_sha256`: `t_sha256_hash` | the tests' values | data points to an object that the function reads |
| `t_sha256`: `t_sha256_to_hex` | the tests' values | digest points to an object that the function reads |
| `t_sha256`: `t_sha256_update_sched` | the tests' values | ctx points to an object that the function reads |
| `t_sha256`: `t_sha256_update` | the tests' values | ctx points to an object that the function reads |
| `t_sort`: `t_sort_is_sorted` | the tests' values | base points to an object that the function reads |
| `t_sort`: `t_sort_perm_i32` | the tests' values | keys points to an object that the function reads |
| `t_sort`: `t_sort_perm_u32` | the tests' values | keys points to an object that the function reads |
| `t_sort`: `t_sort_perm_u64` | the tests' values | keys points to an object that the function reads |
| `t_sort`: `t_sort_records` | the tests' values | base points to more than one object, or is kept |
| `t_sort`: `t_sort_search` | the tests' values | base points to an object that the function reads |
| `t_spill`: `t_spill_close` | the tests' values | s points to an object that the function reads |
| `t_spill`: `t_spill_decode_u32` | the tests' values | src points to an object that the function reads |
| `t_spill`: `t_spill_encode_u32` | the tests' values | dst is handed to t_le32_write, which is in no C source of the slice |
| `t_spill`: `t_spill_open` | the tests' values | no answer in the time and memory of a check |
| `t_spill`: `t_spill_read_bytes` | the tests' values | s points to an object that the function reads |
| `t_spill`: `t_spill_write_bytes` | the tests' values | s points to an object that the function reads |
| `t_spinlock`: `t_spinlock_irq_restore` | the tests' values | it calls t_arch_irq_restore, which has no body in C |
| `t_spinlock`: `t_spinlock_irq_save` | the tests' values | it calls t_arch_irq_disable_save, which has no body in C |
| `t_spinlock`: `t_spinlock_lock_irq` | the tests' values | lock points to an object that the function reads |
| `t_spinlock`: `t_spinlock_lock` | the tests' values | lock points to an object that the function reads |
| `t_spinlock`: `t_spinlock_trylock` | the tests' values | lock points to an object that the function reads |
| `t_spinlock`: `t_spinlock_unlock_irq` | the tests' values | lock points to an object that the function reads |
| `t_spinlock`: `t_spinlock_unlock` | the tests' values | lock points to an object that the function reads |
| `t_str`: `t_str_cmp` | the tests' values | a holds an address |
| `t_str`: `t_str_cur_init` | the tests' values | v holds an address |
| `t_str`: `t_str_cur_peek_u8` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_pos` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_read_be16` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_read_be32` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_read_bytes` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_read_le16` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_read_le32` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_read_u8` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_remaining` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_cur_skip` | the tests' values | c points to an object that the function reads |
| `t_str`: `t_str_ends_with` | the tests' values | v holds an address |
| `t_str`: `t_str_eq` | the tests' values | a holds an address |
| `t_str`: `t_str_find_byte` | the tests' values | v holds an address |
| `t_str`: `t_str_find` | the tests' values | hay holds an address |
| `t_str`: `t_str_from_cstr` | the tests' values | s points to an object that the function reads |
| `t_str`: `t_str_parse_i32` | the tests' values | v holds an address |
| `t_str`: `t_str_parse_u32` | the tests' values | v holds an address |
| `t_str`: `t_str_parse_u64` | the tests' values | v holds an address |
| `t_str`: `t_str_slice` | the tests' values | v holds an address |
| `t_str`: `t_str_split_init` | the tests' values | v holds an address |
| `t_str`: `t_str_split_next` | the tests' values | sp points to an object that the function reads |
| `t_str`: `t_str_starts_with` | the tests' values | v holds an address |
| `t_str`: `t_str_trim` | the tests' values | v holds an address |
| `t_str`: `t_str_view` | the tests' values | ptr points to an object that the function reads |
| `t_threads`: `t_threads_consume` | the tests' values | slot points to an object that the function reads |
| `t_threads`: `t_threads_init` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_join` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_pick` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_reinit_after_fork` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_reserve` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_route` | the tests' values | cfg points to an object that the function reads |
| `t_threads`: `t_threads_shutdown` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_start` | the tests' values | pool points to an object that the function reads |
| `t_topo`: `t_topo_add_edge` | the tests' values | g points to an object that the function reads |
| `t_topo`: `t_topo_add_node` | the tests' values | g points to an object that the function reads |
| `t_topo`: `t_topo_edge_count` | the tests' values | g points to an object that the function reads |
| `t_topo`: `t_topo_init` | the tests' values | buf points to an object that the function reads |
| `t_topo`: `t_topo_node_count` | the tests' values | g points to an object that the function reads |
| `t_topo`: `t_topo_sort_vec` | the tests' values | g points to an object that the function reads |
| `t_topo`: `t_topo_sort` | the tests' values | g points to an object that the function reads |
| `t_u64`: `t_u64_divmod_u32` | the tests' values | no answer in the time and memory of a check |
| `t_vec`: `t_vec_cap` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_clear` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_get` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_init` | the tests' values | it takes more than one pointer |
| `t_vec`: `t_vec_iter_begin` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_iter_next` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_len` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_pin_read` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_pin_write` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_pop` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_push` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_reserve` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_set` | the tests' values | v points to an object that the function reads |
| `t_vec`: `t_vec_shared_cap` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_clear` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_enter` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_get` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_init` | the tests' values | it takes more than one pointer |
| `t_vec`: `t_vec_shared_iter_begin` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_iter_next` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_leave` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_len` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_pop` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_push` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_reserve` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_set` | the tests' values | self points to an object that the function reads |
| `t_vec`: `t_vec_unpin` | the tests' values | v points to an object that the function reads |

| Duty of the caller | Condition | Where |
| :- | :- | :- |
| `t_atomic`: `t_atomic_model_store_relaxed` | `a != NULL` | `t_atomic_model.c:16` |
| `t_atomic`: `t_atomic_model_store_release` | `a != NULL` | `t_atomic_model.c:24` |
| `t_atomic`: `t_atomic_u32_init` | `a != NULL` | `t_atomic.c:6` |
| `t_cscan`: `t_cscan_classify_flags` | `(is_cpp_ext == T_FALSE) \|\| (is_cpp_ext == T_TRUE)` | `t_cscan_classify.c:14` |
| `t_rtmath`: `t_bits_get_u32` | `(width <= (t_u32)32U) && (width != (t_u32)0U) && (lsb <= ((t_u32)32U - width))` | `t_rtmath.c:140` |
| `t_rtmath`: `t_bits_set_u32` | `(width <= (t_u32)32U) && (width != (t_u32)0U) && (lsb <= ((t_u32)32U - width))` | `t_rtmath.c:154` |
| `t_spinlock`: `t_spinlock_init` | `lock != NULL` | `t_spinlock.c:7` |
| `t_threads`: `t_threads_next` | `generation < 4096U` | `t_threads.c:61` |
| `t_u64`: `t_u64_shl` | `n < (t_u32)64U` | `t_u64_pair.c:135` |
| `t_u64`: `t_u64_shr` | `n < (t_u32)64U` | `t_u64_pair.c:161` |

No slice names something else in place of a proof (`proof_gaps`): 0 entries.
