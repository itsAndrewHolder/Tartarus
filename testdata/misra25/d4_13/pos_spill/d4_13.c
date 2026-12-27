/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#include "d4_13.h"

t_spill_status_t d4_13_store(t_bytes_t src)
{
    t_spill_t s;
    t_spill_status_t result = t_spill_open(&s, src.len, 1U);

    if (result == T_SPILL_OK) {
        t_spill_status_t closed;

        t_assert((src.len > 0U) ? T_TRUE : T_FALSE);
        result = t_spill_write_bytes(&s, 0U, src);
        closed = t_spill_close(&s);
        if (result == T_SPILL_OK) {
            result = closed;
        }
    }
    return result;
}
