/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_lock.h"

/* Token storage: the longer text below has 22 tokens. */
enum {
    FORMAL_TOKS = 24
};

/* A text whose map keys stand out of order and whose digest is right. */
static void prove_good(t_json_tok_t *toks)
{
    static const char text[] =
        "{\"schema_version\":1,\"slice\":\"s\",\"header_file\":\"h\","
        "\"manifest_hash\":"
        "\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\","
        "\"header_hash\":"
        "\"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\","
        "\"test_hashes\":{\"u\":"
        "\"2222222222222222222222222222222222222222222222222222222222222222\","
        "\"t\":"
        "\"1111111111111111111111111111111111111111111111111111111111111111\"},"
        "\"oracle_diff_lines\":[\"x\"],\"lock_digest\":"
        "\"8ca49a077658e001b6632a6d3fa4a76feeb0a19e5ea9a149d6894f10659affc7\"}";
    static const char want[T_SHA256_HEX_SIZE] =
        "8ca49a077658e001b6632a6d3fa4a76feeb0a19e5ea9a149d6894f10659affc7";
    /* SAFETY: char literal viewed as input bytes; the length leaves out its zero byte. */
    const t_u8 *doc = (const t_u8 *)text;
    t_u32 len = (t_u32)sizeof(text) - 1U;
    t_lock_report_t rep;
    t_u32 i;

    t_assert(t_lock_verify_json(doc, len, toks, (t_u32)FORMAL_TOKS, &rep) == (t_i32)T_LOCK_OK);
    t_assert(rep.status == (t_i32)T_LOCK_OK);
    t_assert(rep.test_count == 2U);
    t_assert(rep.oracle_diff_count == 1U);
    t_assert((rep.formal_count == 0U) && (rep.oracle_src_count == 0U) && (rep.dep_count == 0U));
    for (i = 0U; i < (t_u32)T_SHA256_HEX_SIZE; ++i) {
        t_assert(rep.computed_digest[i] == want[i]);
    }
    /* Without its last byte the text is no whole JSON; three tokens do not hold it. */
    t_assert(t_lock_verify_json(doc, len - 1U, toks, (t_u32)FORMAL_TOKS, &rep) ==
             (t_i32)T_LOCK_ERR_JSON);
    t_assert(rep.status == (t_i32)T_LOCK_ERR_JSON);
    t_assert(t_lock_verify_json(doc, len, toks, 3U, &rep) == (t_i32)T_LOCK_ERR_JSON);
}

/* A well-formed text whose lock_digest is not the digest of its fields. */
static void prove_wrong_digest(t_json_tok_t *toks)
{
    static const char text[] =
        "{\"schema_version\":1,\"slice\":\"s\",\"header_file\":\"h\","
        "\"manifest_hash\":"
        "\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\","
        "\"header_hash\":"
        "\"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\","
        "\"test_hashes\":{\"t\":"
        "\"1111111111111111111111111111111111111111111111111111111111111111\"},"
        "\"lock_digest\":"
        "\"0000000000000000000000000000000000000000000000000000000000000000\"}";
    /* SAFETY: char literal viewed as input bytes; the length leaves out its zero byte. */
    const t_u8 *doc = (const t_u8 *)text;
    t_u32 len = (t_u32)sizeof(text) - 1U;
    t_lock_report_t rep;

    t_assert(t_lock_verify_json(doc, len, toks, (t_u32)FORMAL_TOKS, &rep) ==
             (t_i32)T_LOCK_ERR_DIGEST);
    t_assert(rep.status == (t_i32)T_LOCK_ERR_DIGEST);
    t_assert(rep.test_count == 1U);
}

/* Refusals before any hashing: another schema version, and absent storage. */
static void prove_refusals(t_json_tok_t *toks)
{
    static const char text[] = "{\"schema_version\":2}";
    /* SAFETY: char literal viewed as input bytes; the length leaves out its zero byte. */
    const t_u8 *doc = (const t_u8 *)text;
    t_u32 len = (t_u32)sizeof(text) - 1U;
    t_u32 cap = (t_u32)FORMAL_TOKS;
    t_lock_report_t rep;

    t_assert(t_lock_verify_json(doc, len, toks, cap, &rep) == (t_i32)T_LOCK_ERR_SCHEMA);
    t_assert(rep.status == (t_i32)T_LOCK_ERR_SCHEMA);
    t_assert(t_lock_verify_json(NULL, len, toks, cap, &rep) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_verify_json(doc, 0U, toks, cap, &rep) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_verify_json(doc, len, NULL, cap, &rep) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_verify_json(doc, len, toks, 0U, &rep) == (t_i32)T_LOCK_ERR_ARG);
    t_assert(t_lock_verify_json(doc, len, toks, cap, NULL) == (t_i32)T_LOCK_ERR_ARG);
}

/*
 * t_lock_verify_json on three written-out texts, so the parser and the
 * compression fold to constants. The digests were computed outside this code.
 * Nothing is shown here for a text of any other form.
 */
int main(void)
{
    t_json_tok_t toks[FORMAL_TOKS];

    prove_good(toks);
    prove_wrong_digest(toks);
    prove_refusals(toks);
    return 0;
}
