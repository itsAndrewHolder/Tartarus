#include <stdio.h>
#include <stdlib.h>

#include "tartarus.h"
#include "tartarus_sync.h"

static t_u8 g_linux_scratch[64];

void t_assert_fail(const char *file, unsigned long line, const char *expr)
{
    const char *safe_file = (file != NULL) ? file : "<unknown>";
    const char *safe_expr = (expr != NULL) ? expr : "<unknown>";
    (void)fprintf(stderr, "TARTARUS_ASSERT_FAIL: %s:%lu: %s\n",
                  safe_file, line, safe_expr);
    (void)fflush(stderr);
    abort();
}

void t_secure_zero(void *ptr, size_t len)
{
    volatile unsigned char *p;
    size_t i;

    if (ptr == NULL) {
        return;
    }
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
    const char *safe_tag = (tag != NULL) ? tag : "anon";
    (void)printf("T_DIFF:%s=%lu\n", safe_tag, (unsigned long)val);
    (void)fflush(stdout);
#endif
}

void t_emit_i32(const char *tag, t_i32 val)
{
#ifdef __CPROVER__
    (void)tag;
    (void)val;
#else
    const char *safe_tag = (tag != NULL) ? tag : "anon";
    (void)printf("T_DIFF:%s=%ld\n", safe_tag, (long)val);
    (void)fflush(stdout);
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
    T_ASSERT(m != NULL);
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
    T_ASSERT(m != NULL);
    T_ASSERT(m->initialized == 1);
#ifdef TARTARUS_SYNC_PTHREADS
    if (pthread_mutex_lock(&m->native_mtx) != 0) {
        t_assert_fail(__FILE__, (unsigned long)__LINE__,
                      "pthread_mutex_lock failed");
    }
#else
    T_ASSERT(m->locked == 0);
    m->locked = 1;
#endif
}

void t_mutex_unlock(t_mutex_t *m)
{
    T_ASSERT(m != NULL);
    T_ASSERT(m->initialized == 1);
#ifdef TARTARUS_SYNC_PTHREADS
    if (pthread_mutex_unlock(&m->native_mtx) != 0) {
        t_assert_fail(__FILE__, (unsigned long)__LINE__,
                      "pthread_mutex_unlock failed");
    }
#else
    T_ASSERT(m->locked == 1);
    m->locked = 0;
#endif
}

void t_mutex_destroy(t_mutex_t *m)
{
    T_ASSERT(m != NULL);
    T_ASSERT(m->initialized == 1);
#ifdef TARTARUS_SYNC_PTHREADS
    if (pthread_mutex_destroy(&m->native_mtx) != 0) {
        t_assert_fail(__FILE__, (unsigned long)__LINE__,
                      "pthread_mutex_destroy failed");
    }
    m->initialized = 0;
#else
    T_ASSERT(m->locked == 0);
    m->initialized = 0;
#endif
}

t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)
{
    t_u32 rem = (t_u32)0xFFFFFFFFUL - a;
    if (b > rem) {
        return (b - rem) - (t_u32)1U;
    }
    return a + b;
}

t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)
{
    if (a >= b) {
        return a - b;
    }
    return ((t_u32)0xFFFFFFFFUL - (b - a)) + (t_u32)1U;
}

t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)
{
    t_u32 a_lo = a & (t_u32)0xFFFFU;
    t_u32 a_hi = (a >> 16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> 16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << 16U;
    return t_wrap_add_u32(lo, mid_hi);
}

t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    t_u32 mask;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    mask = ((t_u32)1U << shift_r) - (t_u32)1U;
    return (t_u32)(((x & mask) << s) | (x >> shift_r));
}

t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}
