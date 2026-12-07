/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "gen_stub.h"

extern t_u32 nondet_u32(void);

int main(void)
{
    gen_stub box;
    t_u32 vals[GEN_STUB_CAP];
    t_u32 out = (t_u32)0U;
    t_u32 i = (t_u32)0U;
    t_u32 idx = nondet_u32();
    t_bool ok = T_FALSE;

    gen_stub_init(&box);
    T_ASSERT(gen_stub_count(&box) == (t_u32)0U);

    for (i = (t_u32)0U; i < (t_u32)GEN_STUB_CAP; i += (t_u32)1U) {
        vals[i] = nondet_u32();
        ok = gen_stub_push(&box, vals[i]);
        T_ASSERT(ok == T_TRUE);
    }
    T_ASSERT(gen_stub_count(&box) == (t_u32)GEN_STUB_CAP);

    ok = gen_stub_push(&box, nondet_u32());
    T_ASSERT(ok == T_FALSE);

    if (idx < (t_u32)GEN_STUB_CAP) {
        ok = gen_stub_get(&box, idx, &out);
        T_ASSERT(ok == T_TRUE);
        T_ASSERT(out == vals[idx]);
    } else {
        ok = gen_stub_get(&box, idx, &out);
        T_ASSERT(ok == T_FALSE);
    }

    return 0;
}
