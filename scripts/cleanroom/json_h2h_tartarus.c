/* Adapter: Tartarus core/t_json behind the head-to-head interface. */
#include <stdlib.h>
#include "json_h2h.h"
#include "t_json.h"

const char *h2h_name(void) { return "tartarus"; }

static int map_status(t_json_status_t st)
{
    switch (st) {
    case T_JSON_OK: return H2H_OK;
    case T_JSON_ERR_NOMEM: return H2H_NOMEM;
    case T_JSON_ERR_INVAL: return H2H_INVAL;
    case T_JSON_ERR_PART: return H2H_PART;
    case T_JSON_ERR_DEPTH: return H2H_DEPTH;
    default: return H2H_OTHER;
    }
}

int h2h_parse(const unsigned char *p, size_t n, h2h_tok *t, unsigned cap, unsigned *count)
{
    t_json_parser_t ps;
    t_json_tok_t *tk = malloc(sizeof(*tk) * (cap ? cap : 1u));
    t_u32 c = 0;
    unsigned i;
    int st;
    (void)t_json_init(&ps);
    st = map_status(t_json_parse(&ps, p, (t_u32)n, tk, cap, &c));
    if (st == H2H_OK) {
        for (i = 0; i < c; i++) {
            t[i].type = (long)tk[i].type; t[i].start = tk[i].start; t[i].end = tk[i].end;
            t[i].size = (long)tk[i].size; t[i].parent = tk[i].parent;
        }
        *count = c;
    }
    free(tk);
    return st;
}

void *h2h_store(unsigned cap) { return malloc(sizeof(t_json_tok_t) * (cap ? cap : 1u)); }

long h2h_bench_parse(const unsigned char *p, size_t n, void *store, unsigned cap)
{
    t_json_parser_t ps;
    t_u32 c = 0;
    (void)t_json_init(&ps);
    if (t_json_parse(&ps, p, (t_u32)n, (t_json_tok_t *)store, cap, &c) != T_JSON_OK) {
        return -1;
    }
    return (long)c;
}
