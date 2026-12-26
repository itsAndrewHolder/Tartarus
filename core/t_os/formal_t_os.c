/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/*
 * CBMC proof for t_os (CP 7.12). L5 proves it once per backend variant
 * (posix, uart, none). In the posix variant the C library calls meet the
 * model OS (include/tartarus_cbmc_os.c), which refuses or answers with any
 * result that the call can have, so the proof holds for each of them. Over
 * PROOF_STEPS symbolic operations (open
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
 *     backend only touches buf[0 .. n-1] (the bytes after them keep their
 *     value), and two handles the model holds open are different;
 *   - argument checks: open with a flag set the model calls invalid, or a
 *     path with a NUL byte, is ERR_ARG and opens nothing;
 *   - halt: with a state it is never ERR_ARG, and no path continues past
 *     the program end (the checks after it are unreachable on every
 *     backend: _exit, t_rt_halt and the none backend's trap end the path).
 *   - signals (CP 7.15): the signal calls refuse bad arguments on every
 *     backend and answer only OK or ERR_IO on posix, and t_os_flag_take
 *     reports each set exactly once with the handler body's store of 1
 *     interleaved in any order (prove_flag_take). Not shown: that a watch
 *     that fails leaves the earlier action of the signal in place.
 */

/*
 * Sockets (CP 7.17): prove_addr proves the address pack and unpack round
 * trip both ways with no overflow. Pipes, the socket calls and poll are in
 * formal_t_os_calls.c and formal_t_os_poll.c, with a stand-in for the kernel
 * (CP 9.13m).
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

/* One read or write of up to 4 bytes; the bytes after them stay. */
static void step_io(t_bool is_write)
{
    t_u8 b[5] = { 0 };
    t_u32 idx = 0U;
    t_u32 n = t_nondet_u32() & 7U;
    t_u32 done = 99U;
    t_u32 need = (is_write == T_TRUE) ? 2U : 1U;
    t_u32 k;
    t_os_fd_t fd = pick_handle(&idx);
    t_os_status_t st;

    t_assume((n <= 4U) ? T_TRUE : T_FALSE);
    if (is_write == T_TRUE) {
        st = t_os_write(&g_os, fd, b, n, &done);
    } else {
        st = t_os_read(&g_os, fd, b, n, &done);
    }
    t_assert(((done <= n) && ((st == T_OS_OK) || (done == 0U))) ? T_TRUE : T_FALSE);
    for (k = 0U; k < 5U; ++k) {
        t_assert(((k < n) || (b[k] == 0U)) ? T_TRUE : T_FALSE);
    }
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

/* Clock errors preserve the output. UART units and status are fixed even
 * when the counter can return any 32-bit value. */
static void prove_clocks(void)
{
    t_u64 initial = t_u64_from_u32(t_nondet_u32());
    t_u64 out = initial;
    t_os_status_t st;
    t_os_backend_t kind = t_os_backend();

    t_assert((t_os_clock_mono(NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_clock_real(NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    if (t_nondet_bool() == T_TRUE) {
        st = t_os_clock_mono(&out);
    } else {
        st = t_os_clock_real(&out);
    }
    t_assert(((st == T_OS_OK) || (t_u64_eq(out, initial) == T_TRUE)) ? T_TRUE : T_FALSE);
    if (kind == T_OS_BACKEND_UART) {
        t_assert((t_os_clock_unit() == T_OS_UNIT_TICKS) ? T_TRUE : T_FALSE);
        t_assert(((st == T_OS_OK) && (t_u64_hi(out) == 0U)) ? T_TRUE : T_FALSE);
    } else if (kind == T_OS_BACKEND_NONE) {
        t_assert((t_os_clock_unit() == T_OS_UNIT_NONE) ? T_TRUE : T_FALSE);
        t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_os_clock_unit() == T_OS_UNIT_NS) ? T_TRUE : T_FALSE);
    }
}

/* A wait and a sleep of 1000 ns: the wait may wake, time out or be refused.
 * Outputs remain bounded even when the kernel outcome is arbitrary. Other
 * times, and the time that reaches the kernel, are left to the tests. */
static void prove_wait_notify(void)
{
    volatile t_u32 word = t_nondet_u32();
    t_u32 count = t_nondet_u32();
    t_u32 n = t_nondet_u32();
    t_bool woken = t_nondet_bool();
    t_u64 duration = t_u64_from_u32(1000U);
    t_os_backend_t kind = t_os_backend();
    t_os_status_t wait_st = t_os_wait(&word, t_nondet_u32(), duration, &woken);
    t_os_status_t notify_st = t_os_notify(&word, count, &n);
    t_os_status_t sleep_st = t_os_sleep(duration);

    t_assert((woken == ((wait_st == T_OS_OK) ? T_TRUE : T_FALSE)) ? T_TRUE : T_FALSE);
    t_assert(((notify_st == T_OS_OK) ? (n <= count) : (n == 0U)) ? T_TRUE : T_FALSE);
    t_assert(((notify_st == T_OS_ERR_RANGE) == (count > (t_u32)0x7FFFFFFFUL)) ? T_TRUE : T_FALSE);
    if (kind != T_OS_BACKEND_POSIX) {
        t_assert((wait_st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
        t_assert(((notify_st == T_OS_UNSUPPORTED) || (notify_st == T_OS_ERR_RANGE)) ? T_TRUE
                                                                                   : T_FALSE);
        t_assert((sleep_st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((sleep_st == T_OS_OK) || (sleep_st == T_OS_INTR) ||
                  (sleep_st == T_OS_ERR_RANGE) || (sleep_st == T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
        t_assert(((wait_st == T_OS_OK) || (wait_st == T_OS_INTR) || (wait_st == T_OS_AGAIN) ||
                  (wait_st == T_OS_TIMEDOUT) || (wait_st == T_OS_ERR_RANGE) ||
                  (wait_st == T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    }
}

/*
 * Out-of-range arguments (CP 8.22): no cast may give an enum or t_bool a
 * value outside its named constants (Rule 10.5), so the value's bytes are
 * written into the object at obj (size bytes), in the lane's byte order.
 * The result is the value that the object then holds.
 */
static t_u32 raw_store(t_u8 *obj, t_u32 size, t_u32 v)
{
    t_u32 probe = 1U;
    const t_u8 *first = (const t_u8 *)&probe;
    const t_bool little = (first[0] == 1U) ? T_TRUE : T_FALSE;
    t_u32 held = 0U;
    t_u32 k;

    t_assert((size > 0U) && (size <= 4U));
    for (k = 0U; k < size; ++k) {
        const t_u32 at = (little == T_TRUE) ? k : ((size - 1U) - k);
        const t_u32 byte = (v >> (8U * k)) & 0xFFU;

        obj[at] = (t_u8)byte;
        held = held | (byte << (8U * k));
    }
    return held;
}

/* A halt without a state comes back. Signal calls (CP 7.15) refuse what is
 * not a t_os_signal_t value (PIPE cannot be watched) and a NULL flag before
 * any backend runs; otherwise posix answers OK or ERR_IO and uart and none are
 * UNSUPPORTED. The generated tables and rt_sigaction answer
 * nondeterministically. */
static void prove_signal_calls(void)
{
    volatile t_u32 word = 0U;
    t_u32 raw = t_nondet_u32();
    t_os_signal_t sig = T_OS_SIG_INT;
    t_u32 op = t_nondet_u32() & 3U;
    t_bool with_flag = t_nondet_bool();
    t_os_backend_t kind = t_os_backend();
    t_bool bad;
    t_os_status_t st;

    t_assert((t_os_halt(NULL, 0U) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    raw = raw_store((t_u8 *)&sig, (t_u32)sizeof(sig), raw);
    if (op == 0U) {
        bad = ((raw >= 6U) || (with_flag == T_FALSE)) ? T_TRUE : T_FALSE;
        st = t_os_signal_watch(sig, (with_flag == T_TRUE) ? &word : NULL);
    } else {
        bad = (raw >= 7U) ? T_TRUE : T_FALSE;
        if (op == 1U) {
            st = t_os_signal_unwatch(sig);
        } else if (op == 2U) {
            st = t_os_signal_ignore(sig);
        } else {
            st = t_os_raise(sig);
        }
    }
    if (bad == T_TRUE) {
        t_assert((st == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    } else if (kind != T_OS_BACKEND_POSIX) {
        t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_OS_OK) || (st == T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    }
    /* The flag word is the caller's: no call writes it. */
    t_assert((word == 0U) ? T_TRUE : T_FALSE);
}

/* The flag protocol on every backend (CP 7.15). A handler body only ever
 * stores 1; here that store is a step of its own, interleaved with takes
 * in any order. Independent model: g_pending is whether a set happened
 * since the last take that reported one. Each take reports exactly
 * g_pending (no set is lost, none is reported twice) and leaves the flag 0.
 * The argument checks refuse NULLs and touch nothing else. */
static void prove_flag_take(void)
{
    volatile t_u32 flag = 0U;
    t_bool pending = T_FALSE;
    t_bool was_set = T_TRUE;
    t_u32 step;

    t_assert((t_os_flag_take(NULL, &was_set) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((was_set == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_os_flag_take(&flag, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_flag_take(NULL, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    for (step = 0U; step < (t_u32)PROOF_STEPS; ++step) {
        if (t_nondet_bool() == T_TRUE) {
            flag = 1U;
            pending = T_TRUE;
        } else {
            was_set = (t_nondet_bool() == T_TRUE) ? T_TRUE : T_FALSE;
            t_assert((t_os_flag_take(&flag, &was_set) == T_OS_OK) ? T_TRUE : T_FALSE);
            t_assert((was_set == pending) ? T_TRUE : T_FALSE);
            t_assert((flag == 0U) ? T_TRUE : T_FALSE);
            pending = T_FALSE;
        }
    }
}

/* FP environment calls (CP 7.16) refuse a mode above T_OS_FP_ZERO, a flag
 * mask outside T_OS_FP_ALL, a NULL output and an on that is not a t_bool
 * before any backend runs; otherwise posix answers OK (round_get ERR_IO
 * when the register holds no mode, ftz_set UNSUPPORTED where the table
 * has no bit) and uart and none UNSUPPORTED. The generated register reads
 * and writes and their bit table answer nondeterministically. A refused or
 * unsupported call leaves its output unchanged, and a read mask is within
 * T_OS_FP_ALL. */
static void prove_fp_calls(void)
{
    t_u32 raw = t_nondet_u32();
    t_u32 op = t_nondet_u32() & 7U;
    t_bool with_out = t_nondet_bool();
    t_os_backend_t kind = t_os_backend();
    t_os_fp_round_t mode = T_OS_FP_UP;
    t_u32 mask = 0xFFFFFFFFU;
    t_bool bad = T_FALSE;
    t_os_status_t st;

    if (op == 0U) {
        bad = (with_out == T_FALSE) ? T_TRUE : T_FALSE;
        st = t_os_fp_round_get((with_out == T_TRUE) ? &mode : NULL);
        t_assert(((st == T_OS_OK) || (mode == T_OS_FP_UP)) ? T_TRUE : T_FALSE);
    } else if (op == 1U) {
        t_os_fp_round_t want = T_OS_FP_NEAREST;

        raw = raw_store((t_u8 *)&want, (t_u32)sizeof(want), raw);
        bad = (raw > 3U) ? T_TRUE : T_FALSE;
        st = t_os_fp_round_set(want);
    } else if (op == 2U) {
        bad = (with_out == T_FALSE) ? T_TRUE : T_FALSE;
        st = t_os_fp_flags_get((with_out == T_TRUE) ? &mask : NULL);
        t_assert(((st != T_OS_OK) || (mask <= (t_u32)T_OS_FP_ALL)) ? T_TRUE : T_FALSE);
        t_assert(((st == T_OS_OK) || (mask == 0xFFFFFFFFU)) ? T_TRUE : T_FALSE);
    } else if (op == 3U) {
        bad = (raw > (t_u32)T_OS_FP_ALL) ? T_TRUE : T_FALSE;
        st = t_os_fp_flags_clear(raw);
    } else {
        t_bool ftz = T_FALSE;

        raw = raw_store((t_u8 *)&ftz, (t_u32)sizeof(ftz), raw);
        bad = (raw > 1U) ? T_TRUE : T_FALSE;
        st = t_os_fp_ftz_set(ftz);
    }
    if (bad == T_TRUE) {
        t_assert((st == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    } else if (kind != T_OS_BACKEND_POSIX) {
        t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    } else if (op == 0U) {
        t_assert(((st == T_OS_OK) || (st == T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    } else if (op >= 4U) {
        t_assert(((st == T_OS_OK) || (st == T_OS_UNSUPPORTED)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
    }
}

/* A symbolic byte and a symbolic 16-bit value. */
static t_u8 nondet_u8(void)
{
    return (t_u8)(t_nondet_u32() & 0xFFU);
}
static t_u16 nondet_u16(void)
{
    return (t_u16)(t_nondet_u32() & 0xFFFFU);
}

/* The record k names the address and port given: the 4 bytes of quad, or the
 * 8 words of w in network order; every byte beside them is 0. */
static void check_record(const t_os_sockaddr_t *k, const t_u16 *w, const t_u8 *quad, t_u16 port)
{
    const t_u32 from = (w == NULL) ? 0U : 4U;
    const t_u32 n = (w == NULL) ? 4U : 16U;
    t_u32 i;

    t_assert((k->family == ((w == NULL) ? 2U : 10U)) ? T_TRUE : T_FALSE);
    t_assert((((t_u32)k->port[0] * 256U) + (t_u32)k->port[1]) == (t_u32)port);
    for (i = 0U; i < 24U; ++i) {
        t_u32 want = 0U;

        if ((i >= from) && (i < (from + n))) {
            const t_u32 at = i - from;

            if (w == NULL) {
                want = (t_u32)quad[at];
            } else if ((at & 1U) == 0U) {
                want = (t_u32)w[at / 2U] / 256U;
            } else {
                want = (t_u32)w[at / 2U] % 256U;
            }
        }
        t_assert(((t_u32)k->rest[i] == want) ? T_TRUE : T_FALSE);
    }
}

/* Addresses (CP 7.17): every IPv4 or IPv6 address and port packs into the
 * record that check_record names (16 or 28 bytes) and unpacks to itself; any
 * record of any length either is refused or unpacks to an address that
 * packs back to the same family, port and address bytes in no more bytes;
 * a refused record leaves the address untouched. */
static void prove_addr(void)
{
    t_u16 w[8];
    t_u8 quad[4];
    t_os_addr_t a;
    t_os_addr_t b;
    t_os_sockaddr_t k;
    t_os_sockaddr_t k2;
    t_u32 len = 0U;
    t_u32 len2 = t_nondet_u32();
    t_u32 i;
    t_u16 port = nondet_u16();
    t_bool v6 = (t_nondet_u32() == 0U) ? T_TRUE : T_FALSE;

    if (v6 == T_TRUE) {
        for (i = 0U; i < 8U; ++i) {
            w[i] = nondet_u16();
        }
        t_assert((t_os_addr_v6(w, port, &a) == T_OS_OK) ? T_TRUE : T_FALSE);
    } else {
        for (i = 0U; i < 4U; ++i) {
            quad[i] = nondet_u8();
        }
        t_assert((t_os_addr_v4(quad[0], quad[1], quad[2], quad[3], port, &a) == T_OS_OK)
                     ? T_TRUE
                     : T_FALSE);
    }
    t_assert(((a.family == ((v6 == T_TRUE) ? T_OS_INET6 : T_OS_INET4)) && (a.port == port))
                 ? T_TRUE
                 : T_FALSE);
    t_assert((t_os_addr_pack(&a, &k, &len) == T_OS_OK) ? T_TRUE : T_FALSE);
    if (v6 == T_TRUE) {
        check_record(&k, w, NULL, port);
    } else {
        check_record(&k, NULL, quad, port);
    }
    t_assert((len == ((v6 == T_TRUE) ? 28U : 16U)) ? T_TRUE : T_FALSE);
    t_assert((len <= (t_u32)sizeof(t_os_sockaddr_t)) ? T_TRUE : T_FALSE);
    t_assert((t_os_addr_unpack(&k, len, &b) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert(((b.family == a.family) && (b.port == a.port)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 16U; ++i) {
        t_assert((b.ip[i] == a.ip[i]) ? T_TRUE : T_FALSE);
    }
    k2.family = nondet_u16();
    k2.port[0] = nondet_u8();
    k2.port[1] = nondet_u8();
    for (i = 0U; i < 24U; ++i) {
        k2.rest[i] = nondet_u8();
    }
    if (t_os_addr_unpack(&k2, len2, &b) == T_OS_OK) {
        t_u32 len3 = 0U;
        t_u32 from = (b.family == T_OS_INET4) ? 0U : 4U;
        t_u32 n = (b.family == T_OS_INET4) ? 4U : 16U;
        t_assert((t_os_addr_pack(&b, &k, &len3) == T_OS_OK) ? T_TRUE : T_FALSE);
        t_assert(((len3 <= len2) && (k.family == k2.family) && (k.port[0] == k2.port[0]) &&
                  (k.port[1] == k2.port[1]))
                     ? T_TRUE
                     : T_FALSE);
        for (i = 0U; i < n; ++i) {
            t_assert((k.rest[from + i] == k2.rest[from + i]) ? T_TRUE : T_FALSE);
        }
    } else {
        /* A refused record leaves the address as it was (a's copy). */
        t_assert(((b.family == a.family) && (b.port == a.port)) ? T_TRUE : T_FALSE);
        for (i = 0U; i < 16U; ++i) {
            t_assert((b.ip[i] == a.ip[i]) ? T_TRUE : T_FALSE);
        }
    }
}

/*
 * t_os_fini and t_os_open_count (CP 8.21a, Dir 4.13) on a fresh os: a
 * temporary file (opened or refused) is counted, fini closes it and reports
 * the leak, and the finished os refuses the next one (every other call that
 * opens a handle: prove_finished in formal_t_os_calls.c).
 */
static void prove_fini(void)
{
    t_os_t f;
    t_u8 b[1];
    t_u32 done = 0U;
    t_os_fd_t fd = 0U;
    t_os_fd_t again = 0U;
    t_os_status_t st;

    b[0] = 0U;
    t_assert((t_os_init(&f) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_os_open_count(&f) == 0U) ? T_TRUE : T_FALSE);
    st = t_os_temp_open(&f, &fd);
    t_assert((t_os_open_count(&f) == ((st == T_OS_OK) ? 1U : 0U)) ? T_TRUE : T_FALSE);
    t_assert((t_os_fini(&f) == ((st == T_OS_OK) ? T_OS_ERR_LEAK : T_OS_OK)) ? T_TRUE : T_FALSE);
    t_assert((t_os_open_count(&f) == 0U) ? T_TRUE : T_FALSE);
    if (st == T_OS_OK) {
        t_assert((t_os_read(&f, fd, b, 1U, &done) == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_temp_open(&f, &again) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_fini(&f) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_os_open_count(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_os_fini(NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
}

/*
 * The end of the symbolic run (CP 8.21a): the count equals the handles the
 * run left open, t_os_fini closes them and reports any, and none is open for
 * the L5 balance check.
 */
static void prove_end(void)
{
    t_u32 n = 0U;
    t_u32 k;

    for (k = 0U; k < (t_u32)PROOF_HANDLES; ++k) {
        if ((k < g_n_h) && (g_open[k] == T_TRUE)) {
            n = n + 1U;
        }
    }
    t_assert((t_os_open_count(&g_os) == n) ? T_TRUE : T_FALSE);
    t_assert((t_os_fini(&g_os) == ((n == 0U) ? T_OS_OK : T_OS_ERR_LEAK)) ? T_TRUE : T_FALSE);
    t_assert((t_os_open_count(&g_os) == 0U) ? T_TRUE : T_FALSE);
}

int main(void)
{
    t_u32 step;

    prove_addr();
    prove_clocks();
    prove_wait_notify();
    prove_signal_calls();
    prove_flag_take();
    prove_fp_calls();
    prove_fini();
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
    prove_end();
    return 0;
}
