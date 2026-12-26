/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "words.h"

/* Test: 0 °C, 37 °C, 100 °C — and the largest value that counts. */
int main(void)
{
    const t_bool ok = ((words_to_f(0U) == 32U) && (words_to_f(37U) == 99U) &&
                       (words_to_f(100U) == 212U) && (words_to_f(5000U) == 1832U))
                          ? T_TRUE : T_FALSE;

    t_emit_u32("ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}
