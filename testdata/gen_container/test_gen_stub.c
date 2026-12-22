/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "gen_stub.h"

int main(void)
{
    gen_stub box;
    t_u32 out = (t_u32)0U;
    t_u32 i = (t_u32)0U;
    t_bool ok = T_FALSE;

    gen_stub_init(NULL);
    if ((gen_stub_count(NULL) != (t_u32)0U) ||
        (gen_stub_push(NULL, (t_u32)1U) != T_FALSE) ||
        (gen_stub_get(NULL, (t_u32)0U, &out) != T_FALSE)) {
        return 1;
    }

    gen_stub_init(&box);
    if (gen_stub_get(&box, (t_u32)0U, NULL) != T_FALSE) {
        return 1;
    }
    t_emit_u32("init_count", gen_stub_count(&box));
    if (gen_stub_count(&box) != (t_u32)0U) {
        return 1;
    }

    ok = gen_stub_get(&box, (t_u32)0U, &out);
    t_emit_u32("empty_get", (ok != T_FALSE) ? (t_u32)1U : (t_u32)0U);
    if (ok != T_FALSE) {
        return 1;
    }

    for (i = (t_u32)0U; i < (t_u32)GEN_STUB_CAP; i += (t_u32)1U) {
        ok = gen_stub_push(&box, (i + (t_u32)1U) * (t_u32)10U);
        if (ok != T_TRUE) {
            return 1;
        }
    }
    t_emit_u32("full_count", gen_stub_count(&box));
    if (gen_stub_count(&box) != (t_u32)GEN_STUB_CAP) {
        return 1;
    }

    ok = gen_stub_push(&box, (t_u32)99U);
    t_emit_u32("overflow_push", (ok != T_FALSE) ? (t_u32)1U : (t_u32)0U);
    if (ok != T_FALSE) {
        return 1;
    }

    for (i = (t_u32)0U; i < (t_u32)GEN_STUB_CAP; i += (t_u32)1U) {
        t_u32 want = (i + (t_u32)1U) * (t_u32)10U;
        ok = gen_stub_get(&box, i, &out);
        if ((ok != T_TRUE) || (out != want)) {
            return 1;
        }
    }
    t_emit_u32("last_val", out);

    ok = gen_stub_get(&box, (t_u32)GEN_STUB_CAP, &out);
    t_emit_u32("oob_get", (ok != T_FALSE) ? (t_u32)1U : (t_u32)0U);
    if (ok != T_FALSE) {
        return 1;
    }

    return 0;
}
