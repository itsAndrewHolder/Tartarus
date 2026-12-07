/*
 * Adapter: the pinned upstream tokenizer behind the head-to-head interface,
 * in its strict mode with parent links. Uses only the upstream's documented
 * public API (README: parser init, parse, token fields, error codes); built
 * by json-headtohead.sh from a path, never read.
 */
#include <stdlib.h>
#include "json_h2h.h"
#define JSMN_STATIC
#define JSMN_STRICT
#define JSMN_PARENT_LINKS
#include "jsmn.h"

const char *h2h_name(void) { return "upstream"; }

static int map_status(int r)
{
    if (r >= 0) return H2H_OK;
    if (r == JSMN_ERROR_NOMEM) return H2H_NOMEM;
    if (r == JSMN_ERROR_INVAL) return H2H_INVAL;
    if (r == JSMN_ERROR_PART) return H2H_PART;
    return H2H_OTHER;
}

int h2h_parse(const unsigned char *p, size_t n, h2h_tok *t, unsigned cap, unsigned *count)
{
    jsmn_parser ps;
    jsmntok_t *tk = malloc(sizeof(*tk) * (cap ? cap : 1u));
    int r, i, st;
    jsmn_init(&ps);
    r = jsmn_parse(&ps, (const char *)p, n, tk, cap);
    st = map_status(r);
    if (st == H2H_OK) {
        for (i = 0; i < r; i++) {
            t[i].type = (long)tk[i].type; t[i].start = tk[i].start; t[i].end = tk[i].end;
            t[i].size = tk[i].size; t[i].parent = tk[i].parent;
        }
        *count = (unsigned)r;
    }
    free(tk);
    return st;
}

void *h2h_store(unsigned cap) { return malloc(sizeof(jsmntok_t) * (cap ? cap : 1u)); }

long h2h_bench_parse(const unsigned char *p, size_t n, void *store, unsigned cap)
{
    jsmn_parser ps;
    jsmn_init(&ps);
    return (long)jsmn_parse(&ps, (const char *)p, n, (jsmntok_t *)store, cap);
}
