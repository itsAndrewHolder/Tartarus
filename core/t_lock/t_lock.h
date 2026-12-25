/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_LOCK_H
#define T_LOCK_H

#include "tartarus.h"
#include "t_json.h"
#include "t_sha256.h"

/* Expected lowercase/hex character count for a SHA-256 contract digest. */
enum {
    T_LOCK_HEX_LEN = 64
};
/* Maximum entries supported per lock map (test_hashes, formal_hashes, etc.). */
enum {
    T_LOCK_MAX_MAP_ENTRIES = 32
};

/* Canonical digest entry kind tags passed to t_lock_hash_add_entry. */
typedef enum t_lock_entry_kind_e {
    T_LOCK_ENTRY_TEST = 0,
    T_LOCK_ENTRY_FORMAL = 1,
    T_LOCK_ENTRY_ORACLE_SRC = 2,
    T_LOCK_ENTRY_ORACLE_DIFF = 3,
    T_LOCK_ENTRY_DEP = 4
} t_lock_entry_kind_t;

/* Verification and hashing status codes returned by t_lock API functions. */
typedef enum t_lock_status_e {
    T_LOCK_OK = 0,
    T_LOCK_ERR_ARG = -1,
    T_LOCK_ERR_JSON = -2,
    T_LOCK_ERR_SCHEMA = -3,
    T_LOCK_ERR_HEX = -4,
    T_LOCK_ERR_DIGEST = -5,
    T_LOCK_ERR_LIMIT = -6
} t_lock_status_t;

/* Streaming canonical contract lock digest builder (zero heap allocation). */
typedef struct t_lock_hasher_s {
    t_sha256_ctx_t sha;
    t_bool active;
} t_lock_hasher_t;

/* Parsed structural counts and computed canonical lock digest output. */
typedef struct t_lock_report_s {
    t_i32 status;
    t_u32 test_count;
    t_u32 formal_count;
    t_u32 oracle_src_count;
    t_u32 oracle_diff_count;
    t_u32 dep_count;
    char computed_digest[T_SHA256_HEX_SIZE];
} t_lock_report_t;

/*
 * Return T_TRUE iff s != NULL, len == T_LOCK_HEX_LEN (64U), and every byte
 * in s[0..63] is an ASCII hex digit ('0'-'9', 'a'-'f', or 'A'-'F').
 */
t_bool t_lock_is_hex64(const char *s, t_u32 len);

/*
 * Compares two 64-character hex SHA-256 digests: decodes both into 32-byte
 * buffers and compares those in constant time (t_sha256_equal). The decoding
 * is not constant in time: it stops at the first character that is no digit.
 * Returns T_FALSE if either digest is NULL or not valid hex64.
 */
t_bool t_lock_digest_equal(const char *a,
                           t_u32 a_len,
                           const char *b,
                           t_u32 b_len);

/*
 * Initialize a canonical lock digest stream with manifest_hash and header_hash.
 * Validates both are valid hex64 strings and feeds "<manifest>|<header>".
 */
t_i32 t_lock_hash_begin(t_lock_hasher_t *h,
                        const char *manifest_hash,
                        t_u32 manifest_len,
                        const char *header_hash,
                        t_u32 header_len);

/*
 * Append one canonical entry of kind T_LOCK_ENTRY_* to an active hasher.
 * key/key_len is unused when kind == T_LOCK_ENTRY_ORACLE_DIFF.
 */
t_i32 t_lock_hash_add_entry(t_lock_hasher_t *h,
                            t_u32 kind,
                            const char *key,
                            t_u32 key_len,
                            const char *val,
                            t_u32 val_len);

/*
 * Finalize the canonical lock digest stream and write 64 lowercase hex digits
 * plus NUL terminator into out_hex[T_SHA256_HEX_SIZE].
 */
t_i32 t_lock_hash_final(t_lock_hasher_t *h, char out_hex[T_SHA256_HEX_SIZE]);

/*
 * Parse and verify a .tartarus-lock.json buffer using caller-owned tok_buf.
 * Validates schema fields, hex64 digests, and recomputes lock_digest in
 * canonical sorted key order, comparing against JSON "lock_digest".
 */
t_i32 t_lock_verify_json(const t_u8 *json_buf,
                         t_u32 json_len,
                         t_json_tok_t *tok_buf,
                         t_u32 tok_cap,
                         t_lock_report_t *out_report);

#endif /* T_LOCK_H */
