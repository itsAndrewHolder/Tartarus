/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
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

    /* A NULL buffer is only valid when there is nothing to zero. */
    T_ASSERT((ptr != NULL) || (len == 0U));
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
