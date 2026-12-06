/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "parser.h"
#include "tartarus.h"

int main(void) {
    int val = 0;
    T_ASSERT(gbp_parse_int(42, &val) == 0);
    T_ASSERT(val == 42);
    T_ASSERT(gbp_parse_int(-7, &val) == 0);
    T_ASSERT(val == -7);
    T_ASSERT(gbp_parse_int(1, (int *)0) == -1);
    return 0;
}
