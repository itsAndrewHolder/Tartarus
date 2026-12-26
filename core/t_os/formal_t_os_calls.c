/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include <errno.h>
#include <unistd.h>
#include "t_os_backend.h"
#include "t_os_sys.h"
#include "tartarus_os_sys.h"

/*
 * CBMC proofs of t_os_seek, t_os_unlink, t_os_pipe, the socket calls and
 * t_os_write on a socket (CP 9.13m), once per backend variant. On posix each
 * works on a handle that this state opened; on uart and none no file and no
 * socket can be opened, so there each call can only refuse.
 *   - seek and unlink meet the model OS (include/tartarus_cbmc_os.c), which
 *     answers T_OS_SEEK_SET with the position asked for or a refusal, and
 *     everything else with anything. t_model_seek says what it answered;
 *   - pipe and the socket calls end in system-call entries that are assembly.
 *     The functions below stand for the kernel there: they keep which entry
 *     was called and with what, answer with any number of 31 bits and a sign,
 *     and write anything where a kernel writes (the two descriptors of a pipe,
 *     a peer's address and its length, received bytes, a pending error). The
 *     proof then says which status, handle, address or count that answer has
 *     to give;
 *   - nonblock reads and sets the descriptor's status flags in the model OS;
 *   - with every handle in use, and with a finished os, no call that opens one
 *     reaches the kernel.
 * Not shown: that the bytes of a path to open and of an address on its way out
 * arrive at the OS unchanged (prove_addr in formal_t_os.c proves the packing),
 * and the call numbers, which are a generated table outside the proof; that read,
 * write, lseek and close name the descriptor of their handle (the model OS
 * answers them for any); and that an accepted connection whose peer has no
 * address t_os can read is closed again. test_t_os.c and TestOsSockets make
 * the real calls.
 */

/* The entries that have a stand-in. */
enum {
    CALL_PIPE = 1,
    CALL_SOCKET,
    CALL_CONNECT,
    CALL_BIND,
    CALL_LISTEN,
    CALL_ACCEPT,
    CALL_SEND,
    CALL_RECV,
    CALL_SHUTDOWN,
    CALL_ERROR
};

/* Linux's MSG_NOSIGNAL: a send to a dead connection raises no signal. */
enum { NO_SIGNAL = 0x4000 };

/* The kernel's side: its next answer, the calls so far, which entry the last
 * one took and what it brought (the descriptor or the domain; the address's
 * size, the backlog, the count of bytes, the flags, the type or the option and
 * its level), and what the
 * kernel writes where a pointer leads. */
typedef struct kernel_s {
    t_isys answer;
    t_u32 calls;
    t_u32 entry;
    t_usys fd;
    t_usys number;
    t_usys size;
    t_i32 ends[2];
    t_os_sockaddr_t peer;
    t_u32 peer_len;
    t_u8 bytes[2];
    t_i32 pending;
    t_u32 pending_len;
} kernel_t;

static kernel_t g_kernel;

/* One more call. */
static void kernel_called(t_u32 entry, t_usys fd, t_usys number)
{
    g_kernel.calls = g_kernel.calls + 1U;
    g_kernel.entry = entry;
    g_kernel.fd = fd;
    g_kernel.number = number;
}

/* T_TRUE when there were so many calls and the last one was this. */
static t_bool asked(t_u32 calls, t_u32 entry, t_u32 fd, t_u32 number)
{
    return ((g_kernel.calls == calls) && (g_kernel.entry == entry) &&
            (g_kernel.fd == (t_usys)fd) && (g_kernel.number == (t_usys)number)) ? T_TRUE : T_FALSE;
}

t_isys t_os_sys_k_socket(t_usys nr, t_usys domain, t_usys type, t_usys protocol)
{
    (void)nr;
    t_assert((protocol == 0UL) ? T_TRUE : T_FALSE);
    kernel_called((t_u32)CALL_SOCKET, domain, type);
    return g_kernel.answer;
}

t_isys t_os_sys_k_connect(t_usys nr, t_usys fd, const void *addr, t_usys len)
{
    (void)nr;
    t_assert((addr != NULL) ? T_TRUE : T_FALSE);
    kernel_called((t_u32)CALL_CONNECT, fd, len);
    return g_kernel.answer;
}

t_isys t_os_sys_k_bind(t_usys nr, t_usys fd, const void *addr, t_usys len)
{
    (void)nr;
    t_assert((addr != NULL) ? T_TRUE : T_FALSE);
    kernel_called((t_u32)CALL_BIND, fd, len);
    return g_kernel.answer;
}

t_isys t_os_sys_k_listen(t_usys nr, t_usys fd, t_usys backlog)
{
    (void)nr;
    kernel_called((t_u32)CALL_LISTEN, fd, backlog);
    return g_kernel.answer;
}

t_isys t_os_sys_k_shutdown(t_usys nr, t_usys fd, t_usys how)
{
    (void)nr;
    kernel_called((t_u32)CALL_SHUTDOWN, fd, how);
    return g_kernel.answer;
}

t_isys t_os_sys_k_pipe2(t_usys nr, t_i32 *fds, t_usys flags)
{
    (void)nr;
    kernel_called((t_u32)CALL_PIPE, 0UL, flags);
    fds[0] = g_kernel.ends[0];
    fds[1] = g_kernel.ends[1];
    return g_kernel.answer;
}

/* The kernel takes a record of at least *len bytes and says how long the
 * peer's address is, which may be more. */
static void kernel_gives_peer(void *addr, t_u32 *len)
{
    t_assert(((addr != NULL) && (len != NULL)) ? T_TRUE : T_FALSE);
    t_assert((*len == (t_u32)sizeof(g_kernel.peer)) ? T_TRUE : T_FALSE);
    t_model_copy(addr, 0U, &g_kernel.peer, 0U, (t_u32)sizeof(g_kernel.peer));
    *len = g_kernel.peer_len;
}

t_isys t_os_sys_k_accept4(t_usys nr, t_usys fd, void *addr, t_u32 *len, t_usys flags)
{
    (void)nr;
    kernel_called((t_u32)CALL_ACCEPT, fd, flags);
    kernel_gives_peer(addr, len);
    return g_kernel.answer;
}

t_isys t_os_sys_k_sendto(t_usys nr, t_usys fd, const t_u8 *buf, t_usys n, t_usys flags,
                         const void *addr, t_usys len)
{
    t_usys k;

    (void)nr;
    kernel_called((t_u32)CALL_SEND, fd, n);
    g_kernel.size = len;
    t_assert((flags == (t_usys)NO_SIGNAL) ? T_TRUE : T_FALSE);
    t_assert(((n <= 2UL) && ((addr != NULL) == (len != 0UL))) ? T_TRUE : T_FALSE);
    for (k = 0UL; (k < 2UL) && (k < n); ++k) {
        g_kernel.bytes[k] = buf[k];
    }
    return g_kernel.answer;
}

t_isys t_os_sys_k_recvfrom(t_usys nr, t_usys fd, t_u8 *buf, t_usys n, t_usys flags, void *addr,
                           t_u32 *len)
{
    t_usys k;

    (void)nr;
    kernel_called((t_u32)CALL_RECV, fd, n);
    t_assert((flags == 0UL) ? T_TRUE : T_FALSE);
    t_assert(((n <= 2UL) && ((addr != NULL) == (len != NULL))) ? T_TRUE : T_FALSE);
    for (k = 0UL; (k < 2UL) && (k < n); ++k) {
        buf[k] = g_kernel.bytes[k];
    }
    if (addr != NULL) {
        kernel_gives_peer(addr, len);
    }
    return g_kernel.answer;
}

t_isys t_os_sys_k_getsockopt(t_usys nr, t_usys fd, t_usys level, t_usys name, void *val,
                             t_u32 *len)
{
    (void)nr;
    kernel_called((t_u32)CALL_ERROR, fd, name);
    g_kernel.size = level;
    t_assert(((val != NULL) && (len != NULL)) ? T_TRUE : T_FALSE);
    t_assert((*len == (t_u32)sizeof(g_kernel.pending)) ? T_TRUE : T_FALSE);
    t_model_copy(val, 0U, &g_kernel.pending, 0U, (t_u32)sizeof(g_kernel.pending));
    *len = g_kernel.pending_len;
    return g_kernel.answer;
}

/* Any answer of a system call: a result of 31 bits, or that many below 0. */
static t_isys any_answer(void)
{
    const t_u32 size = t_nondet_u32() & 0x7FFFFFFFU;
    t_isys r = (t_isys)size;

    if (t_nondet_bool() == T_TRUE) {
        r = -r;
    }
    return r;
}

/* The status that t_os.h gives a socket call for the kernel's answer r. */
static t_os_status_t status_for(t_isys r)
{
    t_os_status_t st = T_OS_ERR_IO;

    if (r >= 0L) {
        st = T_OS_OK;
    } else if ((r == -(t_isys)EAGAIN) || (r == -(t_isys)EINPROGRESS)) {
        st = T_OS_WOULDBLOCK;
    } else if (r == -(t_isys)ECONNREFUSED) {
        st = T_OS_CONNREFUSED;
    } else if (r == -(t_isys)EPIPE) {
        st = T_OS_ERR_BROKEN_PIPE;
    } else if (r == -(t_isys)EADDRINUSE) {
        st = T_OS_ADDRINUSE;
    } else if (r == -(t_isys)EINTR) {
        st = T_OS_INTR;
    } else {
        /* Every other error stays ERR_IO. */
    }
    return st;
}

/* Write v into the object at obj (size bytes) in the lane's byte order: no
 * cast may give an enum or a t_bool a value that it does not name. The result
 * is the value that the object then holds. */
static t_u32 raw_store(t_u8 *obj, t_u32 size, t_u32 v)
{
    const t_u32 probe = 1U;
    const t_u8 *first = (const t_u8 *)&probe;
    const t_bool little = (first[0] == 1U) ? T_TRUE : T_FALSE;
    t_u32 held = 0U;
    t_u32 k;

    t_assert(((size > 0U) && (size <= 4U)) ? T_TRUE : T_FALSE);
    for (k = 0U; k < size; ++k) {
        const t_u32 at = (little == T_TRUE) ? k : ((size - 1U) - k);
        const t_u32 byte = (v >> (8U * k)) & 0xFFU;

        obj[at] = (t_u8)byte;
        held = held | (byte << (8U * k));
    }
    return held;
}

/* Any 32-bit offset, negative ones included. */
static t_i32 any_offset(void)
{
    const t_u32 size = t_nondet_u32() & 0x7FFFFFFFU;
    t_i32 off = (t_i32)size;

    if (t_nondet_bool() == T_TRUE) {
        off = -off - 1;
    }
    return off;
}

/* A handle that no open gave out: any value past the standard ones. */
static t_os_fd_t never_opened(void)
{
    t_os_fd_t fd = t_nondet_u32();

    if (fd <= (t_u32)T_OS_STDERR) {
        fd = fd + 3U;
    }
    return fd;
}

/* The position of the open file fd, from any offset and any origin. The OS is
 * asked from the origin that was named, and *pos is the position that it
 * answers; one of 2^32 or more is ERR_RANGE, a refusal is ERR_IO, and neither
 * changes *pos. The offset arrives as it was given. An origin past
 * T_OS_SEEK_END never reaches the OS. */
static void seek_open_file(const t_os_t *s, t_os_fd_t fd)
{
    const t_i32 off = any_offset();
    t_u32 raw;
    t_os_whence_t whence = T_OS_SEEK_SET;
    t_u32 pos = 77U;
    t_u32 low = 0U;
    t_i32 origin = 0;
    t_isys asked_off = 0L;
    t_i32 answer;
    t_os_status_t st;

    t_assert((t_os_seek(NULL, fd, off, whence, &pos) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_seek(s, fd, off, whence, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    raw = raw_store((t_u8 *)&whence, (t_u32)sizeof(whence), t_nondet_u32());
    st = t_os_seek(s, fd, off, whence, &pos);
    answer = t_model_seek(&origin, &asked_off, &low);
    if (raw > (t_u32)T_OS_SEEK_END) {
        t_assert((st == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    } else if (answer == 0) {
        t_assert(((st == T_OS_OK) && (pos == low)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == ((answer > 0) ? T_OS_ERR_RANGE : T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    }
    if (st != T_OS_OK) {
        t_assert((pos == 77U) ? T_TRUE : T_FALSE);
    }
    if (raw == (t_u32)T_OS_SEEK_SET) {
        t_assert((origin == SEEK_SET) ? T_TRUE : T_FALSE);
        t_assert(((st != T_OS_OK) || ((off >= 0) && (pos == (t_u32)off))) ? T_TRUE : T_FALSE);
    } else if (raw == (t_u32)T_OS_SEEK_CUR) {
        t_assert((origin == SEEK_CUR) ? T_TRUE : T_FALSE);
    } else if (raw == (t_u32)T_OS_SEEK_END) {
        t_assert((origin == SEEK_END) ? T_TRUE : T_FALSE);
    } else {
        t_assert((origin == -1) ? T_TRUE : T_FALSE);
    }
    if (raw <= (t_u32)T_OS_SEEK_END) {
        t_assert((asked_off == (t_isys)off) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_open_count(s) == 1U) ? T_TRUE : T_FALSE);
}

/* t_os_seek: a file while it is open and after its close, a standard handle
 * and a handle that was never opened. */
static void prove_seek(void)
{
    t_os_t s;
    t_os_fd_t fd = 0U;
    t_u32 pos = 77U;

    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_os_seek(&s, t_nondet_u32() & 1U, 0, T_OS_SEEK_CUR, &pos) == T_OS_ERR_ARG)
                 ? T_TRUE
                 : T_FALSE);
    t_assert((t_os_seek(&s, (t_os_fd_t)T_OS_STDERR, 0, T_OS_SEEK_CUR, &pos) == T_OS_ERR_ARG)
                 ? T_TRUE
                 : T_FALSE);
    t_assert((t_os_seek(&s, never_opened(), 0, T_OS_SEEK_CUR, &pos) == T_OS_ERR_BADF) ? T_TRUE
                                                                                     : T_FALSE);
    if (t_os_temp_open(&s, &fd) == T_OS_OK) {
        seek_open_file(&s, fd);
        (void)t_os_close(&s, fd);
        t_assert((t_os_seek(&s, fd, 0, T_OS_SEEK_SET, &pos) == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    }
    t_assert((pos == 77U) ? T_TRUE : T_FALSE);
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
}

/* t_os_unlink of a path of 0 to 3 bytes: the empty path and one with a zero
 * byte are refused and reach no OS, every other path reaches it as it is, to
 * remove or to refuse. */
static void prove_unlink(void)
{
    t_u8 p[3];
    t_bytes_t path;
    const t_bool posix = (t_os_backend() == T_OS_BACKEND_POSIX) ? T_TRUE : T_FALSE;
    t_bool bad = T_FALSE;
    t_i32 want = 1;
    t_u32 k;
    t_os_status_t st;

    path.ptr = p;
    path.len = t_nondet_u32() & 3U;
    for (k = 0U; k < 3U; ++k) {
        p[k] = t_nondet_u8();
        if ((k < path.len) && (p[k] == 0U)) {
            bad = T_TRUE;
        }
    }
    st = t_os_unlink(path);
    if ((path.len == 0U) || (bad == T_TRUE)) {
        t_assert((st == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
        want = -1;
    } else if (posix == T_TRUE) {
        t_assert(((st == T_OS_OK) || (st == T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    }
    if (posix == T_TRUE) {
        t_assert((t_model_unlinked(p, path.len) == want) ? T_TRUE : T_FALSE);
    }
    path.len = (t_u32)T_OS_PATH_MAX + 1U;
    t_assert((t_os_unlink(path) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    path.ptr = NULL;
    path.len = 1U;
    t_assert((t_os_unlink(path) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    if (posix == T_TRUE) {
        t_assert((t_model_unlinked(p, 0U) == -1) ? T_TRUE : T_FALSE);
    }
}

/* Whatever the kernel writes next. */
static void any_kernel(void)
{
    t_u32 k;

    g_kernel.answer = any_answer();
    g_kernel.ends[0] = any_offset();
    g_kernel.ends[1] = any_offset();
    g_kernel.peer.family = t_nondet_u16();
    g_kernel.peer.port[0] = t_nondet_u8();
    g_kernel.peer.port[1] = t_nondet_u8();
    for (k = 0U; k < 24U; ++k) {
        g_kernel.peer.rest[k] = t_nondet_u8();
    }
    g_kernel.peer_len = t_nondet_u32();
    g_kernel.bytes[0] = t_nondet_u8();
    g_kernel.bytes[1] = t_nondet_u8();
    g_kernel.pending = any_offset();
    g_kernel.pending_len = t_nondet_u32();
}

static t_bool same_addr(const t_os_addr_t *a, const t_os_addr_t *b)
{
    t_bool same = ((a->family == b->family) && (a->port == b->port)) ? T_TRUE : T_FALSE;
    t_u32 k;

    for (k = 0U; k < 16U; ++k) {
        if (a->ip[k] != b->ip[k]) {
            same = T_FALSE;
        }
    }
    return same;
}

/*
 * t_os_pipe: OK exactly when the kernel reports success with two different
 * descriptors. Then rd is the end the kernel reads from and wr the other, both
 * new handles that work one way only and close once; otherwise the outputs stay
 * as they were. uart and none are UNSUPPORTED; bad arguments are refused first.
 */
static void prove_pipe(void)
{
    t_os_t p;
    t_u8 b[1];
    t_u32 done = 0U;
    t_os_fd_t rd = 7U;
    t_os_fd_t wr = 7U;
    t_bool good;
    t_os_status_t st;

    b[0] = 0U;
    any_kernel();
    good = ((g_kernel.answer == 0L) && (g_kernel.ends[0] >= 0) && (g_kernel.ends[1] >= 0) &&
            (g_kernel.ends[0] != g_kernel.ends[1])) ? T_TRUE : T_FALSE;
    t_assert((t_os_init(&p) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_os_pipe(&p, &rd, &rd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_pipe(NULL, &rd, &wr) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_pipe(&p, NULL, &wr) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_pipe(&p, &rd, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    g_kernel.calls = 0U;
    st = t_os_pipe(&p, &rd, &wr);
    if (t_os_backend() != T_OS_BACKEND_POSIX) {
        t_assert((st == T_OS_UNSUPPORTED) ? T_TRUE : T_FALSE);
    } else {
        t_assert(asked(1U, (t_u32)CALL_PIPE, 0U, 0U));
        t_assert((st == ((good == T_TRUE) ? T_OS_OK : T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    }
    if (st == T_OS_OK) {
        t_assert(((rd != wr) && (rd > (t_u32)T_OS_STDERR) && (wr > (t_u32)T_OS_STDERR)) ? T_TRUE
                                                                                   : T_FALSE);
        t_assert((t_os_open_count(&p) == 2U) ? T_TRUE : T_FALSE);
        /* The low four bits of a handle are its slot. */
        t_assert(((rd & 15U) < (t_u32)T_OS_OPEN_MAX) ? T_TRUE : T_FALSE);
        t_assert(((wr & 15U) < (t_u32)T_OS_OPEN_MAX) ? T_TRUE : T_FALSE);
        t_assert((p.slot[rd & 15U].bfd == (t_u32)g_kernel.ends[0]) ? T_TRUE : T_FALSE);
        t_assert((p.slot[wr & 15U].bfd == (t_u32)g_kernel.ends[1]) ? T_TRUE : T_FALSE);
        t_assert((t_os_write(&p, rd, b, 1U, &done) == T_OS_ERR_MODE) ? T_TRUE : T_FALSE);
        t_assert((t_os_read(&p, wr, b, 1U, &done) == T_OS_ERR_MODE) ? T_TRUE : T_FALSE);
        t_assert((t_os_close(&p, rd) != T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
        t_assert((t_os_close(&p, wr) != T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
        t_assert((t_os_close(&p, rd) == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
        t_assert((t_os_close(&p, wr) == T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((rd == 7U) && (wr == 7U)) ? T_TRUE : T_FALSE);
    }
    /* Balanced (CP 8.21a): both ends are closed. */
    t_assert((t_os_fini(&p) == T_OS_OK) ? T_TRUE : T_FALSE);
}

/* The socket calls refuse fd with want: no entry of the kernel is called and
 * no output but *done, which is 0, changes. The entry of nonblock is in the
 * model OS and is not counted here. */
static void sockets_refuse(t_os_t *s, t_os_fd_t fd, const t_os_addr_t *addr,
                           t_os_status_t want)
{
    const t_u32 calls = g_kernel.calls;
    t_u8 b[1];
    t_u32 done = 9U;
    t_os_fd_t conn = 7U;
    t_os_addr_t peer = *addr;
    t_os_status_t code = T_OS_INTR;

    b[0] = 5U;
    t_assert((t_os_sock_bind(s, fd, addr) == want) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_accept(s, fd, &conn, &peer) == want) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_send(s, fd, b, 1U, addr, &done) == want) ? T_TRUE : T_FALSE);
    t_assert((done == 0U) ? T_TRUE : T_FALSE);
    done = 9U;
    t_assert((t_os_sock_recv(s, fd, b, 1U, &peer, &done) == want) ? T_TRUE : T_FALSE);
    t_assert(((done == 0U) && (b[0] == 5U)) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_shutdown(s, fd, T_OS_SHUT_RDWR) == want) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_error(s, fd, &code) == want) ? T_TRUE : T_FALSE);
    t_assert(((conn == 7U) && (code == T_OS_INTR)) ? T_TRUE : T_FALSE);
    t_assert(same_addr(&peer, addr));
    t_assert((t_os_sock_connect(s, fd, addr) == want) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_listen(s, fd, 1U) == want) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_nonblock(s, fd, T_TRUE) == want) ? T_TRUE : T_FALSE);
    t_assert((g_kernel.calls == calls) ? T_TRUE : T_FALSE);
}

/* The size of the record that names addr. */
static t_u32 addr_size(const t_os_addr_t *addr)
{
    return (addr->family == T_OS_INET4) ? (t_u32)T_OS_SOCKADDR_V4 : (t_u32)T_OS_SOCKADDR_V6;
}

/* A TCP or a UDP socket of a family. Wrong arguments never reach the kernel;
 * the right ones name the domain and the type there, and its answer is the
 * status and, on OK, the descriptor of the one new handle. */
static t_os_status_t open_socket(t_os_t *s, t_os_family_t family, t_os_fd_t *fd)
{
    const t_bool tcp = t_nondet_bool();
    t_os_family_t no_family = T_OS_INET4;
    t_os_socktype_t no_type = T_OS_TCP;
    t_u32 raw;
    t_os_status_t st;

    *fd = 7U;
    g_kernel.calls = 0U;
    g_kernel.answer = any_answer();
    t_assert((t_os_sock_open(NULL, family, T_OS_TCP, fd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_open(s, family, T_OS_TCP, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    raw = raw_store((t_u8 *)&no_family, (t_u32)sizeof(no_family), t_nondet_u32());
    if ((raw != (t_u32)T_OS_INET4) && (raw != (t_u32)T_OS_INET6)) {
        t_assert((t_os_sock_open(s, no_family, T_OS_TCP, fd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    }
    raw = raw_store((t_u8 *)&no_type, (t_u32)sizeof(no_type), t_nondet_u32());
    if ((raw != (t_u32)T_OS_TCP) && (raw != (t_u32)T_OS_UDP)) {
        t_assert((t_os_sock_open(s, family, no_type, fd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    }
    t_assert((g_kernel.calls == 0U) ? T_TRUE : T_FALSE);
    st = t_os_sock_open(s, family, (tcp == T_TRUE) ? T_OS_TCP : T_OS_UDP, fd);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        t_assert(asked(1U, (t_u32)CALL_SOCKET,
                       (family == T_OS_INET4) ? (t_u32)T_OS_AF_INET : (t_u32)T_OS_AF_INET6,
                       (tcp == T_TRUE) ? 1U : 2U));
        t_assert((st == status_for(g_kernel.answer)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_OS_UNSUPPORTED) && (g_kernel.calls == 0U)) ? T_TRUE : T_FALSE);
    }
    if (st == T_OS_OK) {
        t_assert((*fd > (t_u32)T_OS_STDERR) ? T_TRUE : T_FALSE);
        t_assert(((t_isys)s->slot[0].bfd == g_kernel.answer) ? T_TRUE : T_FALSE);
        t_assert((t_os_open_count(s) == 1U) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((*fd == 7U) && (t_os_open_count(s) == 0U)) ? T_TRUE : T_FALSE);
    }
    return st;
}

/* connect and listen on the open socket fd, whose descriptor is bfd: the
 * kernel gets the descriptor with the size of the address or the backlog, and
 * its answer decides the status. Wrong arguments never reach it. */
static void connect_and_listen(const t_os_t *s, t_os_fd_t fd, t_u32 bfd, const t_os_addr_t *addr)
{
    const t_u32 backlog = t_nondet_u32();
    t_os_addr_t odd = *addr;
    t_u32 raw;
    t_os_status_t st;

    g_kernel.calls = 0U;
    g_kernel.answer = any_answer();
    st = t_os_sock_connect(s, fd, addr);
    t_assert((st == status_for(g_kernel.answer)) ? T_TRUE : T_FALSE);
    t_assert(asked(1U, (t_u32)CALL_CONNECT, bfd, addr_size(addr)));
    raw = raw_store((t_u8 *)&odd.family, (t_u32)sizeof(odd.family), t_nondet_u32());
    if ((raw != (t_u32)T_OS_INET4) && (raw != (t_u32)T_OS_INET6)) {
        t_assert((t_os_sock_connect(s, fd, &odd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_sock_connect(s, fd, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((g_kernel.calls == 1U) ? T_TRUE : T_FALSE);

    g_kernel.answer = any_answer();
    st = t_os_sock_listen(s, fd, backlog);
    if ((backlog == 0U) || (backlog > (t_u32)T_OS_BACKLOG_MAX)) {
        t_assert(((st == T_OS_ERR_ARG) && (g_kernel.calls == 1U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == status_for(g_kernel.answer)) ? T_TRUE : T_FALSE);
        t_assert(asked(2U, (t_u32)CALL_LISTEN, bfd, backlog));
    }
}

/* bind and shutdown on the open socket fd: as connect. */
static void bind_and_shutdown(const t_os_t *s, t_os_fd_t fd, t_u32 bfd, const t_os_addr_t *addr)
{
    t_u32 raw;
    t_os_shut_t how = T_OS_SHUT_RD;
    t_os_status_t st;

    g_kernel.calls = 0U;
    any_kernel();
    st = t_os_sock_bind(s, fd, addr);
    t_assert((st == status_for(g_kernel.answer)) ? T_TRUE : T_FALSE);
    t_assert(asked(1U, (t_u32)CALL_BIND, bfd, addr_size(addr)));
    t_assert((t_os_sock_bind(s, fd, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);

    any_kernel();
    raw = raw_store((t_u8 *)&how, (t_u32)sizeof(how), t_nondet_u32());
    st = t_os_sock_shutdown(s, fd, how);
    if (raw > (t_u32)T_OS_SHUT_RDWR) {
        t_assert(((st == T_OS_ERR_ARG) && (g_kernel.calls == 1U)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == status_for(g_kernel.answer)) ? T_TRUE : T_FALSE);
        t_assert(asked(2U, (t_u32)CALL_SHUTDOWN, bfd, raw));
    }
}

/* accept on the open socket fd: OK with a new socket handle for the kernel's
 * descriptor and, when the caller asks for it, the peer's address, when the
 * kernel gives both; an address that is none, or a refusal, leaves the outputs
 * and the handles as they were. */
static void accept_one(t_os_t *s, t_os_fd_t fd, t_u32 bfd, const t_os_addr_t *old)
{
    t_os_addr_t want = *old;
    t_os_addr_t peer = *old;
    t_os_fd_t conn = 7U;
    const t_bool named = t_nondet_bool();
    t_bool readable;
    t_os_status_t st;

    g_kernel.calls = 0U;
    any_kernel();
    readable = (t_os_addr_unpack(&g_kernel.peer, g_kernel.peer_len, &want) == T_OS_OK) ? T_TRUE
                                                                                      : T_FALSE;
    st = t_os_sock_accept(s, fd, &conn, (named == T_TRUE) ? &peer : NULL);
    t_assert(asked(1U, (t_u32)CALL_ACCEPT, bfd, 0U));
    if (g_kernel.answer < 0L) {
        t_assert((st == status_for(g_kernel.answer)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == ((readable == T_TRUE) ? T_OS_OK : T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    }
    if (st == T_OS_OK) {
        t_assert(((conn > (t_u32)T_OS_STDERR) && (conn != fd)) ? T_TRUE : T_FALSE);
        t_assert(((t_isys)s->slot[1].bfd == g_kernel.answer) ? T_TRUE : T_FALSE);
        t_assert((s->slot[1].flags == s->slot[0].flags) ? T_TRUE : T_FALSE);
        t_assert(same_addr(&peer, (named == T_TRUE) ? &want : old));
        t_assert((t_os_open_count(s) == 2U) ? T_TRUE : T_FALSE);
        t_assert((t_os_close(s, conn) != T_OS_ERR_BADF) ? T_TRUE : T_FALSE);
    } else {
        t_assert((conn == 7U) ? T_TRUE : T_FALSE);
        t_assert(same_addr(&peer, old));
    }
    t_assert((t_os_open_count(s) == 1U) ? T_TRUE : T_FALSE);
}

/* send and recv of 0 to 2 bytes on the open socket fd: the count is the
 * kernel's and never above n; a larger one is ERR_IO. */
static void send_and_recv(const t_os_t *s, t_os_fd_t fd, t_u32 bfd, const t_os_addr_t *addr)
{
    const t_u32 n = t_nondet_u32() % 3U;
    const t_bool named = t_nondet_bool();
    t_os_addr_t want = *addr;
    t_os_addr_t from = *addr;
    t_u32 done = 9U;
    t_u8 b[2];
    t_os_status_t st;

    b[0] = t_nondet_u8();
    b[1] = t_nondet_u8();
    g_kernel.calls = 0U;
    any_kernel();
    st = t_os_sock_send(s, fd, b, n, (named == T_TRUE) ? addr : NULL, &done);
    t_assert(asked(1U, (t_u32)CALL_SEND, bfd, n));
    t_assert((g_kernel.size == ((named == T_TRUE) ? (t_usys)addr_size(addr) : 0UL)) ? T_TRUE
                                                                                    : T_FALSE);
    if (n >= 1U) {
        t_assert((g_kernel.bytes[0] == b[0]) ? T_TRUE : T_FALSE);
    }
    if (n == 2U) {
        t_assert((g_kernel.bytes[1] == b[1]) ? T_TRUE : T_FALSE);
    }
    if ((g_kernel.answer >= 0L) && (g_kernel.answer <= (t_isys)n)) {
        t_assert(((st == T_OS_OK) && ((t_isys)done == g_kernel.answer)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st != T_OS_OK) && (done == 0U)) ? T_TRUE : T_FALSE);
        t_assert((st == ((g_kernel.answer < 0L) ? status_for(g_kernel.answer) : T_OS_ERR_IO))
                     ? T_TRUE
                     : T_FALSE);
    }

    any_kernel();
    done = 9U;
    if (g_kernel.peer_len == 0U) {
        /* A TCP socket names no sender. */
        t_assert((t_os_addr_v4(0U, 0U, 0U, 0U, 0U, &want) == T_OS_OK) ? T_TRUE : T_FALSE);
        st = T_OS_OK;
    } else {
        st = t_os_addr_unpack(&g_kernel.peer, g_kernel.peer_len, &want);
    }
    if ((g_kernel.answer > (t_isys)n) || ((st != T_OS_OK) && (named == T_TRUE))) {
        st = T_OS_ERR_IO;
    } else {
        st = T_OS_OK;
    }
    if (g_kernel.answer < 0L) {
        st = status_for(g_kernel.answer);
    }
    t_assert((t_os_sock_recv(s, fd, b, n, (named == T_TRUE) ? &from : NULL, &done) == st)
                 ? T_TRUE
                 : T_FALSE);
    t_assert(asked(2U, (t_u32)CALL_RECV, bfd, n));
    t_assert((done == ((st == T_OS_OK) ? (t_u32)g_kernel.answer : 0U)) ? T_TRUE : T_FALSE);
    if (n >= 1U) {
        t_assert((b[0] == g_kernel.bytes[0]) ? T_TRUE : T_FALSE);
    }
    if (n == 2U) {
        t_assert((b[1] == g_kernel.bytes[1]) ? T_TRUE : T_FALSE);
    }
    t_assert(same_addr(&from, ((st == T_OS_OK) && (named == T_TRUE)) ? &want : addr));
}

/* t_os_write of 1 or 2 bytes on the open socket fd is a send to no address:
 * the count is the kernel's, and every refusal is ERR_IO. */
static void write_socket(const t_os_t *s, t_os_fd_t fd, t_u32 bfd)
{
    const t_u32 n = 1U + (t_nondet_u32() & 1U);
    t_u32 done = 9U;
    t_u8 b[2];
    t_bool good;
    t_os_status_t st;

    b[0] = t_nondet_u8();
    b[1] = t_nondet_u8();
    g_kernel.calls = 0U;
    any_kernel();
    good = ((g_kernel.answer >= 0L) && (g_kernel.answer <= (t_isys)n)) ? T_TRUE : T_FALSE;
    st = t_os_write(s, fd, b, n, &done);
    t_assert(asked(1U, (t_u32)CALL_SEND, bfd, n));
    t_assert(((g_kernel.size == 0UL) && (g_kernel.bytes[0] == b[0])) ? T_TRUE : T_FALSE);
    if (n == 2U) {
        t_assert((g_kernel.bytes[1] == b[1]) ? T_TRUE : T_FALSE);
    }
    t_assert((st == ((good == T_TRUE) ? T_OS_OK : T_OS_ERR_IO)) ? T_TRUE : T_FALSE);
    t_assert((done == ((good == T_TRUE) ? (t_u32)g_kernel.answer : 0U)) ? T_TRUE : T_FALSE);
}

/* The pending error of the open socket fd: read when the kernel gives a whole
 * word of 0 or more, and named as a call's refusal is. */
static void read_error(const t_os_t *s, t_os_fd_t fd, t_u32 bfd)
{
    t_os_status_t code = T_OS_INTR;
    t_os_status_t st;

    g_kernel.calls = 0U;
    any_kernel();
    st = t_os_sock_error(s, fd, &code);
    t_assert(((g_kernel.calls == 1U) && (g_kernel.entry == (t_u32)CALL_ERROR) &&
              (g_kernel.fd == (t_usys)bfd)) ? T_TRUE : T_FALSE);
    t_assert(((g_kernel.size == (t_usys)t_os_sys_sockopt[T_OS_SYS_SOL_SOCKET]) &&
              (g_kernel.number == (t_usys)t_os_sys_sockopt[T_OS_SYS_SO_ERROR])) ? T_TRUE
                                                                               : T_FALSE);
    if ((g_kernel.answer >= 0L) && (g_kernel.pending_len == 4U) && (g_kernel.pending >= 0)) {
        t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
        t_assert((code == status_for(-(t_isys)g_kernel.pending)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((st == T_OS_ERR_IO) && (code == T_OS_INTR)) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_sock_error(s, fd, NULL) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
}

/* nonblock on the open socket fd: an on that is no t_bool is refused; OK
 * means that the descriptor's flag is as asked, both ways. */
static void switch_nonblock(const t_os_t *s, t_os_fd_t fd, t_u32 bfd)
{
    t_u32 raw;
    t_bool on = T_FALSE;
    t_os_status_t st;

    raw = raw_store((t_u8 *)&on, (t_u32)sizeof(on), t_nondet_u32());
    st = t_os_sock_nonblock(s, fd, on);
    if (raw > 1U) {
        t_assert((st == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    } else if (st == T_OS_OK) {
        t_assert((t_model_nonblock((t_i32)bfd) == on) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_ERR_IO) ? T_TRUE : T_FALSE);
    }
}

/* The socket calls on a TCP or UDP socket over IPv4 or IPv6, while it is open
 * and after its close, and on the handles that are no socket. */
static void prove_socket_calls(void)
{
    static const t_u16 words[8] = { 0U, 0U, 0U, 0U, 0U, 0U, 0U, 1U };
    const t_bool v4 = t_nondet_bool();
    const t_u16 port = t_nondet_u16();
    t_os_t s;
    t_os_fd_t fd = 0U;
    t_os_addr_t addr;
    t_os_status_t st;

    if (v4 == T_TRUE) {
        st = t_os_addr_v4(127U, 0U, 0U, 1U, port, &addr);
    } else {
        st = t_os_addr_v6(words, port, &addr);
    }
    t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    sockets_refuse(NULL, (t_os_fd_t)T_OS_STDOUT, &addr, T_OS_ERR_ARG);
    sockets_refuse(&s, (t_os_fd_t)T_OS_STDOUT, &addr, T_OS_ERR_MODE);
    sockets_refuse(&s, never_opened(), &addr, T_OS_ERR_BADF);
    if (open_socket(&s, addr.family, &fd) == T_OS_OK) {
        connect_and_listen(&s, fd, s.slot[0].bfd, &addr);
        switch_nonblock(&s, fd, s.slot[0].bfd);
        bind_and_shutdown(&s, fd, s.slot[0].bfd, &addr);
        accept_one(&s, fd, s.slot[0].bfd, &addr);
        send_and_recv(&s, fd, s.slot[0].bfd, &addr);
        write_socket(&s, fd, s.slot[0].bfd);
        read_error(&s, fd, s.slot[0].bfd);
        t_assert((t_os_open_count(&s) == 1U) ? T_TRUE : T_FALSE);
        (void)t_os_close(&s, fd);
        sockets_refuse(&s, fd, &addr, T_OS_ERR_BADF);
    }
    if (t_os_temp_open(&s, &fd) == T_OS_OK) {
        /* An open file is no socket. */
        sockets_refuse(&s, fd, &addr, T_OS_ERR_MODE);
        (void)t_os_close(&s, fd);
    }
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
}

/* Every handle in use, marked by hand as sockets: each call that opens one is
 * ERR_FULL, on every backend, and so is a pipe with one handle free. No entry
 * of the kernel is called, nothing is opened and no output changes. It runs
 * first: an open would have answered with a descriptor in some run. */
static void prove_full(void)
{
    /* Slot 0 of generation 1, and a socket's flags: read, write and socket. */
    const t_os_fd_t listener = 16U;
    const t_u32 socket_flags = 67U;
    t_u8 name[1] = { 97U };
    t_os_t s;
    t_bytes_t path;
    t_os_fd_t fd = 7U;
    t_os_fd_t wr = 7U;
    t_u32 k;

    path.ptr = name;
    path.len = 1U;
    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)T_OS_OPEN_MAX; ++k) {
        s.slot[k].gen = 1U;
        s.slot[k].bfd = 20U + k;
        s.slot[k].flags = socket_flags;
        s.slot[k].open = T_TRUE;
    }
    g_kernel.calls = 0U;
    t_assert((t_os_open(&s, path, (t_u32)T_OS_FLAG_READ, &fd) == T_OS_ERR_FULL) ? T_TRUE
                                                                               : T_FALSE);
    t_assert((t_os_temp_open(&s, &fd) == T_OS_ERR_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_open(&s, T_OS_INET4, T_OS_TCP, &fd) == T_OS_ERR_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_accept(&s, listener, &fd, NULL) == T_OS_ERR_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_os_pipe(&s, &fd, &wr) == T_OS_ERR_FULL) ? T_TRUE : T_FALSE);
    s.slot[t_nondet_u32() % (t_u32)T_OS_OPEN_MAX].open = T_FALSE;
    t_assert((t_os_pipe(&s, &fd, &wr) == T_OS_ERR_FULL) ? T_TRUE : T_FALSE);
    t_assert((t_os_open_count(&s) == ((t_u32)T_OS_OPEN_MAX - 1U)) ? T_TRUE : T_FALSE);
    t_assert(((fd == 7U) && (wr == 7U) && (g_kernel.calls == 0U)) ? T_TRUE : T_FALSE);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        t_assert((t_model_last_open() == -1) ? T_TRUE : T_FALSE);
    }
    for (k = 0U; k < (t_u32)T_OS_OPEN_MAX; ++k) {
        s.slot[k].open = T_FALSE;
    }
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
}

/* A finished os: open, temp_open, sock_open and pipe are refused as such on every
 * backend. accept finds no socket, because t_os_fini closed them all. Nothing
 * reaches the OS and no output changes; a second t_os_init makes the os usable
 * again. */
static void prove_finished(void)
{
    t_u8 name[1] = { 97U };
    t_os_t s;
    t_bytes_t path;
    t_os_fd_t fd = 7U;
    t_os_fd_t wr = 7U;
    t_os_status_t st;

    path.ptr = name;
    path.len = 1U;
    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    g_kernel.calls = 0U;
    t_assert((t_os_open(&s, path, (t_u32)T_OS_FLAG_READ, &fd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_temp_open(&s, &fd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_open(&s, T_OS_INET4, T_OS_TCP, &fd) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_pipe(&s, &fd, &wr) == T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_sock_accept(&s, never_opened(), &fd, NULL) == T_OS_ERR_BADF) ? T_TRUE
                                                                                : T_FALSE);
    t_assert(((fd == 7U) && (wr == 7U) && (g_kernel.calls == 0U)) ? T_TRUE : T_FALSE);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        t_assert((t_model_last_open() == -1) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_init(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
    st = t_os_temp_open(&s, &fd);
    t_assert((st != T_OS_ERR_ARG) ? T_TRUE : T_FALSE);
    if (st == T_OS_OK) {
        (void)t_os_close(&s, fd);
    }
    t_assert((t_os_fini(&s) == T_OS_OK) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_full();
    prove_finished();
    prove_seek();
    prove_unlink();
    prove_pipe();
    prove_socket_calls();
    return 0;
}
