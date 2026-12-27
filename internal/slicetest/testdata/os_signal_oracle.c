/* Hosted oracle only. The slice itself builds under strict C89; this fixture
 * is built -std=gnu99 with the POSIX feature macros on.
 *
 * CP 7.15 (t_os signal flags): link the generated x86_64 (or i386) thunks, handler
 * bodies and the restorer (arch/linux/t_os_sys_rt_sigaction|kill|pipe2|
 * getpid|write|sig_int|sig_term|sig_hup|sig_usr1|sig_usr2|sig_alrm|
 * sigreturn.x86_64.S) and check them against libc:
 *   (a) t_os_sys_signo is libc's SIGINT .. SIGPIPE in t_os_signal_t order;
 *   (b) the prebuilt records install and read back both ways (handler body,
 *       SA_RESTORER, SIG_IGN as address 1, SIG_DFL as address 0);
 *   (c) a body sets the flag word registered in t_os_sys_sigslot, and two
 *       arrivals coalesce into that one word; with no slot nothing is set;
 *   (d) kill: 0 for a signal 0 probe, -ESRCH for a reaped pid;
 *   (e) the refusals: size 4, SIGKILL;
 *   (f) pipe2 and write to a closed pipe with SIGPIPE ignored, which must
 *       fail with EPIPE and leave the process alive.
 * One line per check, then "T_DIFF:os_signal_mismatches=<n>"; exit 0 only
 * when n is 0. */
#define _GNU_SOURCE
#include <errno.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>
#include "t_os_sys.h"

#ifndef SA_RESTORER
#define SA_RESTORER 0x04000000
#endif

/* The flags of every flag record: SA_SIGINFO (0x4) so the kernel builds the
 * frame rt_sigreturn unwinds, and SA_RESTORER (0x04000000) so it returns
 * through the record's restorer. */
enum { OS_SIGNAL_REC_FLAGS = 0x4000004 };

static int os_checks;
static int os_mismatches;

/* The kernel's copy of an old action. A seam record's function pointer
 * fields are const, so the kernel writes into this mirror of its layout
 * (handler, flags, restorer, 8-byte mask) instead. */
struct os_kact {
    void (*handler)(void);
    long flags;
    void (*restorer)(void);
    t_u32 mask[2];
};

/* The flag word a body sets. */
static volatile t_u32 os_flag;

/* One handler pointer, two types: read as a word and converted without a
 * function-pointer cast, so -pedantic-errors stays quiet. */
union os_sigfn_u {
    void (*plain)(void);
    void (*siginfo)(int);
    uintptr_t word;
};

static uintptr_t os_word_of_plain(void (*fn)(void))
{
    union os_sigfn_u u;

    memset(&u, 0, sizeof u);
    memcpy(&u.plain, &fn, sizeof fn);
    return u.word;
}

static uintptr_t os_word_of_siginfo(void (*fn)(int))
{
    union os_sigfn_u u;

    memset(&u, 0, sizeof u);
    memcpy(&u.siginfo, &fn, sizeof fn);
    return u.word;
}

/* The body as libc's sigaction wants it, again without a cast. */
static void (*os_sighandler_for(void (*body)(void)))(int)
{
    union os_sigfn_u u;
    void (*si)(int) = NULL;

    memset(&u, 0, sizeof u);
    memcpy(&u.plain, &body, sizeof body);
    memcpy(&si, &u.siginfo, sizeof si);
    return si;
}

static void os_check(const char *what, int ok)
{
    os_checks++;
    if (!ok) {
        os_mismatches++;
    }
    printf("%s %s\n", ok ? "ok" : "MISMATCH", what);
}

static void os_check_long(const char *what, long got, long want)
{
    os_checks++;
    if (got != want) {
        os_mismatches++;
    }
    printf("%s %s: got %ld want %ld\n", (got == want) ? "ok" : "MISMATCH", what,
           got, want);
}

static void os_check_word(const char *what, uintptr_t got, uintptr_t want)
{
    os_checks++;
    if (got != want) {
        os_mismatches++;
    }
    printf("%s %s: got 0x%lx want 0x%lx\n", (got == want) ? "ok" : "MISMATCH",
           what, (unsigned long)got, (unsigned long)want);
}

/* (a) The kernel numbers the tables carry are libc's, in t_os_signal_t order. */
static void compare_signo(void)
{
    static const int libc_signo[T_OS_SYS_SIG_COUNT] = {
        SIGINT, SIGTERM, SIGHUP, SIGUSR1, SIGUSR2, SIGALRM, SIGPIPE};
    static const char *const names[T_OS_SYS_SIG_COUNT] = {
        "INT", "TERM", "HUP", "USR1", "USR2", "ALRM", "PIPE"};
    int i;

    for (i = 0; i < T_OS_SYS_SIG_COUNT; i++) {
        long got = (long)t_os_sys_signo[i];
        long want = (long)libc_signo[i];

        os_checks++;
        if (got != want) {
            os_mismatches++;
        }
        printf("%s signo[%d] SIG%s: thunk %ld libc %ld\n",
               (got == want) ? "ok" : "MISMATCH", i, names[i], got, want);
    }
}

/* (b) Record 3 (the SIGUSR1 body) installs through the thunk and reads back
 * through libc; SIG_IGN and SIG_DFL read back both ways. */
static void compare_records(void)
{
    struct sigaction sa;
    struct os_kact old;

    os_check("the mirror has the record's size", sizeof old == sizeof t_os_sys_sigact[0]);
    os_check_long("record 3 flags are SA_SIGINFO|SA_RESTORER",
                  (long)t_os_sys_sigact[3].flags, (long)OS_SIGNAL_REC_FLAGS);
    os_check_word("record 3 restorer is t_os_sys_sigreturn",
                  os_word_of_plain(t_os_sys_sigact[3].restorer),
                  os_word_of_plain(t_os_sys_sigreturn));

    os_check_long("rt_sigaction installs record 3 on SIGUSR1",
                  t_os_sys_rt_sigaction(t_os_sys_signo[3],
                                        &t_os_sys_sigact[3], NULL,
                                        (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
    memset(&sa, 0, sizeof sa);
    os_check_long("libc sigaction reads SIGUSR1 back",
                  (long)sigaction(SIGUSR1, NULL, &sa), 0L);
    os_check_word("record 3 handler is t_os_sys_sig_usr1",
                  os_word_of_siginfo(sa.sa_handler),
                  os_word_of_plain(t_os_sys_sig_usr1));
    os_check("the record installed SA_RESTORER",
             (sa.sa_flags & SA_RESTORER) != 0);

    /* libc installs SIG_IGN on SIGUSR2; the thunk reads back address 1. */
    memset(&sa, 0, sizeof sa);
    sa.sa_handler = SIG_IGN;
    sa.sa_flags = 0;
    sigemptyset(&sa.sa_mask);
    os_check_long("libc sigaction installs SIG_IGN on SIGUSR2",
                  (long)sigaction(SIGUSR2, &sa, NULL), 0L);
    memset(&old, 0, sizeof old);
    os_check_long("rt_sigaction reads SIGUSR2 back",
                  t_os_sys_rt_sigaction(t_os_sys_signo[4], NULL, &old,
                                        (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
    os_check_word("SIGUSR2 reads back as SIG_IGN (address 1)",
                  os_word_of_plain(old.handler), (uintptr_t)1U);

    /* The default action record reads back as SIG_DFL both ways. */
    memset(&old, 0, sizeof old);
    os_check_long("rt_sigaction installs record 6 (DFL) on SIGUSR2",
                  t_os_sys_rt_sigaction(t_os_sys_signo[4],
                                        &t_os_sys_sigact[T_OS_SYS_SIGACT_DFL],
                                        NULL, (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
    memset(&sa, 0, sizeof sa);
    os_check_long("libc sigaction reads SIGUSR2 back",
                  (long)sigaction(SIGUSR2, NULL, &sa), 0L);
    os_check_word("SIGUSR2 reads back as SIG_DFL",
                  os_word_of_siginfo(sa.sa_handler), (uintptr_t)0U);
    os_check_long("rt_sigaction reads SIGUSR2 back again",
                  t_os_sys_rt_sigaction(t_os_sys_signo[4], NULL, &old,
                                        (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
    os_check_word("the DFL record reads back as address 0",
                  os_word_of_plain(old.handler), (uintptr_t)0U);
}

/* (c) The slot a body stores into: tgkill sets the flag, two arrivals coalesce,
 * and with no slot the body touches nothing. */
static void compare_raise_and_flag(void)
{
    struct sigaction sa;
    long pid = t_os_sys_getpid();

    os_check_long("t_os_sys_getpid agrees with libc getpid", pid,
                  (long)getpid());

    os_flag = 0U;
    t_os_sys_sigslot[3] = &os_flag;
    os_check_long("rt_sigaction installs record 3 for the raise",
                  t_os_sys_rt_sigaction(t_os_sys_signo[3],
                                        &t_os_sys_sigact[3], NULL,
                                        (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
    os_check_long("t_os_sys_tgkill(getpid(), gettid(), SIGUSR1)",
                  t_os_sys_tgkill((t_i32)pid, (t_i32)t_os_sys_gettid(), t_os_sys_signo[3]), 0L);
    os_check_long("the body set the flag word", (long)os_flag, 1L);

    /* Coalescence: the second arrival stores 1 into the same word. */
    os_check_long("a second t_os_sys_tgkill(getpid(), gettid(), SIGUSR1)",
                  t_os_sys_tgkill((t_i32)pid, (t_i32)t_os_sys_gettid(), t_os_sys_signo[3]), 0L);
    os_check_long("two arrivals coalesce into the one flag", (long)os_flag, 1L);

    /* The same body installed by libc, raised by libc's kill. */
    os_flag = 0U;
    memset(&sa, 0, sizeof sa);
    sa.sa_handler = os_sighandler_for(t_os_sys_sig_usr1);
    sa.sa_flags = 0;
    sigemptyset(&sa.sa_mask);
    os_check_long("libc sigaction installs the same body",
                  (long)sigaction(SIGUSR1, &sa, NULL), 0L);
    os_check_long("libc kill(SIGUSR1)", (long)kill(getpid(), SIGUSR1), 0L);
    os_check_long("the libc-installed body set the same flag", (long)os_flag,
                  1L);

    /* Unwatched: the slot is empty, so the body has nothing to set. */
    t_os_sys_sigslot[3] = NULL;
    os_flag = 0U;
    t_os_sys_sig_usr1();
    os_check_long("the body touches nothing with an empty slot", (long)os_flag,
                  0L);
    os_check_long("rt_sigaction restores record 6 (DFL) on SIGUSR1",
                  t_os_sys_rt_sigaction(t_os_sys_signo[3],
                                        &t_os_sys_sigact[T_OS_SYS_SIGACT_DFL],
                                        NULL, (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
}

/* (d) tgkill: the signal 0 probe agrees, and a reaped pid is ESRCH. */
static void compare_kill_errors(void)
{
    pid_t child;
    int status = 0;

    os_check_long("the first thread's id is the process id",
                  t_os_sys_gettid(), (long)getpid());
    os_check_long("t_os_sys_tgkill(getpid(), gettid(), 0)",
                  t_os_sys_tgkill((t_i32)t_os_sys_getpid(), (t_i32)t_os_sys_gettid(), 0), 0L);
    os_check_long("t_os_sys_tgkill(getpid(), 0, 0)",
                  t_os_sys_tgkill((t_i32)t_os_sys_getpid(), 0, 0), -(long)EINVAL);
    os_check_long("libc kill(getpid(), 0)", (long)kill(getpid(), 0), 0L);

    child = fork();
    if (child == 0) {
        _exit(0);
    }
    os_check("fork gives a pid to reap", child > 0);
    if (child < 0) {
        return;
    }
    os_check_long("waitpid reaps the child", (long)waitpid(child, &status, 0),
                  (long)child);
    os_check_long("t_os_sys_tgkill(reaped pid, reaped pid, 0)",
                  t_os_sys_tgkill((t_i32)child, (t_i32)child, 0), -(long)ESRCH);
    errno = 0;
    os_check_long("libc kill(reaped pid, 0)", (long)kill(child, 0), -1L);
    os_check_long("errno after libc kill(reaped pid, 0)", (long)errno,
                  (long)ESRCH);
}

/* (e) The refusals: a 4-byte mask size and SIGKILL. */
static void compare_refusals(void)
{
    struct sigaction sa;

    os_check_long("rt_sigaction refuses size 4",
                  t_os_sys_rt_sigaction(t_os_sys_signo[0],
                                        &t_os_sys_sigact[0], NULL, 4U),
                  -(long)EINVAL);

    memset(&sa, 0, sizeof sa);
    sa.sa_handler = os_sighandler_for(t_os_sys_sig_int);
    sa.sa_flags = 0;
    sigemptyset(&sa.sa_mask);
    errno = 0;
    os_check_long("libc sigaction refuses SIGKILL", (long)sigaction(SIGKILL, &sa, NULL),
                  -1L);
    os_check_long("errno after libc sigaction on SIGKILL", (long)errno,
                  (long)EINVAL);
    os_check_long("rt_sigaction refuses SIGKILL",
                  t_os_sys_rt_sigaction(SIGKILL, &t_os_sys_sigact[0], NULL,
                                        (t_u32)T_OS_SYS_SIGSET_SIZE),
                  -(long)EINVAL);
}

/* (f) pipe2 and the ignored-SIGPIPE write. */
static void compare_pipe(void)
{
    t_i32 fds[2];
    struct os_kact old;
    char byte = 'x';
    long wr;

    fds[0] = -1;
    fds[1] = -1;
    os_check_long("t_os_sys_pipe2(fds, 0)", t_os_sys_pipe2(fds, 0), 0L);
    os_check("pipe2 gives two descriptors", (fds[0] >= 0) && (fds[1] >= 0));
    os_check_long("libc writes to the thunk pipe",
                  (long)write(fds[1], &byte, (size_t)1), 1L);
    os_check_long("libc reads from the thunk pipe",
                  (long)read(fds[0], &byte, (size_t)1), 1L);
    os_check_long("the read end closes", (long)close(fds[0]), 0L);
    os_check_long("the write end closes", (long)close(fds[1]), 0L);

    fds[0] = -1;
    fds[1] = -1;
    os_check_long("libc pipe2 still works", (long)pipe2(fds, 0), 0L);
    os_check_long("libc pipe2 read end closes", (long)close(fds[0]), 0L);
    os_check_long("libc pipe2 write end closes", (long)close(fds[1]), 0L);
    os_check_long("libc pipe still works", (long)pipe(fds), 0L);
    os_check_long("libc pipe read end closes", (long)close(fds[0]), 0L);
    os_check_long("libc pipe write end closes", (long)close(fds[1]), 0L);

    /* SIGPIPE through the IGN record: the write fails with EPIPE and the
     * process lives (reaching the next line proves it). */
    os_check_long("rt_sigaction installs record 7 (IGN) on SIGPIPE",
                  t_os_sys_rt_sigaction(t_os_sys_signo[T_OS_SYS_SIG_COUNT - 1],
                                        &t_os_sys_sigact[T_OS_SYS_SIGACT_IGN],
                                        NULL, (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
    fds[0] = -1;
    fds[1] = -1;
    os_check_long("pipe2 for the EPIPE check", t_os_sys_pipe2(fds, 0), 0L);
    os_check_long("the EPIPE pipe's read end closes", (long)close(fds[0]), 0L);
    errno = 0;
    os_check_long("libc write to the closed pipe",
                  (long)write(fds[1], &byte, (size_t)1), -1L);
    os_check_long("errno after libc write is EPIPE", (long)errno, (long)EPIPE);
    wr = t_os_sys_write(fds[1], (const t_u8 *)&byte, 1U);
    os_check_long("the thunk write to the closed pipe", wr, -(long)EPIPE);
    os_check_long("the EPIPE pipe's write end closes", (long)close(fds[1]), 0L);

    memset(&old, 0, sizeof old);
    os_check_long("rt_sigaction reads SIGPIPE back",
                  t_os_sys_rt_sigaction(t_os_sys_signo[T_OS_SYS_SIG_COUNT - 1],
                                        NULL, &old,
                                        (t_u32)T_OS_SYS_SIGSET_SIZE),
                  0L);
    os_check_word("SIGPIPE is still ignored after the EPIPE write",
                  os_word_of_plain(old.handler), (uintptr_t)1U);
}

int main(void)
{
    compare_signo();
    compare_records();
    compare_raise_and_flag();
    compare_kill_errors();
    compare_refusals();
    compare_pipe();
    printf("signal flags agree with the hosted oracle: %d checks\n",
           os_checks);
    printf("T_DIFF:os_signal_mismatches=%d\n", os_mismatches);
    return (os_mismatches == 0) ? 0 : 1;
}
