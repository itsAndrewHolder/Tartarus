/* Hosted oracle only. The slice itself builds under strict C89. */
#define _GNU_SOURCE
#include <assert.h>
#include <errno.h>
#include <linux/futex.h>
#include <stdint.h>
#include <stdio.h>
#include <sys/syscall.h>
#include <time.h>
#include <unistd.h>
#include "t_os.h"
#include "t_os_sys.h"

static int64_t ns(long sec, long nsec)
{
    return (int64_t)sec * INT64_C(1000000000) + (int64_t)nsec;
}

static int64_t libc_clock(clockid_t id)
{
    struct timespec ts;
    assert(clock_gettime(id, &ts) == 0);
    return ns(ts.tv_sec, ts.tv_nsec);
}

static void compare_clock(clockid_t id)
{
    long ts[2];
    t_u64 value;
    int64_t before = libc_clock(id);
    assert(t_os_sys_clock_gettime(id, ts) == 0);
    assert((id == CLOCK_REALTIME ? t_os_clock_real(&value) : t_os_clock_mono(&value)) == T_OS_OK);
    int64_t after = libc_clock(id);
    uint64_t api = ((uint64_t)t_u64_hi(value) << 32) | t_u64_lo(value);
    assert(ts[1] >= 0 && ts[1] < 1000000000L);
    assert(before <= ns(ts[0], ts[1]) && ns(ts[0], ts[1]) <= after);
    assert((uint64_t)before <= api && api <= (uint64_t)after);
}

static void compare_sleep(void)
{
    const long raw[2] = {0L, 2000000L};
    const struct timespec req = {0, 2000000L};
    int64_t before = libc_clock(CLOCK_MONOTONIC);
    assert(t_os_sys_nanosleep(raw, NULL) == 0);
    int64_t elapsed = libc_clock(CLOCK_MONOTONIC) - before;
    assert(2000000 <= elapsed && elapsed < 2000000000);

    before = libc_clock(CLOCK_MONOTONIC);
    assert(nanosleep(&req, NULL) == 0);
    elapsed = libc_clock(CLOCK_MONOTONIC) - before;
    assert(2000000 <= elapsed && elapsed < 2000000000);
}

static long libc_futex(volatile t_u32 *word, int op, t_u32 val, const struct timespec *timeout)
{
    long ret = syscall(SYS_futex, word, op, val, timeout, NULL, 0U);
    return ret < 0 ? -(long)errno : ret;
}

static void compare_futex(void)
{
    volatile t_u32 word = 11U;
    const long raw[2] = {0L, 1000000L};
    const struct timespec timeout = {0, 1000000L};

    long expected = libc_futex(&word, FUTEX_WAIT, 10U, &timeout);
    assert(expected == -EAGAIN);
    assert(t_os_sys_futex(&word, FUTEX_WAIT, 10U, raw, NULL, 0U) == expected);

    expected = libc_futex(&word, FUTEX_WAIT, 11U, &timeout);
    assert(expected == -ETIMEDOUT);
    assert(t_os_sys_futex(&word, FUTEX_WAIT, 11U, raw, NULL, 0U) == expected);

    expected = libc_futex(&word, FUTEX_WAKE, 1U, NULL);
    assert(expected == 0L);
    assert(t_os_sys_futex(&word, FUTEX_WAKE, 1U, NULL, NULL, 0U) == expected);
    assert(word == 11U);
}

int main(void)
{
    compare_clock(CLOCK_MONOTONIC);
    compare_clock(CLOCK_REALTIME);
    compare_sleep();
    compare_futex();
    puts("clock_gettime, nanosleep and futex agree with the hosted oracle");
    return 0;
}
