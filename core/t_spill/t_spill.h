/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#ifndef T_SPILL_H
#define T_SPILL_H

#include "t_os.h"
#include "t_page_policy.h"

/* Caller-owned, single-owner store. Open once before use and close before
 * reuse. The last byte must fit a signed seek. Reads of unwritten ranges
 * yield zeros. On a fault discard the read buffer or retry the entire write.
 * Close attempts to scrub even partial writes and always drops the handle. */
typedef enum t_spill_status_e {
    T_SPILL_OK = 0,
    T_SPILL_ARG = 1,
    T_SPILL_IO = 2
} t_spill_status_t;

/* Opaque store state. The caller supplies storage. */
typedef struct t_spill_s {
    t_os_t os;
    t_os_fd_t fd;
    t_u32 width;
    t_u32 pages;
    t_u32 end;
} t_spill_t;

/* @tartarus-resource acquire=t_spill_open release=t_spill_close object=s ok=T_SPILL_OK */

/* Start an empty anonymous store with positive, seekable geometry. */
t_spill_status_t t_spill_open(t_spill_t *s, t_u32 page_bytes, t_u32 n_pages);

/* Write a nonempty prefix of one page. Retry a fault from the start. */
t_spill_status_t t_spill_write_bytes(t_spill_t *s, t_u32 page, t_bytes_t src);

/* Read a nonempty prefix into staging. Discard it after any fault. */
t_spill_status_t t_spill_read_bytes(const t_spill_t *s, t_u32 page, t_bytes_mut_t dst);

/* Attempt to overwrite all written bytes and close even after a fault. */
t_spill_status_t t_spill_close(t_spill_t *s);

/* Store one little-endian word into four writable bytes. */
void t_spill_encode_u32(t_u8 *dst, t_u32 value);

/* Load one little-endian word from four readable bytes. */
t_u32 t_spill_decode_u32(const t_u8 *src);

#endif
