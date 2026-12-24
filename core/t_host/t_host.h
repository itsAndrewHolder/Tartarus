/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_HOST_H
#define T_HOST_H

#include "t_os.h"

/* Stable main return codes. No function here ends the program itself, but a
 * write to a pipe whose read end is closed raises PIPE, whose default action
 * does; after t_os_signal_ignore(T_OS_SIG_PIPE) it is T_HOST_IO. */
typedef enum t_host_status_e {
    T_HOST_OK = 0,
    T_HOST_ERR_ARGUMENT = 1,
    T_HOST_TOO_BIG = 2,
    T_HOST_IO = 3,
    T_HOST_UNSUPPORTED = 4,
    T_HOST_MISSING = 5
} t_host_status_t;

/* Borrowed process arguments. Keep argv and its strings alive and unchanged. */
typedef struct t_host_s {
    char *const *args;
    t_u32 count;
} t_host_t;

/* Initialize from main. A zero count permits a null vector. */
t_host_status_t t_host_init(t_host_t *h, t_i32 argc, char *const argv[]);

/* Argument count including the program name, or zero for a null context. */
t_u32 t_host_argc(const t_host_t *h);

/* Borrow argument i without its terminator, up to 32767 bytes. */
t_host_status_t t_host_arg(const t_host_t *h, t_u32 i, t_bytes_t *view);

/* Copy a value without its terminator. No concurrent environment changes.
 * ERR_ARGUMENT: a null h or len, a null out at cap above zero, or a name that
 * is empty, holds '=' or a zero byte, or has 32767 bytes or more.
 * Search at most 32767 entries; other variables may have any length. TOO_BIG
 * means more than cap bytes, an entry of name over 32767 bytes, or no answer
 * in 32767 entries. Empty values succeed.
 * For this and read_file, len is zero on failure, out may be null only at
 * cap zero and must not overlap inputs or len. */
t_host_status_t t_host_getenv(const t_host_t *h, t_bytes_t name, t_u8 *out,
                              t_u32 cap, t_u32 *len);

/* Read through EOF or report TOO_BIG. Ignore buffer contents on failure. */
t_host_status_t t_host_read_file(t_bytes_t path, t_u8 *buf, t_u32 cap, t_u32 *len);

/* Create or truncate, then write all bytes. Errors may leave a partial file. */
t_host_status_t t_host_write_file(t_bytes_t path, t_bytes_t data);

/* Write all bytes to standard output or the guest console. */
t_host_status_t t_host_out(t_bytes_t data);

/* Write all bytes to standard error or the guest console. */
t_host_status_t t_host_err(t_bytes_t data);

/* Monotonic nanoseconds. A ticks-only clock is unsupported. */
t_host_status_t t_host_clock_ns(t_u64 *out);

/* Map a status to 0 through 125, reserving 125 for unknown statuses. */
t_u8 t_host_exit_code(t_host_status_t status);

#endif
