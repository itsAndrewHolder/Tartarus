/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_lock.h"

int main(void)
{
    char hex_a[T_SHA256_HEX_SIZE];
    char hex_b[T_SHA256_HEX_SIZE];
    t_u8 sym_hex[T_LOCK_HEX_LEN];
    t_u32 i;
    t_u32 idx = t_nondet_u32() & (t_u32)63U;
    t_u32 bad_len = t_nondet_u32();
    t_lock_hasher_t hasher;
    t_lock_report_t rep;

    for (i = (t_u32)0U; i < (t_u32)T_LOCK_HEX_LEN; ++i) {
        hex_a[i] = 'a';
        hex_b[i] = 'a';
        sym_hex[i] = t_nondet_u8();
    }
    hex_a[T_LOCK_HEX_LEN] = '\0';
    hex_b[T_LOCK_HEX_LEN] = '\0';

    /* SAFETY: byte array passed as char* to t_lock_is_hex64 for symbolic check. */
    (void)t_lock_is_hex64((const char *)sym_hex, (t_u32)T_LOCK_HEX_LEN);
    if (bad_len != (t_u32)T_LOCK_HEX_LEN) {
        T_ASSERT(t_lock_is_hex64(hex_a, bad_len) == T_FALSE);
    }

    T_ASSERT(t_lock_digest_equal(hex_a, (t_u32)T_LOCK_HEX_LEN,
                                 hex_b, (t_u32)T_LOCK_HEX_LEN) == T_TRUE);
    hex_b[idx] = 'b';
    T_ASSERT(t_lock_digest_equal(hex_a, (t_u32)T_LOCK_HEX_LEN,
                                 hex_b, (t_u32)T_LOCK_HEX_LEN) == T_FALSE);

    T_ASSERT(t_lock_hash_begin(NULL, hex_a, (t_u32)T_LOCK_HEX_LEN,
                               hex_b, (t_u32)T_LOCK_HEX_LEN) == (t_i32)T_LOCK_ERR_ARG);
    T_ASSERT(t_lock_hash_begin(&hasher, hex_a, (t_u32)63U,
                               hex_b, (t_u32)T_LOCK_HEX_LEN) == (t_i32)T_LOCK_ERR_HEX);
    T_ASSERT(t_lock_verify_json(NULL, (t_u32)0U, NULL, (t_u32)0U, &rep) ==
             (t_i32)T_LOCK_ERR_ARG);
    return 0;
}
