/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os.h"

/*
 * CBMC proof for t_os (CP 7.12). L5 proves it once per backend variant
 * (posix, uart, none). In the posix variant the C library calls are CBMC's
 * library models or bodiless, so the OS answers nondeterministically: the
 * proof holds for every result the OS can give, which makes it the stub
 * backend the card asks for. Over PROOF_STEPS symbolic operations (open
 * with symbolic flags and path bytes, temp_open, read, write, close, on a
 * handle opened earlier, a handle closed earlier, a standard handle or an
 * arbitrary value) an independent model of the open handles checks:
 *   - a handle is closed once: close of a handle the model holds open is
 *     never BADF, and afterwards every close, read and write of it is
 *     BADF (no use after close), even when its slot was reused;
 *   - modes are respected: read of a handle not opened for reading and
 *     write of one not opened for writing are ERR_MODE; the standard
 *     handles cannot be closed;
 *   - the buffer is respected: *done <= n always and 0 unless OK, the
 *     backend only touches buf[0 .. n-1] (bounds and pointer checks), and
 *     two handles the model holds open are different;
 *   - argument checks: open with a flag set the model calls invalid, or a
 *     path with a NUL byte, is ERR_ARG and opens nothing;
 *   - halt: with a state it is never ERR_ARG, and no path continues past
 *     the program end (the checks after it are unreachable on every
 *     backend: _exit, t_rt_halt and the none backend's trap end the path).
 */

/* Symbolic operations and the handles the model tracks. */
enum { PROOF_STEPS = 4, PROOF_HANDLES = 4 };

/* The model: handles that open returned, whether each is still open and
 * its flags. */
static t_os_fd_t g_h[PROOF_HANDLES];
static t_bool g_open[PROOF_HANDLES];
static t_u32 g_flags[PROOF_HANDLES];
static t_u32 g_n_h = 0U;
/* The state under proof. */
static t_os_t g_os;

/* The model's flag rule, written apart from t_os.c. */
static t_bool spec_flags_ok(t_u32 f)
{
    t_bool ok = T_TRUE;

    if (f > 63U) {
        ok = T_FALSE;
    }
    if ((f & 3U) == 0U) {
        ok = T_FALSE;
    }
    if (((f & 2U) == 0U) && ((f & 44U) != 0U)) {
        ok = T_FALSE;
    }
    if (((f & 16U) != 0U) && ((f & 4U) == 0U)) {
        ok = T_FALSE;
    }
    return ok;
}

/* Record a new open handle; it differs from every handle still open. */
static void model_add(t_os_fd_t fd, t_u32 flags)
{
    t_u32 k;

    t_assert((fd > (t_u32)T_OS_STDERR) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)PROOF_HANDLES; ++k) {
        if ((k < g_n_h) && (g_open[k] == T_TRUE)) {
            t_assert((g_h[k] != fd) ? T_TRUE : T_FALSE);
        }
    }
    if (g_n_h < (t_u32)PROOF_HANDLES) {
        g_h[g_n_h] = fd;
        g_open[g_n_h] = T_TRUE;
        g_flags[g_n_h] = flags;
        g_n_h = g_n_h + 1U;
    }
}

/* A handle to use: a tracked one (open or closed), a standard one or any
 * value; *idx is the tracked index or PROOF_HANDLES. */
static t_os_fd_t pick_handle(t_u32 *idx)
{
    t_u32 sel = t_nondet_u32();
    t_os_fd_t fd = t_nondet_u32();

    *idx = (t_u32)PROOF_HANDLES;
    if ((sel < g_n_h) && (sel < (t_u32)PROOF_HANDLES)) {
        *idx = sel;
        fd = g_h[sel];
    } else if (sel == 100U) {
        fd = (t_os_fd_t)T_OS_STDOUT;
    } else if (sel == 101U) {
        fd = (t_os_fd_t)T_OS_STDIN;
    } else {
        /* Any value that is no tracked handle. */
        t_u32 k;
        for (k = 0U; k < (t_u32)PROOF_HANDLES; ++k) {
            if (k < g_n_h) {
                t_assume((fd != g_h[k]) ? T_TRUE : T_FALSE);
            }
        }
    }
    return fd;
}

/* One open with symbolic flags and two symbolic path bytes. */
static void step_open(void)
{
    t_u8 p[2];
    t_bytes_t path;
    t_u32 flags = t_nondet_u32();
    t_os_fd_t fd = 0U;
    t_os_status_t st;

    p[0] = t_nondet_u8();
    p[1] = t_nondet_u8();
    path.ptr = p;
    path.len = ((t_nondet_u8() & 1U) != 0U) ? 2U : 1U;
    st = t_os_open(&g_os, path, flags, &fd);
    if ((spec_flags_ok(flags) == T_FALSE) || (p[0] == 0U) || ((path.len == 2U) && (p[1] == 0U))) {
        t_assert((st == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    }
    if (st == T_OS_OK) {
        t_assert((spec_flags_ok(flags) == T_TRUE) ? T_TRUE : T_FALSE);
        model_add(fd, flags);
    } else {
        t_assert((fd == 0U) ? T_TRUE : T_FALSE);
    }
}

/* One temporary file. */
static void step_temp(void)
{
    t_os_fd_t fd = 0U;

    if (t_os_temp_open(&g_os, &fd) == T_OS_OK) {
        model_add(fd, 3U);
    } else {
        t_assert((fd == 0U) ? T_TRUE : T_FALSE);
    }
}

/* One read or write of up to 4 bytes. */
static void step_io(t_bool is_write)
{
    t_u8 b[4];
    t_u32 idx = 0U;
    t_u32 n = t_nondet_u32() & 7U;
    t_u32 done = 99U;
    t_u32 need = (is_write == T_TRUE) ? 2U : 1U;
    t_os_fd_t fd = pick_handle(&idx);
    t_os_status_t st;

    t_assume((n <= 4U) ? T_TRUE : T_FALSE);
    b[0] = 0U;
    b[1] = 0U;
    b[2] = 0U;
    b[3] = 0U;
    if (is_write == T_TRUE) {
        st = t_os_write(&g_os, fd, b, n, &done);
    } else {
        st = t_os_read(&g_os, fd, b, n, &done);
    }
    t_assert(((done <= n) && ((st == T_OS_OK) || (done == 0U))) ? T_TRUE : T_FALSE);
    if (idx < (t_u32)PROOF_HANDLES) {
        if (g_open[idx] == T_FALSE) {
            t_assert((st == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
        } else if ((g_flags[idx] & need) == 0U) {
            t_assert((st == T_OS_ERR_MODE) ? T_TRUE : T_FALSE);
        } else {
            t_assert((st != T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
        }
    } else if (fd > (t_u32)T_OS_STDERR) {
        /* Never opened. */
        t_assert((st == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    } else if (((fd == (t_u32)T_OS_STDIN) && (is_write == T_TRUE)) ||
               ((fd != (t_u32)T_OS_STDIN) && (is_write == T_FALSE))) {
        t_assert((st == T_OS_ERR_MODE) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st != T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    }
}

/* One close. */
static void step_close(void)
{
    t_u32 idx = 0U;
    t_os_fd_t fd = pick_handle(&idx);
    t_os_status_t st = t_os_close(&g_os, fd);

    if (idx < (t_u32)PROOF_HANDLES) {
        if (g_open[idx] == T_TRUE) {
            t_assert(((st != T_OS_ERR_BADF) && (st != T_OS_ERR_ARG)) ? T_TRUE : T_FALSE);
            g_open[idx] = T_FALSE;
        } else {
            t_assert((st == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
        }
    } else if (fd <= (t_u32)T_OS_STDERR) {
        t_assert((st == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    }
}

/* Halt with a symbolic code: nothing after it may run. */
static void step_halt(void)
{
    t_u8 b[1];
    t_u32 done = 0U;
    t_u32 k;

    t_assert((t_os_halt(&g_os, t_nondet_u8()) != T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)PROOF_HANDLES; ++k) {
        if (k < g_n_h) {
            t_assert((t_os_read(&g_os, g_h[k], b, 1U, &done) == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
            g_open[k] = T_FALSE;
        }
    }
    /* Unreachable: the program ended. */
    t_assert(T_FALSE);
}

int main(void)
{
    t_u32 step;

    t_assert((t_os_init(&g_os) == T_OS_OK) ? T_TRUE : T_FALSE);
    for (step = 0U; step < (t_u32)PROOF_STEPS; ++step) {
        t_u32 op = t_nondet_u32();
        if (op == 0U) {
            step_open();
        } else if (op == 1U) {
            step_temp();
        } else if (op == 2U) {
            step_io(T_FALSE);
        } else if (op == 3U) {
            step_io(T_TRUE);
        } else if (op == 4U) {
            step_halt();
        } else {
            step_close();
        }
    }
    return 0;
}
