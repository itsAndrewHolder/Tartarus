/* Hosted oracle only, CP 7.17 (t_os socket seam); built -std=gnu99 against the
 * generated .S thunks, one line per check: (a) the sockopt table and the
 * socket/flag/shutdown constants; (b) a TCP exchange (listen, fcntl, poll,
 * SO_ERROR, accept4 peer bytes, sendto/recvfrom, shutdown's EPIPE, the peer's
 * EOF); (c) the refused connect, blocking then nonblocking; (d) a UDP round
 * trip with both sender addresses; (e) poll's 1 ms timeout; (f) shutdown on a
 * closed descriptor. Then "T_DIFF:os_socket_mismatches=<n>"; exit 0 only when
 * it is 0. */
#define _GNU_SOURCE
#include <sys/socket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
#include <poll.h>
#include <fcntl.h>
#include <errno.h>
#include <string.h>
#include <stdio.h>
#include <unistd.h>
#include "t_os_sys.h"

static int os_checks;
static int os_mismatches;

static void os_check(const char *what, int ok)
{
    os_checks++;
    if (!ok) {
        os_mismatches++;
    }
    printf("%s %s\n", ok ? "ok" : "MISMATCH", what);
}

static void os_check_long(const char *what, long got, long want)
{
    os_checks++;
    if (got != want) {
        os_mismatches++;
    }
    printf("%s %s: got %ld want %ld\n", (got == want) ? "ok" : "MISMATCH", what,
           got, want);
}

/* 127.0.0.1 with the given port (0: the kernel picks one). */
static void os_fill(struct sockaddr_in *a, t_u32 port)
{
    memset(a, 0, sizeof *a);
    a->sin_family = AF_INET;
    a->sin_port = htons((unsigned short)port);
    a->sin_addr.s_addr = htonl(INADDR_LOOPBACK);
}

/* The local port libc sees on a thunk or libc socket: 0, or -1. */
static long os_port(int fd, t_u32 *port)
{
    struct sockaddr_in a;
    socklen_t len = (socklen_t)sizeof a;

    memset(&a, 0, sizeof a);
    if (getsockname(fd, (struct sockaddr *)&a, &len) != 0) {
        return -1L;
    }
    *port = (t_u32)ntohs(a.sin_port);
    return 0L;
}

/* (a) The CPU's table entries and the constants the seam's rules name. */
static void os_compare_constants(void)
{
    os_check_long("sockopt[SOL_SOCKET] is SOL_SOCKET", (long)t_os_sys_sockopt[T_OS_SYS_SOL_SOCKET], (long)SOL_SOCKET);
    os_check_long("sockopt[SO_ERROR] is SO_ERROR", (long)t_os_sys_sockopt[T_OS_SYS_SO_ERROR], (long)SO_ERROR);
    os_check_long("SOCK_STREAM is 1", (long)SOCK_STREAM, 1L);
    os_check_long("SOCK_DGRAM is 2", (long)SOCK_DGRAM, 2L);
    os_check_long("MSG_NOSIGNAL is 0x4000", (long)MSG_NOSIGNAL, 0x4000L);
    os_check_long("SHUT_RD is 0", (long)SHUT_RD, 0L);
    os_check_long("SHUT_WR is 1", (long)SHUT_WR, 1L);
    os_check_long("SHUT_RDWR is 2", (long)SHUT_RDWR, 2L);
}

/* (b) A thunk listener, a libc client, and the whole TCP exchange. */
static void os_compare_tcp(void)
{
    t_i32 lfd, cfd, afd, val;
    struct sockaddr_in a, peer, mine;
    socklen_t mlen;
    t_u32 port, alen, vlen;
    struct pollfd pfd;
    t_u8 buf[8];
    long r;
    lfd = (t_i32)t_os_sys_socket((t_i32)AF_INET, (t_i32)SOCK_STREAM, 0);
    os_check("thunk socket(AF_INET, SOCK_STREAM, 0)", lfd >= 0);
    os_fill(&a, 0U);
    os_check_long("thunk bind 127.0.0.1:0", t_os_sys_bind(lfd, &a, (t_u32)sizeof a), 0L);
    os_check_long("thunk listen(lfd, 1)", t_os_sys_listen(lfd, 1), 0L);
    os_check_long("libc getsockname reads the listener's port", os_port(lfd, &port), 0L);
    os_check("the listener's port is nonzero", port != 0U);
    cfd = (t_i32)socket(AF_INET, SOCK_STREAM, 0);
    os_check("libc client socket", cfd >= 0);
    r = t_os_sys_fcntl(cfd, (t_i32)F_GETFL, 0U);
    os_check("thunk fcntl F_GETFL returns the status flags", r >= 0);
    os_check_long("thunk fcntl F_SETFL with O_NONBLOCK", t_os_sys_fcntl(cfd, (t_i32)F_SETFL, (t_u32)(r | (long)O_NONBLOCK)), 0L);
    r = (long)fcntl(cfd, F_GETFL, 0);
    os_check("libc fcntl F_GETFL shows O_NONBLOCK", (r >= 0) && ((r & (long)O_NONBLOCK) != 0));
    os_fill(&a, port);
    errno = 0;
    r = (long)connect(cfd, (struct sockaddr *)&a, (socklen_t)sizeof a);
    os_check("libc connect gives 0 or EINPROGRESS", (r == 0) || ((r == -1L) && (errno == EINPROGRESS)));
    pfd.fd = cfd; pfd.events = POLLOUT; pfd.revents = 0;
    os_check_long("thunk poll waits for the connection", t_os_sys_poll(&pfd, 1U, 5000), 1L);
    os_check("thunk poll reports POLLOUT", (pfd.revents & POLLOUT) != 0);
    val = -1;
    vlen = (t_u32)sizeof val;
    os_check_long("thunk getsockopt(SO_ERROR via the table)", t_os_sys_getsockopt(cfd, t_os_sys_sockopt[T_OS_SYS_SOL_SOCKET], t_os_sys_sockopt[T_OS_SYS_SO_ERROR], &val, &vlen), 0L);
    os_check_long("SO_ERROR is 0 on the connected client", (long)val, 0L);
    os_check_long("getsockopt leaves the length at 4", (long)vlen, 4L);
    memset(&peer, 0, sizeof peer);
    alen = (t_u32)sizeof peer;
    afd = (t_i32)t_os_sys_accept4(lfd, &peer, &alen, 0);
    os_check("thunk accept4(lfd, &peer, &len, 0)", afd >= 0);
    os_check_long("accept4 writes the peer length", (long)alen, 16L);
    mlen = (socklen_t)sizeof mine;
    memset(&mine, 0, sizeof mine);
    os_check_long("libc getsockname reads the client's local address", (long)getsockname(cfd, (struct sockaddr *)&mine, &mlen), 0L);
    os_check("accept4's peer bytes equal the client's local address", (memcmp(&peer, &mine, sizeof peer) == 0) && (alen == 16U));
    os_check_long("libc send 'ping'", (long)send(cfd, "ping", (size_t)4, 0), 4L);
    pfd.fd = afd; pfd.events = POLLIN; pfd.revents = 0;
    os_check_long("thunk poll waits for the request", t_os_sys_poll(&pfd, 1U, 5000), 1L);
    os_check("thunk poll reports POLLIN", (pfd.revents & POLLIN) != 0);
    memset(buf, 0, sizeof buf);
    os_check_long("thunk recvfrom(fd, buf, 8, 0, NULL, NULL)", t_os_sys_recvfrom(afd, buf, 8U, 0, NULL, NULL), 4L);
    os_check("thunk recvfrom read 'ping'", memcmp(buf, "ping", 4) == 0);
    os_check_long("thunk sendto(fd, 'ping', 4, MSG_NOSIGNAL, NULL, 0)", t_os_sys_sendto(afd, (const t_u8 *)"ping", 4U, (t_i32)MSG_NOSIGNAL, NULL, 0U), 4L);
    pfd.fd = cfd; pfd.events = POLLIN; pfd.revents = 0;
    os_check_long("libc poll sees the reply", (long)poll(&pfd, 1, 5000), 1L);
    memset(buf, 0, sizeof buf);
    os_check_long("libc recv reads the reply", (long)recv(cfd, buf, (size_t)8, 0), 4L);
    os_check("libc recv read 'ping'", memcmp(buf, "ping", 4) == 0);
    os_check_long("thunk shutdown(client, SHUT_WR)", t_os_sys_shutdown(cfd, (t_i32)SHUT_WR), 0L);
    os_check_long("thunk sendto after the shut-down write is -EPIPE", t_os_sys_sendto(cfd, (const t_u8 *)"ping", 4U, (t_i32)MSG_NOSIGNAL, NULL, 0U), -(long)EPIPE);
    os_check_long("thunk recvfrom on the accepted fd sees EOF", t_os_sys_recvfrom(afd, buf, 8U, 0, NULL, NULL), 0L);
    os_check_long("the accepted fd closes", (long)close(afd), 0L);
    os_check_long("the client closes", (long)close(cfd), 0L);
    os_check_long("the listener closes", (long)close(lfd), 0L);
}

/* (c) A bound but unlistened port refuses: blocking, then nonblocking. */
static void os_compare_refused(void)
{
    t_i32 dfd, cfd;
    struct sockaddr_in a;
    t_u32 port;
    long r;
    dfd = (t_i32)socket(AF_INET, SOCK_STREAM, 0);
    os_check("libc socket for the unlistened port", dfd >= 0);
    os_fill(&a, 0U);
    os_check_long("libc binds 127.0.0.1:0 without listen", (long)bind(dfd, (struct sockaddr *)&a, (socklen_t)sizeof a), 0L);
    os_check_long("libc getsockname reads the unlistened port", os_port(dfd, &port), 0L);
    os_check("the unlistened port is nonzero", port != 0U);
    cfd = (t_i32)t_os_sys_socket((t_i32)AF_INET, (t_i32)SOCK_STREAM, 0);
    os_check("thunk socket for the blocking connect", cfd >= 0);
    os_fill(&a, port);
    os_check_long("thunk blocking connect is -ECONNREFUSED", t_os_sys_connect(cfd, &a, (t_u32)sizeof a), -(long)ECONNREFUSED);
    os_check_long("the blocking client closes", (long)close(cfd), 0L);
    cfd = (t_i32)t_os_sys_socket((t_i32)AF_INET, (t_i32)SOCK_STREAM, 0);
    os_check("thunk socket for the nonblocking connect", cfd >= 0);
    r = t_os_sys_fcntl(cfd, (t_i32)F_GETFL, 0U);
    os_check("thunk fcntl F_GETFL on the nonblocking client", r >= 0);
    os_check_long("thunk fcntl F_SETFL with O_NONBLOCK", t_os_sys_fcntl(cfd, (t_i32)F_SETFL, (t_u32)(r | (long)O_NONBLOCK)), 0L);
    os_fill(&a, port);
    r = t_os_sys_connect(cfd, &a, (t_u32)sizeof a);
    os_check("thunk nonblocking connect is -EINPROGRESS or -ECONNREFUSED", (r == -(long)EINPROGRESS) || (r == -(long)ECONNREFUSED));
    if (r == -(long)EINPROGRESS) {
        struct pollfd pfd;
        t_u32 vlen = (t_u32)sizeof(t_i32);
        t_i32 val = -1;

        pfd.fd = cfd; pfd.events = POLLOUT; pfd.revents = 0;
        os_check_long("thunk poll waits for the failed connect", t_os_sys_poll(&pfd, 1U, 5000), 1L);
        os_check_long("thunk getsockopt(SO_ERROR) on the refused client", t_os_sys_getsockopt(cfd, t_os_sys_sockopt[T_OS_SYS_SOL_SOCKET], t_os_sys_sockopt[T_OS_SYS_SO_ERROR], &val, &vlen), 0L);
        os_check_long("SO_ERROR is ECONNREFUSED", (long)val, (long)ECONNREFUSED);
    }
    os_check_long("the nonblocking client closes", (long)close(cfd), 0L);
    os_check_long("the unlistened socket closes", (long)close(dfd), 0L);
}

/* (d) A UDP round trip between a thunk socket and a libc one, then (e) the
 * idle thunk socket's 1 ms poll timeout. */
static void os_compare_udp(void)
{
    t_i32 sfd, ufd;
    struct sockaddr_in a, from, mine;
    socklen_t mlen;
    t_u32 port, flen;
    struct pollfd pfd;
    t_u8 buf[16];
    sfd = (t_i32)t_os_sys_socket((t_i32)AF_INET, (t_i32)SOCK_DGRAM, 0);
    os_check("thunk UDP socket", sfd >= 0);
    os_fill(&a, 0U);
    os_check_long("thunk bind 127.0.0.1:0 (UDP)", t_os_sys_bind(sfd, &a, (t_u32)sizeof a), 0L);
    os_check_long("libc getsockname reads the thunk UDP port", os_port(sfd, &port), 0L);
    os_check("the thunk UDP port is nonzero", port != 0U);
    ufd = (t_i32)socket(AF_INET, SOCK_DGRAM, 0);
    os_check("libc UDP socket", ufd >= 0);
    os_fill(&a, 0U);
    os_check_long("libc binds 127.0.0.1:0 (UDP)", (long)bind(ufd, (struct sockaddr *)&a, (socklen_t)sizeof a), 0L);
    os_fill(&a, port);
    os_check_long("libc sendto the thunk UDP socket", (long)sendto(ufd, "dgram", (size_t)5, 0, (struct sockaddr *)&a, (socklen_t)sizeof a), 5L);
    pfd.fd = sfd; pfd.events = POLLIN; pfd.revents = 0;
    os_check_long("thunk poll waits for the datagram", t_os_sys_poll(&pfd, 1U, 5000), 1L);
    os_check("thunk poll reports POLLIN", (pfd.revents & POLLIN) != 0);
    memset(&from, 0, sizeof from);
    memset(buf, 0, sizeof buf);
    flen = (t_u32)sizeof from;
    os_check_long("thunk recvfrom reads 5 bytes", t_os_sys_recvfrom(sfd, buf, 8U, 0, &from, &flen), 5L);
    os_check("thunk recvfrom read 'dgram'", memcmp(buf, "dgram", 5) == 0);
    os_check_long("recvfrom writes the sender's length", (long)flen, 16L);
    mlen = (socklen_t)sizeof mine;
    memset(&mine, 0, sizeof mine);
    os_check_long("libc getsockname reads the libc UDP address", (long)getsockname(ufd, (struct sockaddr *)&mine, &mlen), 0L);
    os_check("recvfrom's sender bytes equal the libc UDP address", (memcmp(&from, &mine, sizeof from) == 0) && (flen == 16U));
    os_check_long("thunk sendto back to the sender", t_os_sys_sendto(sfd, (const t_u8 *)"dgram", 5U, 0, &from, (t_u32)sizeof from), 5L);
    memset(buf, 0, sizeof buf);
    os_check_long("libc recvfrom reads the reply", (long)recvfrom(ufd, buf, (size_t)8, 0, NULL, NULL), 5L);
    os_check("libc recvfrom read 'dgram'", memcmp(buf, "dgram", 5) == 0);
    /* (e) Nothing is queued any more, so the timeout expires: 0. */
    pfd.fd = sfd; pfd.events = POLLIN; pfd.revents = 0;
    os_check_long("thunk poll times out on the idle UDP socket", t_os_sys_poll(&pfd, 1U, 1), 0L);
    os_check("the timed-out poll reports no events", pfd.revents == 0);
    os_check_long("the thunk UDP socket closes", (long)close(sfd), 0L);
    os_check_long("the libc UDP socket closes", (long)close(ufd), 0L);
}

/* (f) A descriptor already closed is EBADF. */
static void os_compare_closed(void)
{
    t_i32 fd = (t_i32)t_os_sys_socket((t_i32)AF_INET, (t_i32)SOCK_DGRAM, 0);

    os_check("thunk socket for the closed-descriptor check", fd >= 0);
    os_check_long("the descriptor closes", (long)close(fd), 0L);
    os_check_long("thunk shutdown on the closed descriptor is -EBADF", t_os_sys_shutdown(fd, (t_i32)SHUT_RDWR), -(long)EBADF);
}

int main(void)
{
    os_compare_constants();
    os_compare_tcp();
    os_compare_refused();
    os_compare_udp();
    os_compare_closed();
    printf("socket calls agree with the hosted oracle: %d checks\n", os_checks);
    printf("T_DIFF:os_socket_mismatches=%d\n", os_mismatches);
    return (os_mismatches == 0) ? 0 : 1;
}
