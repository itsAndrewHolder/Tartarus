/* Head-to-head JSON tokenizer interface (parity/bench tooling, not Tier 0 code). */
#ifndef JSON_H2H_H
#define JSON_H2H_H
#include <stddef.h>
/* Token in a layout common to both implementations (kind codes 1, 2, 4, 8). */
typedef struct h2h_tok_s {
    long type, start, end, size, parent;
} h2h_tok;
/* Status codes common to both implementations. */
enum { H2H_OK = 0, H2H_NOMEM = 1, H2H_INVAL = 2, H2H_PART = 3, H2H_DEPTH = 4, H2H_OTHER = 5 };
/* Name of the implementation under test. */
const char *h2h_name(void);
/* Parse n bytes with storage for cap tokens; copy them to t; *count on H2H_OK. */
int h2h_parse(const unsigned char *p, size_t n, h2h_tok *t, unsigned cap, unsigned *count);
/* Native token storage for cap tokens (bench). */
void *h2h_store(unsigned cap);
/* Bench call: native parse into store; returns the token count or a negative value. */
long h2h_bench_parse(const unsigned char *p, size_t n, void *store, unsigned cap);
#endif
