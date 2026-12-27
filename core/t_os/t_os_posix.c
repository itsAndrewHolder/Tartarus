/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <pthread.h>
#include <fcntl.h>
#include <errno.h>
#include <limits.h>
#include <poll.h>
#include <sys/stat.h>
#include <unistd.h>
#include "t_os_backend.h"
#include "t_os_sys.h"

/*
 * The POSIX backend of core/t_os (CP 7.12; os_backend=posix). Every OS call
 * goes through the seam t_os_sys.h (CP 7.13): per function, a lane links
 * the generated libc wrapper where its arch/<lane>/os_decls.json says the
 * headers declare the function under strict C89 with no feature-test macro
 * (doctor probe doc-os-decls), or the generated isolated .S thunk where
 * they do not. Nothing is declared by hand. A seam result below 0 means
 * the OS refused (a thunk returns -errno, the C library -1); this file maps
 * both to ERR_IO. The headers still supply the O_*, S_I*, SEEK_*, F_* and
 * POLL* values and struct pollfd; the socket calls (CP 7.17) are
 * thunk-only, so their -errno is read here, and no socket header is
 * included: the socket constants below are Linux's on every CPU here, and
 * the two that differ (SOL_SOCKET, SO_ERROR) come from t_os_sys_sockopt.
 * Descriptors are kept as t_u32 by t_os.c: every one came from open, so it
 * is >= 0 and converts back to the same t_i32.
 */

/* The program end: _exit through the seam (no atexit handlers, no flush). */
void (*const t_os_be_exit)(t_i32 code) = &t_os_sys_exit;

t_os_backend_t t_os_be_kind(void)
{
    return T_OS_BACKEND_POSIX;
}

/* A descriptor result: r >= 0 is the descriptor, anything else ERR_IO. */
static t_os_be_res_t os_posix_fd(t_isys r)
{
    t_os_be_res_t res;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    if ((r >= 0L) && (r <= 0x7FFFFFFFL)) {
        res.st = T_OS_OK;
        res.val = (t_u32)r;
    }
    return res;
}

/* A count result: 0 <= r <= want is the count, anything else ERR_IO. */
static t_os_be_res_t os_posix_count(t_isys r, t_u32 want)
{
    t_os_be_res_t res;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    if ((r >= 0L) && ((t_usys)r <= (t_usys)want)) {
        res.st = T_OS_OK;
        res.val = (t_u32)r;
    }
    t_assert((res.val <= want) ? T_TRUE : T_FALSE);
    return res;
}

/* At most n, and at most 2^30: below SSIZE_MAX on every 32-bit lane. */
static t_u32 os_posix_chunk(t_u32 n)
{
    static const t_u32 chunk = (t_u32)0x40000000UL;

    return (n > chunk) ? chunk : n;
}

/* The open(2) flags of a t_os flag set (already checked by t_os.c). */
static t_i32 os_posix_oflags(t_u32 flags)
{
    t_i32 of = O_RDONLY;

    t_assert(((flags & ((t_u32)T_OS_FLAG_READ | (t_u32)T_OS_FLAG_WRITE)) != 0U) ? T_TRUE : T_FALSE);
    if (((flags & (t_u32)T_OS_FLAG_READ) != 0U) && ((flags & (t_u32)T_OS_FLAG_WRITE) != 0U)) {
        of = O_RDWR;
    } else if ((flags & (t_u32)T_OS_FLAG_WRITE) != 0U) {
        of = O_WRONLY;
    } else {
        of = O_RDONLY;
    }
    if ((flags & (t_u32)T_OS_CREATE) != 0U) {
        of |= O_CREAT;
    }
    if ((flags & (t_u32)T_OS_TRUNC) != 0U) {
        of |= O_TRUNC;
    }
    if ((flags & (t_u32)T_OS_EXCL) != 0U) {
        of |= O_EXCL;
    }
    if ((flags & (t_u32)T_OS_APPEND) != 0U) {
        of |= O_APPEND;
    }
    return of;
}

t_os_be_res_t t_os_be_open(t_bytes_t path, t_u32 flags)
{
    t_os_be_res_t res;

    res.st = T_OS_ERR_ARG;
    res.val = 0U;
    /* A real check, not only an assert: this is a declared entry point. */
    if ((path.ptr != NULL) && (path.len >= 1U) && (path.len <= (t_u32)T_OS_PATH_MAX)) {
        t_u8 z[T_OS_PATH_MAX + 1];
        t_u32 k;
        for (k = 0U; k < path.len; ++k) {
            z[k] = path.ptr[k];
        }
        z[k] = 0U;
        /* SAFETY: char view of the NUL-terminated local copy z (character type exception). */
        res = os_posix_fd(t_os_sys_open((const char *)z, (t_i32)os_posix_oflags(flags),
                                        (t_u32)(S_IRUSR | S_IWUSR)));
    }
    t_assert(((res.st != T_OS_OK) || (path.len <= (t_u32)T_OS_PATH_MAX)) ? T_TRUE : T_FALSE);
    return res;
}

t_os_status_t t_os_be_unlink(t_bytes_t path)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if ((path.ptr != NULL) && (path.len > 0U) && (path.len <= (t_u32)T_OS_PATH_MAX)) {
        t_u8 z[T_OS_PATH_MAX + 1];
        t_u32 k;

        for (k = 0U; k < path.len; ++k) {
            z[k] = path.ptr[k];
        }
        t_assert((k <= (t_u32)T_OS_PATH_MAX) ? T_TRUE : T_FALSE);
        z[k] = 0U;
        /* SAFETY: character view of the local NUL-terminated path. */
        st = (t_os_sys_unlink((const char *)z) == 0L) ? T_OS_OK : T_OS_ERR_IO;
    }
    return st;
}

/* Linux O_TMPFILE | O_CLOEXEC is hidden under strict C89. The supported
 * Linux ABIs have two layouts, distinguished by the public O_EXCL bit.
 * O_EXCL also prevents linking the inode into the filesystem later. */
t_os_be_res_t t_os_be_temp(t_u32 seq)
{
    const t_u32 anon = (O_EXCL == 0x800) ? (t_u32)0x2410000UL : (t_u32)0x490000UL;
    t_u32 flags = anon | (t_u32)(O_RDWR | O_EXCL);

    (void)seq;
    return os_posix_fd(t_os_sys_open("/tmp", (t_i32)flags, (t_u32)(S_IRUSR | S_IWUSR)));
}

t_os_be_res_t t_os_be_read(t_u32 bfd, t_bytes_mut_t buf)
{
    t_u32 want = os_posix_chunk(buf.len);

    return os_posix_count(t_os_sys_read((t_i32)bfd, buf.ptr, want), want);
}

t_os_be_res_t t_os_be_write(t_u32 bfd, t_bytes_t buf)
{
    t_u32 want = os_posix_chunk(buf.len);

    return os_posix_count(t_os_sys_write((t_i32)bfd, buf.ptr, want), want);
}

t_os_be_res_t t_os_be_seek(t_u32 bfd, t_i32 off, t_os_whence_t whence)
{
    t_os_be_res_t res;
    t_i32 wh = SEEK_SET;
    t_isys r;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    if (whence == T_OS_SEEK_CUR) {
        wh = SEEK_CUR;
    } else if (whence == T_OS_SEEK_END) {
        wh = SEEK_END;
    } else {
        wh = SEEK_SET;
    }
    r = t_os_sys_lseek((t_i32)bfd, off, (t_i32)wh);
    if (r >= 0L) {
        /* A position above 0xFFFFFFFF (64-bit long) does not survive the
         * round trip through t_u32. */
        if ((t_isys)(t_u32)r == r) {
            res.st = T_OS_OK;
            res.val = (t_u32)r;
        } else {
            res.st = T_OS_ERR_RANGE;
        }
    }
    t_assert(((res.st == T_OS_OK) || (res.val == 0U)) ? T_TRUE : T_FALSE);
    return res;
}

t_os_status_t t_os_be_close(t_u32 bfd)
{
    return (t_os_sys_close((t_i32)bfd) == 0L) ? T_OS_OK : T_OS_ERR_IO;
}

/* Linux UAPI clock IDs and futex operations, checked by the hosted oracle. */
enum {
    OS_POSIX_REALTIME = 0,
    OS_POSIX_MONOTONIC = 1,
    OS_POSIX_FUTEX_WAIT = 0,
    OS_POSIX_FUTEX_WAKE = 1
};

static const t_u32 os_ns_per_second = (t_u32)1000000000UL;

/* Interpret the normalized -errno from the time thunks. */
static t_os_status_t os_posix_time_status(t_isys r)
{
    if (r == 0L) {
        return T_OS_OK;
    }
    if (r == -(t_isys)EINTR) {
        return T_OS_INTR;
    }
    return (r == -(t_isys)EOVERFLOW) ? T_OS_ERR_RANGE : T_OS_ERR_IO;
}

/* FUTEX_WAIT also distinguishes a changed word from an elapsed timeout. */
static t_os_status_t os_posix_wait_status(t_isys r)
{
    if (r == -(t_isys)EAGAIN) {
        return T_OS_AGAIN;
    }
    if (r == -(t_isys)ETIMEDOUT) {
        return T_OS_TIMEDOUT;
    }
    return os_posix_time_status(r);
}

/* Convert a nonnegative kernel timestamp to a checked nanosecond count. */
static t_os_status_t os_posix_from_time(t_isys sec, t_isys nsec, t_u64 *out)
{
    t_usys hi;
    t_u64 low;
    t_u64 whole;
    t_u64 ns;

    t_assert(out != NULL);
    if ((sec < 0L) || (nsec < 0L) || (nsec >= (t_isys)os_ns_per_second)) {
        return T_OS_ERR_RANGE;
    }
    hi = (t_usys)sec / 65536UL / 65536UL;
    /* Five high seconds words at one billion ns per second exceed 2^64. */
    if (hi > 4UL) {
        return T_OS_ERR_RANGE;
    }
    low = t_u64_mul_32x32((t_u32)sec, os_ns_per_second);
    whole = t_u64_add(low, t_u64_shl(
        t_u64_from_u32((t_u32)hi * os_ns_per_second), 32U));
    ns = t_u64_add(whole, t_u64_from_u32((t_u32)nsec));
    if ((t_u64_cmp(whole, low) < 0) || (t_u64_cmp(ns, whole) < 0)) {
        return T_OS_ERR_RANGE;
    }
    *out = ns;
    return T_OS_OK;
}

/* Split ns into the kernel's two-long relative-time argument. */
static t_os_status_t os_posix_to_time(t_u64 ns, t_isys ts[2])
{
    t_u32 nsec;
    t_u64 sec = t_u64_divmod_u32(ns, os_ns_per_second, &nsec);
    t_usys hi = (t_usys)t_u64_hi(sec);
    t_usys lo = (t_usys)t_u64_lo(sec);
    t_usys max = (t_usys)LONG_MAX;
    t_usys whole;

    t_assert(nsec < os_ns_per_second);
    if (hi > (max / 65536UL / 65536UL)) {
        return T_OS_ERR_RANGE;
    }
    whole = (hi * 65536UL * 65536UL) + lo;
    if (whole > max) {
        return T_OS_ERR_RANGE;
    }
    ts[0] = (t_isys)whole;
    ts[1] = (t_isys)nsec;
    return T_OS_OK;
}

t_os_status_t t_os_be_clock(t_bool realtime, t_u64 *out)
{
    t_isys ts[2];
    t_i32 id = (realtime == T_TRUE) ? (t_i32)OS_POSIX_REALTIME : (t_i32)OS_POSIX_MONOTONIC;
    t_os_status_t st;

    if (out == NULL) {
        return T_OS_ERR_ARG;
    }
    st = os_posix_time_status(t_os_sys_clock_gettime(id, ts));
    if (st == T_OS_OK) {
        st = os_posix_from_time(ts[0], ts[1], out);
    }
    t_assert(st != T_OS_ERR_ARG);
    return st;
}

t_os_status_t t_os_be_sleep(t_u64 ns)
{
    t_isys ts[2];
    t_os_status_t st = os_posix_to_time(ns, ts);

    if (st == T_OS_OK) {
        st = os_posix_time_status(t_os_sys_nanosleep(ts, NULL));
    }
    return st;
}

t_os_status_t t_os_be_wait(const volatile t_u32 *word, t_u32 expected, t_u64 timeout_ns)
{
    t_isys ts[2];
    t_os_status_t st = os_posix_to_time(timeout_ns, ts);

    if (st == T_OS_OK) {
        st = os_posix_wait_status(
            t_os_sys_futex(word, (t_i32)OS_POSIX_FUTEX_WAIT, expected, ts, NULL, 0U));
    }
    return st;
}

t_os_be_res_t t_os_be_notify(const volatile t_u32 *word, t_u32 count)
{
    t_os_be_res_t res;

    res.st = T_OS_ERR_RANGE;
    res.val = 0U;
    if (count == 0U) {
        res.st = T_OS_OK;
    } else if (count <= (t_u32)0x7FFFFFFFUL) {
        res = os_posix_count(
            t_os_sys_futex(word, (t_i32)OS_POSIX_FUTEX_WAKE, count, NULL, NULL, 0U), count);
    } else {
        /* FUTEX_WAKE takes a signed count. */
    }
    t_assert(res.val <= count);
    return res;
}

/*
 * Signal flags (CP 7.15, Q39b). The kernel numbers, the flag slots and the
 * prebuilt rt_sigaction records are generated per CPU with the handler
 * bodies (t_os_sys.h); this file only registers a flag word in its slot
 * and passes a record. A watch fills the slot before the handler body is
 * installed, and the slot is emptied only after the body is gone.
 */
t_os_status_t t_os_be_signal(t_u32 sig, t_os_be_sigact_t how, t_os_be_flag_t flag)
{
    t_u32 rec = (t_u32)T_OS_SYS_SIGACT_DFL;
    volatile t_u32 *prev = NULL;
    t_os_status_t st = T_OS_ERR_IO;

    t_assert((sig < (t_u32)T_OS_SYS_SIG_COUNT) ? T_TRUE : T_FALSE);
    if (how == T_OS_BE_SIG_WATCH) {
        t_assert(((sig < (t_u32)T_OS_SYS_SIG_FLAGS) && (flag.word != NULL)) ? T_TRUE : T_FALSE);
        prev = t_os_sys_sigslot[sig];
        t_os_sys_sigslot[sig] = flag.word;
        rec = sig;
    } else if (how == T_OS_BE_SIG_IGNORE) {
        rec = (t_u32)T_OS_SYS_SIGACT_IGN;
    } else {
        rec = (t_u32)T_OS_SYS_SIGACT_DFL;
    }
    if (t_os_sys_rt_sigaction(t_os_sys_signo[sig], &t_os_sys_sigact[rec], NULL,
                              (t_u32)T_OS_SYS_SIGSET_SIZE) == 0L) {
        st = T_OS_OK;
        if ((how != T_OS_BE_SIG_WATCH) && (sig < (t_u32)T_OS_SYS_SIG_FLAGS)) {
            t_os_sys_sigslot[sig] = NULL;
        }
    } else if (how == T_OS_BE_SIG_WATCH) {
        t_os_sys_sigslot[sig] = prev;
    } else {
        st = T_OS_ERR_IO;
    }
    return st;
}

t_os_status_t t_os_be_raise(t_u32 sig)
{
    const t_isys pid = t_os_sys_getpid();
    const t_isys tid = t_os_sys_gettid();

    t_assert((sig < (t_u32)T_OS_SYS_SIG_COUNT) ? T_TRUE : T_FALSE);
    if ((pid <= 0L) || (pid > 0x7FFFFFFFL) || (tid <= 0L) || (tid > 0x7FFFFFFFL)) {
        return T_OS_ERR_IO;
    }
    return (t_os_sys_tgkill((t_i32)pid, (t_i32)tid, t_os_sys_signo[sig]) == 0L) ? T_OS_OK
                                                                                : T_OS_ERR_IO;
}

t_os_be_pipe_t t_os_be_pipe(void)
{
    t_os_be_pipe_t res;
    t_i32 fds[2];

    fds[0] = -1;
    fds[1] = -1;
    res.st = T_OS_ERR_IO;
    res.rd = 0U;
    res.wr = 0U;
    if ((t_os_sys_pipe2(fds, 0) == 0L) && (fds[0] >= 0) && (fds[1] >= 0) && (fds[0] != fds[1])) {
        res.st = T_OS_OK;
        res.rd = (t_u32)fds[0];
        res.wr = (t_u32)fds[1];
    }
    t_assert(((res.st != T_OS_OK) || (res.rd != res.wr)) ? T_TRUE : T_FALSE);
    return res;
}

/*
 * Floating-point environment (CP 7.16, Q39b). t_os_sys_fp_get and
 * t_os_sys_fp_set read and write the CPU's environment word, and
 * t_os_sys_fp_bits says where each mode, flag and flush-to-zero sit in it
 * (all generated per CPU, t_os_sys.h), so this file only masks and
 * compares. Every write is a read-modify-write of the bits it names.
 */
t_os_be_res_t t_os_be_fp_round_get(void)
{
    t_os_be_res_t res;
    t_u32 field = t_os_sys_fp_get() & t_os_sys_fp_bits[T_OS_SYS_FP_ROUND_MASK];
    t_u32 i;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    for (i = 0U; i < (t_u32)T_OS_SYS_FP_ROUND_COUNT; ++i) {
        if ((res.st != T_OS_OK) && (field == t_os_sys_fp_bits[(t_u32)T_OS_SYS_FP_ROUND + i])) {
            res.st = T_OS_OK;
            res.val = i;
        }
    }
    t_assert((res.val < (t_u32)T_OS_SYS_FP_ROUND_COUNT) ? T_TRUE : T_FALSE);
    return res;
}

t_os_status_t t_os_be_fp_round_set(t_u32 mode)
{
    t_u32 mask = t_os_sys_fp_bits[T_OS_SYS_FP_ROUND_MASK];
    t_u32 env;

    t_assert((mode < (t_u32)T_OS_SYS_FP_ROUND_COUNT) ? T_TRUE : T_FALSE);
    env = t_os_sys_fp_get() & ~mask;
    t_os_sys_fp_set(env | (t_os_sys_fp_bits[(t_u32)T_OS_SYS_FP_ROUND + mode] & mask));
    return T_OS_OK;
}

/* The API's flag for each table flag word, in the table's order. */
static const t_u32 os_fp_flag_order[T_OS_SYS_FP_FLAG_COUNT] = {
    (t_u32)T_OS_FP_INEXACT, (t_u32)T_OS_FP_UNDERFLOW, (t_u32)T_OS_FP_OVERFLOW,
    (t_u32)T_OS_FP_DIVZERO, (t_u32)T_OS_FP_INVALID
};

t_os_be_res_t t_os_be_fp_flags_get(void)
{
    t_os_be_res_t res;
    t_u32 env = t_os_sys_fp_get();
    t_u32 i;

    res.st = T_OS_OK;
    res.val = 0U;
    for (i = 0U; i < (t_u32)T_OS_SYS_FP_FLAG_COUNT; ++i) {
        if ((env & t_os_sys_fp_bits[(t_u32)T_OS_SYS_FP_FLAG + i]) != 0U) {
            res.val |= os_fp_flag_order[i];
        }
    }
    t_assert((res.val <= (t_u32)T_OS_FP_ALL) ? T_TRUE : T_FALSE);
    return res;
}

t_os_status_t t_os_be_fp_flags_clear(t_u32 mask)
{
    t_u32 clear = 0U;
    t_u32 i;

    t_assert((mask <= (t_u32)T_OS_FP_ALL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_OS_SYS_FP_FLAG_COUNT; ++i) {
        if ((mask & os_fp_flag_order[i]) != 0U) {
            clear |= t_os_sys_fp_bits[(t_u32)T_OS_SYS_FP_FLAG + i];
        }
    }
    if (clear != 0U) {
        t_os_sys_fp_set(t_os_sys_fp_get() & ~clear);
    }
    return T_OS_OK;
}

t_os_status_t t_os_be_fp_ftz_set(t_bool on)
{
    t_u32 bit = t_os_sys_fp_bits[T_OS_SYS_FP_FTZ];
    t_u32 env;

    if (bit == 0U) {
        return T_OS_UNSUPPORTED;
    }
    env = t_os_sys_fp_get();
    t_os_sys_fp_set((on == T_TRUE) ? (env | bit) : (env & ~bit));
    return T_OS_OK;
}

/* Sockets and readiness (CP 7.17). Linux's SOCK_STREAM, SOCK_DGRAM and
 * MSG_NOSIGNAL, the same on every Linux CPU here (TestOsSockets compares
 * them with the C library's). MSG_NOSIGNAL makes a send after the shutdown
 * of the connection report PIPE instead of raising the signal. */
enum {
    OS_POSIX_SOCK_STREAM = 1,
    OS_POSIX_SOCK_DGRAM = 2,
    OS_POSIX_MSG_NOSIGNAL = 0x4000
};

/* The status of a socket call's result: r >= 0 is OK, -errno names it. */
static t_os_status_t os_posix_sock_status(t_isys r)
{
    t_os_status_t st = T_OS_ERR_IO;

    if (r >= 0L) {
        st = T_OS_OK;
    } else if ((r == -(t_isys)EAGAIN) || (r == -(t_isys)EINPROGRESS)) {
        /* EWOULDBLOCK is EAGAIN on Linux. */
        st = T_OS_WOULDBLOCK;
    } else if (r == -(t_isys)ECONNREFUSED) {
        st = T_OS_CONNREFUSED;
    } else if (r == -(t_isys)EPIPE) {
        st = T_OS_ERR_BROKEN_PIPE;
    } else if (r == -(t_isys)EADDRINUSE) {
        st = T_OS_ADDRINUSE;
    } else if (r == -(t_isys)EINTR) {
        st = T_OS_INTR;
    } else {
        st = T_OS_ERR_IO;
    }
    t_assert((((st == T_OS_OK) && (r >= 0L)) || ((st != T_OS_OK) && (r < 0L))) ? T_TRUE : T_FALSE);
    return st;
}

t_os_be_res_t t_os_be_sock_open(t_u32 family, t_u32 type)
{
    t_os_be_res_t res;
    t_i32 domain = (family == (t_u32)T_OS_INET4) ? (t_i32)T_OS_AF_INET : (t_i32)T_OS_AF_INET6;
    t_i32 ty = (type == (t_u32)T_OS_TCP) ? (t_i32)OS_POSIX_SOCK_STREAM : (t_i32)OS_POSIX_SOCK_DGRAM;

    res.val = 0U;
    res.st = T_OS_ERR_ARG;
    if (((family == (t_u32)T_OS_INET4) || (family == (t_u32)T_OS_INET6)) &&
        ((type == (t_u32)T_OS_TCP) || (type == (t_u32)T_OS_UDP))) {
        t_isys r = t_os_sys_socket(domain, ty, 0);
        res.st = os_posix_sock_status(r);
        if (res.st == T_OS_OK) {
            res = os_posix_fd(r);
        }
    }
    t_assert(((res.st != T_OS_ERR_ARG) || (res.val == 0U)) ? T_TRUE : T_FALSE);
    return res;
}

/* Bind (T_TRUE) or connect bfd to addr. */
static t_os_status_t os_posix_sock_at(t_u32 bfd, t_os_addr_t addr, t_bool bind)
{
    t_os_sockaddr_t k;
    t_u32 len = 0U;
    t_os_status_t st = t_os_addr_pack(&addr, &k, &len);

    if (st == T_OS_OK) {
        t_isys r = (bind == T_TRUE) ? t_os_sys_bind((t_i32)bfd, &k, len)
                                  : t_os_sys_connect((t_i32)bfd, &k, len);
        st = os_posix_sock_status(r);
    }
    t_assert((len <= (t_u32)sizeof(k)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_be_sock_bind(t_u32 bfd, t_os_addr_t addr)
{
    return os_posix_sock_at(bfd, addr, T_TRUE);
}

t_os_status_t t_os_be_sock_listen(t_u32 bfd, t_u32 backlog)
{
    t_assert((backlog <= (t_u32)T_OS_BACKLOG_MAX) ? T_TRUE : T_FALSE);
    return os_posix_sock_status(t_os_sys_listen((t_i32)bfd, (t_i32)backlog));
}

/* An empty record for the kernel to fill, and its size. */
static void os_posix_sockaddr_clear(t_os_sockaddr_t *k, t_u32 *len)
{
    t_u32 i;

    k->family = 0U;
    k->port[0] = 0U;
    k->port[1] = 0U;
    for (i = 0U; i < 24U; ++i) {
        k->rest[i] = 0U;
    }
    *len = (t_u32)sizeof(t_os_sockaddr_t);
}

t_os_be_conn_t t_os_be_sock_accept(t_u32 bfd)
{
    t_os_be_conn_t c;
    t_os_sockaddr_t k;
    t_u32 len = 0U;
    t_isys r;

    os_posix_sockaddr_clear(&k, &len);
    (void)t_os_addr_v4(0U, 0U, 0U, 0U, 0U, &c.peer);
    c.bfd = 0U;
    r = t_os_sys_accept4((t_i32)bfd, &k, &len, 0);
    c.st = os_posix_sock_status(r);
    if (c.st == T_OS_OK) {
        t_os_be_res_t fd = os_posix_fd(r);
        c.st = fd.st;
        c.bfd = fd.val;
    }
    if ((c.st == T_OS_OK) && (t_os_addr_unpack(&k, len, &c.peer) != T_OS_OK)) {
        /* Never for an IPv4 or IPv6 socket; the connection is not kept. */
        (void)t_os_sys_close((t_i32)c.bfd);
        c.st = T_OS_ERR_IO;
    }
    /* The kernel's len may exceed the record (it reports the full size);
     * unpack reads only its own record's bytes. */
    t_assert(((c.st != T_OS_OK) || (c.peer.family == T_OS_INET4) || (c.peer.family == T_OS_INET6))
                 ? T_TRUE
                 : T_FALSE);
    return c;
}

t_os_status_t t_os_be_sock_connect(t_u32 bfd, t_os_addr_t addr)
{
    return os_posix_sock_at(bfd, addr, T_FALSE);
}

t_os_be_res_t t_os_be_sock_send(t_u32 bfd, t_bytes_t buf, const t_os_addr_t *to)
{
    t_os_be_res_t res;
    t_os_sockaddr_t k;
    t_u32 len = 0U;
    t_u32 n = os_posix_chunk(buf.len);

    res.st = T_OS_OK;
    res.val = 0U;
    if (to != NULL) {
        res.st = t_os_addr_pack(to, &k, &len);
    }
    if (res.st == T_OS_OK) {
        t_isys r = t_os_sys_sendto((t_i32)bfd, buf.ptr, n, (t_i32)OS_POSIX_MSG_NOSIGNAL,
                                 (to != NULL) ? &k : NULL, len);
        res.st = os_posix_sock_status(r);
        if (res.st == T_OS_OK) {
            res = os_posix_count(r, n);
        }
    }
    t_assert(res.val <= buf.len);
    return res;
}

t_os_be_recv_t t_os_be_sock_recv(t_u32 bfd, t_bytes_mut_t buf, t_bool want_from)
{
    t_os_be_recv_t out;
    t_os_sockaddr_t k;
    t_u32 len = 0U;
    t_u32 n = os_posix_chunk(buf.len);
    t_isys r;

    os_posix_sockaddr_clear(&k, &len);
    (void)t_os_addr_v4(0U, 0U, 0U, 0U, 0U, &out.from);
    out.n = 0U;
    r = t_os_sys_recvfrom((t_i32)bfd, buf.ptr, n, 0, (want_from == T_TRUE) ? &k : NULL,
                          (want_from == T_TRUE) ? &len : NULL);
    out.st = os_posix_sock_status(r);
    if (out.st == T_OS_OK) {
        t_os_be_res_t res = os_posix_count(r, n);
        out.st = res.st;
        out.n = res.val;
    }
    /* A connected TCP socket names no sender (len 0): from stays
     * 0.0.0.0:0. */
    if ((out.st == T_OS_OK) && (want_from == T_TRUE) && (len > 0U) &&
        (t_os_addr_unpack(&k, len, &out.from) != T_OS_OK)) {
        out.st = T_OS_ERR_IO;
        out.n = 0U;
    }
    t_assert(out.n <= buf.len);
    return out;
}

t_os_status_t t_os_be_sock_shutdown(t_u32 bfd, t_u32 how)
{
    /* t_os_shut_t is Linux's SHUT_RD, SHUT_WR and SHUT_RDWR. */
    t_assert((how <= (t_u32)T_OS_SHUT_RDWR) ? T_TRUE : T_FALSE);
    return os_posix_sock_status(t_os_sys_shutdown((t_i32)bfd, (t_i32)how));
}

t_os_status_t t_os_be_sock_nonblock(t_u32 bfd, t_bool on)
{
    /* fcntl may take the C library's path: only the sign is read. */
    t_isys fl = t_os_sys_fcntl((t_i32)bfd, (t_i32)F_GETFL, 0U);
    t_os_status_t st = T_OS_ERR_IO;

    if ((fl >= 0L) && (fl <= 0x7FFFFFFFL)) {
        t_u32 bit = (t_u32)O_NONBLOCK;
        t_u32 old = (t_u32)fl;
        t_u32 want = (on == T_TRUE) ? (old | bit) : (old & ~bit);
        st = (t_os_sys_fcntl((t_i32)bfd, (t_i32)F_SETFL, want) >= 0L) ? T_OS_OK : T_OS_ERR_IO;
    }
    t_assert(((st == T_OS_OK) || (st == T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_be_sockerr_t t_os_be_sock_error(t_u32 bfd)
{
    t_os_be_sockerr_t e;
    t_i32 val = 0;
    t_u32 len = (t_u32)sizeof(val);
    t_isys r = t_os_sys_getsockopt((t_i32)bfd, t_os_sys_sockopt[T_OS_SYS_SOL_SOCKET],
                                 t_os_sys_sockopt[T_OS_SYS_SO_ERROR], &val, &len);

    e.st = T_OS_ERR_IO;
    e.code = T_OS_OK;
    if ((r >= 0L) && (len == (t_u32)sizeof(val)) && (val >= 0)) {
        e.st = T_OS_OK;
        e.code = os_posix_sock_status(-(t_isys)val);
    }
    t_assert(((e.st == T_OS_OK) || (e.code == T_OS_OK)) ? T_TRUE : T_FALSE);
    return e;
}

t_os_be_res_t t_os_be_poll(t_os_be_pollfd_t *set, t_u32 n, t_i32 timeout_ms)
{
    struct pollfd p[T_OS_POLL_MAX];
    t_os_be_res_t res;
    t_u32 i;
    t_isys r;

    res.st = T_OS_ERR_ARG;
    res.val = 0U;
    if (n > (t_u32)T_OS_POLL_MAX) {
        return res;
    }
    for (i = 0U; i < n; ++i) {
        t_u32 ev = 0U;
        if ((set[i].events & (t_u32)T_OS_POLL_IN) != 0U) {
            ev |= (t_u32)POLLIN;
        }
        if ((set[i].events & (t_u32)T_OS_POLL_OUT) != 0U) {
            ev |= (t_u32)POLLOUT;
        }
        p[i].fd = (int)set[i].bfd;
        p[i].events = (short)ev;
        p[i].revents = 0;
        set[i].revents = 0U;
    }
    /* poll is thunk-only (no C library path), so -errno is read: a watched
     * signal is INTR. */
    r = t_os_sys_poll(p, n, timeout_ms);
    res.st = (r >= 0L) ? T_OS_OK : ((r == -(t_isys)EINTR) ? T_OS_INTR : T_OS_ERR_IO);
    for (i = 0U; (res.st == T_OS_OK) && (i < n); ++i) {
        t_u32 got = (t_u32)(t_u16)p[i].revents;
        t_u32 out = 0U;
        if ((got & (t_u32)POLLIN) != 0U) {
            out |= (t_u32)T_OS_POLL_IN;
        }
        if ((got & (t_u32)POLLOUT) != 0U) {
            out |= (t_u32)T_OS_POLL_OUT;
        }
        if ((got & ((t_u32)POLLERR | (t_u32)POLLNVAL)) != 0U) {
            out |= (t_u32)T_OS_POLL_ERR;
        }
        if ((got & (t_u32)POLLHUP) != 0U) {
            out |= (t_u32)T_OS_POLL_HUP;
        }
        set[i].revents = out;
        if (out != 0U) {
            res.val = res.val + 1U;
        }
    }
    t_assert((res.val <= n) ? T_TRUE : T_FALSE);
    return res;
}

/* The doctor qualifies this whole pthread API under strict C89. libc
 * establishes TLS before entry. Attribute storage dies before return. */
t_os_status_t t_os_be_create(t_u32 bytes, t_os_entry_t entry, void *arg, t_os_thread_t *th)
{
    pthread_attr_t attr;
    t_os_status_t st = T_OS_ERR_IO;
    t_i32 rc = pthread_attr_init(&attr);

    if (rc == 0) {
        rc = pthread_attr_setstacksize(&attr, bytes);
        if (rc == 0) {
            rc = pthread_create(&th->native, &attr, entry.run, arg);
            if (rc == 0) {
                st = T_OS_OK;
            }
        } else {
            st = T_OS_BAD_ARG;
        }
        rc = pthread_attr_destroy(&attr);
        t_assert((rc == 0) ? T_TRUE : T_FALSE);
    }
    return st;
}

t_os_status_t t_os_be_join(const t_os_thread_t *th)
{
    t_i32 rc = pthread_join(th->native, NULL);
    return (rc == 0) ? T_OS_OK : T_OS_ERR_IO;
}

t_os_status_t t_os_be_class(const t_os_thread_t *th, t_u32 prio, t_bool rt)
{
    struct sched_param param = { 0 };
    t_i32 policy = (rt == T_TRUE) ? SCHED_FIFO : SCHED_OTHER;
    t_i32 rc;

    param.sched_priority = (int)prio;
    rc = pthread_setschedparam(th->native, policy, &param);
    return (rc == 0) ? T_OS_OK : T_OS_ERR_IO;
}

/* Linux cpumask uses native unsigned long words. Pack by bit position
 * on both byte orders, including big-endian LP64. */
t_os_status_t t_os_be_pin(const t_u32 *mask)
{
    t_usys raw[T_OS_MASK_WORDS] = { 0 };
    t_u32 i;
    t_u32 stride = (t_u32)sizeof(t_usys) / 4U;
    t_isys rc;

    t_assert(((stride == 1U) || (stride == 2U)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)T_OS_MASK_WORDS; ++i) {
        raw[i / stride] |= (t_usys)mask[i] << (((t_usys)i % (t_usys)stride) * 32UL);
    }
    rc = t_os_sys_sched_setaffinity(0, 4U * (t_u32)T_OS_MASK_WORDS, raw);
    return (rc == 0L) ? T_OS_OK : T_OS_ERR_IO;
}

t_os_status_t t_os_be_allowed(t_u32 *mask)
{
    t_usys raw[T_OS_MASK_WORDS] = { 0 };
    t_u32 i;
    t_u32 stride = (t_u32)sizeof(t_usys) / 4U;
    t_isys rc = t_os_sys_sched_getaffinity(0, 4U * (t_u32)T_OS_MASK_WORDS, raw);

    t_assert(((stride == 1U) || (stride == 2U)) ? T_TRUE : T_FALSE);
    if (rc < 0L) {
        return (rc == -(t_isys)EINVAL) ? T_OS_ERR_RANGE : T_OS_ERR_IO;
    }
    for (i = 0U; i < (t_u32)T_OS_MASK_WORDS; ++i) {
        mask[i] = (t_u32)(raw[i / stride] >> (((t_usys)i % (t_usys)stride) * 32UL));
    }
    return T_OS_OK;
}
