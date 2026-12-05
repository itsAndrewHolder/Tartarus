#include "trapload.h"

int main(void)
{
    t_u8 buf[8];
    t_u32 i;
    for (i = 0U; i < 8U; ++i) {
        buf[i] = (t_u8)(i + 1U);
    }
    return (trapload_read((const void *)(buf + 1)) != 0U) ? 0 : 1;
}
