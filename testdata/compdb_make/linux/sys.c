#include "mylib.h"

int linux_sys_id(int x)
{
    __typeof__(x) y = x;
    return y + 1;
}
