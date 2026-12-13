/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_sort.h"

static t_u32 key_width(t_sort_key_t key)
{
    t_u32 width = 0U;

    switch (key.kind) {
    case T_SORT_U8:
        width = 1U;
        break;
    case T_SORT_U16:
        width = 2U;
        break;
    case T_SORT_U32:
    case T_SORT_I32:
        width = 4U;
        break;
    case T_SORT_U64:
        width = 8U;
        break;
    case T_SORT_BYTES:
        width = key.width;
        break;
    default:
        break;
    }
    t_assert(((key.kind == T_SORT_BYTES) || (width <= 8U)) ? T_TRUE : T_FALSE);
    return width;
}

static t_bool valid(const t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key)
{
    t_u32 width = key_width(key);

    return (((base != NULL) || (count == 0U)) && (key.offset < size) &&
            (width > 0U) && (width <= (size - key.offset)) &&
            ((key.order == T_SORT_ASC) || (key.order == T_SORT_DESC)) &&
            (count <= ((t_u32)0xFFFFFFFFUL / size))) ? T_TRUE : T_FALSE;
}

static t_u64 read_wide(const t_u8 *p)
{
    t_u64 high = t_u64_from_u32(t_le32_read(&p[4]));
    t_u64 low = t_u64_from_u32(t_le32_read(p));

    return t_u64_add(t_u64_shl(high, 32U), low);
}

static t_bool before(const t_u8 *a, const t_u8 *b, t_sort_key_t key)
{
    t_u32 x = 0U;
    t_u32 y = 0U;
    t_u32 i;
    t_i32 cmp;

    t_assert(((a != NULL) && (b != NULL)) ? T_TRUE : T_FALSE);
    switch (key.kind) {
    case T_SORT_U8:
        x = (t_u32)a[0] & 0xFFU;
        y = (t_u32)b[0] & 0xFFU;
        break;
    case T_SORT_U16:
        x = t_le16_read(a);
        y = t_le16_read(b);
        break;
    case T_SORT_U32:
    case T_SORT_I32:
        x = t_le32_read(a);
        y = t_le32_read(b);
        if (key.kind == T_SORT_I32) {
            x ^= (t_u32)0x80000000UL;
            y ^= (t_u32)0x80000000UL;
        }
        break;
    case T_SORT_U64:
        cmp = t_u64_cmp(read_wide(a), read_wide(b));
        x = (cmp > 0) ? 1U : 0U;
        y = (cmp < 0) ? 1U : 0U;
        break;
    case T_SORT_BYTES:
        for (i = 0U; (i < key.width) && (x == y); ++i) {
            x = (t_u32)a[i] & 0xFFU;
            y = (t_u32)b[i] & 0xFFU;
        }
        break;
    default:
        break;
    }
    return ((key.order == T_SORT_ASC) ? (x < y) : (x > y)) ? T_TRUE : T_FALSE;
}

t_bool t_sort_is_sorted(const t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key)
{
    t_bool ok = valid(base, count, size, key);
    t_u32 i;

    for (i = 1U; (i < count) && ok; ++i) {
        t_u32 pos = (i * size) + key.offset;
        ok = before(&base[pos], &base[pos - size], key) ? T_FALSE : T_TRUE;
    }
    return ok;
}

t_bool t_sort_search(const t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key,
                     const t_u8 *value, t_u32 *index)
{
    t_bool ok = ((valid(base, count, size, key) == T_TRUE) &&
                 (value != NULL) && (index != NULL)) ? T_TRUE : T_FALSE;

    if (ok == T_TRUE) {
        t_u32 lo = 0U;
        t_u32 hi = count;
        t_u32 step;

        t_assert((size > 0U) ? T_TRUE : T_FALSE);
        for (step = 0U; (step < 32U) && (lo < hi); ++step) {
            t_u32 mid = lo + ((hi - lo) / 2U);
            if (before(&base[(mid * size) + key.offset], value, key) == T_TRUE) {
                lo = mid + 1U;
            } else {
                hi = mid;
            }
        }
        *index = lo;
    }
    return ok;
}

static void copy_bytes(t_u8 *dst, const t_u8 *src, t_u32 len)
{
    t_u32 i;

    for (i = 0U; i < len; ++i) {
        dst[i] = src[i];
    }
}

/* Right run is never longer than left. Emit equal right keys first when
 * filling from the end, leaving the equal left records earlier. */
static void merge_runs(t_u8 *base, t_u32 left, t_u32 right, t_u32 size,
                       t_sort_key_t key, t_u8 *scratch)
{
    t_u32 a = left * size;
    t_u32 b = right * size;
    t_u32 end;

    t_assert((left >= right) ? T_TRUE : T_FALSE);
    copy_bytes(scratch, &base[a], b);
    for (end = a + b; (end > 0U) && (b > 0U); end -= size) {
        if ((a > 0U) && (before(&scratch[(b - size) + key.offset],
                              &base[(a - size) + key.offset], key) == T_TRUE)) {
            a -= size;
            copy_bytes(&base[end - size], &base[a], size);
        } else {
            b -= size;
            copy_bytes(&base[end - size], &scratch[b], size);
        }
    }
}

static void merge_sort(t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key, t_u8 *scratch)
{
    t_u32 run;

    t_assert((scratch != NULL) ? T_TRUE : T_FALSE);
    for (run = 1U; run < count; run += run) {
        t_u32 start = 0U;
        while (start < (count - run)) {
            t_u32 remain = (count - start) - run;
            t_u32 right = (remain < run) ? remain : run;
            t_u32 offset = start * size;
            merge_runs(&base[offset], run, right, size, key, scratch);
            start += run + right;
        }
        if (run >= (count - run)) {
            break;
        }
    }
}

/* A heap holds either encoded records or indices into one typed key array. */
typedef struct sort_heap_s {
    t_u8 *base;
    t_u32 size;
    t_sort_key_t key;
    t_u32 *perm;
    const t_u32 *u;
    const t_i32 *s;
    const t_u64 *wide;
} sort_heap_t;

static t_bool earlier(const sort_heap_t *h, t_u32 i, t_u32 j)
{
    t_bool less;

    t_assert((h != NULL) ? T_TRUE : T_FALSE);
    if (h->base != NULL) {
        less = before(&h->base[(i * h->size) + h->key.offset],
                      &h->base[(j * h->size) + h->key.offset], h->key);
    } else {
        t_bool equal;
        t_u32 a = h->perm[i];
        t_u32 b = h->perm[j];

        if (h->u != NULL) {
            less = (h->u[a] < h->u[b]) ? T_TRUE : T_FALSE;
            equal = (h->u[a] == h->u[b]) ? T_TRUE : T_FALSE;
        } else if (h->s != NULL) {
            less = (h->s[a] < h->s[b]) ? T_TRUE : T_FALSE;
            equal = (h->s[a] == h->s[b]) ? T_TRUE : T_FALSE;
        } else {
            t_i32 cmp = t_u64_cmp(h->wide[a], h->wide[b]);
            less = (cmp < 0) ? T_TRUE : T_FALSE;
            equal = (cmp == 0) ? T_TRUE : T_FALSE;
        }
        less = (less || (equal && (a < b))) ? T_TRUE : T_FALSE;
    }
    return less;
}

static void exchange(const sort_heap_t *h, t_u32 i, t_u32 j)
{
    t_assert((i != j) ? T_TRUE : T_FALSE);
    if (h->base != NULL) {
        t_u32 k;
        for (k = 0U; k < h->size; ++k) {
            t_u32 a = (i * h->size) + k;
            t_u32 b = (j * h->size) + k;
            t_u8 tmp = h->base[a];
            h->base[a] = h->base[b];
            h->base[b] = tmp;
        }
    } else {
        t_u32 tmp = h->perm[i];
        h->perm[i] = h->perm[j];
        h->perm[j] = tmp;
    }
}

static void sift(const sort_heap_t *h, t_u32 start, t_u32 n)
{
    t_u32 root = start;
    t_u32 depth;

    t_assert((start < n) ? T_TRUE : T_FALSE);
    for (depth = 0U; (depth < 32U) && (root < (n / 2U)); ++depth) {
        t_u32 child = (root * 2U) + 1U;
        if (((child + 1U) < n) && (earlier(h, child, child + 1U) == T_TRUE)) {
            ++child;
        }
        if (earlier(h, root, child) == T_FALSE) {
            break;
        }
        exchange(h, root, child);
        root = child;
    }
}

static void heap_sort(const sort_heap_t *h, t_u32 n)
{
    t_u32 i;

    t_assert((h != NULL) ? T_TRUE : T_FALSE);
    for (i = n / 2U; i > 0U; --i) {
        sift(h, i - 1U, n);
    }
    for (i = n; i > 1U; --i) {
        exchange(h, 0U, i - 1U);
        sift(h, 0U, i - 1U);
    }
}

t_bool t_sort_records(t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key,
              t_u8 *scratch, t_u32 scratch_len)
{
    t_bool ok = valid(base, count, size, key);

    if (ok && (count > 1U)) {
        t_assert((base != NULL) ? T_TRUE : T_FALSE);
        if (scratch == NULL) {
            sort_heap_t h = { NULL, 0U, { 0U, T_SORT_U8, 0U, T_SORT_ASC },
                              NULL, NULL, NULL, NULL };
            h.base = base;
            h.size = size;
            h.key = key;
            heap_sort(&h, count);
        } else if (scratch_len >= ((count / 2U) * size)) {
            merge_sort(base, count, size, key, scratch);
        } else {
            ok = T_FALSE;
        }
    }
    return ok;
}

static t_bool permutation(const t_u32 *u, const t_i32 *s, const t_u64 *wide,
                          t_u32 *perm, t_u32 count)
{
    t_bool ok = ((count == 0U) ||
        ((perm != NULL) && ((u != NULL) || (s != NULL) || (wide != NULL)))) ? T_TRUE : T_FALSE;

    if (ok && (count > 0U)) {
        t_u32 i;
        sort_heap_t h = { NULL, 0U, { 0U, T_SORT_U8, 0U, T_SORT_ASC },
                              NULL, NULL, NULL, NULL };
        t_assert((perm != NULL) ? T_TRUE : T_FALSE);
        h.perm = perm;
        h.u = u;
        h.s = s;
        h.wide = wide;
        for (i = 0U; i < count; ++i) {
            perm[i] = i;
        }
        heap_sort(&h, count);
    }
    return ok;
}

t_bool t_sort_perm_u32(const t_u32 *keys, t_u32 *perm, t_u32 count)
{
    return permutation(keys, NULL, NULL, perm, count);
}

t_bool t_sort_perm_i32(const t_i32 *keys, t_u32 *perm, t_u32 count)
{
    return permutation(NULL, keys, NULL, perm, count);
}

t_bool t_sort_perm_u64(const t_u64 *keys, t_u32 *perm, t_u32 count)
{
    return permutation(NULL, NULL, keys, perm, count);
}
