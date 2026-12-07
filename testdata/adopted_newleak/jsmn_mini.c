#include "jsmn_mini.h"

#define JSMN_MINI_ERR_NOMEM -1
#define JSMN_MINI_ERR_INVAL -2
#define JSMN_MINI_ERR_PART  -3

void jsmn_mini_init(jsmn_mini_parser_t *p) {
    p->pos = 0;
    p->toknext = 0;
    p->toksuper = -1;
}

static jsmn_mini_tok_t *alloc_tok(jsmn_mini_parser_t *p,
                                  jsmn_mini_tok_t *tokens,
                                  unsigned int num_tokens) {
    if (p->toknext >= num_tokens) {
        return NULL;
    }
    jsmn_mini_tok_t *t = &tokens[p->toknext++];
    t->type = JSMN_MINI_UNDEF;
    t->start = -1;
    t->end = -1;
    t->size = 0;
    return t;
}

static int parse_string(jsmn_mini_parser_t *p, const char *js, size_t len,
                        jsmn_mini_tok_t *tokens, unsigned int num_tokens) {
    int start = (int)p->pos;
    p->pos++;
    while (p->pos < len) {
        char c = js[p->pos];
        if (c == '"') {
            jsmn_mini_tok_t *t = alloc_tok(p, tokens, num_tokens);
            if (!t) {
                p->pos = (unsigned int)start;
                return JSMN_MINI_ERR_NOMEM;
            }
            t->type = JSMN_MINI_STR;
            t->start = start + 1;
            t->end = (int)p->pos;
            return 0;
        }
        if (c == '\\') {
            if (p->pos + 1 >= len) {
                p->pos = (unsigned int)start;
                return JSMN_MINI_ERR_PART;
            }
            p->pos++;
        }
        p->pos++;
    }
    p->pos = (unsigned int)start;
    return JSMN_MINI_ERR_PART;
}

static int parse_primitive(jsmn_mini_parser_t *p, const char *js, size_t len,
                           jsmn_mini_tok_t *tokens, unsigned int num_tokens) {
    int start = (int)p->pos;
    while (p->pos < len) {
        char c = js[p->pos];
        if (c == ' ' || c == '\t' || c == '\r' || c == '\n' ||
            c == ',' || c == ']' || c == '}' || c == ':') {
            break;
        }
        if ((unsigned char)c < 32 || (unsigned char)c >= 127) {
            p->pos = (unsigned int)start;
            return JSMN_MINI_ERR_INVAL;
        }
        p->pos++;
    }
    jsmn_mini_tok_t *t = alloc_tok(p, tokens, num_tokens);
    if (!t) {
        p->pos = (unsigned int)start;
        return JSMN_MINI_ERR_NOMEM;
    }
    t->type = JSMN_MINI_PRIM;
    t->start = start;
    t->end = (int)p->pos;
    p->pos--;
    return 0;
}

int jsmn_mini_parse(jsmn_mini_parser_t *p, const char *js, size_t len,
                    jsmn_mini_tok_t *tokens, unsigned int num_tokens) {
    int count = (int)p->toknext;
    for (; p->pos < len && js[p->pos] != '\0'; p->pos++) {
        char c = js[p->pos];
        if (c == '{' || c == '[') {
            jsmn_mini_tok_t *t = alloc_tok(p, tokens, num_tokens);
            if (!t) {
                return JSMN_MINI_ERR_NOMEM;
            }
            if (p->toksuper != -1) {
                tokens[p->toksuper].size++;
            }
            t->type = (c == '{') ? JSMN_MINI_OBJ : JSMN_MINI_ARR;
            t->start = (int)p->pos;
            p->toksuper = (int)p->toknext - 1;
            count++;
        } else if (c == '}' || c == ']') {
            jsmn_mini_type_t want = (c == '}') ? JSMN_MINI_OBJ : JSMN_MINI_ARR;
            int i;
            for (i = (int)p->toknext - 1; i >= 0; i--) {
                if (tokens[i].start != -1 && tokens[i].end == -1) {
                    if (tokens[i].type != want) {
                        return JSMN_MINI_ERR_INVAL;
                    }
                    tokens[i].end = (int)p->pos + 1;
                    p->toksuper = -1;
                    break;
                }
            }
            if (i < 0) {
                return JSMN_MINI_ERR_INVAL;
            }
            for (; i >= 0; i--) {
                if (tokens[i].start != -1 && tokens[i].end == -1) {
                    p->toksuper = i;
                    break;
                }
            }
        } else if (c == '"') {
            int r = parse_string(p, js, len, tokens, num_tokens);
            if (r < 0) {
                return r;
            }
            if (p->toksuper != -1) {
                tokens[p->toksuper].size++;
            }
            count++;
        } else if (c == ' ' || c == '\t' || c == '\r' || c == '\n' ||
                   c == ':' || c == ',') {
            continue;
        } else {
            int r = parse_primitive(p, js, len, tokens, num_tokens);
            if (r < 0) {
                return r;
            }
            if (p->toksuper != -1) {
                tokens[p->toksuper].size++;
            }
            count++;
        }
    }
    for (int i = (int)p->toknext - 1; i >= 0; i--) {
        if (tokens[i].start != -1 && tokens[i].end == -1) {
            return JSMN_MINI_ERR_PART;
        }
    }
    return count;
}
