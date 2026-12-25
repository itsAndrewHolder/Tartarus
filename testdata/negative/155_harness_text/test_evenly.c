/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "evenly.h"

int main(void)
{
    return ((evenly_low(7UL) == 6UL) && (evenly_low(8UL) == 8UL)) ? 0 : 1;
}
