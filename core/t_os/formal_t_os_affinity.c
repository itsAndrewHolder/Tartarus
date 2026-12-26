/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <errno.h>
#include "t_os_backend.h"
#include "tartarus_os_sys.h"

/*
 * CBMC proof of the affinity calls and the CPU count, once per backend variant
 * (CP 9.13m): any two mask words against a stand-in for the kernel, whose two
 * calls are assembly. It keeps the set it was given, and its own set is any CPUs
 * 0 to 63 with any of one 32-CPU word past them, or, in a kernel that knows only 64 CPUs, those
 * alone: then it writes no word past them. For the CPU count only the first and
 * last 4 CPUs of each of those three words vary: 24 free bits are quick to add
 * up, 96 are not.
 */

/* The kernel's side of the affinity calls: its answer, its set (words 0 and 1
 * and word far_at of 32 CPUs each, of the words that it writes), and the set it
 * was given (words 0 and 1 and all other bits together). */
typedef struct cpus_s {
    t_isys answer;
    t_u32 low[2];
    t_u32 words;
    t_u32 far;
    t_u32 far_at;
    t_u32 given[2];
    t_u32 given_far;
} cpus_t;

static cpus_t g_cpus;

/* CPU word w of a kernel's mask: 32 bits of one native word. */
static t_u32 cpu_word(const t_usys *mask, t_u32 w)
{
    const t_u32 stride = (t_u32)sizeof(t_usys) / 4U;
    const t_usys bits = mask[w / stride] >> ((t_usys)(w % stride) * 32UL);

    return (t_u32)(bits & 0xFFFFFFFFUL);
}

static void add_cpus(t_usys *mask, t_u32 w, t_u32 bits)
{
    const t_u32 stride = (t_u32)sizeof(t_usys) / 4U;

    mask[w / stride] |= (t_usys)bits << ((t_usys)(w % stride) * 32UL);
}

t_isys t_os_sys_k_sched_getaffinity(t_usys nr, t_usys pid, t_usys size, t_usys *mask)
{
    const t_u32 stride = (t_u32)sizeof(t_usys) / 4U;

    (void)nr;
    t_assert(((pid == 0UL) && (size == (4UL * (t_usys)T_OS_MASK_WORDS))) ? T_TRUE : T_FALSE);
    if (g_cpus.answer >= 0L) {
        t_u32 k;

        for (k = 0U; k < ((t_u32)T_OS_MASK_WORDS / stride); ++k) {
            if ((k * stride) < g_cpus.words) {
                mask[k] = 0UL;
            }
        }
        add_cpus(mask, 0U, g_cpus.low[0]);
        add_cpus(mask, 1U, g_cpus.low[1]);
        add_cpus(mask, g_cpus.far_at, g_cpus.far);
    }
    return g_cpus.answer;
}

t_isys t_os_sys_k_sched_setaffinity(t_usys nr, t_usys pid, t_usys size, const t_usys *mask)
{
    t_u32 w;

    (void)nr;
    t_assert(((pid == 0UL) && (size == (4UL * (t_usys)T_OS_MASK_WORDS))) ? T_TRUE : T_FALSE);
    g_cpus.given[0] = cpu_word(mask, 0U);
    g_cpus.given[1] = cpu_word(mask, 1U);
    g_cpus.given_far = 0U;
    for (w = 2U; w < (t_u32)T_OS_MASK_WORDS; ++w) {
        g_cpus.given_far |= cpu_word(mask, w);
    }
    return g_cpus.answer;
}

static void any_cpus(void)
{
    const t_u32 size = t_nondet_u32() & 0x7FFFFFFFU;

    g_cpus.answer = (t_isys)size;
    if (t_nondet_bool() == T_TRUE) {
        g_cpus.answer = -g_cpus.answer;
    }
    g_cpus.low[0] = t_nondet_u32();
    g_cpus.low[1] = t_nondet_u32();
    g_cpus.words = (t_u32)T_OS_MASK_WORDS;
    g_cpus.far = t_nondet_u32();
    if (t_nondet_bool() == T_TRUE) {
        g_cpus.words = 2U;
        g_cpus.far = 0U;
    }
    g_cpus.far_at = 2U + (t_nondet_u32() % ((t_u32)T_OS_MASK_WORDS - 2U));
}

/* How many of the bits 0 to 3 and 28 to 31 of v are set. */
static t_u32 ones(t_u32 v)
{
    const t_u32 low = (v & 1U) + ((v >> 1U) & 1U) + ((v >> 2U) & 1U) + ((v >> 3U) & 1U);
    const t_u32 high = ((v >> 28U) & 1U) + ((v >> 29U) & 1U) + ((v >> 30U) & 1U) + (v >> 31U);

    return low + high;
}

/* The status of a read of the kernel's set, when words of it are asked for. */
static t_os_status_t read_status(t_bool all)
{
    t_os_status_t st = T_OS_OK;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        st = T_OS_UNSUPPORTED;
    } else if (g_cpus.answer < 0L) {
        st = (g_cpus.answer == (t_isys)-EINVAL) ? T_OS_ERR_RANGE : T_OS_ERR_IO;
    } else if ((all == T_FALSE) && (g_cpus.far != 0U)) {
        st = T_OS_ERR_RANGE;
    } else {
        /* The set fits. */
    }
    return st;
}

/* Affinity of two mask words with any bits: an empty set is refused, any other
 * reaches the kernel as it is. A read gives the kernel's set, or ERR_RANGE and
 * no word when that set has a CPU past the words asked for, and writes no word
 * past them. The count is that of the kernel's whole set. */
static void prove_affinity(void)
{
    const t_u32 over = (t_u32)T_OS_MASK_WORDS + 1U;
    const t_bool posix = (t_os_backend() == T_OS_BACKEND_POSIX) ? T_TRUE : T_FALSE;
    t_u32 want[2];
    t_u32 got[3] = { 7U, 8U, 9U };
    t_u32 n = 5U;
    t_os_status_t st;

    any_cpus();
    want[0] = t_nondet_u32();
    want[1] = t_nondet_u32();
    st = t_os_affinity_set(want, 2U);
    if ((want[0] == 0U) && (want[1] == 0U)) {
        t_assert((st == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    } else if (posix == T_TRUE) {
        t_assert((st == ((g_cpus.answer == 0L) ? T_OS_OK : T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
        t_assert(((g_cpus.given[0] == want[0]) && (g_cpus.given[1] == want[1]) &&
                  (g_cpus.given_far == 0U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    }

    any_cpus();
    st = t_os_affinity_get(got, 2U);
    t_assert((st == read_status(T_FALSE)) ? T_TRUE : T_FALSE);
    if (st == T_OS_OK) {
        t_assert(((got[0] == g_cpus.low[0]) && (got[1] == g_cpus.low[1])) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((got[0] == 7U) && (got[1] == 8U)) ? T_TRUE : T_FALSE);
    }

    any_cpus();
    g_cpus.low[0] &= 0xF000000FU;
    g_cpus.low[1] &= 0xF000000FU;
    g_cpus.far &= 0xF000000FU;
    st = t_os_cpu_count(&n);
    t_assert((st == read_status(T_TRUE)) ? T_TRUE : T_FALSE);
    if (st == T_OS_OK) {
        t_assert((n == ((ones(g_cpus.low[0]) + ones(g_cpus.low[1])) + ones(g_cpus.far))) ? T_TRUE
                                                                                         : T_FALSE);
    } else {
        t_assert((n == 5U) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_cpu_count(NULL) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((got[2] == 9U) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_set(NULL, t_nondet_u32()) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_set(want, 0U) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_set(want, over) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_get(NULL, t_nondet_u32()) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_get(got, 0U) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_get(got, over) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_affinity();
    return 0;
}
