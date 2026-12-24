/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_SHA256_H
#define T_SHA256_H

#include "tartarus.h"

/* Bytes per SHA-256 message block. */
enum {
    T_SHA256_BLOCK_SIZE = 64
};
/* Bytes per SHA-256 digest. */
enum {
    T_SHA256_DIGEST_SIZE = 32
};
/* Bytes of a formatted digest: 64 lowercase hex characters plus a zero byte. */
enum {
    T_SHA256_HEX_SIZE = 65
};
/* 32-bit chaining words carried between blocks. */
enum {
    T_SHA256_CHAIN_WORDS = 8
};
/* Message schedule words held at once (a rolling window over the 64 rounds). */
enum {
    T_SHA256_SCHED_WORDS = 16
};

/* Result of every fallible t_sha256 call; each non-OK value is distinct. */
typedef enum t_sha256_status_e {
    T_SHA256_OK = 0,
    T_SHA256_ERR_ARG = 1,
    T_SHA256_ERR_OVERFLOW = 2,
    T_SHA256_ERR_FINALIZED = 3,
    T_SHA256_ERR_CAPACITY = 4
} t_sha256_status_t;

/*
 * Streaming SHA-256 context. Complete type so callers may place it anywhere;
 * callers never touch its members. The buffered partial block is kept as
 * big-endian packed words (unused bytes zero) and its byte count is the low
 * six bits of total_lo.
 */
typedef struct t_sha256_ctx_s {
    t_u32 chain[T_SHA256_CHAIN_WORDS];
    t_u32 pending[T_SHA256_SCHED_WORDS];
    t_u32 total_lo;
    t_u32 total_hi;
    t_u32 phase;
} t_sha256_ctx_t;

/* Reset ctx to the FIPS 180-4 initial state with an empty message. */
t_sha256_status_t t_sha256_init(t_sha256_ctx_t *ctx);

/*
 * Append len bytes at data. T_SHA256_ERR_OVERFLOW when the message would pass
 * 2^61 - 1 bytes, T_SHA256_ERR_FINALIZED after final, T_SHA256_ERR_ARG when
 * ctx is NULL, data is NULL with len > 0, or ctx does not hold an initialised
 * context. A refused call changes nothing.
 */
t_sha256_status_t t_sha256_update(t_sha256_ctx_t *ctx, const t_u8 *data, t_u32 len);

/*
 * Pad, write the 32-byte digest, wipe ctx and mark it finalised.
 * T_SHA256_ERR_FINALIZED after final; T_SHA256_ERR_ARG when an argument is
 * NULL or ctx does not hold an initialised context.
 */
t_sha256_status_t t_sha256_final(t_sha256_ctx_t *ctx, t_u8 *digest_out);

/* One-shot digest of len bytes at data into digest_out. */
t_sha256_status_t t_sha256_hash(const t_u8 *data, t_u32 len, t_u8 *digest_out);

/*
 * Format digest as 64 lowercase hex characters and a zero byte into hex_out.
 * Reports the 65 bytes needed through out_needed (optional) on OK and on
 * T_SHA256_ERR_CAPACITY; hex_out == NULL with hex_cap == 0 is a size query.
 * digest, hex_out and out_needed must be apart: when they overlap, the text
 * is not promised to be the digest's, but through hex_out nothing outside
 * hex_out[0 .. 64] is written.
 */
t_sha256_status_t t_sha256_to_hex(const t_u8 *digest, char *hex_out, t_u32 hex_cap,
                                  t_u32 *out_needed);

/* T_TRUE iff both 32-byte digests match; time independent of their contents. */
t_bool t_sha256_equal(const t_u8 *a, const t_u8 *b);

/*
 * Host-test observation hooks: t_sha256_update and t_sha256_hash with a
 * caller-owned schedule window (sched_words holds T_SHA256_SCHED_WORDS words)
 * for blocks compressed straight from data; zeroed with t_secure_zero before
 * return whenever it was used. Blocks completed in the context are compressed
 * in ctx->pending, which final wipes with the rest of the context. Production
 * code uses the plain forms.
 */
t_sha256_status_t t_sha256_update_sched(t_sha256_ctx_t *ctx, const t_u8 *data, t_u32 len,
                                        t_u32 *sched_words);

/* Observation hook for t_sha256_hash; see t_sha256_update_sched. */
t_sha256_status_t t_sha256_hash_sched(const t_u8 *data, t_u32 len, t_u8 *digest_out,
                                      t_u32 *sched_words);

#endif /* T_SHA256_H */
