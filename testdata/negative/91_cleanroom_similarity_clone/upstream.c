typedef struct { unsigned int cursor_pos; unsigned int toknext; int toksuper; } ref_parser_t;

static int ref_alloc_tok(ref_parser_t *p) {
    unsigned int idx = p->toknext;
    p->toknext = idx + 1U;
    return (int)idx;
}

int ref_parse_frame(ref_parser_t *p, const unsigned char *buf, unsigned int len) {
    unsigned int i;
    for (i = p->cursor_pos; i < len; i++) {
        unsigned char ch = buf[i];
        switch (ch) {
        case '{':
        case '[':
            p->toksuper = ref_alloc_tok(p);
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
    return (int)p->toknext;
}
