/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_sha256.h"

/* Bytes of a test chunk generated on the fly. */
enum {
    TEST_CHUNK = 256
};
/* Largest pattern message held whole (P(0) .. P(200)). */
enum {
    TEST_FAMILY_MAX = 200
};
/* Length of the split-offset message P(130). */
enum {
    TEST_SPLIT_LEN = 130
};
/*
 * Length of the 9-byte streaming check. The spec's three ~1 MiB vectors
 * (million "a" one-shot and in 9-byte updates, P(1048576)) do not fit the
 * 16-bit DOS lane's fixed 15 s budget (~10 KiB/s there); they are checked on
 * the host against Python hashlib by the host benchmark and parity harness.
 */
enum {
    TEST_STEP_LEN = 1000
};
/* Value used to pre-fill buffers that must stay untouched. */
enum {
    TEST_FILL = 0xA5
};
/* Word pattern pre-filled into schedule windows before an observed call. */
static const t_u32 TEST_FILL_WORD = 0xA5A5A5A5U;

static const char hex_empty[] =
    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855";
static const char hex_abc[] =
    "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad";
static const char hex_56[] =
    "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1";
static const char hex_112[] =
    "cf5b16a778af8380036ce59e7b0492370b249b11e8f07a51afac45037afee9d1";
/* SHA-256 of 1000 bytes of ASCII "a" (computed with Python hashlib). */
static const char hex_thousand_a[] =
    "41edece42d63e8d9bf515a9ba6932e1c20cbc9f5a5d134645adb5db1b9737ea3";
static const char hex_family[] =
    "2596dc78bf91fcc2d7cdba569d85e7c20f5d24bdc74fb082da12c7272515aa28";
static const char msg_56[] = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq";
static const char msg_112[] =
    "abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmn"
    "hijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrstnopqrstu";

/* One spec anchor: SHA-256 of P(n). */
typedef struct test_anchor_s {
    t_u32 n;
    const char *hex;
} test_anchor_t;

static const test_anchor_t anchors[] = {
    { 1U, "ca358758f6d27e6cf45272937977a748fd88391db679ceda7dc7bf1f005ee879" },
    { 55U, "8aa994584139d128848eeebc4e815639ba5ab6e6e39574195a63ac4f14f7c43b" },
    { 56U, "ad574708f75c044c9b85de64cb568ee7711ff4f36448c6242f053ba8f6cc2b63" },
    { 63U, "280ed3e8ff1df845b2e7dfe6ac6cee817bef20e783cc65abc41b818b4d2fe076" },
    { 64U, "c6ab9724ade5b6a7a1edfffb12f3aa9181351355af8fd08c919952ad211339dd" },
    { 65U, "788367c73c7ddf4c53f65e68cc0d943e6227ab55b0e78ba63ace822b1c6301c0" },
    { 119U, "3d610547d68216dedf7435a4fb6260353911f6b3fd3f18805ddb8be285d726fe" },
    { 120U, "1f80156a804cb7862ad113e8200e9d74499723e7c7854d5f48776d3148e09656" },
    { 127U, "192409cd280e14b743642ad1343fbd3e82d9305de72c078117745a679210cc3d" },
    { 128U, "cc548ca2dec1f6fe4f58b2e27aa9c7521607df1130d140b55a4dad0665302356" },
    { 200U, "44cae5223d431caed4a9e32271d6abf17c3f2f4abac45fcdb48a99fcc6072a09" }
};

/* Byte i of the spec pattern P: (31 * i + 7) mod 256. */
static t_u8 pattern_byte(t_u32 i)
{
    t_u32 v = ((t_u32)31U * i) + (t_u32)7U;

    return (t_u8)(v & 0xFFU);
}

/* Fill buf[0..n) with P bytes starting at message index start. */
static void pattern_fill(t_u8 *buf, t_u32 start, t_u32 n)
{
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        buf[i] = pattern_byte(start + i);
    }
}

/* T_TRUE iff the first n bytes of a and b match. */
static t_bool bytes_eq(const t_u8 *a, const t_u8 *b, t_u32 n)
{
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        if (a[i] != b[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

/* T_TRUE iff every byte of the context matches the snapshot. */
static t_bool ctx_same(const t_sha256_ctx_t *a, const t_sha256_ctx_t *b)
{
    /* SAFETY: byte view of two complete context objects for comparison only. */
    const t_u8 *pa = (const t_u8 *)a;
    /* SAFETY: as above. */
    const t_u8 *pb = (const t_u8 *)b;

    return bytes_eq(pa, pb, (t_u32)sizeof(*a));
}

/* Assert that digest formats to the 64 hex characters of want. */
static void expect_hex(const t_u8 *digest, const char *want)
{
    char hex[T_SHA256_HEX_SIZE];
    t_u32 need = 0U;
    t_u32 i;

    t_assert(t_sha256_to_hex(digest, hex, T_SHA256_HEX_SIZE, &need) == T_SHA256_OK);
    t_assert(need == T_SHA256_HEX_SIZE);
    for (i = 0U; i < (T_SHA256_HEX_SIZE - 1U); ++i) {
        t_assert(hex[i] == want[i]);
    }
    t_assert(hex[T_SHA256_HEX_SIZE - 1U] == '\0');
}

/* Digest of len bytes of the byte value c, fed in updates of step bytes. */
static void hash_repeated(t_u8 c, t_u32 len, t_u32 step, t_u8 *digest)
{
    t_u8 chunk[TEST_CHUNK];
    t_sha256_ctx_t ctx;
    t_u32 done = 0U;
    t_u32 i;

    t_assert((step > 0U) && (step <= TEST_CHUNK));
    for (i = 0U; i < TEST_CHUNK; ++i) {
        chunk[i] = c;
    }
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    while (done < len) {
        t_u32 take = ((len - done) < step) ? (len - done) : step;
        t_assert(t_sha256_update(&ctx, chunk, take) == T_SHA256_OK);
        done += take;
    }
    t_assert(t_sha256_final(&ctx, digest) == T_SHA256_OK);
}

/* Assert that a usable context hashes "abc" correctly from scratch. */
static void expect_abc_after(t_sha256_ctx_t *ctx)
{
    t_u8 d[T_SHA256_DIGEST_SIZE];
    /* SAFETY: ASCII literal viewed as message bytes. */
    const t_u8 *abc = (const t_u8 *)"abc";

    t_assert(t_sha256_init(ctx) == T_SHA256_OK);
    t_assert(t_sha256_update(ctx, abc, 3U) == T_SHA256_OK);
    t_assert(t_sha256_final(ctx, d) == T_SHA256_OK);
    expect_hex(d, hex_abc);
}

static void test_standard_vectors(void)
{
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_sha256_ctx_t ctx;

    t_assert(t_sha256_hash(NULL, 0U, d) == T_SHA256_OK);
    expect_hex(d, hex_empty);
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    t_assert(t_sha256_final(&ctx, d) == T_SHA256_OK);
    expect_hex(d, hex_empty);
    expect_abc_after(&ctx);
    /* SAFETY: ASCII literals viewed as message bytes. */
    t_assert(t_sha256_hash((const t_u8 *)msg_56, 56U, d) == T_SHA256_OK);
    expect_hex(d, hex_56);
    /* SAFETY: as above. */
    t_assert(t_sha256_hash((const t_u8 *)msg_112, 112U, d) == T_SHA256_OK);
    expect_hex(d, hex_112);
    hash_repeated((t_u8)'a', TEST_STEP_LEN, TEST_CHUNK, d);
    expect_hex(d, hex_thousand_a);
    t_emit_u32("sha_thousand_a0", (t_u32)d[0]);
}

static void test_pattern_family(void)
{
    t_u8 msg[TEST_FAMILY_MAX];
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_sha256_ctx_t sum;
    t_u32 n;
    t_u32 a = 0U;

    pattern_fill(msg, 0U, TEST_FAMILY_MAX);
    t_assert(t_sha256_init(&sum) == T_SHA256_OK);
    for (n = 0U; n <= TEST_FAMILY_MAX; ++n) {
        t_assert(t_sha256_hash(msg, n, d) == T_SHA256_OK);
        if ((a < (t_u32)(sizeof(anchors) / sizeof(anchors[0]))) && (anchors[a].n == n)) {
            expect_hex(d, anchors[a].hex);
            a++;
        }
        t_assert(t_sha256_update(&sum, d, T_SHA256_DIGEST_SIZE) == T_SHA256_OK);
    }
    t_assert(a == (t_u32)(sizeof(anchors) / sizeof(anchors[0])));
    t_assert(t_sha256_final(&sum, d) == T_SHA256_OK);
    expect_hex(d, hex_family);
    t_emit_u32("sha_family0", (t_u32)d[0]);
}

static void test_split_every_offset(void)
{
    t_u8 msg[TEST_SPLIT_LEN];
    t_u8 whole[T_SHA256_DIGEST_SIZE];
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_sha256_ctx_t ctx;
    t_u32 k;

    pattern_fill(msg, 0U, TEST_SPLIT_LEN);
    t_assert(t_sha256_hash(msg, TEST_SPLIT_LEN, whole) == T_SHA256_OK);
    for (k = 0U; k <= TEST_SPLIT_LEN; ++k) {
        t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
        t_assert(t_sha256_update(&ctx, msg, k) == T_SHA256_OK);
        t_assert(t_sha256_update(&ctx, &msg[k], TEST_SPLIT_LEN - k) == T_SHA256_OK);
        t_assert(t_sha256_final(&ctx, d) == T_SHA256_OK);
        t_assert(t_sha256_equal(d, whole) == T_TRUE);
    }
    hash_repeated((t_u8)'a', TEST_STEP_LEN, 9U, d);
    expect_hex(d, hex_thousand_a);
}

static void test_double_final(void)
{
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_u8 again[T_SHA256_DIGEST_SIZE];
    t_u8 keep[T_SHA256_DIGEST_SIZE];
    t_sha256_ctx_t ctx;
    t_sha256_ctx_t snap;
    t_u32 i;

    for (i = 0U; i < T_SHA256_DIGEST_SIZE; ++i) {
        again[i] = (t_u8)TEST_FILL;
        keep[i] = (t_u8)TEST_FILL;
    }
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    /* SAFETY: ASCII literal viewed as message bytes. */
    t_assert(t_sha256_update(&ctx, (const t_u8 *)"abc", 3U) == T_SHA256_OK);
    t_assert(t_sha256_final(&ctx, d) == T_SHA256_OK);
    expect_hex(d, hex_abc);
    snap = ctx;
    t_assert(t_sha256_final(&ctx, again) == T_SHA256_ERR_FINALIZED);
    t_assert(bytes_eq(again, keep, T_SHA256_DIGEST_SIZE) == T_TRUE);
    /* SAFETY: as above. */
    t_assert(t_sha256_update(&ctx, (const t_u8 *)"abc", 3U) == T_SHA256_ERR_FINALIZED);
    t_assert(t_sha256_update(&ctx, NULL, 0U) == T_SHA256_ERR_FINALIZED);
    t_assert(ctx_same(&ctx, &snap) == T_TRUE);
    expect_abc_after(&ctx);
}

static void test_hex_capacity(void)
{
    t_u8 d[T_SHA256_DIGEST_SIZE];
    char hex[100];
    t_u32 need = 0U;
    t_u32 i;

    /* SAFETY: ASCII literal viewed as message bytes. */
    t_assert(t_sha256_hash((const t_u8 *)"abc", 3U, d) == T_SHA256_OK);
    for (i = 0U; i < 100U; ++i) {
        hex[i] = 'x';
    }
    t_assert(t_sha256_to_hex(d, hex, 64U, &need) == T_SHA256_ERR_CAPACITY);
    t_assert(need == T_SHA256_HEX_SIZE);
    t_assert(hex[0] == 'x');
    need = 0U;
    t_assert(t_sha256_to_hex(d, hex, 0U, &need) == T_SHA256_ERR_CAPACITY);
    t_assert((need == T_SHA256_HEX_SIZE) && (hex[0] == 'x'));
    need = 0U;
    t_assert(t_sha256_to_hex(d, NULL, 0U, &need) == T_SHA256_ERR_CAPACITY);
    t_assert(need == T_SHA256_HEX_SIZE);
    t_assert(t_sha256_to_hex(d, NULL, 0U, NULL) == T_SHA256_ERR_CAPACITY);
    t_assert(t_sha256_to_hex(d, hex, 100U, NULL) == T_SHA256_OK);
    for (i = 0U; i < 64U; ++i) {
        t_assert(hex[i] == hex_abc[i]);
    }
    t_assert(hex[64] == '\0');
    for (i = 65U; i < 100U; ++i) {
        t_assert(hex[i] == 'x');
    }
    expect_hex(d, hex_abc);
}

/* T_TRUE iff all T_SHA256_SCHED_WORDS words of w are zero. */
static t_bool words_zero(const t_u32 *w)
{
    t_u32 i;

    for (i = 0U; i < T_SHA256_SCHED_WORDS; ++i) {
        if (w[i] != 0U) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

/* Room for a hex text at 36 places, and where the digest lies in it. */
enum {
    TEST_LAP_ROOM = 100,
    TEST_LAP_AT = 34
};

/*
 * Digest and text in one array, the text at every place in it: the text is
 * not promised, but it ends in a zero byte and nothing outside it changes.
 */
static void test_hex_overlap(void)
{
    t_u8 room[TEST_LAP_ROOM];
    t_u32 at;
    t_u32 i;

    for (at = 0U; at <= ((t_u32)TEST_LAP_ROOM - (t_u32)T_SHA256_HEX_SIZE); ++at) {
        pattern_fill(room, 0U, TEST_LAP_ROOM);
        /* SAFETY: bytes of one array viewed as the char output. */
        t_assert(t_sha256_to_hex(&room[TEST_LAP_AT], (char *)&room[at], T_SHA256_HEX_SIZE,
                                 NULL) == T_SHA256_OK);
        t_assert(room[at + 64U] == 0U);
        for (i = 0U; i < TEST_LAP_ROOM; ++i) {
            if ((i < at) || (i >= (at + (t_u32)T_SHA256_HEX_SIZE))) {
                t_assert(room[i] == pattern_byte(i));
            }
        }
    }
}

/* Pre-fill a schedule window with a non-zero pattern. */
static void words_fill(t_u32 *w)
{
    t_u32 i;

    for (i = 0U; i < T_SHA256_SCHED_WORDS; ++i) {
        w[i] = TEST_FILL_WORD;
    }
}

static void test_schedule_wiped(void)
{
    t_u8 msg[TEST_FAMILY_MAX];
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_u32 w[T_SHA256_SCHED_WORDS];
    t_sha256_ctx_t ctx;

    pattern_fill(msg, 0U, TEST_FAMILY_MAX);
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    words_fill(w);
    /* Three blocks straight from the input, nothing buffered. */
    t_assert(t_sha256_update_sched(&ctx, msg, 192U, w) == T_SHA256_OK);
    t_assert((words_zero(w) == T_TRUE) && (words_zero(ctx.pending) == T_TRUE));
    /* A partial block: nothing compressed, the window is not touched. */
    words_fill(w);
    t_assert(t_sha256_update_sched(&ctx, msg, 10U, w) == T_SHA256_OK);
    t_assert(w[0] == TEST_FILL_WORD);
    /* Completes the buffered block in place, one direct block, 5-byte tail. */
    t_assert(t_sha256_update_sched(&ctx, &msg[10], 123U, w) == T_SHA256_OK);
    t_assert(words_zero(w) == T_TRUE);
    t_assert((ctx.pending[1] & (t_u32)0x00FFFFFFUL) == 0U);
    t_assert((ctx.pending[2] == 0U) && (ctx.pending[15] == 0U));
    /* Final compresses in ctx.pending and wipes the whole context. */
    t_assert(t_sha256_final(&ctx, d) == T_SHA256_OK);
    t_assert(words_zero(ctx.pending) == T_TRUE);
    words_fill(w);
    t_assert(t_sha256_hash_sched(msg, TEST_FAMILY_MAX, d, w) == T_SHA256_OK);
    t_assert(words_zero(w) == T_TRUE);
    expect_hex(d, anchors[10].hex);
    t_assert(t_sha256_hash_sched(msg, 1U, d, w) == T_SHA256_OK);
    expect_hex(d, anchors[0].hex);
    t_assert(t_sha256_update_sched(&ctx, msg, 1U, NULL) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_hash_sched(msg, 1U, d, NULL) == T_SHA256_ERR_ARG);
}

static void test_post_final_wipe(void)
{
    t_u8 msg[TEST_FAMILY_MAX];
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_sha256_ctx_t ctx;
    /* SAFETY: byte view of the context to read every byte after final. */
    const t_u8 *bytes = (const t_u8 *)&ctx;
    /* SAFETY: byte view of the phase member, inside the same object. */
    const t_u8 *phase = (const t_u8 *)&ctx.phase;
    const t_u8 *phase_end = &phase[sizeof(ctx.phase)];
    t_u32 i;

    pattern_fill(msg, 0U, TEST_FAMILY_MAX);
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    t_assert(t_sha256_update(&ctx, msg, 119U) == T_SHA256_OK);
    t_assert(t_sha256_final(&ctx, d) == T_SHA256_OK);
    expect_hex(d, anchors[6].hex);
    for (i = 0U; i < (t_u32)sizeof(ctx); ++i) {
        /* SAFETY: both pointers address bytes of ctx; compared, never dereferenced. */
        t_bool in_phase = ((&bytes[i] >= phase) && (&bytes[i] < phase_end))
                              ? T_TRUE : T_FALSE;
        if (in_phase == T_FALSE) {
            t_assert(bytes[i] == 0U);
        }
    }
}

static void test_overflow_limit(void)
{
    t_sha256_ctx_t ctx;
    t_sha256_ctx_t snap;
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_u8 chunk[16];
    t_u32 i;

    for (i = 0U; i < 16U; ++i) {
        chunk[i] = (t_u8)'z';
    }
    /* Host-test seam: start 15 bytes below 2^61 - 1 (48 bytes buffered). */
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    ctx.total_hi = (t_u32)0x1FFFFFFFUL;
    ctx.total_lo = (t_u32)0xFFFFFFF0UL;
    snap = ctx;
    t_assert(t_sha256_update(&ctx, chunk, 16U) == T_SHA256_ERR_OVERFLOW);
    t_assert(ctx_same(&ctx, &snap) == T_TRUE);
    t_assert(t_sha256_update(&ctx, chunk, 15U) == T_SHA256_OK);
    t_assert((ctx.total_hi == (t_u32)0x1FFFFFFFUL) && (ctx.total_lo == (t_u32)0xFFFFFFFFUL));
    snap = ctx;
    t_assert(t_sha256_update(&ctx, chunk, 1U) == T_SHA256_ERR_OVERFLOW);
    t_assert(ctx_same(&ctx, &snap) == T_TRUE);
    t_assert(t_sha256_update(&ctx, NULL, 0U) == T_SHA256_OK);
    t_assert(t_sha256_final(&ctx, d) == T_SHA256_OK);
    expect_abc_after(&ctx);
    /* An impossible recorded length is refused as a bad argument. */
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    ctx.total_hi = (t_u32)0x20000000UL;
    t_assert(t_sha256_update(&ctx, chunk, 1U) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_final(&ctx, d) == T_SHA256_ERR_ARG);
    expect_abc_after(&ctx);
}

static void test_error_table(void)
{
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_u8 keep[T_SHA256_DIGEST_SIZE];
    t_sha256_ctx_t ctx;
    t_sha256_ctx_t snap;
    char hex[T_SHA256_HEX_SIZE];
    t_u32 need = 7U;
    t_u32 i;

    for (i = 0U; i < T_SHA256_DIGEST_SIZE; ++i) {
        d[i] = (t_u8)TEST_FILL;
        keep[i] = (t_u8)TEST_FILL;
    }
    t_assert(t_sha256_init(NULL) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_update(NULL, d, 3U) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_final(NULL, d) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_hash(NULL, 5U, d) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_hash(d, 3U, NULL) == T_SHA256_ERR_ARG);
    t_assert(bytes_eq(d, keep, T_SHA256_DIGEST_SIZE) == T_TRUE);
    t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
    /* SAFETY: ASCII literal viewed as message bytes. */
    t_assert(t_sha256_update(&ctx, (const t_u8 *)"ab", 2U) == T_SHA256_OK);
    snap = ctx;
    t_assert(t_sha256_update(&ctx, NULL, 5U) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_update(&ctx, NULL, 0U) == T_SHA256_OK);
    t_assert(t_sha256_final(&ctx, NULL) == T_SHA256_ERR_ARG);
    t_assert(ctx_same(&ctx, &snap) == T_TRUE);
    /* SAFETY: as above. */
    t_assert(t_sha256_update(&ctx, (const t_u8 *)"c", 1U) == T_SHA256_OK);
    t_assert(t_sha256_final(&ctx, d) == T_SHA256_OK);
    expect_hex(d, hex_abc);
    t_assert(t_sha256_to_hex(NULL, hex, T_SHA256_HEX_SIZE, &need) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_to_hex(d, NULL, 5U, &need) == T_SHA256_ERR_ARG);
    t_assert(need == 7U);
    /* A context never passed to init: detected, refused, nothing written. */
    for (i = 0U; i < T_SHA256_SCHED_WORDS; ++i) {
        ctx.pending[i] = TEST_FILL_WORD;
    }
    ctx.phase = TEST_FILL_WORD;
    t_assert(t_sha256_update(&ctx, d, 3U) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_final(&ctx, keep) == T_SHA256_ERR_ARG);
    expect_abc_after(&ctx);
}

static void test_equal(void)
{
    t_u8 a[T_SHA256_DIGEST_SIZE];
    t_u8 b[T_SHA256_DIGEST_SIZE];
    t_u32 i;

    /* SAFETY: ASCII literal viewed as message bytes. */
    t_assert(t_sha256_hash((const t_u8 *)"abc", 3U, a) == T_SHA256_OK);
    for (i = 0U; i < T_SHA256_DIGEST_SIZE; ++i) {
        b[i] = a[i];
    }
    t_assert(t_sha256_equal(a, b) == T_TRUE);
    t_assert(t_sha256_equal(a, a) == T_TRUE);
    t_assert(t_sha256_equal(NULL, b) == T_FALSE);
    t_assert(t_sha256_equal(a, NULL) == T_FALSE);
    b[0] = (t_u8)(b[0] ^ 1U);
    t_assert(t_sha256_equal(a, b) == T_FALSE);
    b[0] = a[0];
    b[15] = (t_u8)(b[15] ^ 0x80U);
    t_assert(t_sha256_equal(a, b) == T_FALSE);
    b[15] = a[15];
    b[31] = (t_u8)(b[31] ^ 0x10U);
    t_assert(t_sha256_equal(a, b) == T_FALSE);
    for (i = 0U; i < T_SHA256_DIGEST_SIZE; ++i) {
        b[i] = (t_u8)(a[i] ^ 0xFFU);
    }
    t_assert(t_sha256_equal(a, b) == T_FALSE);
}

int main(void)
{
    test_standard_vectors();
    test_pattern_family();
    test_split_every_offset();
    test_double_final();
    test_hex_capacity();
    test_hex_overlap();
    test_schedule_wiped();
    test_post_final_wipe();
    test_overflow_limit();
    test_error_table();
    test_equal();
    return 0;
}
