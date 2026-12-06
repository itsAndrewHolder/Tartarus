# `core/t_json` behavioural spec (clean room, Rev 8.2 / CP 4.0c)

Spec role (Team A) document. It describes behaviour only. It is written from
RFC 8259 (The JavaScript Object Notation Data Interchange Format, December
2017, sections 2 to 9), RFC 3629 (UTF-8, section 4) for well-formed byte
sequences, RFC 7493 (I-JSON, section 2.1) for the surrogate rule, the observable
behaviour of the pinned upstream tokenizer (jsmn, run as a black box in its
strict mode with parent links) and Tartarus's own decisions. The implementer
(Team B) works from this file alone, in a session that never sees the upstream
source or the slice's previous implementation.

## Purpose

`t_json` turns a JSON text held in a caller's byte buffer into a flat array of
tokens without copying or decoding anything (zero-copy): each token records its
kind, the byte span it covers, how many direct members it has and the index of
the token that holds it. It also escapes a byte string into the body of a JSON
string literal with exact capacity reporting. It is a Tier 0 slice: portable
ISO C89, freestanding, no allocation, no global mutable state, no recursion and
no function-like macros (Tier 0 preprocessor policy). Its users inside Tartarus
are `core/t_lock` (reading `.tartarus-lock.json`), `tools/tartarus-core` (JSON
output) and `core/t_cscan/cli` (JSON output).

Unlike the upstream, which accepts many texts that are not JSON, this slice
accepts exactly the JSON texts of RFC 8259 that are also well-formed UTF-8 with
no unpaired surrogate escapes, and nests at most 64 levels deep.

## Public Contract & Invariants

Notation used in this file. Byte offsets count from 0. In vector tables an
input or output is shown between backticks, where every printable ASCII
character stands for itself, and `<hh>` stands for the single byte with
hexadecimal value hh (used for every byte outside 0x20 to 0x7E, for the
characters less-than, backtick and vertical bar, and for a space at either end).
Token lists use the form `K start end size parent` per token, tokens separated by
semicolons, where K is O (object), A (array), S (string) or P (primitive).

Names. The public surface keeps the names its callers already use, with the
v0.4.0 status type (Tartarus decision Q29: every fallible function returns a
status and reports counts through out-pointers):

- Token kinds, unsigned 32-bit constants: `T_JSON_UNDEFINED` = 0 (never in a
  finished token), `T_JSON_OBJECT` = 1, `T_JSON_ARRAY` = 2, `T_JSON_STRING` = 4,
  `T_JSON_PRIMITIVE` = 8 (numbers and the literal names `true`, `false`, `null`).
- `T_JSON_NONE`: the signed 32-bit value -1, the parent of a top-level token.
- `T_JSON_MAX_LIMIT`: the unsigned 32-bit value 0x7FFFFFFF, the largest input
  length (and largest escaped length) the slice accepts, so every offset fits a
  signed 32-bit token field. It is spelled so that it is an unsigned 32-bit
  constant, with no diagnostic and no negative value, on a compiler whose
  `int` has 16 bits.
- `T_JSON_MAX_DEPTH`: an enumeration constant (the header line reads
  `T_JSON_MAX_DEPTH = 64`), the deepest container nesting accepted.
- Status type `t_json_status_t`, an enumeration with exactly these members:
  `T_JSON_OK` (value 0), `T_JSON_ERR_ARG`, `T_JSON_ERR_NOMEM`,
  `T_JSON_ERR_INVAL`, `T_JSON_ERR_PART`, `T_JSON_ERR_DEPTH`,
  `T_JSON_ERR_CAPACITY`. Every member is non-negative and distinct from every
  other member, so no status can be confused with `T_JSON_NONE` or with a
  count. No status is spelled as a cast negative number.
- Token type `t_json_tok_t`, a complete object type with exactly these public
  members, which callers read directly: `type` (unsigned 32-bit, one of the
  kinds), `start` and `end` (signed 32-bit byte offsets), `size` (unsigned
  32-bit), `parent` (signed 32-bit token index or `T_JSON_NONE`).
- Parser type `t_json_parser_t`: a complete object type, so callers can place
  it on the stack. Callers never read or write its members; its layout is the
  implementer's choice. It must be small: fixed-size state only (cursor,
  token counter, innermost open container, grammar and depth state), never a
  buffer proportional to the input. After a partial result it either carries
  the state of an unfinished string, escape or UTF-8 sequence, or rolls back
  to the first byte of the unfinished token; either way the resumption rule
  below holds.
- Functions:
  - `t_json_init(p)` returns `t_json_status_t`: puts the parser into its
    initial state. `T_JSON_ERR_ARG` when `p` is null. Valid on any parser,
    including one never initialised or one that has finished.
  - `t_json_parse(p, buf, len, tokens, max_tokens, out_count)` returns
    `t_json_status_t`. `buf` points to `len` input bytes (Tartarus unsigned
    8-bit), `len` and `max_tokens` are unsigned 32-bit counts, `tokens` points
    to storage for `max_tokens` tokens, and `out_count` points to an unsigned
    32-bit count that receives the number of tokens on success.
  - `t_json_escape_str(src, src_len, dst, dst_cap, out_len)` returns
    `t_json_status_t`: escapes `src_len` bytes at `src` into `dst`, which holds
    `dst_cap` bytes, and reports the escaped length through `out_len`.

Parse modes. With `tokens` not null the parser fills tokens (token mode). With
`tokens` null and `max_tokens` 0 it fills nothing and only counts the tokens a
token-mode parse would produce (count mode); count mode never answers
`T_JSON_ERR_NOMEM`, and otherwise gives the same status a token-mode parse with
unlimited storage would give. To learn how much storage a text needs after
`T_JSON_ERR_NOMEM`, call `t_json_init` on the parser and parse the same input
in count mode: init is the only sanctioned way to change mode.

What is accepted. Exactly one JSON value as RFC 8259 section 2 defines a JSON
text, with optional whitespace (space 0x20, tab 0x09, line feed 0x0A, carriage
return 0x0D) before and after it. A top-level value may be any value, scalars
included. Numbers follow RFC 8259 section 6 exactly (optional minus, no leading
zero before another digit, a fraction needs a digit after the point, an exponent
needs a digit after the optional sign); their size is not limited, because
nothing is converted. Literal names are lowercase `true`, `false`, `null`.
Inside a string: no raw byte 0x00 to 0x1F; a backslash is followed by one of
the quote, backslash, slash, `b`, `f`, `n`, `r`, `t`, or `u` plus exactly four
hexadecimal digits of either case; a `\u` escape whose value is a high
surrogate (D800 to DBFF) must be followed at once by a `\u` escape whose value
is a low surrogate (DC00 to DFFF), and a low-surrogate escape never stands
alone; every byte 0x80 or above belongs to a well-formed UTF-8 sequence of RFC
3629 section 4 (no overlong forms, no encoded surrogates ED A0 to ED BF, nothing
above U+10FFFF, no stray continuation bytes, no lead bytes C0, C1 or F5 to FF).
Byte 0x7F and the byte sequence EF BB BF are ordinary content inside a string.
A byte order mark before the text is not whitespace and is refused. A zero
byte is an ordinary input byte: inside a string it is a refused control byte,
elsewhere it is not part of the grammar. The parser reads only `buf[0]` to
`buf[len - 1]`.

Token model, for a successful parse with count n (all checked by the vectors):

1. Tokens appear in the order of their first byte in the input (pre-order),
   one per value and one per object key. A key is a string token.
2. Spans: an object or array token starts at its opening bracket and ends one
   past its closing bracket; a string token starts just after its opening
   quote and ends at its closing quote (the raw bytes between the quotes,
   escapes not decoded); a primitive token covers exactly its bytes.
   So 0 <= start <= end <= len for every token.
3. Parent links: a top-level value has parent `T_JSON_NONE`; an array element's
   parent is the array; a key's parent is its object; a value inside an object
   has its key as parent. Every parent index is less than the token's own
   index. So the token right after a key token is the first token of that
   key's value (callers such as `core/t_lock` rely on this).
4. Sizes: an object's size is its number of keys; a key's size is 1; an array's
   size is its number of elements; every other token has size 0. Equivalently,
   every token's size equals the number of tokens whose parent is that token.
5. `*out_count` = n, and tokens n and above are not written.

Status rules for `t_json_parse` (precedence from first to last):

1. Argument errors, `T_JSON_ERR_ARG`, checked before any input byte is read and
   leaving the parser, the tokens and `*out_count` unchanged: `p` null;
   `out_count` null; `buf` null with `len` greater than 0; `tokens` null with
   `max_tokens` greater than 0; `len` greater than `T_JSON_MAX_LIMIT`; the
   parser has already finished (its last parse answered `T_JSON_OK`,
   `T_JSON_ERR_INVAL` or `T_JSON_ERR_DEPTH`) and was not initialised since.
   `buf` null with `len` 0 is an empty input, not an argument error.
2. Otherwise the input is scanned from left to right and the first problem
   found decides. At one position the order is: a byte the grammar does not
   allow there gives `T_JSON_ERR_INVAL`; opening a container while 64 are
   already open gives `T_JSON_ERR_DEPTH`; needing a token when `max_tokens`
   tokens are already in use gives `T_JSON_ERR_NOMEM` (an object or array
   needs its token when its opening bracket is read, a string when its closing
   quote is read, a primitive when its last byte is known). The scan stops at
   the first failing position: a problem further right is never reported.
3. Reaching the end of the input while the bytes so far are a proper prefix of
   some accepted text gives `T_JSON_ERR_PART`. A top-level number or literal
   that runs to the end of the input is complete (so `12` is accepted, not
   partial), while one inside an open container is partial, because its
   container is still open.
4. Otherwise `T_JSON_OK`.

`*out_count` is written only on `T_JSON_OK`. On any status other than
`T_JSON_OK` and `T_JSON_ERR_ARG` the tokens below `max_tokens` hold the
parser's own partial state: callers must not interpret them, but a resumed
call on the same parser reads exactly what the previous call left there.
Tokens at or above `max_tokens` are never written in any case.

Resumption (the upstream's streaming behaviour, kept). After
`T_JSON_ERR_PART` or `T_JSON_ERR_NOMEM` the parser has not finished. A further
parse call on the same parser, without init, whose input starts with the same
bytes as before (the same length or longer) and whose token storage starts with
the same contents the previous call left (the same storage, or larger storage
holding a copy of them), continues the work, and its final result (status,
`*out_count` and every token) is identical to a single parse of the final input
with the final storage on a freshly initialised parser. A repeated call with
the same arguments after `T_JSON_ERR_PART` or `T_JSON_ERR_NOMEM` answers the
same status again. Count mode resumes the same
way with `tokens` null. Mixing modes, shortening the input, changing bytes
already passed, or calling parse on a parser never initialised is outside the
contract (caller error, part of the unverified boundary); the parser must still
never read at or past `len`, never write at or past `max_tokens`, and never loop
without bound because of it.

Escaping (`t_json_escape_str`). The output is the body of a JSON string
literal, without the surrounding quotes and without any terminating byte. The
quote 0x22 becomes backslash-quote, the backslash 0x5C becomes two backslashes,
0x08, 0x0C, 0x0A, 0x0D and 0x09 become the two-byte escapes `\b`, `\f`, `\n`,
`\r`, `\t`, every other byte from 0x00 to 0x1F becomes `\u00` followed by two
lowercase hexadecimal digits, and every other byte is copied unchanged (the
slash and 0x7F included). The input must be well-formed UTF-8 by the same
byte-level rule as string content above, except that a sequence cut off by the
end of the input is `T_JSON_ERR_INVAL` (the escaper has no partial status).
Let R be the escaped length.

1. `T_JSON_ERR_ARG` (nothing read, nothing written, `*out_len` unchanged):
   `out_len` null; `src` null with `src_len` greater than 0; `dst` null with
   `dst_cap` greater than 0; `src_len` greater than `T_JSON_MAX_LIMIT`; R
   greater than `T_JSON_MAX_LIMIT` (the length pass may stop as soon as R
   passes the limit, and its arithmetic never wraps; this case needs hundreds
   of MiB of input, so only the formal harness covers it).
2. `T_JSON_ERR_INVAL` when the input is not well-formed UTF-8 (including a
   multi-byte sequence cut off by the end of the input): nothing written,
   `*out_len` unchanged.
3. `T_JSON_ERR_CAPACITY` when R is greater than `dst_cap`: nothing written to
   `dst`, `*out_len` = R. With `dst` null and `dst_cap` 0 this is the size
   query.
4. Otherwise `T_JSON_OK`: exactly R bytes written to `dst[0]` to `dst[R - 1]`,
   bytes from `dst[R]` on untouched, `*out_len` = R. An empty input gives R = 0
   and `T_JSON_OK` even with `dst` null and `dst_cap` 0.

Escaper invariants: no read at or past `src_len`, no write at or past
`dst_cap`; a call that does not answer `T_JSON_OK` writes nothing to `dst`
(the length is fully known before the first output byte is written, two
passes or an equivalent); round trip: for every input the escaper accepts,
the output with a quote added at each end is accepted by `t_json_parse` as a
single string token covering exactly the escaped bytes, and decoding it per RFC
8259 gives the input back.

General invariants (both functions): no global mutable state, no allocation, no
recursion, no I/O; nesting depth during a parse never exceeds
`T_JSON_MAX_DEPTH`; every loop is bounded by `len`, `src_len` or a constant.

Structure and performance requirements (checked by gates and tools, not by
vectors):

- Byte classification in the scanning loops uses read-only 256-entry tables
  indexed by the byte value (one lookup per byte decides whether a byte can be
  skipped in the fast path of a string, is whitespace, ends a primitive, and so
  on), not chains of comparisons. How many tables and which classes is the
  implementer's choice, and so is their placement (file-scope or block-scope
  read-only static storage, whichever MISRA C:2025 Rule 8.9 asks for). The
  escaper may use a 256-entry escaped-length table.
- Every function body is at most 40 lines (Tartarus decision Q31). No
  recursion (Q22). Zero MISRA C:2025 deviations (Q39).
- Throughput is at least 1.00x the pinned upstream on every one of the five
  payload profiles below, at both -O2 and -O3, measured by the head-to-head
  bench tool. The implementer may run that tool on file paths but never opens
  the upstream's source. Strictness is never dropped to win a cell.
- The formal harness proves, with concrete data and symbolic control (cursor
  position, split points, capacities, depth) as the CP 4.0b lesson asks: the
  depth never exceeds `T_JSON_MAX_DEPTH`; no read at or past `len` or `src_len`;
  no token write at or past `max_tokens`; no escaper write at or past `dst_cap`;
  `T_JSON_ERR_CAPACITY` and `T_JSON_ERR_INVAL` leave `dst` untouched; on
  `T_JSON_OK` the escaper wrote exactly R bytes and R is at most `dst_cap`. The
  `cbmc_unwind` bound in `tartarus.json` fits every loop, loops in called functions
  included.
- `test_class_tables_match_predicates` reaches the tables without global
  mutable state and without conditional compilation (Tier 0 allows neither);
  the implementer chooses the seam, for example an internal lookup function the
  host test can call for all 256 byte values.

## Edge Cases & Error Semantics

| Situation | Result |
| :- | :- |
| `p` null (init or parse) | `T_JSON_ERR_ARG` |
| `out_count` null | `T_JSON_ERR_ARG`; nothing read |
| `buf` null and `len` 0 | empty input: `T_JSON_ERR_PART` (no value yet) |
| `buf` null and `len` greater than 0 | `T_JSON_ERR_ARG` |
| `tokens` null and `max_tokens` 0 | count mode |
| `tokens` null and `max_tokens` greater than 0 | `T_JSON_ERR_ARG` |
| `tokens` not null and `max_tokens` 0 | token mode with no room: `T_JSON_ERR_NOMEM` as soon as a token is needed |
| `len` greater than `T_JSON_MAX_LIMIT` | `T_JSON_ERR_ARG`; nothing read |
| parse again after `T_JSON_OK`, `T_JSON_ERR_INVAL` or `T_JSON_ERR_DEPTH` without init | `T_JSON_ERR_ARG`; parser, tokens and count unchanged |
| parse again after `T_JSON_ERR_PART` or `T_JSON_ERR_NOMEM` | resumes (see Resumption) |
| init on a finished parser | `T_JSON_OK`; parser fresh again |
| input empty or only whitespace | `T_JSON_ERR_PART` |
| anything but whitespace after the top-level value (a second value, a stray bracket, a zero byte) | `T_JSON_ERR_INVAL` |
| 64 nested containers | accepted |
| a 65th nested container opened | `T_JSON_ERR_DEPTH` at its opening bracket, unless an earlier position already failed |
| raw byte 0x00 to 0x1F inside a string (tab and line feed included) | `T_JSON_ERR_INVAL` |
| unpaired surrogate escape, or a high surrogate followed by anything but a low-surrogate escape | `T_JSON_ERR_INVAL` |
| input ends inside a string, an escape, a UTF-8 sequence, a number that needs more digits or a literal name | `T_JSON_ERR_PART` |
| ill-formed UTF-8 byte inside a string | `T_JSON_ERR_INVAL` |
| any byte 0x80 or above outside a string | `T_JSON_ERR_INVAL` |
| several problems | the leftmost decides; at one position INVAL before DEPTH before NOMEM |
| escape: `out_len` null | `T_JSON_ERR_ARG` |
| escape: `src` null and `src_len` 0 | `T_JSON_OK`, `*out_len` = 0 |
| escape: `src` null and `src_len` greater than 0 | `T_JSON_ERR_ARG` |
| escape: `dst` null and `dst_cap` 0, R greater than 0 | `T_JSON_ERR_CAPACITY`, `*out_len` = R (size query) |
| escape: `dst` null and `dst_cap` greater than 0 | `T_JSON_ERR_ARG` |
| escape: `dst_cap` = R | `T_JSON_OK`, R bytes written, nothing after them |
| escape: `dst_cap` = R - 1 | `T_JSON_ERR_CAPACITY`, `dst` untouched, `*out_len` = R |
| escape: `src_len` greater than `T_JSON_MAX_LIMIT` | `T_JSON_ERR_ARG`; nothing read |
| escape: ill-formed UTF-8, or a sequence cut by the end of the input | `T_JSON_ERR_INVAL`, `dst` and `*out_len` untouched; precedes the capacity check |

Caller migration (done by the implementer in the same checkpoint). Both
functions now return `t_json_status_t`, and success is `T_JSON_OK`, which is 0:
every caller that compared the old escaper result with the Tartarus true value
or read the parse result as a token count must be rewritten, or it will
silently invert. Known sites: `core/t_lock/t_lock.c` (parse result used as the
count), `tools/tartarus-core/main.c`, `core/t_cscan/cli/cscan_main.c` and
`tools/tartarus-lint/src/json_out.cpp` (escaper result compared with true),
plus the C fixtures inside the Go tests (`internal/export`, `internal/e2e`).
A UTF-8 sequence split across two escape calls is ill-formed in each call, so a
caller escaping a long string in pieces must cut it only between sequences (or
use the size query and escape it whole), and must never drop a chunk silently
on `T_JSON_ERR_INVAL`. A caller that must print bytes that are not UTF-8 (for
example a file name) handles `T_JSON_ERR_INVAL` itself, for example by
substituting a replacement character.

## Black-Box Test Vectors

How they were computed. Every expected result below was produced by a Team A
reference tool and never typed by hand. Acceptance was checked against Python's
`json` module (input decoded as strict UTF-8, `NaN` and `Infinity` refused, a
byte order mark refused, every decoded string re-encoded as strict UTF-8 so an
unpaired surrogate is refused, nesting counted up to 64); token lists were
checked against the pinned upstream, run as a black box in its strict mode with
parent links, on every input it accepts; where the upstream refuses a valid text
the reference token model above decides. A further 60,000 randomly mutated
inputs agreed between the reference tool and the oracle (7,085 of them
accepted, all with tokens equal to the upstream's where it accepted them).

Accepted texts (token mode with ample storage; `*out_count` is the number of
tokens listed; count mode gives the same count):

| Id | Input | Tokens |
| :- | :- | :- |
| A01 | `{}` | O 0 2 0 -1 |
| A02 | `[]` | A 0 2 0 -1 |
| A03 | `[{},{}]` | A 0 7 2 -1; O 1 3 0 0; O 4 6 0 0 |
| A04 | `{"a":0}` | O 0 7 1 -1; S 2 3 1 0; P 5 6 0 1 |
| A05 | `{"a":[]}` | O 0 8 1 -1; S 2 3 1 0; A 5 7 0 1 |
| A06 | `{"a":{},"b":{}}` | O 0 15 2 -1; S 2 3 1 0; O 5 7 0 1; S 9 10 1 0; O 12 14 0 3 |
| A07 | `{<0A> "Day": 26,<0A> "Month": 9,<0A> "Year": 12<0A> }` | O 0 41 3 -1; S 4 7 1 0; P 10 12 0 1; S 16 21 1 0; P 24 25 0 3; S 29 33 1 0; P 36 38 0 5 |
| A08 | `{"a": 0, "b": "c"}` | O 0 18 2 -1; S 2 3 1 0; P 6 7 0 1; S 10 11 1 0; S 15 16 0 3 |
| A09 | `[10]` | A 0 4 1 -1; P 1 3 0 0 |
| A10 | `{"boolVar" : true }` | O 0 19 1 -1; S 2 9 1 0; P 13 17 0 1 |
| A11 | `{"boolVar" : false }` | O 0 20 1 -1; S 2 9 1 0; P 13 18 0 1 |
| A12 | `{"nullVar" : null }` | O 0 19 1 -1; S 2 9 1 0; P 13 17 0 1 |
| A13 | `{"intVar" : 12}` | O 0 15 1 -1; S 2 8 1 0; P 12 14 0 1 |
| A14 | `{"floatVar" : 12.345}` | O 0 21 1 -1; S 2 10 1 0; P 14 20 0 1 |
| A15 | `{"strVar" : "hello world"}` | O 0 26 1 -1; S 2 8 1 0; S 13 24 0 1 |
| A16 | `{"strVar" : "escapes: \/\r\n\t\b\f\"\\"}` | O 0 40 1 -1; S 2 8 1 0; S 13 38 0 1 |
| A17 | `{"strVar": ""}` | O 0 14 1 -1; S 2 8 1 0; S 12 12 0 1 |
| A18 | `{"a":"\uAbcD"}` | O 0 14 1 -1; S 2 3 1 0; S 6 12 0 1 |
| A19 | `{"a":"str\u0000"}` | O 0 17 1 -1; S 2 3 1 0; S 6 15 0 1 |
| A20 | `{"a":"\uFFFFstr"}` | O 0 17 1 -1; S 2 3 1 0; S 6 15 0 1 |
| A21 | `{"a":["\u0280"]}` | O 0 16 1 -1; S 2 3 1 0; A 5 15 1 1; S 7 13 0 2 |
| A22 | `{"key {1": 1234}` | O 0 16 1 -1; S 2 8 1 0; P 11 15 0 1 |
| A23 | `{"key": 1}` | O 0 10 1 -1; S 2 5 1 0; P 8 9 0 1 |
| A24 | `{"x": "va\\ue", "y": "value y"}` | O 0 31 2 -1; S 2 3 1 0; S 7 13 0 1; S 17 18 1 0; S 22 29 0 3 |
| A25 | `[ 1, true, [123, "hello"]]` | A 0 26 3 -1; P 2 3 0 0; P 5 9 0 0; A 11 25 2 0; P 12 15 0 3; S 18 23 0 3 |
| A26 | `0` | P 0 1 0 -1 |
| A27 | `-0` | P 0 2 0 -1 |
| A28 | `"x"` | S 1 2 0 -1 |
| A29 | `true` | P 0 4 0 -1 |
| A30 | `<20>null<20>` | P 1 5 0 -1 |
| A31 | `1e5` | P 0 3 0 -1 |
| A32 | `-12.5E-3` | P 0 8 0 -1 |
| A33 | `0.0e+0` | P 0 6 0 -1 |
| A34 | `123456789012345678901234567890` | P 0 30 0 -1 |
| A35 | `[-1,0.5,1E2,2e-2]` | A 0 17 4 -1; P 1 3 0 0; P 4 7 0 0; P 8 11 0 0; P 12 16 0 0 |
| A36 | `{"":""}` | O 0 7 1 -1; S 2 2 1 0; S 5 5 0 1 |
| A37 | `"\uD83D\uDE00"` | S 1 13 0 -1 |
| A38 | `"\ud800\udc00"` | S 1 13 0 -1 |
| A39 | `"caf<C3><A9> <E2><82><AC> <F0><9F><98><80>"` | S 1 15 0 -1 |
| A40 | `"<7F>"` | S 1 2 0 -1 |
| A41 | `"/"` | S 1 2 0 -1 |
| A42 | `[[],[[]],{}]` | A 0 12 3 -1; A 1 3 0 0; A 4 8 1 0; A 5 7 0 2; O 9 11 0 0 |
| A43 | `{"a":{"b":{"c":[1,{"d":null}]}}}` | O 0 32 1 -1; S 2 3 1 0; O 5 31 1 1; S 7 8 1 2; O 10 30 1 3; S 12 13 1 4; A 15 29 2 5; P 16 17 0 6; O 18 28 1 6; S 20 21 1 8; P 23 27 0 9 |
| A44 | `<20><09><0D><0A>{ "k" : [ 1 , 2 ] } <09><0D><0A>` | O 4 23 1 -1; S 7 8 1 0; A 12 21 2 1; P 14 15 0 2; P 18 19 0 2 |
| A45 | `"<EF><BB><BF>"` | S 1 4 0 -1 |
| A46 | the tile-map document below | see below |
| A47 | `"<C2><80>"` | S 1 3 0 -1 |
| A48 | `"<DF><BF>"` | S 1 3 0 -1 |
| A49 | `"<E0><A0><80>"` | S 1 4 0 -1 |
| A50 | `"<ED><9F><BF>"` | S 1 4 0 -1 |
| A51 | `"<EE><80><80>"` | S 1 4 0 -1 |
| A52 | `"<F0><90><80><80>"` | S 1 5 0 -1 |
| A53 | `"<F4><8F><BF><BF>"` | S 1 5 0 -1 |

A46 (the upstream's long tile-map document, 457 bytes) is this text, without
line breaks (each line below continues the previous one directly; there is one
space where a line ends with a comma):

```text
{ "height":10, "layers":[ { "data":[6,6], "height":10,
"name":"Calque de Tile 1", "opacity":1, "type":"tilelayer", "visible":true,
"width":10, "x":0, "y":0 }], "orientation":"orthogonal", "properties": { },
"tileheight":32, "tilesets":[ { "firstgid":1,
"image":"..\/images\/tiles.png", "imageheight":64, "imagewidth":160,
"margin":0, "name":"Tiles", "properties":{}, "spacing":0, "tileheight":32,
"tilewidth":32 }], "tilewidth":32, "version":1, "width":10 }
```

Expected: `T_JSON_OK`, 61 tokens; token 0 is `O 0 457 9 -1`, token 3 is
`S 16 22 1 0`, token 60 is `P 453 455 0 59`, and 9 tokens have parent 0.

Refused texts (status in token mode with ample storage and in count mode):

| Id | Input | Status |
| :- | :- | :- |
| R01 | `{"a"<0A>0}` | `T_JSON_ERR_INVAL` |
| R02 | `{"a", 0}` | `T_JSON_ERR_INVAL` |
| R03 | `{"a": {2}}` | `T_JSON_ERR_INVAL` |
| R04 | `{"a": {2: 3}}` | `T_JSON_ERR_INVAL` |
| R05 | `{"a": {"a": 2 3}}` | `T_JSON_ERR_INVAL` |
| R06 | `{"a": 1]` | `T_JSON_ERR_INVAL` |
| R07 | `{"a":"str\uFFGFstr"}` | `T_JSON_ERR_INVAL` |
| R08 | `{"a":"str\u@FfF"}` | `T_JSON_ERR_INVAL` |
| R09 | `{{"a":["\u028"]}` | `T_JSON_ERR_INVAL` |
| R10 | `"key 1": 1234}` | `T_JSON_ERR_INVAL` |
| R11 | `{"key 1": 1234` | `T_JSON_ERR_PART` |
| R12 | `{"key 1": 1234}}` | `T_JSON_ERR_INVAL` |
| R13 | `"key 1"}: 1234` | `T_JSON_ERR_INVAL` |
| R14 | `{"key 1":{"key 2": 1234}` | `T_JSON_ERR_PART` |
| R15 | `{true: 1}` | `T_JSON_ERR_INVAL` |
| R16 | `{1: 1}` | `T_JSON_ERR_INVAL` |
| R17 | `{{"key": 1}: 2}` | `T_JSON_ERR_INVAL` |
| R18 | `{[1,2]: 2}` | `T_JSON_ERR_INVAL` |
| R19 | `{ "name" : "Jack", "age" : 27 } { "name" : "Anna",<20>` | `T_JSON_ERR_INVAL` |
| R20 | `{"a"}` | `T_JSON_ERR_INVAL` |
| R21 | `{"a": 1, "b"}` | `T_JSON_ERR_INVAL` |
| R22 | `{"a","b":1}` | `T_JSON_ERR_INVAL` |
| R23 | `{"a":1,}` | `T_JSON_ERR_INVAL` |
| R24 | `{"a":"b":"c"}` | `T_JSON_ERR_INVAL` |
| R25 | `{,}` | `T_JSON_ERR_INVAL` |
| R26 | `[10}` | `T_JSON_ERR_INVAL` |
| R27 | `[1,,3]` | `T_JSON_ERR_INVAL` |
| R28 | `["a": 1]` | `T_JSON_ERR_INVAL` |
| R29 | `key1: "value"<0A>key2 : 123` | `T_JSON_ERR_INVAL` |
| R30 | `a: 0garbage` | `T_JSON_ERR_INVAL` |
| R31 | `"key {1": 1234` | `T_JSON_ERR_INVAL` |
| R32 | (empty) | `T_JSON_ERR_PART` |
| R33 | `<20> <20>` | `T_JSON_ERR_PART` |
| R34 | `[` | `T_JSON_ERR_PART` |
| R35 | `[1,` | `T_JSON_ERR_PART` |
| R36 | `{"a":` | `T_JSON_ERR_PART` |
| R37 | `{"a"` | `T_JSON_ERR_PART` |
| R38 | `01` | `T_JSON_ERR_INVAL` |
| R39 | `-` | `T_JSON_ERR_PART` |
| R40 | `1.` | `T_JSON_ERR_PART` |
| R41 | `.5` | `T_JSON_ERR_INVAL` |
| R42 | `1.e5` | `T_JSON_ERR_INVAL` |
| R43 | `+1` | `T_JSON_ERR_INVAL` |
| R44 | `1e` | `T_JSON_ERR_PART` |
| R45 | `1e+` | `T_JSON_ERR_PART` |
| R46 | `-a` | `T_JSON_ERR_INVAL` |
| R47 | `tru` | `T_JSON_ERR_PART` |
| R48 | `trux` | `T_JSON_ERR_INVAL` |
| R49 | `nul` | `T_JSON_ERR_PART` |
| R50 | `True` | `T_JSON_ERR_INVAL` |
| R51 | `NaN` | `T_JSON_ERR_INVAL` |
| R52 | `Infinity` | `T_JSON_ERR_INVAL` |
| R53 | `[1 2]` | `T_JSON_ERR_INVAL` |
| R54 | `[true false]` | `T_JSON_ERR_INVAL` |
| R55 | `[1,]` | `T_JSON_ERR_INVAL` |
| R56 | `[,1]` | `T_JSON_ERR_INVAL` |
| R57 | `{} x` | `T_JSON_ERR_INVAL` |
| R58 | `{}{}` | `T_JSON_ERR_INVAL` |
| R59 | `{}<00>` | `T_JSON_ERR_INVAL` |
| R60 | `<0B>{}` | `T_JSON_ERR_INVAL` |
| R61 | `<0C>{}` | `T_JSON_ERR_INVAL` |
| R62 | `[1]]` | `T_JSON_ERR_INVAL` |
| R63 | `[1}` | `T_JSON_ERR_INVAL` |
| R64 | `{"a":1]` | `T_JSON_ERR_INVAL` |
| R65 | `truefalse` | `T_JSON_ERR_INVAL` |
| R66 | `[true1]` | `T_JSON_ERR_INVAL` |
| R67 | `[1true]` | `T_JSON_ERR_INVAL` |
| R68 | `["a""b"]` | `T_JSON_ERR_INVAL` |
| R69 | `"abc` | `T_JSON_ERR_PART` |
| R70 | `"a\` | `T_JSON_ERR_PART` |
| R71 | `"\x"` | `T_JSON_ERR_INVAL` |
| R72 | `"\u12"` | `T_JSON_ERR_INVAL` |
| R73 | `"\u12` | `T_JSON_ERR_PART` |
| R74 | `"\U0041"` | `T_JSON_ERR_INVAL` |
| R75 | `"a<00>b"` | `T_JSON_ERR_INVAL` |
| R76 | `"a<1F>b"` | `T_JSON_ERR_INVAL` |
| R77 | `"a<09>b"` | `T_JSON_ERR_INVAL` |
| R78 | `"a<0A>b"` | `T_JSON_ERR_INVAL` |
| R79 | `'a'` | `T_JSON_ERR_INVAL` |
| R80 | `"\uD800"` | `T_JSON_ERR_INVAL` |
| R81 | `"\uDC00"` | `T_JSON_ERR_INVAL` |
| R82 | `"\uD800\u0041"` | `T_JSON_ERR_INVAL` |
| R83 | `"\uD800x"` | `T_JSON_ERR_INVAL` |
| R84 | `"\uD800\n"` | `T_JSON_ERR_INVAL` |
| R85 | `"\uD800\` | `T_JSON_ERR_PART` |
| R86 | `"\uD800` | `T_JSON_ERR_PART` |
| R87 | `"\uD800\uD800"` | `T_JSON_ERR_INVAL` |
| R88 | `"\uDBFF\uE000"` | `T_JSON_ERR_INVAL` |
| R89 | `"<C0><80>"` | `T_JSON_ERR_INVAL` |
| R90 | `"<C1><BF>"` | `T_JSON_ERR_INVAL` |
| R91 | `"<ED><A0><80>"` | `T_JSON_ERR_INVAL` |
| R92 | `"<F4><90><80><80>"` | `T_JSON_ERR_INVAL` |
| R93 | `"<FF>"` | `T_JSON_ERR_INVAL` |
| R94 | `"<80>"` | `T_JSON_ERR_INVAL` |
| R95 | `"<E2><82>` | `T_JSON_ERR_PART` |
| R96 | `"<E2><82>"` | `T_JSON_ERR_INVAL` |
| R97 | `"<E0><80><80>"` | `T_JSON_ERR_INVAL` |
| R98 | `"<F0><80><80><80>"` | `T_JSON_ERR_INVAL` |
| R99 | `"<F5><80><80><80>"` | `T_JSON_ERR_INVAL` |
| R100 | `<EF><BB><BF>{}` | `T_JSON_ERR_INVAL` |
| R101 | `[<C3><A9>]` | `T_JSON_ERR_INVAL` |
| R102 | `[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[` | `T_JSON_ERR_DEPTH` |
| R103 | `[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[` | `T_JSON_ERR_PART` |
| R104 | `"<E0><9F><BF>"` | `T_JSON_ERR_INVAL` |
| R105 | `"<ED><BF><BF>"` | `T_JSON_ERR_INVAL` |
| R106 | `"<F0><8F><BF><BF>"` | `T_JSON_ERR_INVAL` |
| R107 | `"<E2>(<A1>"` | `T_JSON_ERR_INVAL` |

R102 is 65 opening square brackets; R103 is 64.

Count mode (tokens null, `max_tokens` 0), the upstream's counting corpus:

| Input | `*out_count` |
| :- | :- |
| `{}` | 1 |
| `[]` | 1 |
| `[[]]` | 2 |
| `[[], []]` | 3 |
| `[[], [[]], [[], []]]` | 7 |
| `["a", [[], []]]` | 5 |
| `[[], "[], [[]]", [[]]]` | 5 |
| `[1, 2, 3]` | 4 |
| `[1, 2, [3, "a"], null]` | 7 |

Escaper (R is `*out_len` on `T_JSON_OK`):

| Id | Input | Input length | Status | Output | R |
| :- | :- | :- | :- | :- | :- |
| E01 | (empty) | 0 | `T_JSON_OK` | (empty) | 0 |
| E02 | `abc` | 3 | `T_JSON_OK` | `abc` | 3 |
| E03 | `a"b` | 3 | `T_JSON_OK` | `a\"b` | 4 |
| E04 | `a\b` | 3 | `T_JSON_OK` | `a\\b` | 4 |
| E05 | `/` | 1 | `T_JSON_OK` | `/` | 1 |
| E06 | `<08><0C><0A><0D><09>` | 5 | `T_JSON_OK` | `\b\f\n\r\t` | 10 |
| E07 | `<00>` | 1 | `T_JSON_OK` | `\u0000` | 6 |
| E08 | `<1F>` | 1 | `T_JSON_OK` | `\u001f` | 6 |
| E09 | `<7F>` | 1 | `T_JSON_OK` | `<7F>` | 1 |
| E10 | `<00><01><02><03><04><05><06><07><08><09><0A><0B><0C><0D><0E><0F><10><11><12><13><14><15><16><17><18><19><1A><1B><1C><1D><1E><1F>` | 32 | `T_JSON_OK` | `\u0000\u0001\u0002\u0003\u0004\u0005\u0006\u0007\b\t\n\u000b\f\r\u000e\u000f\u0010\u0011\u0012\u0013\u0014\u0015\u0016\u0017\u0018\u0019\u001a\u001b\u001c\u001d\u001e\u001f` | 172 |
| E11 | `caf<C3><A9>` | 5 | `T_JSON_OK` | `caf<C3><A9>` | 5 |
| E12 | `<F0><9F><98><80>` | 4 | `T_JSON_OK` | `<F0><9F><98><80>` | 4 |
| E13 | `"\` | 2 | `T_JSON_OK` | `\"\\` | 4 |
| E14 | `line1<0A>line2` | 11 | `T_JSON_OK` | `line1\nline2` | 12 |
| E15 | `<C3>` | 1 | `T_JSON_ERR_INVAL` | nothing written | - |
| E16 | `<ED><A0><80>` | 3 | `T_JSON_ERR_INVAL` | nothing written | - |
| E17 | `<C0><AF>` | 2 | `T_JSON_ERR_INVAL` | nothing written | - |
| E18 | `<FF>` | 1 | `T_JSON_ERR_INVAL` | nothing written | - |
| E19 | `a<E2><82>` | 3 | `T_JSON_ERR_INVAL` | nothing written | - |

Named tests (each one is required in `test_t_json.c`):

- `test_accept_table` and `test_reject_table`: every row above, in token mode
  with storage for 64 tokens (A46 with 64 too) and in count mode, checking
  status, count and every token field; unused tokens keep a fill pattern.
- `test_count_mode`: the count table.
- `test_nomem_vs_no_parent`: `[1]` with storage for 1 token answers
  `T_JSON_ERR_NOMEM` and leaves `*out_count` unchanged; with storage for 2 it
  answers `T_JSON_OK`, count 2, `A 0 3 1 -1; P 1 2 0 0`, so the root's parent
  is `T_JSON_NONE` while every status, `T_JSON_ERR_NOMEM` included, is
  non-negative and different from it.
- `test_nomem_retry`: for the input `<20><20>[ 1, true, [123, "hello"]]` (two
  leading spaces), storage of 0 to 5 tokens answers `T_JSON_ERR_NOMEM`; after
  each, a second call on the same parser with storage for 10 tokens that starts
  with a copy of the first call's tokens answers `T_JSON_OK` with
  `A 2 28 3 -1; P 4 5 0 0; P 7 11 0 0; A 13 27 2 0; P 14 17 0 3; S 20 25 0 3`.
- `test_resume_prefixes`: on one parser, feed every prefix of A24 (lengths 1
  to 31) in turn; every call before the last answers `T_JSON_ERR_PART`, the
  last answers `T_JSON_OK` with A24's tokens. Same for A25 (lengths 1 to 26),
  A37 (lengths 1 to 14, a surrogate pair split at every byte) and A39 (lengths
  1 to 16, two-, three- and four-byte UTF-8 split at every byte). Then the
  same four inputs in count mode.
- `test_depth_64_ok`: 64 opening then 64 closing square brackets give
  `T_JSON_OK` with 64 tokens, token k being `A k (128 - k) 1 (k - 1)` for k from
  0 to 62 (token 0's parent is `T_JSON_NONE`) and token 63 `A 63 65 0 62`;
  63 levels of `{"a":` around `[]` (64 levels, 380 bytes) give `T_JSON_OK`
  with 127 tokens; and 63 levels alternating `[` and `{"a":` (starting with
  `[`) around `{}`, closed in order (64 levels, 252 bytes), give `T_JSON_OK`
  with 95 tokens.
- `test_depth_65_fails`: 65 opening then 65 closing square brackets give
  `T_JSON_ERR_DEPTH` with storage for 100 tokens and in count mode, but
  `T_JSON_ERR_NOMEM` with storage for 10 tokens (the leftmost problem wins);
  64 levels of `{"a":` around `[]` give `T_JSON_ERR_DEPTH`, and so does the
  alternating 64-level text above wrapped in one more pair of square brackets;
  starting from a fresh parser, a parse after `T_JSON_ERR_DEPTH` without init
  answers `T_JSON_ERR_ARG`.
- `test_parse_args`: every parse row of the Edge Cases table, including the
  finished-parser rule after `T_JSON_OK` and `T_JSON_ERR_INVAL`, and init
  making the parser usable again. `*out_count` is pre-filled and checked
  unchanged after an argument error, an INVAL row, a DEPTH row and the
  finished-parser row.
- `test_class_tables_match_predicates`: for all 256 byte values, every table
  entry equals a plain predicate written out in the test (whitespace set,
  digits, hexadecimal digits, bytes that need no attention inside a string,
  bytes that end a primitive, and whatever other classes the implementer
  defines).
- `test_escape_exact_fit`: E14 (`line1<0A>line2`, R = 12) into capacity 12
  answers `T_JSON_OK` with the output; into capacity 16 the same, with bytes 12
  to 15 keeping their prior contents.
- `test_escape_one_short`: E14 into capacity 11 answers `T_JSON_ERR_CAPACITY`,
  reports 12, and leaves all 11 bytes as they were.
- `test_escape_size_query`: null output with capacity 0 reports R for E03, E10
  and E14 with `T_JSON_ERR_CAPACITY`, and answers `T_JSON_OK` with 0 for E01.
- `test_escape_control_chars`: E06, E07, E08 and E10 (E10 holds all 32
  control bytes, R = 172).
- `test_escape_over_limit`: `src_len` of `T_JSON_MAX_LIMIT` + 1 with a one-byte
  source answers `T_JSON_ERR_ARG` and changes nothing (the R-over-limit case
  is left to the formal harness).
- `test_escape_rows`: every escaper row, plus every escaper argument row of the
  Edge Cases table.
- `test_escape_roundtrip`: every accepted escaper row's output, with a quote
  added at each end, parses as one string token spanning the output.

Where the heavy vectors run. The locked unit test runs on the 16-bit DOS lane
(15 s fixed budget including boot, roughly 64 KiB of work in total). The tables
and named tests above stay well under that (about 3 KiB of input, the prefix
tests a few KiB more). These heavier vectors run only in the host parity and
bench tool under `scripts/cleanroom/` (to be added by Team C, following the
`sha256-headtohead.sh` pattern), against Python `json` as the independent
oracle and the pinned upstream as the token and speed reference:

- H1, the five bench payloads (about 1 MiB each): accepted by ours, by the
  upstream and by the oracle, with identical token arrays from ours and the
  upstream.
- H2, a fixed-seed random mutation corpus of at least 50,000 inputs grown from
  the accepted table: ours accepts exactly what the oracle accepts (nesting
  above 64 counted as refused); tokens equal the upstream's wherever the
  upstream accepts.
- H3, every-prefix resumption on a 4 KiB mixed document, in token mode and
  count mode.
- H4, a NOMEM retry at every storage size from 0 to the token count of a 4 KiB
  mixed document.
- H5, nesting sweeps from 1 to 80 levels for arrays, objects and alternating
  containers.
- H6, the escaper on all 256 single bytes, all 65,536 byte pairs and 20,000
  random strings, compared with Python `json.dumps` (with non-ASCII kept) on
  input that decodes as UTF-8 and refusal otherwise, each accepted output
  round-tripped through our parser.

Bench payload profiles (generated by the tool from a fixed seed, each about
1 MiB, the same bytes and the same token storage for both sides, interleaved
alternating order in one process, median of the runs, ratio = upstream time /
our time, every cell at least 1.00 at -O2 and at -O3; the upstream is built in
its strict mode with parent links so both produce the same tokens):

1. Small objects: an array of objects with about six short keys each, values
   short strings, small integers, `true`, `false`, `null`.
2. Long strings: an array of ASCII strings of 1 to 4 KiB with an escape about
   every 64 bytes.
3. Numbers: an array of integers, negative numbers, decimals and exponents.
4. Deep nesting: repeated blocks nested 60 levels deep, mixing objects and
   arrays (under the 64 limit).
5. Mixed: an object of arrays and objects in the style of a lock or report
   file, with some UTF-8 text in strings.

## Out-of-Scope / Upstream Gaps

Out of scope: decoding strings or converting numbers (callers do that from the
token spans); JSON text sequences or several top-level values in one input;
comments, trailing commas, single quotes, unquoted keys and other non-JSON
extensions; encodings other than UTF-8; duplicate-key detection (RFC 8259
leaves it to the receiver); reporting the offset of an error; thread safety
beyond one parser per thread; nesting deeper than 64.

Gaps in the pinned upstream that this slice closes (each one shown by a vector
the upstream fails, in its strict mode with parent links):

- The upstream answers a status and a token count through the same signed
  integer, and its "no parent" value equals its out-of-tokens error; this slice
  returns a status enumeration with non-negative members and the count through
  `out_count` (`test_nomem_vs_no_parent`).
- The upstream refuses a top-level number or literal as partial (A26, A27,
  A29, A31 to A34).
- The upstream accepts texts with missing or extra separators, keys without
  values and trailing commas (R20 to R25, R27, R28, R53 to R56, R66 to R68).
- The upstream accepts a second top-level value after the first one (R58) and
  answers a following incomplete value as partial instead of refusing it (R19).
- The upstream treats a zero byte as the end of the input (R59) and gives an
  empty or whitespace-only input zero tokens instead of a partial status (R32,
  R33).
- The upstream accepts raw control bytes inside strings (R76 to R78).
- The upstream accepts unpaired surrogate escapes (R80 to R84, R87, R88) and
  ill-formed UTF-8 (R89 to R94, R96 to R99, R104 to R107).
- The upstream has no nesting limit; this slice refuses the 65th level
  (`T_JSON_ERR_DEPTH`).
- The upstream has no escaper; this slice provides one with an exact
  required-capacity query that never writes on failure.
- Tier 0 forbids function-like macros and recursion, so the slice must reach
  the 1.00x throughput floor without them.
