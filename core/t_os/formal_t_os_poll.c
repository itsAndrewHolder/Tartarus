/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <errno.h>
#include <poll.h>
#include "t_os_backend.h"
#include "tartarus_os_sys.h"

/*
 * CBMC proofs of t_os_poll (CP 9.13m), once per backend variant. poll ends in
 * a system-call entry that is assembly, so t_os_sys_k_poll below stands for the
 * kernel: it keeps the descriptors, the events and the time that it was asked
 * for, answers anything, and marks what it found with any 15 bits.
 *   - prove_poll: any number of entries, of which one has any handle and any
 *     events, and any time of 32 bits; the others wait for the standard output;
 *   - prove_timeouts: nanoseconds to milliseconds at the written-out edges.
 * That the kernel waits for as long as it was asked is the matter of
 * test_t_os.c and TestOsSockets.
 */

/* The kernel's side of a poll. */
typedef struct kernel_s {
    t_isys answer;
    t_u32 calls;
    t_usys count;
    t_usys timeout;
    t_u32 fds[T_OS_POLL_MAX];
    t_u32 asked[T_OS_POLL_MAX];
    t_u32 found[T_OS_POLL_MAX];
} kernel_t;

static kernel_t g_kernel;

t_isys t_os_sys_k_poll(t_usys nr, void *fds, t_usys n, t_usys timeout)
{
    t_u32 k;

    (void)nr;
    g_kernel.calls = g_kernel.calls + 1U;
    g_kernel.count = n;
    g_kernel.timeout = timeout;
    t_assert(((fds != NULL) && (n <= (t_usys)T_OS_POLL_MAX)) ? T_TRUE : T_FALSE);
    for (k = 0U; (k < (t_u32)T_OS_POLL_MAX) && ((t_usys)k < n); ++k) {
        struct pollfd one;
        const t_u32 size = (t_u32)sizeof(one);

        t_model_copy(&one, 0U, fds, k * size, size);
        g_kernel.fds[k] = (t_u32)one.fd;
        g_kernel.asked[k] = (t_u32)(t_u16)one.events;
        one.revents = (short)g_kernel.found[k];
        t_model_copy(fds, k * size, &one, 0U, size);
    }
    return g_kernel.answer;
}

/* Whatever the kernel answers and finds next. */
static void any_kernel(void)
{
    const t_u32 size = t_nondet_u32() & 0x7FFFFFFFU;
    t_u32 k;

    g_kernel.calls = 0U;
    g_kernel.answer = (t_isys)size;
    if (t_nondet_bool() == T_TRUE) {
        g_kernel.answer = -g_kernel.answer;
    }
    for (k = 0U; k < (t_u32)T_OS_POLL_MAX; ++k) {
        g_kernel.found[k] = t_nondet_u32() & 0x7FFFU;
    }
}

/* A handle that no open gave out: any value past the standard ones. */
static t_os_fd_t never_opened(void)
{
    t_os_fd_t fd = t_nondet_u32();

    if (fd <= (t_u32)T_OS_STDERR) {
        fd = fd + 3U;
    }
    return fd;
}

/* The bits of t_os.h for the kernel's bits. */
static t_u32 found_as(t_u32 got)
{
    t_u32 out = 0U;

    out |= ((got & (t_u32)POLLIN) != 0U) ? (t_u32)T_OS_POLL_IN : 0U;
    out |= ((got & (t_u32)POLLOUT) != 0U) ? (t_u32)T_OS_POLL_OUT : 0U;
    out |= ((got & ((t_u32)POLLERR | (t_u32)POLLNVAL)) != 0U) ? (t_u32)T_OS_POLL_ERR : 0U;
    out |= ((got & (t_u32)POLLHUP) != 0U) ? (t_u32)T_OS_POLL_HUP : 0U;
    return out;
}

/* The kernel's bits for the bits of t_os.h that a caller may wait for. */
static t_u32 asked_as(t_u32 events)
{
    t_u32 out = 0U;

    out |= ((events & (t_u32)T_OS_POLL_IN) != 0U) ? (t_u32)POLLIN : 0U;
    out |= ((events & (t_u32)T_OS_POLL_OUT) != 0U) ? (t_u32)POLLOUT : 0U;
    return out;
}

/* The entry of prove_poll that has any handle: which one it is, the handle and
 * its descriptor, and whether the handle is open. */
typedef struct subject_s {
    t_u32 at;
    t_os_fd_t fd;
    t_u32 bfd;
    t_bool open;
} subject_t;

/* The standard output, a file that this state opened, or a handle that no open
 * gave out. */
static subject_t any_subject(t_os_t *s)
{
    subject_t it;
    t_os_fd_t file = 0U;

    it.at = t_nondet_u32() % (t_u32)T_OS_POLL_MAX;
    it.fd = (t_os_fd_t)T_OS_STDOUT;
    it.bfd = 1U;
    it.open = T_TRUE;
    if (t_nondet_bool() == T_TRUE) {
        if (t_os_temp_open(s, &file) == T_OS_OK) {
            it.fd = file;
            it.bfd = s->slot[0].bfd;
        }
    } else if (t_nondet_bool() == T_TRUE) {
        it.fd = never_opened();
        it.open = T_FALSE;
    } else {
        /* The standard output. */
    }
    return it;
}

/* The status that t_os.h promises for n entries of which it has these events. */
static t_os_status_t promised(const subject_t *it, t_u32 n, t_u32 events)
{
    const t_bool in_use = (it->at < n) ? T_TRUE : T_FALSE;
    t_os_status_t want = T_OS_OK;

    if (n > (t_u32)T_OS_POLL_MAX) {
        want = T_OS_ERR_ARG;
    } else if ((in_use == T_TRUE) && (events > 3U)) {
        want = T_OS_ERR_ARG;
    } else if ((in_use == T_TRUE) && (it->open == T_FALSE)) {
        want = T_OS_ERR_BADF;
    } else if (t_os_backend() != T_OS_BACKEND_POSIX) {
        want = T_OS_UNSUPPORTED;
    } else if (g_kernel.answer < 0L) {
        want = (g_kernel.answer == -(t_isys)EINTR) ? T_OS_INTR : T_OS_ERR_IO;
    } else {
        /* The kernel answers. */
    }
    return want;
}

/*
 * Any n over a set of T_OS_POLL_MAX entries. A larger n and an unknown event
 * are ERR_ARG, a handle that is not open is ERR_BADF, uart and none are
 * UNSUPPORTED, and the kernel is asked in no such case. Otherwise it gets each
 * entry's descriptor and events. On OK each of the n entries holds what it
 * found, in the bits of t_os.h, and *ready counts those that hold any; on a
 * failure they are 0 and so is *ready. The entries past n never change, and a
 * refused n leaves the whole set alone.
 */
static void prove_poll(void)
{
    const t_u32 n = t_nondet_u32();
    const t_u32 events = t_nondet_u32();
    const t_u64 wait = t_u64_from_u32(t_nondet_u32());
    /* Any entry: the one of it, or another. */
    const t_u32 any = t_nondet_u32() % (t_u32)T_OS_POLL_MAX;
    t_os_t s;
    t_os_pollfd_t set[T_OS_POLL_MAX];
    subject_t it;
    t_u32 ready = 9U;
    t_u32 count = 0U;
    t_u32 k;
    t_bool asks;
    t_os_status_t want;

    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    any_kernel();
    it = any_subject(&s);
    for (k = 0U; k < (t_u32)T_OS_POLL_MAX; ++k) {
        set[k].fd = (t_os_fd_t)T_OS_STDOUT;
        set[k].events = (t_u32)T_OS_POLL_OUT;
        set[k].revents = 99U;
        if ((k < n) && (found_as(g_kernel.found[k]) != 0U)) {
            count = count + 1U;
        }
    }
    set[it.at].fd = it.fd;
    set[it.at].events = events;
    want = promised(&it, n, events);
    asks = ((want == T_OS_ERR_ARG) || (want == T_OS_ERR_BADF) || (want == T_OS_UNSUPPORTED))
               ? T_FALSE
               : T_TRUE;
    t_assert((t_os_poll(&s, set, n, wait, &ready) == want) ? T_TRUE : T_FALSE);
    t_assert((ready == ((want == T_OS_OK) ? count : 0U)) ? T_TRUE : T_FALSE);
    if ((any >= n) || (n > (t_u32)T_OS_POLL_MAX)) {
        t_assert((set[any].revents == 99U) ? T_TRUE : T_FALSE);
    } else {
        t_assert((set[any].revents ==
                  ((want == T_OS_OK) ? found_as(g_kernel.found[any]) : 0U)) ? T_TRUE : T_FALSE);
    }
    t_assert((g_kernel.calls == ((asks == T_TRUE) ? 1U : 0U)) ? T_TRUE : T_FALSE);
    if (asks == T_TRUE) {
        t_assert((g_kernel.count == (t_usys)n) ? T_TRUE : T_FALSE);
        for (k = 0U; k < (t_u32)T_OS_POLL_MAX; ++k) {
            if (k < n) {
                const t_bool own = (k == it.at) ? T_TRUE : T_FALSE;

                t_assert((g_kernel.fds[k] == ((own == T_TRUE) ? it.bfd : 1U)) ? T_TRUE : T_FALSE);
                t_assert((g_kernel.asked[k] ==
                          ((own == T_TRUE) ? asked_as(events) : (t_u32)POLLOUT)) ? T_TRUE
                                                                                : T_FALSE);
            }
        }
    }
    if (t_os_open_count(&s) == 1U) {
        (void)t_os_close(&s, it.fd);
    }
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
}

/* The milliseconds that the kernel is asked for: rounded up, no limit (-1)
 * from 2^31 of them. A set of 0 entries may be NULL, and then it only waits. */
static void prove_timeouts(void)
{
    enum { EDGE_COUNT = 9 };
    static const struct edge_s {
        t_u32 hi;
        t_u32 lo;
        t_i32 ms;
    } edges[EDGE_COUNT] = {
        { 0U, 0U, 0 },
        { 0U, 1U, 1 },
        { 0U, 1000000U, 1 },
        { 0U, 1000001U, 2 },
        { 1U, 0U, 4295 },
        { (t_u32)0x0007A11FUL, (t_u32)0xFFF0BDC0UL, (t_i32)0x7FFFFFFFL },
        { (t_u32)0x0007A11FUL, (t_u32)0xFFF0BDC1UL, -1 },
        { (t_u32)0x0007A120UL, 0U, -1 },
        { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, -1 }
    };
    t_os_t s;
    t_u32 ready = 9U;
    t_u32 k;

    g_kernel.answer = 0L;
    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)EDGE_COUNT; ++k) {
        const t_u64 high = t_u64_shl(t_u64_from_u32(edges[k].hi), 32U);
        const t_u64 ns = t_u64_add(high, t_u64_from_u32(edges[k].lo));
        const t_os_status_t st = t_os_poll(&s, NULL, 0U, ns, &ready);

        t_assert((ready == 0U) ? T_TRUE : T_FALSE);
        if (t_os_backend() == T_OS_BACKEND_POSIX) {
            t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
            t_assert((g_kernel.timeout == (t_usys)(t_isys)edges[k].ms) ? T_TRUE : T_FALSE);
        } else {
            t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
        }
    }
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
}

/* No state, no set for an entry, and no place for the count. */
static void prove_arguments(void)
{
    const t_u64 none = t_u64_from_u32(0U);
    t_os_pollfd_t set[1];
    t_os_t s;
    t_u32 ready = 9U;

    set[0].fd = (t_os_fd_t)T_OS_STDOUT;
    set[0].events = (t_u32)T_OS_POLL_OUT;
    set[0].revents = 99U;
    g_kernel.calls = 0U;
    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_os_poll(NULL, set, 1U, none, &ready) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert(((ready == 0U) && (set[0].revents == 0U)) ? T_TRUE : T_FALSE);
    t_assert((t_os_poll(&s, NULL, 1U, none, &ready) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_poll(&s, set, 1U, none, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((g_kernel.calls == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_arguments();
    prove_timeouts();
    prove_poll();
    return 0;
}
