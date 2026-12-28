/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "share.h"

t_i32 share_each(t_i32 sum, t_i32 people)
{
    if (people == 0) {
        return 0;
    }
    return sum / people;
}

t_i32 share_rest(t_i32 sum, t_i32 people)
{
    if (people == 0) {
        return 0;
    }
    return sum % people;
}
