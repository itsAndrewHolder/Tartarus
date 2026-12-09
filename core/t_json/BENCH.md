# `t_json` Benchmark & Conformance Report

Throughput and conformance benchmark for `t_json` (Tartarus Tier 0 C89 JSON tokenizer and string escaper) compared against a widely used reference JSON tokenizer (pinned commit, strict mode with parent links so both sides produce identical token arrays). The measurements come from Tartarus's private benchmark harness.

## Method

- Both tokenizers are linked into one process behind identical adapters (init,
  then one parse of the whole document into the same token storage), compiled
  with the same flags: `gcc -std=c99 -O2` or `-O3`, default target (x86-64
  baseline), no LTO.
- Five payload profiles generated from a fixed seed, about 1 MiB each: small
  objects, long strings, numbers, deep nesting (60 levels), mixed (lock/report
  style with UTF-8 text).
- Interleaved: 15 rounds per cell; each round times both, alternating which
  goes first; 16 parses (about 16 MiB) per timing; the median per
  implementation is compared. Ratio = reference time / `t_json` time (above 1
  means `t_json` is faster).
- Host: AMD Ryzen 7 7840U, GCC 16.2.1, 2026-12-08; AC power, performance
  profile, process pinned to one core (`taskset -c 15`). Two full runs; each
  cell shows the run with the lower ratio.
- Release rule: every cell at or above `1.00×` in both runs, and no cell below
  the previous release's kernel, measured in the same session, by more than the
  spread between the two runs (A/A noise).
- `t_json` keeps every safety and RFC 8259 check on the measured path: full
  RFC 8259 grammar, UTF-8 validation of strings, surrogate-pair checks on `\u`
  escapes, the 64-level depth limit, and `t_assert` (active in every build).

## Results

| Profile | Opt | Tokens | `t_json` MiB/s | reference MiB/s | Ratio |
| :- | :- | -: | -: | -: | -: |
| small objects | -O2 | 162,020 | 1060.5 | 1031.2 | 1.028× |
| small objects | -O3 | 162,020 | 1171.2 | 1072.4 | 1.092× |
| long strings | -O2 | 383 | 2492.0 | 1711.4 | 1.456× |
| long strings | -O3 | 383 | 2692.1 | 1642.7 | 1.639× |
| numbers | -O2 | 111,096 | 728.5 | 699.8 | 1.041× |
| numbers | -O3 | 111,096 | 714.1 | 703.4 | 1.015× |
| deep nesting | -O2 | 374,648 | 455.1 | 58.0 | 7.848× |
| deep nesting | -O3 | 374,648 | 473.5 | 59.5 | 7.952× |
| mixed | -O2 | 80,802 | 1565.5 | 1464.2 | 1.069× |
| mixed | -O3 | 80,802 | 1697.8 | 1498.1 | 1.133× |

Minimum ratio `1.015×` (numbers, `-O3`); every cell at or above `1.00×`. The
numbers cell is the thinnest: both sides are bound by branch mispredictions on
random digit counts.

## Conformance & Capability

Verified against Python `json` as an independent RFC 8259 reference:

- **Parser corpus:** 50,403 documents (158 seeds, 50,000 fixed-seed mutants,
  240 nesting sweeps from 1 to 80 levels, plus the 5 benchmark profiles).
  `t_json` accepts exactly what RFC 8259 / Python `json` accepts (nesting above
  64 refused by design); on all 4,629 documents accepted by both tokenizers,
  token arrays are identical.
- **RFC 8259 edge cases:** the reference tokenizer accepts 7,870 invalid documents and rejects
  1,336 valid documents that `t_json` classifies correctly.
- **Resumption:** every prefix of a 3,917-byte mixed document resumes to the
  full result in token mode and in count mode; `T_JSON_ERR_NOMEM` retry at
  every storage capacity from 0 to 327 resumes cleanly.
- **Escaper:** 85,792 inputs (all single bytes, all byte pairs, random strings):
  23,353 accepted outputs equal `json.dumps` (non-ASCII preserved) and
  round-trip through `t_json_parse`; 62,439 malformed UTF-8 inputs are refused.

## Where the Speed Comes From

- One pass: each byte is classified once through a 256-entry table, and a state
  machine indexed by state and class picks the action, so grammar validation
  costs a table load rather than a branch chain.
- Closing a container follows a stored link to the open container (`cont`), so
  close cost is $O(1)$ regardless of nesting depth (the deep nesting profile).
- Strings: tight loop over plain bytes, exiting only for `"`, `\`, control
  bytes, and UTF-8 lead bytes.
- Numbers: a small DFA runs alongside the scan loop; loop exit depends only on
  byte class, avoiding unpredictable branches on sign/fraction/exponent shape.
- Literals: one fixed four-byte comparison when the full word is in the buffer.
- Parser state is held in a local copy written back once per call so the
  compiler keeps it in registers.
