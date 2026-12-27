/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "badge.h"

int main(void)
{
    static const t_u8 text[] = { 65U, 100U, 97U, 32U, 76U, 111U, 118U, 101U };
    t_bytes_t name;

    name.ptr = text;
    name.len = (t_u32)sizeof(text);
    t_assert(badge_seal(name) == badge_sum(text, (t_u32)sizeof(text)));
    t_assert(badge_sum(NULL, 0U) == 5381U);
    return 0;
}
