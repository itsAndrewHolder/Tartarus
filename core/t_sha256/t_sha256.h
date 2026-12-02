/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef T_SHA256_H
#define T_SHA256_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

/* SHA-256 block size in bytes (512 bits). */
#define T_SHA256_BLOCK_SIZE  64U
/* SHA-256 digest size in bytes (256 bits). */
#define T_SHA256_DIGEST_SIZE 32U
/* Required output buffer capacity in bytes for hex digest + NUL. */
#define T_SHA256_HEX_SIZE    65U

/* Status codes returned by t_sha256 API functions. */
typedef enum {
    T_SHA256_OK = 0,
    T_SHA256_ERR_ARG = -1,
    T_SHA256_ERR_OVERFLOW = -2
} t_sha256_status_t;

/* Streaming SHA-256 context (caller-owned, zero heap allocation). */
typedef struct {
    t_u32  state[8];
    t_u32  bytes_lo;
    t_u32  bytes_hi;
    t_u8   buf[T_SHA256_BLOCK_SIZE];
    t_u32  buf_len;
    t_bool finalized;
} t_sha256_ctx_t;

/*
 * Initialize a SHA-256 context to NIST FIPS 180-4 initial hash values.
 * Returns T_SHA256_OK on success, or T_SHA256_ERR_ARG if ctx is NULL.
 */
t_i32 t_sha256_init(t_sha256_ctx_t *ctx);

/*
 * Feed len bytes from data into an initialized, non-finalized context.
 * len == 0U is a valid no-op (even if data is NULL).
 * Returns T_SHA256_ERR_OVERFLOW without mutating ctx if total bytes >= 2^61.
 */
t_i32 t_sha256_update(t_sha256_ctx_t *ctx, const t_u8 *data, t_u32 len);

/*
 * Finalize padding, write 32-byte big-endian digest, wipe sensitive state
 * (buf and state) via t_secure_zero, and mark ctx as finalized.
 */
t_i32 t_sha256_final(t_sha256_ctx_t *ctx, t_u8 out_digest[T_SHA256_DIGEST_SIZE]);

/*
 * One-shot SHA-256 digest computation over data[0..len-1].
 * Returns T_SHA256_OK on success or T_SHA256_ERR_ARG on invalid arguments.
 */
t_i32 t_sha256_hash(const t_u8 *data, t_u32 len, t_u8 out_digest[T_SHA256_DIGEST_SIZE]);

/*
 * Format a 32-byte digest as 64 lowercase ASCII hex digits plus NUL terminator.
 * Requires out_cap >= T_SHA256_HEX_SIZE (65U).
 */
t_i32 t_sha256_to_hex(const t_u8 digest[T_SHA256_DIGEST_SIZE], char *out_hex, t_u32 out_cap);

/*
 * Constant-time equality comparison over two 32-byte SHA-256 digests.
 * Returns T_FALSE if either pointer is NULL.
 */
t_bool t_sha256_equal(const t_u8 a[T_SHA256_DIGEST_SIZE], const t_u8 b[T_SHA256_DIGEST_SIZE]);

#ifdef __cplusplus
}
#endif

#endif /* T_SHA256_H */
