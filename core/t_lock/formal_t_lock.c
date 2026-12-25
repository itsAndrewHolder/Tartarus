/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_lock.h"

/* T_TRUE iff c is one of 0-9, a-f, A-F: the model of the header's hex digit. */
static t_bool is_hex_digit(t_u8 c)
{
    t_bool ok = T_FALSE;

    if ((c >= (t_u8)'0') && (c <= (t_u8)'9')) {
        ok = T_TRUE;
    }
    if ((c >= (t_u8)'a') && (c <= (t_u8)'f')) {
        ok = T_TRUE;
    }
    if ((c >= (t_u8)'A') && (c <= (t_u8)'F')) {
        ok = T_TRUE;
    }
    return ok;
}

/* Any 64 bytes against the model; any other length and NULL are refused. */
static void prove_is_hex64(const char *hex_a)
{
    t_u8 any[T_LOCK_HEX_LEN];
    t_bool all = T_TRUE;
    t_u32 other = t_nondet_u32();
    t_u32 i;

    for (i = 0U; i < (t_u32)T_LOCK_HEX_LEN; ++i) {
        any[i] = t_nondet_u8();
        if (is_hex_digit(any[i]) == T_FALSE) {
            all = T_FALSE;
        }
    }
    /* SAFETY: a byte array read as char for the check of any byte value. */
    t_assert(t_lock_is_hex64((const char *)any, (t_u32)T_LOCK_HEX_LEN) == all);
    if (other != (t_u32)T_LOCK_HEX_LEN) {
        t_assert(t_lock_is_hex64(hex_a, other) == T_FALSE);
    }
    t_assert(t_lock_is_hex64(NULL, (t_u32)T_LOCK_HEX_LEN) == T_FALSE);
}

/* 64 times 'a' against the same text with one character changed at any place. */
static void prove_digest_equal(const char *hex_a)
{
    char other[T_LOCK_HEX_LEN];
    t_u32 len = (t_u32)T_LOCK_HEX_LEN;
    t_u32 at = t_nondet_u32() & 63U;
    t_u32 i;

    for (i = 0U; i < len; ++i) {
        other[i] = 'a';
    }
    t_assert(t_lock_digest_equal(hex_a, len, other, len) == T_TRUE);
    other[at] = 'A';
    t_assert(t_lock_digest_equal(hex_a, len, other, len) == T_TRUE);
    other[at] = 'b';
    t_assert(t_lock_digest_equal(hex_a, len, other, len) == T_FALSE);
    other[at] = 'g';
    t_assert(t_lock_digest_equal(other, len, other, len) == T_FALSE);
    t_assert(t_lock_digest_equal(hex_a, len - 1U, hex_a, len) == T_FALSE);
    t_assert(t_lock_digest_equal(NULL, len, hex_a, len) == T_FALSE);
    t_assert(t_lock_digest_equal(hex_a, len, NULL, len) == T_FALSE);
}

/* What begin refuses; the hasher stays closed, so entries and final are refused too. */
static void prove_begin_refusals(t_lock_hasher_t *h, const char *hex_a, const char *hex_b)
{
    char out[T_SHA256_HEX_SIZE];
    t_u32 len = (t_u32)T_LOCK_HEX_LEN;

    out[0] = 'x';
    h->active = T_FALSE;
    t_assert(t_lock_hash_begin(NULL, hex_a, len, hex_b, len) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_begin(h, NULL, len, hex_b, len) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_begin(h, hex_a, len, NULL, len) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_begin(h, hex_a, 63U, hex_b, len) == (t_i32)T_LOCK_ERR_HEX);
    t_assert(t_lock_hash_begin(h, hex_a, len, hex_b, 63U) == (t_i32)T_LOCK_ERR_HEX);
    t_assert(t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_TEST, "t", 1U, "0", 1U) ==
             (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_final(h, out) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(out[0] == 'x');
}

/* Entries that an open hasher refuses. The digest at the end shows that none was fed. */
static void prove_entry_refusals(t_lock_hasher_t *h)
{
    t_u32 last = (t_u32)T_LOCK_ENTRY_DEP;

    t_assert(t_lock_hash_add_entry(NULL, last, "x", 1U, "9", 1U) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_add_entry(h, last, "x", 1U, NULL, 1U) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_add_entry(h, last, NULL, 1U, "9", 1U) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_add_entry(h, last + 1U, "x", 1U, "9", 1U) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_add_entry(h, 0xFFFFFFFFU, "x", 1U, "9", 1U) == (t_i32)T_LOCK_ERR_ARG);
}

/*
 * One stream with one entry of every kind. want is the SHA-256 of these 181
 * bytes, computed outside this code: 64 times a, "|", 64 times b, then
 * "|t=0|formal:f=1|oracle_src:s=2|oracle_diff:3|dep:d=4".
 */
static void prove_stream(t_lock_hasher_t *h, const char *hex_a, const char *hex_b)
{
    static const char want[T_SHA256_HEX_SIZE] =
        "3884f263ac31cacc84d4bc23de9aee345becebc79fccda17940d7bd37d813c73";
    char out[T_SHA256_HEX_SIZE];
    t_u32 len = (t_u32)T_LOCK_HEX_LEN;
    t_i32 ok = (t_i32)T_LOCK_OK;
    t_u32 i;

    out[0] = 'x';
    t_assert(t_lock_hash_begin(h, hex_a, len, hex_b, len) == ok);
    t_assert(t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_TEST, "t", 1U, "0", 1U) == ok);
    t_assert(t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_FORMAL, "f", 1U, "1", 1U) == ok);
    prove_entry_refusals(h);
    t_assert(t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_ORACLE_SRC, "s", 1U, "2", 1U) == ok);
    t_assert(t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_ORACLE_DIFF, NULL, 0U, "3", 1U) == ok);
    t_assert(t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_DEP, "d", 1U, "4", 1U) == ok);
    t_assert(t_lock_hash_final(NULL, out) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_final(h, NULL) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(out[0] == 'x');
    t_assert(t_lock_hash_final(h, out) == ok);
    for (i = 0U; i < (t_u32)T_SHA256_HEX_SIZE; ++i) {
        t_assert(out[i] == want[i]);
    }
    t_assert(t_lock_hash_final(h, out) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_hash_add_entry(h, (t_u32)T_LOCK_ENTRY_TEST, "t", 1U, "0", 1U) ==
             (t_i32)T_LOCK_ERR_ARG);
}

/*
 * The hex check on any 64 bytes, the comparison with one changed character, and
 * one whole digest stream against a known digest. t_lock_verify_json is called
 * here only with arguments it refuses; formal_t_lock_json.c runs its real work.
 */
int main(void)
{
    static const char hex_a[T_SHA256_HEX_SIZE] =
        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
    static const char hex_b[T_SHA256_HEX_SIZE] =
        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
    t_lock_hasher_t hasher;
    t_lock_report_t rep;

    prove_is_hex64(hex_a);
    prove_digest_equal(hex_a);
    prove_begin_refusals(&hasher, hex_a, hex_b);
    prove_stream(&hasher, hex_a, hex_b);
    t_assert(t_lock_verify_json(NULL, 0U, NULL, 0U, &rep) == (t_i32)T_LOCK_ERR_ARG);
    return 0;
}
