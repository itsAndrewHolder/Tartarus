/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_sort.h"

/* One original index followed by eight bytes of key and payload. */
enum { CAP = 96, SIZE = 9 };

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

/* Independent bytewise ordering. Visit integer bytes most significant first. */
static t_i32 compare(const t_u8 *a, const t_u8 *b, t_sort_key_t key)
{
    t_u32 i;

    for (i = 0U; i < key.width; ++i) {
        t_u32 j = (key.kind == T_SORT_BYTES) ? i : (key.width - 1U - i);
        t_u32 bias = ((key.kind == T_SORT_I32) && (i == 0U)) ? 128U : 0U;
        t_u32 x = (t_u32)a[j] ^ bias;
        t_u32 y = (t_u32)b[j] ^ bias;
        if (x != y) {
            return ((x < y) == (key.order == T_SORT_ASC)) ? -1 : 1;
        }
    }
    return 0;
}

static void check_sort(const t_u8 *src, const t_u32 *ref, t_u32 n,
                       t_sort_key_t key, t_u8 *scratch, const t_u8 *needle)
{
    t_u8 buf[CAP * SIZE];
    t_bool seen[CAP] = { T_FALSE };
    t_u32 i;
    t_u32 j;
    t_u32 pos;
    t_u32 expected = 0U;

    for (i = 0U; i < n; ++i) {
        buf[i * SIZE] = (t_u8)i;
        for (j = 0U; j < 8U; ++j) {
            buf[(i * SIZE) + 1U + j] = src[(i * 8U) + j];
        }
    }
    t_assert(t_sort_records(buf, n, SIZE, key, scratch, (n / 2U) * SIZE));
    t_assert(t_sort_is_sorted(buf, n, SIZE, key));
    for (i = 0U; i < n; ++i) {
        t_u32 tag = buf[i * SIZE];
        const t_u8 *want = &src[ref[i] * 8U];
        t_assert((tag < n) && !seen[tag]);
        seen[tag] = T_TRUE;
        t_assert((scratch == NULL) || (tag == ref[i]));
        t_assert(compare(&buf[(i * SIZE) + 1U], want, key) == 0);
        for (j = 0U; j < 8U; ++j) {
            t_assert(buf[(i * SIZE) + 1U + j] == src[(tag * 8U) + j]);
        }
        if (compare(want, needle, key) < 0) {
            ++expected;
        }
    }
    t_assert(t_sort_search(buf, n, SIZE, key, needle, &pos));
    t_assert(pos == expected);
}

/* The typed permutations of the n records as numbers: ref is their one stable
 * ascending order when key says so, and the keys keep their values (CP 9.13m). */
static void check_perm(const t_u8 *src, const t_u32 *ref, t_u32 n, t_sort_key_t key)
{
    t_u32 words[CAP];
    t_i32 numbers[CAP];
    t_u64 pairs[CAP];
    t_u32 perm[CAP + 1];
    t_u32 i;

    if ((key.order != T_SORT_ASC)
        || ((key.kind != T_SORT_U32) && (key.kind != T_SORT_I32) && (key.kind != T_SORT_U64))) {
        return;
    }
    for (i = 0U; i < n; ++i) {
        const t_u8 *at = &src[i * 8U];
        t_u32 lo = (t_u32)at[0] | ((t_u32)at[1] << 8U) | ((t_u32)at[2] << 16U)
                   | ((t_u32)at[3] << 24U);
        t_u32 hi = (t_u32)at[4] | ((t_u32)at[5] << 8U) | ((t_u32)at[6] << 16U)
                   | ((t_u32)at[7] << 24U);

        words[i] = lo;
        numbers[i] = (t_i32)lo;
        pairs[i] = t_u64_add(t_u64_shl(t_u64_from_u32(hi), 32U), t_u64_from_u32(lo));
    }
    perm[n] = (t_u32)CAP;
    if (key.kind == T_SORT_U32) {
        t_assert(t_sort_perm_u32(words, perm, n));
    } else if (key.kind == T_SORT_I32) {
        t_assert(t_sort_perm_i32(numbers, perm, n));
    } else {
        t_assert(t_sort_perm_u64(pairs, perm, n));
    }
    for (i = 0U; i < n; ++i) {
        t_assert(perm[i] == ref[i]);
    }
    t_assert(perm[n] == (t_u32)CAP);
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    static const t_u32 widths[6] = { 1U, 2U, 4U, 4U, 8U, 0U };
    static const t_sort_kind_t kinds[6] = {
        T_SORT_U8, T_SORT_U16, T_SORT_U32, T_SORT_I32, T_SORT_U64, T_SORT_BYTES
    };
    t_sort_key_t key;
    t_u32 ref[CAP];
    t_u8 scratch[(CAP / 2) * SIZE];
    t_u32 i;
    t_u32 n;
    const t_u8 *src;

    if ((size < 10U) || (size > (10U + (CAP * 8U)))) {
        return 0;
    }
    n = (t_u32)((size - 10U) / 8U);
    key.offset = 1U;
    key.kind = kinds[data[0] % 6U];
    key.width = (key.kind == T_SORT_BYTES) ? (1U + (data[1] % 8U)) : widths[key.kind];
    key.order = ((data[1] & 8U) == 0U) ? T_SORT_ASC : T_SORT_DESC;
    src = &data[10];
    for (i = 0U; i < n; ++i) {
        t_u32 j = i;
        while ((j > 0U) && (compare(&src[i * 8U], &src[ref[j - 1U] * 8U], key) < 0)) {
            ref[j] = ref[j - 1U];
            --j;
        }
        ref[j] = i;
    }
    check_sort(src, ref, n, key, scratch, &data[2]);
    check_sort(src, ref, n, key, NULL, &data[2]);
    check_perm(src, ref, n, key);
    return 0;
}
