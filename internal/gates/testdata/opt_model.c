#include "t_opt.h"

t_u32 t_opt_fuzz_model(t_u32 seed, t_u32 steps);
int LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

int main(void)
{
    static const t_u8 grouped[] = { 0U, 0U, 0U };
    static const t_u8 separate[] = { 0U, 2U, 19U };

    (void)LLVMFuzzerTestOneInput(NULL, 0U);
    (void)LLVMFuzzerTestOneInput(grouped, sizeof(grouped));
    (void)LLVMFuzzerTestOneInput(separate, sizeof(separate));
    return (t_opt_fuzz_model(721U, 20000U) == 0U) ? 0 : 1;
}
