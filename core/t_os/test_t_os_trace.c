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
static void tr_dec(long v)
{
    char d[24];
    t_u32 i = (t_u32)sizeof(d);
    unsigned long u = (unsigned long)v;

    do {
        --i;
        d[i] = (char)('0' + (int)(u % 10UL));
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
static const long TR_REFUSED = -1L;
static const long TR_ANY = -2L;

/*
 * Prints "<call> -> <result>\n" (the result, or "refused" below 0) and
 * counts a mismatch in *fails unless r is want (want >= 0), any value of at
 * least 0 (TR_ANY) or below 0 (TR_REFUSED).
 */
static void tr_result(const char *call, long r, long want, t_u32 *fails)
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
    long clock[2];
    const long zero[2] = {0L, 0L};
    volatile t_u32 word = 0U;

    tr_result("clock_gettime(monotonic)", t_os_sys_clock_gettime(1, clock), 0L, fails);
    tr_result("nanosleep(0)", t_os_sys_nanosleep(zero, NULL), 0L, fails);
    tr_result("futex(wake, 1)", t_os_sys_futex(&word, 1, 1U, NULL, NULL, 0U), 0L, fails);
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
    long fd;
    long r;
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
    /* The mismatch count is the line L4-diff-exec compares across lanes.
     * Any mismatch returns 1, not the expected 3 (T-TEST-EXIT); otherwise
     * the program ends through the exit wrapper under test. */
    tr_str("T_DIFF:os_trace_mismatches=");
    tr_dec((long)fails);
    tr_str("\n");
    if (fails != 0U) {
        tr_str("exit(1)\n");
        return 1;
    }
    tr_str("exit(3)\n");
    t_os_sys_exit(3);
    return 0;
}
