#include <stddef.h>
#include "tartarus.h"

extern t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

int main(void)
{
    t_u8 buf[128];
    t_u32 state = (t_u32)0x71EADA55UL;
    t_u32 round;

    for (round = 0U; round < 16U; ++round) {
        t_u32 i;
        for (i = 0U; i < (t_u32)sizeof(buf); ++i) {
            state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL), (t_u32)1013904223UL);
            buf[i] = (t_u8)((state >> 24U) & 255U);
        }
        if (LLVMFuzzerTestOneInput(buf, sizeof(buf)) != 0) {
            return 1;
        }
    }
    return 0;
}
