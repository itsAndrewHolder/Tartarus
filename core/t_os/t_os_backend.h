/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_OS_BACKEND_H
#define T_OS_BACKEND_H

#include "t_os.h"

/*
 * The backend interface of core/t_os (CP 7.12). Exactly one of
 * t_os_posix.c, t_os_uart.c and t_os_none.c is compiled on a lane
 * (source_when os_backend). t_os.c checks every argument and handle first
 * and calls these only with valid ones: bfd is a descriptor the backend
 * returned (or 0, 1, 2 for the standard handles), path has 1 ..
 * T_OS_PATH_MAX bytes and no NUL byte, flags passed t_os's checks, a
 * buffer view is valid and not empty. The tests also call them directly.
 */

/* A backend result: st, and on T_OS_OK the value (a descriptor, a byte
 * count <= the request, or a file position). */
typedef struct t_os_be_res_s {
    t_os_status_t st;
    t_u32 val;
} t_os_be_res_t;

/* The backend's kind (t_os_backend returns it). */
t_os_backend_t t_os_be_kind(void);

/* Open path with flags; val is the new descriptor. ERR_IO when the OS
 * refuses; UNSUPPORTED without a file system. */
t_os_be_res_t t_os_be_open(t_bytes_t path, t_u32 flags);

/* Unlink a validated path, or return UNSUPPORTED. */
t_os_status_t t_os_be_unlink(t_bytes_t path);

/* Open an anonymous owner-only file. The Linux backend ignores seq. */
t_os_be_res_t t_os_be_temp(t_u32 seq);

/* Read into buf with one OS call; val is the count, at most buf.len.
 * ERR_IO when the OS refuses (a bad descriptor). */
t_os_be_res_t t_os_be_read(t_u32 bfd, t_bytes_mut_t buf);

/* Write buf with one OS call; val is the count, at most buf.len. Errors as
 * for t_os_be_read. */
t_os_be_res_t t_os_be_write(t_u32 bfd, t_bytes_t buf);

/* Seek; val is the new position. ERR_RANGE when it does not fit a t_u32,
 * ERR_IO when the OS refuses. */
t_os_be_res_t t_os_be_seek(t_u32 bfd, t_i32 off, t_os_whence_t whence);

/* Close bfd. ERR_IO when the OS refuses. */
t_os_status_t t_os_be_close(t_u32 bfd);

/* Read the selected clock. Only OK changes *out. */
t_os_status_t t_os_be_clock(t_bool realtime, t_u64 *out);

/* Sleep for a relative duration in nanoseconds. */
t_os_status_t t_os_be_sleep(t_u64 ns);

/* Wait on word. OK indicates the kernel woke the caller. */
t_os_status_t t_os_be_wait(const volatile t_u32 *word, t_u32 expected, t_u64 timeout_ns);

/* Notify waiters. On success val is at most count, otherwise zero. */
t_os_be_res_t t_os_be_notify(const volatile t_u32 *word, t_u32 count);

/* What t_os_be_signal does with a signal (CP 7.15). */
typedef enum t_os_be_sigact_e {
    T_OS_BE_SIG_WATCH = 0,
    T_OS_BE_SIG_DEFAULT = 1,
    T_OS_BE_SIG_IGNORE = 2
} t_os_be_sigact_t;

/* The flag word a watch registers, passed by value like t_bytes_t. */
typedef struct t_os_be_flag_s {
    volatile t_u32 *word;
} t_os_be_flag_t;

/* Set the action of signal sig (a t_os_signal_t value checked by t_os.c):
 * WATCH registers flag.word (not NULL, sig below T_OS_SIG_PIPE) and installs
 * the signal's handler body; DEFAULT and IGNORE install that action and
 * forget the flag. ERR_IO when the OS refuses (a watch keeps the earlier
 * flag); UNSUPPORTED without signals. */
t_os_status_t t_os_be_signal(t_u32 sig, t_os_be_sigact_t how, t_os_be_flag_t flag);

/* Send signal sig (checked by t_os.c) to this process. Errors as for
 * t_os_be_signal. */
t_os_status_t t_os_be_raise(t_u32 sig);

/* A pipe the backend created: st, and on OK its read and write
 * descriptors. */
typedef struct t_os_be_pipe_s {
    t_os_status_t st;
    t_u32 rd;
    t_u32 wr;
} t_os_be_pipe_t;

/* Create a pipe (t_os_pipe). ERR_IO when the OS refuses, UNSUPPORTED
 * without pipes. */
t_os_be_pipe_t t_os_be_pipe(void);

/* Floating-point environment (CP 7.16), arguments checked by t_os.c. */

/* The rounding mode as a t_os_fp_round_t value in val. ERR_IO when the
 * register holds no mode; UNSUPPORTED without an FP environment. */
t_os_be_res_t t_os_be_fp_round_get(void);

/* Set the rounding mode (a t_os_fp_round_t value below 4). */
t_os_status_t t_os_be_fp_round_set(t_u32 mode);

/* The raised flags as T_OS_FP_* bits in val. */
t_os_be_res_t t_os_be_fp_flags_get(void);

/* Clear the T_OS_FP_* bits of mask (within T_OS_FP_ALL). */
t_os_status_t t_os_be_fp_flags_clear(t_u32 mask);

/* Flush-to-zero on or off; UNSUPPORTED where the CPU has none. */
t_os_status_t t_os_be_fp_ftz_set(t_bool on);

/* Sockets and readiness (CP 7.17), arguments and handles checked by
 * t_os.c; bfd is a socket's backend descriptor. Statuses as in t_os.h. */

/* Open a socket (family and type are t_os_family_t and t_os_socktype_t
 * values); val is its descriptor. */
t_os_be_res_t t_os_be_sock_open(t_u32 family, t_u32 type);

/* Bind bfd to addr. */
t_os_status_t t_os_be_sock_bind(t_u32 bfd, t_os_addr_t addr);

/* Listen on bfd with backlog (1 .. T_OS_BACKLOG_MAX). */
t_os_status_t t_os_be_sock_listen(t_u32 bfd, t_u32 backlog);

/* A connection the backend accepted: st, and on OK its descriptor and its
 * peer. */
typedef struct t_os_be_conn_s {
    t_os_status_t st;
    t_u32 bfd;
    t_os_addr_t peer;
} t_os_be_conn_t;

/* Accept a connection on bfd. */
t_os_be_conn_t t_os_be_sock_accept(t_u32 bfd);

/* Connect bfd to addr. */
t_os_status_t t_os_be_sock_connect(t_u32 bfd, t_os_addr_t addr);

/* Send buf on bfd to *to (NULL: the connected peer); val is the count
 * sent, at most buf.len. */
t_os_be_res_t t_os_be_sock_send(t_u32 bfd, t_bytes_t buf, const t_os_addr_t *to);

/* A receive: st, and on OK the count and (when asked) the sender. */
typedef struct t_os_be_recv_s {
    t_os_status_t st;
    t_u32 n;
    t_os_addr_t from;
} t_os_be_recv_t;

/* Receive into buf on bfd, and the sender when want_from is T_TRUE. */
t_os_be_recv_t t_os_be_sock_recv(t_u32 bfd, t_bytes_mut_t buf, t_bool want_from);

/* Shut down bfd (a t_os_shut_t value). */
t_os_status_t t_os_be_sock_shutdown(t_u32 bfd, t_u32 how);

/* Make bfd nonblocking (T_TRUE) or blocking. */
t_os_status_t t_os_be_sock_nonblock(t_u32 bfd, t_bool on);

/* A pending socket error the backend took: st of the query, and on OK the
 * error itself (OK: none). */
typedef struct t_os_be_sockerr_s {
    t_os_status_t st;
    t_os_status_t code;
} t_os_be_sockerr_t;

/* Take bfd's pending error. */
t_os_be_sockerr_t t_os_be_sock_error(t_u32 bfd);

/* One entry of a backend poll set: descriptor, T_OS_POLL_IN/OUT asked,
 * T_OS_POLL_* found. */
typedef struct t_os_be_pollfd_s {
    t_u32 bfd;
    t_u32 events;
    t_u32 revents;
} t_os_be_pollfd_t;

/* Wait on set[0 .. n-1] (n <= T_OS_POLL_MAX) for up to timeout_ms
 * milliseconds (-1: no limit); every revents is set, and val counts the
 * entries with revents not 0. */
t_os_be_res_t t_os_be_poll(t_os_be_pollfd_t *set, t_u32 n, t_i32 timeout_ms);

/*
 * The backend's program end, called by t_os_halt with the exit status:
 * the C library's _exit (posix), t_rt_halt (uart) or a function that
 * returns (none). It is an object, not a function of the slice, because
 * no test can run a call that ends the program and still report.
 */
extern void (*const t_os_be_exit)(t_i32 code);

/* Thread and placement backends. The portable layer owns live state. */
t_os_status_t t_os_be_create(t_u32 bytes, t_os_entry_t entry, void *arg, t_os_thread_t *th);
/* Join an existing native thread without changing the live flag. */
t_os_status_t t_os_be_join(const t_os_thread_t *th);
/* Change native scheduler class and priority. */
t_os_status_t t_os_be_class(const t_os_thread_t *th, t_u32 prio, t_bool rt);
/* Set the full native mask from T_OS_MASK_WORDS portable words. */
t_os_status_t t_os_be_pin(const t_u32 *mask);
/* Store the full affinity in T_OS_MASK_WORDS portable words. */
t_os_status_t t_os_be_allowed(t_u32 *mask);
/* Set or clear one bit, refusing indices outside the supplied words. */
t_os_status_t t_os_mask_bit(t_u32 *mask, t_u32 words, t_u32 bit, t_bool set);
/* Count set bits in at most T_OS_MASK_WORDS words. */
t_u32 t_os_mask_count(const t_u32 *mask, t_u32 words);
/* Commit a successful ownership transition and preserve any error. */
t_os_status_t t_os_thread_result(t_os_thread_t *th, t_bool creating, t_os_status_t result);
/* Read the system online node or CPU set into T_OS_MASK_WORDS words. */
t_os_status_t t_os_online_mask(t_bool nodes, t_u32 *mask);

#endif /* T_OS_BACKEND_H */
