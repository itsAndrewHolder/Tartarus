#include "t_slow.h"

unsigned long t_slow_mix(unsigned long x, unsigned int rounds)
{
    unsigned int i;
    unsigned long v = x & 0xFFFFFFFFUL;

    for (i = 0U; i < rounds; i++) {
        v = (v * 2654435761UL) & 0xFFFFFFFFUL;
        v = v ^ (v >> 7);
    }
    return v;
}
