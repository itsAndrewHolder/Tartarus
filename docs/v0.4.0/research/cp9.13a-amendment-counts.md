# CP 9.13a: where each seeded amendment count comes from

On 2026-12-21 an agent deleted 94 git-ignored `.tartarus-state.json` files, the
only place the spent amendments were kept. CP 9.13a moved the count into the
committed `.tartarus-lock.json` (`amendments_spent`) and filled the 107 locks of
commit `39dadfb` once, by script.

**Rule for a proven count.** The count is taken from a private backup copy of
the slice's state file, and only when the last `new_digest` in that copy equals
the slice's current `lock_digest`. Mechanical re-pins are logged but not
counted. No seeded lock changed in any other byte: `lock_digest`, `dep_locks`,
`locked_at` and every hash are the ones of `39dadfb`.

**Sources.** "full backup" is the last complete backup before the deletion
(private repo commit `53f056f`, `archives/machine/tartarus-state/Tartarus/`);
"later copy" is a copy taken the same day after it
(`archives/tartarus-state-2026-12-21/`).

**Slices without a proven count (57).** Andrew ruled on 2026-12-21, after seeing
the evidence by group:

- 54 get 0: 48 whose backup copy logs no amendment (so it holds no digest to
  match), and 6 with no backup copy and no trace of an amendment.
- `testdata/cbmc_cxx_ok` and `testdata/gen_container` get 1: the backup logs one,
  and the lock was written again later with no logged amendment.
- `testdata/negprobe_ok` gets 2, the upper bound: no copy exists, and git shows
  its lock written once and changed twice.

107 locks: 50 proven, 57 ruled.

| Slice | Spent | Limit | Lock digest | Source |
| :- | -: | -: | :- | :- |
| `core/t_arena` | 3 | 3 | `d742d6f2127a` | full backup |
| `core/t_atomic` | 0 | 3 | `a9d7a780bd28` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `core/t_cscan` | 7 | 7 | `38d5509d0956` | full backup |
| `core/t_diff` | 3 | 3 | `e8eb2c4a3a27` | full backup |
| `core/t_f64` | 4 | 4 | `db1a9b8cd07c` | full backup |
| `core/t_fixed` | 1 | 3 | `89e5a8e2e2b2` | full backup |
| `core/t_fmt` | 2 | 3 | `edad00091eb8` | full backup |
| `core/t_host` | 5 | 5 | `7ab58d6cb888` | later copy |
| `core/t_json` | 7 | 7 | `cf7d0ba1ad2e` | full backup |
| `core/t_list` | 4 | 4 | `60d18410767a` | full backup |
| `core/t_lock` | 6 | 6 | `0f2d53b3da95` | full backup |
| `core/t_map` | 5 | 5 | `10df49650c53` | full backup |
| `core/t_opt` | 4 | 4 | `1bfa717a2eaa` | later copy |
| `core/t_os` | 29 | 29 | `cf126445d925` | later copy |
| `core/t_page` | 2 | 3 | `2c2cd88d5d4a` | full backup |
| `core/t_page_policy` | 3 | 3 | `2a0430589940` | later copy |
| `core/t_page_shared` | 0 | 3 | `f3c0795a01cf` | Andrew 2026-12-21: 0 (no backup copy) |
| `core/t_pcheck` | 5 | 5 | `c0c13a8cb28a` | full backup |
| `core/t_pool` | 6 | 6 | `b513a7f92324` | later copy |
| `core/t_prng` | 2 | 3 | `2ba70ded719e` | full backup |
| `core/t_ring` | 3 | 3 | `c2f549995cc1` | full backup |
| `core/t_rtmath` | 8 | 8 | `8e255ed45137` | full backup |
| `core/t_sb` | 6 | 6 | `b1272a45ec72` | full backup |
| `core/t_sha256` | 5 | 5 | `a9cc4b664eca` | full backup |
| `core/t_sort` | 2 | 3 | `6442953e1ef4` | full backup |
| `core/t_spill` | 4 | 4 | `d897dfb0797a` | later copy |
| `core/t_spinlock` | 0 | 3 | `0acc29bf764f` | Andrew 2026-12-21: 0 (no backup copy) |
| `core/t_str` | 5 | 5 | `1eb6060e342f` | full backup |
| `core/t_threads` | 0 | 3 | `4951b1d33953` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `core/t_topo` | 4 | 4 | `b857477da775` | later copy |
| `core/t_u64` | 1 | 3 | `9f70c6af202f` | full backup |
| `core/t_vec` | 6 | 6 | `bc6dcbfd6359` | later copy |
| `examples/concurrent_counter` | 0 | 3 | `765bbba26376` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `examples/cxx_ringbuf` | 2 | 3 | `9f3f5e4113bc` | full backup |
| `examples/host_cat` | 2 | 3 | `8deb56b1db65` | later copy |
| `examples/ringbuf` | 8 | 8 | `f3f75d3b17b7` | full backup |
| `testdata/atomic_hosted` | 0 | 3 | `c6e7bb3eb8c9` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/atomics_ok` | 0 | 3 | `c9f0ea88333e` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/bench_ok` | 1 | 3 | `23655de64c71` | full backup |
| `testdata/c11_atomics` | 0 | 3 | `fef5de185d8d` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/c11_threads` | 0 | 3 | `c6eab315e3de` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/cbmc_cxx_ok` | 1 | 3 | `78878d5e511e` | Andrew 2026-12-21: 1 (backup logs 1; lock re-written later with no logged amendment) |
| `testdata/concurrency_ok` | 0 | 3 | `f009f1df1e81` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/dialect_c11` | 1 | 3 | `901c7fddc0aa` | full backup |
| `testdata/dialect_c17` | 1 | 3 | `0655db4d28e5` | full backup |
| `testdata/dialect_c23` | 1 | 3 | `5513bb8fbcb9` | full backup |
| `testdata/dialect_c99` | 1 | 3 | `f3f4a5cebc06` | full backup |
| `testdata/dialect_cxx17` | 1 | 3 | `aae4bb76d3ce` | full backup |
| `testdata/dialect_gnu11` | 1 | 3 | `14ac88b79ea5` | full backup |
| `testdata/dialect_gnuxx17` | 1 | 3 | `ada2360da51e` | full backup |
| `testdata/exec_oracle/diff` | 1 | 3 | `571b6221ef39` | full backup |
| `testdata/exec_oracle/pass` | 1 | 3 | `760e21afba30` | full backup |
| `testdata/floor_c11` | 1 | 3 | `901c7fddc0aa` | full backup |
| `testdata/floor_c17` | 1 | 3 | `0655db4d28e5` | full backup |
| `testdata/floor_c99` | 1 | 3 | `f3f4a5cebc06` | full backup |
| `testdata/gen_container` | 1 | 3 | `daf3ed519a38` | Andrew 2026-12-21: 1 (backup logs 1; lock re-written later with no logged amendment) |
| `testdata/generated_bison` | 1 | 3 | `b02398ecac57` | full backup |
| `testdata/hot_assert` | 0 | 3 | `1641089f4eb6` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/hot_assert_refuse/hr_fn` | 0 | 3 | `21667a2a9695` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/hot_assert_refuse/hr_pair` | 0 | 3 | `b571ec30aa10` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/hot_assert_refuse/hr_tl` | 0 | 3 | `dc68ab8a7c61` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/hot_assert_refuse/hr_var` | 0 | 3 | `3f9f4efe8070` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/kernel_ok` | 1 | 3 | `c31ab2671064` | full backup |
| `testdata/lockorder_ok` | 0 | 3 | `aa549e1be035` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/mechanism_ok/explicit_conventions` | 0 | 3 | `6dac78828cbc` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/mechanism_ok/status_text` | 0 | 3 | `1209a949ae1c` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/migrate_c99` | 1 | 3 | `122c05e1696f` | full backup |
| `testdata/migrate_cxx_extract` | 1 | 3 | `d1f054d37ce1` | full backup |
| `testdata/negative/108_indirect_selfdeadlock` | 0 | 3 | `611935bb11a3` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/109_abba_two_tus` | 0 | 3 | `222ecac46532` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/110_c11_22_11` | 0 | 3 | `8f0527727b3f` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/111_c11_22_12` | 0 | 3 | `0ff7b51e534d` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/112_c11_22_13` | 0 | 3 | `5d88311e7dd3` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/113_c11_22_14` | 0 | 3 | `bbaaf66639a3` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/114_c11_22_15` | 0 | 3 | `cd3a23bc813d` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/115_c11_on_tier0` | 0 | 3 | `62e2311af859` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/116_c11_22_16` | 0 | 3 | `97bb9f7297ca` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/117_c11_22_17` | 0 | 3 | `03a9a5be3fda` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/118_c11_22_18` | 0 | 3 | `53431547ac45` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/119_c11_22_19` | 0 | 3 | `0960d6ef271e` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/120_c11_22_20` | 0 | 3 | `24653bf8df34` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/121_c11_21_26` | 0 | 3 | `ffcc32cc3ea0` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/122_atomic_unordered` | 0 | 3 | `3f3e87b8479b` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/123_relaxed_publish` | 0 | 3 | `4de26f5b9d50` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/124_c11_21_25` | 0 | 3 | `3a8fcc649731` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/125_c11_12_6` | 0 | 3 | `42f7e232a4cd` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/126_c11_11_10` | 0 | 3 | `b5df7ced12c9` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/127_c11_atomics_on_tier0` | 0 | 3 | `82f124be32fa` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/128_stack_chain_freestanding` | 0 | 3 | `0c52b17e5725` | Andrew 2026-12-21: 0 (no backup copy) |
| `testdata/negative/129_stack_chain_hosted` | 0 | 3 | `3c2e23338180` | Andrew 2026-12-21: 0 (no backup copy) |
| `testdata/negative/131_thread_create_direct` | 0 | 3 | `aa5fe3e8d43a` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/132_thread_create_late` | 0 | 3 | `0798def52606` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/93_static_check_false` | 0 | 3 | `1c0d069ce202` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/95_pp_conditional_in_tier0` | 0 | 3 | `b40f0c8d8000` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/negative/bench_regression` | 1 | 3 | `23655de64c71` | full backup |
| `testdata/negprobe_ok` | 2 | 3 | `552301ec7a93` | Andrew 2026-12-21: 2 (no copy; upper bound, both lock changes in git counted) |
| `testdata/site_assert_bench/t_json` | 0 | 3 | `7b4084bfdb80` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/site_assert_bench/t_lock` | 0 | 3 | `bb0375d9cdba` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/site_assert_bench/t_rtonly` | 0 | 3 | `93fccc0d5e65` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/site_assert_bench/t_sha256` | 0 | 3 | `b0af48605ab8` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/stack_ok_freestanding` | 0 | 3 | `29433a5e0765` | Andrew 2026-12-21: 0 (no backup copy) |
| `testdata/stack_ok_hosted` | 0 | 3 | `6a24f4df3da9` | Andrew 2026-12-21: 0 (no backup copy) |
| `testdata/static_checks_ok` | 0 | 3 | `a151e8534c31` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/threads_ok` | 0 | 3 | `a5de6295ece4` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/threads_quarantine` | 0 | 3 | `6af3e9b9532e` | Andrew 2026-12-21: 0 (backup logs no amendment) |
| `testdata/tier1_lp64_ok` | 1 | 3 | `7462682e10ed` | full backup |
| `testdata/u64_repr_ok` | 0 | 3 | `d7bde7d0cf02` | Andrew 2026-12-21: 0 (backup logs no amendment) |
