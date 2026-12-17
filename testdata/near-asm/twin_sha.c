/* (a) The SHA-256 twin is the t_sha256 slice in its production form
 * (CP 8.21f): t_sha256_open.c is core/t_sha256/t_sha256.c after the
 * runner's assertion open-coding (CP 5.7), byte for byte what the L4
 * builds and the export compile. Each assert site there reads
 * "if (!(cond)) { t_assert_fail(0x<site>UL); }", and t_assert_fail lives
 * out of line in another translation unit (driver.c), as the runtime keeps
 * it, so the optimizer sees no more than production does.
 * TestNearAsmExperiment/open_coded checks the copy against the runner and
 * NEARASM_REGEN=1 rewrites it. */
#include "na.h"
#include "tartarus.h"

void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words)
{
    t_u32 i;

    for (i = 0U; i < n_words; ++i) {
        p[i] = 0U;
    }
}

#include "t_sha256_open.c"

void na_sha_twin(t_u32 *state, const t_u8 *block)
{
    t_u32 w[T_SHA256_SCHED_WORDS];

    sha_load_block(w, block);
    sha_rounds(state, w);
}
