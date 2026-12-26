/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "words.h"

/* Ω, ≤ and ± are signs; Ελληνικά, Русский, 中文 and 日本語 are words,
 * and so are 한국어 and हिन्दी. */
t_u32 words_to_f(t_u32 celsius)
{
    /* Written from right to left, without a control character: שלום, سلام.
     * Pictures, one of them in its coloured form: 😀 ⚠️ */
    const t_u32 c = (celsius > 1000U) ? 1000U : celsius;

    return (((c * 9U) + 2U) / 5U) + 32U;
}
