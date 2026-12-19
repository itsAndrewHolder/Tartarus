/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "status_text.h"

/*
 * CBMC proof for every code and every capacity from 0 to one past the
 * longest message. A NULL buffer is refused, a refused call changes nothing,
 * no call writes at or past the capacity, a written text ends with a NUL
 * inside it, and a call is refused exactly when the full buffer's text and
 * NUL would not fit.
 */

enum { STORE = STATUS_TEXT_MAX + 2 };

/* The length of the text in s, which must end within STATUS_TEXT_MAX chars. */
static t_u32 text_len(const char *s)
{
    t_u32 n = 0U;

    while ((n < (t_u32)STATUS_TEXT_MAX) && (s[n] != '\0')) {
        n = n + 1U;
    }
    t_assert(((n > 0U) && (n < (t_u32)STATUS_TEXT_MAX)) ? T_TRUE : T_FALSE);
    return n;
}

int main(void)
{
    char out[STORE];
    char full[STATUS_TEXT_MAX];
    const t_u32 code = t_nondet_u32();
    const t_u32 cap = t_nondet_u32();
    t_bool ok;
    t_u32 len;
    t_u32 k;

    t_assume((cap < (t_u32)STORE) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)STORE; ++k) {
        out[k] = '#';
    }
    t_assert(status_text_write(code, full, (t_u32)STATUS_TEXT_MAX));
    t_assert((status_text_write(code, NULL, cap) == T_FALSE) ? T_TRUE : T_FALSE);
    len = text_len(full);
    ok = status_text_write(code, out, cap);
    t_assert(((ok == T_TRUE) == (len < cap)) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)STORE; ++k) {
        if ((ok == T_TRUE) && (k <= len)) {
            t_assert((out[k] == full[k]) ? T_TRUE : T_FALSE);
        } else {
            t_assert((out[k] == '#') ? T_TRUE : T_FALSE);
        }
    }
    return 0;
}
