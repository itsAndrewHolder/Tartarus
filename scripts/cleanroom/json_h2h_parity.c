/*
 * Parity driver for core/t_json (tooling, not Tier 0). Modes:
 *   parse  CORPUS  -> one line per frame: i a_st a_cnt a_hash c_st c_cnt b_st b_cnt b_hash
 *   escape CORPUS  -> one line per frame: i st R hexout rt
 *   resume DOC     -> one JSON object (H3 every-prefix resumption, H4 NOMEM retry sweep)
 * a = Tartarus token mode, c = Tartarus count mode, b = upstream; frames are
 * 4-byte little-endian length + bytes. Checked by json_parity_check.py.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "json_h2h.h"
#include "t_json.h"

int a_parse(const unsigned char *p, size_t n, h2h_tok *t, unsigned cap, unsigned *count);
int b_parse(const unsigned char *p, size_t n, h2h_tok *t, unsigned cap, unsigned *count);

static unsigned char *slurp(const char *path, size_t *n)
{
    FILE *f = fopen(path, "rb");
    unsigned char *buf;
    long sz;
    if (f == NULL || fseek(f, 0, SEEK_END) != 0 || (sz = ftell(f)) < 0) exit(2);
    rewind(f);
    buf = malloc((size_t)sz + 1u);
    if (buf == NULL || fread(buf, 1, (size_t)sz, f) != (size_t)sz) exit(2);
    fclose(f);
    *n = (size_t)sz;
    return buf;
}

static unsigned long long fnv(const h2h_tok *t, unsigned n)
{
    unsigned long long h = 1469598103934665603ULL;
    unsigned i, k;
    for (i = 0; i < n; i++) {
        long f[5];
        f[0] = t[i].type; f[1] = t[i].start; f[2] = t[i].end; f[3] = t[i].size; f[4] = t[i].parent;
        for (k = 0; k < 5; k++) {
            h ^= (unsigned long long)(f[k] & 0xFFFFFFFFL);
            h *= 1099511628211ULL;
        }
    }
    return h;
}

static void side(int st, unsigned cnt, const h2h_tok *t)
{
    if (st == H2H_OK) printf(" %d %u %016llx", st, cnt, fnv(t, cnt));
    else printf(" %d 0 -", st);
}

static int count_mode(const unsigned char *p, size_t n, unsigned *cnt)
{
    t_json_parser_t ps;
    t_u32 c = 0;
    t_json_status_t st;
    (void)t_json_init(&ps);
    st = t_json_parse(&ps, p, (t_u32)n, NULL, 0U, &c);
    *cnt = c;
    switch (st) {
    case T_JSON_OK: return H2H_OK;
    case T_JSON_ERR_NOMEM: return H2H_NOMEM;
    case T_JSON_ERR_INVAL: return H2H_INVAL;
    case T_JSON_ERR_PART: return H2H_PART;
    case T_JSON_ERR_DEPTH: return H2H_DEPTH;
    default: return H2H_OTHER;
    }
}

static void mode_parse(const unsigned char *d, size_t n)
{
    size_t off = 0, i = 0;
    while (off + 4 <= n) {
        size_t len = (size_t)d[off] | ((size_t)d[off + 1] << 8) | ((size_t)d[off + 2] << 16) |
                     ((size_t)d[off + 3] << 24);
        const unsigned char *p = d + off + 4;
        unsigned cap = (unsigned)len + 1u, ca = 0, cb = 0, cc = 0;
        h2h_tok *ta = malloc(sizeof(h2h_tok) * cap), *tb = malloc(sizeof(h2h_tok) * cap);
        int sa, sb, sc;
        if (ta == NULL || tb == NULL || off + 4 + len > n) exit(2);
        sa = a_parse(p, len, ta, cap, &ca);
        sc = count_mode(p, len, &cc);
        sb = b_parse(p, len, tb, cap, &cb);
        printf("%lu", (unsigned long)i);
        side(sa, ca, ta);
        printf(" %d %u", sc, sc == H2H_OK ? cc : 0u);
        side(sb, cb, tb);
        printf("\n");
        free(ta);
        free(tb);
        off += 4 + len;
        i++;
    }
}

static void mode_escape(const unsigned char *d, size_t n)
{
    size_t off = 0, i = 0, k;
    while (off + 4 <= n) {
        size_t len = (size_t)d[off] | ((size_t)d[off + 1] << 8) | ((size_t)d[off + 2] << 16) |
                     ((size_t)d[off + 3] << 24);
        const unsigned char *p = d + off + 4;
        t_u32 r = 0, cnt = 0, cap = (t_u32)len * 6u + 2u;
        unsigned char *out = malloc(cap + 2u);
        t_json_tok_t tk[2];
        t_json_parser_t ps;
        t_json_status_t st;
        if (out == NULL || off + 4 + len > n) exit(2);
        st = t_json_escape_str(p, (t_u32)len, out + 1, cap, &r);
        printf("%lu %d %lu ", (unsigned long)i, (int)st, (unsigned long)(st == T_JSON_OK ? r : 0));
        if (st == T_JSON_OK && r > 0) {
            for (k = 0; k < r; k++) printf("%02x", out[1 + k]);
        } else {
            printf("-");
        }
        if (st == T_JSON_OK) {
            out[0] = '"';
            out[r + 1] = '"';
            (void)t_json_init(&ps);
            printf(" %d\n", t_json_parse(&ps, out, r + 2u, tk, 2U, &cnt) == T_JSON_OK && cnt == 1 &&
                                    tk[0].type == T_JSON_STRING && tk[0].start == 1 &&
                                    tk[0].end == (t_i32)(r + 1u) && tk[0].parent == T_JSON_NONE);
        } else {
            printf(" -\n");
        }
        free(out);
        off += 4 + len;
        i++;
    }
}

static int same_toks(const t_json_tok_t *x, const t_json_tok_t *y, t_u32 n)
{
    return memcmp(x, y, sizeof(*x) * n) == 0;
}

/* H3: every prefix on one parser (token and count mode); H4: NOMEM retry at every size. */
static void mode_resume(const unsigned char *d, size_t n)
{
    t_json_parser_t ps;
    t_u32 cap = (t_u32)n + 1u, ref_n = 0, c = 0, k, m;
    t_json_tok_t *ref = calloc(cap, sizeof(*ref)), *t = calloc(cap, sizeof(*ref));
    t_json_tok_t *big = calloc(cap, sizeof(*ref));
    int tok_ok = 1, cnt_ok = 1, h4_ok = 1;
    t_json_status_t st;
    if (ref == NULL || t == NULL || big == NULL) exit(2);
    (void)t_json_init(&ps);
    if (t_json_parse(&ps, d, (t_u32)n, ref, cap, &ref_n) != T_JSON_OK) tok_ok = 0;
    (void)t_json_init(&ps);
    for (k = 1; k <= n; k++) {
        st = t_json_parse(&ps, d, k, t, cap, &c);
        if (k < n && st != T_JSON_ERR_PART) tok_ok = 0;
        if (k == n && (st != T_JSON_OK || c != ref_n || !same_toks(t, ref, ref_n))) tok_ok = 0;
    }
    (void)t_json_init(&ps);
    for (k = 1; k <= n; k++) {
        st = t_json_parse(&ps, d, k, NULL, 0U, &c);
        if (k < n && st != T_JSON_ERR_PART) cnt_ok = 0;
        if (k == n && (st != T_JSON_OK || c != ref_n)) cnt_ok = 0;
    }
    for (m = 0; m <= ref_n; m++) {
        memset(t, 0xA5, sizeof(*t) * cap);
        (void)t_json_init(&ps);
        st = t_json_parse(&ps, d, (t_u32)n, t, m, &c);
        if (m < ref_n && st != T_JSON_ERR_NOMEM) h4_ok = 0;
        if (m == ref_n && (st != T_JSON_OK || c != ref_n || !same_toks(t, ref, ref_n))) h4_ok = 0;
        if (st == T_JSON_ERR_NOMEM) {
            memset(big, 0x5A, sizeof(*big) * cap);
            memcpy(big, t, sizeof(*t) * m);
            st = t_json_parse(&ps, d, (t_u32)n, big, ref_n, &c);
            if (st != T_JSON_OK || c != ref_n || !same_toks(big, ref, ref_n)) h4_ok = 0;
        }
    }
    printf("{\"doc_bytes\": %lu, \"doc_tokens\": %lu, \"h3_prefixes\": %lu, "
           "\"h3_token_mode_ok\": %s, \"h3_count_mode_ok\": %s, \"h4_sizes\": %lu, "
           "\"h4_nomem_retry_ok\": %s}\n",
           (unsigned long)n, (unsigned long)ref_n, (unsigned long)n, tok_ok ? "true" : "false",
           cnt_ok ? "true" : "false", (unsigned long)ref_n + 1ul, h4_ok ? "true" : "false");
    free(ref);
    free(t);
    free(big);
}

int main(int argc, char **argv)
{
    size_t n;
    unsigned char *d;
    if (argc != 3) {
        fprintf(stderr, "usage: %s parse|escape|resume FILE\n", argv[0]);
        return 2;
    }
    d = slurp(argv[2], &n);
    if (strcmp(argv[1], "parse") == 0) mode_parse(d, n);
    else if (strcmp(argv[1], "escape") == 0) mode_escape(d, n);
    else if (strcmp(argv[1], "resume") == 0) mode_resume(d, n);
    else return 2;
    free(d);
    return 0;
}
