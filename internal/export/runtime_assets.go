package export

import (
	"io/fs"
	"path"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/arch"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// TartarusU64OptH is the embedded copy of include/tartarus_u64opt.h, shipped
// only when the slice's compliance tier allows native LP64 64-bit operators.
const TartarusU64OptH = `/*
 * Tartarus Tier 1+ Native 64-Bit Unsigned Operator Type (c89_lp64+)
 *
 * Offered only to LP64 lanes whose Dir 1.1 profile records a 64-bit
 * unsigned long. Tier 0 (portable) slices must use opaque t_u64 instead.
 */

#ifndef TARTARUS_U64OPT_H
#define TARTARUS_U64OPT_H

typedef unsigned long t_u64n;

#endif /* TARTARUS_U64OPT_H */
`

// cycleRuntimeAssets returns the optional assembly sources in modular exports.
// Compile the file selected for the target alongside the lane runtime.
func cycleRuntimeAssets(write func(string, string) error) error {
	seen := make(map[string]bool)
	for _, lane := range lanes.All() {
		source := lane.CycleSource
		if source == "" || seen[source] {
			continue
		}
		seen[source] = true
		raw, err := fs.ReadFile(arch.CycleSources, source)
		if err != nil {
			return err
		}
		if err := write(path.Join("arch", source), string(raw)); err != nil {
			return err
		}
	}
	return nil
}

// dosExportBanner translates the C comment into equivalent MASM comments.
func dosExportBanner(banner string) string {
	banner = strings.TrimPrefix(banner, "/* ")
	banner = strings.TrimSuffix(banner, " */\n")
	return "; " + strings.ReplaceAll(banner, "\n * ", "\n; ") + "\n"
}

// TartarusCyclesH matches include/tartarus_cycles.h verbatim.
const TartarusCyclesH = `#ifndef TARTARUS_CYCLES_H
#define TARTARUS_CYCLES_H

#include "tartarus_types.h"

#ifdef __cplusplus
extern "C" {
#endif

/*
 * Lane-local timing on native Linux x86, bare-metal LEON3, and DOS.
 * Values cannot be compared across lanes. QEMU readings are relative proxies.
 * Native x86 returns TSC ticks, at the reference frequency on invariant-TSC
 * CPUs. A sample costs three reads: hi, lo, then hi again. Accept the sample
 * when both high words agree and keep samples on the same CPU.
 * LEON3 returns GPTIMER ticks at the board's prescaler rate. It uses the
 * Tartarus startup and linker symbol _gptimer_tick_value. The high word is
 * zero. Subtract the low words modulo 2^32 for intervals under one wrap.
 * DOS combines the BIOS tick word and PIT phase into a 32-bit proxy with
 * a zero high word. A pending IRQ0 and the PIT mode can skew short samples.
 */

/* Read the low word of the lane's timing counter. */
t_u32 t_cycles_lo(void);

/* Read the high word, or return zero on the 32-bit counter lanes. */
t_u32 t_cycles_hi(void);

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_CYCLES_H */
`

// TartarusTypesH matches include/tartarus_types.h verbatim.
const TartarusTypesH = `#ifndef TARTARUS_TYPES_H
#define TARTARUS_TYPES_H

/*
 * Tartarus Portable Exact-Width C89 Types
 *
 * ISO C89 lacks <stdint.h> and <stdbool.h>. This header resolves exact 8/16/32-bit
 * signed and unsigned integer types purely from <limits.h> so slices compile
 * identically across 16-bit DOS, 32-bit SPARC, 64-bit Linux LP64, and Windows LLP64.
 */

#include <limits.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Exact 8-bit unsigned and signed integer types. */
typedef unsigned char t_u8;
typedef signed char t_i8;

/* Exact 16-bit unsigned and signed integer types. */
#if defined(USHRT_MAX) && (USHRT_MAX == 0xFFFFU)
typedef unsigned short t_u16;
typedef signed short t_i16;
#elif defined(UINT_MAX) && (UINT_MAX == 0xFFFFU)
typedef unsigned int t_u16;
typedef signed int t_i16;
#else
#error "No 16-bit integer type found in <limits.h>"
#endif

/* Exact 32-bit unsigned and signed integer types (int on 32/64-bit, long on 16-bit DOS). */
#if defined(UINT_MAX) && (UINT_MAX == 0xFFFFFFFFUL)
typedef unsigned int t_u32;
typedef signed int t_i32;
#elif defined(ULONG_MAX) && (ULONG_MAX == 0xFFFFFFFFUL)
typedef unsigned long t_u32;
typedef signed long t_i32;
#else
#error "No 32-bit integer type found in <limits.h>"
#endif

/* Portable C89 boolean type (use T_FALSE and T_TRUE). */
typedef int t_bool;

#define T_FALSE 0
#define T_TRUE  1

/* Compile-time width verification using pure C89 constant array bounds. */
extern int t_sa_char_bit_8[(CHAR_BIT == 8) ? 1 : -1];
extern int t_sa_u8_size_1[(sizeof(t_u8) == 1U) ? 1 : -1];
extern int t_sa_i8_size_1[(sizeof(t_i8) == 1U) ? 1 : -1];
extern int t_sa_u16_size_2[(sizeof(t_u16) == 2U) ? 1 : -1];
extern int t_sa_i16_size_2[(sizeof(t_i16) == 2U) ? 1 : -1];
extern int t_sa_u32_size_4[(sizeof(t_u32) == 4U) ? 1 : -1];
extern int t_sa_i32_size_4[(sizeof(t_i32) == 4U) ? 1 : -1];

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_TYPES_H */
`

// TartarusTypesBody is the inner body of tartarus_types.h (guarded by TARTARUS_TYPES_H).
const TartarusTypesBody = `/* Exact 8-bit unsigned and signed integer types. */
typedef unsigned char t_u8;
typedef signed char t_i8;

/* Exact 16-bit unsigned and signed integer types. */
#if defined(USHRT_MAX) && (USHRT_MAX == 0xFFFFU)
typedef unsigned short t_u16;
typedef signed short t_i16;
#elif defined(UINT_MAX) && (UINT_MAX == 0xFFFFU)
typedef unsigned int t_u16;
typedef signed int t_i16;
#else
#error "No 16-bit integer type found in <limits.h>"
#endif

/* Exact 32-bit unsigned and signed integer types (int on 32/64-bit, long on 16-bit DOS). */
#if defined(UINT_MAX) && (UINT_MAX == 0xFFFFFFFFUL)
typedef unsigned int t_u32;
typedef signed int t_i32;
#elif defined(ULONG_MAX) && (ULONG_MAX == 0xFFFFFFFFUL)
typedef unsigned long t_u32;
typedef signed long t_i32;
#else
#error "No 32-bit integer type found in <limits.h>"
#endif

/* Portable C89 boolean type (use T_FALSE and T_TRUE). */
typedef int t_bool;

#define T_FALSE 0
#define T_TRUE  1

/* Compile-time width verification using pure C89 constant array bounds. */
extern int t_sa_char_bit_8[(CHAR_BIT == 8) ? 1 : -1];
extern int t_sa_u8_size_1[(sizeof(t_u8) == 1U) ? 1 : -1];
extern int t_sa_i8_size_1[(sizeof(t_i8) == 1U) ? 1 : -1];
extern int t_sa_u16_size_2[(sizeof(t_u16) == 2U) ? 1 : -1];
extern int t_sa_i16_size_2[(sizeof(t_i16) == 2U) ? 1 : -1];
extern int t_sa_u32_size_4[(sizeof(t_u32) == 4U) ? 1 : -1];
extern int t_sa_i32_size_4[(sizeof(t_i32) == 4U) ? 1 : -1];`

// TartarusH matches include/tartarus.h for standalone modular exports.
const TartarusH = `#ifndef TARTARUS_H
#define TARTARUS_H

#include <stddef.h>
#include "tartarus_types.h"

#ifdef __cplusplus
extern "C" {
#endif

void t_assert_fail(const char *file, unsigned long line, const char *expr);
void t_assert(t_bool ok);
void t_hot_assert(t_bool ok);
void t_assert_fail_at(t_u32 site);
void t_secure_zero(void *ptr, size_t len);
void t_emit_u32(const char *tag, t_u32 val);
void t_emit_i32(const char *tag, t_i32 val);
t_u32 t_nondet_u32(void);
t_u8 t_nondet_u8(void);
t_u8 *t_canary_scratch(void);

#if !defined(TARTARUS_NO_INLINE_RTMATH) && \
    (defined(__cplusplus) || (defined(__STDC_VERSION__) && __STDC_VERSION__ >= 199901L))
#define TARTARUS_RTMATH_INLINE 1

static inline t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)
{
    t_u32 rem = (t_u32)0xFFFFFFFFUL - a;
    if (b > rem) {
        return (b - rem) - (t_u32)1U;
    }
    return a + b;
}

static inline t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)
{
    if (a >= b) {
        return a - b;
    }
    return ((t_u32)0xFFFFFFFFUL - (b - a)) + (t_u32)1U;
}

static inline t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)
{
    t_u32 a_lo = a & (t_u32)0xFFFFU;
    t_u32 a_hi = (a >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << (t_u32)16U;
    return t_wrap_add_u32(lo, mid_hi);
}

static inline t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    return (t_u32)(((x & (((t_u32)1U << shift_r) - (t_u32)1U)) << s) | (x >> shift_r));
}

static inline t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}

#else

t_u32 t_wrap_add_u32(t_u32 a, t_u32 b);
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b);
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b);
t_u32 t_rotl_u32(t_u32 x, t_u32 n);
t_u32 t_rotr_u32(t_u32 x, t_u32 n);

#endif

#define T_STATIC_ASSERT(cond, tag) \
    extern int t_static_assert_##tag[(cond) ? 1 : -1]

#ifdef __CPROVER__
void __CPROVER_assert(int assertion, const char *description);
#define T_ASSERT(cond) __CPROVER_assert((cond), #cond)
#else
#define T_ASSERT(cond) \
    do { \
        if (!(cond)) { \
            t_assert_fail(__FILE__, (unsigned long)__LINE__, #cond); \
        } \
    } while (0)
#endif

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_H */
`

// TartarusSyncH matches include/tartarus_sync.h verbatim.
const TartarusSyncH = `#ifndef TARTARUS_SYNC_H
#define TARTARUS_SYNC_H

#if defined(TARTARUS_SYNC_PTHREADS) && !defined(_POSIX_C_SOURCE)
#define _POSIX_C_SOURCE 200112L
#endif

#include "tartarus.h"

#ifdef TARTARUS_SYNC_PTHREADS
#include <pthread.h>
#endif

#ifdef __cplusplus
extern "C" {
#endif

struct t_mutex_s {
#ifdef TARTARUS_SYNC_PTHREADS
    pthread_mutex_t native_mtx;
    int initialized;
#else
    int initialized;
    int locked;
#endif
};

typedef struct t_mutex_s t_mutex_t;

int t_mutex_init(t_mutex_t *m);
void t_mutex_lock(t_mutex_t *m);
void t_mutex_unlock(t_mutex_t *m);
void t_mutex_destroy(t_mutex_t *m);

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_SYNC_H */
`

// TRtMathC matches core/t_rtmath/t_rtmath.c verbatim.
const TRtMathC = `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/* @tartarus-hot */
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
    t_u32 a_hi = (a >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << (t_u32)16U;
    return t_wrap_add_u32(lo, mid_hi);
}

t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    return (t_u32)(((x & (((t_u32)1U << shift_r) - (t_u32)1U)) << s) | (x >> shift_r));
}

t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}
`

// ExportSiteRuntime supplies the assertion path for standalone hosted exports.
const ExportSiteRuntime = `#include <signal.h>
#include <stdlib.h>
#ifdef _WIN32
#include <io.h>
#else
#include <unistd.h>
#endif

static long t_rt_write(int fd, const char *text, unsigned long len)
{
#ifdef _WIN32
    return (long)_write(fd, text, (unsigned int)len);
#else
    return (long)write(fd, text, (size_t)len);
#endif
}

static void t_rt_trap(void)
{
    (void)raise(SIGILL);
    exit(EXIT_FAILURE);
}

void t_assert_fail_at(t_u32 site)
{
    char text[] = "TARTARUS_ASSERT site=00000000\n";
    unsigned long off = 0UL;
    unsigned int n;
    for (n = 0U; n < 8U; ++n) {
        unsigned int shift = (7U - n) * 4U;
        text[21U + n] = "0123456789abcdef"[(site >> shift) & (t_u32)15U];
    }
    while (off < (unsigned long)sizeof(text) - 1UL) {
        long count = t_rt_write(2, &text[off], (unsigned long)sizeof(text) - 1UL - off);
        if (count <= 0L) {
            break;
        }
        off += (unsigned long)count;
    }
    t_rt_trap();
}

void t_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail_at(0U);
    }
}

void t_hot_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail_at(0U);
    }
}
`

// TartarusRuntimeCBase is the non-sync runtime implementation for modular non-concurrent exports.
const TartarusRuntimeCBase = `#include <stdio.h>
#include <stdlib.h>

#include "tartarus.h"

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
    const char *safe_tag = (tag != NULL) ? tag : "anon";
    (void)printf("T_DIFF:%s=%lu\n", safe_tag, (unsigned long)val);
    (void)fflush(stdout);
}

void t_emit_i32(const char *tag, t_i32 val)
{
    const char *safe_tag = (tag != NULL) ? tag : "anon";
    (void)printf("T_DIFF:%s=%ld\n", safe_tag, (long)val);
    (void)fflush(stdout);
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
    return g_linux_scratch;
}
`

// TartarusRuntimeCSync adds mutex primitives when concurrency == "concurrent".
const TartarusRuntimeCSync = `
#include "tartarus_sync.h"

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
`
