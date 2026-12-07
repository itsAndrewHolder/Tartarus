/* Adapter: Tartarus core/t_sha256 behind the head-to-head interface. */
#include "sha256_h2h.h"
#include "t_sha256.h"

const char *h2h_name(void) { return "tartarus"; }

void h2h_digest(const unsigned char *p, size_t n, unsigned char out[32])
{
    t_sha256_ctx_t c;
    (void)t_sha256_init(&c);
    (void)t_sha256_update(&c, p, (t_u32)n);
    (void)t_sha256_final(&c, out);
}

void h2h_digest_steps(const unsigned char *p, size_t n, size_t step, unsigned char out[32])
{
    t_sha256_ctx_t c;
    size_t k;
    (void)t_sha256_init(&c);
    for (k = 0; k < n; k += step) {
        size_t take = (n - k < step) ? (n - k) : step;
        (void)t_sha256_update(&c, p + k, (t_u32)take);
    }
    (void)t_sha256_final(&c, out);
}

int h2h_refuses_double_final(void)
{
    t_sha256_ctx_t c;
    unsigned char d[32];
    (void)t_sha256_init(&c);
    (void)t_sha256_update(&c, (const unsigned char *)"abc", 3U);
    (void)t_sha256_final(&c, d);
    return t_sha256_final(&c, d) == T_SHA256_ERR_FINALIZED;
}
