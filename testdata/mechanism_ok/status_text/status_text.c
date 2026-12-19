/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "status_text.h"

/* The message for code: constant text of fewer than STATUS_TEXT_MAX chars. */
static const char *message(t_u32 code)
{
    static const char *const messages[STATUS_TEXT_CODES] = {
        "done", "file not found", "permission refused", "no space left"
    };

    return (code < (t_u32)STATUS_TEXT_CODES) ? messages[code] : "unknown status";
}

t_bool status_text_write(t_u32 code, char *out, t_u32 cap)
{
    const char *text = message(code);
    t_bool ok = T_FALSE;
    t_u32 n = 0U;

    while ((n < ((t_u32)STATUS_TEXT_MAX - 1U)) && (text[n] != '\0')) {
        n = n + 1U;
    }
    t_assert((text[n] == '\0') ? T_TRUE : T_FALSE);
    if ((out != NULL) && (n < cap)) {
        t_u32 k;

        for (k = 0U; k < n; ++k) {
            out[k] = text[k];
        }
        out[n] = '\0';
        ok = T_TRUE;
    }
    return ok;
}
