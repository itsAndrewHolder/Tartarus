# Promises our cores do not keep (2026-12-22)

Every core passes every gate. Four reviews then read them with one question: does the code keep each sentence of its header? Rows marked **run**
were shown by a small program built from the sources with the address and undefined-behaviour
sanitizers; the others were read in the code. CP 9.13j repaired every row (2026-12-23); the last
column names the test, or the sentence in the header.

## The code and the header disagree

| Core | What happens | Shown | Repair (CP 9.13j) |
| :- | :- | :- | :- |
| `t_pool`, `t_list` | "Every handle to the freed record goes stale" is true for 4,094 reuses of a slot. The generation has 12 bits and wraps to 1, and a freed slot is reused first, so after 4,095 alloc and free pairs the oldest handle names the newest record: `is_live` says yes, `put` writes it, a second `free` succeeds. `t_threads` says "no repeat over 4095 reuses", which is right | **run** (both) | fixed: a slot retires at generation 4,095, and `alloc` answers `FULL` when none is left; `core/t_pool/test_t_pool.c#test_retire`, `core/t_pool/test_t_pool.c#test_used_up`, `core/t_list/test_t_list.c#test_iter_retire_and_faults`, `core/t_list/test_t_list.c#test_used_up` |
| `t_json_escape_str`, `t_sha256_to_hex`, `t_sb_copy_out`, `t_sb_append_bytes` | With overlapping buffers they return OK and wrong bytes. `t_json_escape_str` can also write past `dst_cap` (escaping `"a` in place in 3 bytes writes a fourth), before its assertion stops the program. No header says that the buffers must be apart; `t_ring` and `t_rtmath` do say it | **run** (three of four) | fixed: the headers say that the buffers must be apart, and `t_json_escape_str` checks every write against `dst_cap`; `core/t_json/test_t_json.c#test_escape_overlap`, `core/t_sha256/test_t_sha256.c#test_hex_overlap`, `core/t_sb/test_t_sb.c#test_overlap` |
| `t_json_parse` | A count-only parse that stops with `ERR_PART` and goes on with token storage is accepted, leaves the first token unwritten, and calls valid JSON invalid at the end. The other direction answers `ERR_ARG`. The manifest names the duty ("the same mode"), the header does not | **run** | fixed: a call in the other mode is `ERR_ARG`, in both directions; `core/t_json/test_t_json.c#test_parse_mode` |
| `t_diff_spans_equal` | Two empty spans of two empty traces are equal, but not when the trace is `{NULL, 0}`, which the other two functions accept | **run** | fixed: a NULL trace of length 0 is accepted here too; `core/t_diff/test_t_diff.c#test_empty_traces` |
| `t_pcheck_scan_file` | `#ifndefine X` counts as an include guard; `"/*"` inside a string opens a comment, so a later `#undef` is not reported. No gate uses this function today | **run** | fixed: one reader of C text, and whole words; `core/t_pcheck/test_t_pcheck.c#test_scan_file_tokens`, `internal/slicetest/ctext_test.go#TestCTextReaders`. Correction: the lint does use this function (`tools/tartarus-lint/src/checks_pp.cpp`); negative fixture 150 shows the `#undef` that it missed |
| `t_page_policy_state` | "Initially resident only", but before `init` it stops the program on every lane with the single-thread mutex and answers on the others | **run** | fixed: the policy is one atomic word, so there is no lock to forget; `core/t_page_policy/t_page_policy.h#The policy is one atomic word that starts as resident only` |
| `t_cscan_buffer` | A comment that spans lines does not start a new line. `int a; /*` newline `*/#include <unistd.h>` counts one line, no foreign include, and is triaged Tier 0 instead of Tier 2. The length bound that the header promises to check does not exist | **run** | fixed: one reader of C text, and the header says that any `len` is accepted; `core/t_cscan/test_t_cscan.c#test_c_text`, `internal/slicetest/ctext_test.go#TestCTextReaders`. Correction: the example here is not valid C (gcc and clang refuse it), so no include is right; two valid texts were read wrongly, `#include /* x */ <unistd.h>` and a comment that begins on a `#define` line and goes on |
| `t_os_poll` | With more than 16 entries, "every `revents` 0 on failure" is not kept. An interrupted wait answers `INTR`; the header says `ERR_IO` | **run**, read | fixed: `n` is checked before anything is written, so more than 16 entries leave `set` as it was (Andrew 2026-12-23), and the header says `INTR`; `core/t_os/t_os.h#an n is never used to reach memory, so set is then not touched`, `core/t_os/test_t_os.c#test_poll_interrupted`, `core/t_os/formal_t_os.c#prove_poll_any_n` |
| `t_os_notify`, `t_os_numa_node_cpus`, `t_os_affinity_set`, `t_os_thread_create` | "Argument checks precede backend calls", but without an operating system a wrong argument answers `UNSUPPORTED`. A test and a proof expect that answer | read | fixed: every argument is checked before the backend runs, also in `t_os_thread_join`, `t_os_thread_set_class` and `t_os_affinity_get`; `core/t_os/test_t_os.c#test_thread_args` |
| `t_os_init` | A second `init` starts the generations again, so a handle closed before it can name a new file | read | fixed: C89 cannot tell a used object from a new one, so the header says that every handle from before is void; `core/t_os/t_os.h#Every handle from`. It also states the limit of one slot, 2^28 - 1 opens: `core/t_os/test_t_os.c#test_generation_limit` |
| `t_vec_shared_*` | A NULL vector is `ERR_ARG` in the plain call and a fault in the shared one | read | fixed: every shared call of `t_vec`, `t_pool` and `t_list` refuses NULL as the plain call does; `core/t_vec/test_t_vec.c#test_shared_null`, `core/t_pool/test_t_pool.c#test_shared_null` |
| `t_host_getenv` | One unrelated variable longer than 32,767 bytes hides every variable after it | read | fixed: only the entry of the name asked for is measured; `internal/gates/host_cat_test.go#TestHostCatByteForByte` |

### Sentences in headers that are not true, or leave a status out

Found while contracts were written for twelve functions, and checked in the code by hand. The code is
right in each case and the header is wrong, so the repair is one sentence and no byte of a program
changes. A contract copied from these sentences would be refuted by its own function.
(Two reviews also said this of `t_map` and a call repeated after `PAGE_FAULT`. That one is wrong: the
repeated call finishes the compaction first and then finds the room, so the header is right.)

| Header | Says | The code | Repair (CP 9.13j) |
| :- | :- | :- | :- |
| `t_list_insert_after` | a stale handle is refused "touching nothing" | a stale handle of a used slot first replays a pending undo and may answer `PAGE_FAULT`; the text at the top of the same file says so | fixed: `core/t_list/t_list.h#A stale h of a used slot first replays a pending undo`, `core/t_list/test_t_list.c#test_pending_undo` |
| `t_json_escape_str` | "nothing is written unless `T_JSON_OK`" | `*out_len` is written on `ERR_CAPACITY` too, as the sentence before it says. `ERR_INVAL` and `ERR_ARG` are not named | fixed: `core/t_json/t_json.h#or src_len or R is above T_JSON_MAX_LIMIT. dst is written on` |
| `t_pool` | "a failed call changes nothing" | a stale handle pins and unpins its page, which moves the counters of the space | fixed: `core/t_pool/t_pool.h#it may pin and release a page, which moves` |
| `t_os_read` | a short count means "near the end of the file" | also when more than 2^30 bytes are asked for | fixed: `core/t_os/t_os.h#short count is not the end`, `internal/gates/os_test.go#TestOsSeamAnswers` |
| `t_arena_alloc` | `ERR_ARG` for a NULL buffer | an empty chain has none and answers `NOMEM`, as its own `init` says | fixed: `core/t_arena/t_arena.h#and always in a chain that has no chunk yet` |
| `t_sha256_update`, `t_sort_records` | "refuses past ...", "invalid arguments" | the conditions for `ERR_ARG` and `T_FALSE` are not listed | fixed: `core/t_sha256/t_sha256.h#T_SHA256_ERR_OVERFLOW when the message would pass`, `core/t_sort/t_sort.h#T_FALSE, with no record modified, for each of these and nothing else` |

### Found while the rows were repaired (CP 9.13j)

Two reviews compared every sentence of the 14 headers with the code. Where the code was wrong, it is repaired:

| Function | Fault | Repair and test |
| :- | :- | :- |
| `t_pcheck_has_doc_comment_above` | stopped the program on a line `/*/`; refused a comment that holds `/*` | it uses the one reader: `core/t_pcheck/test_t_pcheck.c#test_doc_comment_forms`, and a proof for every text of 6 bytes |
| `t_pcheck_has_provenance_stamp` | took `schema=19` and any order of the words | it asks `t_pcheck_parse_stamp`: `core/t_pcheck/test_t_pcheck.c#test_provenance_stamp` |
| `t_cscan_buffer` | `s.x = 1;` in a function counted as a designated initialiser, so most plain C89 files were "modern C" | a designator stands after `{` or `,`: `core/t_cscan/test_t_cscan.c#test_designators` |
| `t_os_write` on a socket | raised `PIPE` and ended the program when the connection was over | it sends as `t_os_sock_send` does, status `ERR_IO`: the socket test of `core/t_os/test_t_os.c` |

Where the code is right, only the sentence changed:

| Header | Said | The code |
| :- | :- | :- |
| `t_os_raise` | a watched signal's flag "is already set" when the call returns | true only while no other thread runs: the signal goes to the process, as the first sentence says, and another thread may take it a moment later. CP 9.16 has the proposal for a signal to the calling thread |
| `t_os` | poll the flags after a failure; a count of 0 is the end | an interrupted call that moved a part is `OK` with a short count; an empty datagram has the count 0 |
| `t_pool` (top of the file), `t_list` | `release` of a stale handle answers `STALE` | it compares the slot and not the generation, as the comment of `t_pool_release` and its test always said. The wide form of CP 9.13k compares both |
| `t_vec`, `t_pool`, `t_list` | "a failed call changes nothing" | it may pin and release a page, which moves the counters of the space |
| `t_pool`, `t_list` | `is_live` is `T_FALSE`, and `get` answers `STALE`, only for a stale handle | also `T_FALSE`, or `PAGE_FAULT`, when the page cannot be pinned |
| `t_page_policy_init` | init before the first use | no longer needed: the word starts as resident only |
| `t_host` | "No function terminates the caller" | a write to a closed pipe raises `PIPE`, whose default action ends the program, as in every Unix program |
| `t_arena_rewind` | refuses a mark taken *after* a rewind | it refuses one taken *before* it |
| `t_json_parse` | the mode is fixed once a token was found | once it was stored or counted |
| `t_pcheck_scan_file` | findings in the order of their lines | in the order in which each is read to its end |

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

**All repairs are in CP 9.13j** (Andrew, 2026-12-22), before CP 9.14. The locks of `t_json`,
`t_sha256`, `t_cscan`, `t_diff` and `t_pcheck` move again with their M13 cards.

**What a slot does at its last generation** (Andrew, 2026-12-22): it retires. A slot of `t_pool`
or `t_list` that reached 4,095 is never used again, and the container answers FULL when all are
retired. A pool of 4,096 slots then ends after 16.7 million allocations, so CP 9.13k adds a handle
with a 32-bit generation for programs that run for years. `t_pool_gen_next`, the proposed first
slice of v0.5.0, changes with it.
