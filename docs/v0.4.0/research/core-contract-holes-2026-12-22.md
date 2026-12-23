# Promises our cores do not keep (2026-12-22)

Every core passes every gate. Four reviews then read them with one question: does the code keep each sentence of its header? Rows marked **run**
were shown by a small program built from the sources with the address and undefined-behaviour
sanitizers; the others were read in the code. Nothing is fixed here.

## The code and the header disagree

| Core | What happens | Shown |
| :- | :- | :- |
| `t_pool`, `t_list` | "Every handle to the freed record goes stale" is true for 4,094 reuses of a slot. The generation has 12 bits and wraps to 1, and a freed slot is reused first, so after 4,095 alloc and free pairs the oldest handle names the newest record: `is_live` says yes, `put` writes it, a second `free` succeeds. `t_threads` says "no repeat over 4095 reuses", which is right | **run** (both) |
| `t_json_escape_str`, `t_sha256_to_hex`, `t_sb_copy_out`, `t_sb_append_bytes` | With overlapping buffers they return OK and wrong bytes. `t_json_escape_str` can also write past `dst_cap` (escaping `"a` in place in 3 bytes writes a fourth), before its assertion stops the program. No header says that the buffers must be apart; `t_ring` and `t_rtmath` do say it | **run** (three of four) |
| `t_json_parse` | A count-only parse that stops with `ERR_PART` and goes on with token storage is accepted, leaves the first token unwritten, and calls valid JSON invalid at the end. The other direction answers `ERR_ARG`. The manifest names the duty ("the same mode"), the header does not | **run** |
| `t_diff_spans_equal` | Two empty spans of two empty traces are equal, but not when the trace is `{NULL, 0}`, which the other two functions accept | **run** |
| `t_pcheck_scan_file` | `#ifndefine X` counts as an include guard; `"/*"` inside a string opens a comment, so a later `#undef` is not reported. No gate uses this function today | **run** |
| `t_page_policy_state` | "Initially resident only", but before `init` it stops the program on every lane with the single-thread mutex and answers on the others | **run** |
| `t_cscan_buffer` | A comment that spans lines does not start a new line. `int a; /*` newline `*/#include <unistd.h>` counts one line, no foreign include, and is triaged Tier 0 instead of Tier 2. The length bound that the header promises to check does not exist | **run** |
| `t_os_poll` | With more than 16 entries, "every `revents` 0 on failure" is not kept. An interrupted wait answers `INTR`; the header says `ERR_IO` | **run**, read |
| `t_os_notify`, `t_os_numa_node_cpus`, `t_os_affinity_set`, `t_os_thread_create` | "Argument checks precede backend calls", but without an operating system a wrong argument answers `UNSUPPORTED`. A test and a proof expect that answer | read |
| `t_os_init` | A second `init` starts the generations again, so a handle closed before it can name a new file | read |
| `t_vec_shared_*` | A NULL vector is `ERR_ARG` in the plain call and a fault in the shared one | read |
| `t_host_getenv` | One unrelated variable longer than 32,767 bytes hides every variable after it | read |

### Sentences in headers that are not true, or leave a status out

Found while contracts were written for twelve functions, and checked in the code by hand. The code is
right in each case and the header is wrong, so the repair is one sentence and no byte of a program
changes. A contract copied from these sentences would be refuted by its own function.
(Two reviews also said this of `t_map` and a call repeated after `PAGE_FAULT`. That one is wrong: the
repeated call finishes the compaction first and then finds the room, so the header is right.)

| Header | Says | The code |
| :- | :- | :- |
| `t_list_insert_after` | a stale handle is refused "touching nothing" | a stale handle of a used slot first replays a pending undo and may answer `PAGE_FAULT`; the text at the top of the same file says so |
| `t_json_escape_str` | "nothing is written unless `T_JSON_OK`" | `*out_len` is written on `ERR_CAPACITY` too, as the sentence before it says. `ERR_INVAL` and `ERR_ARG` are not named |
| `t_pool` | "a failed call changes nothing" | a stale handle pins and unpins its page, which moves the counters of the space |
| `t_os_read` | a short count means "near the end of the file" | also when more than 2^30 bytes are asked for |
| `t_arena_alloc` | `ERR_ARG` for a NULL buffer | an empty chain has none and answers `NOMEM`, as its own `init` says |
| `t_sha256_update`, `t_sort_records` | "refuses past ...", "invalid arguments" | the conditions for `ERR_ARG` and `T_FALSE` are not listed |

## Functions no proof reaches

The headers of `core/` declare 397 functions. Following the calls from the `formal_*.c` files
through the cores (by text, so give or take a few), **83 are never reached, in 18 cores.** A gate
passes all the same, since a harness proves what it calls. Three of the 18 say
`"unverified_boundary": "none"`. `t_lock` says it too: its harness names the hash functions only in
calls that are refused at once, so text cannot tell, and nothing about them is proved:

| Core | Not reached |
| :- | :- |
| `t_page` | `t_page_secret_init`, `t_page_release`, `t_page_pages`, `t_page_lane` |
| `t_f64` | `t_f64_mul`, `t_f64_div`, `t_f64_div_checked` |
| `t_diff` | `t_diff_count_events`, `t_diff_compare_traces` |

The largest numbers are `t_os` and `t_vec` (13 each) and `t_pool` (11, the shared calls). Two more
harnesses reach less than their words say: `t_map` proves keys of one byte while its comment says
"every key byte", and `t_spill` never reaches the one loop that writes the caller's buffer.

## Why no gate saw it

1. A harness and a test are written by the author of the code, from the same picture of it. The
   case that is missing in the header is missing in both.
2. Nothing compares the list of exported functions with what the harnesses call.
3. No rule asks a header what happens when two pointers meet.

## Proposal

**Two checks, both mechanical,** which would have shown every row of the second table and all of
the overlap rows. They fit CP 9.13h ("a check that saw nothing does not pass"), since a proof that
never calls a function is that case:

- **Reach.** `L5-cbmc` reports the exported functions that no harness reaches. Each must be
  named, with what covers it instead, in the manifest. "None" is refused while one is open.
- **Overlap.** A function that reads through one pointer and writes through another of a type
  that can alias must say in its contract whether they may overlap, and one test must do it: the
  right result when allowed, the stated status or a trap when not.

**The repairs wait for each core's own card,** so that every lock moves once: `t_json` 13.8,
`t_sha256` 13.12, `t_cscan` 13.16, `t_diff` 13.17, `t_pcheck` 13.18. `t_pool`, `t_list`,
`t_vec`, `t_os`, `t_sb`, `t_page`, `t_page_policy` and `t_host` have no such card.

**Question for Andrew: what does a slot do at its last generation?**

- *Retire it* (recommended for `t_pool` and `t_list`): a slot that reached 4,095 is never used
  again, and the pool answers FULL when all are retired. The sentence becomes true for ever. The
  price is a pool of 4,096 slots that ends after 16 million allocations, so a program that runs for
  years needs the wider handle.
- *Say it:* the header names the limit, as `t_threads` does. No code changes. A stale handle can
  then reach a live record after 4,095 reuses, which is what the generation is there to stop.

It matters early: `t_pool_gen_next` is the proposed first slice of v0.5.0, and the first memory
plan of OlympOS stands on such handles.
