#include "common.h"

int modern_fn(int x)
{
    constexpr int k = 3;
    return x + k;
}
