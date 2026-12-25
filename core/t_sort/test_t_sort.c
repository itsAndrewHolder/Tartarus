/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_sort.h"

static void test_records(void)
{
    t_sort_key_t key = { 1U, T_SORT_U8, 0U, T_SORT_DESC };
    t_u8 data[10] = { 0U, 2U, 1U, 3U, 2U, 2U, 3U, 1U, 4U, 3U };
    t_u8 scratch[4];
    t_u8 needle = 2U;
    t_u32 pos = 0U;

    t_assert(!t_sort_is_sorted(data, 5U, 2U, key));
    t_assert(!t_sort_records(data, 5U, 2U, key, scratch, 3U));
    t_assert(t_sort_records(data, 5U, 2U, key, scratch, 4U));
    t_assert(t_sort_is_sorted(data, 5U, 2U, key));
    t_assert((data[0] == 1U) && (data[2] == 4U) && (data[4] == 0U));
    t_assert((data[6] == 2U) && (data[8] == 3U));
    t_assert(t_sort_search(data, 5U, 2U, key, &needle, &pos));
    t_assert(pos == 2U);
    key.order = T_SORT_ASC;
    t_assert(t_sort_records(data, 5U, 2U, key, NULL, 0U));
    t_assert(t_sort_is_sorted(data, 5U, 2U, key));
    t_assert(t_sort_search(data, 5U, 2U, key, &needle, &pos));
    t_assert(pos == 1U);
    t_emit_u32("lower_bound", pos);
}

static void test_numbers(void)
{
    t_sort_key_t key = { 0U, T_SORT_U64, 0U, T_SORT_ASC };
    t_u8 data[24] = { 0U };
    t_u8 scratch[8];

    t_le32_write(&data[4], 1U);
    t_le32_write(&data[8], (t_u32)0xFFFFFFFFUL);
    t_le32_write(&data[16], 1U);
    t_assert(t_sort_records(data, 3U, 8U, key, scratch, 8U));
    t_assert(t_le32_read(data) == 1U);
    t_assert(t_le32_read(&data[8]) == (t_u32)0xFFFFFFFFUL);
    t_assert(t_le32_read(&data[20]) == 1U);
    key.kind = T_SORT_I32;
    t_assert(t_sort_records(data, 3U, 8U, key, NULL, 0U));
    t_assert(t_le32_read(data) == (t_u32)0xFFFFFFFFUL);
    key.kind = T_SORT_U32;
    t_assert(t_sort_records(data, 3U, 8U, key, NULL, 0U));
    t_assert(t_le32_read(data) == 0U);
    key.kind = T_SORT_U16;
    t_assert(t_sort_is_sorted(data, 3U, 8U, key));
    key.kind = T_SORT_BYTES;
    key.width = 8U;
    t_assert(t_sort_is_sorted(data, 3U, 8U, key));
    t_emit_u32("sort_high", t_le32_read(&data[4]));
}

static void test_args(void)
{
    t_sort_key_t key = { 0U, T_SORT_BYTES, 0U, T_SORT_ASC };
    t_u8 a[2] = { 1U, 0U };
    t_u8 spare = 0U;
    t_u32 pos = 1U;

    t_assert(!t_sort_records(a, 1U, 2U, key, NULL, 0U));
    key.width = 2U;
    t_assert(!t_sort_records(a, (t_u32)0xFFFFFFFFUL, 2U, key, NULL, 0U));
    t_assert(!t_sort_records(NULL, 1U, 2U, key, NULL, 0U));
    t_assert(t_sort_records(NULL, 0U, 2U, key, NULL, 0U));
    t_assert(!t_sort_search(a, 1U, 2U, key, NULL, &pos));
    t_assert(!t_sort_search(a, 1U, 2U, key, a, NULL));
    t_assert(t_sort_search(NULL, 0U, 2U, key, a, &pos));
    t_assert(pos == 0U);
    key.offset = 1U;
    t_assert(!t_sort_records(a, 1U, 2U, key, NULL, 0U));
    /* The rest of the header's list: offset at the end, size 0, a key wider
     * than the record, and scratch only when there is something to merge. */
    key.offset = 2U;
    t_assert(!t_sort_records(a, 1U, 2U, key, NULL, 0U));
    key.offset = 0U;
    t_assert(!t_sort_records(a, 1U, 0U, key, NULL, 0U));
    t_assert(!t_sort_is_sorted(a, 1U, 0U, key));
    pos = 9U;
    t_assert(!t_sort_search(a, 1U, 0U, key, a, &pos));
    t_assert(pos == 9U);
    t_assert(t_sort_records(a, 1U, 2U, key, a, 0U));
    key.width = 1U;
    t_assert(!t_sort_records(a, 2U, 1U, key, &spare, 0U));
    t_assert((a[0] == 1U) && (a[1] == 0U));
    t_assert(t_sort_records(a, 2U, 1U, key, &spare, 1U));
    t_assert((a[0] == 0U) && (a[1] == 1U));
    key.kind = T_SORT_U16;
    t_assert(!t_sort_records(a, 2U, 1U, key, NULL, 0U));
    t_assert(t_sort_records(a, 1U, 2U, key, NULL, 0U));
    key.kind = T_SORT_U32;
    t_assert(!t_sort_records(a, 1U, 2U, key, NULL, 0U));
    key.kind = T_SORT_I32;
    t_assert(!t_sort_records(a, 1U, 2U, key, NULL, 0U));
    key.kind = T_SORT_U64;
    t_assert(!t_sort_records(a, 1U, 2U, key, NULL, 0U));
}

static void test_perm(void)
{
    const t_u32 u[3] = { 2U, 1U, 1U };
    const t_i32 s[3] = { 2, 0, -1 };
    t_u64 w[3];
    t_u32 p[3];

    w[0] = t_u64_from_u32(1U);
    w[1] = t_u64_shl(w[0], 32U);
    w[2] = t_u64_from_u32(0U);
    t_assert(t_sort_perm_u32(u, p, 3U));
    t_assert((p[0] == 1U) && (p[1] == 2U) && (p[2] == 0U));
    t_assert(t_sort_perm_i32(s, p, 3U));
    t_assert((p[0] == 2U) && (p[1] == 1U) && (p[2] == 0U));
    t_assert(t_sort_perm_u64(w, p, 3U));
    t_assert((p[0] == 2U) && (p[1] == 0U) && (p[2] == 1U));
    t_assert(!t_sort_perm_u32(NULL, p, 3U));
    t_assert(!t_sort_perm_i32(NULL, p, 3U));
    t_assert(!t_sort_perm_u64(NULL, p, 3U));
    t_assert(!t_sort_perm_u32(u, NULL, 3U));
    t_assert(t_sort_perm_u32(NULL, NULL, 0U));
    t_assert((p[0] == 2U) && (p[1] == 0U) && (p[2] == 1U));
    t_emit_u32("perm_last", p[2]);
}

/* CP 9.13m: what a wrong t_sort passed until now. A 16-bit key, a key of two
 * bytes that differ in the last one only, more records than a shallow heap or
 * a short search can put right, and ties of i32 and u64 keys. */
static void test_weak_spots(void)
{
    t_sort_key_t key = { 0U, T_SORT_U16, 0U, T_SORT_ASC };
    t_u8 pairs[6] = { 0U, 2U, 1U, 1U, 0U, 1U };
    t_u8 two[4] = { 1U, 2U, 1U, 1U };
    t_u8 many[32];
    const t_i32 same_s[2] = { -1, -1 };
    t_u64 same_w[2];
    t_u32 perm[2];
    t_u32 pos = 0U;
    t_u32 i;

    t_assert(!t_sort_is_sorted(pairs, 3U, 2U, key));
    t_assert(t_sort_records(pairs, 3U, 2U, key, NULL, 0U));
    t_assert((t_le16_read(pairs) == 0x0100U) && (t_le16_read(&pairs[2]) == 0x0101U));
    t_assert(t_le16_read(&pairs[4]) == 0x0200U);
    key.kind = T_SORT_BYTES;
    key.width = 2U;
    t_assert(!t_sort_is_sorted(two, 2U, 2U, key));
    t_assert(t_sort_records(two, 2U, 2U, key, NULL, 0U));
    t_assert((two[1] == 1U) && (two[3] == 2U));

    key.kind = T_SORT_U8;
    for (i = 0U; i < 32U; ++i) {
        many[i] = (t_u8)(((i * 11U) + 5U) & 31U);
    }
    t_assert(t_sort_records(many, 32U, 1U, key, NULL, 0U));
    for (i = 0U; i < 32U; ++i) {
        const t_u8 value = (t_u8)i;

        t_assert(many[i] == value);
        t_assert(t_sort_search(many, 32U, 1U, key, &value, &pos));
        t_assert(pos == i);
    }

    same_w[0] = t_u64_from_u32(7U);
    same_w[1] = same_w[0];
    t_assert(t_sort_perm_i32(same_s, perm, 2U));
    t_assert((perm[0] == 0U) && (perm[1] == 1U));
    t_assert(t_sort_perm_u64(same_w, perm, 2U));
    t_assert((perm[0] == 0U) && (perm[1] == 1U));
}

int main(void)
{
    test_records();
    test_numbers();
    test_args();
    test_perm();
    test_weak_spots();
    return 0;
}
