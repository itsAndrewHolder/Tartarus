/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_json.h"

/* Bytes of the mixed document: every token kind, a key chain, escapes and UTF-8. */
enum {
    FORMAL_DOC_LEN = 44
};
/* Tokens of the mixed document. */
enum {
    FORMAL_DOC_TOKS = 10
};
/* Opening brackets of the depth proof: one more than the limit. */
enum {
    FORMAL_DEEP_LEN = 65
};
/* Token storage of the depth proof. */
enum {
    FORMAL_DEEP_TOKS = 70
};
/* Bytes of the escaper source and the largest escaped length it can have. */
enum {
    FORMAL_SRC_LEN = 12,
    FORMAL_DST_CAP = 32
};
/* Escaped length of the escaper source. */
enum {
    FORMAL_SRC_R = 20
};
/* Overlap proof: source bytes, where they lie in the one array, and its size
 * (three escapes of six bytes fit before, over and after them). */
enum {
    FORMAL_LAP_LEN = 3,
    FORMAL_LAP_AT = 8,
    FORMAL_LAP_ROOM = 28
};
/* Marker byte pre-filled in output space that must stay untouched. */
enum {
    FORMAL_FILL = 0xA5
};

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
enum {
    FORMAL_CUTS = 8
};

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
        t_assert(t_json_init(&p) == T_JSON_OK);
        if (t_json_parse(&p, doc, FORMAL_DOC_LEN, toks, cap, &count) == T_JSON_ERR_NOMEM) {
            t_assert((cap < FORMAL_DOC_TOKS) && (p.depth <= (t_u32)T_JSON_MAX_DEPTH));
            t_assert(t_json_parse(&p, doc, FORMAL_DOC_LEN, toks, FORMAL_DOC_TOKS, &count) ==
                     T_JSON_OK);
        }
        t_assert((count == FORMAL_DOC_TOKS) && (toks[FORMAL_DOC_TOKS - 1U].parent == 8));
    }
    for (i = 0U; i < FORMAL_CUTS; ++i) {
        t_assert(t_json_init(&p) == T_JSON_OK);
        t_assert((t_json_parse(&p, doc, cuts[i], NULL, 0U, &count) == T_JSON_ERR_PART) ||
                 (cuts[i] == FORMAL_DOC_LEN));
        t_assert(p.depth <= (t_u32)T_JSON_MAX_DEPTH);
        /* A finished parse, or one that counted tokens so far: storage now is refused. */
        t_assert(t_json_parse(&p, doc, FORMAL_DOC_LEN, toks, FORMAL_DOC_TOKS, &count) ==
                 T_JSON_ERR_ARG);
    }
    t_assert(t_json_init(&p) == T_JSON_OK);
    t_assert(t_json_parse(&p, doc, cuts[1], toks, FORMAL_DOC_TOKS, &count) == T_JSON_ERR_PART);
    /* The other way round: counting on after tokens were stored is refused, and changes nothing. */
    t_assert(t_json_parse(&p, doc, FORMAL_DOC_LEN, NULL, 0U, &count) == T_JSON_ERR_ARG);
    t_assert(t_json_parse(&p, doc, FORMAL_DOC_LEN, toks, FORMAL_DOC_TOKS, &count) == T_JSON_OK);
    t_assert(count == FORMAL_DOC_TOKS);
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
        t_assert(t_json_init(&p) == T_JSON_OK);
        st = t_json_parse(&p, formal_deep, FORMAL_DEEP_LEN, toks, caps[i], &count);
        t_assert(p.depth <= (t_u32)T_JSON_MAX_DEPTH);
        t_assert((st == T_JSON_ERR_DEPTH) == (caps[i] >= (t_u32)T_JSON_MAX_DEPTH));
        t_assert((st == T_JSON_ERR_NOMEM) == (caps[i] < (t_u32)T_JSON_MAX_DEPTH));
    }
    t_assert(t_json_parse(&p, formal_deep, FORMAL_DEEP_LEN, toks, FORMAL_DEEP_TOKS, &count) ==
             T_JSON_ERR_ARG);
    t_assert(count == 7U);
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
    t_assert(r == FORMAL_SRC_R);
    if (cap < FORMAL_SRC_R) {
        t_assert(st == T_JSON_ERR_CAPACITY);
        for (i = 0U; i < FORMAL_DST_CAP; ++i) {
            t_assert(dst[i] == FORMAL_FILL);
        }
    } else {
        t_assert((st == T_JSON_OK) && (r <= cap));
        for (i = FORMAL_SRC_R; i < FORMAL_DST_CAP; ++i) {
            t_assert(dst[i] == FORMAL_FILL);
        }
    }
    r = 0U;
    t_assert(t_json_escape_str(formal_bad, 3U, dst, cap, &r) == T_JSON_ERR_INVAL);
    t_assert(r == 0U);
    t_assert(t_json_escape_str(formal_src, FORMAL_SRC_LEN, NULL, 0U, &r) == T_JSON_ERR_CAPACITY);
    t_assert(r == FORMAL_SRC_R);
}

/* Source text and output in one array, any place and capacity of the output:
 * the byte at any k outside dst[0 .. cap - 1] keeps its value. */
static void formal_lap(const t_u8 *text)
{
    t_u8 room[FORMAL_LAP_ROOM];
    t_u32 at = t_nondet_u32() % (t_u32)FORMAL_LAP_ROOM;
    t_u32 cap = t_nondet_u32() % ((t_u32)FORMAL_LAP_ROOM - at + 1U);
    t_u32 k = t_nondet_u32() % (t_u32)FORMAL_LAP_ROOM;
    t_u32 r = FORMAL_SRC_R;
    t_json_status_t st;
    t_u8 was;
    t_u32 i;

    for (i = 0U; i < FORMAL_LAP_ROOM; ++i) {
        room[i] = FORMAL_FILL;
    }
    for (i = 0U; i < FORMAL_LAP_LEN; ++i) {
        room[FORMAL_LAP_AT + i] = text[i];
    }
    was = room[k];
    st = t_json_escape_str(&room[FORMAL_LAP_AT], FORMAL_LAP_LEN, &room[at], cap, &r);
    t_assert((st == T_JSON_OK) || (st == T_JSON_ERR_ARG) || (st == T_JSON_ERR_CAPACITY));
    t_assert((st != T_JSON_ERR_ARG) || (r == FORMAL_SRC_R));
    t_assert((st != T_JSON_OK) || (r <= cap));
    t_assert(((st != T_JSON_ERR_CAPACITY) && (k >= at) && (k < (at + cap))) || (room[k] == was));
}

/* Texts whose own escapes land on a byte not read yet: it then needs more or
 * fewer bytes than it was measured with. */
static void formal_escape_overlap(void)
{
    static const t_u8 grows[FORMAL_LAP_LEN] = { 0x22U, 0x61U, 0x61U };
    static const t_u8 mixed[FORMAL_LAP_LEN] = { 0x61U, 0x01U, 0x22U };

    formal_lap(grows);
    formal_lap(mixed);
}

int main(void)
{
    formal_parse_doc();
    formal_depth();
    formal_escape();
    formal_escape_overlap();
    return 0;
}
