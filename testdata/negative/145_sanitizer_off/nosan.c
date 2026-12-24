/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "nosan.h"

__attribute__((no_sanitize("undefined"))) int nosan_next(int x)
{
    return x + 1;
}
