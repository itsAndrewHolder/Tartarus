/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=non_portable profile=c99_strict reason=uses C99 line comments and mixed declarations */
#include "npc99.h"

// C99 line comment: this file needs c99_strict.
int npc99_sum(const int *v, int n)
{
    int total = 0;
    for (int i = 0; i < n; i++) {
        total += v[i];
    }
    return total;
}
