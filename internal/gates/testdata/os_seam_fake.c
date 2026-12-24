/*
 * Host test only (TestOsSeamAnswers). The posix backend of t_os over a seam that
 * answers what the test says (CP 9.13j): what t_os_poll and t_os_read make of
 * a refusal and of an interrupted call, and how much one read asks for. No
 * lane can hold the buffer that the last one needs.
 */
#include <errno.h>
#include <stdio.h>

#include "t_os_backend.h"
#include "t_os_sys.h"

static int os_checks;
static int os_mismatches;
static t_isys fake_poll;
static t_isys fake_read; /* below 0: that refusal; else all that was asked */
static t_u32 asked;

t_isys t_os_sys_poll(void *fds, t_u32 n, t_i32 timeout)
{
    (void)fds;
    (void)n;
    (void)timeout;
    return fake_poll;
}

t_isys t_os_sys_read(t_i32 fd, t_u8 *buf, t_u32 n)
{
    (void)fd;
    (void)buf;
    asked = n;
    return (fake_read < 0) ? fake_read : (t_isys)n;
}

static void check(const char *what, unsigned long got, unsigned long want)
{
    os_checks++;
    if (got != want) {
        os_mismatches++;
    }
    printf("%s %s: got %lu want %lu\n", (got == want) ? "ok" : "MISMATCH", what, got, want);
}

int main(void)
{
    t_os_t os;
    t_os_pollfd_t p;
    t_u8 b[1];
    t_u32 ready = 9U;
    t_u32 done = 9U;

    (void)t_os_init(&os);
    p.fd = T_OS_STDOUT;
    p.events = T_OS_POLL_OUT;
    p.revents = 9U;
    fake_poll = -(t_isys)EINTR;
    check("poll EINTR", t_os_poll(&os, &p, 1U, t_u64_from_u32(0U), &ready), T_OS_INTR);
    check("ready", ready, 0U);
    check("revents", p.revents, 0U);
    fake_poll = -(t_isys)ENOMEM;
    check("poll ENOMEM", t_os_poll(&os, &p, 1U, t_u64_from_u32(0U), &ready), T_OS_ERR_IO);
    fake_read = 0;
    check("read 2^30+1", t_os_read(&os, T_OS_STDIN, b, 0x40000001U, &done), T_OS_OK);
    check("asked", asked, 0x40000000U);
    check("done", done, 0x40000000U);
    fake_read = -(t_isys)EINTR;
    done = 9U;
    check("read EINTR", t_os_read(&os, T_OS_STDIN, b, 1U, &done), T_OS_ERR_IO);
    check("done after EINTR", done, 0U);
    printf("%d checks\nT_DIFF:os_seam_mismatches=%d\n", os_checks, os_mismatches);
    return (os_mismatches == 0) ? 0 : 1;
}
