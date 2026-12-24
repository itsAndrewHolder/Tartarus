/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool_wide.h"

/*
 * Host driver for the fuzz harness's model comparison (CP 9.13k): `make
 * fuzz-model-wide STEPS=<n> SEED=<s>` runs t_pool_wide_fuzz_model (fuzz_t_pool_wide.c)
 * for n random operations and fails on any mismatch with the reference
 * model. The libFuzzer gate (M10) links fuzz_t_pool_wide.c without this file,
 * using its LLVMFuzzerTestOneInput entry point instead.
 */

t_u32 t_pool_wide_fuzz_model(t_u32 seed, t_u32 steps);

/* Parse a decimal t_u32; T_FALSE on an empty string, a non-digit or overflow. */
static t_bool parse_u32(const char *s, t_u32 *out)
{
    t_u32 v = 0U;
    t_u32 i = 0U;
    t_bool ok = (s[0] != '\0') ? T_TRUE : T_FALSE;

    while ((ok == T_TRUE) && (s[i] != '\0')) {
        t_u32 d;

        if ((s[i] < '0') || (s[i] > '9')) {
            ok = T_FALSE;
        } else {
            d = (t_u32)s[i] - (t_u32)'0';
            if (v > (((t_u32)0xFFFFFFFFUL - d) / 10U)) {
                ok = T_FALSE;
            } else {
                v = (v * 10U) + d;
            }
        }
        ++i;
    }
    *out = v;
    return ok;
}

int main(int argc, char **argv)
{
    t_u32 steps = 0U;
    t_u32 seed = 0U;
    t_u32 bad;
    t_i32 rc = 2;

    if ((argc == 3) && (parse_u32(argv[1], &steps) == T_TRUE) &&
        (parse_u32(argv[2], &seed) == T_TRUE)) {
        bad = t_pool_wide_fuzz_model(seed, steps);
        t_emit_u32("fuzz_model_steps", steps);
        t_emit_u32("fuzz_model_mismatches", bad);
        rc = (bad == 0U) ? 0 : 1;
    }
    return rc;
}
