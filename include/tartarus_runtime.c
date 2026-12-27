/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "tartarus.h"
#include "tartarus_rt_asm.h"

static struct t_linux_scratch_s { t_u8 bytes[64]; t_u8 taken; } g_linux_scratch;

void t_assert_fail(t_u32 site)
{
    t_rt_report_site("TARTARUS_ASSERT site=", site);
}

void t_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail(0U);
    }
}

void t_hot_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail(0U);
    }
}

void t_secure_zero(void *ptr, size_t len)
{
    volatile t_u8 *p;
    size_t i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((ptr != NULL) || (len == 0U));
    if (ptr == NULL) {
        return;
    }
    /* SAFETY: ptr is non-NULL and owns len bytes; volatile keeps the stores. */
    p = (volatile t_u8 *)ptr;
    for (i = 0U; i < len; ++i) {
        p[i] = 0U;
    }
}

void t_emit_u32(const char *tag, t_u32 val)
{
    /* CP 3.5: one unbuffered line through t_rt_write, as printf + fflush. */
    t_rt_print_line(1, "T_DIFF:", (tag != NULL) ? tag : "anon", "=",
                    (t_usys)val, NULL);
}

void t_emit_i32(const char *tag, t_i32 val)
{
    const char *sep = "=";
    t_usys magnitude = (t_usys)val;
    if (val < 0) {
        /* -(val + 1) cannot overflow, even for the most negative value. */
        t_i32 below = -(val + 1);
        sep = "=-";
        magnitude = (t_usys)below + 1UL;
    }
    t_assert((val >= 0) || (magnitude != 0UL));
    t_rt_print_line(1, "T_DIFF:", (tag != NULL) ? tag : "anon", sep, magnitude, NULL);
}

t_u32 t_nondet_u32(void)
{
    return 0U;
}

t_u8 t_nondet_u8(void)
{
    return 0U;
}

t_u8 *t_canary_scratch(void)
{
    t_u8 *scratch = (g_linux_scratch.taken == 0U) ? g_linux_scratch.bytes : NULL;
    g_linux_scratch.taken = 1U;
    return scratch;
}

/*
 * Zero n_words whole words at p (CP 6.9). Every store goes through the
 * volatile-qualified p, so the compiler must keep each one: no dead-store
 * elimination and no memset call. This is the one volatile access to ordinary
 * data in the runtime, kept here on purpose (secrets are wiped word by word).
 */
void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words)
{
    t_u32 i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((p != NULL) || (n_words == 0U));
    if (p == NULL) {
        return;
    }
    for (i = 0U; i < n_words; ++i) {
        p[i] = 0U;
    }
}
