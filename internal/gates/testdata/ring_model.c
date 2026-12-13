#include "t_ring.h"

t_u32 t_ring_fuzz_model(t_u32 seed, t_u32 steps);
int LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

int main(void)
{
    static const t_u8 sample1[8] = { 0U, 0U, 0U, 11U, 1U, 22U, 2U, 33U };
    static const t_u8 sample2[10] = { 2U, 3U, 1U, 5U, 2U, 6U, 3U, 7U, 4U, 8U };

    (void)LLVMFuzzerTestOneInput(NULL, 0U);
    (void)LLVMFuzzerTestOneInput(sample1, 1U);
    (void)LLVMFuzzerTestOneInput(sample1, sizeof(sample1));
    (void)LLVMFuzzerTestOneInput(sample2, sizeof(sample2));

    if (t_ring_fuzz_model(723U, 20000U) != 0U) {
        return 1;
    }
    if (t_ring_fuzz_model(7231U, 20000U) != 0U) {
        return 2;
    }
    return 0;
}
