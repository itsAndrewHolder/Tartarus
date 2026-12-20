/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"

/*
 * Reference-model comparison harness for the t_sb reference instance and
 * the t_fmt formatting it appends (CP 7.11). Each step makes a fixed builder (cap 1..FZ_FIXED_CAP
 * over a guarded buffer) and a paged builder (1 or 2 pages), runs the same
 * random operation stream on both and checks each against its own model
 * after every call: status, len, cap, the whole content (copy_out), the NUL
 * after fixed content, the guard chars past cap, view, copy_out ranges and
 * no page left pinned. The model formats with plain / and % (ref_*), never
 * with t_fmt, so a formatting bug cannot hide in it. Values are drawn from
 * range-limit seeds (powers of ten and sixteen and their neighbours, sign
 * and word ends) as well as uniformly. Mismatch counts saturate.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_sb_fuzz_model(t_u32 seed, t_u32 steps);

/* Largest fixed capacity, guard chars, source chars, ops per step. */
enum { FZ_FIXED_CAP = 72, FZ_GUARD = 4, FZ_SRC = 20, FZ_OPS = 24 };

/* Model of one builder: content, length, capacity, recorded status. */
typedef struct {
    char text[FZ_FIXED_CAP];
    t_u32 len;
    t_u32 cap;
    t_sb_status_t st;
} fz_model_t;

/* Add n to the mismatch count, saturating at 0xFFFFFFFF (no wrap). */
static t_u32 fz_bad_add(t_u32 bad, t_u32 n)
{
    return (n > (0xFFFFFFFFU - bad)) ? 0xFFFFFFFFU : (bad + n);
}

/* 1 when ok is false, else 0. */
static t_u32 fz_miss(t_bool ok)
{
    return (ok == T_TRUE) ? 0U : 1U;
}

/* The next LCG value from x. */
static t_u32 fz_next(t_u32 x)
{
    return t_wrap_add_u32(t_wrap_mul_u32(x, 1664525U), 1013904223U);
}

/* The high byte of the next LCG value; x advances. */
static t_u32 fz_byte(t_u32 *x)
{
    *x = fz_next(*x);
    return (*x >> 24) & 0xFFU;
}

/* A t_u32 from the high halves of the next two LCG values; x advances. */
static t_u32 fz_word(t_u32 *x)
{
    t_u32 hi;

    *x = fz_next(*x);
    hi = *x & 0xFFFF0000U;
    *x = fz_next(*x);
    return hi | (*x >> 16);
}

/*
 * A value with range-limit seeds: a power of ten or one below it (every
 * decimal digit-count boundary), a power of sixteen or one below it, the
 * signed and unsigned word ends and their neighbours, a small value, or a
 * uniform word. x advances.
 */
static t_u32 fz_value(t_u32 *x)
{
    static const t_u32 tens[10] = {
        1U, 10U, 100U, 1000U, 10000U, 100000U, 1000000U, 10000000U, 100000000U, 1000000000U
    };
    static const t_u32 ends[6] = { 0U, 1U, 0x7FFFFFFFU, 0x80000000U, 0x80000001U, 0xFFFFFFFFU };
    t_u32 r = fz_byte(x);
    t_u32 k = fz_byte(x);
    t_u32 p = 1U << ((k % 8U) * 4U);
    t_u32 v;

    if (r < 48U) {
        v = tens[k % 10U] - ((k >> 4) & 1U);
    } else if (r < 80U) {
        v = p - ((k >> 4) & 1U);
    } else if (r < 112U) {
        v = ends[k % 6U];
    } else if (r < 160U) {
        v = k;
    } else {
        v = fz_word(x);
    }
    return v;
}

/* The t_i32 whose two's-complement bits are v (no overflow on the way). */
static t_i32 fz_i32(t_u32 v)
{
    return ((v >> 31) == 0U) ? (t_i32)v : (-(t_i32)(0xFFFFFFFFU - v) - 1);
}

/* Write v's decimal digits at out; returns the count. */
static t_u32 ref_u32_dec(t_u32 v, char *out)
{
    static const char digits[] = "0123456789";
    char rev[10];
    t_u32 n = 0U;
    t_u32 k;

    do {
        rev[n] = digits[v % 10U];
        v = v / 10U;
        n = n + 1U;
    } while (v != 0U);
    for (k = 0U; k < n; ++k) {
        out[k] = rev[n - 1U - k];
    }
    return n;
}

/* Write v's decimal text at out; returns the count. */
static t_u32 ref_i32_dec(t_i32 v, char *out)
{
    t_u32 n;

    if (v < 0) {
        out[0] = '-';
        /* (t_u32)v is v + 2^32, so the magnitude is 2^32 - (t_u32)v. */
        n = 1U + ref_u32_dec((0xFFFFFFFFU - (t_u32)v) + 1U, &out[1]);
    } else {
        n = ref_u32_dec((t_u32)v, out);
    }
    return n;
}

/* Write the 64-bit value hi:lo in decimal at out; returns the count. */
static t_u32 ref_u64_dec(t_u32 hi, t_u32 lo, char *out)
{
    static const char digits[] = "0123456789";
    t_u32 limb[4];
    char rev[20];
    t_u32 n = 0U;
    t_u32 k;
    t_u32 rem;
    t_u32 nz;

    limb[0] = hi >> 16;
    limb[1] = hi & 0xFFFFU;
    limb[2] = lo >> 16;
    limb[3] = lo & 0xFFFFU;
    do {
        rem = 0U;
        nz = 0U;
        for (k = 0U; k < 4U; ++k) {
            t_u32 cur = (rem << 16) | limb[k];

            limb[k] = cur / 10U;
            rem = cur % 10U;
            nz = nz | limb[k];
        }
        rev[n] = digits[rem];
        n = n + 1U;
    } while (nz != 0U);
    for (k = 0U; k < n; ++k) {
        out[k] = rev[n - 1U - k];
    }
    return n;
}

/* Write hi:lo (hi 0 for a t_u32) in lower-case hex, at least width digits. */
static t_u32 ref_hex(t_u32 hi, t_u32 lo, t_u32 width, char *out)
{
    static const char digits[17] = "0123456789abcdef";
    char all[16];
    t_u32 sig = 1U;
    t_u32 n;
    t_u32 k;

    for (k = 0U; k < 16U; ++k) {
        t_u32 w = (k < 8U) ? hi : lo;
        t_u32 d = (w >> ((7U - (k % 8U)) * 4U)) & 15U;

        all[k] = digits[d];
        if ((d != 0U) && (sig == 1U) && (k < 15U)) {
            sig = 16U - k;
        }
    }
    n = (width > sig) ? width : sig;
    for (k = 0U; k < n; ++k) {
        out[k] = (k < (n - sig)) ? '0' : all[(16U - n) + k];
    }
    return n;
}

/* Apply an append of text[0 .. n-1] to m (arg_ok false: an ERR_ARG call). */
static t_sb_status_t model_append(fz_model_t *m, t_bool arg_ok, const char *text, t_u32 n)
{
    t_u32 k;

    if (m->st == T_SB_OK) {
        if (arg_ok == T_FALSE) {
            m->st = T_SB_ERR_ARG;
        } else if (n > (m->cap - m->len)) {
            m->st = T_SB_OVERFLOW;
        } else {
            for (k = 0U; k < n; ++k) {
                m->text[m->len + k] = text[k];
            }
            m->len = m->len + n;
        }
    }
    return m->st;
}

/* Compare sb with m: status, len, cap and the whole content via copy_out. */
static t_u32 fz_check_state(t_sb_t *sb, const fz_model_t *m)
{
    char got[FZ_FIXED_CAP];
    t_u32 bad = 0U;
    t_u32 k;

    bad = fz_bad_add(bad, fz_miss((t_sb_status(sb) == m->st) ? T_TRUE : T_FALSE));
    bad = fz_bad_add(bad, fz_miss((t_sb_len(sb) == m->len) ? T_TRUE : T_FALSE));
    bad = fz_bad_add(bad, fz_miss((t_sb_cap(sb) == m->cap) ? T_TRUE : T_FALSE));
    bad = fz_bad_add(bad, fz_miss((t_sb_copy_out(sb, 0U, got, m->len) == T_SB_OK) ? T_TRUE
                                                                                   : T_FALSE));
    for (k = 0U; k < m->len; ++k) {
        bad = fz_bad_add(bad, fz_miss((got[k] == m->text[k]) ? T_TRUE : T_FALSE));
    }
    return bad;
}

/* A copy_out of a random range, often past the content or near the word end. */
static t_u32 fz_check_range(t_sb_t *sb, const fz_model_t *m, t_u32 *x)
{
    char got[FZ_FIXED_CAP];
    t_u32 off = ((fz_byte(x) & 1U) == 0U) ? (fz_byte(x) % (m->len + 3U)) : fz_value(x);
    t_u32 n = ((fz_byte(x) & 1U) == 0U) ? (fz_byte(x) % (m->len + 3U)) : fz_value(x);
    t_sb_status_t st = t_sb_copy_out(sb, off, got, n);
    t_u32 bad = 0U;
    t_u32 k;

    if ((off <= m->len) && (n <= (m->len - off))) {
        bad = fz_bad_add(bad, fz_miss((st == T_SB_OK) ? T_TRUE : T_FALSE));
        for (k = 0U; k < n; ++k) {
            bad = fz_bad_add(bad, fz_miss((got[k] == m->text[off + k]) ? T_TRUE : T_FALSE));
        }
    } else {
        bad = fz_bad_add(bad, fz_miss((st == T_SB_RANGE) ? T_TRUE : T_FALSE));
    }
    return bad;
}

/*
 * One random operation on sb and its model m. Both builders draw from the
 * same LCG state (each passes its own copy of x), so they see the same op
 * stream. Returns the mismatches.
 */
static t_u32 fz_op(t_sb_t *sb, fz_model_t *m, t_u32 *x)
{
    char src[FZ_SRC + 1];
    char text[40];
    t_u32 op = fz_byte(x) % 11U;
    t_u32 n = fz_byte(x) % ((t_u32)FZ_SRC + 1U);
    t_u32 w = fz_byte(x);
    t_u32 v = fz_value(x);
    t_u32 v2 = fz_value(x);
    t_u64 q = t_u64_add(t_u64_shl(t_u64_from_u32(v2), 32U), t_u64_from_u32(v));
    t_bool wok;
    t_u32 k;
    t_sb_status_t want = T_SB_OK;
    t_sb_status_t got = T_SB_OK;
    t_u32 bad;
    static const char letters[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZ";

    /* Hex widths: mostly 0..20, sometimes 32 or 33 (the refused edge). */
    w = (w < 224U) ? (w % 21U) : ((w < 240U) ? 32U : 33U);
    wok = (w <= 32U) ? T_TRUE : T_FALSE;
    for (k = 0U; k < n; ++k) {
        src[k] = letters[fz_byte(x) % 26U];
    }
    src[n] = '\0';
    switch (op) {
    case 0U:
        want = model_append(m, T_TRUE, src, n);
        got = t_sb_append_bytes(sb, src, n);
        break;
    case 1U:
        want = model_append(m, (n == 0U) ? T_TRUE : T_FALSE, src, 0U);
        got = t_sb_append_bytes(sb, NULL, n);
        break;
    case 2U:
        want = model_append(m, T_TRUE, src, n);
        got = t_sb_append_str(sb, src);
        break;
    case 3U:
        want = model_append(m, T_TRUE, src, (n > 0U) ? 1U : 0U);
        got = (n > 0U) ? t_sb_append_char(sb, src[0]) : t_sb_append_bytes(sb, src, 0U);
        break;
    case 4U:
        want = model_append(m, T_TRUE, text, ref_u32_dec(v, text));
        got = t_sb_append_u32_dec(sb, v);
        break;
    case 5U:
        want = model_append(m, T_TRUE, text, ref_i32_dec(fz_i32(v), text));
        got = t_sb_append_i32_dec(sb, fz_i32(v));
        break;
    case 6U:
        want = model_append(m, wok, text, (wok == T_TRUE) ? ref_hex(0U, v, w, text) : 0U);
        got = t_sb_append_u32_hex(sb, v, w);
        break;
    case 7U:
        want = model_append(m, T_TRUE, text, ref_u64_dec(v2, v, text));
        got = t_sb_append_u64_dec(sb, q);
        break;
    case 8U:
        want = model_append(m, wok, text, (wok == T_TRUE) ? ref_hex(v2, v, w, text) : 0U);
        got = t_sb_append_u64_hex(sb, q, w);
        break;
    case 9U:
        if ((fz_byte(x) % 4U) == 0U) {
            m->len = 0U;
            m->st = T_SB_OK;
            got = t_sb_clear(sb);
        }
        break;
    default:
        break;
    }
    bad = fz_miss((want == got) ? T_TRUE : T_FALSE);
    bad = fz_bad_add(bad, fz_check_state(sb, m));
    return fz_bad_add(bad, (op == 10U) ? fz_check_range(sb, m, x) : 0U);
}

/* Fixed-mode extras: the NUL after the content, the guard chars, view. */
static t_u32 fz_check_fixed(t_sb_t *sb, const fz_model_t *m, const char *store)
{
    const char *ptr = NULL;
    t_u32 len = 0U;
    t_sb_status_t st = t_sb_view(sb, &ptr, &len);
    t_u32 bad = 0U;
    t_u32 k;

    if (m->len < m->cap) {
        bad = fz_bad_add(bad, fz_miss((store[m->len] == '\0') ? T_TRUE : T_FALSE));
    }
    for (k = 0U; k < (t_u32)FZ_GUARD; ++k) {
        bad = fz_bad_add(bad, fz_miss((store[m->cap + k] == 'G') ? T_TRUE : T_FALSE));
    }
    if (m->st == T_SB_OK) {
        bad = fz_bad_add(bad, fz_miss(((st == T_SB_OK) && (ptr == store) && (len == m->len))
                                          ? T_TRUE : T_FALSE));
    } else {
        bad = fz_bad_add(bad, fz_miss((st == m->st) ? T_TRUE : T_FALSE));
    }
    return bad;
}

/* One step: fresh builders and an op stream of 1..FZ_OPS ops from x. */
static t_u32 fz_step(t_u32 x)
{
    static char store[FZ_FIXED_CAP + FZ_GUARD];
    static fz_model_t mf;
    static fz_model_t mp;
    t_page_space_t space;
    t_page_entry_t table[T_SB_PAGES];
    t_sb_t fx;
    t_sb_t pg;
    t_u32 pages = 1U + (fz_byte(&x) % (t_u32)T_SB_PAGES);
    t_u32 ops = 1U + (fz_byte(&x) % (t_u32)FZ_OPS);
    t_u32 bad = 0U;
    t_u32 k;
    t_u32 xf;
    t_u32 xp;

    mf.cap = 1U + (fz_byte(&x) % (t_u32)FZ_FIXED_CAP);
    mf.len = 0U;
    mf.st = T_SB_OK;
    mp.cap = pages * (t_u32)T_SB_PER_PAGE;
    mp.len = 0U;
    mp.st = T_SB_OK;
    for (k = 0U; k < ((t_u32)FZ_FIXED_CAP + (t_u32)FZ_GUARD); ++k) {
        store[k] = 'G';
    }
    bad = fz_bad_add(bad, fz_miss((t_sb_init_fixed(&fx, store, mf.cap) == T_SB_OK) ? T_TRUE
                                                                                    : T_FALSE));
    bad = fz_bad_add(bad, fz_miss((t_page_space_init(&space, pages, table, pages,
                                                     &T_PAGE_OPS_NONE) == T_PAGE_OK)
                                      ? T_TRUE : T_FALSE));
    bad = fz_bad_add(bad, fz_miss((t_sb_init_paged(&pg, &space) == T_SB_OK) ? T_TRUE : T_FALSE));
    for (k = 0U; k < ops; ++k) {
        xf = x;
        xp = x;
        bad = fz_bad_add(bad, fz_op(&fx, &mf, &xf));
        bad = fz_bad_add(bad, fz_check_fixed(&fx, &mf, store));
        bad = fz_bad_add(bad, fz_op(&pg, &mp, &xp));
        bad = fz_bad_add(bad, fz_miss((xf == xp) ? T_TRUE : T_FALSE));
        x = xf;
    }
    for (k = 0U; k < pages; ++k) {
        bad = fz_bad_add(bad, fz_miss((table[k].pins == 0U) ? T_TRUE : T_FALSE));
    }
    return bad;
}

t_u32 t_sb_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 x = seed;
    t_u32 bad = 0U;
    t_u32 step;

    for (step = 0U; step < steps; ++step) {
        x = fz_next(x);
        bad = fz_bad_add(bad, fz_step(x));
    }
    return bad;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_u32 x = 0U;
    size_t k;

    for (k = 0U; k < size; ++k) {
        x = fz_next(x ^ (t_u32)data[k]);
    }
    t_assert((fz_step(x) == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
