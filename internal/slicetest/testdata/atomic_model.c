#include "tartarus.h"

extern t_u32 t_atomic_fuzz_model(t_u32 seed, t_u32 steps);
extern t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

int main(void)
{
    static const t_u8 smoke[14] = {
        0x11U, 0x22U, 0x33U, 0x44U,
        6U, 0xFFU, 0xFFU, 0xFFU, 0xFFU,
        7U, 0x01U, 0x00U, 0x00U, 0x00U
    };
    t_u32 fail_step;

    (void)LLVMFuzzerTestOneInput(smoke, sizeof(smoke));
    fail_step = t_atomic_fuzz_model((t_u32)0xC0FFEE01UL, (t_u32)20000UL);
    if (fail_step != 0U) {
        return 1;
    }
    return 0;
}
