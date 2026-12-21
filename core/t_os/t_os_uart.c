/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"
#include "tartarus_cycles.h"
#include "tartarus_rt_asm.h"

/*
 * The UART backend of core/t_os (CP 7.12; os_backend=uart): bare guest
 * lanes whose console is a UART. A write goes through t_rt_write, the
 * lane's one console loop (DOS COM1 in arch/dos/t_rt_port.c, LEON3
 * APBUART in arch/leon3/leon3_runtime.c), which sends '\n' as "\r\n" and
 * ignores the descriptor; the program end is t_rt_halt
 * (arch/dos/t_os_uart.c, arch/leon3/t_os_uart.c). There is no file
 * system: open, read, seek and the temporary file are unsupported, so only
 * the standard handles exist.
 */

/* The program end: the lane's exit marker, then the halt. t_rt_halt takes
 * the runtime ABI word t_irt; t_os_halt passes a t_u8 status, which fits. */
static void os_uart_exit(t_i32 code)
{
    t_rt_halt((t_irt)code);
}

/* The program end through the runtime's halt. */
void (*const t_os_be_exit)(t_i32 code) = &os_uart_exit;

/* An UNSUPPORTED result. */
static t_os_be_res_t os_uart_unsupported(void)
{
    t_os_be_res_t res;

    res.st = T_OS_UNSUPPORTED;
    res.val = 0U;
    return res;
}

t_os_backend_t t_os_be_kind(void)
{
    return T_OS_BACKEND_UART;
}

t_os_status_t t_os_be_clock(t_bool realtime, t_u64 *out)
{
    (void)realtime;
    if (out == NULL) {
        return T_OS_ERR_ARG;
    }
    /* The DOS and LEON3 counter ABIs have a zero high word. */
    *out = t_u64_from_u32(t_cycles_lo());
    return T_OS_OK;
}

t_os_status_t t_os_be_sleep(t_u64 ns)
{
    (void)ns;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_wait(const volatile t_u32 *word, t_u32 expected, t_u64 timeout_ns)
{
    (void)word;
    (void)expected;
    (void)timeout_ns;
    return T_OS_UNSUPPORTED;
}

t_os_be_res_t t_os_be_notify(const volatile t_u32 *word, t_u32 count)
{
    (void)word;
    (void)count;
    return os_uart_unsupported();
}

t_os_be_res_t t_os_be_open(t_bytes_t path, t_u32 flags)
{
    (void)path;
    (void)flags;
    return os_uart_unsupported();
}

t_os_status_t t_os_be_unlink(t_bytes_t path)
{
    (void)path;
    return T_OS_UNSUPPORTED;
}

t_os_be_res_t t_os_be_temp(t_u32 seq)
{
    (void)seq;
    return os_uart_unsupported();
}

t_os_be_res_t t_os_be_read(t_u32 bfd, t_bytes_mut_t buf)
{
    (void)bfd;
    (void)buf;
    return os_uart_unsupported();
}

t_os_be_res_t t_os_be_write(t_u32 bfd, t_bytes_t buf)
{
    t_os_be_res_t res;
    t_isys r;

    res.st = T_OS_ERR_IO;
    res.val = 0U;
    /* No file handle exists here, so only stdout and stderr reach a write. */
    t_assert(((bfd == (t_u32)T_OS_STDOUT) || (bfd == (t_u32)T_OS_STDERR)) ? T_TRUE : T_FALSE);
    /* SAFETY: char view of the caller's buf.len-byte buffer (character type exception). */
    r = t_rt_write((t_irt)bfd, (const char *)buf.ptr, (t_usys)buf.len);
    if ((r >= 0L) && ((t_usys)r <= (t_usys)buf.len)) {
        res.st = T_OS_OK;
        res.val = (t_u32)r;
    }
    return res;
}

t_os_be_res_t t_os_be_seek(t_u32 bfd, t_i32 off, t_os_whence_t whence)
{
    (void)bfd;
    (void)off;
    (void)whence;
    return os_uart_unsupported();
}

t_os_status_t t_os_be_close(t_u32 bfd)
{
    (void)bfd;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_signal(t_u32 sig, t_os_be_sigact_t how, t_os_be_flag_t flag)
{
    (void)sig;
    (void)how;
    (void)flag;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_raise(t_u32 sig)
{
    (void)sig;
    return T_OS_UNSUPPORTED;
}

t_os_be_pipe_t t_os_be_pipe(void)
{
    t_os_be_pipe_t res;

    res.st = T_OS_UNSUPPORTED;
    res.rd = 0U;
    res.wr = 0U;
    return res;
}

/* No FP environment (CP 7.16): the backend cannot reach the register. */
t_os_be_res_t t_os_be_fp_round_get(void)
{
    return os_uart_unsupported();
}

t_os_status_t t_os_be_fp_round_set(t_u32 mode)
{
    (void)mode;
    return T_OS_UNSUPPORTED;
}

t_os_be_res_t t_os_be_fp_flags_get(void)
{
    return os_uart_unsupported();
}

t_os_status_t t_os_be_fp_flags_clear(t_u32 mask)
{
    (void)mask;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_fp_ftz_set(t_bool on)
{
    (void)on;
    return T_OS_UNSUPPORTED;
}

/* No sockets and no readiness polling (CP 7.17). */
t_os_be_res_t t_os_be_sock_open(t_u32 family, t_u32 type)
{
    (void)family;
    (void)type;
    return os_uart_unsupported();
}

t_os_status_t t_os_be_sock_bind(t_u32 bfd, t_os_addr_t addr)
{
    (void)bfd;
    (void)addr;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_sock_listen(t_u32 bfd, t_u32 backlog)
{
    (void)bfd;
    (void)backlog;
    return T_OS_UNSUPPORTED;
}

t_os_be_conn_t t_os_be_sock_accept(t_u32 bfd)
{
    t_os_be_conn_t c;

    (void)bfd;
    c.st = T_OS_UNSUPPORTED;
    c.bfd = 0U;
    (void)t_os_addr_v4(0U, 0U, 0U, 0U, 0U, &c.peer);
    return c;
}

t_os_status_t t_os_be_sock_connect(t_u32 bfd, t_os_addr_t addr)
{
    (void)bfd;
    (void)addr;
    return T_OS_UNSUPPORTED;
}

t_os_be_res_t t_os_be_sock_send(t_u32 bfd, t_bytes_t buf, const t_os_addr_t *to)
{
    (void)bfd;
    (void)buf;
    (void)to;
    return os_uart_unsupported();
}

t_os_be_recv_t t_os_be_sock_recv(t_u32 bfd, t_bytes_mut_t buf, t_bool want_from)
{
    t_os_be_recv_t r;

    (void)bfd;
    (void)buf;
    (void)want_from;
    r.st = T_OS_UNSUPPORTED;
    r.n = 0U;
    (void)t_os_addr_v4(0U, 0U, 0U, 0U, 0U, &r.from);
    return r;
}

t_os_status_t t_os_be_sock_shutdown(t_u32 bfd, t_u32 how)
{
    (void)bfd;
    (void)how;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_sock_nonblock(t_u32 bfd, t_bool on)
{
    (void)bfd;
    (void)on;
    return T_OS_UNSUPPORTED;
}

t_os_be_sockerr_t t_os_be_sock_error(t_u32 bfd)
{
    t_os_be_sockerr_t e;

    (void)bfd;
    e.st = T_OS_UNSUPPORTED;
    e.code = T_OS_UNSUPPORTED;
    return e;
}

/* Nothing is ready: every revents is 0. */
t_os_be_res_t t_os_be_poll(t_os_be_pollfd_t *set, t_u32 n, t_i32 timeout_ms)
{
    t_u32 i;

    (void)timeout_ms;
    for (i = 0U; i < n; ++i) {
        set[i].revents = 0U;
    }
    return os_uart_unsupported();
}

t_os_status_t t_os_be_create(t_u32 bytes, t_os_entry_t entry, void *arg, t_os_thread_t *th)
{
    (void)bytes;
    t_assert((entry.run != NULL) ? T_TRUE : T_FALSE);
    (void)arg;
    t_assert((th->live == T_FALSE) ? T_TRUE : T_FALSE);
    th->live = T_FALSE;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_join(const t_os_thread_t *th)
{
    (void)th;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_class(const t_os_thread_t *th, t_u32 prio, t_bool rt)
{
    (void)th;
    (void)prio;
    (void)rt;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_pin(const t_u32 *mask)
{
    (void)mask;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_allowed(t_u32 *mask)
{
    mask[0] = 0U;
    return T_OS_UNSUPPORTED;
}
