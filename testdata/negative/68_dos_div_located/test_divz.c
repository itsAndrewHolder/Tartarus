#include "divz.h"

int main(void)
{
    volatile t_u16 den = 0U;
    t_u16 r = divz_ratio(100U, den);
    return (r != 0U) ? 0 : 1;
}
