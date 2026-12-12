/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/*
 * The handle table and argument checks of core/t_os (CP 7.12); the
 * contract is in t_os.h, the backend interface in t_os_backend.h. The
 * standard handles 0, 1, 2 have no slot. A file handle is
 * (generation << os_slot_bits) | slot with slot < T_OS_OPEN_MAX and a
 * generation of at least 1, so it is never 0, 1 or 2; a slot's generation
 * moves on at every open of the slot, so an old handle never matches a
 * reused slot until 2^28 - 1 further opens of that one slot.
 */

/* Low handle bits that name the slot. */
static const t_u32 os_slot_bits = 4U;
/* Largest generation (gen << os_slot_bits must fit a t_u32); the next one
 * after it is 1. */
static const t_u32 os_gen_max = (t_u32)0xFFFFFFFFUL >> 4U;

/* T_TRUE when bit is set in flags. */
static t_bool os_has(t_u32 flags, t_os_flag_t bit)
{
    return ((flags & (t_u32)bit) != 0U) ? T_TRUE : T_FALSE;
}

/* The handle of open slot s; never a standard handle. */
static t_os_fd_t os_handle(const t_os_t *os, t_u32 s)
{
    t_assert((s < (t_u32)T_OS_OPEN_MAX) ? T_TRUE : T_FALSE);
    t_assert(((os->slot[s].gen >= 1U) && (os->slot[s].gen <= os_gen_max)) ? T_TRUE : T_FALSE);
    return (os->slot[s].gen << os_slot_bits) | s;
}

/*
 * Resolve fd. A standard handle gives its own number as backend
 * descriptor, READ (stdin) or WRITE (stdout, stderr), and *slot =
 * T_OS_OPEN_MAX; an open file handle gives its slot. ERR_BADF otherwise.
 */
static t_os_status_t os_lookup(const t_os_t *os, t_os_fd_t fd, t_u32 *bfd, t_u32 *flags,
                               t_u32 *slot)
{
    /* The low os_slot_bits bits; T_OS_OPEN_MAX (13) <= 16 slots fit them. */
    static const t_u32 slot_mask = 15U;
    t_os_status_t st = T_OS_ERR_BADF;
    t_u32 s = fd & slot_mask;
    t_u32 gen = fd >> os_slot_bits;

    if (fd <= (t_u32)T_OS_STDERR) {
        *bfd = fd;
        *flags = (fd == (t_u32)T_OS_STDIN) ? (t_u32)T_OS_READ : (t_u32)T_OS_WRITE;
        *slot = (t_u32)T_OS_OPEN_MAX;
        st = T_OS_OK;
    } else if ((s < (t_u32)T_OS_OPEN_MAX) && (gen != 0U) && (os->slot[s].open == T_TRUE) &&
               (os->slot[s].gen == gen)) {
        *bfd = os->slot[s].bfd;
        *flags = os->slot[s].flags;
        *slot = s;
        st = T_OS_OK;
    } else {
        st = T_OS_ERR_BADF;
    }
    /* A file handle that resolves names its own open slot. */
    t_assert(((st != T_OS_OK) || (*slot == (t_u32)T_OS_OPEN_MAX) || (os_handle(os, *slot) == fd))
                 ? T_TRUE
                 : T_FALSE);
    return st;
}

/* The first closed slot of os at or after first in *slot, or ERR_FULL. */
static t_os_status_t os_free_slot_from(const t_os_t *os, t_u32 first, t_u32 *slot)
{
    t_os_status_t st = T_OS_ERR_FULL;
    t_u32 s;

    for (s = first; s < (t_u32)T_OS_OPEN_MAX; ++s) {
        if (os->slot[s].open == T_FALSE) {
            *slot = s;
            st = T_OS_OK;
            break;
        }
    }
    t_assert(((st != T_OS_OK) || ((*slot >= first) && (*slot < (t_u32)T_OS_OPEN_MAX))) ? T_TRUE
                                                                                   : T_FALSE);
    return st;
}

/* The first closed slot of os in *slot, or ERR_FULL. */
static t_os_status_t os_free_slot(const t_os_t *os, t_u32 *slot)
{
    return os_free_slot_from(os, 0U, slot);
}

/* Mark slot s of os open for backend descriptor bfd with flags; *fd is
 * its new handle. */
static void os_take(t_os_t *os, t_u32 s, t_u32 bfd, t_u32 flags, t_os_fd_t *fd)
{
    t_assert(((s < (t_u32)T_OS_OPEN_MAX) && (os->slot[s].open == T_FALSE)) ? T_TRUE : T_FALSE);
    if (os->slot[s].gen >= os_gen_max) {
        os->slot[s].gen = 1U;
    } else {
        os->slot[s].gen = os->slot[s].gen + 1U;
    }
    os->slot[s].bfd = bfd;
    os->slot[s].flags = flags;
    os->slot[s].open = T_TRUE;
    *fd = os_handle(os, s);
}

/* ERR_ARG unless path is a valid view of 1 .. T_OS_PATH_MAX non-NUL bytes. */
static t_os_status_t os_check_path(t_bytes_t path)
{
    t_os_status_t st = T_OS_OK;

    if ((path.ptr == NULL) || (path.len == 0U) || (path.len > (t_u32)T_OS_PATH_MAX)) {
        st = T_OS_ERR_ARG;
    } else {
        t_u32 k;
        for (k = 0U; k < path.len; ++k) {
            if (path.ptr[k] == 0U) {
                st = T_OS_ERR_ARG;
                break;
            }
        }
    }
    t_assert(((st == T_OS_ERR_ARG) || ((path.len >= 1U) && (path.len <= (t_u32)T_OS_PATH_MAX)))
                 ? T_TRUE
                 : T_FALSE);
    return st;
}

/* ERR_ARG unless flags names known bits in a combination t_os.h allows. */
static t_os_status_t os_check_flags(t_u32 flags)
{
    static const t_u32 flags_known = 63U;
    t_os_status_t st = T_OS_OK;
    t_bool rd = os_has(flags, T_OS_READ);
    t_bool wr = os_has(flags, T_OS_WRITE);

    if ((flags & ~flags_known) != 0U) {
        st = T_OS_ERR_ARG;
    } else if ((rd == T_FALSE) && (wr == T_FALSE)) {
        st = T_OS_ERR_ARG;
    } else if ((wr == T_FALSE) &&
               ((os_has(flags, T_OS_CREATE) == T_TRUE) || (os_has(flags, T_OS_TRUNC) == T_TRUE) ||
                (os_has(flags, T_OS_APPEND) == T_TRUE))) {
        st = T_OS_ERR_ARG;
    } else if ((os_has(flags, T_OS_EXCL) == T_TRUE) && (os_has(flags, T_OS_CREATE) == T_FALSE)) {
        st = T_OS_ERR_ARG;
    } else {
        st = T_OS_OK;
    }
    /* Every accepted flag set can read or write. */
    t_assert(((st != T_OS_OK) || (rd == T_TRUE) || (wr == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_init(t_os_t *os)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if (os != NULL) {
        t_u32 s;
        for (s = 0U; s < (t_u32)T_OS_OPEN_MAX; ++s) {
            os->slot[s].gen = 0U;
            os->slot[s].bfd = 0U;
            os->slot[s].flags = 0U;
            os->slot[s].open = T_FALSE;
        }
        os->seq = 0U;
        st = T_OS_OK;
    }
    t_assert(((st == T_OS_ERR_ARG) || (os->slot[0].open == T_FALSE)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_backend_t t_os_backend(void)
{
    return t_os_be_kind();
}

t_os_status_t t_os_open(t_os_t *os, t_bytes_t path, t_u32 flags, t_os_fd_t *fd)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 s = 0U;

    if ((os != NULL) && (fd != NULL)) {
        st = os_check_path(path);
    }
    if (st == T_OS_OK) {
        st = os_check_flags(flags);
    }
    if (st == T_OS_OK) {
        st = os_free_slot(os, &s);
    }
    if (st == T_OS_OK) {
        t_os_be_res_t res = t_os_be_open(path, flags);
        st = res.st;
        if (st == T_OS_OK) {
            os_take(os, s, res.val, flags, fd);
        }
    }
    t_assert(((st != T_OS_OK) || (*fd > (t_u32)T_OS_STDERR)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_pipe(t_os_t *os, t_os_fd_t *rd, t_os_fd_t *wr)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 s_rd = 0U;
    t_u32 s_wr = 0U;

    if ((os != NULL) && (rd != NULL) && (wr != NULL) && (rd != wr)) {
        st = os_free_slot(os, &s_rd);
    }
    if (st == T_OS_OK) {
        st = os_free_slot_from(os, s_rd + 1U, &s_wr);
    }
    if (st == T_OS_OK) {
        t_os_be_pipe_t res = t_os_be_pipe();
        st = res.st;
        if (st == T_OS_OK) {
            os_take(os, s_rd, res.rd, (t_u32)T_OS_READ, rd);
            os_take(os, s_wr, res.wr, (t_u32)T_OS_WRITE, wr);
        }
    }
    t_assert(((st != T_OS_OK) || ((*rd > (t_u32)T_OS_STDERR) && (*wr > (t_u32)T_OS_STDERR) &&
                                  (*rd != *wr)))
                 ? T_TRUE
                 : T_FALSE);
    return st;
}

t_os_status_t t_os_temp_open(t_os_t *os, t_os_fd_t *fd)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 s = 0U;

    if ((os != NULL) && (fd != NULL)) {
        st = os_free_slot(os, &s);
    }
    if (st == T_OS_OK) {
        t_os_be_res_t res = t_os_be_temp(os->seq);
        os->seq = os->seq + 1U;
        st = res.st;
        if (st == T_OS_OK) {
            os_take(os, s, res.val, (t_u32)T_OS_READ | (t_u32)T_OS_WRITE, fd);
        }
    }
    t_assert(((st != T_OS_OK) || (*fd > (t_u32)T_OS_STDERR)) ? T_TRUE : T_FALSE);
    return st;
}

/* Shared front of read and write: os, done, the buffer (buf_ok: not NULL
 * or n == 0), the handle and its mode (need); *bfd on T_OS_OK. *done is 0
 * afterwards whenever done is not NULL. */
static t_os_status_t os_io_front(const t_os_t *os, t_os_fd_t fd, t_bool buf_ok, t_u32 *done,
                                 t_os_flag_t need, t_u32 *bfd)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 flags = 0U;
    t_u32 s = 0U;

    if (done != NULL) {
        *done = 0U;
        if ((os != NULL) && (buf_ok == T_TRUE)) {
            st = os_lookup(os, fd, bfd, &flags, &s);
        }
    }
    if ((st == T_OS_OK) && (os_has(flags, need) == T_FALSE)) {
        st = T_OS_ERR_MODE;
    }
    t_assert(((st != T_OS_OK) || (*done == 0U)) ? T_TRUE : T_FALSE);
    return st;
}

/* Accept a backend result for n bytes: val <= n, else ERR_IO (a broken
 * backend). */
static t_os_status_t os_io_back(t_os_be_res_t res, t_u32 n, t_u32 *done)
{
    t_os_status_t st = res.st;

    if (st == T_OS_OK) {
        if (res.val <= n) {
            *done = res.val;
        } else {
            st = T_OS_ERR_IO;
        }
    }
    t_assert((*done <= n) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n, t_u32 *done)
{
    t_u32 bfd = 0U;
    t_bool buf_ok = ((buf != NULL) || (n == 0U)) ? T_TRUE : T_FALSE;
    t_os_status_t st = os_io_front(os, fd, buf_ok, done, T_OS_READ, &bfd);

    if ((st == T_OS_OK) && (n > 0U)) {
        t_bytes_mut_t view;
        view.ptr = buf;
        view.len = n;
        st = os_io_back(t_os_be_read(bfd, view), n, done);
    }
    t_assert(((st != T_OS_OK) || (*done <= n)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_write(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n, t_u32 *done)
{
    t_u32 bfd = 0U;
    t_bool buf_ok = ((buf != NULL) || (n == 0U)) ? T_TRUE : T_FALSE;
    t_os_status_t st = os_io_front(os, fd, buf_ok, done, T_OS_WRITE, &bfd);

    if ((st == T_OS_OK) && (n > 0U)) {
        t_bytes_t view;
        view.ptr = buf;
        view.len = n;
        st = os_io_back(t_os_be_write(bfd, view), n, done);
    }
    t_assert(((st != T_OS_OK) || (*done <= n)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_seek(const t_os_t *os, t_os_fd_t fd, t_i32 off, t_os_whence_t whence,
                        t_u32 *pos)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;
    t_u32 flags = 0U;
    t_u32 s = 0U;

    if ((os != NULL) && (pos != NULL) && (fd > (t_u32)T_OS_STDERR) &&
        ((whence == T_OS_SEEK_SET) || (whence == T_OS_SEEK_CUR) || (whence == T_OS_SEEK_END))) {
        st = os_lookup(os, fd, &bfd, &flags, &s);
    }
    if (st == T_OS_OK) {
        t_os_be_res_t res;
        t_assert((s < (t_u32)T_OS_OPEN_MAX) ? T_TRUE : T_FALSE);
        res = t_os_be_seek(bfd, off, whence);
        st = res.st;
        if (st == T_OS_OK) {
            *pos = res.val;
        }
    }
    return st;
}

t_os_status_t t_os_close(t_os_t *os, t_os_fd_t fd)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;
    t_u32 flags = 0U;
    t_u32 s = 0U;

    if ((os != NULL) && (fd > (t_u32)T_OS_STDERR)) {
        st = os_lookup(os, fd, &bfd, &flags, &s);
    }
    if (st == T_OS_OK) {
        t_assert(((s < (t_u32)T_OS_OPEN_MAX) && (os->slot[s].open == T_TRUE)) ? T_TRUE : T_FALSE);
        /* Released first: the handle is closed whatever the backend says. */
        os->slot[s].open = T_FALSE;
        st = t_os_be_close(bfd);
    }
    return st;
}

t_os_status_t t_os_halt(t_os_t *os, t_u8 code)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if (os != NULL) {
        t_u32 s;
        for (s = 0U; s < (t_u32)T_OS_OPEN_MAX; ++s) {
            if (os->slot[s].open == T_TRUE) {
                os->slot[s].open = T_FALSE;
                (void)t_os_be_close(os->slot[s].bfd);
            }
        }
        /* Every slot was visited, so nothing is open any more. */
        t_assert((s == (t_u32)T_OS_OPEN_MAX) ? T_TRUE : T_FALSE);
        t_os_be_exit((int)code);
        /* Reached only on the none backend (posix and uart never return). */
        t_rt_report_site("T_OS_HALT code=", (t_u32)code);
        st = T_OS_ERR_IO;
    }
    return st;
}

t_os_clock_unit_t t_os_clock_unit(void)
{
    t_os_backend_t kind = t_os_be_kind();

    if (kind == T_OS_BACKEND_POSIX) {
        return T_OS_UNIT_NS;
    }
    if (kind == T_OS_BACKEND_UART) {
        return T_OS_UNIT_TICKS;
    }
    return T_OS_UNIT_NONE;
}

t_os_status_t t_os_clock_mono(t_u64 *out)
{
    return (out == NULL) ? T_OS_ERR_ARG : t_os_be_clock(T_FALSE, out);
}

t_os_status_t t_os_clock_real(t_u64 *out)
{
    return (out == NULL) ? T_OS_ERR_ARG : t_os_be_clock(T_TRUE, out);
}

t_os_status_t t_os_sleep(t_u64 ns)
{
    return t_os_be_sleep(ns);
}

t_os_status_t t_os_wait(const volatile t_u32 *word, t_u32 expected, t_u64 timeout_ns,
                        t_bool *woken)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if (woken != NULL) {
        if (word != NULL) {
            st = t_os_be_wait(word, expected, timeout_ns);
        }
        *woken = (st == T_OS_OK) ? T_TRUE : T_FALSE;
    }
    return st;
}

t_os_status_t t_os_notify(const volatile t_u32 *word, t_u32 count, t_u32 *n)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if (n != NULL) {
        *n = 0U;
        if (word != NULL) {
            t_os_be_res_t res = t_os_be_notify(word, count);
            st = res.st;
            *n = res.val;
        }
    }
    t_assert(((st != T_OS_OK) || (*n <= count)) ? T_TRUE : T_FALSE);
    return st;
}

/* The number of signals, and how many of them can be watched (CP 7.15):
 * T_OS_SIG_INT .. T_OS_SIG_ALRM can, T_OS_SIG_PIPE cannot. */
enum { OS_SIG_COUNT = 7, OS_SIG_WATCHABLE = 6 };

/* The index of sig, or OS_SIG_COUNT when it is not a t_os_signal_t value
 * (or, with watch, not one that can be watched). */
static t_u32 os_sig_index(t_os_signal_t sig, t_bool watch)
{
    t_u32 i = (t_u32)sig;
    t_u32 limit = (watch == T_TRUE) ? (t_u32)OS_SIG_WATCHABLE : (t_u32)OS_SIG_COUNT;

    return (i < limit) ? i : (t_u32)OS_SIG_COUNT;
}

/* A flag argument for the backend: no flag. */
static t_os_be_flag_t os_no_flag(void)
{
    t_os_be_flag_t f;

    f.word = NULL;
    return f;
}

t_os_status_t t_os_signal_watch(t_os_signal_t sig, volatile t_u32 *flag)
{
    t_u32 i = os_sig_index(sig, T_TRUE);
    t_os_be_flag_t f;

    if ((flag == NULL) || (i == (t_u32)OS_SIG_COUNT)) {
        return T_OS_ERR_ARG;
    }
    f.word = flag;
    return t_os_be_signal(i, T_OS_BE_SIG_WATCH, f);
}

t_os_status_t t_os_signal_unwatch(t_os_signal_t sig)
{
    t_u32 i = os_sig_index(sig, T_FALSE);

    if (i == (t_u32)OS_SIG_COUNT) {
        return T_OS_ERR_ARG;
    }
    return t_os_be_signal(i, T_OS_BE_SIG_DEFAULT, os_no_flag());
}

t_os_status_t t_os_signal_ignore(t_os_signal_t sig)
{
    t_u32 i = os_sig_index(sig, T_FALSE);

    if (i == (t_u32)OS_SIG_COUNT) {
        return T_OS_ERR_ARG;
    }
    return t_os_be_signal(i, T_OS_BE_SIG_IGNORE, os_no_flag());
}

t_os_status_t t_os_raise(t_os_signal_t sig)
{
    t_u32 i = os_sig_index(sig, T_FALSE);

    if (i == (t_u32)OS_SIG_COUNT) {
        return T_OS_ERR_ARG;
    }
    return t_os_be_raise(i);
}

t_os_status_t t_os_flag_take(volatile t_u32 *flag, t_bool *was_set)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if (was_set != NULL) {
        *was_set = T_FALSE;
        if (flag != NULL) {
            /* One read; a handler body only ever stores 1, and this only
             * ever stores 0 after reading a set flag, so a set that lands
             * between the read and the clear is coalesced into this take
             * and a set after the clear stays for the next one. */
            t_u32 seen = *flag;
            if (seen != 0U) {
                *flag = 0U;
                *was_set = T_TRUE;
            }
            st = T_OS_OK;
        }
    }
    t_assert(((st != T_OS_OK) || ((flag != NULL) && (was_set != NULL))) ? T_TRUE : T_FALSE);
    return st;
}

/* Floating-point environment (CP 7.16). Arguments are checked here; the
 * backend maps modes and flags to its CPU's register. */
t_os_status_t t_os_fp_round_get(t_os_fp_round_t *mode)
{
    t_os_be_res_t res;

    if (mode == NULL) {
        return T_OS_ERR_ARG;
    }
    res = t_os_be_fp_round_get();
    if (res.st == T_OS_OK) {
        switch (res.val) {
        case 0U:
            *mode = T_OS_FP_NEAREST;
            break;
        case 1U:
            *mode = T_OS_FP_DOWN;
            break;
        case 2U:
            *mode = T_OS_FP_UP;
            break;
        case 3U:
            *mode = T_OS_FP_ZERO;
            break;
        default:
            res.st = T_OS_ERR_IO;
            break;
        }
    }
    t_assert(((res.st != T_OS_OK) || ((t_u32)*mode <= (t_u32)T_OS_FP_ZERO)) ? T_TRUE : T_FALSE);
    return res.st;
}

t_os_status_t t_os_fp_round_set(t_os_fp_round_t mode)
{
    t_u32 m = (t_u32)mode;

    if (m > (t_u32)T_OS_FP_ZERO) {
        return T_OS_ERR_ARG;
    }
    return t_os_be_fp_round_set(m);
}

t_os_status_t t_os_fp_flags_get(t_u32 *mask)
{
    t_os_be_res_t res;

    if (mask == NULL) {
        return T_OS_ERR_ARG;
    }
    res = t_os_be_fp_flags_get();
    if (res.st == T_OS_OK) {
        *mask = res.val & (t_u32)T_OS_FP_ALL;
    }
    t_assert(((res.st != T_OS_OK) || (*mask <= (t_u32)T_OS_FP_ALL)) ? T_TRUE : T_FALSE);
    return res.st;
}

t_os_status_t t_os_fp_flags_clear(t_u32 mask)
{
    if ((mask & ~(t_u32)T_OS_FP_ALL) != 0U) {
        return T_OS_ERR_ARG;
    }
    return t_os_be_fp_flags_clear(mask);
}

t_os_status_t t_os_fp_ftz_set(t_bool on)
{
    if ((on != T_TRUE) && (on != T_FALSE)) {
        return T_OS_ERR_ARG;
    }
    return t_os_be_fp_ftz_set(on);
}
