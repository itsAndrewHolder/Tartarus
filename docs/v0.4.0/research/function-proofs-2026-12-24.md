# What the proofs say of each exported function (2026-12-24)

CP 9.13l. `L5-cbmc` calls every exported function that takes only values, nothing, or one object to
fill, in a program of its own: any argument, and any state of the slice's static objects. The
report's line counts the functions in three groups:

- **every input:** the prover finds nothing that fails, for any argument, on every backend;
- **the tests' values only:** a passing proof went through the text of the function, but only with
  what a harness or a test gives it, or with something taken for granted that the reason names;
- **not at all:** no passing proof went through it, or none ended in time.

`skills/tartarus/SKILL.md` ("What the proofs cover") has the words in full, with what the prover's
model leaves out. An assertion at the start of a function that speaks only of its parameters is a
duty of the caller. The last table lists the duties; none is a proof that a caller keeps it.

## How the tables are made

`scripts/function-proofs.sh` prints them from the reports of
`tartarus check core/<slice> --phase verify --only L5-cbmc --json`, and the Verify block of the card
compares its output with this file. The same block counts the exported functions of each core a
second time, with GCC over the headers.

## What it adds to a close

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
218 s, `t_u64` 211 s, `t_os` 76 s. The proof store keeps only a run that ended with a proof, so
these run again; the other 28 cores together need 57 s. The way out is in the card of CP 9.13m: keep
"no answer" as well, with the limit that it was given.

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
| `t_f64_div`, `t_f64_div_checked`, x87 backend | not at all | they call `t_f64_div_ref`. The other backends are proved | a harness (CP 9.13m), then the same |
| `t_spill_open` | the tests' values | divides the limit by any page size and asserts that the product stays below it, for any two numbers: no answer in 210 s | a harness for each page size that callers use (CP 9.13m) |
| `t_os_numa_node_count` | not at all | reads the operating system's list of nodes: more memory than one program's share of the sandbox | a harness with a short list (CP 9.13m) |

No limit was raised for any of them.

<!-- function-proofs -->
| Slice | Exported | Every input | The tests' values only | Not at all |
| :- | -: | -: | -: | -: |
| `t_arena` | 11 | 0 | 11 | 0 |
| `t_atomic` | 23 | 4 | 19 | 0 |
| `t_cscan` | 5 | 4 | 1 | 0 |
| `t_diff` | 4 | 0 | 2 | 2 |
| `t_f64` | 7 | 3 | 2 | 2 |
| `t_fixed` | 10 | 10 | 0 | 0 |
| `t_fmt` | 5 | 5 | 0 | 0 |
| `t_host` | 10 | 1 | 3 | 6 |
| `t_json` | 4 | 2 | 2 | 0 |
| `t_list` | 50 | 8 | 42 | 0 |
| `t_lock` | 6 | 0 | 4 | 2 |
| `t_map` | 20 | 1 | 15 | 4 |
| `t_opt` | 3 | 0 | 3 | 0 |
| `t_os` | 52 | 4 | 41 | 7 |
| `t_page` | 12 | 1 | 8 | 3 |
| `t_page_policy` | 6 | 0 | 6 | 0 |
| `t_page_shared` | 3 | 0 | 3 | 0 |
| `t_pcheck` | 6 | 0 | 5 | 1 |
| `t_pool` | 54 | 8 | 24 | 22 |
| `t_prng` | 5 | 1 | 3 | 1 |
| `t_ring` | 12 | 0 | 12 | 0 |
| `t_rtmath` | 22 | 11 | 11 | 0 |
| `t_sb` | 16 | 0 | 14 | 2 |
| `t_sha256` | 8 | 1 | 7 | 0 |
| `t_sort` | 6 | 0 | 3 | 3 |
| `t_spill` | 6 | 0 | 3 | 3 |
| `t_spinlock` | 8 | 1 | 7 | 0 |
| `t_str` | 28 | 2 | 26 | 0 |
| `t_threads` | 11 | 2 | 4 | 5 |
| `t_topo` | 8 | 1 | 4 | 3 |
| `t_u64` | 11 | 10 | 1 | 0 |
| `t_vec` | 27 | 0 | 14 | 13 |
| **together** | 459 | 80 | 300 | 79 |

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
| `t_diff`: `t_diff_compare_traces` | nothing | ref_trace points to an object that the function reads |
| `t_diff`: `t_diff_count_events` | nothing | buf points to an object that the function reads |
| `t_diff`: `t_diff_next_event` | the tests' values | buf points to an object that the function reads |
| `t_diff`: `t_diff_spans_equal` | the tests' values | a points to an object that the function reads |
| `t_f64`: `t_f64_div_checked` | nothing | no answer in the time and memory of a check |
| `t_f64`: `t_f64_div_ref` | the tests' values | no answer in the time and memory of a check |
| `t_f64`: `t_f64_div` | nothing | no answer in the time and memory of a check |
| `t_f64`: `t_f64_to_words` | the tests' values | it takes more than one pointer |
| `t_host`: `t_host_arg` | nothing | h points to an object that the function reads |
| `t_host`: `t_host_argc` | nothing | h points to an object that the function reads |
| `t_host`: `t_host_clock_ns` | the tests' values | every argument holds, but it calls t_os_sys_k_clock_gettime, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_u64_pair.c, t_f64_binary64.c and 28 more) |
| `t_host`: `t_host_err` | nothing | data holds an address |
| `t_host`: `t_host_getenv` | nothing | h points to an object that the function reads |
| `t_host`: `t_host_init` | nothing | argv is an array |
| `t_host`: `t_host_out` | nothing | data holds an address |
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
| `t_lock`: `t_lock_hash_add_entry` | nothing | h points to an object that the function reads |
| `t_lock`: `t_lock_hash_begin` | the tests' values | manifest_hash points to an object that the function reads |
| `t_lock`: `t_lock_hash_final` | nothing | h points to an object that the function reads |
| `t_lock`: `t_lock_is_hex64` | the tests' values | s points to an object that the function reads |
| `t_lock`: `t_lock_verify_json` | the tests' values | json_buf points to an object that the function reads |
| `t_map`: `t_map_cap` | nothing | m points to an object that the function reads |
| `t_map`: `t_map_clear` | nothing | m points to an object that the function reads |
| `t_map`: `t_map_del` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_get` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_hash` | the tests' values | key points to an object that the function reads |
| `t_map`: `t_map_init` | the tests' values | it takes more than one pointer |
| `t_map`: `t_map_iter_begin` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_iter_next` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_len` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_put` | the tests' values | m points to an object that the function reads |
| `t_map`: `t_map_u32_cap` | nothing | m points to an object that the function reads |
| `t_map`: `t_map_u32_clear` | nothing | m points to an object that the function reads |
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
| `t_os`: `t_os_numa_node_count` | nothing | no answer in the time and memory of a check |
| `t_os`: `t_os_numa_node_cpus` | the tests' values | mask_words points to more than one object, or is kept |
| `t_os`: `t_os_open_count` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_open` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_pipe` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_poll` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_raise` | the tests' values | every argument holds, but it calls t_os_sys_k_kill, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_read` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_seek` | nothing | os points to an object that the function reads |
| `t_os`: `t_os_signal_ignore` | the tests' values | every argument holds, but t_os_be_signal reads t_os_sys_sigslot[sig], which another thread or a device can change, and the proof takes it for an ordinary object (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_signal_unwatch` | the tests' values | every argument holds, but t_os_be_signal reads t_os_sys_sigslot[sig], which another thread or a device can change, and the proof takes it for an ordinary object (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_signal_watch` | the tests' values | flag points to a volatile object |
| `t_os`: `t_os_sleep` | the tests' values | every argument holds, but it calls t_os_sys_k_nanosleep, whose body is assembly, and the proof does not see what that does to the slice's objects (backend t_os_posix.c, t_os_sys_open_libc.c and 28 more) |
| `t_os`: `t_os_sock_accept` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_bind` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_connect` | nothing | os points to an object that the function reads |
| `t_os`: `t_os_sock_error` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_listen` | nothing | os points to an object that the function reads |
| `t_os`: `t_os_sock_nonblock` | nothing | os points to an object that the function reads |
| `t_os`: `t_os_sock_open` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_recv` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_send` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_sock_shutdown` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_temp_open` | the tests' values | os points to an object that the function reads |
| `t_os`: `t_os_thread_create` | nothing | entry holds an address |
| `t_os`: `t_os_thread_join` | the tests' values | th points to an object that the function reads |
| `t_os`: `t_os_thread_set_class` | the tests' values | th points to an object that the function reads |
| `t_os`: `t_os_unlink` | nothing | path holds an address |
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
| `t_page`: `t_page_pages` | nothing | sp points to an object that the function reads |
| `t_page`: `t_page_pick_victim` | the tests' values | table points to an object that the function reads |
| `t_page`: `t_page_pin` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_release` | nothing | sp points to an object that the function reads |
| `t_page`: `t_page_secret_init` | nothing | it takes more than one pointer |
| `t_page`: `t_page_space_init` | the tests' values | it takes more than one pointer |
| `t_page`: `t_page_stats` | the tests' values | sp points to an object that the function reads |
| `t_page`: `t_page_unpin` | the tests' values | sp points to an object that the function reads |
| `t_pcheck`: `t_pcheck_check_pp_line` | the tests' values | line points to an object that the function reads |
| `t_pcheck`: `t_pcheck_has_doc_comment_above` | the tests' values | buf points to an object that the function reads |
| `t_pcheck`: `t_pcheck_has_provenance_stamp` | the tests' values | buf points to an object that the function reads |
| `t_pcheck`: `t_pcheck_has_safety_comment` | nothing | buf points to an object that the function reads |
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
| `t_pool`: `t_pool_shared_alloc` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_enter` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_free` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_get_copy` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_init` | nothing | it takes more than one pointer |
| `t_pool`: `t_pool_shared_is_live` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_iter_begin` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_iter_next` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_leave` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_live_count` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_shared_put` | nothing | self points to an object that the function reads |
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
| `t_pool`: `t_pool_wide_shared_alloc` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_enter` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_free` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_get_copy` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_init` | nothing | it takes more than one pointer |
| `t_pool`: `t_pool_wide_shared_is_live` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_iter_begin` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_iter_next` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_leave` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_live_count` | nothing | self points to an object that the function reads |
| `t_pool`: `t_pool_wide_shared_put` | nothing | self points to an object that the function reads |
| `t_prng`: `t_prng_advance` | the tests' values | p points to an object that the function reads |
| `t_prng`: `t_prng_below` | the tests' values | p points to an object that the function reads |
| `t_prng`: `t_prng_fill` | nothing | p points to an object that the function reads |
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
| `t_sb`: `t_sb_append_u64_dec` | nothing | sb points to an object that the function reads |
| `t_sb`: `t_sb_append_u64_hex` | nothing | sb points to an object that the function reads |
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
| `t_sort`: `t_sort_perm_i32` | nothing | keys points to an object that the function reads |
| `t_sort`: `t_sort_perm_u32` | nothing | keys points to an object that the function reads |
| `t_sort`: `t_sort_perm_u64` | nothing | keys points to an object that the function reads |
| `t_sort`: `t_sort_records` | the tests' values | base points to more than one object, or is kept |
| `t_sort`: `t_sort_search` | the tests' values | base points to an object that the function reads |
| `t_spill`: `t_spill_close` | nothing | s points to an object that the function reads |
| `t_spill`: `t_spill_decode_u32` | nothing | src points to an object that the function reads |
| `t_spill`: `t_spill_encode_u32` | nothing | dst is handed to t_le32_write, which is in no C source of the slice |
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
| `t_threads`: `t_threads_init` | nothing | pool points to an object that the function reads |
| `t_threads`: `t_threads_join` | nothing | pool points to an object that the function reads |
| `t_threads`: `t_threads_pick` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_reinit_after_fork` | nothing | pool points to an object that the function reads |
| `t_threads`: `t_threads_reserve` | the tests' values | pool points to an object that the function reads |
| `t_threads`: `t_threads_route` | the tests' values | cfg points to an object that the function reads |
| `t_threads`: `t_threads_shutdown` | nothing | pool points to an object that the function reads |
| `t_threads`: `t_threads_start` | nothing | pool points to an object that the function reads |
| `t_topo`: `t_topo_add_edge` | the tests' values | g points to an object that the function reads |
| `t_topo`: `t_topo_add_node` | the tests' values | g points to an object that the function reads |
| `t_topo`: `t_topo_edge_count` | nothing | g points to an object that the function reads |
| `t_topo`: `t_topo_init` | the tests' values | buf points to an object that the function reads |
| `t_topo`: `t_topo_node_count` | nothing | g points to an object that the function reads |
| `t_topo`: `t_topo_sort_vec` | nothing | g points to an object that the function reads |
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
| `t_vec`: `t_vec_shared_cap` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_clear` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_enter` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_get` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_init` | nothing | it takes more than one pointer |
| `t_vec`: `t_vec_shared_iter_begin` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_iter_next` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_leave` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_len` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_pop` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_push` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_reserve` | nothing | self points to an object that the function reads |
| `t_vec`: `t_vec_shared_set` | nothing | self points to an object that the function reads |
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
