/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "nosan.h"

int main(void)
{
    return (nosan_next(1) == 2) ? 0 : 1;
}
