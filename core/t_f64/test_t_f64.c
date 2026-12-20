/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"

/*
 * t_f64 vectors (CP 6.10a). Each row is a, b and the correctly rounded
 * product as binary64 words (hi, lo), taken from SSE2 binary64 hardware.
 * Rows cover specials (signed zeros, infinities, NaN, inf * 0), the CP 6.10
 * x87 hazard (1+2^-30)*2^-1022 * (1-2^-30+2^-53)*2^-53 = 2^-1074 and its
 * negative, subnormal operands and results, DBL_MIN boundaries, overflow,
 * ties to even and ordinary products. Every lane checks each row against
 * both t_f64_mul and t_f64_mul_ref (a mismatch fails t_assert) and emits
 * both products, so L4-diff-exec compares them across lanes too.
 *
 * Division rows (CP 6.10b), generated the same way: quotients 1/3 and 1/10,
 * division by signed zeros (signed infinities), 0/0 and inf/inf (NaN),
 * infinite and zero operands, an x87 hazard found by search (the raw x87
 * quotient differs in the last bit) and its negative, subnormal ties,
 * results just below DBL_MIN, overflow and underflow to zero, and ordinary
 * quotients; checked against t_f64_div_checked (bits and result class) and
 * t_f64_div_ref and emitted. Rows inside t_f64_div's precondition (a
 * finite, b finite and nonzero; CP 8.11b) are also checked against
 * t_f64_div; the special rows go only through the checked API.
 */
enum { T_F64_VEC_ROWS = 22 };

static const t_u32 f64_mul_vec[T_F64_VEC_ROWS][6] = {
    { 0x3ff00000UL, 0x00000000UL, 0x3ff00000UL, 0x00000000UL, 0x3ff00000UL, 0x00000000UL },
    { 0x3fb99999UL, 0x9999999aUL, 0x40240000UL, 0x00000000UL, 0x3ff00000UL, 0x00000000UL },
    { 0x80000000UL, 0x00000000UL, 0x3ff00000UL, 0x00000000UL, 0x80000000UL, 0x00000000UL },
    { 0x00000000UL, 0x00000000UL, 0xfff00000UL, 0x00000000UL, 0xfff80000UL, 0x00000000UL },
    { 0x7ff00000UL, 0x00000000UL, 0xbff00000UL, 0x00000000UL, 0xfff00000UL, 0x00000000UL },
    { 0x7ff80000UL, 0x00000000UL, 0x3ff00000UL, 0x00000000UL, 0x7ff80000UL, 0x00000000UL },
    { 0x00100000UL, 0x00400000UL, 0x3c9fffffUL, 0xff800001UL, 0x00000000UL, 0x00000001UL },
    { 0x80100000UL, 0x00400000UL, 0x3c9fffffUL, 0xff800001UL, 0x80000000UL, 0x00000001UL },
    { 0x00000000UL, 0x00000001UL, 0x3fe00000UL, 0x00000000UL, 0x00000000UL, 0x00000000UL },
    { 0x00000000UL, 0x00000003UL, 0x3fe00000UL, 0x00000000UL, 0x00000000UL, 0x00000002UL },
    { 0x00100000UL, 0x00000000UL, 0x3fefffffUL, 0xffffffffUL, 0x00100000UL, 0x00000000UL },
    { 0x000fffffUL, 0xffffffffUL, 0x40000000UL, 0x00000000UL, 0x001fffffUL, 0xfffffffeUL },
    { 0x7fefffffUL, 0xffffffffUL, 0x40000000UL, 0x00000000UL, 0x7ff00000UL, 0x00000000UL },
    { 0x7fefffffUL, 0xffffffffUL, 0x3ff00000UL, 0x00000001UL, 0x7ff00000UL, 0x00000000UL },
    { 0x3ff00000UL, 0x00000001UL, 0x3ff00000UL, 0x00000001UL, 0x3ff00000UL, 0x00000002UL },
    { 0x3ff80000UL, 0x00000000UL, 0x3ff80000UL, 0x00000001UL, 0x40020000UL, 0x00000001UL },
    { 0x00080000UL, 0x00000000UL, 0x00080000UL, 0x00000000UL, 0x00000000UL, 0x00000000UL },
    { 0xc0100000UL, 0x00000000UL, 0x00000000UL, 0x00000001UL, 0x80000000UL, 0x00000004UL },
    { 0x3ca00000UL, 0x00000000UL, 0x00100000UL, 0x00000000UL, 0x00000000UL, 0x00000000UL },
    { 0x3fefffffUL, 0xffffffffUL, 0x00100000UL, 0x00000000UL, 0x00100000UL, 0x00000000UL },
    { 0x40c38800UL, 0x00000000UL, 0x3f1a36e2UL, 0xeb1c432dUL, 0x3ff00000UL, 0x00000000UL },
    { 0x3ff00000UL, 0x40000000UL, 0x3fefffffUL, 0xf8000000UL, 0x3ff00000UL, 0x3bfffff0UL },
};

enum { T_F64_DIV_ROWS = 24 };

static const t_u32 f64_div_vec[T_F64_DIV_ROWS][6] = {
    { 0x3ff00000UL, 0x00000000UL, 0x40080000UL, 0x00000000UL, 0x3fd55555UL, 0x55555555UL },
    { 0x3ff00000UL, 0x00000000UL, 0x40240000UL, 0x00000000UL, 0x3fb99999UL, 0x9999999aUL },
    { 0x3ff00000UL, 0x00000000UL, 0x00000000UL, 0x00000000UL, 0x7ff00000UL, 0x00000000UL },
    { 0xbff00000UL, 0x00000000UL, 0x00000000UL, 0x00000000UL, 0xfff00000UL, 0x00000000UL },
    { 0x3ff00000UL, 0x00000000UL, 0x80000000UL, 0x00000000UL, 0xfff00000UL, 0x00000000UL },
    { 0x00000000UL, 0x00000000UL, 0x00000000UL, 0x00000000UL, 0xfff80000UL, 0x00000000UL },
    { 0x7ff00000UL, 0x00000000UL, 0xfff00000UL, 0x00000000UL, 0xfff80000UL, 0x00000000UL },
    { 0x7ff00000UL, 0x00000000UL, 0x40000000UL, 0x00000000UL, 0x7ff00000UL, 0x00000000UL },
    { 0x40000000UL, 0x00000000UL, 0xfff00000UL, 0x00000000UL, 0x80000000UL, 0x00000000UL },
    { 0x80000000UL, 0x00000000UL, 0x40000000UL, 0x00000000UL, 0x80000000UL, 0x00000000UL },
    { 0x7ff80000UL, 0x00000000UL, 0x3ff00000UL, 0x00000000UL, 0x7ff80000UL, 0x00000000UL },
    { 0x0027d70aUL, 0xbe6c2ebcUL, 0x4012d942UL, 0xd8ac9c12UL, 0x000a1e55UL, 0x149675c1UL },
    { 0x8027d70aUL, 0xbe6c2ebcUL, 0x4012d942UL, 0xd8ac9c12UL, 0x800a1e55UL, 0x149675c1UL },
    { 0x00000000UL, 0x00000003UL, 0x40000000UL, 0x00000000UL, 0x00000000UL, 0x00000002UL },
    { 0x00000000UL, 0x00000001UL, 0x40000000UL, 0x00000000UL, 0x00000000UL, 0x00000000UL },
    { 0x00100000UL, 0x00000000UL, 0x3ff00000UL, 0x00000001UL, 0x000fffffUL, 0xffffffffUL },
    { 0x000fffffUL, 0xffffffffUL, 0x3fefffffUL, 0xffffffffUL, 0x000fffffUL, 0xffffffffUL },
    { 0x7fefffffUL, 0xffffffffUL, 0x3fe00000UL, 0x00000000UL, 0x7ff00000UL, 0x00000000UL },
    { 0x7fefffffUL, 0xffffffffUL, 0x3fefffffUL, 0xffffffffUL, 0x7ff00000UL, 0x00000000UL },
    { 0x00000000UL, 0x00000001UL, 0x7fefffffUL, 0xffffffffUL, 0x00000000UL, 0x00000000UL },
    { 0x43400000UL, 0x00000000UL, 0x00000000UL, 0x00000001UL, 0x7ff00000UL, 0x00000000UL },
    { 0x3ff00000UL, 0x00000001UL, 0x3ff00000UL, 0x00000002UL, 0x3fefffffUL, 0xfffffffeUL },
    { 0x400921fbUL, 0x54442d18UL, 0x4005bf0aUL, 0x8b145769UL, 0x3ff27ddbUL, 0xf6271dbeUL },
    { 0x000fffffUL, 0xffffffffUL, 0x00000000UL, 0x00000003UL, 0x43155555UL, 0x55555554UL },
};

/* T_TRUE when hi:lo is a NaN (exponent all ones, nonzero fraction). */
static t_bool vec_is_nan(t_u32 hi, t_u32 lo)
{
    return ((((hi >> 20) & (t_u32)0x7FFU) == (t_u32)0x7FFU) &&
            (((hi & (t_u32)0x000FFFFFUL) | lo) != (t_u32)0U)) ? T_TRUE : T_FALSE;
}

/* T_TRUE when hi:lo is finite (exponent field not all ones). */
static t_bool vec_is_finite(t_u32 hi)
{
    return (((hi >> 20) & (t_u32)0x7FFU) != (t_u32)0x7FFU) ? T_TRUE : T_FALSE;
}

/* The t_f64_div_checked class the expected quotient hi:lo must report. */
static t_f64_status_t vec_status(t_u32 hi, t_u32 lo)
{
    t_f64_status_t st = T_F64_OK;
    if (vec_is_nan(hi, lo) == T_TRUE) {
        st = T_F64_NAN;
    } else if (vec_is_finite(hi) == T_FALSE) {
        st = T_F64_INF;
    } else {
        st = T_F64_OK;
    }
    return st;
}

/* T_TRUE when a row's operands meet t_f64_div's precondition: a finite,
 * b finite and nonzero. */
static t_bool vec_div_domain(const t_u32 *row)
{
    t_bool b_nonzero = (((row[2] & (t_u32)0x7FFFFFFFUL) | row[3]) != (t_u32)0U) ? T_TRUE : T_FALSE;
    return ((vec_is_finite(row[0]) == T_TRUE) && (vec_is_finite(row[2]) == T_TRUE) &&
            (b_nonzero == T_TRUE)) ? T_TRUE : T_FALSE;
}

/* T_TRUE when got equals the expected words (any NaN equals any NaN). */
static t_bool vec_same(double got, t_u32 want_hi, t_u32 want_lo)
{
    t_u32 hi;
    t_u32 lo;
    t_f64_to_words(got, &hi, &lo);
    if ((vec_is_nan(hi, lo) == T_TRUE) && (vec_is_nan(want_hi, want_lo) == T_TRUE)) {
        return T_TRUE;
    }
    return ((hi == want_hi) && (lo == want_lo)) ? T_TRUE : T_FALSE;
}

/* Round trip of t_f64_from_words and t_f64_to_words on one pattern. */
static void check_words(t_u32 hi, t_u32 lo)
{
    t_u32 h;
    t_u32 l;
    t_f64_to_words(t_f64_from_words(hi, lo), &h, &l);
    t_assert((h == hi) && (l == lo));
}

int main(void)
{
    static const char *const tags_mul[T_F64_VEC_ROWS] = {
        "mul00", "mul01", "mul02", "mul03", "mul04", "mul05", "mul06", "mul07",
        "mul08", "mul09", "mul10", "mul11", "mul12", "mul13", "mul14", "mul15",
        "mul16", "mul17", "mul18", "mul19", "mul20", "mul21"
    };
    static const char *const tags_ref[T_F64_VEC_ROWS] = {
        "ref00", "ref01", "ref02", "ref03", "ref04", "ref05", "ref06", "ref07",
        "ref08", "ref09", "ref10", "ref11", "ref12", "ref13", "ref14", "ref15",
        "ref16", "ref17", "ref18", "ref19", "ref20", "ref21"
    };
    static const char *const tags_div[T_F64_DIV_ROWS] = {
        "div00", "div01", "div02", "div03", "div04", "div05", "div06", "div07",
        "div08", "div09", "div10", "div11", "div12", "div13", "div14", "div15",
        "div16", "div17", "div18", "div19", "div20", "div21", "div22", "div23"
    };
    static const char *const tags_dref[T_F64_DIV_ROWS] = {
        "drf00", "drf01", "drf02", "drf03", "drf04", "drf05", "drf06", "drf07",
        "drf08", "drf09", "drf10", "drf11", "drf12", "drf13", "drf14", "drf15",
        "drf16", "drf17", "drf18", "drf19", "drf20", "drf21", "drf22", "drf23"
    };
    t_u32 i;
    check_words((t_u32)0x3FF00000UL, (t_u32)0U);
    check_words((t_u32)0x80000000UL, (t_u32)1U);
    check_words((t_u32)0x7FEFFFFFUL, (t_u32)0xFFFFFFFFUL);
    for (i = (t_u32)0U; i < (t_u32)T_F64_VEC_ROWS; ++i) {
        const t_u32 *row = f64_mul_vec[i];
        double a = t_f64_from_words(row[0], row[1]);
        double b = t_f64_from_words(row[2], row[3]);
        double got = t_f64_mul(a, b);
        double ref = t_f64_mul_ref(a, b);
        t_assert(vec_same(got, row[4], row[5]) == T_TRUE);
        t_assert(vec_same(ref, row[4], row[5]) == T_TRUE);
        t_emit_f64_bits(tags_mul[i], got);
        t_emit_f64_bits(tags_ref[i], ref);
    }
    for (i = (t_u32)0U; i < (t_u32)T_F64_DIV_ROWS; ++i) {
        const t_u32 *row = f64_div_vec[i];
        double a = t_f64_from_words(row[0], row[1]);
        double b = t_f64_from_words(row[2], row[3]);
        double got = 0.0;
        double ref = t_f64_div_ref(a, b);
        t_f64_status_t st = t_f64_div_checked(a, b, &got);
        t_u32 gh;
        t_u32 gl;
        t_assert(st == vec_status(row[4], row[5]));
        t_assert(vec_same(got, row[4], row[5]) == T_TRUE);
        t_assert(vec_same(ref, row[4], row[5]) == T_TRUE);
        /* The checked API stores the reference's bits exactly, NaN too. */
        t_f64_to_words(got, &gh, &gl);
        if (st == T_F64_NAN) {
            t_assert((gh == (t_u32)0x7FF80000UL) && (gl == (t_u32)0U));
        }
        if (vec_div_domain(row) == T_TRUE) {
            t_assert(st != T_F64_NAN);
            t_assert(vec_same(t_f64_div(a, b), row[4], row[5]) == T_TRUE);
        }
        t_emit_f64_bits(tags_div[i], got);
        t_emit_f64_bits(tags_dref[i], ref);
    }
    /* A NULL out is an argument error for special and ordinary operands. */
    t_assert(t_f64_div_checked(1.0, 0.0, NULL) == T_F64_ERR_ARG);
    t_assert(t_f64_div_checked(1.0, 2.0, NULL) == T_F64_ERR_ARG);
    return 0;
}
