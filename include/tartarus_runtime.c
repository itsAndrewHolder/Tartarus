/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "tartarus.h"
#include "tartarus_sync.h"
#include "tartarus_rt_asm.h"

static t_u8 g_linux_scratch[64];

void t_assert_fail(t_u32 site)
{
#ifdef __CPROVER__
    void __CPROVER_assert(int assertion, const char *description);
    (void)site;
    __CPROVER_assert(0, "t_assert_fail reached");
#else
    t_rt_report_site("TARTARUS_ASSERT site=", site);
#endif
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
    volatile unsigned char *p;
    size_t i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((ptr != NULL) || (len == 0U));
    if (ptr == NULL) {
        return;
    }
    /* SAFETY: ptr is non-NULL and owns len bytes; volatile keeps the stores. */
    p = (volatile unsigned char *)ptr;
    for (i = 0U; i < len; ++i) {
        p[i] = 0U;
    }
}

void t_emit_u32(const char *tag, t_u32 val)
{
#ifdef __CPROVER__
    (void)tag;
    (void)val;
#else
    /* CP 3.5: one unbuffered line through t_rt_write, as printf + fflush. */
    t_rt_print_line(1, "T_DIFF:", (tag != NULL) ? tag : "anon", "=",
                    (unsigned long)val, NULL);
#endif
}

void t_emit_i32(const char *tag, t_i32 val)
{
#ifdef __CPROVER__
    (void)tag;
    (void)val;
#else
    const char *sep = "=";
    unsigned long magnitude = (unsigned long)val;
    if (val < 0) {
        /* -(val + 1) cannot overflow, even for the most negative value. */
        t_i32 below = -(val + 1);
        sep = "=-";
        magnitude = (unsigned long)below + 1UL;
    }
    t_assert((val >= 0) || (magnitude != 0UL));
    t_rt_print_line(1, "T_DIFF:", (tag != NULL) ? tag : "anon", sep, magnitude, NULL);
#endif
}

#ifdef __CPROVER__
extern unsigned int nondet_uint(void);
extern unsigned char nondet_uchar(void);
#endif

t_u32 t_nondet_u32(void)
{
#ifdef __CPROVER__
    return (t_u32)nondet_uint();
#else
    return 0U;
#endif
}

t_u8 t_nondet_u8(void)
{
#ifdef __CPROVER__
    return (t_u8)nondet_uchar();
#else
    return 0U;
#endif
}

t_u8 *t_canary_scratch(void)
{
    return g_linux_scratch;
}

int t_mutex_init(t_mutex_t *m)
{
    t_assert(m != NULL);
#ifdef TARTARUS_SYNC_PTHREADS
    if (pthread_mutex_init(&m->native_mtx, NULL) != 0) {
        m->initialized = 0;
        return -1;
    }
    m->initialized = 1;
    return 0;
#else
    m->initialized = 1;
    m->locked = 0;
    return 0;
#endif
}

void t_mutex_lock(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
#ifdef TARTARUS_SYNC_PTHREADS
    t_assert(pthread_mutex_lock(&m->native_mtx) == 0);
#else
    t_assert(m->locked == 0);
    m->locked = 1;
#endif
}

void t_mutex_unlock(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
#ifdef TARTARUS_SYNC_PTHREADS
    t_assert(pthread_mutex_unlock(&m->native_mtx) == 0);
#else
    t_assert(m->locked == 1);
    m->locked = 0;
#endif
}

void t_mutex_destroy(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
#ifdef TARTARUS_SYNC_PTHREADS
    t_assert(pthread_mutex_destroy(&m->native_mtx) == 0);
    m->initialized = 0;
#else
    t_assert(m->locked == 0);
    m->initialized = 0;
#endif
}
