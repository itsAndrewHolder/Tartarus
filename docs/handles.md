# Which handle for a pool or a list

`tartarus gen container --kind pool` and `--kind list` write a container whose records are named by handles, never by
pointers. `--handle` picks the form of the handle. A container has one form for good.

| | `--handle packed` (default) | `--handle wide` |
| :- | :- | :- |
| Type | `t_u32` | `<name>_handle_t`, a structure of two `t_u32`: `slot` and `gen` |
| Null handle | `0` | `gen` is 0 |
| Uses of one slot before it retires | 4,095 | 4,294,967,295 |
| A pool of 4,096 slots ends after | 16.8 million allocations | 17.6 million million allocations |
| At 1,000 allocations a second that is | under 5 hours | over 500 years |
| `release` of a stale handle | looks at the slot alone, so it can take away the pin of any record on the same page | `STALE`; the pin stays (the generation is compared too) |

Both forms refuse a stale handle in every other call, give no handle out twice between two `init`s, and answer `FULL`
when every slot is in use or retired. An `init` starts the generations and the change counter again, so drop every handle
and every iterator from before it.

How long a pool or a list lasts depends on its size: slots, times the uses of one slot, divided by the allocations a
second. A wide pool of only 16 slots ends after about 2 years at 1,000 a second, so work it out for a small and busy one
that must never stop.

## When to choose which

- **Wide** for a program that does not end, or whose number of allocations you do not know: a server, a kernel, a
  device. Also wherever a handle leaves the code that made it and could come back late.
- **Packed** for a tool that runs and ends, when a handle has to fit one word (a field of a file format, a key, an
  atomic variable), or for a list on a machine with little memory: each node holds two links, so it is 4 bytes smaller.
- A handle is a number, not a right, in both forms: anyone can write one down, and an `init` starts the generations again.

The two forms do not convert into each other, and neither do the wide handles of two containers: the compiler refuses
the call. To move from one form to the other, generate the container again and change the type where handles are kept.

## Size

Bytes, for `t_u32` records.

| | packed | wide |
| :- | -: | -: |
| A handle | 4 | 8 |
| A slot of a pool, the record included | 12 | 12 |
| A slot of a list, the payload included | 20 | 24 |
| Code of the pool, x86-64 (gcc 14, `-O2`) | 4,794 | 4,474 |
| Code of the pool, 32-bit SPARC | 4,764 | 4,636 |
| Code of the list, x86-64 | 10,180 | 9,718 |
| Code of the list, 32-bit SPARC | 10,608 | 11,200 |

The pools were generated with `--shared`.

## Time

Time stamp counter ticks for one operation on x86-64, the median of three runs that differed by less than 2% (gcc 14,
AMD Ryzen 7 7840U, one CPU, 2026-12-24). `core/t_pool/bench_t_pool*.c` and `core/t_list/bench_t_list*.c` say what is
counted; `tartarus bench` runs them.

| | packed, `-O2` | wide, `-O2` | packed, `-O2 -flto` | wide, `-O2 -flto` |
| :- | -: | -: | -: | -: |
| Pool: alloc, get_copy, put, free; the mean of the four | 137 | 101 | 36 | 38 |
| Pool: get_read, release; the mean of the two | 68 | 85 | 16 | 31 |
| List: push_back, move_to_front, get_copy, pop_front; the mean of the four | 311 | 254 | 91 | 101 |
| List: get_read, release; the mean of the two | 77 | 84 | 17 | 33 |

- With link-time optimisation the packed form is the faster one, by 5 to 11% in the mixed work.
- Without it the wide form is, by 18 to 26% in the mixed work: the packed form takes its word apart with helpers of
  `t_rtmath`, and each is a call then.
- `release` of the wide form costs more in both, since it reads the slot to compare the generation.
