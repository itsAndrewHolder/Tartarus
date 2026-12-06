# `core/t_sha256` head-to-head bench (CP 4.0b)

Clean-room `t_sha256` against the pinned upstream oracle, B-Con
crypto-algorithms `sha256.c` at `cfbde48` (public domain), measured by
`scripts/cleanroom/sha256-headtohead.sh`. The script builds the oracle from its
path (`~/Reference/bcon-sha256`, outside the workspace) with compiler
diagnostics suppressed; the implementer never opened its source.

## Method

- Both implementations are linked into one process behind identical adapters
  (`init`, one `update` of the whole message, `final`), compiled with the same
  flags: `gcc -std=c99 -O2` or `-O3`, default target (x86-64 baseline), no LTO.
- Interleaved: 15 rounds per cell; each round times both, alternating which
  goes first; ~16 MiB hashed per timing; the median per implementation is
  compared. Ratio = upstream time / Tartarus time (above 1 means faster).
- Host: AMD Ryzen 7 7840U, GCC 16.2.1, 2026-12-06.
- Tartarus keeps every wipe of the spec (invariant 4): the schedule window
  after each compressing call and the whole context after final, with
  `t_secure_zero` (byte-wise volatile stores). The oracle wipes nothing.

## Results

| Size | Opt | Tartarus MiB/s | Upstream MiB/s | Ratio |
| :- | :- | -: | -: | -: |
| 64 B | -O2 | 178.3 | 169.8 | 1.050× |
| 64 B | -O3 | 180.6 | 174.3 | 1.036× |
| 1 KiB | -O2 | 370.4 | 312.2 | 1.186× |
| 1 KiB | -O3 | 365.8 | 309.7 | 1.181× |
| 64 KiB | -O2 | 394.6 | 325.6 | 1.212× |
| 64 KiB | -O3 | 393.1 | 325.5 | 1.208× |
| 1 MiB | -O2 | 395.3 | 326.4 | 1.211× |
| 1 MiB | -O3 | 394.4 | 331.8 | 1.189× |

Minimum ratio 1.036×; every cell at or above 1.00×.

## Parity and capability

- 206 spec vectors (5 standard messages including one million "a", P(0) to
  P(200)) match Python `hashlib` for both implementations; extra vectors
  (million "a" in 9-byte updates, P(1048576), family checksum) match too.
- Capability the oracle cannot show: a second final is refused with
  `T_SHA256_ERR_FINALIZED` (the oracle returns nothing and accepts it); the
  unit test also covers hex capacity reporting, the length limit and the
  schedule/context wipes.

## Where the speed comes from

- Whole blocks are compressed straight from the caller's buffer (no copy).
- A 16-word rolling schedule window keeps the mandatory wipe at 64 bytes per
  call; the buffered partial block is held as packed big-endian words, so the
  final block is compressed in place and wiped with the context.
- Eight rounds per call on named working variables, one copy per half of the
  window so every window index is a constant; additions are written without
  unsigned wraparound in a form GCC folds to a single `add` at -O2 and -O3.

## Rerun

```
scripts/cleanroom/sha256-headtohead.sh --out /tmp/bench.json
```

To be rerun after CP 5.10 replaces `T_ASSERT` (STATE.md, Notes for later): every cell must then beat both upstream and this table.
