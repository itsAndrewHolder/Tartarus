# `core/t_sha256` behavioural spec (clean room, Rev 8.2 / CP 4.0b)

Spec role (Team A) document. It describes behaviour only and is written from
NIST FIPS 180-4 (Secure Hash Standard, August 2015, sections 3.2, 4.1.2,
4.2.2, 5.1.1, 5.2.1, 5.3.3 and 6.2; SHA-224's sections 5.3.2 and 6.3 do not
apply) and from Tartarus's own decisions. The implementer
(Team B) works from this file alone, in a session that never sees the upstream
oracle or the slice's previous implementation.

## Purpose

`t_sha256` computes the SHA-256 message digest of a byte string exactly as
FIPS 180-4 defines it, either streamed in pieces or in one call, and offers two
helpers: lowercase hexadecimal formatting of a digest and a timing-independent
digest comparison. It is a Tier 0 slice: portable ISO C89, freestanding, no
allocation, no global mutable state, no recursion, and no function-like
macros (Tier 0 preprocessor policy). Its users inside Tartarus are `core/t_lock`
(lock digests) and `tartarus-core sha256` (file hashing), so its digests must
be bit-exact with every other conforming SHA-256.

## Public Contract & Invariants

Names. The public surface keeps the names its callers already use, with the
v0.4.0 status type:

- Size constants, all compile-time integers usable as array lengths:
  `T_SHA256_BLOCK_SIZE` = 64 (bytes per message block), `T_SHA256_DIGEST_SIZE`
  = 32 (bytes per digest), `T_SHA256_HEX_SIZE` = 65 (64 hex characters plus a
  terminating zero byte). Other internal counts (rounds, round constants, chaining
  words, schedule length) are named constants too; no bare magic numbers in
  the code. How much of the message schedule is held at once is the
  implementer's choice.
- Status type `t_sha256_status_t`, an enumeration with exactly these members:
  `T_SHA256_OK` (value 0), `T_SHA256_ERR_ARG`, `T_SHA256_ERR_OVERFLOW`,
  `T_SHA256_ERR_FINALIZED`, `T_SHA256_ERR_CAPACITY`. Every non-OK member is
  distinct from every other member.
- Context type `t_sha256_ctx_t`: a complete object type, so callers can place
  it on the stack or inside their own structures. Callers never read or write
  its members; its layout is the implementer's choice.
- Functions, each returning `t_sha256_status_t` unless stated:
  - `t_sha256_init(ctx)`: puts the context into the initial state of FIPS
    180-4 section 5.3.3 with an empty message. Valid on any context, including
    one never initialised or already finalised.
  - `t_sha256_update(ctx, data, len)`: appends `len` bytes starting at `data`
    to the message. `len` is a Tartarus unsigned 32-bit count; a message may
    be built from any number of calls.
  - `t_sha256_final(ctx, digest_out)`: pads the message (FIPS 180-4 section
    5.1.1: the appended length field is the message length in bits as a
    64-bit big-endian integer), finishes the computation, writes the 32-byte
    digest in big-endian word order (section 6.2.2 step 4) and marks the
    context finalised. Message blocks are parsed into 32-bit words big-endian
    (section 5.2.1).
  - `t_sha256_hash(data, len, digest_out)`: one-shot form; result identical to
    init, one update and final on a private context.
  - `t_sha256_to_hex(digest, hex_out, hex_cap, out_needed)`: formats a digest
    as 64 lowercase hexadecimal characters followed by a zero byte.
    `out_needed` is an optional pointer to an unsigned 32-bit count.
  - `t_sha256_equal(a, b)`: returns the Tartarus boolean true when the two
    32-byte digests are identical, false otherwise. Not a fallible function,
    so it returns the boolean, not a status.

Invariants.

1. Correctness: for every byte string M of up to 2^61 - 1 bytes, the digest
   equals SHA-256(M) as defined by FIPS 180-4, regardless of how M is split
   across update calls (including zero-length updates).
2. Errors are side-effect free: any call that returns a status other than
   `T_SHA256_OK` leaves the context and every output buffer exactly as they
   were before the call, and the context stays fully usable. The one
   exception is `out_needed`, the reporting channel of `t_sha256_to_hex`: it
   is written on `T_SHA256_OK` and `T_SHA256_ERR_CAPACITY` and left untouched
   on `T_SHA256_ERR_ARG`.
3. Bounds: no function reads more than `len` bytes of input, reads more than
   32 bytes of a digest argument, or writes more than 32 bytes of a digest
   output or `hex_cap` bytes of a hex output.
4. Wiping (Tartarus decision Q39, so the proof's unwind bound never shapes
   the code): every call that compresses at least one block clears the
   expanded message schedule words it used, with the Tartarus secure-zero
   primitive, once after its last block and before it returns, on every
   exit path. The wipe is not repeated inside the per-block step. After a
   successful final, every byte of the context is zero except whatever records
   that it is finalised: no message bytes (the whole partial-block area, not
   only the used part), no chaining values, no length bookkeeping.
5. Streaming fast path: while the context holds no buffered partial block,
   update compresses whole 64-byte blocks straight from the caller's input
   without copying them into the context first. Only a trailing partial block
   is buffered. Output is identical with or without this path.
6. Constant-time comparison: the work `t_sha256_equal` does depends only on
   the digest length, never on the position or number of differing bytes.
7. Purity: no global mutable state, no allocation, no recursion, no I/O. Round
   constants and initial hash values (FIPS 180-4 sections 4.2.2 and 5.3.3) live
   in read-only file-scope tables.

Structure and performance requirements (checked by gates, not by vectors):

- Every function body is at most 40 lines, so the per-block compression is
  split into several helpers (Tartarus decision Q31).
- The manifest's bounded-model-checking unwind (`cbmc_unwind`) is below 66 and
  the formal harness still proves the slice.
- Throughput is at least 1.00x the pinned upstream oracle at message sizes of
  64 B, 1 KiB, 64 KiB and 1 MiB, at both -O2 and -O3, measured interleaved by
  the head-to-head bench tool. The implementer may run that tool on file
  paths but never opens the oracle's source. The wiping in invariant 4 is
  never removed to win a benchmark cell.
- `test_schedule_wiped` observes the schedule without global mutable state and
  without conditional compilation (Tier 0 allows neither); the implementer
  chooses the seam, for example an internal function the host test can call
  with a buffer it owns.

## Edge Cases & Error Semantics

| Situation | Result |
| :- | :- |
| `ctx` is a null pointer (init, update, final) | `T_SHA256_ERR_ARG` |
| `data` is null and `len` is 0 (update, hash) | `T_SHA256_OK`; nothing appended |
| `data` is null and `len` is greater than 0 | `T_SHA256_ERR_ARG` |
| `digest_out` is null (final, hash) | `T_SHA256_ERR_ARG`; context unchanged |
| update or final on a finalised context | `T_SHA256_ERR_FINALIZED`; context and outputs unchanged |
| init on a finalised context | `T_SHA256_OK`; context is fresh again |
| an update would make the total message longer than 2^61 - 1 bytes | `T_SHA256_ERR_OVERFLOW`; nothing appended |
| a total of exactly 2^61 - 1 bytes | accepted |
| `digest` is null (to_hex) | `T_SHA256_ERR_ARG` |
| `hex_out` is null and `hex_cap` is 0 (to_hex size query) | `T_SHA256_ERR_CAPACITY`; `*out_needed` = 65 when `out_needed` is not null |
| `hex_out` is null and `hex_cap` is greater than 0 | `T_SHA256_ERR_ARG`; `out_needed` untouched |
| `hex_out` is not null and `hex_cap` is less than 65 | `T_SHA256_ERR_CAPACITY`; nothing written to `hex_out`; `*out_needed` = 65 when given |
| `hex_cap` is 65 or more | `T_SHA256_OK`; 64 lowercase hex characters and one zero byte written; bytes after them untouched; `*out_needed` = 65 when given |
| either argument of equal is null | false |
| the same buffer passed as both arguments of equal | true |
| update or final on a context never passed to init | outside the contract (caller error, part of the unverified boundary); an implementation may answer `T_SHA256_ERR_ARG` when it can detect impossible internal state, and must never read or write out of bounds because of it |

When several error conditions apply at once, null-argument checks come first
(`T_SHA256_ERR_ARG`), then the finalised check, then length overflow or
capacity. The to_hex size query (null output with capacity 0) is not a null
argument error.

## Black-Box Test Vectors

All digests are lowercase hex of SHA-256 and were computed with an independent
implementation (Python `hashlib`), not with either C implementation.

Standard messages (FIPS 180-4 examples and the classic long message):

| Message | Digest |
| :- | :- |
| empty string | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 |
| ASCII "abc" | ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad |
| ASCII "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq" (56 bytes) | 248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1 |
| ASCII "abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmnhijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrstnopqrstu" (112 bytes) | cf5b16a778af8380036ce59e7b0492370b249b11e8f07a51afac45037afee9d1 |
| one million bytes of ASCII "a" | cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0 |

Pattern family. Let P(n) be the n-byte string whose byte at index i (from 0)
is (31 * i + 7) modulo 256. The 201 messages P(0) to P(200) cover every
padding boundary. Anchors:

| n | SHA-256(P(n)) |
| :- | :- |
| 1 | ca358758f6d27e6cf45272937977a748fd88391db679ceda7dc7bf1f005ee879 |
| 55 | 8aa994584139d128848eeebc4e815639ba5ab6e6e39574195a63ac4f14f7c43b |
| 56 | ad574708f75c044c9b85de64cb568ee7711ff4f36448c6242f053ba8f6cc2b63 |
| 63 | 280ed3e8ff1df845b2e7dfe6ac6cee817bef20e783cc65abc41b818b4d2fe076 |
| 64 | c6ab9724ade5b6a7a1edfffb12f3aa9181351355af8fd08c919952ad211339dd |
| 65 | 788367c73c7ddf4c53f65e68cc0d943e6227ab55b0e78ba63ace822b1c6301c0 |
| 119 | 3d610547d68216dedf7435a4fb6260353911f6b3fd3f18805ddb8be285d726fe |
| 120 | 1f80156a804cb7862ad113e8200e9d74499723e7c7854d5f48776d3148e09656 |
| 127 | 192409cd280e14b743642ad1343fbd3e82d9305de72c078117745a679210cc3d |
| 128 | cc548ca2dec1f6fe4f58b2e27aa9c7521607df1130d140b55a4dad0665302356 |
| 200 | 44cae5223d431caed4a9e32271d6abf17c3f2f4abac45fcdb48a99fcc6072a09 |
| 1048576 (1 MiB) | 06b7bbfb7824aa03382051691630eb26de85102d1b08a81e907ec0744cd8a286 |

Family checksum: concatenate the 32-byte binary digests of P(0), P(1), ...,
P(200) in that order (6432 bytes) and hash the result; the digest is
2596dc78bf91fcc2d7cdba569d85e7c20f5d24bdc74fb082da12c7272515aa28.
Together with the five standard messages this is 206 vectors.

Streaming and API behaviour (each one is a required named test):

- `test_split_every_offset`: for P(130), split at every offset k from 0 to 130
  into two updates (first k bytes, then the rest); every result equals the
  one-shot digest of P(130). Also feed one million "a" bytes in updates of 9
  bytes and get the one-million digest above.
- `test_double_final`: after a successful final, a second final returns
  `T_SHA256_ERR_FINALIZED` and leaves a pre-filled output buffer unchanged; an
  update afterwards also returns `T_SHA256_ERR_FINALIZED`; init then makes the
  context usable and "abc" hashes correctly.
- `test_hex_capacity`: formatting the "abc" digest gives
  "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" plus a zero
  byte with capacity 65 and with capacity 100 (bytes from index 65 on keep their
  prior contents); capacity 64 and capacity 0 return `T_SHA256_ERR_CAPACITY`,
  write nothing, and report 65 through `out_needed`; the size query (null
  output, capacity 0) reports 65.
- `test_schedule_wiped`: through a host-test-only observation hook, the
  expanded message schedule is all zero after each of update, final and hash
  returns, including after an update that compressed several blocks straight
  from the input.
- Error table: every row of the Edge Cases table, checking the status, that
  the context and outputs are unchanged on error, and that the context still
  produces the correct "abc" digest afterwards. The length-overflow
  rows are reached through a host-test-only way of starting from a context
  whose recorded length is near the limit: from 15 bytes below the limit an
  update of 15 bytes is accepted and lands exactly on 2^61 - 1, while an update
  of 16 is refused; both leave the context consistent.
- Post-final wipe: after final, every context byte other than the finalised
  record reads zero, including the unused part of the partial-block area.
- Equality: equal digests give true; digests differing only in byte 0, only in
  byte 15, only in byte 31, or in every byte give false.

## Out-of-Scope / Upstream Gaps

Out of scope: SHA-224, SHA-384, SHA-512 and the truncated variants; HMAC or
any keyed mode; messages whose length is not a whole number of bytes; more
than 2^61 - 1 bytes in one message; thread safety beyond "one context per
thread"; hardware acceleration.

Gaps in the pinned upstream oracle that this slice closes (each must be shown
by a test that the oracle cannot pass):

- The oracle's functions return nothing, so no argument error, misuse or
  overflow can be reported; this slice returns a distinct status for each.
- The oracle accepts updates and a second final after a final and silently
  produces wrong digests; this slice refuses them with
  `T_SHA256_ERR_FINALIZED`.
- The oracle gives wrong digests for messages past the length limit instead
  of refusing them; this slice refuses with `T_SHA256_ERR_OVERFLOW` before the limit is passed.
- The oracle produces wrong digests on 16-bit targets; this slice uses Tartarus fixed-width types and
  must pass the 16-bit DOS lane.
- The oracle leaves secret-derived data readable in memory after use; this
  slice wipes it (invariant 4).
- The oracle has no hexadecimal formatter and no timing-independent
  comparison; this slice provides both with explicit capacity reporting.
- Tier 0 forbids function-like macros, so the slice must reach the 1.00x
  throughput floor without them.
