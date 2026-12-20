/*
 * Host driver for TestParseBoundaries and TestParseTrailing (CP 7.10):
 * core/t_str's number parsers against digit strings this driver formats
 * itself (long division of two 32-bit halves in 16-bit pieces, no 64-bit
 * type), in every base 2 to 16. Every parsed view is copied into a
 * malloc'd block of exactly its size, so ASan sees any read past it. The
 * driver prints "key value" lines the Go test checks:
 *   bounds   - in every base: the u32 maximum, the i32 maximum and minimum
 *              and the t_u64 maximum parse exactly (also after leading
 *              zeros), and each plus one (the digit string incremented in
 *              that base) is OVERFLOW; base-10 statuses and values by name;
 *   random   - 20000 random 64-bit values in random bases and letter case
 *              round-trip through t_str_parse_u64, and through
 *              t_str_parse_u32 and t_str_parse_i32 (with and without '-')
 *              whenever they fit;
 *   trailing - 5000 random numbers followed by 1 to 3 bytes, the first not
 *              a digit of the base, are TRAILING (OVERFLOW first when the
 *              digits already exceed the type); a non-digit first byte is
 *              BAD_DIGIT; plus named cases ("12x", "0x10", "1 ", "", "-").
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "t_str.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

void t_hot_assert(t_bool ok)
{
    t_assert(ok);
}

void t_emit_u32(const char *tag, t_u32 val)
{
    (void)tag;
    (void)val;
}

void t_emit_i32(const char *tag, t_i32 val)
{
    (void)tag;
    (void)val;
}

static unsigned long lcg_state = 1UL;

/* Next pseudo-random value in 0..n-1 from the high bits of an LCG. */
static unsigned long lcg(unsigned long n)
{
    lcg_state = (lcg_state * 1103515245UL + 12345UL) & 0xFFFFFFFFUL;
    return ((lcg_state >> 16) & 0x7FFFUL) % n;
}

/* A random 32-bit value from three LCG draws. */
static unsigned long rnd32(void)
{
    unsigned long v = lcg(0x8000UL);

    v = (v << 15) | lcg(0x8000UL);
    v = (v << 2) | lcg(4UL);
    return v & 0xFFFFFFFFUL;
}

/* Digit values, most significant first, of hi:lo in base; returns the count. */
static unsigned fmt_digits(unsigned long hi, unsigned long lo, unsigned base, unsigned char *dig)
{
    unsigned long limb[4];
    unsigned char rev[70];
    unsigned n = 0U;
    unsigned i;
    int nonzero = 1;

    limb[0] = (hi >> 16) & 0xFFFFUL;
    limb[1] = hi & 0xFFFFUL;
    limb[2] = (lo >> 16) & 0xFFFFUL;
    limb[3] = lo & 0xFFFFUL;
    while (nonzero) {
        unsigned long r = 0UL;

        nonzero = 0;
        for (i = 0U; i < 4U; ++i) {
            unsigned long cur = (r << 16) | limb[i];

            limb[i] = cur / base;
            r = cur % base;
            if (limb[i] != 0UL) {
                nonzero = 1;
            }
        }
        rev[n++] = (unsigned char)r;
    }
    for (i = 0U; i < n; ++i) {
        dig[i] = rev[n - 1U - i];
    }
    return n;
}

/* Add one to the digit string in base, growing it by one digit on a carry out. */
static unsigned inc_digits(unsigned char *dig, unsigned n, unsigned base)
{
    unsigned i = n;

    while (i > 0U) {
        --i;
        if ((unsigned)dig[i] + 1U < base) {
            dig[i] = (unsigned char)(dig[i] + 1U);
            return n;
        }
        dig[i] = 0U;
    }
    memmove(dig + 1, dig, n);
    dig[0] = 1U;
    return n + 1U;
}

/* Text of the digits after prefix (at most 2 bytes), letters upper when upper. */
static unsigned to_text(const unsigned char *dig, unsigned n, const char *prefix, int upper, unsigned char *out)
{
    static const char lo_set[] = "0123456789abcdef";
    static const char up_set[] = "0123456789ABCDEF";
    unsigned p = 0U;
    unsigned i;

    for (i = 0U; prefix[i] != '\0'; ++i) {
        out[p++] = (unsigned char)prefix[i];
    }
    for (i = 0U; i < n; ++i) {
        out[p++] = (unsigned char)(upper ? up_set[dig[i]] : lo_set[dig[i]]);
    }
    return p;
}

/* 1 when byte c is a digit of base. */
static int is_digit(unsigned c, unsigned base)
{
    unsigned v = 99U;

    if (c >= 0x30U && c <= 0x39U) {
        v = c - 0x30U;
    } else if (c >= 0x61U && c <= 0x66U) {
        v = c - 0x61U + 10U;
    } else if (c >= 0x41U && c <= 0x46U) {
        v = c - 0x41U + 10U;
    }
    return v < base;
}

/* The three parse results of one text. */
typedef struct {
    t_str_status_t su;
    t_u32 u;
    t_str_status_t si;
    t_i32 i;
    t_str_status_t s6;
    unsigned long hi;
    unsigned long lo;
} res_t;

/* Parse text[0..n-1] (copied to an exact-size heap block) with all three parsers. */
static res_t parse_all(const unsigned char *text, unsigned n, unsigned base)
{
    res_t r;
    unsigned char *blk = (unsigned char *)malloc(n == 0U ? 1U : n);
    t_bytes_t v;
    t_u64 w = t_u64_from_u32(0U);

    if (blk == NULL) {
        abort();
    }
    memcpy(blk, text, n);
    v.ptr = (n == 0U) ? NULL : blk;
    v.len = (t_u32)n;
    r.u = 0U;
    r.i = 0;
    r.su = t_str_parse_u32(v, (t_u32)base, &r.u);
    r.si = t_str_parse_i32(v, (t_u32)base, &r.i);
    r.s6 = t_str_parse_u64(v, (t_u32)base, &w);
    r.hi = (unsigned long)t_u64_hi(w);
    r.lo = (unsigned long)t_u64_lo(w);
    free(blk);
    return r;
}

static unsigned long cases;
static unsigned long bad;

/* Count one case, and a failure when ok is 0 (printing what failed). */
static void expect(int ok, const char *what, unsigned base)
{
    ++cases;
    if (!ok) {
        ++bad;
        if (bad <= 10UL) {
            fprintf(stderr, "FAIL %s base %u\n", what, base);
        }
    }
}

static int mode_bounds(void)
{
    unsigned char dig[72];
    unsigned char text[80];
    unsigned base;
    unsigned n;
    unsigned t;
    res_t r;

    for (base = 2U; base <= 16U; ++base) {
        /* u32 max, and with two leading zeros. */
        n = fmt_digits(0UL, 0xFFFFFFFFUL, base, dig);
        t = to_text(dig, n, "", (int)(base & 1U), text);
        r = parse_all(text, t, base);
        expect(r.su == T_STR_OK && r.u == 0xFFFFFFFFUL, "u32 max", base);
        expect(r.si == T_STR_OVERFLOW, "u32 max as i32", base);
        expect(r.s6 == T_STR_OK && r.hi == 0UL && r.lo == 0xFFFFFFFFUL, "u32 max as u64", base);
        t = to_text(dig, n, "00", 0, text);
        r = parse_all(text, t, base);
        expect(r.su == T_STR_OK && r.u == 0xFFFFFFFFUL, "00 u32 max", base);
        n = inc_digits(dig, n, base);
        t = to_text(dig, n, "", 0, text);
        r = parse_all(text, t, base);
        expect(r.su == T_STR_OVERFLOW, "u32 max+1", base);
        expect(r.s6 == T_STR_OK && r.hi == 1UL && r.lo == 0UL, "u32 max+1 as u64", base);
        if (base == 10U) {
            printf("u32_max1_st %d\n", (int)r.su);
        }
        /* i32 max and max+1. */
        n = fmt_digits(0UL, 0x7FFFFFFFUL, base, dig);
        t = to_text(dig, n, "", 1, text);
        r = parse_all(text, t, base);
        expect(r.si == T_STR_OK && r.i == 2147483647L, "i32 max", base);
        n = inc_digits(dig, n, base);
        t = to_text(dig, n, "", 1, text);
        r = parse_all(text, t, base);
        expect(r.si == T_STR_OVERFLOW, "i32 max+1", base);
        if (base == 10U) {
            printf("i32_max1_st %d\n", (int)r.si);
        }
        /* -2^31 parses; one more in magnitude is OVERFLOW. */
        t = to_text(dig, n, "-", 0, text);
        r = parse_all(text, t, base);
        expect(r.si == T_STR_OK && r.i == -2147483647L - 1L, "i32 min", base);
        expect(r.su == T_STR_BAD_DIGIT && r.s6 == T_STR_BAD_DIGIT, "'-' unsigned", base);
        if (base == 10U) {
            printf("i32_min_st %d\n", (int)r.si);
            printf("i32_min_val %ld\n", (long)r.i);
        }
        n = inc_digits(dig, n, base);
        t = to_text(dig, n, "-", 0, text);
        r = parse_all(text, t, base);
        expect(r.si == T_STR_OVERFLOW, "i32 min-1", base);
        if (base == 10U) {
            printf("i32_min1_st %d\n", (int)r.si);
        }
        /* t_u64 max and max+1. */
        n = fmt_digits(0xFFFFFFFFUL, 0xFFFFFFFFUL, base, dig);
        t = to_text(dig, n, "0", (int)(base & 2U), text);
        r = parse_all(text, t, base);
        expect(r.s6 == T_STR_OK && r.hi == 0xFFFFFFFFUL && r.lo == 0xFFFFFFFFUL, "u64 max", base);
        expect(r.su == T_STR_OVERFLOW && r.si == T_STR_OVERFLOW, "u64 max as 32", base);
        if (base == 10U) {
            printf("u64_max_st %d\n", (int)r.s6);
            printf("u64_max_hi %lu\n", r.hi);
            printf("u64_max_lo %lu\n", r.lo);
        }
        n = inc_digits(dig, n, base);
        t = to_text(dig, n, "", 0, text);
        r = parse_all(text, t, base);
        expect(r.s6 == T_STR_OVERFLOW, "u64 max+1", base);
        if (base == 10U) {
            printf("u64_max1_st %d\n", (int)r.s6);
        }
    }
    /* Base 10 by name. */
    r = parse_all((const unsigned char *)"4294967295", 10U, 10U);
    printf("u32_max_st %d\nu32_max_val %lu\n", (int)r.su, (unsigned long)r.u);
    r = parse_all((const unsigned char *)"2147483647", 10U, 10U);
    printf("i32_max_st %d\ni32_max_val %ld\n", (int)r.si, (long)r.i);
    printf("bounds_cases %lu\nbounds_bad %lu\n", cases, bad);
    return 0;
}

static int mode_random(void)
{
    unsigned char dig[72];
    unsigned char text[80];
    unsigned k;

    for (k = 0U; k < 20000U; ++k) {
        unsigned base = 2U + (unsigned)lcg(15UL);
        unsigned long hi = (lcg(4UL) == 0UL) ? 0UL : rnd32();
        unsigned long lo = rnd32();
        unsigned n;
        unsigned t;
        res_t r;

        if (lcg(4UL) == 0UL) {
            hi = 0UL;
            lo = lo >> lcg(32UL);
        }
        n = fmt_digits(hi, lo, base, dig);
        t = to_text(dig, n, "", (int)lcg(2UL), text);
        r = parse_all(text, t, base);
        expect(r.s6 == T_STR_OK && r.hi == hi && r.lo == lo, "u64 round trip", base);
        if (hi == 0UL) {
            expect(r.su == T_STR_OK && r.u == lo, "u32 round trip", base);
            if (lo <= 0x7FFFFFFFUL) {
                expect(r.si == T_STR_OK && (unsigned long)r.i == lo, "i32 round trip", base);
                t = to_text(dig, n, "-", 0, text);
                r = parse_all(text, t, base);
                expect(r.si == T_STR_OK && r.i == -(long)lo, "-i32 round trip", base);
            } else {
                expect(r.si == T_STR_OVERFLOW, "i32 over", base);
            }
        } else {
            expect(r.su == T_STR_OVERFLOW, "u32 over", base);
        }
    }
    printf("random_cases %lu\nrandom_bad %lu\n", cases, bad);
    return 0;
}

/* A random byte that is not a digit of base (any of the 256 values). */
static unsigned char non_digit(unsigned base)
{
    unsigned c;

    do {
        c = (unsigned)lcg(256UL);
    } while (is_digit(c, base));
    return (unsigned char)c;
}

static void named(const char *key, const char *s, unsigned base)
{
    res_t r = parse_all((const unsigned char *)s, (unsigned)strlen(s), base);

    printf("%s %d/%d/%d\n", key, (int)r.su, (int)r.si, (int)r.s6);
}

static int mode_trailing(void)
{
    unsigned char dig[72];
    unsigned char text[80];
    unsigned k;

    for (k = 0U; k < 5000U; ++k) {
        unsigned base = 2U + (unsigned)lcg(15UL);
        unsigned long lo = rnd32() >> lcg(32UL);
        unsigned n = fmt_digits(0UL, lo, base, dig);
        unsigned t = to_text(dig, n, "", (int)lcg(2UL), text);
        unsigned extra = 1U + (unsigned)lcg(3UL);
        unsigned j;
        res_t r;

        text[t] = non_digit(base);
        for (j = 1U; j < extra; ++j) {
            text[t + j] = (unsigned char)lcg(256UL);
        }
        r = parse_all(text, t + extra, base);
        expect(r.su == T_STR_TRAILING && r.s6 == T_STR_TRAILING, "trailing", base);
        expect(r.si == ((lo <= 0x7FFFFFFFUL) ? T_STR_TRAILING : T_STR_OVERFLOW), "i32 trailing", base);
        /* The same digits behind a non-digit that is not '-'. */
        do {
            text[0] = non_digit(base);
        } while (text[0] == 0x2DU);
        t = to_text(dig, n, "", 0, text + 1) + 1U;
        r = parse_all(text, t, base);
        expect(r.su == T_STR_BAD_DIGIT && r.si == T_STR_BAD_DIGIT && r.s6 == T_STR_BAD_DIGIT, "bad first", base);
    }
    printf("trailing_cases %lu\ntrailing_bad %lu\n", cases, bad);
    named("t_12x", "12x", 10U);
    named("t_0x10", "0x10", 16U);
    named("t_sp", "1 ", 10U);
    named("t_102", "102", 2U);
    named("t_neg12a", "-12a", 10U);
    named("t_empty", "", 10U);
    named("t_dash", "-", 10U);
    named("t_lead_sp", " 1", 10U);
    return 0;
}

int main(int argc, char **argv)
{
    if (argc != 2) {
        return 2;
    }
    if (strcmp(argv[1], "bounds") == 0) {
        return mode_bounds();
    }
    if (strcmp(argv[1], "random") == 0) {
        return mode_random();
    }
    if (strcmp(argv[1], "trailing") == 0) {
        return mode_trailing();
    }
    return 2;
}
