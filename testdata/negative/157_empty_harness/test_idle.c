/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "idle.h"

int main(void)
{
    return ((idle_next(0U) == 1U) && (idle_next(6U) == 7U) && (idle_next(7U) == 0U)) ? 0 : 1;
}
