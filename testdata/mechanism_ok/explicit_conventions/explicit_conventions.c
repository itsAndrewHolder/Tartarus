/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "explicit_conventions.h"
#include "t_fmt.h"

const explicit_conventions_t explicit_conventions_plain = { '.', ',', 0U };
const explicit_conventions_t explicit_conventions_comma = { '.', ',', 3U };
const explicit_conventions_t explicit_conventions_point = { ',', '.', 3U };

/* A mark is any char but a digit and NUL. */
static t_bool is_mark(char c)
{
    return ((c != '\0') && ((c < '0') || (c > '9'))) ? T_TRUE : T_FALSE;
}

/* Whether a number written with conv can be read back without doubt. */
static t_bool is_clear(const explicit_conventions_t *conv)
{
    t_bool ok = is_mark(conv->decimal_mark);

    if ((ok == T_TRUE) && (conv->group_size > 0U)) {
        ok = (conv->group_mark != conv->decimal_mark) ? is_mark(conv->group_mark) : T_FALSE;
    }
    return ok;
}

/*
 * Write the number to text from its last char to its first, padding the
 * digits with zeros, and return how many chars it has.
 */
static t_u32 build_reversed(const explicit_conventions_t *conv, const t_fmt_digits_t *dg,
                            t_u32 decimals, char *text)
{
    const t_u32 total = (dg->len > decimals) ? dg->len : (decimals + 1U);
    t_u32 run = 0U;
    t_u32 n = 0U;
    t_u32 k;

    t_assert((total <= (t_u32)T_FMT_U32_DEC_MAX) ? T_TRUE : T_FALSE);
    for (k = 0U; k < total; ++k) {
        if ((k == decimals) && (k > 0U)) {
            text[n] = conv->decimal_mark;
            n = n + 1U;
        }
        if ((k > decimals) && (conv->group_size > 0U) && (run == (t_u32)conv->group_size)) {
            text[n] = conv->group_mark;
            n = n + 1U;
            run = 0U;
        }
        if (k >= decimals) {
            run = run + 1U;
        }
        text[n] = '0';
        if (k < dg->len) {
            text[n] = dg->d[(dg->len - 1U) - k];
        }
        n = n + 1U;
    }
    return n;
}

explicit_conventions_status_t explicit_conventions_format(const explicit_conventions_t *conv,
                                                          t_u32 value, t_u32 decimals,
                                                          char *out, t_u32 cap)
{
    explicit_conventions_status_t st = EXPLICIT_CONVENTIONS_ERR_ARG;
    t_fmt_digits_t dg;

    if ((conv != NULL) && (out != NULL) && (decimals <= (t_u32)EXPLICIT_CONVENTIONS_DECIMALS_MAX) &&
        (t_fmt_u32_dec(value, &dg) == T_FMT_OK) && (is_clear(conv) == T_TRUE)) {
        char text[EXPLICIT_CONVENTIONS_TEXT_MAX];
        const t_u32 n = build_reversed(conv, &dg, decimals, text);

        t_assert((n < (t_u32)EXPLICIT_CONVENTIONS_TEXT_MAX) ? T_TRUE : T_FALSE);
        st = EXPLICIT_CONVENTIONS_TOO_SMALL;
        if (n < cap) {
            t_u32 k;

            for (k = 0U; k < n; ++k) {
                out[k] = text[(n - 1U) - k];
            }
            out[n] = '\0';
            st = EXPLICIT_CONVENTIONS_OK;
        }
    }
    return st;
}
