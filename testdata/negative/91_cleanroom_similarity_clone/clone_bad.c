/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "clone_bad.h"

static t_i32 clone_bad_alloc_tok(clone_bad_parser_t *p) {
    t_u32 idx = p->toknext;
    p->toknext = idx + 1U;
    return (t_i32)idx;
}

t_i32 clone_bad_parse_frame(clone_bad_parser_t *p, const t_u8 *buf, t_u32 len) {
    t_u32 i;
    for (i = p->cursor_pos; i < len; i++) {
        t_u8 ch = buf[i];
        switch (ch) {
        case '{':
        case '[':
            p->toksuper = clone_bad_alloc_tok(p);
            break;
        case '}':
        case ']':
            if (p->toksuper >= 0) {
                p->toksuper = p->toksuper - 1;
            }
            break;
        default:
            break;
        }
    }
    p->cursor_pos = i;
    return (t_i32)p->toknext;
}
