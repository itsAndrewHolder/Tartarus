/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os.h"
#include "t_os_sys.h"

/*
 * Signals among threads (CP 9.13j, CP 9.16). A test program of its own, run on
 * every posix lane only (source_when os_backend=posix): it names a thread to the
 * kernel, for which t_os has no call. Two things: t_os_raise sends to the thread
 * that calls it, so the flag is set when the call returns while three threads
 * raise at once; and a signal that arrives while t_os_poll waits ends the wait
 * with INTR.
 */

/* How often each thread raises its signal. */
static const t_u32 sig_rounds = 200U;

/* Failed checks. */
static t_u32 sig_fails = 0U;

/* The flags of USR1, USR2 and ALRM, and for each how often it was not set yet
 * when t_os_raise returned. */
static volatile t_u32 sig_flag[3] = { 0U, 0U, 0U };
static t_u32 sig_missed[3] = { 0U, 0U, 0U };

/* The end of the interrupted wait, for the thread that sends. */
static t_mutex_t sig_lock;
static t_u32 sig_done = 0U;

/* Counts a failed check unless ok holds. */
static void sig_is(t_bool ok)
{
    if (ok != T_TRUE) {
        ++sig_fails;
    }
}

/* Raises sig again and again; at counts how often its flag was not set. */
static void sig_raise(t_os_signal_t sig, t_u32 at)
{
    t_u32 k;
    t_u32 missed = 0U;
    t_bool was = T_FALSE;

    t_assert((at < 3U) ? T_TRUE : T_FALSE);
    for (k = 0U; k < sig_rounds; ++k) {
        const t_os_status_t st = t_os_raise(sig);

        if ((t_os_flag_take(&sig_flag[at], &was) != T_OS_OK) || (st != T_OS_OK)
            || (was != T_TRUE)) {
            ++missed;
        }
    }
    sig_missed[at] = missed;
}

static void *sig_usr1_thread(void *arg)
{
    sig_raise(T_OS_SIG_USR1, 0U);
    return arg;
}

static void *sig_usr2_thread(void *arg)
{
    sig_raise(T_OS_SIG_USR2, 1U);
    return arg;
}

/* Two threads and the first one raise a signal of their own at once. */
static void sig_threads(void)
{
    static const t_os_signal_t sigs[3] = { T_OS_SIG_USR1, T_OS_SIG_USR2, T_OS_SIG_ALRM };
    const t_os_entry_t usr1 = { &sig_usr1_thread };
    const t_os_entry_t usr2 = { &sig_usr2_thread };
    t_os_thread_t one = { 0 };
    t_os_thread_t two = { 0 };
    t_os_status_t first;
    t_os_status_t second;
    t_u32 i;

    for (i = 0U; i < 3U; ++i) {
        sig_is((t_os_signal_watch(sigs[i], &sig_flag[i]) == T_OS_OK) ? T_TRUE : T_FALSE);
    }
    first = t_os_thread_create(1048576UL, usr1, NULL, &one);
    second = t_os_thread_create(1048576UL, usr2, NULL, &two);
    sig_is(((first == T_OS_OK) && (second == T_OS_OK)) ? T_TRUE : T_FALSE);
    sig_raise(T_OS_SIG_ALRM, 2U);
    if (first == T_OS_OK) {
        sig_is((t_os_thread_join(&one) == T_OS_OK) ? T_TRUE : T_FALSE);
    }
    if (second == T_OS_OK) {
        sig_is((t_os_thread_join(&two) == T_OS_OK) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < 3U; ++i) {
        sig_is((t_os_signal_unwatch(sigs[i]) == T_OS_OK) ? T_TRUE : T_FALSE);
        t_emit_u32("os_raise_late", sig_missed[i]);
        sig_fails += sig_missed[i];
    }
}

/* USR2 to the first thread, whose id is the process id, every 10 ms until its
 * wait has ended. */
static void *sig_sender(void *arg)
{
    const t_i32 first = (t_i32)t_os_sys_getpid();
    t_u32 k;
    t_u32 done = 0U;

    for (k = 0U; (k < 500U) && (done == 0U); ++k) {
        (void)t_os_sleep(t_u64_from_u32((t_u32)10000000UL));
        (void)t_os_sys_tgkill(first, first, t_os_sys_signo[4]);
        t_mutex_lock(&sig_lock);
        done = sig_done;
        t_mutex_unlock(&sig_lock);
    }
    return arg;
}

/* A signal that arrives during the wait ends it with INTR, and *ready and
 * revents are 0 (CP 9.13j). The pipe is empty, so nothing else ends it. */
static void sig_poll(t_os_t *os)
{
    const t_os_entry_t sender = { &sig_sender };
    t_os_thread_t th = { 0 };
    t_os_pollfd_t p;
    t_os_fd_t rd = 0U;
    t_os_fd_t wr = 0U;
    t_u32 ready = 9U;

    if (t_os_pipe(os, &rd, &wr) != T_OS_OK) {
        ++sig_fails;
        return;
    }
    sig_is((t_os_signal_watch(T_OS_SIG_USR2, &sig_flag[1]) == T_OS_OK) ? T_TRUE : T_FALSE);
    if (t_os_thread_create(1048576UL, sender, NULL, &th) == T_OS_OK) {
        t_os_status_t st;

        p.fd = rd;
        p.events = (t_u32)T_OS_POLL_IN;
        p.revents = 9U;
        st = t_os_poll(os, &p, 1U, t_u64_mul_32x32(5U, 1000000000U), &ready);
        sig_is(((st == T_OS_INTR) && (ready == 0U) && (p.revents == 0U)) ? T_TRUE : T_FALSE);
        t_mutex_lock(&sig_lock);
        sig_done = 1U;
        t_mutex_unlock(&sig_lock);
        sig_is((t_os_thread_join(&th) == T_OS_OK) ? T_TRUE : T_FALSE);
    } else {
        ++sig_fails;
    }
    sig_is((t_os_signal_unwatch(T_OS_SIG_USR2) == T_OS_OK) ? T_TRUE : T_FALSE);
    sig_is((t_os_close(os, rd) == T_OS_OK) ? T_TRUE : T_FALSE);
    sig_is((t_os_close(os, wr) == T_OS_OK) ? T_TRUE : T_FALSE);
}

int main(void)
{
    static t_os_t os;

    if ((t_mutex_init(&sig_lock) != 0) || (t_os_init(&os) != T_OS_OK)) {
        return 1;
    }
    sig_threads();
    sig_poll(&os);
    sig_is((t_os_fini(&os) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_mutex_destroy(&sig_lock);
    t_emit_u32("os_signal_threads", sig_fails);
    return (sig_fails == 0U) ? 0 : 1;
}
