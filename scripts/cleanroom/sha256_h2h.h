/* Head-to-head harness interface (bench/parity tooling, not Tier 0 code). */
#ifndef SHA256_H2H_H
#define SHA256_H2H_H
#include <stddef.h>
/* Name of the implementation under test. */
const char *h2h_name(void);
/* Streaming digest: init, one update of n bytes, final. */
void h2h_digest(const unsigned char *p, size_t n, unsigned char out[32]);
/* Streaming digest fed in pieces of step bytes. */
void h2h_digest_steps(const unsigned char *p, size_t n, size_t step, unsigned char out[32]);
/* 1 when a second final after a final is refused with a reported error. */
int h2h_refuses_double_final(void);
#endif
