/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "banned.h"

int main(void)
{
    t_bool b = banned_is_hello("hello");
    t_assert(b == T_TRUE);
    return (b == T_TRUE) ? 0 : 1;
}
