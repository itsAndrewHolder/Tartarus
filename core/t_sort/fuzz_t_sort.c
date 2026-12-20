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
    return 0;
}
