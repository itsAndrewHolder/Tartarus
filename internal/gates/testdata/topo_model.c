#include "t_topo.h"

t_u32 t_topo_fuzz_model(t_u32 seed, t_u32 steps);
int LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

int main(void)
{
    static const t_u8 empty[2] = { 0U, 0U };
    /* 3-node cycle: n=3, ne=3, ids 10,20,30, edges 0->1, 1->2, 2->0 */
    static const t_u8 cycle3[11] = {
        3U, 3U, 9U, 19U, 29U, 0U, 1U, 1U, 2U, 2U, 0U
    };
    /* Downstream tail inserted before cycle: n=3, ne=3, tail=0, cycle={1,2}, 1->2, 2->1, 2->0 */
    static const t_u8 tail[11] = {
        3U, 3U, 98U, 0U, 1U, 1U, 2U, 2U, 1U, 2U, 0U
    };

    (void)LLVMFuzzerTestOneInput(NULL, 0U);
    (void)LLVMFuzzerTestOneInput(empty, sizeof(empty));
    (void)LLVMFuzzerTestOneInput(cycle3, sizeof(cycle3));
    (void)LLVMFuzzerTestOneInput(tail, sizeof(tail));
    return (t_topo_fuzz_model(722U, 20000U) == 0U) ? 0 : 1;
}
