/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c99_strict reason="C99 line comments; strcmp is a Tier 0-only ban" */
#include "banned.h"

// C99 test

int main(void)
{
    t_bool b = banned_same("x", "x");
    t_assert(b == T_TRUE);
    return (b == T_TRUE) ? 0 : 1;
}
