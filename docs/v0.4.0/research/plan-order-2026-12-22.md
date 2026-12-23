# The way to the v0.4.0 tag: what can be saved without a weaker check

89 cards were open on 2026-12-22. One close costs about 28 minutes of `card-verify.sh` and 16
minutes of trailing run, whatever the card's size. This note lists what was found when the open
cards were read for that cost alone. Nothing here changes an order or a scope; the parts marked
**proposal** need Andrew's yes.

## Dependencies the cards named but did not list

`index.md` says that only the listed ids are dependencies, so a card moved forward by that rule
could start without what it needs. Added on 2026-12-22, each from the card's own text; every one
points backwards, so the order stays:

| Card | Added | It uses |
| :- | :- | :- |
| 9.23 | 9.18 | the table of non-reentrant functions |
| 11.7 | 9.23 | the interrupt stacks in the report |
| 12.12 | 12.10 | the strict loader of `.tartarus/config.json` |
| 12.19 | 9.14, 12.15, 12.16 | `t_ctx`, the linker-placed registers, the real interrupt lock |
| 12.20 | 9.14, 12.16 | the same two |
| 12.37 | 12.35 | the path mapping for Desktop hosts |
| 13.4 | 11.8 | `portable_ratio` |
| 13.12 | 13.8 | the reference bench |

## The longest chains

Two chains of seven cards end at the release, so they decide how early it can be:
12.14, 12.15, 12.20, 12.21, 13.3, 13.22, 14.11 (bare metal) and 13.6, 13.6a, 13.6b, 13.6c, 13.7,
13.22, 14.11 (the MISRA rows). With the added dependencies the first grows by 12.16. When two
cards are free to start, the one on a chain goes first.

## Cards that could close together

**Ruled by Andrew, 2026-12-22:** 10.10 + 10.11, 12.10 + 12.11, 13.6d + 13.6e, and 11.1 to 11.5 as an exception to "one
rule per checkpoint". That is 7 closes. The other four pairs stay apart. The table is what he was shown.

Every check, fixture and Verify command stays; only the number of closes falls. The rule "one
rule per checkpoint" stands against the first three, so they need a ruling.

| Together | Why they fit | Closes saved |
| :- | :- | :- |
| 9.19 + 9.20 | one detector file, one shared helper that 9.19 writes | 1 |
| 9.22 + 9.23 | 9.22 builds a reach analysis per file that 9.23 replaces with one over all files | 1 |
| 10.2 + 10.3, 10.4 + 10.6 | the same two detector files and baseline | 2 |
| 10.10 + 10.11 | 10.10 adds a skip that 10.11 removes | 1 |
| 11.1 to 11.5 | small Go changes in the same three files, no image build | 4 |
| 12.10 + 12.11 | the guard lands with its first caller | 1 |
| 13.6d + 13.6e | the same row counter is rewritten twice | 1 |

That is 11 closes, about 8 hours of gates. The risk is the usual one: a finding in a bigger diff
is harder to place, and a failing part holds the other back. The gain of CP 9.13e makes each
close cheaper first, so the choice can wait for its first real numbers.

## Prepare early

These wait for Andrew's hands, so they cost calendar time and not work: six Windows media with
keys (12.13a), the two reference checkouts (13.8, 13.12), an external C library (12.37), the cap
rulings of 10.7, the release target of 14.3 and 14.4, and the signed assembly budget lines of
9.14, 12.8, 12.15, 12.16, 12.19 to 12.21, 12.33 and 12.34.

## A reopened card costs a whole close

9.13c and 9.13d were both reopened because `make verify-run` sets the cache audit and
`card-verify.sh` does not, so a test that counts cached results failed only there. A card that
touches the cache runs its own tests once with `TARTARUS_CACHE_AUDIT=100` before the close.
