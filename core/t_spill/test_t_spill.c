/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill.h"

int main(void)
{
    t_spill_t s;
    static const t_u8 in[2] = { 17U, 99U };
    static t_u8 out[2];
    t_bytes_t src = { in, 2U };
    t_bytes_mut_t dst = { out, 2U };
    t_paging_state_t state;
    static t_u8 wire[4];

    t_assert((t_page_policy_init() == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_spill_encode_u32(wire, 257U);
    t_assert((t_spill_decode_u32(wire) == 257U) ? T_TRUE : T_FALSE);
    t_assert((t_page_policy_flags(&state, (t_u32)T_PAGE_SECRET) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((state == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    t_assert((t_page_policy_probe(&state) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((state == t_page_policy_state()) ? T_TRUE : T_FALSE);

    t_assert((t_spill_open(&s, 0U, 3U) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_spill_open(&s, 2U, (t_u32)0x40000000UL) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    if (state == T_PAGE_POLICY_SPILL_ALLOWED) {
        t_assert((t_spill_open(&s, 2U, 80U) == T_SPILL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_spill_write_bytes(&s, 79U, src) == T_SPILL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_spill_read_bytes(&s, 79U, dst) == T_SPILL_OK) ? T_TRUE : T_FALSE);
        t_assert(((out[0] == 17U) && (out[1] == 99U)) ? T_TRUE : T_FALSE);
        t_assert((t_spill_read_bytes(&s, 0U, dst) == T_SPILL_OK) ? T_TRUE : T_FALSE);
        t_assert(((out[0] == 0U) && (out[1] == 0U)) ? T_TRUE : T_FALSE);
        t_assert((t_spill_close(&s) == T_SPILL_OK) ? T_TRUE : T_FALSE);
        t_assert((t_spill_close(&s) == T_SPILL_ARG) ? T_TRUE : T_FALSE);
    }
    t_page_policy_destroy();
    t_emit_u32("spill", 1U);
    return 0;
}
