/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"
#include "tartarus_rt_asm.h"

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
/* Slot 0's flags in a finished t_os_t (t_os_fini): no open, pipe or socket
 * ever stores it (their flags never set bit 31), so a slot cannot hold it
 * by chance. t_os_init clears it. */
static const t_u32 os_flags_done = (t_u32)0xFFFFFFFFUL;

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
        *flags = (fd == (t_u32)T_OS_STDIN) ? (t_u32)T_OS_FLAG_READ : (t_u32)T_OS_FLAG_WRITE;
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

/* The first closed slot of os at or after first in *slot, or ERR_FULL;
 * ERR_ARG for a finished os (t_os_fini). Every open goes through here. */
static t_os_status_t os_free_slot_from(const t_os_t *os, t_u32 first, t_u32 *slot)
{
    t_os_status_t st = T_OS_ERR_FULL;

    if (os->slot[0].flags == os_flags_done) {
        st = T_OS_ERR_ARG;
    } else {
        t_u32 s;

        for (s = first; s < (t_u32)T_OS_OPEN_MAX; ++s) {
            if (os->slot[s].open == T_FALSE) {
                *slot = s;
                st = T_OS_OK;
                break;
            }
        }
    }
    t_assert(((st != T_OS_OK) || ((*slot >= first) && (*slot < (t_u32)T_OS_OPEN_MAX))) ? T_TRUE
                                                                                   : T_FALSE);
    return st;
}

/* The first closed slot of os in *slot, ERR_FULL, or ERR_ARG for a
 * finished os. */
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
    t_bool rd = os_has(flags, T_OS_FLAG_READ);
    t_bool wr = os_has(flags, T_OS_FLAG_WRITE);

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
            os_take(os, s_rd, res.rd, (t_u32)T_OS_FLAG_READ, rd);
            os_take(os, s_wr, res.wr, (t_u32)T_OS_FLAG_WRITE, wr);
        }
    }
    t_assert(((st != T_OS_OK) || ((*rd > (t_u32)T_OS_STDERR) && (*wr > (t_u32)T_OS_STDERR) &&
                                  (*rd != *wr)))
                 ? T_TRUE
                 : T_FALSE);
    return st;
}

t_os_status_t t_os_unlink(t_bytes_t path)
{
    t_os_status_t st = os_check_path(path);

    if (st == T_OS_OK) {
        st = t_os_be_unlink(path);
    }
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
            os_take(os, s, res.val, (t_u32)T_OS_FLAG_READ | (t_u32)T_OS_FLAG_WRITE, fd);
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

/* Sockets and readiness (CP 7.17). A socket's slot carries os_sock_bit
 * beside READ and WRITE: no open flag (os_check_flags refuses the bit), so
 * only t_os_sock_open and t_os_sock_accept make one. */
static const t_u32 os_sock_bit = 64U;

/* Resolve socket handle fd of os into *bfd. ERR_ARG: NULL os; ERR_BADF:
 * not open; ERR_MODE: open, but not a socket. */
static t_os_status_t os_sock_lookup(const t_os_t *os, t_os_fd_t fd, t_u32 *bfd)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 flags = 0U;
    t_u32 s = 0U;

    if (os != NULL) {
        st = os_lookup(os, fd, bfd, &flags, &s);
    }
    if ((st == T_OS_OK) && ((flags & os_sock_bit) == 0U)) {
        st = T_OS_ERR_MODE;
    }
    /* A socket is never a standard handle. */
    t_assert(((st != T_OS_OK) || (s < (t_u32)T_OS_OPEN_MAX)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n, t_u32 *done)
{
    t_u32 bfd = 0U;
    t_bool buf_ok = ((buf != NULL) || (n == 0U)) ? T_TRUE : T_FALSE;
    t_os_status_t st = os_io_front(os, fd, buf_ok, done, T_OS_FLAG_READ, &bfd);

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
    t_os_status_t st = os_io_front(os, fd, buf_ok, done, T_OS_FLAG_WRITE, &bfd);

    if ((st == T_OS_OK) && (n > 0U)) {
        t_os_be_res_t res;
        t_bytes_t view;
        view.ptr = buf;
        view.len = n;
        if (os_sock_lookup(os, fd, &bfd) == T_OS_OK) {
            /* A plain write to a dead connection would raise PIPE. */
            res = t_os_be_sock_send(bfd, view, NULL);
            if ((res.st != T_OS_OK) && (res.st != T_OS_UNSUPPORTED)) {
                res.st = T_OS_ERR_IO;
            }
        } else {
            res = t_os_be_write(bfd, view);
        }
        st = os_io_back(res, n, done);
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

/* Close every open slot of os, whatever the backend reports; the number
 * closed. */
static t_u32 os_close_all(t_os_t *os)
{
    t_u32 n = 0U;
    t_u32 s;

    for (s = 0U; s < (t_u32)T_OS_OPEN_MAX; ++s) {
        if (os->slot[s].open == T_TRUE) {
            os->slot[s].open = T_FALSE;
            (void)t_os_be_close(os->slot[s].bfd);
            n = n + 1U;
        }
    }
    /* Every slot was visited, so nothing is open any more. */
    t_assert(((s == (t_u32)T_OS_OPEN_MAX) && (n <= (t_u32)T_OS_OPEN_MAX)) ? T_TRUE : T_FALSE);
    return n;
}

t_u32 t_os_open_count(const t_os_t *os)
{
    t_u32 n = 0U;

    if (os != NULL) {
        t_u32 s;
        for (s = 0U; s < (t_u32)T_OS_OPEN_MAX; ++s) {
            if (os->slot[s].open == T_TRUE) {
                n = n + 1U;
            }
        }
    }
    t_assert((n <= (t_u32)T_OS_OPEN_MAX) ? T_TRUE : T_FALSE);
    return n;
}

t_os_status_t t_os_fini(t_os_t *os)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if (os != NULL) {
        t_u32 n = os_close_all(os);
        os->slot[0].flags = os_flags_done;
        st = (n == 0U) ? T_OS_OK : T_OS_ERR_LEAK;
    }
    t_assert(((st == T_OS_ERR_ARG) || (t_os_open_count(os) == 0U)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_halt(t_os_t *os, t_u8 code)
{
    t_os_status_t st = T_OS_ERR_ARG;

    if (os != NULL) {
        t_u32 n = os_close_all(os);

        t_assert((t_os_open_count(os) == 0U) ? T_TRUE : T_FALSE);
        /* A handle the program left open (Dir 4.13): the run-time gates
         * fail on this line unless the test declares it (open_at_halt). */
        if (n > 0U) {
            t_rt_print_line(2, "T_OS_LEAK", "", ":", (t_usys)n, NULL);
        }
        t_os_be_exit((t_i32)code);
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
    static const t_u32 count_max = (t_u32)0x7FFFFFFFUL;
    t_os_status_t st = T_OS_ERR_ARG;

    if (n != NULL) {
        *n = 0U;
        if (word != NULL) {
            st = T_OS_ERR_RANGE;
            if (count <= count_max) {
                t_os_be_res_t res = t_os_be_notify(word, count);
                st = res.st;
                *n = res.val;
            }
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

/* T_TRUE when family is T_OS_INET4 or T_OS_INET6. */
static t_bool os_family_known(t_os_family_t family)
{
    t_u32 f = (t_u32)family;

    return ((f == (t_u32)T_OS_INET4) || (f == (t_u32)T_OS_INET6)) ? T_TRUE : T_FALSE;
}

/* T_TRUE when addr is not NULL and of a known family. */
static t_bool os_addr_ok(const t_os_addr_t *addr)
{
    return ((addr != NULL) && (os_family_known(addr->family) == T_TRUE)) ? T_TRUE : T_FALSE;
}

t_os_status_t t_os_addr_v4(t_u8 a, t_u8 b, t_u8 c, t_u8 d, t_u16 port, t_os_addr_t *out)
{
    t_u32 i;

    if (out == NULL) {
        return T_OS_ERR_ARG;
    }
    out->family = T_OS_INET4;
    out->port = port;
    out->ip[0] = a;
    out->ip[1] = b;
    out->ip[2] = c;
    out->ip[3] = d;
    for (i = 4U; i < 16U; ++i) {
        out->ip[i] = 0U;
    }
    t_assert((out->ip[15] == 0U) ? T_TRUE : T_FALSE);
    return T_OS_OK;
}

t_os_status_t t_os_addr_v6(const t_u16 *words, t_u16 port, t_os_addr_t *out)
{
    t_u32 i;

    if ((words == NULL) || (out == NULL)) {
        return T_OS_ERR_ARG;
    }
    out->family = T_OS_INET6;
    out->port = port;
    for (i = 0U; i < 8U; ++i) {
        t_u32 w = (t_u32)words[i];
        t_u32 j = i + i;
        out->ip[j] = (t_u8)((w >> 8U) & 0xFFU);
        out->ip[j + 1U] = (t_u8)(w & 0xFFU);
    }
    t_assert((out->family == T_OS_INET6) ? T_TRUE : T_FALSE);
    return T_OS_OK;
}

t_os_status_t t_os_addr_pack(const t_os_addr_t *a, t_os_sockaddr_t *k, t_u32 *len)
{
    t_u32 i;
    t_u32 p;

    if ((os_addr_ok(a) == T_FALSE) || (k == NULL) || (len == NULL)) {
        return T_OS_ERR_ARG;
    }
    p = (t_u32)a->port;
    k->port[0] = (t_u8)((p >> 8U) & 0xFFU);
    k->port[1] = (t_u8)(p & 0xFFU);
    for (i = 0U; i < 24U; ++i) {
        k->rest[i] = 0U;
    }
    if (a->family == T_OS_INET4) {
        k->family = (t_u16)T_OS_AF_INET;
        for (i = 0U; i < 4U; ++i) {
            k->rest[i] = a->ip[i];
        }
        *len = (t_u32)T_OS_SOCKADDR_V4;
    } else {
        k->family = (t_u16)T_OS_AF_INET6;
        for (i = 0U; i < 16U; ++i) {
            k->rest[4U + i] = a->ip[i];
        }
        *len = (t_u32)T_OS_SOCKADDR_V6;
    }
    t_assert((*len <= (t_u32)sizeof(t_os_sockaddr_t)) ? T_TRUE : T_FALSE);
    return T_OS_OK;
}

t_os_status_t t_os_addr_unpack(const t_os_sockaddr_t *k, t_u32 len, t_os_addr_t *a)
{
    t_u32 i;
    t_u32 fam;
    t_os_status_t st = T_OS_ERR_ARG;

    if ((k == NULL) || (a == NULL)) {
        return T_OS_ERR_ARG;
    }
    fam = (t_u32)k->family;
    if ((fam == (t_u32)T_OS_AF_INET) && (len >= (t_u32)T_OS_SOCKADDR_V4)) {
        a->family = T_OS_INET4;
        for (i = 0U; i < 16U; ++i) {
            a->ip[i] = (i < 4U) ? k->rest[i] : 0U;
        }
        st = T_OS_OK;
    } else if ((fam == (t_u32)T_OS_AF_INET6) && (len >= (t_u32)T_OS_SOCKADDR_V6)) {
        a->family = T_OS_INET6;
        for (i = 0U; i < 16U; ++i) {
            a->ip[i] = k->rest[4U + i];
        }
        st = T_OS_OK;
    } else {
        st = T_OS_ERR_ARG;
    }
    if (st == T_OS_OK) {
        a->port = (t_u16)(((t_u32)k->port[0] << 8U) | (t_u32)k->port[1]);
    }
    t_assert(((st != T_OS_OK) || (os_addr_ok(a) == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_open(t_os_t *os, t_os_family_t family, t_os_socktype_t type,
                             t_os_fd_t *fd)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 s = 0U;
    t_u32 ty = (t_u32)type;

    if ((os != NULL) && (fd != NULL) && (os_family_known(family) == T_TRUE) &&
        ((ty == (t_u32)T_OS_TCP) || (ty == (t_u32)T_OS_UDP))) {
        st = os_free_slot(os, &s);
    }
    if (st == T_OS_OK) {
        t_os_be_res_t res = t_os_be_sock_open((t_u32)family, ty);
        st = res.st;
        if (st == T_OS_OK) {
            os_take(os, s, res.val,
                    (t_u32)T_OS_FLAG_READ | (t_u32)T_OS_FLAG_WRITE | os_sock_bit, fd);
        }
    }
    t_assert(((st != T_OS_OK) || (*fd > (t_u32)T_OS_STDERR)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_bind(const t_os_t *os, t_os_fd_t fd, const t_os_addr_t *addr)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;

    if (os_addr_ok(addr) == T_TRUE) {
        st = os_sock_lookup(os, fd, &bfd);
    }
    if (st == T_OS_OK) {
        st = t_os_be_sock_bind(bfd, *addr);
    }
    t_assert(((st != T_OS_OK) || (os_addr_ok(addr) == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_listen(const t_os_t *os, t_os_fd_t fd, t_u32 backlog)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;

    if ((backlog >= 1U) && (backlog <= (t_u32)T_OS_BACKLOG_MAX)) {
        st = os_sock_lookup(os, fd, &bfd);
    }
    if (st == T_OS_OK) {
        st = t_os_be_sock_listen(bfd, backlog);
    }
    t_assert(((st != T_OS_OK) || ((backlog >= 1U) && (backlog <= (t_u32)T_OS_BACKLOG_MAX)))
                 ? T_TRUE
                 : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_accept(t_os_t *os, t_os_fd_t fd, t_os_fd_t *conn, t_os_addr_t *peer)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;
    t_u32 s = 0U;

    if (conn != NULL) {
        st = os_sock_lookup(os, fd, &bfd);
    }
    if (st == T_OS_OK) {
        /* Before the OS call: a connection taken with no slot for it
         * would be lost. */
        st = os_free_slot(os, &s);
    }
    if (st == T_OS_OK) {
        t_os_be_conn_t c = t_os_be_sock_accept(bfd);
        st = c.st;
        if (st == T_OS_OK) {
            os_take(os, s, c.bfd,
                    (t_u32)T_OS_FLAG_READ | (t_u32)T_OS_FLAG_WRITE | os_sock_bit, conn);
            if (peer != NULL) {
                *peer = c.peer;
            }
        }
    }
    t_assert(((st != T_OS_OK) || ((*conn > (t_u32)T_OS_STDERR) && (*conn != fd))) ? T_TRUE
                                                                               : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_connect(const t_os_t *os, t_os_fd_t fd, const t_os_addr_t *addr)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;

    if (os_addr_ok(addr) == T_TRUE) {
        st = os_sock_lookup(os, fd, &bfd);
    }
    if (st == T_OS_OK) {
        st = t_os_be_sock_connect(bfd, *addr);
    }
    t_assert(((st != T_OS_OK) || (os_addr_ok(addr) == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_send(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n,
                             const t_os_addr_t *to, t_u32 *done)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;

    if (done != NULL) {
        *done = 0U;
        if (((buf != NULL) || (n == 0U)) && ((to == NULL) || (os_addr_ok(to) == T_TRUE))) {
            st = os_sock_lookup(os, fd, &bfd);
        }
    }
    if (st == T_OS_OK) {
        t_bytes_t view;
        view.ptr = buf;
        view.len = n;
        st = os_io_back(t_os_be_sock_send(bfd, view, to), n, done);
    }
    t_assert(((st != T_OS_OK) || (*done <= n)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_recv(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n,
                             t_os_addr_t *from, t_u32 *done)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;

    if (done != NULL) {
        *done = 0U;
        if ((buf != NULL) || (n == 0U)) {
            st = os_sock_lookup(os, fd, &bfd);
        }
    }
    if (st == T_OS_OK) {
        t_bytes_mut_t view;
        t_os_be_recv_t r;
        t_os_be_res_t res;
        view.ptr = buf;
        view.len = n;
        r = t_os_be_sock_recv(bfd, view, (from != NULL) ? T_TRUE : T_FALSE);
        res.st = r.st;
        res.val = r.n;
        st = os_io_back(res, n, done);
        if ((st == T_OS_OK) && (from != NULL)) {
            *from = r.from;
        }
    }
    t_assert(((st != T_OS_OK) || (*done <= n)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_shutdown(const t_os_t *os, t_os_fd_t fd, t_os_shut_t how)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;
    t_u32 h = (t_u32)how;

    if (h <= (t_u32)T_OS_SHUT_RDWR) {
        st = os_sock_lookup(os, fd, &bfd);
    }
    if (st == T_OS_OK) {
        st = t_os_be_sock_shutdown(bfd, h);
    }
    t_assert(((st != T_OS_OK) || (h <= (t_u32)T_OS_SHUT_RDWR)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_nonblock(const t_os_t *os, t_os_fd_t fd, t_bool on)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;

    if ((on == T_TRUE) || (on == T_FALSE)) {
        st = os_sock_lookup(os, fd, &bfd);
    }
    if (st == T_OS_OK) {
        st = t_os_be_sock_nonblock(bfd, on);
    }
    t_assert(((st != T_OS_OK) || (on == T_TRUE) || (on == T_FALSE)) ? T_TRUE : T_FALSE);
    return st;
}

t_os_status_t t_os_sock_error(const t_os_t *os, t_os_fd_t fd, t_os_status_t *code)
{
    t_os_status_t st = T_OS_ERR_ARG;
    t_u32 bfd = 0U;

    if (code != NULL) {
        st = os_sock_lookup(os, fd, &bfd);
    }
    if (st == T_OS_OK) {
        t_os_be_sockerr_t e = t_os_be_sock_error(bfd);
        st = e.st;
        if (st == T_OS_OK) {
            *code = e.code;
        }
    }
    t_assert(((st != T_OS_OK) || ((t_u32)*code <= (t_u32)T_OS_ADDRINUSE)) ? T_TRUE : T_FALSE);
    return st;
}

/* timeout_ns in whole milliseconds, rounded up; -1 (no limit) from 2^31. */
static t_i32 os_poll_ms(t_u64 timeout_ns)
{
    static const t_u32 ns_per_ms = 1000000U;
    t_u32 rem = 0U;
    t_u64 ms = t_u64_divmod_u32(timeout_ns, ns_per_ms, &rem);
    t_i32 out = -1;

    if (rem != 0U) {
        ms = t_u64_add(ms, t_u64_from_u32(1U));
    }
    if ((t_u64_hi(ms) == 0U) && (t_u64_lo(ms) <= (t_u32)0x7FFFFFFFUL)) {
        out = (t_i32)t_u64_lo(ms);
    }
    t_assert((out >= -1) ? T_TRUE : T_FALSE);
    return out;
}

/* Check set's events and look up each handle into be; every revents 0. */
static t_os_status_t os_poll_args(const t_os_t *os, t_os_pollfd_t *set, t_u32 n,
                                  t_os_be_pollfd_t *be)
{
    static const t_u32 events_known = (t_u32)T_OS_POLL_IN | (t_u32)T_OS_POLL_OUT;
    t_os_status_t st = T_OS_OK;
    t_u32 i;

    for (i = 0U; (st == T_OS_OK) && (i < n); ++i) {
        set[i].revents = 0U;
        if ((set[i].events & ~events_known) != 0U) {
            st = T_OS_ERR_ARG;
        }
    }
    for (i = 0U; (st == T_OS_OK) && (i < n); ++i) {
        t_u32 flags = 0U;
        t_u32 s = 0U;
        st = os_lookup(os, set[i].fd, &be[i].bfd, &flags, &s);
        be[i].events = set[i].events;
        be[i].revents = 0U;
    }
    t_assert(((st != T_OS_OK) || (n <= (t_u32)T_OS_POLL_MAX)) ? T_TRUE : T_FALSE);
    return st;
}

/* Copy the known revents bits back into set; the count of ready entries. */
static t_u32 os_poll_back(t_os_pollfd_t *set, const t_os_be_pollfd_t *be, t_u32 n)
{
    static const t_u32 revents_known = 15U;
    t_u32 ready = 0U;
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        set[i].revents = be[i].revents & revents_known;
        if (set[i].revents != 0U) {
            ready = ready + 1U;
        }
    }
    t_assert((ready <= n) ? T_TRUE : T_FALSE);
    return ready;
}

t_os_status_t t_os_poll(const t_os_t *os, t_os_pollfd_t *set, t_u32 n, t_u64 timeout_ns,
                        t_u32 *ready)
{
    t_os_be_pollfd_t be[T_OS_POLL_MAX];
    t_os_status_t st = T_OS_ERR_ARG;

    if (ready != NULL) {
        *ready = 0U;
        if ((os != NULL) && ((set != NULL) || (n == 0U)) && (n <= (t_u32)T_OS_POLL_MAX)) {
            st = os_poll_args(os, set, n, be);
        }
    }
    if (st == T_OS_OK) {
        t_os_be_res_t res = t_os_be_poll(be, n, os_poll_ms(timeout_ns));
        st = res.st;
        if (st == T_OS_OK) {
            *ready = os_poll_back(set, be, n);
        }
    }
    if ((st != T_OS_OK) && (set != NULL) && (n <= (t_u32)T_OS_POLL_MAX)) {
        t_u32 i;
        for (i = 0U; i < n; ++i) {
            set[i].revents = 0U;
        }
    }
    t_assert(((st != T_OS_OK) || (*ready <= n)) ? T_TRUE : T_FALSE);
    return st;
}
