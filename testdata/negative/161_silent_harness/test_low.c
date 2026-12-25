/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "low.h"

int main(void)
{
    return ((low_part(9U) == 1U) && (low_part(7U) == 7U)) ? 0 : 1;
}
