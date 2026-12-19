/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "status_text.h"

/*
 * Every code, two unknown codes, the exact capacity and one less, and two
 * messages valid at once.
 */

/* Require two C strings of fewer than STATUS_TEXT_MAX chars to be equal. */
static void text_is(const char *tag, const char *got, const char *want)
{
    t_u32 k = 0U;

    while ((k < ((t_u32)STATUS_TEXT_MAX - 1U)) && (got[k] == want[k]) && (want[k] != '\0')) {
        k = k + 1U;
    }
    t_emit_u32(tag, k);
    t_assert(((got[k] == '\0') && (want[k] == '\0')) ? T_TRUE : T_FALSE);
}

static void code_is(const char *tag, t_u32 code, const char *want)
{
    char out[STATUS_TEXT_MAX];

    t_assert(status_text_write(code, out, (t_u32)sizeof(out)));
    text_is(tag, out, want);
}

static void check_codes(void)
{
    code_is("done", (t_u32)STATUS_TEXT_DONE, "done");
    code_is("not_found", (t_u32)STATUS_TEXT_NOT_FOUND, "file not found");
    code_is("refused", (t_u32)STATUS_TEXT_REFUSED, "permission refused");
    code_is("full", (t_u32)STATUS_TEXT_FULL, "no space left");
    code_is("next", (t_u32)STATUS_TEXT_FULL + 1U, "unknown status");
    code_is("top", 0xFFFFFFFFUL, "unknown status");
}

static void check_capacity(void)
{
    char out[5];
    t_u32 k;

    for (k = 0U; k < 5U; ++k) {
        out[k] = '#';
    }
    t_assert((status_text_write((t_u32)STATUS_TEXT_DONE, out, 4U) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((status_text_write((t_u32)STATUS_TEXT_DONE, out, 0U) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((status_text_write((t_u32)STATUS_TEXT_DONE, NULL, 5U) == T_FALSE) ? T_TRUE : T_FALSE);
    for (k = 0U; k < 5U; ++k) {
        t_assert((out[k] == '#') ? T_TRUE : T_FALSE);
    }
    t_assert(status_text_write((t_u32)STATUS_TEXT_DONE, out, 5U));
    text_is("exact", out, "done");
}

static void check_two_at_once(void)
{
    char first[STATUS_TEXT_MAX];
    char second[STATUS_TEXT_MAX];

    t_assert(status_text_write((t_u32)STATUS_TEXT_NOT_FOUND, first, (t_u32)sizeof(first)));
    t_assert(status_text_write((t_u32)STATUS_TEXT_FULL, second, (t_u32)sizeof(second)));
    text_is("first", first, "file not found");
    text_is("second", second, "no space left");
}

int main(void)
{
    check_codes();
    check_capacity();
    check_two_at_once();
    return 0;
}
