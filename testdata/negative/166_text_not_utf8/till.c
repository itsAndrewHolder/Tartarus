/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "till.h"

t_u32 till_change(t_u32 paid, t_u32 price)
{
    /* Prices are in ¤, cents of them. */
    return (paid > price) ? (paid - price) : 0U;
}
