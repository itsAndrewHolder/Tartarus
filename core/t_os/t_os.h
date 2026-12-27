/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_OS_H
#define T_OS_H

#include "tartarus.h"
#include "t_u64.h"

/*
 * The OS boundary of Tier 0 (CP 7.12; Q39, Q39b): file-descriptor I/O, a
 * secure unnamed temporary file, a halt with an exit status, clocks, sleep,
 * wait/notify, signal flags, the floating-point environment, TCP and UDP
 * sockets and readiness polling. One
 * backend is compiled per lane, chosen by
 * the lane registry's os_backend (never by a lane macro):
 *
 *   posix  hosted Linux lanes: the C library's open, read, write, close,
 *          lseek, unlink, getpid and _exit, plus clock and futex calls.
 *          The lane's strict-C89 declaration probe selects per-call libc
 *          wrappers or generated kernel thunks. Signals use generated
 *          kernel thunks and handler bodies only (CP 7.15); the FP
 *          environment generated register reads and writes (CP 7.16).
 *          Sockets use generated kernel thunks only (CP 7.17: Tier 0
 *          includes no socket header), and so does poll; fcntl is the
 *          probe's choice.
 *   uart   bare guest lanes (DOS COM1, LEON3 APBUART): write to
 *          T_OS_STDOUT or T_OS_STDERR goes to the lane console; open,
 *          read, pipe and the temporary file are T_OS_UNSUPPORTED, so
 *          there is never a handle to seek.
 *          Both clocks read the lane counter; sleep, wait/notify and the
 *          signal, FP environment, socket and poll calls are
 *          T_OS_UNSUPPORTED (t_os_flag_take and the address calls work).
 *   none   lanes with no backend yet: a call that needs the OS is
 *          T_OS_UNSUPPORTED once its arguments pass, clocks and console
 *          included, and the halt ends in the lane's trap.
 *
 * State. All state is in a caller-owned t_os_t (no hidden globals), set
 * up by t_os_init before file I/O. One t_os_t serves one thread. Clocks,
 * sleep, wait and notify use no file state. Signal flags are words the
 * caller owns; which word each signal sets is process state, as the
 * signal's action is. The FP environment is the calling thread's CPU
 * state, as C99's floating-point environment is.
 *
 * Handles. A t_os_fd_t is a handle of one t_os_t, not an OS descriptor.
 * T_OS_STDIN (read only), T_OS_STDOUT and T_OS_STDERR (write only) are
 * always open and cannot be closed or seeked. Other handles come from
 * t_os_open, t_os_temp_open, t_os_pipe, t_os_sock_open or
 * t_os_sock_accept: at most T_OS_OPEN_MAX at once,
 * each naming one table slot and that slot's generation, so a closed
 * handle stays invalid even after its slot is reused (T_OS_ERR_BADF, the
 * backend is not called), until 2^28 - 1 (268,435,455) further opens of
 * that one slot: the last of them gives the old value out again. An open
 * takes the lowest free slot, so a program with one file open at a time
 * uses the same slot every time. A handle also ends with its state
 * (t_os_init). A handle is closed exactly once: t_os_close
 * releases the slot whatever the backend reports. Every handle a program
 * opens is closed before it ends (Dir 4.13; CP 8.21a): t_os_fini reports
 * any still open, and t_os_halt prints "T_OS_LEAK:<n>" when it has to
 * close n of them, which the run-time gates fail on.
 *
 * Operations report status and write results through out pointers (Q29).
 * Argument, handle, mode and table-capacity checks precede backend calls.
 * A failed call leaves its outputs as they were, except where its own
 * comment says otherwise.
 */

/* Status codes. */
typedef enum t_os_status_e {
    T_OS_OK = 0,
    T_OS_ERR_ARG = 1,
    T_OS_BAD_ARG = T_OS_ERR_ARG,
    T_OS_ERR_BADF = 2,
    T_OS_ERR_MODE = 3,
    T_OS_ERR_FULL = 4,
    T_OS_ERR_IO = 5,
    T_OS_ERR_RANGE = 6,
    T_OS_UNSUPPORTED = 7,
    T_OS_TIMEDOUT = 8,
    T_OS_AGAIN = 9,
    T_OS_INTR = 10,
    T_OS_WOULDBLOCK = 11,
    T_OS_CONNREFUSED = 12,
    T_OS_ERR_BROKEN_PIPE = 13,
    T_OS_ADDRINUSE = 14,
    T_OS_ERR_LEAK = 15
} t_os_status_t;

/* A handle (see above). */
typedef t_u32 t_os_fd_t;

/* The standard handles, the open-file limit and the longest path. */
enum {
    T_OS_STDIN = 0,
    T_OS_STDOUT = 1,
    T_OS_STDERR = 2,
    T_OS_OPEN_MAX = 13,
    T_OS_PATH_MAX = 255
};

/*
 * Open flags, OR-ed into a t_u32. READ, WRITE or both is required. CREATE
 * (create when missing, owner-only: mode 0600), TRUNC and APPEND need
 * WRITE; EXCL (fail when the path exists) needs CREATE.
 */
typedef enum t_os_flag_e {
    T_OS_FLAG_READ = 1,
    T_OS_FLAG_WRITE = 2,
    T_OS_CREATE = 4,
    T_OS_TRUNC = 8,
    T_OS_EXCL = 16,
    T_OS_APPEND = 32
} t_os_flag_t;

/* Seek origins. */
typedef enum t_os_whence_e {
    T_OS_SEEK_SET = 0,
    T_OS_SEEK_CUR = 1,
    T_OS_SEEK_END = 2
} t_os_whence_t;

/* The backend this lane compiled (os_backend in the lane registry). */
typedef enum t_os_backend_e {
    T_OS_BACKEND_NONE = 0,
    T_OS_BACKEND_POSIX = 1,
    T_OS_BACKEND_UART = 2
} t_os_backend_t;

/* Units returned by both clocks on this lane. */
typedef enum t_os_clock_unit_e {
    T_OS_UNIT_NONE = 0,
    T_OS_UNIT_NS = 1,
    T_OS_UNIT_TICKS = 2
} t_os_clock_unit_t;

/* One file slot of a t_os_t. Treat the fields as private. */
typedef struct t_os_slot_s {
    t_u32 gen;
    t_u32 bfd;
    t_u32 flags;
    t_bool open;
} t_os_slot_t;

/*
 * The state of t_os: the file slots and the temporary-open sequence.
 * Treat the fields as private.
 */
typedef struct t_os_s {
    t_os_slot_t slot[T_OS_OPEN_MAX];
    t_u32 seq;
} t_os_t;

/*
 * Set up os with every file slot closed. os may hold anything before, so
 * init reads none of it: it cannot close or report a handle that is still
 * open (t_os_fini does), and the generations start again. Every handle from
 * before is void, and the next opens give the same values out again: drop
 * them all. ERR_ARG: NULL os.
 */
t_os_status_t t_os_init(t_os_t *os);

/* The lane's backend; tests use it to pick their expectations. */
t_os_backend_t t_os_backend(void);

/*
 * Open path (a view of 1 .. T_OS_PATH_MAX bytes with no NUL byte; it is
 * copied, never kept) with flags; on success *fd is a new handle.
 * ERR_ARG: NULL os or fd, an invalid view, a bad length, a NUL byte, an
 * unknown flag bit or a flag combination refused above. ERR_FULL:
 * T_OS_OPEN_MAX handles are open. ERR_IO: the backend refused (missing
 * file, no permission, ...). UNSUPPORTED: uart and none.
 */
t_os_status_t t_os_open(t_os_t *os, t_bytes_t path, t_u32 flags, t_os_fd_t *fd);

/* Remove a caller-owned file by its explicit path. Same path checks as
 * t_os_open. ERR_IO on refusal, UNSUPPORTED without a filesystem.
 * Anonymous stores never use this operation. */
t_os_status_t t_os_unlink(t_bytes_t path);

/*
 * Create a temporary file for reading and writing, owner-only, that has
 * no name. POSIX uses Linux O_TMPFILE under /tmp with mode 0600 and
 * no named fallback. Unsupported filesystems return ERR_IO. The file
 * disappears with its last handle. Errors as for t_os_open.
 */
t_os_status_t t_os_temp_open(t_os_t *os, t_os_fd_t *fd);

/*
 * Create a pipe (CP 7.15): *rd is a read-only handle of its read end and
 * *wr a write-only handle of its write end, two handles of os. Writing
 * after the read end is closed raises PIPE, which ends the process unless
 * t_os_signal_ignore(T_OS_SIG_PIPE) ran first; then the write is ERR_IO.
 * ERR_ARG: os, rd or wr NULL, or rd == wr. ERR_FULL: fewer than two free
 * handles. ERR_IO: the OS refused. UNSUPPORTED: uart and none. The outputs
 * change only on OK.
 */
t_os_status_t t_os_pipe(t_os_t *os, t_os_fd_t *rd, t_os_fd_t *wr);

/*
 * Read at most n bytes into buf[0 .. n-1] with one backend call; *done is
 * the count read, 0 .. n, and 0 on failure. With n > 0, OK and a count of 0
 * is the end of the file or stream (from a UDP socket: an empty datagram). A
 * short count is not the end: a file gives its rest, a pipe, TCP socket or
 * terminal what it has, and one call reads at most 2^30 bytes, so call again.
 * A UDP socket gives one datagram a call and drops what is beyond n. n == 0 is OK without a backend
 * call. ERR_ARG: NULL os or done, or NULL buf with n > 0. ERR_BADF: fd is
 * not open. ERR_MODE: fd was not opened for reading. ERR_IO: the OS refused,
 * a signal interrupted the call, or a nonblocking socket would wait.
 * UNSUPPORTED: uart and none.
 */
t_os_status_t t_os_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n, t_u32 *done);

/*
 * Write at most n bytes of buf[0 .. n-1] with one backend call; *done is
 * the count written, 0 .. n; call again with the rest when it is short.
 * Errors as for t_os_read (ERR_MODE: not opened for writing; UNSUPPORTED:
 * only none). On a socket whose connection is over it is ERR_IO and raises no
 * signal; for a pipe see t_os_pipe.
 */
t_os_status_t t_os_write(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n, t_u32 *done);

/*
 * Move fd's file position to off from whence; *pos is the new position.
 * ERR_ARG: NULL os or pos, an unknown whence, or a standard handle.
 * ERR_BADF: fd is not open. ERR_RANGE: the new position does not fit a
 * t_u32; the backend has moved there all the same and *pos is not set, so
 * seek again with T_OS_SEEK_SET to go back. ERR_IO: the backend refused (a
 * position before the start, or past what the lane's file offset holds).
 */
t_os_status_t t_os_seek(const t_os_t *os, t_os_fd_t fd, t_i32 off, t_os_whence_t whence,
                        t_u32 *pos);

/*
 * Close fd. The handle is released even when the backend reports ERR_IO.
 * ERR_ARG: NULL os or a standard handle. ERR_BADF: fd is not open (also a
 * second close).
 */
t_os_status_t t_os_close(t_os_t *os, t_os_fd_t fd);

/*
 * Close every open handle of os, then end the program with exit status
 * code; it does not return then. When n > 0 handles were still open, the
 * line "T_OS_LEAK:<n>" goes to T_OS_STDERR (the console on uart) first.
 * posix: _exit, without flushing anything
 * (Tier 0 buffers nothing). uart: the lane's exit marker on the console
 * with code, then the lane halts (DOS "T_DOS_EXIT:<code>" and the QEMU
 * exit port; LEON3 "T_LEON3_EXIT:<code>"). none: the lane's trap after
 * "T_OS_HALT code=<code>". ERR_ARG (and no halt): NULL os.
 */
t_os_status_t t_os_halt(t_os_t *os, t_u8 code);

/*
 * The resource pairs of t_os (Dir 4.13), read by the L1 lint (Horkos proves
 * them per function from v0.5.0). t_os_fini and t_os_halt close every handle.
 * t_os_init takes nothing: an os without an open handle needs no t_os_fini.
 * @tartarus-resource acquire=t_os_open,t_os_temp_open,t_os_pipe,
 *     t_os_sock_open,t_os_sock_accept release=t_os_close
 *     release_all=t_os_fini,t_os_halt ok=T_OS_OK count=t_os_open_count
 */

/*
 * The number of open handles of os (0 to T_OS_OPEN_MAX); the standard
 * handles do not count. 0 for a NULL os.
 */
t_u32 t_os_open_count(const t_os_t *os);

/*
 * Finish os: close every open handle, then leave os finished, so that
 * every later t_os_open, _temp_open, _pipe and _sock_open of os is ERR_ARG
 * until t_os_init runs again, which
 * voids every handle from before (the standard handles still work).
 * ERR_LEAK: a handle was still open (it is closed all the same). ERR_ARG:
 * NULL os.
 */
t_os_status_t t_os_fini(t_os_t *os);

/* Units of both clocks: nanoseconds on POSIX, counter ticks on UART,
 * NONE where neither clock is available. */
t_os_clock_unit_t t_os_clock_unit(void);

/* Read the monotonic clock into *out on success. UART counts may wrap.
 * NULL out is ERR_ARG; other errors leave the output unchanged. */
t_os_status_t t_os_clock_mono(t_u64 *out);

/* Read wall time since the Unix epoch on POSIX, or the lane counter on
 * UART. ERR_RANGE if the timestamp cannot fit, ERR_ARG for NULL out.
 * Errors leave the output unchanged. */
t_os_status_t t_os_clock_real(t_u64 *out);

/* Sleep for a relative duration in nanoseconds. INTR if interrupted;
 * ERR_RANGE when the duration exceeds the lane's kernel time ABI. */
t_os_status_t t_os_sleep(t_u64 ns);

/* Wait on a naturally aligned, caller-owned word for up to timeout_ns.
 * The kernel compares *word with expected before blocking. AGAIN means
 * a mismatch, TIMEDOUT expiry, INTR interruption. On OK, *woken is true
 * and the caller rechecks its condition (wakeups may be spurious).
 * A zero timeout still checks for a mismatch and expires immediately.
 * ERR_RANGE when the duration exceeds the lane's kernel time ABI.
 * A non-NULL *woken is false on failure. NULL arguments are ERR_ARG.
 * The caller owns word lifetime and synchronization of its accesses. */
t_os_status_t t_os_wait(const volatile t_u32 *word, t_u32 expected, t_u64 timeout_ns,
                        t_bool *woken);

/* Wake up to count waiters on word. On OK, *n is the number woken.
 * A non-NULL *n is zero on failure. NULL arguments are ERR_ARG and
 * a count above 2^31 - 1 is ERR_RANGE, on every backend. */
t_os_status_t t_os_notify(const volatile t_u32 *word, t_u32 count, t_u32 *n);

/*
 * Signal flags (CP 7.15, Q39b). A signal is never handled by C: a
 * generated handler body only stores 1 into the flag word registered for
 * the signal, and C polls it with t_os_flag_take. Values are t_os's own;
 * the backend maps them to the OS's numbers.
 */
typedef enum t_os_signal_e {
    T_OS_SIG_INT = 0,
    T_OS_SIG_TERM = 1,
    T_OS_SIG_HUP = 2,
    T_OS_SIG_USR1 = 3,
    T_OS_SIG_USR2 = 4,
    T_OS_SIG_ALRM = 5,
    T_OS_SIG_PIPE = 6
} t_os_signal_t;

/* @tartarus-resource acquire=t_os_signal_watch
 *     release=t_os_signal_unwatch,t_os_signal_ignore key=sig object=flag ok=T_OS_OK */

/* Watch sig (INT .. ALRM): from now on its arrival only stores 1 into
 * *flag, a caller-owned word that must outlive the watch. Replaces an
 * earlier watch or ignore of sig. A blocking call a watched signal
 * interrupts fails (ERR_IO for t_os_open, t_os_read and t_os_write, INTR
 * for t_os_sleep, t_os_wait, t_os_poll and the socket calls), or is OK with
 * a short count when a part had moved, so poll the flags after both.
 * ERR_ARG: PIPE, an unknown sig or NULL flag. ERR_IO: the OS refused (the
 * earlier action stays). UNSUPPORTED: the backend has no signals (uart,
 * none). */
t_os_status_t t_os_signal_watch(t_os_signal_t sig, volatile t_u32 *flag);

/* Restore the default action of sig (any of the seven) and forget its
 * flag. ERR_ARG: an unknown sig. ERR_IO: the OS refused. UNSUPPORTED as
 * for t_os_signal_watch. */
t_os_status_t t_os_signal_unwatch(t_os_signal_t sig);

/* Ignore sig (any of the seven) and forget its flag. With PIPE ignored, a
 * write to a pipe whose read end is closed fails with ERR_IO instead of
 * ending the process. Errors as for t_os_signal_unwatch. */
t_os_status_t t_os_signal_ignore(t_os_signal_t sig);

/* Send sig (any of the seven) to the thread that calls, for tests. A watched
 * or ignored signal is handled before t_os_raise returns, so its flag is
 * already set, however many threads run. Under the default action the whole
 * process ends. Errors as for t_os_signal_unwatch. */
t_os_status_t t_os_raise(t_os_signal_t sig);

/* Take *flag: *was_set is T_TRUE when it was set (not 0), and it is 0
 * afterwards. Sets before a take coalesce into one, and none is lost: the
 * flag is cleared only after it was read as set, so a set that lands in
 * between is one this take reports. No OS call; works on every backend.
 * ERR_ARG: a NULL argument (a non-NULL *was_set is then T_FALSE). */
t_os_status_t t_os_flag_take(volatile t_u32 *flag, t_bool *was_set);

/*
 * Floating-point environment (CP 7.16, Q39b; replaces C99's floating-point
 * environment header, which is outside Tier 0). The
 * posix backend reads and writes the calling thread's FP control and status
 * register through generated assembly: MXCSR on x86_64 (float and double
 * arithmetic; the x87 unit, which only long double uses there, is not
 * touched), MXCSR together with the x87 control and status words on i386
 * (its lanes build doubles with SSE2; the flags read are the union of both
 * units, a clear clears both, and flush-to-zero applies to SSE only), FSR
 * on SPARC. Directed rounding needs operands the compiler cannot fold
 * at build time (volatile objects or run-time values), as the tests use.
 * A caller that changes the mode restores it. uart and none backends:
 * every call is T_OS_UNSUPPORTED after its argument checks.
 */
typedef enum t_os_fp_round_e {
    T_OS_FP_NEAREST = 0,
    T_OS_FP_DOWN = 1,
    T_OS_FP_UP = 2,
    T_OS_FP_ZERO = 3
} t_os_fp_round_t;

/* Exception flag bits of a t_os_fp_flags_get mask. */
enum {
    T_OS_FP_INEXACT = 1,
    T_OS_FP_UNDERFLOW = 2,
    T_OS_FP_OVERFLOW = 4,
    T_OS_FP_DIVZERO = 8,
    T_OS_FP_INVALID = 16,
    T_OS_FP_ALL = 31
};

/* Read the rounding mode into *mode (only OK changes it). ERR_ARG: NULL.
 * ERR_IO: the register holds a value of no mode (never on these CPUs). */
t_os_status_t t_os_fp_round_get(t_os_fp_round_t *mode);

/* Set the rounding mode; nothing else changes. ERR_ARG: not a mode. */
t_os_status_t t_os_fp_round_set(t_os_fp_round_t mode);

/* Read the raised exception flags into *mask (T_OS_FP_* bits; only OK
 * changes it). ERR_ARG: NULL. */
t_os_status_t t_os_fp_flags_get(t_u32 *mask);

/* Clear the flags in mask (T_OS_FP_* bits; 0 clears none). ERR_ARG: a
 * bit outside T_OS_FP_ALL. */
t_os_status_t t_os_fp_flags_clear(t_u32 mask);

/* Turn flush-to-zero of subnormal results on or off. ERR_ARG: on is
 * neither T_TRUE nor T_FALSE. UNSUPPORTED also where the CPU has no
 * flush-to-zero control (SPARC). */
t_os_status_t t_os_fp_ftz_set(t_bool on);

/*
 * Sockets and readiness (CP 7.17, Q39b): TCP and UDP over IPv4 and IPv6,
 * numeric addresses only (no name resolution). A socket is a handle of a
 * t_os_t like a file (it takes a slot; t_os_read, t_os_write and t_os_close
 * work on it), and every t_os_sock_* call refuses a handle that is not a
 * socket with ERR_MODE. Sockets start blocking. Statuses beyond the ones
 * named: WOULDBLOCK (a nonblocking call would wait; for connect, the
 * connection is under way: poll for T_OS_POLL_OUT, then t_os_sock_error),
 * CONNREFUSED, BROKEN_PIPE (sending after the connection was shut down for
 * writing, or once the system knows that the peer is gone, which the first
 * send after that may not; no signal is raised), ADDRINUSE, INTR (a
 * watched signal interrupted the call) and ERR_IO (any other refusal).
 * uart and none: t_os_sock_open and t_os_poll are UNSUPPORTED after their
 * argument checks; so there is no socket, and a call that takes one refuses
 * its handle.
 */
typedef enum t_os_family_e {
    T_OS_INET4 = 4,
    T_OS_INET6 = 6
} t_os_family_t;

/* A socket's kind: a TCP stream or UDP datagrams. */
typedef enum t_os_socktype_e {
    T_OS_TCP = 1,
    T_OS_UDP = 2
} t_os_socktype_t;

/* What t_os_sock_shutdown ends: receiving, sending or both. */
typedef enum t_os_shut_e {
    T_OS_SHUT_RD = 0,
    T_OS_SHUT_WR = 1,
    T_OS_SHUT_RDWR = 2
} t_os_shut_t;

/* The longest listen backlog, and the most entries of one t_os_poll set
 * (every slot and the three standard handles). */
enum {
    T_OS_BACKLOG_MAX = 4096,
    T_OS_POLL_MAX = 16
};

/*
 * An address: the family, the port and the address bytes in network
 * order (IPv4 uses ip[0 .. 3], the other 12 bytes are 0). Build one with
 * t_os_addr_v4 or t_os_addr_v6; peers come back in the same form.
 */
typedef struct t_os_addr_s {
    t_os_family_t family;
    t_u16 port;
    t_u8 ip[16];
} t_os_addr_t;

/* *out = a.b.c.d:port. ERR_ARG: NULL out (nothing written). */
t_os_status_t t_os_addr_v4(t_u8 a, t_u8 b, t_u8 c, t_u8 d, t_u16 port, t_os_addr_t *out);

/* *out = [words[0]:...:words[7]]:port, each word most significant byte
 * first (::1 is seven 0 words, then 1). ERR_ARG: NULL words or out
 * (nothing written). */
t_os_status_t t_os_addr_v6(const t_u16 *words, t_u16 port, t_os_addr_t *out);

/*
 * The Linux kernel's socket address (sockaddr_in and sockaddr_in6) by its
 * layout: the family as the CPU's 16-bit integer, the port in network
 * order, then for IPv4 the 4 address bytes and 8 zero bytes
 * (T_OS_SOCKADDR_V4 bytes in all), for IPv6 a 4-byte flow label, the 16
 * address bytes and a 4-byte scope id (T_OS_SOCKADDR_V6). The posix
 * backend passes it to the seam; t_os.c packs it, so L5 proves both
 * directions on every backend. Public so a caller can build or read the
 * kernel's record itself.
 */
typedef struct t_os_sockaddr_s {
    t_u16 family;
    t_u8 port[2];
    t_u8 rest[24];
} t_os_sockaddr_t;

/* Linux's AF_INET and AF_INET6 (the same on every Linux CPU) and the two
 * record sizes. */
enum {
    T_OS_AF_INET = 2,
    T_OS_AF_INET6 = 10,
    T_OS_SOCKADDR_V4 = 16,
    T_OS_SOCKADDR_V6 = 28
};

/* Pack *a into *k; *len is the record's byte count. ERR_ARG: a NULL
 * argument or a family other than T_OS_INET4 and T_OS_INET6 (nothing
 * written). Every byte of the record up to *len is written. */
t_os_status_t t_os_addr_pack(const t_os_addr_t *a, t_os_sockaddr_t *k, t_u32 *len);

/* Unpack the first len bytes of *k into *a (flow label and scope id are
 * dropped). ERR_ARG: a NULL argument, a family other than T_OS_AF_INET
 * and T_OS_AF_INET6, or len below its record's size (nothing written). */
t_os_status_t t_os_addr_unpack(const t_os_sockaddr_t *k, t_u32 len, t_os_addr_t *a);

/* Open a socket of family and type; *fd is its handle. ERR_ARG: NULL os
 * or fd, an unknown family or type. ERR_FULL: no free handle. ERR_IO: the
 * OS refused (no IPv6 on this host, ...). */
t_os_status_t t_os_sock_open(t_os_t *os, t_os_family_t family, t_os_socktype_t type,
                             t_os_fd_t *fd);

/* Bind fd to *addr (port 0 lets the OS choose). ERR_ARG: NULL os or
 * addr, or an address of no known family. ERR_BADF, ERR_MODE as above.
 * ADDRINUSE: another socket holds the address. ERR_IO: the OS refused
 * (an address of another family than fd's, ...). */
t_os_status_t t_os_sock_bind(const t_os_t *os, t_os_fd_t fd, const t_os_addr_t *addr);

/* Let TCP socket fd accept up to backlog pending connections. ERR_ARG:
 * NULL os, backlog 0 or above T_OS_BACKLOG_MAX. ERR_IO: the OS refused
 * (a UDP socket, ...). */
t_os_status_t t_os_sock_listen(const t_os_t *os, t_os_fd_t fd, t_u32 backlog);

/* Take a connection from listening socket fd: *conn is a new blocking
 * socket handle, and *peer (when peer is not NULL) the other end. The
 * outputs change only on OK. ERR_ARG: NULL os or conn. ERR_FULL: no free
 * handle (checked first: no connection is taken). WOULDBLOCK: fd is
 * nonblocking and none is pending. */
t_os_status_t t_os_sock_accept(t_os_t *os, t_os_fd_t fd, t_os_fd_t *conn, t_os_addr_t *peer);

/* Connect fd to *addr (for UDP: fix the peer of send and recv). OK: it is
 * connected. WOULDBLOCK: fd is nonblocking and the connection is under
 * way. CONNREFUSED: nothing listens there. Arguments as for bind. */
t_os_status_t t_os_sock_connect(const t_os_t *os, t_os_fd_t fd, const t_os_addr_t *addr);

/* Send at most n bytes of buf[0 .. n-1] with one OS call, to *to (UDP;
 * NULL: the connected peer); *done is the count sent (only OK sets it, to
 * 0 otherwise). ERR_ARG: NULL os or done, NULL buf with n > 0, or *to of
 * no known family. WOULDBLOCK, BROKEN_PIPE, CONNREFUSED (an earlier UDP datagram
 * was refused) as above. */
t_os_status_t t_os_sock_send(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n,
                             const t_os_addr_t *to, t_u32 *done);

/* Receive at most n bytes into buf[0 .. n-1] with one OS call; *done is
 * the count (0 with OK and n > 0: TCP's peer shut down sending, or an empty
 * datagram), *from (when not NULL) the sender, 0.0.0.0:0 on a TCP socket;
 * only OK changes *from, and *done is 0 otherwise.
 * ERR_ARG: NULL os or done, or NULL buf with n > 0. WOULDBLOCK,
 * CONNREFUSED as above. A UDP datagram longer than n is cut to n. */
t_os_status_t t_os_sock_recv(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n,
                             t_os_addr_t *from, t_u32 *done);

/* Shut down receiving, sending or both of a connected fd. ERR_ARG: NULL
 * os or an unknown how. ERR_IO: the OS refused (not connected, ...). */
t_os_status_t t_os_sock_shutdown(const t_os_t *os, t_os_fd_t fd, t_os_shut_t how);

/* Make fd nonblocking (on T_TRUE) or blocking (T_FALSE). ERR_ARG: NULL os
 * or on neither T_TRUE nor T_FALSE. */
t_os_status_t t_os_sock_nonblock(const t_os_t *os, t_os_fd_t fd, t_bool on);

/* Take fd's pending error into *code: OK when there is none (a
 * nonblocking connect succeeded), CONNREFUSED, ... as for connect; the OS
 * clears it. *code changes only on OK. ERR_ARG: NULL os or code. */
t_os_status_t t_os_sock_error(const t_os_t *os, t_os_fd_t fd, t_os_status_t *code);

/* Readiness bits of t_os_pollfd_t: events takes IN and OUT, revents
 * reports IN, OUT, ERR (an error is pending or the handle is not open
 * at the OS) and HUP (the peer hung up). */
enum {
    T_OS_POLL_IN = 1,
    T_OS_POLL_OUT = 2,
    T_OS_POLL_ERR = 4,
    T_OS_POLL_HUP = 8
};

/* One entry of a t_os_poll set: a handle of the os given (socket, file,
 * pipe or standard handle), what to wait for, and what was found. */
typedef struct t_os_pollfd_s {
    t_os_fd_t fd;
    t_u32 events;
    t_u32 revents;
} t_os_pollfd_t;

/*
 * Wait until an entry of set[0 .. n-1] is ready or timeout_ns passes
 * (rounded up to whole milliseconds; 2^31 ms or more waits without a
 * limit, 0 does not wait); n == 0 only waits. On OK every revents is set
 * and *ready counts the entries whose revents is not 0 (0: the time ran
 * out). ERR_ARG: NULL os or ready, NULL set with n > 0, n above
 * T_OS_POLL_MAX or events with a bit other than IN and OUT. ERR_BADF: an
 * entry's handle is not open. INTR: a signal interrupted the wait. ERR_IO:
 * the OS refused. UNSUPPORTED: uart and none. On failure *ready is 0, and
 * every revents of set[0 .. n-1] is 0 unless n is above T_OS_POLL_MAX: such
 * an n is never used to reach memory, so set is then not touched.
 */
t_os_status_t t_os_poll(const t_os_t *os, t_os_pollfd_t *set, t_u32 n, t_u64 timeout_ns,
                        t_u32 *ready);

/* Linux uses a caller-owned, zero-initialized, noncopyable handle.
 * One owner serializes create, set_class and join. Keep arg alive until
 * join succeeds. A failed join leaves the handle live for retry.
 * The entry follows the pthread ABI. Its return value is discarded.
 * Normal class requires priority 0, FIFO takes 1..99 and may need privilege.
 * An invalid argument or ownership state returns BAD_ARG. A refused
 * OS operation returns ERR_IO. Unavailable backends return UNSUPPORTED.
 * Stack size is in bytes, at least 16384 and subject to the lane minimum. */
typedef struct t_os_entry_s {
    void *(*const run)(void *context);
} t_os_entry_t;
/* A native identifier is valid only while live is true. */
typedef struct t_os_thread_s {
    t_thread_native_t native;
    t_bool live;
} t_os_thread_t;

/* @tartarus-resource acquire=t_os_thread_create release=t_os_thread_join object=th ok=T_OS_OK */

/* Start entry with arg on a fresh stack and publish the handle on success. */
t_os_status_t t_os_thread_create(t_u32 stack_bytes, t_os_entry_t entry, void *arg,
                                 t_os_thread_t *th);
/* Wait for a live thread and consume its handle on success. */
t_os_status_t t_os_thread_join(t_os_thread_t *th);
/* Apply the requested priority and scheduling policy to a live thread. */
t_os_status_t t_os_thread_set_class(const t_os_thread_t *th, t_u32 prio, t_bool rt);

/* Bit i % 32 of word i / 32 names logical CPU i. Pass 1..32 words.
 * A short output returns ERR_RANGE, never a truncated success. CPU count
 * is the calling thread's allowed count. Node masks are system-wide.
 * Intersect with allowed CPUs before pinning, then touch memory locally.
 * Node IDs may be sparse. Count reports the number of online nodes.
 * A null mask, invalid word count or empty affinity returns BAD_ARG.
 * Linux intersects requests with the task cpuset. Read back the actual
 * affinity to detect restrictions. Output is valid only on success.
 * Missing sysfs topology returns UNSUPPORTED. */
enum { T_OS_MASK_WORDS = 32 };
/* Count CPUs in the current affinity mask. */
t_os_status_t t_os_cpu_count(t_u32 *n);
/* Restrict the calling thread to a nonempty set of CPUs. */
t_os_status_t t_os_affinity_set(const t_u32 *mask_words, t_u32 n_words);
/* Read the calling thread affinity, zero extending to n_words. */
t_os_status_t t_os_affinity_get(t_u32 *mask_words, t_u32 n_words);
/* Return the number of online NUMA nodes. */
t_os_status_t t_os_numa_node_count(t_u32 *n);
/* Read one online node's CPUs. IDs >= 1024 return ERR_RANGE; offline return BAD_ARG;
 * a node without CPUs returns ERR_IO. */
t_os_status_t t_os_numa_node_cpus(t_u32 node, t_u32 *mask_words, t_u32 n_words);

#endif /* T_OS_H */
