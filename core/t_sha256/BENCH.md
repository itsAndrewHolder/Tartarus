# `t_sha256` Benchmark & Conformance Report

Throughput and conformance benchmark for `t_sha256` (Tartarus Tier 0 C89 FIPS 180-4 SHA-256) compared against `B-Con/crypto-algorithms` `sha256.c` (`cfbde48`, public domain).

## Method

- Both implementations are linked into one process behind identical adapters
  (`init`, one `update` of the whole message, `final`), compiled with the same
  flags: `gcc -std=c99 -O2` or `-O3`, default target (x86-64 baseline), no LTO.
- Interleaved: 15 rounds per cell; each round times both, alternating which
  goes first; ~16 MiB hashed per timing; the median per implementation is
  compared. Ratio = reference time / `t_sha256` time (above 1 means `t_sha256`
  is faster).
- Host: AMD Ryzen 7 7840U, GCC 16.2.1, 2026-12-06.
- `t_sha256` keeps mandatory secret teardown on the measured path: the rolling
  schedule window is wiped after each compressing call and the entire context
  is wiped in `t_sha256_final` via `t_secure_zero` (byte-wise volatile stores).
  The reference implementation performs no wipes.

## Results

| Size | Opt | `t_sha256` MiB/s | `B-Con` MiB/s | Ratio |
| :- | :- | -: | -: | -: |
| 64 B | -O2 | 178.3 | 169.8 | 1.050× |
| 64 B | -O3 | 180.6 | 174.3 | 1.036× |
| 1 KiB | -O2 | 370.4 | 312.2 | 1.186× |
| 1 KiB | -O3 | 365.8 | 309.7 | 1.181× |
| 64 KiB | -O2 | 394.6 | 325.6 | 1.212× |
| 64 KiB | -O3 | 393.1 | 325.5 | 1.208× |
| 1 MiB | -O2 | 395.3 | 326.4 | 1.211× |
| 1 MiB | -O3 | 394.4 | 331.8 | 1.189× |

Minimum ratio `1.036×`; every cell at or above `1.00×`.

## Conformance & Capability

- 206 FIPS 180-4 & pattern vectors (5 standard messages including one million
  `"a"`, `P(0)` through `P(200)`) match Python `hashlib.sha256` byte-for-byte;
  extra vectors (million `"a"` in 9-byte updates, `P(1048576)`, family checksum)
  match as well.
- Finalized-state safety: a second `t_sha256_final` or post-final update is
  refused with `T_SHA256_ERR_FINALIZED`; unit tests also verify hex capacity
  reporting, the $2^{61}-1$-byte length limit, and schedule/context wipes.

## Where the Speed Comes From

- Whole blocks are compressed straight from the caller's buffer (zero copy).
- A 16-word rolling schedule window keeps the mandatory wipe at 64 bytes per
  call; the buffered partial block is held as packed big-endian words, so the
  final block is compressed in place and wiped with the context.
- Eight rounds per call on named working variables, one copy per half of the
  window so every window index is a constant; additions avoid unsigned
  wraparound in a form GCC folds to a single `add` at `-O2` and `-O3`.
