#include "uloop.h"
t_u32 uloop_run(t_u32 x)
{
    while (1) {
        if (x > 0U) {
            return x;
        }
        return 0U;
    }
}
