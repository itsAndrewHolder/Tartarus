#include "tartarus.h"

extern t_u32 t_page_shared_fuzz_model(t_u32 seed, t_u32 steps);

int main(void)
{
    t_u32 fail_step = t_page_shared_fuzz_model((t_u32)0x5EA4ED01UL, (t_u32)20000UL);
    if (fail_step != 0U) {
        return 1;
    }
    return 0;
}
