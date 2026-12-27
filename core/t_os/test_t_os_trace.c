/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <fcntl.h>
#include <sys/stat.h>
#include <unistd.h>
#include "t_os_sys.h"

/*
 * The OS-call trace of core/t_os (CP 7.13). A test program of its own
 * (CP 7.13b): the manifest runs it on every posix lane only (source_when
 * os_backend=posix) and expects exit status 3 (test_exit), so every gate
 * that runs tests calls each seam function t_os_sys.h, t_os_sys_exit last,
 * through each lane's selected libc wrappers or thunks. internal/osgen's
 * TestThunkTraceEqualsLibcTrace also builds it on the host with the
 * shipped selection and with forced thunks, runs both in a fresh directory
 * and compares the output byte for byte and the exit status.
 * One line per call: the call, its arguments and its result. A refused
 * call prints "refused", since the seam promises only "below 0" (a thunk
 * returns -errno, the C library -1), so the trace cannot tell one refusal
 * from another. Output goes through t_os_sys_write itself, so a broken
 * write cannot print the expected trace.
 */

/* Writes the n bytes of s to standard output. */
static void tr_out(const char *s, t_u32 n)
{
    (void)t_os_sys_write(1, (const t_u8 *)s, n);
}

/* The length of the NUL-terminated s. */
static t_u32 tr_len(const char *s)
{
    t_u32 n = 0U;

    while (s[n] != '\0') {
        ++n;
    }
    return n;
}

/* Prints s. */
static void tr_str(const char *s)
{
    tr_out(s, tr_len(s));
}

/* Prints v in decimal (v >= 0). */
static void tr_dec(t_isys v)
{
    static const char digits[] = "0123456789";
    char d[24];
    t_u32 i = (t_u32)sizeof(d);
    t_usys u = (t_usys)v;

    do {
        --i;
        d[i] = digits[u % 10UL];
        u /= 10UL;
    } while ((u != 0UL) && (i > 0U));
    tr_out(&d[i], (t_u32)sizeof(d) - i);
}

/* Eight lower-case hex digits of v at at[0 .. 7], most significant first. */
static void tr_hex8(char *at, t_u32 v)
{
    static const char digits[] = "0123456789abcdef";
    t_u32 i;

    for (i = 0U; i < 8U; ++i) {
        at[i] = digits[(v >> (28U - (4U * i))) & 15U];
    }
}

/* Expected results: refused (below 0), or any value of at least 0. */
static const t_isys TR_REFUSED = -1L;
static const t_isys TR_ANY = -2L;

/*
 * Prints "<call> -> <result>\n" (the result, or "refused" below 0) and
 * counts a mismatch in *fails unless r is want (want >= 0), any value of at
 * least 0 (TR_ANY) or below 0 (TR_REFUSED).
 */
static void tr_result(const char *call, t_isys r, t_isys want, t_u32 *fails)
{
    t_bool ok;

    tr_str(call);
    tr_str(" -> ");
    if (r < 0L) {
        tr_str("refused");
    } else {
        tr_dec(r);
    }
    tr_str("\n");
    if (want == TR_REFUSED) {
        ok = (r < 0L) ? T_TRUE : T_FALSE;
    } else if (want == TR_ANY) {
        ok = (r >= 0L) ? T_TRUE : T_FALSE;
    } else {
        ok = (r == want) ? T_TRUE : T_FALSE;
    }
    if (ok == T_FALSE) {
        *fails = *fails + 1U;
    }
}

/* Report only results, never the timestamp or elapsed time. */
static void tr_time(t_u32 *fails)
{
    t_isys clock[2];
    const t_isys zero[2] = {0L, 0L};
    volatile t_u32 word = 0U;

    tr_result("clock_gettime(monotonic)", t_os_sys_clock_gettime(1, clock), 0L, fails);
    tr_result("nanosleep(0)", t_os_sys_nanosleep(zero, NULL), 0L, fails);
    tr_result("futex(wake, 1)", t_os_sys_futex(&word, 1, 1U, NULL, NULL, 0U), 0L, fails);
}

/* The handler bodies, in slot order (t_os_sys_sigact records 0 .. 5). */
static void (*const tr_bodies[T_OS_SYS_SIG_FLAGS])(void) = {
    &t_os_sys_sig_int, &t_os_sys_sig_term, &t_os_sys_sig_hup,
    &t_os_sys_sig_usr1, &t_os_sys_sig_usr2, &t_os_sys_sig_alrm
};

/* The flag word of the signal trace. */
static volatile t_u32 tr_flag = 0U;

/*
 * Signals through the seam (CP 7.15): the generated records name the
 * bodies and the restorer; USR1's record is installed and read back, the
 * thread sends USR1 to itself and the body sets the registered flag (the
 * handler ran and returned through the restorer), the body also works as
 * a plain call, and the default action is restored. Refusals: signal 0 and
 * a wrong mask size. tgkill with signal 0 only checks the thread exists.
 * Then a pipe carries three bytes.
 */
static void tr_signals(t_isys pid, t_u32 *fails)
{
    static const t_u8 abc[3] = { 'a', 'b', 'c' };
    /* The kernel's copy of the old action, as bytes: a record's function
     * pointer fields are const, so the kernel never writes into one. */
    t_u8 old[sizeof(t_os_sys_sigact_t)];
    const t_u8 *usr1_rec = (const t_u8 *)&t_os_sys_sigact[3];
    t_i32 fds[2];
    t_u8 buf[4];
    t_u32 i;
    t_bool same = T_TRUE;
    const t_i32 usr1 = t_os_sys_signo[3];
    const t_i32 tid = (t_i32)t_os_sys_gettid();

    for (i = 0U; i < (t_u32)T_OS_SYS_SIG_FLAGS; ++i) {
        if ((t_os_sys_sigact[i].handler != tr_bodies[i]) ||
            (t_os_sys_sigact[i].restorer != &t_os_sys_sigreturn)) {
            same = T_FALSE;
        }
    }
    tr_result("sigact records name the bodies and the restorer", (same == T_TRUE) ? 1L : -1L,
              1L, fails);
    t_os_sys_sigslot[3] = &tr_flag;
    tr_result("rt_sigaction(USR1, body)", t_os_sys_rt_sigaction(usr1, &t_os_sys_sigact[3], NULL,
              (t_u32)T_OS_SYS_SIGSET_SIZE), 0L, fails);
    for (i = 0U; i < (t_u32)sizeof(old); ++i) {
        old[i] = 0U;
    }
    tr_result("rt_sigaction(USR1, NULL, old)", t_os_sys_rt_sigaction(usr1, NULL, old,
              (t_u32)T_OS_SYS_SIGSET_SIZE), 0L, fails);
    same = T_TRUE;
    for (i = 0U; i < (t_u32)sizeof(t_os_sys_sigact[3].handler); ++i) {
        if (old[i] != usr1_rec[i]) {
            same = T_FALSE;
        }
    }
    tr_result("old handler is the USR1 body", (same == T_TRUE) ? 1L : -1L, 1L, fails);
    tr_result("tgkill(pid, tid, USR1)", t_os_sys_tgkill((t_i32)pid, tid, usr1), 0L, fails);
    tr_result("USR1 flag after tgkill", (t_isys)tr_flag, 1L, fails);
    tr_flag = 0U;
    t_os_sys_sig_usr1();
    tr_result("USR1 flag after a plain call of the body", (t_isys)tr_flag, 1L, fails);
    tr_result("rt_sigaction(USR1, default)", t_os_sys_rt_sigaction(usr1,
              &t_os_sys_sigact[T_OS_SYS_SIGACT_DFL], NULL, (t_u32)T_OS_SYS_SIGSET_SIZE), 0L, fails);
    t_os_sys_sigslot[3] = NULL;
    tr_result("rt_sigaction(0, default)", t_os_sys_rt_sigaction(0,
              &t_os_sys_sigact[T_OS_SYS_SIGACT_DFL], NULL, (t_u32)T_OS_SYS_SIGSET_SIZE),
              TR_REFUSED, fails);
    tr_result("rt_sigaction(USR1, NULL, old, size 4)", t_os_sys_rt_sigaction(usr1, NULL, old, 4U),
              TR_REFUSED, fails);
    tr_result("tgkill(pid, tid, 0)", t_os_sys_tgkill((t_i32)pid, tid, 0), 0L, fails);
    fds[0] = -1;
    fds[1] = -1;
    for (i = 0U; i < 4U; ++i) {
        buf[i] = 0U;
    }
    tr_result("pipe2(fds, 0)", t_os_sys_pipe2(fds, 0), 0L, fails);
    tr_result("write(pipe, \"abc\", 3)", t_os_sys_write(fds[1], abc, 3U), 3L, fails);
    tr_result("read(pipe, buf, 4)", t_os_sys_read(fds[0], buf, 4U), 3L, fails);
    tr_result("pipe carried abc", ((buf[0] == abc[0]) && (buf[1] == abc[1]) && (buf[2] == abc[2]))
              ? 1L : -1L, 1L, fails);
    tr_result("close(pipe read end)", t_os_sys_close(fds[0]), 0L, fails);
    tr_result("close(pipe write end)", t_os_sys_close(fds[1]), 0L, fails);
}

/* A kernel sockaddr_in record: the family (AF_INET, 2) as the CPU's 16-bit
 * integer, the port in network order, the address, 8 zero bytes. */
typedef struct tr_sockaddr_s {
    t_u16 family;
    t_u8 port[2];
    t_u8 rest[12];
} tr_sockaddr_t;

/* A kernel pollfd record (the same layout on every Linux CPU). */
typedef struct tr_pollfd_s {
    t_i32 fd;
    t_i16 events;
    t_i16 revents;
} tr_pollfd_t;

/*
 * Sockets through the seam (CP 7.17), with results that are the same on
 * every run: a UDP socket bound to 127.0.0.1 with port 0 (the kernel picks
 * one; the trace never prints it), no pending error, switched to
 * nonblocking through fcntl, nothing to receive, poll times out at once,
 * a send with no destination, listen and accept on a datagram socket and
 * shutting down an unconnected socket are refused, and so are connect and
 * shutdown on a descriptor that is no socket. Then the socket is closed.
 */
static void tr_sockets(t_u32 *fails)
{
    static const t_u8 x[1] = { 'x' };
    tr_sockaddr_t k;
    tr_pollfd_t p;
    t_u8 buf[4];
    t_i32 val = -1;
    t_u32 len = (t_u32)sizeof(val);
    t_u32 i;
    t_isys s;
    t_isys fl;

    k.family = 2U;
    k.port[0] = 0U;
    k.port[1] = 0U;
    for (i = 0U; i < 12U; ++i) {
        k.rest[i] = 0U;
    }
    k.rest[0] = 127U;
    k.rest[3] = 1U;
    s = t_os_sys_socket(2, 2, 0);
    tr_result("socket(INET, DGRAM, 0)", s, TR_ANY, fails);
    tr_result("bind(s, 127.0.0.1:0, 16)", t_os_sys_bind((t_i32)s, &k, 16U), 0L, fails);
    tr_result("getsockopt(s, SOL_SOCKET, SO_ERROR)", t_os_sys_getsockopt((t_i32)s,
              t_os_sys_sockopt[T_OS_SYS_SOL_SOCKET], t_os_sys_sockopt[T_OS_SYS_SO_ERROR], &val,
              &len), 0L, fails);
    tr_result("SO_ERROR value", (t_isys)val, 0L, fails);
    fl = t_os_sys_fcntl((t_i32)s, (t_i32)F_GETFL, 0U);
    tr_result("fcntl(s, F_GETFL)", fl, TR_ANY, fails);
    tr_result("fcntl(s, F_SETFL, flags|O_NONBLOCK)", t_os_sys_fcntl((t_i32)s, (t_i32)F_SETFL,
              (t_u32)fl | (t_u32)O_NONBLOCK), 0L, fails);
    tr_result("recvfrom(s, buf, 4) with nothing sent", t_os_sys_recvfrom((t_i32)s, buf, 4U, 0,
              NULL, NULL), TR_REFUSED, fails);
    p.fd = (t_i32)s;
    p.events = 1;
    p.revents = 0;
    tr_result("poll(s IN, 1, 0)", t_os_sys_poll(&p, 1U, 0), 0L, fails);
    tr_result("sendto(s, \"x\", 1) with no destination", t_os_sys_sendto((t_i32)s, x, 1U,
              0x4000, NULL, 0U), TR_REFUSED, fails);
    tr_result("listen(s, 1) on a datagram socket", t_os_sys_listen((t_i32)s, 1), TR_REFUSED,
              fails);
    tr_result("accept4(s) on a datagram socket", t_os_sys_accept4((t_i32)s, NULL, NULL, 0),
              TR_REFUSED, fails);
    tr_result("shutdown(s, RDWR) unconnected", t_os_sys_shutdown((t_i32)s, 2), TR_REFUSED, fails);
    tr_result("connect(-1, 127.0.0.1:0, 16)", t_os_sys_connect(-1, &k, 16U), TR_REFUSED, fails);
    tr_result("shutdown(-1, RDWR)", t_os_sys_shutdown(-1, 2), TR_REFUSED, fails);
    tr_result("close(s)", t_os_sys_close((t_i32)s), 0L, fails);
}

int main(void)
{
    /* Files in the current directory, named after the pid so that two
     * runs sharing a directory cannot collide; the trace prints fixed
     * labels, so its output does not depend on the pid. */
    char path[] = "t_os_trace_00000000.tmp";
    char missing[] = "t_os_trace_00000000.missing";
    static const t_u8 data[6] = { 't', 'r', 'a', 'c', 'e', '\n' };
    t_u8 buf[16];
    t_isys fd;
    t_isys r;
    t_u32 i;
    t_u32 fails = 0U;
    t_bool same = T_TRUE;

    r = t_os_sys_getpid();
    tr_result("getpid() > 0", (r > 0L) ? 1L : -1L, 1L, &fails);
    tr_hex8(&path[11], (t_u32)r);
    tr_hex8(&missing[11], (t_u32)r);
    fd = t_os_sys_open(path, (t_i32)(O_RDWR | O_CREAT | O_TRUNC), (t_u32)(S_IRUSR | S_IWUSR));
    tr_result("open(t_os_trace.tmp, RDWR|CREAT|TRUNC, 0600)", fd, TR_ANY, &fails);
    tr_result("write(fd, \"trace\\n\", 6)", t_os_sys_write((t_i32)fd, data, 6U), 6L, &fails);
    tr_result("lseek(fd, 0, SET)", t_os_sys_lseek((t_i32)fd, 0, (t_i32)SEEK_SET), 0L, &fails);
    r = t_os_sys_read((t_i32)fd, buf, (t_u32)sizeof(buf));
    tr_result("read(fd, buf, 16)", r, 6L, &fails);
    for (i = 0U; i < 6U; ++i) {
        if ((r != 6L) || (buf[i] != data[i])) {
            same = T_FALSE;
        }
    }
    tr_result("read data equals written data", (same == T_TRUE) ? 1L : -1L, 1L, &fails);
    tr_result("lseek(fd, -2, END)", t_os_sys_lseek((t_i32)fd, -2, (t_i32)SEEK_END), 4L, &fails);
    tr_result("lseek(fd, 1, CUR)", t_os_sys_lseek((t_i32)fd, 1, (t_i32)SEEK_CUR), 5L, &fails);
    tr_result("lseek(fd, -1, SET)", t_os_sys_lseek((t_i32)fd, -1, (t_i32)SEEK_SET),
              TR_REFUSED, &fails);
    tr_result("close(fd)", t_os_sys_close((t_i32)fd), 0L, &fails);
    tr_result("close(fd) again", t_os_sys_close((t_i32)fd), TR_REFUSED, &fails);
    tr_result("write(fd, \"trace\\n\", 6) after close", t_os_sys_write((t_i32)fd, data, 6U),
              TR_REFUSED, &fails);
    tr_result("read(fd, buf, 16) after close", t_os_sys_read((t_i32)fd, buf, (t_u32)sizeof(buf)),
              TR_REFUSED, &fails);
    tr_result("open(t_os_trace.missing, RDONLY, 0)", t_os_sys_open(missing, (t_i32)O_RDONLY, 0U),
              TR_REFUSED, &fails);
    tr_result("unlink(t_os_trace.tmp)", t_os_sys_unlink(path), 0L, &fails);
    tr_result("unlink(t_os_trace.tmp) again", t_os_sys_unlink(path), TR_REFUSED, &fails);
    tr_time(&fails);
    tr_signals(t_os_sys_getpid(), &fails);
    tr_sockets(&fails);
    {
        t_usys mask[32] = { 0 };
        t_isys rc = t_os_sys_sched_getaffinity(0, 128U, mask);

        if (rc <= 0L) {
            ++fails;
        } else {
            rc = t_os_sys_sched_setaffinity(0, 128U, mask);
            if (rc != 0L) {
                ++fails;
            }
        }
    }
    /* The mismatch count is the line L4-diff-exec compares across lanes.
     * Any mismatch returns 1, not the expected 3 (T-TEST-EXIT); otherwise
     * the program ends through the exit wrapper under test. */
    tr_str("T_DIFF:os_trace_mismatches=");
    tr_dec((t_isys)fails);
    tr_str("\n");
    if (fails != 0U) {
        tr_str("exit(1)\n");
        return 1;
    }
    tr_str("exit(3)\n");
    t_os_sys_exit(3);
    return 0;
}
