/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "explicit_conventions.h"
#include "t_fmt.h"

/*
 * CBMC proof for every capacity from 0 to one past the longest text, every
 * pair of marks, every group size and every number of decimals, over one
 * value of each length from 1 to 10 digits: the code copies digits and
 * branches only on how many there are. The call succeeds exactly when the
 * arguments are valid and text and NUL fit. A refused call changes no char
 * of the buffer, and no call writes at or past the capacity. On success the
 * text without its marks is value's decimal digits, zero-padded to decimals
 * + 1; the decimal mark stands before the last decimals digits; and a group
 * mark stands exactly where a whole number of groups remains. core/t_fmt
 * proves the digits themselves.
 */

enum { STORE = EXPLICIT_CONVENTIONS_TEXT_MAX + 2 };

/* How many chars the number needs: its digits, its decimal mark, its group marks. */
static t_u32 ref_len(const explicit_conventions_t *conv, t_u32 total, t_u32 decimals)
{
    const t_u32 size = (t_u32)conv->group_size;
    t_u32 len = (decimals > 0U) ? (total + 1U) : total;
    t_u32 left = total - decimals;
    t_u32 k;

    for (k = 0U; k < (t_u32)T_FMT_U32_DEC_MAX; ++k) {
        if ((size > 0U) && (left > size)) {
            left = left - size;
            len = len + 1U;
        }
    }
    return len;
}

/* Check text[0 .. len-1] against the digits of the value, from its last char. */
static void check_text(const explicit_conventions_t *conv, const t_fmt_digits_t *dg,
                       t_u32 decimals, const char *text, t_u32 len)
{
    const t_u32 size = (t_u32)conv->group_size;
    t_u32 digits = 0U;
    t_u32 run = 0U;
    t_u32 j;

    for (j = 0U; j < len; ++j) {
        const char c = text[(len - 1U) - j];

        if ((c >= '0') && (c <= '9')) {
            const char want = (digits < dg->len) ? dg->d[(dg->len - 1U) - digits] : '0';

            t_assert((c == want) ? T_TRUE : T_FALSE);
            t_assert(((size == 0U) || (run < size)) ? T_TRUE : T_FALSE);
            digits = digits + 1U;
            run = (digits > decimals) ? (run + 1U) : 0U;
        } else if (digits == decimals) {
            t_assert(((decimals > 0U) && (run == 0U)) ? T_TRUE : T_FALSE);
            t_assert((c == conv->decimal_mark) ? T_TRUE : T_FALSE);
        } else {
            t_assert(((size > 0U) && (run == size)) ? T_TRUE : T_FALSE);
            t_assert((c == conv->group_mark) ? T_TRUE : T_FALSE);
            run = 0U;
        }
    }
    t_assert((digits == ((dg->len > decimals) ? dg->len : (decimals + 1U))) ? T_TRUE : T_FALSE);
    t_assert((text[len] == '\0') ? T_TRUE : T_FALSE);
}

/* Whether conv and decimals are arguments the call must accept. */
static t_bool valid(const explicit_conventions_t *conv, t_u32 decimals)
{
    const char d = conv->decimal_mark;
    const char g = conv->group_mark;
    const t_bool d_ok = ((d != '\0') && ((d < '0') || (d > '9'))) ? T_TRUE : T_FALSE;
    const t_bool g_ok = ((g != '\0') && ((g < '0') || (g > '9')) && (g != d)) ? T_TRUE : T_FALSE;

    return ((decimals <= (t_u32)EXPLICIT_CONVENTIONS_DECIMALS_MAX) && (d_ok == T_TRUE) &&
            ((conv->group_size == 0U) || (g_ok == T_TRUE))) ? T_TRUE : T_FALSE;
}

/* Prove one call for value. */
static void check_format(t_u32 value)
{
    char out[STORE];
    explicit_conventions_t conv;
    explicit_conventions_status_t st;
    t_fmt_digits_t dg;
    const t_u32 decimals = t_nondet_u32();
    const t_u32 cap = t_nondet_u32();
    t_u32 used = 0U;
    t_u32 k;

    conv.decimal_mark = (char)t_nondet_u8();
    conv.group_mark = (char)t_nondet_u8();
    conv.group_size = t_nondet_u8();
    t_assume((cap < (t_u32)STORE) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)STORE; ++k) {
        out[k] = '#';
    }
    st = explicit_conventions_format(&conv, value, decimals, out, cap);
    if (valid(&conv, decimals) == T_TRUE) {
        t_u32 len;

        t_assert((t_fmt_u32_dec(value, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
        len = ref_len(&conv, (dg.len > decimals) ? dg.len : (decimals + 1U), decimals);
        t_assert((len < (t_u32)EXPLICIT_CONVENTIONS_TEXT_MAX) ? T_TRUE : T_FALSE);
        if (len < cap) {
            t_assert((st == EXPLICIT_CONVENTIONS_OK) ? T_TRUE : T_FALSE);
            check_text(&conv, &dg, decimals, out, len);
            used = len + 1U;
        } else {
            t_assert((st == EXPLICIT_CONVENTIONS_TOO_SMALL) ? T_TRUE : T_FALSE);
        }
    } else {
        t_assert((st == EXPLICIT_CONVENTIONS_ERR_ARG) ? T_TRUE : T_FALSE);
    }
    for (k = used; k < (t_u32)STORE; ++k) {
        t_assert((out[k] == '#') ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    static const t_u32 values[10] = {
        0U, 12U, 123U, 1234U, 12345U, 123456UL, 1234567UL, 12345678UL, 123456789UL, 4294967295UL
    };
    const t_u32 pick = t_nondet_u32();
    t_u32 i;
    char out[1];

    out[0] = '#';
    t_assert((explicit_conventions_format(NULL, 1U, 0U, out, 1U) ==
              EXPLICIT_CONVENTIONS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((explicit_conventions_format(&explicit_conventions_plain, 1U, 0U, NULL, 1U) ==
              EXPLICIT_CONVENTIONS_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((out[0] == '#') ? T_TRUE : T_FALSE);
    t_assume((pick < 10U) ? T_TRUE : T_FALSE);
    /* One value at a time: its digits are then constants of the proof. */
    for (i = 0U; i < 10U; ++i) {
        if (i == pick) {
            check_format(values[i]);
        }
    }
    return 0;
}
