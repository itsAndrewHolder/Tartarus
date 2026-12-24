/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_os_backend.h"

/* The OS may refuse either operation. Only success changes ownership. */
int main(void)
{
    t_os_thread_t th;
    t_bool start = t_nondet_bool();
    t_os_status_t result = (t_nondet_bool() == T_TRUE) ? T_OS_OK : T_OS_ERR_IO;
    t_os_status_t st;
    t_u32 mask[T_OS_MASK_WORDS] = { 0 };
    t_u32 words = t_nondet_u32();
    t_u32 bit = t_nondet_u32();
    t_bool before = (start == T_TRUE) ? T_FALSE : T_TRUE;

    th.live = before;
    st = t_os_thread_result(&th, start, result);
    t_assert((st == result) ? T_TRUE : T_FALSE);
    t_assert((th.live == ((result == T_OS_OK) ? start : before)) ? T_TRUE : T_FALSE);
    st = t_os_mask_bit(mask, words, bit, T_TRUE);
    if ((words <= (t_u32)T_OS_MASK_WORDS) && (bit < (words * 32U))) {
        t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
        t_assert((mask[bit / 32U] == ((t_u32)1U << (bit % 32U))) ? T_TRUE : T_FALSE);
        t_assert((t_os_mask_count(mask, words) == 1U) ? T_TRUE : T_FALSE);
        st = t_os_mask_bit(mask, words, bit, T_FALSE);
        t_assert((st == T_OS_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_OS_ERR_RANGE) ? T_TRUE : T_FALSE);
    }
    t_assert((t_os_mask_count(mask, (t_u32)T_OS_MASK_WORDS) == 0U) ? T_TRUE : T_FALSE);
    /* A wrong argument is refused before any backend runs (CP 9.13j). */
    t_assert((t_os_thread_join(NULL) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_thread_set_class(NULL, 0U, T_FALSE) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_set(NULL, words) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_affinity_get(NULL, words) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_os_numa_node_cpus(bit, NULL, words) == T_OS_BAD_ARG) ? T_TRUE : T_FALSE);
    return 0;
}
