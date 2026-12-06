/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=uses C99 line comments and mixed declarations */
#include "npc99.h"

int main(void)
{
    static const int v[3] = { 1, 2, 3 };
    return (npc99_sum(v, 3) == 6) ? 0 : 1;
}
