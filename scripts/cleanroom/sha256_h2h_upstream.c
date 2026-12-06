/*
 * Adapter: the pinned upstream oracle behind the head-to-head interface.
 * Uses only the oracle's documented public API (init/update/final on its
 * context type); built by sha256-headtohead.sh from a path, never read.
 */
#include "sha256_h2h.h"
#include "sha256.h"

const char *h2h_name(void) { return "upstream"; }

void h2h_digest(const unsigned char *p, size_t n, unsigned char out[32])
{
    SHA256_CTX c;
    sha256_init(&c);
    sha256_update(&c, p, n);
    sha256_final(&c, out);
}

void h2h_digest_steps(const unsigned char *p, size_t n, size_t step, unsigned char out[32])
{
    SHA256_CTX c;
    size_t k;
    sha256_init(&c);
    for (k = 0; k < n; k += step) {
        size_t take = (n - k < step) ? (n - k) : step;
        sha256_update(&c, p + k, take);
    }
    sha256_final(&c, out);
}

int h2h_refuses_double_final(void)
{
    return 0; /* the oracle's functions return nothing: no error can be reported */
}
