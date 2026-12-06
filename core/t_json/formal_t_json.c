/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_json.h"

/* Bytes of the mixed document: every token kind, a key chain, escapes and UTF-8. */
#define FORMAL_DOC_LEN 44U
/* Tokens of the mixed document. */
#define FORMAL_DOC_TOKS 10U
/* Opening brackets of the depth proof: one more than the limit. */
#define FORMAL_DEEP_LEN 65U
/* Token storage of the depth proof. */
#define FORMAL_DEEP_TOKS 70U
/* Bytes of the escaper source and the largest escaped length it can have. */
#define FORMAL_SRC_LEN 12U
#define FORMAL_DST_CAP 32U
/* Escaped length of the escaper source. */
#define FORMAL_SRC_R 20U
/* Marker byte pre-filled in output space that must stay untouched. */
#define FORMAL_FILL 0xA5U

/* Every token kind, escapes, raw UTF-8, a nested key chain (octal escapes are bytes). */
static const char formal_doc[FORMAL_DOC_LEN + 1U] =
    "{\"a\":[1,\"\\u00e9\\n\303\251\",true],\"b\":{\"c\":-0.5e3}}";
static const t_u8 formal_src[FORMAL_SRC_LEN] = {
    0x61U, 0x22U, 0x5CU, 0x0AU, 0x01U, 0xC3U, 0xA9U, 0xE2U, 0x82U, 0xACU, 0x2FU, 0x7FU
};
static const t_u8 formal_bad[3] = { 0x61U, 0xE2U, 0x82U };
/* 65 opening square brackets, static const: CBMC keeps arrays over 64 elements
 * field-sensitive only when they are constant, so the bytes stay concrete. */
static const t_u8 formal_deep[FORMAL_DEEP_LEN] = {
    0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU,
    0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU,
    0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU,
    0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU,
    0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU, 0x5BU
};

/* Split points of the resumption proof: inside a key, an escape pair, a number,
 * UTF-8, a literal, between tokens, and the whole document. */
#define FORMAL_CUTS 8U

/* Mixed document: every token capacity from 0 up, then resumption at each cut. */
static void formal_parse_doc(void)
{
    static const t_u32 cuts[FORMAL_CUTS] = { 3U, 12U, 8U, 18U, 23U, 26U, 41U, 44U };
    /* SAFETY: char literal viewed as input bytes; length is FORMAL_DOC_LEN. */
    const t_u8 *doc = (const t_u8 *)formal_doc;
    t_json_tok_t toks[FORMAL_DOC_TOKS];
    t_json_parser_t p;
    t_u32 count = 0U;
    t_u32 cap;
    t_u32 i;

    for (cap = 0U; cap <= FORMAL_DOC_TOKS; ++cap) {
        T_ASSERT(t_json_init(&p) == T_JSON_OK);
        if (t_json_parse(&p, doc, FORMAL_DOC_LEN, toks, cap, &count) == T_JSON_ERR_NOMEM) {
            T_ASSERT((cap < FORMAL_DOC_TOKS) && (p.depth <= (t_u32)T_JSON_MAX_DEPTH));
            T_ASSERT(t_json_parse(&p, doc, FORMAL_DOC_LEN, toks, FORMAL_DOC_TOKS, &count) ==
                     T_JSON_OK);
        }
        T_ASSERT((count == FORMAL_DOC_TOKS) && (toks[FORMAL_DOC_TOKS - 1U].parent == 8));
    }
    for (i = 0U; i < FORMAL_CUTS; ++i) {
        T_ASSERT(t_json_init(&p) == T_JSON_OK);
        T_ASSERT((t_json_parse(&p, doc, cuts[i], NULL, 0U, &count) == T_JSON_ERR_PART) ||
                 (cuts[i] == FORMAL_DOC_LEN));
        T_ASSERT(p.depth <= (t_u32)T_JSON_MAX_DEPTH);
    }
    T_ASSERT(t_json_init(&p) == T_JSON_OK);
    T_ASSERT(t_json_parse(&p, doc, cuts[1], toks, FORMAL_DOC_TOKS, &count) == T_JSON_ERR_PART);
    T_ASSERT(t_json_parse(&p, doc, FORMAL_DOC_LEN, toks, FORMAL_DOC_TOKS, &count) == T_JSON_OK);
    T_ASSERT(count == FORMAL_DOC_TOKS);
}

/* 65 opening brackets: the depth never passes the limit, whatever the storage. */
static void formal_depth(void)
{
    static const t_u32 caps[3] = { 10U, (t_u32)T_JSON_MAX_DEPTH, FORMAL_DEEP_TOKS };
    t_json_tok_t toks[FORMAL_DEEP_TOKS];
    t_json_parser_t p;
    t_u32 count = 7U;
    t_json_status_t st;
    t_u32 i;

    for (i = 0U; i < 3U; ++i) {
        T_ASSERT(t_json_init(&p) == T_JSON_OK);
        st = t_json_parse(&p, formal_deep, FORMAL_DEEP_LEN, toks, caps[i], &count);
        T_ASSERT(p.depth <= (t_u32)T_JSON_MAX_DEPTH);
        T_ASSERT((st == T_JSON_ERR_DEPTH) == (caps[i] >= (t_u32)T_JSON_MAX_DEPTH));
        T_ASSERT((st == T_JSON_ERR_NOMEM) == (caps[i] < (t_u32)T_JSON_MAX_DEPTH));
    }
    T_ASSERT(t_json_parse(&p, formal_deep, FORMAL_DEEP_LEN, toks, FORMAL_DEEP_TOKS, &count) ==
             T_JSON_ERR_ARG);
    T_ASSERT(count == 7U);
}

/* Escaper: symbolic capacity; nothing written unless OK, never past dst_cap. */
static void formal_escape(void)
{
    t_u8 dst[FORMAL_DST_CAP];
    t_u32 cap = t_nondet_u32() % (FORMAL_DST_CAP + 1U);
    t_u32 r = 0U;
    t_json_status_t st;
    t_u32 i;

    for (i = 0U; i < FORMAL_DST_CAP; ++i) {
        dst[i] = FORMAL_FILL;
    }
    st = t_json_escape_str(formal_src, FORMAL_SRC_LEN, dst, cap, &r);
    T_ASSERT(r == FORMAL_SRC_R);
    if (cap < FORMAL_SRC_R) {
        T_ASSERT(st == T_JSON_ERR_CAPACITY);
        for (i = 0U; i < FORMAL_DST_CAP; ++i) {
            T_ASSERT(dst[i] == FORMAL_FILL);
        }
    } else {
        T_ASSERT((st == T_JSON_OK) && (r <= cap));
        for (i = FORMAL_SRC_R; i < FORMAL_DST_CAP; ++i) {
            T_ASSERT(dst[i] == FORMAL_FILL);
        }
    }
    r = 0U;
    T_ASSERT(t_json_escape_str(formal_bad, 3U, dst, cap, &r) == T_JSON_ERR_INVAL);
    T_ASSERT(r == 0U);
    T_ASSERT(t_json_escape_str(formal_src, FORMAL_SRC_LEN, NULL, 0U, &r) == T_JSON_ERR_CAPACITY);
    T_ASSERT(r == FORMAL_SRC_R);
}

int main(void)
{
    formal_parse_doc();
    formal_depth();
    formal_escape();
    return 0;
}
