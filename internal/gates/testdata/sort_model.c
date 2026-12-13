#include "t_sort.h"

int LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

static t_u32 draw(t_u32 x)
{
    x ^= x << 13U;
    x ^= x >> 17U;
    return x ^ (x << 5U);
}

int main(void)
{
    t_u8 data[10 + 8 * 96];
    t_u32 state = 725U;
    t_u32 i;
    t_u32 j;

    for (i = 0U; i < 10000U; ++i) {
        t_u32 n;
        state = draw(state);
        n = state % 97U;
        data[0] = (t_u8)(i % 6U);
        data[1] = (t_u8)(state >> 12U);
        for (j = 2U; j < 10U + 8U * n; ++j) {
            state = draw(state);
            data[j] = (t_u8)state;
            /* Duplicate complete keys and exercise successful searches. */
            if ((j >= 10U) && (((j - 2U) % 32U) < 8U)) {
                data[j] = data[j - 8U];
            }
        }
        if ((n > 0U) && ((state & 1U) != 0U)) {
            for (j = 0U; j < 8U; ++j) {
                data[2U + j] = data[10U + j];
            }
        }
        LLVMFuzzerTestOneInput(data, 10U + 8U * n);
    }
    return 0;
}
