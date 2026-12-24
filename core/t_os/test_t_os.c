/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"
#include "t_f64.h"

/*
 * Unit tests for t_os (CP 7.12) on every lane. Refused arguments, modes
 * and handles behave the same on every backend; the expectations for a
 * valid call come from the lane's backend: posix reads and writes a
 * temporary file (short read at end of file, seek, slot reuse, the
 * open-file limit, /dev/null, two t_os_t states side by side), uart and
 * none answer UNSUPPORTED. The backend functions are also called directly.
 * The line "T_DIFF:os_console=1" is written through t_os_write on posix
 * and uart, so it appears on the DOS and LEON3 guest consoles. Each
 * section traces its count of failed checks (0), so L4-diff-exec compares
 * the lanes. t_os_halt is checked here only for its refusal (it ends the
 * program); TestOsHalt and the hosted fixture run the real halt. Signal
 * flags (CP 7.15) are raised for real on posix, through each lane's kernel
 * or emulator, and are unsupported on uart and none. The floating-point
 * environment (CP 7.16) is checked through t_f64_div, the bare divide on
 * the binary64 posix lanes, and is unsupported on uart and none; the
 * directed results' bits are test_t_os_fp.c's trace. Sockets (CP 7.17)
 * run a loopback TCP echo, a UDP round trip and refused connects on posix
 * (the gate sandboxes and the real-kernel guests have only the loopback
 * network) and are unsupported on uart and none; addresses are C only.
 */

/* The two access flags, as t_u32. */
static const t_u32 g_rd = (t_u32)T_OS_FLAG_READ;
static const t_u32 g_wr = (t_u32)T_OS_FLAG_WRITE;
/* Failed checks in the current section. */
static t_u32 g_fail = 0U;
/* A path longer than T_OS_PATH_MAX. */
static t_u8 g_long_path[T_OS_PATH_MAX + 1];
/* The state under test, and a second one. */

/* Count a failed check when got differs from want. */
static void os_is(t_os_status_t got, t_os_status_t want)
{
    if (got != want) {
        g_fail = g_fail + 1U;
    }
    t_assert((got == want) ? T_TRUE : T_FALSE);
}
/* Count a failed check when got differs from want. */
static void u32_is(t_u32 got, t_u32 want)
{
    if (got != want) {
        g_fail = g_fail + 1U;
    }
    t_assert((got == want) ? T_TRUE : T_FALSE);
}
/* Count a failed check when the Boolean got differs from want. */
static void bool_is(t_bool got, t_bool want)
{
    if (got != want) {
        g_fail = g_fail + 1U;
    }
    t_assert((got == want) ? T_TRUE : T_FALSE);
}
/*
 * Out-of-range arguments for the refusal checks (CP 8.22): no cast may give
 * an enum a value outside its named constants (Rule 10.5), so the value's
 * bytes are written into the object at obj (size bytes), in the lane's byte
 * order.
 */
static void raw_store(t_u8 *obj, t_u32 size, t_u32 v)
{
    t_u32 probe = 1U;
    const t_u8 *first = (const t_u8 *)&probe;
    const t_bool little = (first[0] == 1U) ? T_TRUE : T_FALSE;
    t_u32 k;

    t_assert((size > 0U) && (size <= 4U));
    for (k = 0U; k < size; ++k) {
        const t_u32 at = (little == T_TRUE) ? k : ((size - 1U) - k);
        obj[at] = (t_u8)((v >> (8U * k)) & 0xFFU);
    }
}
/* A t_os_whence_t holding v. */
static t_os_whence_t bad_whence(t_u32 v)
{
    t_os_whence_t w = T_OS_SEEK_SET;
    raw_store((t_u8 *)&w, (t_u32)sizeof(w), v);
    return w;
}
/* A t_os_signal_t holding v. */
static t_os_signal_t bad_signal(t_u32 v)
{
    t_os_signal_t sig = T_OS_SIG_INT;
    raw_store((t_u8 *)&sig, (t_u32)sizeof(sig), v);
    return sig;
}
/* A t_os_fp_round_t holding v. */
static t_os_fp_round_t bad_round(t_u32 v)
{
    t_os_fp_round_t mode = T_OS_FP_NEAREST;
    raw_store((t_u8 *)&mode, (t_u32)sizeof(mode), v);
    return mode;
}
/* A t_os_family_t holding v. */
static t_os_family_t bad_family(t_u32 v)
{
    t_os_family_t fam = T_OS_INET4;
    raw_store((t_u8 *)&fam, (t_u32)sizeof(fam), v);
    return fam;
}
/* A t_os_socktype_t holding v. */
static t_os_socktype_t bad_socktype(t_u32 v)
{
    t_os_socktype_t type = T_OS_TCP;
    raw_store((t_u8 *)&type, (t_u32)sizeof(type), v);
    return type;
}
/* A t_os_shut_t holding v. */
static t_os_shut_t bad_shut(t_u32 v)
{
    t_os_shut_t how = T_OS_SHUT_RD;
    raw_store((t_u8 *)&how, (t_u32)sizeof(how), v);
    return how;
}
/* Trace the section's failures under tag and start the next section. */
static void section_end(const char *tag)
{
    t_emit_u32(tag, g_fail);
    g_fail = 0U;
}
/* The view of the C string s, which has n chars. */
static t_bytes_t view_of(const char *s, t_u32 n)
{
    t_bytes_t v;

    /* SAFETY: byte view of a string literal of n chars (character type exception). */
    v.ptr = (const t_u8 *)s;
    v.len = n;
    return v;
}

/* Refused arguments: the same on every backend. */
static void test_args(t_os_t *os)
{
    t_os_fd_t fd = 77U;
    t_bytes_t bad;
    t_u32 done = 9U;
    t_u32 pos = 9U;
    t_u8 b[2];
    t_u32 k;

    os_is(t_os_init(NULL), T_OS_ERR_ARG);
    os_is(t_os_halt(NULL, 3U), T_OS_ERR_ARG);
    os_is(t_os_open(NULL, view_of("x", 1U), (t_u32)T_OS_FLAG_READ, &fd), T_OS_ERR_ARG);
    os_is(t_os_temp_open(NULL, &fd), T_OS_ERR_ARG);
    os_is(t_os_read(NULL, T_OS_STDIN, b, 1U, &done), T_OS_ERR_ARG);
    u32_is(done, 0U);
    done = 9U;
    os_is(t_os_write(NULL, T_OS_STDOUT, b, 1U, &done), T_OS_ERR_ARG);
    u32_is(done, 0U);
    os_is(t_os_seek(NULL, 99U, 0, T_OS_SEEK_SET, &pos), T_OS_ERR_ARG);
    os_is(t_os_close(NULL, 99U), T_OS_ERR_ARG);
    bad.ptr = NULL;
    bad.len = 3U;
    for (k = 0U; k < (t_u32)(T_OS_PATH_MAX + 1); ++k) {
        g_long_path[k] = (t_u8)'a';
    }
    os_is(t_os_open(os, bad, (t_u32)T_OS_FLAG_READ, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("/dev/null", 9U), (t_u32)T_OS_FLAG_READ, NULL), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("", 0U), (t_u32)T_OS_FLAG_READ, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("a\0" "b", 3U), (t_u32)T_OS_FLAG_READ, &fd), T_OS_ERR_ARG);
    bad.ptr = g_long_path;
    bad.len = (t_u32)T_OS_PATH_MAX + 1U;
    os_is(t_os_open(os, bad, (t_u32)T_OS_FLAG_READ, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("x", 1U), 0U, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("x", 1U), 64U, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("x", 1U), g_rd | (t_u32)T_OS_CREATE, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("x", 1U), g_rd | (t_u32)T_OS_APPEND, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(os, view_of("x", 1U), g_wr | (t_u32)T_OS_EXCL, &fd), T_OS_ERR_ARG);
    os_is(t_os_unlink(view_of("", 0U)), T_OS_ERR_ARG);
    os_is(t_os_temp_open(os, NULL), T_OS_ERR_ARG);
    u32_is(fd, 77U);
    u32_is(pos, 9U);
    section_end("os_args");
}

/* Modes and handles: the standard handles and handles never opened. */
static void test_handles(t_os_t *os)
{
    t_u8 b[4];
    t_u32 done = 9U;
    t_u32 pos = 9U;

    os_is(t_os_read(os, T_OS_STDIN, b, 4U, NULL), T_OS_ERR_ARG);
    os_is(t_os_read(os, T_OS_STDIN, NULL, 4U, &done), T_OS_ERR_ARG);
    u32_is(done, 0U);
    done = 9U;
    os_is(t_os_read(os, T_OS_STDOUT, b, 4U, &done), T_OS_ERR_MODE);
    u32_is(done, 0U);
    os_is(t_os_write(os, T_OS_STDIN, b, 4U, &done), T_OS_ERR_MODE);
    os_is(t_os_write(os, 999U, b, 4U, &done), T_OS_ERR_BADF);
    os_is(t_os_read(os, 16U, b, 4U, &done), T_OS_ERR_BADF);
    os_is(t_os_read(os, 15U, b, 4U, &done), T_OS_ERR_BADF);
    os_is(t_os_close(os, T_OS_STDOUT), T_OS_ERR_ARG);
    os_is(t_os_close(os, 999U), T_OS_ERR_BADF);
    os_is(t_os_seek(os, T_OS_STDOUT, 0, T_OS_SEEK_SET, &pos), T_OS_ERR_ARG);
    os_is(t_os_seek(os, 999U, 0, T_OS_SEEK_SET, NULL), T_OS_ERR_ARG);
    os_is(t_os_seek(os, 999U, 0, bad_whence(3U), &pos), T_OS_ERR_ARG);
    os_is(t_os_seek(os, 999U, 0, T_OS_SEEK_END, &pos), T_OS_ERR_BADF);
    u32_is(pos, 9U);
    /* A zero-byte read or write is accepted without calling the backend. */
    os_is(t_os_write(os, T_OS_STDOUT, b, 0U, &done), T_OS_OK);
    u32_is(done, 0U);
    os_is(t_os_read(os, T_OS_STDIN, NULL, 0U, &done), T_OS_OK);
    u32_is(done, 0U);
    section_end("os_handles");
}

/* The console line, through the backend's write. */
static void test_console(const t_os_t *os)
{
    static const char line[] = "T_DIFF:os_console=1\n";
    t_u32 done = 0U;
    t_os_status_t want = (t_os_backend() == T_OS_BACKEND_NONE) ? T_OS_UNSUPPORTED : T_OS_OK;

    /* SAFETY: byte view of the string literal (character type exception). */
    os_is(t_os_write(os, T_OS_STDOUT, (const t_u8 *)line, 20U, &done), want);
    u32_is(done, (want == T_OS_OK) ? 20U : 0U);
    if (want != T_OS_OK) {
        /* No console here: trace the line the other lanes print. */
        t_emit_u32("os_console", 1U);
    }
    section_end("os_console_checks");
}

/* uart and none: every valid call that needs a file system is unsupported,
 * through t_os and directly. */
static void test_unsupported(t_os_t *os)
{
    t_os_fd_t fd = 77U;
    t_bytes_mut_t mv;
    t_u8 b[2];
    t_u32 done = 9U;

    os_is(t_os_open(os, view_of("/dev/null", 9U), (t_u32)T_OS_FLAG_READ, &fd), T_OS_UNSUPPORTED);
    os_is(t_os_unlink(view_of("x", 1U)), T_OS_UNSUPPORTED);
    os_is(t_os_be_unlink(view_of("x", 1U)), T_OS_UNSUPPORTED);
    os_is(t_os_temp_open(os, &fd), T_OS_UNSUPPORTED);
    os_is(t_os_read(os, T_OS_STDIN, b, 2U, &done), T_OS_UNSUPPORTED);
    u32_is(done, 0U);
    u32_is(fd, 77U);
    mv.ptr = b;
    mv.len = 2U;
    os_is(t_os_be_open(view_of("x", 1U), (t_u32)T_OS_FLAG_READ).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_temp(0U).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_read(0U, mv).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_seek(3U, 0, T_OS_SEEK_SET).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_close(3U), T_OS_UNSUPPORTED);
    if (t_os_backend() == T_OS_BACKEND_NONE) {
        os_is(t_os_be_write(1U, view_of("x", 1U)).st, T_OS_UNSUPPORTED);
    } else {
        os_is(t_os_be_write(2U, view_of("\n", 1U)).st, T_OS_OK);
    }
}

/* posix: write a temporary file, read it back short at end of file, seek. */
static void test_temp_file(t_os_t *os, const t_os_t *os2)
{
    static const char text[] = "hello, t_os";
    t_os_fd_t fd = 0U;
    t_os_fd_t fd2 = 0U;
    t_u8 b[16];
    t_u32 done = 0U;
    t_u32 pos = 0U;
    t_u32 k;

    os_is(t_os_temp_open(os, &fd), T_OS_OK);
    u32_is((fd > (t_u32)T_OS_STDERR) ? 1U : 0U, 1U);
    /* SAFETY: byte view of the string literal (character type exception). */
    os_is(t_os_write(os, fd, (const t_u8 *)text, 11U, &done), T_OS_OK);
    u32_is(done, 11U);
    os_is(t_os_seek(os, fd, 0, T_OS_SEEK_SET, &pos), T_OS_OK);
    u32_is(pos, 0U);
    os_is(t_os_read(os, fd, b, 16U, &done), T_OS_OK);
    u32_is(done, 11U);
    for (k = 0U; k < 11U; ++k) {
        u32_is((t_u32)b[k], (t_u32)(t_u8)text[k]);
    }
    os_is(t_os_read(os, fd, b, 16U, &done), T_OS_OK);
    u32_is(done, 0U);
    os_is(t_os_seek(os, fd, 0, T_OS_SEEK_END, &pos), T_OS_OK);
    u32_is(pos, 11U);
    os_is(t_os_seek(os, fd, -3, T_OS_SEEK_CUR, &pos), T_OS_OK);
    u32_is(pos, 8U);
    os_is(t_os_read(os, fd, b, 16U, &done), T_OS_OK);
    u32_is(done, 3U);
    pos = 5U;
    os_is(t_os_seek(os, fd, -1, T_OS_SEEK_SET, &pos), T_OS_ERR_IO);
    u32_is(pos, 5U);
    /* Another state does not know this handle. */
    os_is(t_os_read(os2, fd, b, 1U, &done), T_OS_ERR_BADF);
    os_is(t_os_close(os, fd), T_OS_OK);
    os_is(t_os_write(os, fd, b, 1U, &done), T_OS_ERR_BADF);
    os_is(t_os_read(os, fd, b, 1U, &done), T_OS_ERR_BADF);
    os_is(t_os_close(os, fd), T_OS_ERR_BADF);
    /* The slot is reused under a new generation: the old handle stays dead. */
    os_is(t_os_temp_open(os, &fd2), T_OS_OK);
    u32_is((fd2 != fd) ? 1U : 0U, 1U);
    u32_is(((fd2 & 15U) == (fd & 15U)) ? 1U : 0U, 1U);
    os_is(t_os_read(os, fd, b, 1U, &done), T_OS_ERR_BADF);
    os_is(t_os_close(os, fd2), T_OS_OK);
}

/*
 * t_os_open_count and t_os_fini (CP 8.21a): the standard handles never
 * count; fini closes what is open and reports it, then every open of the
 * finished state is ERR_ARG until t_os_init. On posix with a real handle,
 * elsewhere with none (the temporary file is UNSUPPORTED there).
 */
static void test_fini(t_os_backend_t kind)
{
    t_os_t os;
    t_os_fd_t fd = 0U;
    t_u32 done = 0U;
    static const t_u8 dot = 46U;

    u32_is(t_os_open_count(NULL), 0U);
    os_is(t_os_fini(NULL), T_OS_ERR_ARG);
    os_is(t_os_init(&os), T_OS_OK);
    u32_is(t_os_open_count(&os), 0U);
    if (kind == T_OS_BACKEND_POSIX) {
        os_is(t_os_temp_open(&os, &fd), T_OS_OK);
        u32_is(t_os_open_count(&os), 1U);
        os_is(t_os_close(&os, fd), T_OS_OK);
        u32_is(t_os_open_count(&os), 0U);
        os_is(t_os_temp_open(&os, &fd), T_OS_OK);
        os_is(t_os_fini(&os), T_OS_ERR_LEAK);
        /* Closed all the same. */
        os_is(t_os_close(&os, fd), T_OS_ERR_BADF);
    } else {
        os_is(t_os_fini(&os), T_OS_OK);
    }
    u32_is(t_os_open_count(&os), 0U);
    os_is(t_os_temp_open(&os, &fd), T_OS_ERR_ARG);
    os_is(t_os_open(&os, view_of(".", 1U), g_rd, &fd), T_OS_ERR_ARG);
    /* The standard handles still work, and a second fini has nothing. */
    os_is(t_os_write(&os, T_OS_STDOUT, &dot, 0U, &done), T_OS_OK);
    os_is(t_os_fini(&os), T_OS_OK);
    /* t_os_init makes the state usable again; a handle from before is void. */
    os_is(t_os_init(&os), T_OS_OK);
    if (kind == T_OS_BACKEND_POSIX) {
        os_is(t_os_close(&os, fd), T_OS_ERR_BADF);
        os_is(t_os_temp_open(&os, &fd), T_OS_OK);
        os_is(t_os_close(&os, fd), T_OS_OK);
    }
    os_is(t_os_fini(&os), T_OS_OK);
}

/* posix: /dev/null, a missing path, EXCL on an existing path, the limit,
 * and the backend called directly on a descriptor that is not open. */
/*
 * A position past 0xFFFFFFFF on a sparse temporary file (nothing is
 * written): ERR_RANGE with a 64-bit file offset, ERR_IO already at the
 * second seek with a 32-bit one. Either way *pos keeps its last value.
 */
static void test_seek_range(t_os_t *os)
{
    t_os_fd_t fd = 0U;
    t_u32 pos = 0U;
    t_os_status_t st;

    os_is(t_os_temp_open(os, &fd), T_OS_OK);
    os_is(t_os_seek(os, fd, (t_i32)0x7FFFFFFFL, T_OS_SEEK_SET, &pos), T_OS_OK);
    u32_is(pos, (t_u32)0x7FFFFFFFUL);
    st = t_os_seek(os, fd, (t_i32)0x7FFFFFFFL, T_OS_SEEK_CUR, &pos);
    if (st == T_OS_OK) {
        u32_is(pos, (t_u32)0xFFFFFFFEUL);
        os_is(t_os_seek(os, fd, 2, T_OS_SEEK_CUR, &pos), T_OS_ERR_RANGE);
        u32_is(pos, (t_u32)0xFFFFFFFEUL);
        /* The position moved all the same; SEEK_SET brings it back. */
        os_is(t_os_seek(os, fd, 0, T_OS_SEEK_SET, &pos), T_OS_OK);
        u32_is(pos, 0U);
    } else {
        os_is(st, T_OS_ERR_IO);
        u32_is(pos, (t_u32)0x7FFFFFFFUL);
    }
    os_is(t_os_close(os, fd), T_OS_OK);
}

static void test_paths_and_limit(t_os_t *os, t_os_t *os2)
{
    t_os_fd_t fds[T_OS_OPEN_MAX];
    t_os_fd_t fd = 0U;
    t_os_fd_t extra = 77U;
    t_os_be_res_t res;
    t_bytes_mut_t mv;
    t_u8 b[4] = { 1U, 2U, 3U, 4U };
    t_u32 done = 9U;
    t_u32 k;

    os_is(t_os_open(os, view_of("/dev/null", 9U), (t_u32)T_OS_FLAG_READ, &fd), T_OS_OK);
    os_is(t_os_read(os, fd, b, 4U, &done), T_OS_OK);
    u32_is(done, 0U);
    os_is(t_os_write(os, fd, b, 4U, &done), T_OS_ERR_MODE);
    os_is(t_os_close(os, fd), T_OS_OK);
    os_is(t_os_open(os, view_of("/dev/null", 9U), g_wr | (t_u32)T_OS_APPEND, &fd), T_OS_OK);
    os_is(t_os_write(os, fd, b, 4U, &done), T_OS_OK);
    u32_is(done, 4U);
    os_is(t_os_close(os, fd), T_OS_OK);
    os_is(t_os_open(os, view_of("/nonexistent-t_os/x", 19U), g_rd, &fd), T_OS_ERR_IO);
    os_is(t_os_open(os, view_of("/dev/null", 9U),
                    g_wr | (t_u32)T_OS_CREATE | (t_u32)T_OS_EXCL, &fd),
          T_OS_ERR_IO);
    os_is(t_os_open(os, view_of("/nonexistent-t_os/y", 19U),
                    g_rd | g_wr | (t_u32)T_OS_CREATE | (t_u32)T_OS_TRUNC, &fd),
          T_OS_ERR_IO);
    for (k = 0U; k < (t_u32)T_OS_OPEN_MAX; ++k) {
        os_is(t_os_temp_open(os, &fds[k]), T_OS_OK);
    }
    os_is(t_os_temp_open(os, &extra), T_OS_ERR_FULL);
    os_is(t_os_open(os, view_of("/dev/null", 9U), (t_u32)T_OS_FLAG_READ, &extra), T_OS_ERR_FULL);
    u32_is(extra, 77U);
    /* A second state has its own table. */
    os_is(t_os_temp_open(os2, &extra), T_OS_OK);
    os_is(t_os_close(os2, extra), T_OS_OK);
    for (k = 0U; k < (t_u32)T_OS_OPEN_MAX; ++k) {
        os_is(t_os_close(os, fds[k]), T_OS_OK);
    }
    /* The backend on a descriptor that is not open: the OS refuses. */
    mv.ptr = b;
    mv.len = 4U;
    os_is(t_os_be_read(4000U, mv).st, T_OS_ERR_IO);
    os_is(t_os_be_write(4000U, view_of("x", 1U)).st, T_OS_ERR_IO);
    os_is(t_os_be_seek(4000U, 0, T_OS_SEEK_CUR).st, T_OS_ERR_IO);
    os_is(t_os_be_close(4000U), T_OS_ERR_IO);
    /* The backend's own path check. */
    os_is(t_os_be_open(view_of("", 0U), (t_u32)T_OS_FLAG_READ).st, T_OS_ERR_ARG);
    os_is(t_os_be_open(view_of(NULL, 3U), (t_u32)T_OS_FLAG_READ).st, T_OS_ERR_ARG);
    os_is(t_os_be_open(view_of("x", (t_u32)T_OS_PATH_MAX + 1U), (t_u32)T_OS_FLAG_READ).st,
          T_OS_ERR_ARG);
    res = t_os_be_open(view_of("/dev/null", 9U), (t_u32)T_OS_FLAG_READ);
    os_is(res.st, T_OS_OK);
    os_is(t_os_be_close(res.val), T_OS_OK);
    res = t_os_be_temp(4096U);
    os_is(res.st, T_OS_OK);
    os_is(t_os_be_close(res.val), T_OS_OK);
}

static void test_clock_posix(void)
{
    t_u64 prev;
    t_u64 now;
    t_u64 rt;
    t_u64 elapsed;
    t_u64 delay = t_u64_from_u32((t_u32)2000000UL);
    t_u64 ceiling = t_u64_from_u32((t_u32)2000000000UL);
    t_u32 i;

    u32_is((t_u32)t_os_clock_unit(), (t_u32)T_OS_UNIT_NS);
    os_is(t_os_clock_mono(&prev), T_OS_OK);
    for (i = 0U; i < 1000U; ++i) {
        os_is(t_os_clock_mono(&now), T_OS_OK);
        u32_is((t_u64_cmp(now, prev) >= 0) ? 1U : 0U, 1U);
        prev = now;
    }
    os_is(t_os_sleep(delay), T_OS_OK);
    os_is(t_os_clock_mono(&now), T_OS_OK);
    u32_is((t_u64_cmp(now, prev) >= 0) ? 1U : 0U, 1U);
    elapsed = t_u64_sub(now, prev);
    u32_is((t_u64_cmp(elapsed, delay) >= 0) ? 1U : 0U, 1U);
    u32_is((t_u64_cmp(elapsed, ceiling) < 0) ? 1U : 0U, 1U);
    os_is(t_os_clock_real(&rt), T_OS_OK);
    u32_is((t_u64_cmp(rt, t_u64_from_u32(0U)) > 0) ? 1U : 0U, 1U);
    os_is(t_os_be_clock(T_FALSE, &now), T_OS_OK);
    os_is(t_os_be_sleep(t_u64_from_u32(0U)), T_OS_OK);
}

static void test_wait_posix(void)
{
    volatile t_u32 word = 11U;
    t_u32 n = 7U;
    t_bool woken = T_TRUE;
    t_u64 timeout = t_u64_from_u32((t_u32)1000000UL);
    t_u64 zero = t_u64_from_u32(0U);

    os_is(t_os_wait(&word, 10U, timeout, &woken), T_OS_AGAIN);
    bool_is(woken, T_FALSE);
    woken = T_TRUE;
    os_is(t_os_wait(&word, 11U, timeout, &woken), T_OS_TIMEDOUT);
    bool_is(woken, T_FALSE);
    os_is(t_os_wait(&word, 10U, zero, &woken), T_OS_AGAIN);
    os_is(t_os_wait(&word, 11U, zero, &woken), T_OS_TIMEDOUT);
    os_is(t_os_notify(&word, 1U, &n), T_OS_OK);
    u32_is(n, 0U);
    os_is(t_os_notify(&word, 0U, &n), T_OS_OK);
    u32_is(n, 0U);
    os_is(t_os_notify(&word, (t_u32)0x80000000UL, &n), T_OS_ERR_RANGE);
    u32_is(n, 0U);
    os_is(t_os_be_wait(&word, 10U, timeout), T_OS_AGAIN);
    os_is(t_os_be_notify(&word, 1U).st, T_OS_OK);
    u32_is(word, 11U);
}

static void test_time_without_os(t_os_backend_t kind)
{
    volatile t_u32 word = 11U;
    t_u32 n = 7U;
    t_bool woken = T_TRUE;
    t_u64 zero = t_u64_from_u32(0U);
    t_u64 mono = t_u64_from_u32(13U);
    t_u64 real = mono;

    if (kind == T_OS_BACKEND_UART) {
        u32_is((t_u32)t_os_clock_unit(), (t_u32)T_OS_UNIT_TICKS);
        os_is(t_os_clock_mono(&mono), T_OS_OK);
        os_is(t_os_clock_real(&real), T_OS_OK);
        u32_is(t_u64_hi(mono), 0U);
        u32_is(t_u64_hi(real), 0U);
    } else {
        u32_is((t_u32)t_os_clock_unit(), (t_u32)T_OS_UNIT_NONE);
        os_is(t_os_clock_mono(&mono), T_OS_UNSUPPORTED);
        os_is(t_os_clock_real(&real), T_OS_UNSUPPORTED);
        u32_is(t_u64_lo(mono), 13U);
        u32_is(t_u64_lo(real), 13U);
    }
    os_is(t_os_sleep(zero), T_OS_UNSUPPORTED);
    os_is(t_os_wait(&word, 11U, zero, &woken), T_OS_UNSUPPORTED);
    bool_is(woken, T_FALSE);
    os_is(t_os_notify(&word, 1U, &n), T_OS_UNSUPPORTED);
    u32_is(n, 0U);
}

static void test_time_args(void)
{
    volatile t_u32 word = 11U;
    t_u32 n = 7U;
    t_bool woken = T_TRUE;
    t_u64 zero = t_u64_from_u32(0U);

    os_is(t_os_clock_mono(NULL), T_OS_ERR_ARG);
    os_is(t_os_clock_real(NULL), T_OS_ERR_ARG);
    os_is(t_os_wait(NULL, 11U, zero, &woken), T_OS_ERR_ARG);
    bool_is(woken, T_FALSE);
    os_is(t_os_wait(&word, 11U, zero, NULL), T_OS_ERR_ARG);
    os_is(t_os_notify(NULL, 1U, &n), T_OS_ERR_ARG);
    u32_is(n, 0U);
    os_is(t_os_notify(&word, 1U, NULL), T_OS_ERR_ARG);
    n = 7U;
    os_is(t_os_notify(&word, (t_u32)0x80000000UL, &n), T_OS_ERR_RANGE);
    u32_is(n, 0U);
}

/* Signal flags (CP 7.15): the take protocol and the argument checks, the
 * same on every backend. */
static void test_flags(void)
{
    volatile t_u32 flag = 0U;
    t_bool set = T_TRUE;

    os_is(t_os_flag_take(&flag, &set), T_OS_OK);
    bool_is(set, T_FALSE);
    flag = 1U;
    os_is(t_os_flag_take(&flag, &set), T_OS_OK);
    bool_is(set, T_TRUE);
    u32_is(flag, 0U);
    os_is(t_os_flag_take(&flag, &set), T_OS_OK);
    bool_is(set, T_FALSE);
    set = T_TRUE;
    os_is(t_os_flag_take(NULL, &set), T_OS_ERR_ARG);
    bool_is(set, T_FALSE);
    flag = 1U;
    os_is(t_os_flag_take(&flag, NULL), T_OS_ERR_ARG);
    u32_is(flag, 1U);
    os_is(t_os_signal_watch(T_OS_SIG_PIPE, &flag), T_OS_ERR_ARG);
    os_is(t_os_signal_watch(T_OS_SIG_USR1, NULL), T_OS_ERR_ARG);
    os_is(t_os_signal_watch(bad_signal(7U), &flag), T_OS_ERR_ARG);
    os_is(t_os_signal_unwatch(bad_signal(7U)), T_OS_ERR_ARG);
    os_is(t_os_signal_ignore(bad_signal(7U)), T_OS_ERR_ARG);
    os_is(t_os_raise(bad_signal(7U)), T_OS_ERR_ARG);
}

/* The flag word of each signal that can be watched. */
static volatile t_u32 g_sig_flag[6];

/* POSIX: each watched signal sets its own flag exactly once, two raises
 * before a take coalesce, unwatch restores the default (only its status is
 * checked: raising the signal then would end the test), and with PIPE
 * ignored a write to a pipe with no reader fails instead of ending it. */
static void test_signals_posix(t_os_t *os)
{
    static const t_os_signal_t watched[6] = {
        T_OS_SIG_INT, T_OS_SIG_TERM, T_OS_SIG_HUP, T_OS_SIG_USR1, T_OS_SIG_USR2, T_OS_SIG_ALRM
    };
    t_bool set = T_FALSE;
    t_u32 i;
    t_u32 j;
    t_u32 others;
    t_u32 done = 9U;
    t_u8 buf[2];
    t_os_be_flag_t flag;
    t_os_be_pipe_t pipe;
    t_os_fd_t rd = 0U;
    t_os_fd_t wr = 0U;

    for (i = 0U; i < 6U; ++i) {
        g_sig_flag[i] = 0U;
        os_is(t_os_signal_watch(watched[i], &g_sig_flag[i]), T_OS_OK);
    }
    for (i = 0U; i < 6U; ++i) {
        os_is(t_os_raise(watched[i]), T_OS_OK);
        others = 0U;
        for (j = 0U; j < 6U; ++j) {
            if ((j != i) && (g_sig_flag[j] != 0U)) {
                others = others + 1U;
            }
        }
        u32_is(others, 0U);
        os_is(t_os_flag_take(&g_sig_flag[i], &set), T_OS_OK);
        bool_is(set, T_TRUE);
        os_is(t_os_flag_take(&g_sig_flag[i], &set), T_OS_OK);
        bool_is(set, T_FALSE);
    }
    os_is(t_os_raise(T_OS_SIG_USR1), T_OS_OK);
    os_is(t_os_raise(T_OS_SIG_USR1), T_OS_OK);
    os_is(t_os_flag_take(&g_sig_flag[3], &set), T_OS_OK);
    bool_is(set, T_TRUE);
    os_is(t_os_flag_take(&g_sig_flag[3], &set), T_OS_OK);
    bool_is(set, T_FALSE);
    os_is(t_os_be_raise(4U), T_OS_OK);
    u32_is(g_sig_flag[4], 1U);
    g_sig_flag[4] = 0U;
    for (i = 0U; i < 6U; ++i) {
        os_is(t_os_signal_unwatch(watched[i]), T_OS_OK);
    }
    /* An ignored signal is dropped: a watch it replaced sets nothing. */
    os_is(t_os_signal_watch(T_OS_SIG_USR2, &g_sig_flag[4]), T_OS_OK);
    os_is(t_os_signal_ignore(T_OS_SIG_USR2), T_OS_OK);
    os_is(t_os_raise(T_OS_SIG_USR2), T_OS_OK);
    u32_is(g_sig_flag[4], 0U);
    os_is(t_os_signal_unwatch(T_OS_SIG_USR2), T_OS_OK);
    /* The backend directly: a watch, then the default again. */
    flag.word = &g_sig_flag[4];
    os_is(t_os_be_signal(4U, T_OS_BE_SIG_WATCH, flag), T_OS_OK);
    os_is(t_os_be_raise(4U), T_OS_OK);
    u32_is(g_sig_flag[4], 1U);
    g_sig_flag[4] = 0U;
    flag.word = NULL;
    os_is(t_os_be_signal(4U, T_OS_BE_SIG_DEFAULT, flag), T_OS_OK);
    pipe = t_os_be_pipe();
    os_is(pipe.st, T_OS_OK);
    u32_is((pipe.rd != pipe.wr) ? 1U : 0U, 1U);
    os_is(t_os_be_close(pipe.rd), T_OS_OK);
    os_is(t_os_be_close(pipe.wr), T_OS_OK);
    os_is(t_os_signal_ignore(T_OS_SIG_PIPE), T_OS_OK);
    os_is(t_os_raise(T_OS_SIG_PIPE), T_OS_OK);
    os_is(t_os_pipe(os, &rd, &rd), T_OS_ERR_ARG);
    os_is(t_os_pipe(NULL, &rd, &wr), T_OS_ERR_ARG);
    os_is(t_os_pipe(os, &rd, &wr), T_OS_OK);
    u32_is((rd != wr) ? 1U : 0U, 1U);
    /* The ends keep their modes; data crosses the pipe. */
    buf[0] = 0x70U;
    buf[1] = 0x71U;
    os_is(t_os_read(os, wr, buf, 1U, &done), T_OS_ERR_MODE);
    os_is(t_os_write(os, rd, buf, 1U, &done), T_OS_ERR_MODE);
    os_is(t_os_write(os, wr, buf, 2U, &done), T_OS_OK);
    u32_is(done, 2U);
    buf[0] = 0U;
    buf[1] = 0U;
    os_is(t_os_read(os, rd, buf, 2U, &done), T_OS_OK);
    u32_is(done, 2U);
    u32_is((t_u32)buf[1], 0x71U);
    os_is(t_os_close(os, rd), T_OS_OK);
    os_is(t_os_write(os, wr, buf, 1U, &done), T_OS_ERR_IO);
    u32_is(done, 0U);
    os_is(t_os_close(os, wr), T_OS_OK);
    os_is(t_os_signal_unwatch(T_OS_SIG_PIPE), T_OS_OK);
}

/* UART and none: no signals and no pipes; flag_take still works. */
static void test_signals_without_os(void)
{
    volatile t_u32 flag = 0U;
    t_os_be_flag_t f;
    t_os_t os;
    t_os_fd_t rd = 5U;
    t_os_fd_t wr = 6U;

    os_is(t_os_signal_watch(T_OS_SIG_INT, &flag), T_OS_UNSUPPORTED);
    os_is(t_os_signal_unwatch(T_OS_SIG_INT), T_OS_UNSUPPORTED);
    os_is(t_os_signal_ignore(T_OS_SIG_PIPE), T_OS_UNSUPPORTED);
    os_is(t_os_raise(T_OS_SIG_USR1), T_OS_UNSUPPORTED);
    f.word = &flag;
    os_is(t_os_be_signal(0U, T_OS_BE_SIG_WATCH, f), T_OS_UNSUPPORTED);
    os_is(t_os_be_raise(0U), T_OS_UNSUPPORTED);
    os_is(t_os_be_pipe().st, T_OS_UNSUPPORTED);
    os_is(t_os_init(&os), T_OS_OK);
    os_is(t_os_pipe(&os, &rd, &wr), T_OS_UNSUPPORTED);
    u32_is(rd, 5U);
    u32_is(wr, 6U);
    u32_is(flag, 0U);
}

/* Operands of the FP environment checks (CP 7.16): run-time values, so
 * no quotient is folded at build time in the default mode. */
static volatile double g_fp_one = 1.0;
static volatile double g_fp_three = 3.0;
static volatile double g_fp_four = 4.0;
/* DBL_MIN, the smallest normal double. */
static volatile double g_fp_min = 2.2250738585072014e-308;

/* 1U when a and b have the same bits (no float ==). */
static t_u32 fp_same(double a, double b)
{
    /* SAFETY: read-only byte views of two local doubles; t_u8 (unsigned
     * char) may read any object (C90 6.3). */
    const t_u8 *pa = (const t_u8 *)&a;
    const t_u8 *pb = (const t_u8 *)&b;
    t_u32 i;
    t_u32 same = 1U;

    for (i = 0U; i < (t_u32)sizeof(double); ++i) {
        if (pa[i] != pb[i]) {
            same = 0U;
        }
    }
    return same;
}

/* Refusals on every backend, before any backend runs (CP 7.16). */
static void test_fp_args(void)
{
    os_is(t_os_fp_round_get(NULL), T_OS_ERR_ARG);
    os_is(t_os_fp_round_set(bad_round(4U)), T_OS_ERR_ARG);
    os_is(t_os_fp_flags_get(NULL), T_OS_ERR_ARG);
    os_is(t_os_fp_flags_clear(32U), T_OS_ERR_ARG);
    os_is(t_os_fp_flags_clear(0xFFFFFFFFU), T_OS_ERR_ARG);
    os_is(t_os_fp_ftz_set(2), T_OS_ERR_ARG);
}

/* POSIX (CP 7.16): each mode round-trips through set and get; 1/3 and -1/3
 * round up above down, nearest and toward zero agree with the right
 * direction; 1/3 raises inexact, a mode change keeps it and flags_clear
 * clears it; a clear of one flag keeps another; flush-to-zero where the CPU
 * has it; the mode and flags are restored before return. */
static void test_fp_posix(void)
{
    static const t_os_fp_round_t modes[4] = {
        T_OS_FP_NEAREST, T_OS_FP_DOWN, T_OS_FP_UP, T_OS_FP_ZERO
    };
    double q[4];
    double nq[4];
    double tiny;
    t_os_fp_round_t got = T_OS_FP_ZERO;
    t_u32 flags = 99U;
    t_u32 i;
    t_os_status_t st;

    os_is(t_os_fp_round_get(&got), T_OS_OK);
    u32_is((t_u32)got, (t_u32)T_OS_FP_NEAREST);
    for (i = 0U; i < 4U; ++i) {
        os_is(t_os_fp_round_set(modes[i]), T_OS_OK);
        got = modes[(i + 1U) & 3U];
        os_is(t_os_fp_round_get(&got), T_OS_OK);
        u32_is((t_u32)got, (t_u32)modes[i]);
        q[i] = t_f64_div(g_fp_one, g_fp_three);
        nq[i] = t_f64_div(-g_fp_one, g_fp_three);
    }
    os_is(t_os_fp_round_set(T_OS_FP_NEAREST), T_OS_OK);
    u32_is((q[2] > q[1]) ? 1U : 0U, 1U);
    u32_is((nq[2] > nq[1]) ? 1U : 0U, 1U);
    u32_is(fp_same(q[0], q[1]), 1U);
    u32_is(fp_same(q[3], q[1]), 1U);
    u32_is(fp_same(nq[0], nq[2]), 1U);
    u32_is(fp_same(nq[3], nq[2]), 1U);
    os_is(t_os_fp_flags_clear((t_u32)T_OS_FP_ALL), T_OS_OK);
    os_is(t_os_fp_flags_get(&flags), T_OS_OK);
    u32_is(flags, 0U);
    q[0] = t_f64_div(g_fp_one, g_fp_three);
    os_is(t_os_fp_flags_get(&flags), T_OS_OK);
    u32_is(flags, (t_u32)T_OS_FP_INEXACT);
    /* A mode change keeps the raised flags. */
    os_is(t_os_fp_round_set(T_OS_FP_UP), T_OS_OK);
    os_is(t_os_fp_flags_get(&flags), T_OS_OK);
    u32_is(flags, (t_u32)T_OS_FP_INEXACT);
    os_is(t_os_fp_round_set(T_OS_FP_NEAREST), T_OS_OK);
    os_is(t_os_fp_flags_clear((t_u32)T_OS_FP_INEXACT), T_OS_OK);
    os_is(t_os_fp_flags_get(&flags), T_OS_OK);
    u32_is(flags, 0U);
    /* DBL_MIN / 3 is subnormal and inexact: underflow and inexact. A clear
     * of one flag keeps the other. */
    tiny = t_f64_div(g_fp_min, g_fp_three);
    os_is(t_os_fp_flags_get(&flags), T_OS_OK);
    u32_is(flags, (t_u32)T_OS_FP_INEXACT | (t_u32)T_OS_FP_UNDERFLOW);
    os_is(t_os_fp_flags_clear((t_u32)T_OS_FP_INEXACT), T_OS_OK);
    os_is(t_os_fp_flags_get(&flags), T_OS_OK);
    u32_is(flags, (t_u32)T_OS_FP_UNDERFLOW);
    os_is(t_os_fp_flags_clear((t_u32)T_OS_FP_UNDERFLOW), T_OS_OK);
    os_is(t_os_fp_flags_get(&flags), T_OS_OK);
    u32_is(flags, 0U);
    st = t_os_fp_ftz_set(T_TRUE);
    u32_is(((st == T_OS_OK) || (st == T_OS_UNSUPPORTED)) ? 1U : 0U, 1U);
    if (st == T_OS_OK) {
        tiny = t_f64_div(g_fp_min, g_fp_four);
        u32_is(fp_same(tiny, 0.0), 1U);
        os_is(t_os_fp_ftz_set(T_FALSE), T_OS_OK);
    }
    tiny = t_f64_div(g_fp_min, g_fp_four);
    u32_is(((tiny > 0.0) && (tiny < g_fp_min)) ? 1U : 0U, 1U);
    os_is(t_os_fp_flags_clear((t_u32)T_OS_FP_ALL), T_OS_OK);
    /* The backend directly: field index 1 is down; an empty clear and
     * flush-to-zero off are no-ops. */
    os_is(t_os_be_fp_round_set(1U), T_OS_OK);
    os_is(t_os_fp_round_get(&got), T_OS_OK);
    u32_is((t_u32)got, (t_u32)T_OS_FP_DOWN);
    os_is(t_os_be_fp_round_set(0U), T_OS_OK);
    os_is(t_os_be_fp_flags_clear(0U), T_OS_OK);
    st = t_os_be_fp_ftz_set(T_FALSE);
    u32_is(((st == T_OS_OK) || (st == T_OS_UNSUPPORTED)) ? 1U : 0U, 1U);
    os_is(t_os_fp_round_get(&got), T_OS_OK);
    u32_is((t_u32)got, (t_u32)T_OS_FP_NEAREST);
}

/* UART and none (CP 7.16): no FP environment; outputs are untouched. */
static void test_fp_without_os(void)
{
    t_os_fp_round_t got = T_OS_FP_ZERO;
    t_u32 flags = 99U;

    os_is(t_os_fp_round_get(&got), T_OS_UNSUPPORTED);
    os_is(t_os_fp_round_set(T_OS_FP_UP), T_OS_UNSUPPORTED);
    os_is(t_os_fp_flags_get(&flags), T_OS_UNSUPPORTED);
    os_is(t_os_fp_flags_clear((t_u32)T_OS_FP_INEXACT), T_OS_UNSUPPORTED);
    os_is(t_os_fp_ftz_set(T_TRUE), T_OS_UNSUPPORTED);
    os_is(t_os_be_fp_round_get().st, T_OS_UNSUPPORTED);
    os_is(t_os_be_fp_flags_get().st, T_OS_UNSUPPORTED);
    os_is(t_os_be_fp_round_set(1U), T_OS_UNSUPPORTED);
    os_is(t_os_be_fp_flags_clear(0U), T_OS_UNSUPPORTED);
    os_is(t_os_be_fp_ftz_set(T_FALSE), T_OS_UNSUPPORTED);
    u32_is((t_u32)got, (t_u32)T_OS_FP_ZERO);
    u32_is(flags, 99U);
}

/* Sockets (CP 7.17). */
static const t_u8 g_ping[4] = {112U, 105U, 110U, 103U};  /* "ping" */
static const t_u8 g_dgram[5] = {100U, 103U, 114U, 97U, 109U};  /* "dgram" */
/* First ports tried for the loopback tests (TCP, UDP; above a 16-bit
 * int's range, so not enum constants), and how many. */
static const t_u16 OS_TCP_PORT = 41000U;
static const t_u16 OS_UDP_PORT = 41500U;
enum { OS_PORT_TRIES = 256 };

/* 127.0.0.1:port. */
static t_os_addr_t loop4(t_u16 port)
{
    t_os_addr_t a;

    os_is(t_os_addr_v4(127U, 0U, 0U, 1U, port, &a), T_OS_OK);
    return a;
}

/* 1 when a is 127.0.0.1 (IPv4, port not compared). */
static t_u32 is_loop4(const t_os_addr_t *a)
{
    return ((a->family == T_OS_INET4) && (a->ip[0] == 127U) && (a->ip[1] == 0U) &&
            (a->ip[2] == 0U) && (a->ip[3] == 1U) && (a->ip[4] == 0U))
               ? 1U
               : 0U;
}

/* 1 when got[0 .. n-1] equals want[0 .. n-1]. */
static t_u32 same_bytes(const t_u8 *got, const t_u8 *want, t_u32 n)
{
    t_u32 i;
    t_u32 same = 1U;

    for (i = 0U; i < n; ++i) {
        if (got[i] != want[i]) {
            same = 0U;
        }
    }
    return same;
}

/* Bind fd to 127.0.0.1 at the first free port from *port on (ADDRINUSE,
 * from another run on the same loopback, moves on); *port is the bound one. */
static t_os_status_t bind_free(const t_os_t *os, t_os_fd_t fd, t_u16 *port)
{
    t_os_status_t st = T_OS_ADDRINUSE;
    t_u32 k;

    for (k = 0U; (k < (t_u32)OS_PORT_TRIES) && (st == T_OS_ADDRINUSE); ++k) {
        t_os_addr_t a = loop4(*port);
        st = t_os_sock_bind(os, fd, &a);
        if (st == T_OS_ADDRINUSE) {
            *port = (t_u16)((t_u32)*port + 1U);
        }
    }
    return st;
}

/* Wait up to 5 s until fd is ready for events; its revents (one entry). */
static t_u32 poll_one(const t_os_t *os, t_os_fd_t fd, t_u32 events)
{
    t_os_pollfd_t p;
    t_u32 ready = 0U;

    p.fd = fd;
    p.events = events;
    p.revents = 0U;
    os_is(t_os_poll(os, &p, 1U, t_u64_mul_32x32(5U, 1000000000U), &ready), T_OS_OK);
    u32_is(ready, 1U);
    return p.revents;
}

/* Addresses and their kernel layout are C only: the same on every backend. */
static void test_addr(void)
{
    static const t_u16 w6[8] = {0U, 0U, 0U, 0U, 0U, 0U, 0U, 1U};
    t_os_addr_t a;
    t_os_addr_t b;
    t_os_sockaddr_t k;
    t_u32 len = 0U;

    os_is(t_os_addr_v4(127U, 0U, 0U, 1U, 8080U, &a), T_OS_OK);
    u32_is(is_loop4(&a), 1U);
    u32_is((t_u32)a.port, 8080U);
    os_is(t_os_addr_v4(1U, 2U, 3U, 4U, 5U, NULL), T_OS_ERR_ARG);
    os_is(t_os_addr_pack(&a, &k, &len), T_OS_OK);
    u32_is(len, (t_u32)T_OS_SOCKADDR_V4);
    u32_is((t_u32)k.family, (t_u32)T_OS_AF_INET);
    u32_is(((t_u32)k.port[0] << 8U) | (t_u32)k.port[1], 8080U);
    u32_is(((k.rest[0] == 127U) && (k.rest[3] == 1U) && (k.rest[4] == 0U) && (k.rest[11] == 0U))
               ? 1U
               : 0U,
           1U);
    os_is(t_os_addr_unpack(&k, len, &b), T_OS_OK);
    u32_is(((is_loop4(&b) == 1U) && (b.port == a.port)) ? 1U : 0U, 1U);
    os_is(t_os_addr_unpack(&k, len - 1U, &b), T_OS_ERR_ARG);
    os_is(t_os_addr_v6(w6, 443U, &a), T_OS_OK);
    u32_is(((a.family == T_OS_INET6) && (a.ip[0] == 0U) && (a.ip[14] == 0U) && (a.ip[15] == 1U))
               ? 1U
               : 0U,
           1U);
    os_is(t_os_addr_v6(NULL, 443U, &a), T_OS_ERR_ARG);
    os_is(t_os_addr_v6(w6, 443U, NULL), T_OS_ERR_ARG);
    os_is(t_os_addr_pack(&a, &k, &len), T_OS_OK);
    u32_is(len, (t_u32)T_OS_SOCKADDR_V6);
    u32_is((t_u32)k.family, (t_u32)T_OS_AF_INET6);
    u32_is(((k.rest[0] == 0U) && (k.rest[19] == 1U) && (k.rest[20] == 0U)) ? 1U : 0U, 1U);
    os_is(t_os_addr_unpack(&k, len, &b), T_OS_OK);
    u32_is(((b.family == T_OS_INET6) && (b.port == 443U) && (b.ip[15] == 1U)) ? 1U : 0U, 1U);
    os_is(t_os_addr_unpack(&k, (t_u32)T_OS_SOCKADDR_V4, &b), T_OS_ERR_ARG);
    k.family = 1U;
    os_is(t_os_addr_unpack(&k, len, &b), T_OS_ERR_ARG);
    os_is(t_os_addr_unpack(NULL, len, &b), T_OS_ERR_ARG);
    os_is(t_os_addr_pack(NULL, &k, &len), T_OS_ERR_ARG);
    os_is(t_os_addr_pack(&a, NULL, &len), T_OS_ERR_ARG);
    a.family = bad_family(5U);
    os_is(t_os_addr_pack(&a, &k, &len), T_OS_ERR_ARG);
}

/* Socket and poll refusals that precede the backend: every backend. */
static void test_sock_args(t_os_t *os)
{
    static const t_u32 closed_handle = 0x7F0U;
    t_os_addr_t a = loop4(9U);
    t_os_addr_t bad = loop4(9U);
    t_os_fd_t fd = 77U;
    t_u32 done = 9U;
    t_u8 b[4];
    t_os_status_t code = T_OS_ERR_BROKEN_PIPE;
    t_os_pollfd_t p[T_OS_POLL_MAX + 1];
    t_u32 ready = 9U;
    t_u32 k;

    bad.family = bad_family(5U);
    os_is(t_os_sock_open(NULL, T_OS_INET4, T_OS_TCP, &fd), T_OS_ERR_ARG);
    os_is(t_os_sock_open(os, bad_family(5U), T_OS_TCP, &fd), T_OS_ERR_ARG);
    os_is(t_os_sock_open(os, T_OS_INET4, bad_socktype(3U), &fd), T_OS_ERR_ARG);
    os_is(t_os_sock_open(os, T_OS_INET6, T_OS_UDP, NULL), T_OS_ERR_ARG);
    u32_is(fd, 77U);
    os_is(t_os_sock_bind(os, T_OS_STDOUT, &a), T_OS_ERR_MODE);
    os_is(t_os_sock_bind(os, closed_handle, &a), T_OS_ERR_BADF);
    os_is(t_os_sock_bind(os, T_OS_STDOUT, NULL), T_OS_ERR_ARG);
    os_is(t_os_sock_bind(os, T_OS_STDOUT, &bad), T_OS_ERR_ARG);
    os_is(t_os_sock_bind(NULL, T_OS_STDOUT, &a), T_OS_ERR_ARG);
    os_is(t_os_sock_listen(os, T_OS_STDOUT, 0U), T_OS_ERR_ARG);
    os_is(t_os_sock_listen(os, T_OS_STDOUT, (t_u32)T_OS_BACKLOG_MAX + 1U), T_OS_ERR_ARG);
    os_is(t_os_sock_listen(os, T_OS_STDOUT, 4U), T_OS_ERR_MODE);
    os_is(t_os_sock_accept(os, T_OS_STDOUT, NULL, NULL), T_OS_ERR_ARG);
    os_is(t_os_sock_accept(os, T_OS_STDOUT, &fd, NULL), T_OS_ERR_MODE);
    os_is(t_os_sock_accept(NULL, T_OS_STDOUT, &fd, &a), T_OS_ERR_ARG);
    os_is(t_os_sock_connect(os, T_OS_STDIN, &a), T_OS_ERR_MODE);
    os_is(t_os_sock_connect(os, T_OS_STDIN, &bad), T_OS_ERR_ARG);
    os_is(t_os_sock_send(os, T_OS_STDOUT, NULL, 1U, NULL, &done), T_OS_ERR_ARG);
    u32_is(done, 0U);
    os_is(t_os_sock_send(os, T_OS_STDOUT, g_ping, 4U, NULL, NULL), T_OS_ERR_ARG);
    os_is(t_os_sock_send(os, T_OS_STDOUT, g_ping, 4U, &bad, &done), T_OS_ERR_ARG);
    os_is(t_os_sock_send(os, T_OS_STDOUT, g_ping, 4U, NULL, &done), T_OS_ERR_MODE);
    os_is(t_os_sock_recv(os, T_OS_STDIN, NULL, 4U, NULL, &done), T_OS_ERR_ARG);
    os_is(t_os_sock_recv(os, T_OS_STDIN, b, 4U, &a, NULL), T_OS_ERR_ARG);
    os_is(t_os_sock_recv(os, T_OS_STDIN, b, 4U, &a, &done), T_OS_ERR_MODE);
    u32_is(done, 0U);
    os_is(t_os_sock_shutdown(os, T_OS_STDOUT, bad_shut(3U)), T_OS_ERR_ARG);
    os_is(t_os_sock_shutdown(os, T_OS_STDOUT, T_OS_SHUT_RD), T_OS_ERR_MODE);
    os_is(t_os_sock_nonblock(os, T_OS_STDOUT, 2), T_OS_ERR_ARG);
    os_is(t_os_sock_nonblock(os, T_OS_STDOUT, T_TRUE), T_OS_ERR_MODE);
    os_is(t_os_sock_error(os, T_OS_STDOUT, NULL), T_OS_ERR_ARG);
    os_is(t_os_sock_error(os, T_OS_STDOUT, &code), T_OS_ERR_MODE);
    os_is(code, T_OS_ERR_BROKEN_PIPE);
    p[0].fd = T_OS_STDOUT;
    p[0].events = (t_u32)T_OS_POLL_OUT;
    p[0].revents = 9U;
    os_is(t_os_poll(NULL, p, 1U, t_u64_from_u32(0U), &ready), T_OS_ERR_ARG);
    os_is(t_os_poll(os, p, 1U, t_u64_from_u32(0U), NULL), T_OS_ERR_ARG);
    os_is(t_os_poll(os, NULL, 1U, t_u64_from_u32(0U), &ready), T_OS_ERR_ARG);
    /* An n above the limit is ERR_ARG on every backend, and set stays as it
     * is; n is never used to reach memory, so any value is refused. */
    for (k = 0U; k <= (t_u32)T_OS_POLL_MAX; ++k) {
        p[k].fd = T_OS_STDOUT;
        p[k].events = (t_u32)T_OS_POLL_OUT;
        p[k].revents = 9U;
    }
    ready = 9U;
    os_is(t_os_poll(os, p, (t_u32)T_OS_POLL_MAX + 1U, t_u64_from_u32(0U), &ready), T_OS_ERR_ARG);
    u32_is(ready, 0U);
    os_is(t_os_poll(os, p, (t_u32)0xFFFFFFFFUL, t_u64_from_u32(0U), &ready), T_OS_ERR_ARG);
    for (k = 0U; k <= (t_u32)T_OS_POLL_MAX; ++k) {
        u32_is(p[k].revents, 9U);
    }
    /* Every other failure clears them, the last entry's fault included. */
    p[T_OS_POLL_MAX - 1].fd = closed_handle;
    os_is(t_os_poll(os, p, (t_u32)T_OS_POLL_MAX, t_u64_from_u32(0U), &ready), T_OS_ERR_BADF);
    for (k = 0U; k < (t_u32)T_OS_POLL_MAX; ++k) {
        u32_is(p[k].revents, 0U);
    }
    p[0].events = (t_u32)T_OS_POLL_ERR;
    os_is(t_os_poll(os, p, 1U, t_u64_from_u32(0U), &ready), T_OS_ERR_ARG);
    p[0].fd = closed_handle;
    p[0].events = (t_u32)T_OS_POLL_IN;
    p[0].revents = 9U;
    os_is(t_os_poll(os, p, 1U, t_u64_from_u32(0U), &ready), T_OS_ERR_BADF);
    u32_is(ready, 0U);
    u32_is(p[0].revents, 0U);
}

/* posix: a single-process TCP echo over 127.0.0.1 with nonblocking connect,
 * accept, poll, send and recv; ADDRINUSE; PIPE after shutting down
 * sending; CONNREFUSED from a port bound with no listener, blocking and
 * nonblocking. */
static void test_tcp_posix(t_os_t *os)
{
    t_os_fd_t lis = 0U;
    t_os_fd_t hold = 0U;
    t_os_fd_t cli = 0U;
    t_os_fd_t srv = 0U;
    t_os_fd_t ref = 0U;
    t_u16 port = (t_u16)OS_TCP_PORT;
    t_u16 closed = 0U;
    t_os_addr_t a;
    t_os_addr_t peer;
    t_u8 buf[8];
    t_u32 done = 0U;
    t_os_status_t st;
    t_os_status_t code = T_OS_ERR_BROKEN_PIPE;

    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_TCP, &lis), T_OS_OK);
    os_is(bind_free(os, lis, &port), T_OS_OK);
    os_is(t_os_sock_listen(os, lis, 4U), T_OS_OK);
    a = loop4(port);
    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_TCP, &hold), T_OS_OK);
    os_is(t_os_sock_bind(os, hold, &a), T_OS_ADDRINUSE);
    closed = (t_u16)((t_u32)port + 1U);
    os_is(bind_free(os, hold, &closed), T_OS_OK);

    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_TCP, &cli), T_OS_OK);
    os_is(t_os_sock_nonblock(os, cli, T_TRUE), T_OS_OK);
    st = t_os_sock_connect(os, cli, &a);
    u32_is(((st == T_OS_OK) || (st == T_OS_WOULDBLOCK)) ? 1U : 0U, 1U);
    u32_is(poll_one(os, cli, (t_u32)T_OS_POLL_OUT) & (t_u32)T_OS_POLL_OUT, (t_u32)T_OS_POLL_OUT);
    os_is(t_os_sock_error(os, cli, &code), T_OS_OK);
    os_is(code, T_OS_OK);
    u32_is(poll_one(os, lis, (t_u32)T_OS_POLL_IN), (t_u32)T_OS_POLL_IN);
    os_is(t_os_sock_accept(os, lis, &srv, &peer), T_OS_OK);
    u32_is(is_loop4(&peer), 1U);
    os_is(t_os_sock_recv(os, cli, buf, 8U, NULL, &done), T_OS_WOULDBLOCK);
    os_is(t_os_sock_send(os, cli, g_ping, 4U, NULL, &done), T_OS_OK);
    u32_is(done, 4U);
    u32_is(poll_one(os, srv, (t_u32)T_OS_POLL_IN), (t_u32)T_OS_POLL_IN);
    os_is(t_os_sock_recv(os, srv, buf, 8U, &peer, &done), T_OS_OK);
    u32_is(done, 4U);
    u32_is(same_bytes(buf, g_ping, 4U), 1U);
    os_is(t_os_sock_send(os, srv, buf, done, NULL, &done), T_OS_OK);
    u32_is(done, 4U);
    u32_is(poll_one(os, cli, (t_u32)T_OS_POLL_IN), (t_u32)T_OS_POLL_IN);
    os_is(t_os_sock_recv(os, cli, buf, 8U, NULL, &done), T_OS_OK);
    u32_is(done, 4U);
    u32_is(same_bytes(buf, g_ping, 4U), 1U);
    /* A socket is a handle: t_os_write and t_os_read work on it. */
    os_is(t_os_write(os, srv, g_ping, 4U, &done), T_OS_OK);
    u32_is(poll_one(os, cli, (t_u32)T_OS_POLL_IN), (t_u32)T_OS_POLL_IN);
    os_is(t_os_read(os, cli, buf, 8U, &done), T_OS_OK);
    u32_is(done, 4U);
    os_is(t_os_sock_shutdown(os, cli, T_OS_SHUT_WR), T_OS_OK);
    u32_is(poll_one(os, srv, (t_u32)T_OS_POLL_IN) & (t_u32)T_OS_POLL_IN, (t_u32)T_OS_POLL_IN);
    done = 9U;
    os_is(t_os_sock_recv(os, srv, buf, 8U, NULL, &done), T_OS_OK);
    u32_is(done, 0U);
    os_is(t_os_sock_send(os, cli, g_ping, 4U, NULL, &done), T_OS_ERR_BROKEN_PIPE);
    u32_is(done, 0U);
    /* The same by t_os_write: refused, and PIPE does not end the program. */
    done = 9U;
    os_is(t_os_write(os, cli, g_ping, 4U, &done), T_OS_ERR_IO);
    u32_is(done, 0U);
    os_is(t_os_close(os, cli), T_OS_OK);
    os_is(t_os_close(os, srv), T_OS_OK);

    a = loop4(closed);
    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_TCP, &ref), T_OS_OK);
    os_is(t_os_sock_connect(os, ref, &a), T_OS_CONNREFUSED);
    os_is(t_os_close(os, ref), T_OS_OK);
    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_TCP, &ref), T_OS_OK);
    os_is(t_os_sock_nonblock(os, ref, T_TRUE), T_OS_OK);
    st = t_os_sock_connect(os, ref, &a);
    if (st == T_OS_WOULDBLOCK) {
        u32_is((poll_one(os, ref, (t_u32)T_OS_POLL_OUT) != 0U) ? 1U : 0U, 1U);
        os_is(t_os_sock_error(os, ref, &st), T_OS_OK);
    }
    os_is(st, T_OS_CONNREFUSED);
    os_is(t_os_sock_error(os, ref, &code), T_OS_OK);
    os_is(code, T_OS_OK);
    os_is(t_os_sock_nonblock(os, ref, T_FALSE), T_OS_OK);
    os_is(t_os_close(os, ref), T_OS_OK);
    os_is(t_os_close(os, hold), T_OS_OK);
    os_is(t_os_close(os, lis), T_OS_OK);
}

/* posix: a UDP datagram to a bound socket and its echo to the sender's
 * address, then a poll that times out. */
static void test_udp_posix(t_os_t *os)
{
    t_os_fd_t u1 = 0U;
    t_os_fd_t u2 = 0U;
    t_u16 p1 = (t_u16)OS_UDP_PORT;
    t_u16 p2 = 0U;
    t_os_addr_t a1;
    t_os_addr_t from;
    t_os_pollfd_t p;
    t_u8 buf[8];
    t_u32 done = 0U;
    t_u32 ready = 9U;

    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_UDP, &u1), T_OS_OK);
    os_is(bind_free(os, u1, &p1), T_OS_OK);
    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_UDP, &u2), T_OS_OK);
    p2 = (t_u16)((t_u32)p1 + 1U);
    os_is(bind_free(os, u2, &p2), T_OS_OK);
    a1 = loop4(p1);
    os_is(t_os_sock_send(os, u2, g_dgram, 5U, &a1, &done), T_OS_OK);
    u32_is(done, 5U);
    u32_is(poll_one(os, u1, (t_u32)T_OS_POLL_IN), (t_u32)T_OS_POLL_IN);
    os_is(t_os_sock_recv(os, u1, buf, 8U, &from, &done), T_OS_OK);
    u32_is(done, 5U);
    u32_is(same_bytes(buf, g_dgram, 5U), 1U);
    u32_is(((is_loop4(&from) == 1U) && (from.port == p2)) ? 1U : 0U, 1U);
    os_is(t_os_sock_send(os, u1, buf, done, &from, &done), T_OS_OK);
    u32_is(done, 5U);
    u32_is(poll_one(os, u2, (t_u32)T_OS_POLL_IN), (t_u32)T_OS_POLL_IN);
    os_is(t_os_sock_recv(os, u2, buf, 8U, NULL, &done), T_OS_OK);
    u32_is(done, 5U);
    u32_is(same_bytes(buf, g_dgram, 5U), 1U);
    p.fd = u1;
    p.events = (t_u32)T_OS_POLL_IN;
    p.revents = 9U;
    os_is(t_os_poll(os, &p, 1U, t_u64_from_u32(1000000U), &ready), T_OS_OK);
    u32_is(ready, 0U);
    u32_is(p.revents, 0U);
    os_is(t_os_poll(os, NULL, 0U, t_u64_from_u32(1U), &ready), T_OS_OK);
    os_is(t_os_close(os, u2), T_OS_OK);
    os_is(t_os_close(os, u1), T_OS_OK);
}

/* uart and none: no sockets and no polling, through t_os and directly. */
static void test_sock_without_os(t_os_t *os)
{
    t_os_fd_t fd = 77U;
    t_os_addr_t a = loop4(9U);
    t_os_pollfd_t p;
    t_os_be_pollfd_t bp;
    t_u8 b[2];
    t_bytes_mut_t mv;
    t_u32 ready = 9U;

    os_is(t_os_sock_open(os, T_OS_INET4, T_OS_TCP, &fd), T_OS_UNSUPPORTED);
    u32_is(fd, 77U);
    p.fd = T_OS_STDOUT;
    p.events = (t_u32)T_OS_POLL_OUT;
    p.revents = 9U;
    os_is(t_os_poll(os, &p, 1U, t_u64_from_u32(0U), &ready), T_OS_UNSUPPORTED);
    u32_is(ready, 0U);
    u32_is(p.revents, 0U);
    mv.ptr = b;
    mv.len = 2U;
    bp.bfd = 1U;
    bp.events = (t_u32)T_OS_POLL_OUT;
    bp.revents = 9U;
    os_is(t_os_be_sock_open((t_u32)T_OS_INET4, (t_u32)T_OS_TCP).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_bind(3U, a), T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_listen(3U, 1U), T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_accept(3U).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_connect(3U, a), T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_send(3U, view_of("x", 1U), NULL).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_recv(3U, mv, T_TRUE).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_shutdown(3U, 0U), T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_nonblock(3U, T_TRUE), T_OS_UNSUPPORTED);
    os_is(t_os_be_sock_error(3U).st, T_OS_UNSUPPORTED);
    os_is(t_os_be_poll(&bp, 1U, 0).st, T_OS_UNSUPPORTED);
    u32_is(bp.revents, 0U);
}

/* Parent reads only after join. */
static t_mutex_t os_start_lock;
static t_u32 os_joined_flag = 0U;

static void *os_worker(void *arg)
{
    t_mutex_lock(&os_start_lock);
    t_mutex_unlock(&os_start_lock);
    os_joined_flag = 1U;
    return arg;
}

/* A wrong argument has the same answer on every backend (CP 9.13j). */
static void test_thread_args(void)
{
    const t_os_entry_t worker = { &os_worker };
    const t_os_entry_t no_entry = { NULL };
    t_os_thread_t th = { 0 };
    t_u32 mask[T_OS_MASK_WORDS] = { 0 };
    t_u32 words = (t_u32)T_OS_MASK_WORDS;

    os_is(t_os_thread_create(16384U, worker, NULL, NULL), T_OS_BAD_ARG);
    os_is(t_os_thread_create(16384U, no_entry, NULL, &th), T_OS_BAD_ARG);
    os_is(t_os_thread_create(16383U, worker, NULL, &th), T_OS_BAD_ARG);
    os_is(t_os_thread_join(NULL), T_OS_BAD_ARG);
    os_is(t_os_thread_join(&th), T_OS_BAD_ARG);
    os_is(t_os_thread_set_class(NULL, 0U, T_FALSE), T_OS_BAD_ARG);
    os_is(t_os_thread_set_class(&th, 0U, T_FALSE), T_OS_BAD_ARG);
    os_is(t_os_affinity_set(NULL, words), T_OS_BAD_ARG);
    os_is(t_os_affinity_set(mask, 0U), T_OS_BAD_ARG);
    os_is(t_os_affinity_set(mask, words + 1U), T_OS_BAD_ARG);
    os_is(t_os_affinity_set(mask, words), T_OS_BAD_ARG);
    os_is(t_os_affinity_get(NULL, words), T_OS_BAD_ARG);
    os_is(t_os_affinity_get(mask, 0U), T_OS_BAD_ARG);
    os_is(t_os_affinity_get(mask, words + 1U), T_OS_BAD_ARG);
    os_is(t_os_numa_node_cpus(0U, NULL, words), T_OS_BAD_ARG);
    os_is(t_os_numa_node_cpus(0U, mask, 0U), T_OS_BAD_ARG);
    os_is(t_os_numa_node_cpus(0U, mask, words + 1U), T_OS_BAD_ARG);
    os_is(t_os_numa_node_cpus(1024U, mask, words), T_OS_ERR_RANGE);
}

/* posix: USR2 to this process every 10 ms until the parent says stop. */
static t_u32 os_stop_flag = 0U;

static void *os_raiser(void *arg)
{
    t_u32 k;
    t_u32 stop = 0U;

    for (k = 0U; (k < 500U) && (stop == 0U); ++k) {
        (void)t_os_sleep(t_u64_from_u32((t_u32)10000000UL));
        (void)t_os_raise(T_OS_SIG_USR2);
        t_mutex_lock(&os_start_lock);
        stop = os_stop_flag;
        t_mutex_unlock(&os_start_lock);
    }
    return arg;
}

/* posix: a signal that arrives during the wait ends it with INTR, and *ready
 * and revents are 0 (CP 9.13j). The pipe is empty, so nothing else ends it. */
static void test_poll_interrupted(t_os_t *os)
{
    t_os_thread_t th = { 0 };
    const t_os_entry_t raiser = { &os_raiser };
    t_os_pollfd_t p;
    t_os_fd_t rd = 0U;
    t_os_fd_t wr = 0U;
    t_u32 ready = 9U;
    t_os_status_t st;

    if (t_mutex_init(&os_start_lock) != 0) {
        u32_is(0U, 1U);
        return;
    }
    os_is(t_os_pipe(os, &rd, &wr), T_OS_OK);
    os_is(t_os_signal_watch(T_OS_SIG_USR2, &g_sig_flag[4]), T_OS_OK);
    st = t_os_thread_create(1048576UL, raiser, NULL, &th);
    os_is(st, T_OS_OK);
    if (st == T_OS_OK) {
        p.fd = rd;
        p.events = (t_u32)T_OS_POLL_IN;
        p.revents = 9U;
        os_is(t_os_poll(os, &p, 1U, t_u64_mul_32x32(5U, 1000000000U), &ready), T_OS_INTR);
        u32_is(ready, 0U);
        u32_is(p.revents, 0U);
        t_mutex_lock(&os_start_lock);
        os_stop_flag = 1U;
        t_mutex_unlock(&os_start_lock);
        os_is(t_os_thread_join(&th), T_OS_OK);
    }
    os_is(t_os_signal_unwatch(T_OS_SIG_USR2), T_OS_OK);
    g_sig_flag[4] = 0U;
    os_is(t_os_close(os, rd), T_OS_OK);
    os_is(t_os_close(os, wr), T_OS_OK);
    t_mutex_destroy(&os_start_lock);
}

static void test_thread(void)
{
    t_os_thread_t th = { 0 };
    const t_os_entry_t worker = { &os_worker };
    t_os_status_t st;

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        t_u32 mask[T_OS_MASK_WORDS] = { 0 };

        os_is(t_os_be_create(1048576UL, worker, NULL, &th), T_OS_UNSUPPORTED);
        os_is(t_os_be_join(&th), T_OS_UNSUPPORTED);
        os_is(t_os_be_class(&th, 0U, T_FALSE), T_OS_UNSUPPORTED);
        os_is(t_os_be_pin(mask), T_OS_UNSUPPORTED);
        os_is(t_os_be_allowed(mask), T_OS_UNSUPPORTED);
        os_is(t_os_thread_create(1048576UL, worker, NULL, &th), T_OS_UNSUPPORTED);
        th.live = T_TRUE;
        os_is(t_os_thread_join(&th), T_OS_UNSUPPORTED);
        os_is(t_os_thread_set_class(&th, 0U, T_FALSE), T_OS_UNSUPPORTED);
        th.live = T_FALSE;
        return;
    }
    os_is(t_os_thread_result(&th, T_TRUE, T_OS_ERR_IO), T_OS_ERR_IO);
    os_is(t_os_thread_create(1U, worker, NULL, &th), T_OS_BAD_ARG);
    /* Hold the worker until class selection finishes. */
    if (t_mutex_init(&os_start_lock) != 0) {
        u32_is(0U, 1U);
        return;
    }
    t_mutex_lock(&os_start_lock);
    st = t_os_thread_create(1048576UL, worker, NULL, &th);
    os_is(st, T_OS_OK);
    if (st == T_OS_OK) {
        os_is(t_os_thread_create(1048576UL, worker, NULL, &th), T_OS_BAD_ARG);
        os_is(t_os_thread_set_class(&th, 100U, T_TRUE), T_OS_BAD_ARG);
        os_is(t_os_thread_set_class(&th, 1U, T_FALSE), T_OS_BAD_ARG);
        os_is(t_os_thread_set_class(&th, 0U, T_FALSE), T_OS_OK);
    }
    t_mutex_unlock(&os_start_lock);
    if (st == T_OS_OK) {
        st = t_os_thread_join(&th);
        os_is(st, T_OS_OK);
        if (st == T_OS_OK) {
            u32_is(os_joined_flag, 1U);
            os_is(t_os_thread_join(&th), T_OS_BAD_ARG);
        }
    }
    t_mutex_destroy(&os_start_lock);
}

static void test_pin(void)
{
    t_u32 initial[T_OS_MASK_WORDS] = { 0 };
    t_u32 one[T_OS_MASK_WORDS] = { 0 };
    t_u32 got[T_OS_MASK_WORDS] = { 0 };
    t_u32 words = (t_u32)T_OS_MASK_WORDS;
    t_u32 count = 0U;
    t_u32 i;
    t_os_status_t st = t_os_affinity_get(initial, words);

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        os_is(st, T_OS_UNSUPPORTED);
        os_is(t_os_cpu_count(&count), T_OS_UNSUPPORTED);
        one[0] = 1U;
        os_is(t_os_affinity_set(one, words), T_OS_UNSUPPORTED);
        return;
    }
    os_is(st, T_OS_OK);
    os_is(t_os_affinity_set(one, words), T_OS_BAD_ARG);
    os_is(t_os_affinity_set(one, words + 1U), T_OS_BAD_ARG);
    os_is(t_os_mask_bit(NULL, 1U, 0U, T_TRUE), T_OS_BAD_ARG);
    os_is(t_os_cpu_count(&count), T_OS_OK);
    u32_is(count, t_os_mask_count(initial, words));
    for (i = 0U; i < (words * 32U); ++i) {
        if (((initial[i / 32U] >> (i % 32U)) & 1U) != 0U) {
            os_is(t_os_mask_bit(one, words, i, T_TRUE), T_OS_OK);
            break;
        }
    }
    os_is(t_os_affinity_set(one, words), T_OS_OK);
    os_is(t_os_affinity_get(got, words), T_OS_OK);
    os_is(t_os_affinity_set(initial, words), T_OS_OK);
    for (i = 0U; i < words; ++i) {
        u32_is(got[i], one[i]);
    }
}

static void test_nodes(const t_os_t *os)
{
    t_u32 nodes[T_OS_MASK_WORDS] = { 0 };
    t_u32 online[T_OS_MASK_WORDS] = { 0 };
    t_u32 seen[T_OS_MASK_WORDS] = { 0 };
    t_u32 cpus[T_OS_MASK_WORDS] = { 0 };
    t_u32 words = (t_u32)T_OS_MASK_WORDS;
    t_u32 n = 0U;
    t_u32 i;
    t_u32 j;
    t_os_status_t st = t_os_numa_node_count(&n);

    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        os_is(st, T_OS_UNSUPPORTED);
        os_is(t_os_numa_node_cpus(0U, cpus, words), T_OS_UNSUPPORTED);
        os_is(t_os_numa_node_cpus(1024U, cpus, words), T_OS_ERR_RANGE);
        return;
    }
    if (st == T_OS_UNSUPPORTED) {
        static const char reason[] = "SKIP NUMA: sysfs node topology unavailable\n";
        t_u32 done = 0U;
        t_u32 len = (t_u32)sizeof(reason) - 1U;

        /* SAFETY: read-only character representation of the literal. */
        os_is(t_os_write(os, T_OS_STDERR, (const t_u8 *)reason, len, &done), T_OS_OK);
        u32_is(done, len);
        return;
    }
    os_is(st, T_OS_OK);
    os_is(t_os_online_mask(T_TRUE, nodes), T_OS_OK);
    os_is(t_os_online_mask(T_FALSE, online), T_OS_OK);
    u32_is(n, t_os_mask_count(nodes, words));
    for (i = 0U; i < (words * 32U); ++i) {
        if (((nodes[i / 32U] >> (i % 32U)) & 1U) != 0U) {
            os_is(t_os_numa_node_cpus(i, cpus, words), T_OS_OK);
            for (j = 0U; j < words; ++j) {
                u32_is(seen[j] & cpus[j], 0U);
                seen[j] |= cpus[j];
            }
        }
    }
    for (i = 0U; i < words; ++i) {
        u32_is(seen[i], online[i]);
    }
}

/* posix: the limit that t_os.h states. The test moves the private counter
 * instead of opening 2^28 times (CP 9.13j). */
static void test_generation_limit(void)
{
    t_os_t os;
    t_os_fd_t first = 0U;
    t_os_fd_t last = 0U;
    t_os_fd_t again = 0U;
    t_u8 b[1];
    t_u32 done = 9U;

    os_is(t_os_init(&os), T_OS_OK);
    os_is(t_os_temp_open(&os, &first), T_OS_OK);
    os_is(t_os_close(&os, first), T_OS_OK);
    os.slot[0].gen = (t_u32)0x0FFFFFFEUL;
    os_is(t_os_temp_open(&os, &last), T_OS_OK);
    u32_is(last, (t_u32)0xFFFFFFF0UL);
    os_is(t_os_read(&os, first, b, 1U, &done), T_OS_ERR_BADF);
    u32_is(done, 0U);
    os_is(t_os_close(&os, last), T_OS_OK);
    os_is(t_os_temp_open(&os, &again), T_OS_OK);
    u32_is(again, first);
    os_is(t_os_close(&os, again), T_OS_OK);
    os_is(t_os_fini(&os), T_OS_OK);
}

int main(void)
{
    /* Locals, not statics: TypeSanitizer mis-types a static struct that
     * holds an array (clang 20), and the tests own their state anyway. */
    t_os_t os;
    t_os_t os2;
    t_os_backend_t kind = t_os_backend();

    u32_is(((kind == T_OS_BACKEND_NONE) || (kind == T_OS_BACKEND_POSIX) ||
            (kind == T_OS_BACKEND_UART)) ? 1U : 0U, 1U);
    u32_is((t_os_be_kind() == kind) ? 1U : 0U, 1U);
    os_is(t_os_init(&os), T_OS_OK);
    os_is(t_os_init(&os2), T_OS_OK);
    section_end("os_kind");
    test_thread_args();
    test_thread();
    test_pin();
    test_nodes(&os);
    t_assert((g_fail == 0U) ? T_TRUE : T_FALSE);
    section_end("os_placement");
    test_args(&os);
    test_handles(&os);
    test_console(&os);
    if (kind == T_OS_BACKEND_POSIX) {
        os_is(t_os_unlink(view_of(".", 1U)), T_OS_ERR_IO);
        test_temp_file(&os, &os2);
        test_paths_and_limit(&os, &os2);
        test_seek_range(&os);
        test_generation_limit();
    } else {
        test_unsupported(&os);
    }
    section_end("os_files");
    test_time_args();
    if (kind == T_OS_BACKEND_POSIX) {
        test_clock_posix();
        test_wait_posix();
    } else {
        test_time_without_os(kind);
    }
    section_end("os_time");
    test_flags();
    if (kind == T_OS_BACKEND_POSIX) {
        test_signals_posix(&os);
    } else {
        test_signals_without_os();
    }
    section_end("os_signals");
    test_fp_args();
    if (kind == T_OS_BACKEND_POSIX) {
        test_fp_posix();
    } else {
        test_fp_without_os();
    }
    section_end("os_fp");
    test_addr();
    test_sock_args(&os);
    if (kind == T_OS_BACKEND_POSIX) {
        test_tcp_posix(&os);
        test_udp_posix(&os);
        test_poll_interrupted(&os);
    } else {
        test_sock_without_os(&os);
    }
    section_end("os_sockets");
    test_fini(kind);
    section_end("os_fini");
    return 0;
}
