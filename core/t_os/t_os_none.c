/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/*
 * The none backend of core/t_os (CP 7.12; os_backend=none): lanes with no
 * OS backend yet (Windows until M12). Every call is unsupported and the
 * program end returns, so t_os_halt ends in the lane's trap.
 */

/* The program end of a lane without one: it returns. */
static void os_none_exit(int code)
{
    (void)code;
}

/* The program end: returns, so t_os_halt traps. */
void (*const t_os_be_exit)(int code) = os_none_exit;

/* An UNSUPPORTED result. */
static t_os_be_res_t os_none_unsupported(void)
{
    t_os_be_res_t res;

    res.st = T_OS_UNSUPPORTED;
    res.val = 0U;
    return res;
}

t_os_backend_t t_os_be_kind(void)
{
    return T_OS_BACKEND_NONE;
}

t_os_be_res_t t_os_be_open(t_bytes_t path, t_u32 flags)
{
    (void)path;
    (void)flags;
    return os_none_unsupported();
}

t_os_be_res_t t_os_be_temp(t_u32 seq)
{
    (void)seq;
    return os_none_unsupported();
}

t_os_be_res_t t_os_be_read(t_u32 bfd, t_bytes_mut_t buf)
{
    (void)bfd;
    (void)buf;
    return os_none_unsupported();
}

t_os_be_res_t t_os_be_write(t_u32 bfd, t_bytes_t buf)
{
    (void)bfd;
    (void)buf;
    return os_none_unsupported();
}

t_os_be_res_t t_os_be_seek(t_u32 bfd, t_i32 off, t_os_whence_t whence)
{
    (void)bfd;
    (void)off;
    (void)whence;
    return os_none_unsupported();
}

t_os_status_t t_os_be_close(t_u32 bfd)
{
    (void)bfd;
    return T_OS_UNSUPPORTED;
}

t_os_status_t t_os_be_clock(t_bool realtime, t_u64 *out)
{
    (void)realtime;
    (void)out;
    return T_OS_UNSUPPORTED;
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
    return os_none_unsupported();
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
    return os_none_unsupported();
}

t_os_status_t t_os_be_fp_round_set(t_u32 mode)
{
    (void)mode;
    return T_OS_UNSUPPORTED;
}

t_os_be_res_t t_os_be_fp_flags_get(void)
{
    return os_none_unsupported();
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
