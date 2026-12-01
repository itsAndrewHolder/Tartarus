/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "t_json.h"

int main(void)
{
    t_u8 buf[5];
    t_json_tok_t toks[4];
    t_json_parser_t p;
    t_u32 len;
    t_u32 cap;
    t_u32 i;
    t_i32 rc;
    t_i32 rc_dry;
    t_u8 src[3];
    t_u8 dst[18];
    t_u32 src_len;
    t_u32 dst_cap;
    t_u32 out_len;
    t_bool ok;

    buf[0] = t_nondet_u8();
    buf[1] = t_nondet_u8();
    buf[2] = t_nondet_u8();
    buf[3] = t_nondet_u8();
    buf[4] = t_nondet_u8();
    len = t_nondet_u32() % (t_u32)6U;
    cap = t_nondet_u32() % (t_u32)5U;

    /* Proof 1: Arbitrary 0..5 byte input with 0..4 token capacity. */
    t_json_init(&p);
    rc = t_json_parse(&p, buf, len, toks, cap);
    T_ASSERT(rc >= T_JSON_ERR_ARG);
    T_ASSERT(rc <= (t_i32)cap);
    if (rc >= (t_i32)0) {
        /* BOUND: rc <= cap <= 4. */
        for (i = (t_u32)0U; i < (t_u32)rc; i = i + (t_u32)1U) {
            T_ASSERT(toks[i].start >= (t_i32)0);
            T_ASSERT(toks[i].end >= toks[i].start);
            T_ASSERT((t_u32)toks[i].end <= len);
            T_ASSERT(toks[i].parent >= T_JSON_NONE);
            T_ASSERT(toks[i].parent < (t_i32)i);
        }
    }

    /* Proof 2: Dry-run token counting with tokens == NULL. */
    t_json_init(&p);
    rc_dry = t_json_parse(&p, buf, len, NULL, (t_u32)0U);
    T_ASSERT(rc_dry >= T_JSON_ERR_ARG);
    T_ASSERT(rc_dry <= (t_i32)len);

    /* Proof 3: Bounded RFC 8259 string escaping on arbitrary 0..3 bytes. */
    src[0] = t_nondet_u8();
    src[1] = t_nondet_u8();
    src[2] = t_nondet_u8();
    src_len = t_nondet_u32() % (t_u32)4U;
    dst_cap = t_nondet_u32() % (t_u32)19U;
    out_len = (t_u32)0U;
    ok = t_json_escape_str(src, src_len, dst, dst_cap, &out_len);
    if (ok == T_TRUE) {
        T_ASSERT(out_len <= dst_cap);
    }
    if (dst_cap >= (src_len * (t_u32)6U)) {
        T_ASSERT(ok == T_TRUE);
    }
    return 0;
}
