/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_hot.h"

/* @tartarus-hot */
t_u16 t_hot_min(t_u16 a, t_u16 b)
{
    return (a < b) ? a : b;
}
