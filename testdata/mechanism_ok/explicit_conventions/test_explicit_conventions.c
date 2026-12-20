/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "explicit_conventions.h"

/*
 * Each convention over digit-count and grouping boundaries, two conventions
 * in use at once, a program's own convention, and every refusal with the
 * buffer left alone.
 */

/* Require two C strings of fewer than TEXT_MAX chars to be equal. */
static void text_is(const char *tag, const char *got, const char *want)
{
    t_u32 k = 0U;

    while ((k < ((t_u32)EXPLICIT_CONVENTIONS_TEXT_MAX - 1U)) && (got[k] == want[k]) &&
           (want[k] != '\0')) {
        k = k + 1U;
    }
    t_emit_u32(tag, k);
    t_assert(((got[k] == '\0') && (want[k] == '\0')) ? T_TRUE : T_FALSE);
}

/* Require a status. */
static void st_is(explicit_conventions_status_t got, explicit_conventions_status_t want)
{
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* Require conv to write value / 10^decimals as want. */
static void format_is(const char *tag, const explicit_conventions_t *conv, t_u32 value,
                      t_u32 decimals, const char *want)
{
    char out[EXPLICIT_CONVENTIONS_TEXT_MAX];

    st_is(explicit_conventions_format(conv, value, decimals, out, (t_u32)sizeof(out)),
          EXPLICIT_CONVENTIONS_OK);
    text_is(tag, out, want);
}

/* Require a refusal that leaves the buffer alone. */
static void refused(const explicit_conventions_t *conv, t_u32 decimals, t_u32 cap,
                    explicit_conventions_status_t want)
{
    char out[8];
    t_u32 k;

    for (k = 0U; k < 8U; ++k) {
        out[k] = '#';
    }
    st_is(explicit_conventions_format(conv, 1234UL, decimals, out, cap), want);
    for (k = 0U; k < 8U; ++k) {
        t_assert((out[k] == '#') ? T_TRUE : T_FALSE);
    }
}

static void check_conventions(void)
{
    const explicit_conventions_t pairs = { ';', '_', 1U };

    format_is("plain", &explicit_conventions_plain, 123456789UL, 2U, "1234567.89");
    format_is("comma", &explicit_conventions_comma, 123456789UL, 2U, "1,234,567.89");
    format_is("point", &explicit_conventions_point, 123456789UL, 2U, "1.234.567,89");
    format_is("zero", &explicit_conventions_comma, 0U, 0U, "0");
    format_is("three", &explicit_conventions_comma, 999U, 0U, "999");
    format_is("four", &explicit_conventions_comma, 1000U, 0U, "1,000");
    format_is("pad", &explicit_conventions_point, 5U, 2U, "0,05");
    format_is("top", &explicit_conventions_comma, 4294967295UL, 0U, "4,294,967,295");
    format_is("nine", &explicit_conventions_comma, 4294967295UL, 9U, "4.294967295");
    format_is("longest", &pairs, 4294967295UL, 0U, "4_2_9_4_9_6_7_2_9_5");
}

static void check_two_at_once(void)
{
    char a[EXPLICIT_CONVENTIONS_TEXT_MAX];
    char b[EXPLICIT_CONVENTIONS_TEXT_MAX];

    st_is(explicit_conventions_format(&explicit_conventions_comma, 250000UL, 2U, a,
                                      (t_u32)sizeof(a)),
          EXPLICIT_CONVENTIONS_OK);
    st_is(explicit_conventions_format(&explicit_conventions_point, 250000UL, 2U, b,
                                      (t_u32)sizeof(b)),
          EXPLICIT_CONVENTIONS_OK);
    text_is("first", a, "2,500.00");
    text_is("second", b, "2.500,00");
}

static void check_refusals(void)
{
    const explicit_conventions_t same = { '.', '.', 3U };
    const explicit_conventions_t digit = { '5', ',', 3U };
    const explicit_conventions_t empty = { '.', '\0', 3U };
    char exact[6];

    refused(&explicit_conventions_comma, 0U, 5U, EXPLICIT_CONVENTIONS_TOO_SMALL);
    refused(&explicit_conventions_comma, 0U, 0U, EXPLICIT_CONVENTIONS_TOO_SMALL);
    refused(&explicit_conventions_comma, 10U, 8U, EXPLICIT_CONVENTIONS_ERR_ARG);
    refused(&same, 0U, 8U, EXPLICIT_CONVENTIONS_ERR_ARG);
    refused(&digit, 0U, 8U, EXPLICIT_CONVENTIONS_ERR_ARG);
    refused(&empty, 0U, 8U, EXPLICIT_CONVENTIONS_ERR_ARG);
    refused(NULL, 0U, 8U, EXPLICIT_CONVENTIONS_ERR_ARG);
    st_is(explicit_conventions_format(&explicit_conventions_comma, 1U, 0U, NULL, 8U),
          EXPLICIT_CONVENTIONS_ERR_ARG);
    st_is(explicit_conventions_format(&explicit_conventions_comma, 1234UL, 0U, exact, 6U),
          EXPLICIT_CONVENTIONS_OK);
    text_is("exact", exact, "1,234");
}

int main(void)
{
    check_conventions();
    check_two_at_once();
    check_refusals();
    return 0;
}
