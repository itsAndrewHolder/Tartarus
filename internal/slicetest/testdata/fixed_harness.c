/* Host driver for TestFixedBoundaries (CP 6.12): reads "op a b" lines
 * (op 0..9 = q15 add sub mul shl shr, q31 add sub mul shl shr; b is the
 * shift count for shl/shr) and prints one result per line. */
#include <stdio.h>
#include <stdlib.h>
#include "t_fixed.h"

void t_assert(t_bool ok) { if (!ok) { puts("t_assert failed"); exit(3); } }
void t_emit_i32(const char *tag, t_i32 v) { (void)tag; (void)v; }

int main(void)
{
    int op;
    long a;
    unsigned long b;
    long r = 0;
    while (scanf("%d %ld %lu", &op, &a, &b) == 3) {
        switch (op) {
        case 0: r = t_q15_add((t_q15)a, (t_q15)(long)b); break;
        case 1: r = t_q15_sub((t_q15)a, (t_q15)(long)b); break;
        case 2: r = t_q15_mul((t_q15)a, (t_q15)(long)b); break;
        case 3: r = t_q15_shl((t_q15)a, (t_u32)b); break;
        case 4: r = t_q15_shr((t_q15)a, (t_u32)b); break;
        case 5: r = t_q31_add((t_q31)a, (t_q31)(long)b); break;
        case 6: r = t_q31_sub((t_q31)a, (t_q31)(long)b); break;
        case 7: r = t_q31_mul((t_q31)a, (t_q31)(long)b); break;
        case 8: r = t_q31_shl((t_q31)a, (t_u32)b); break;
        case 9: r = t_q31_shr((t_q31)a, (t_u32)b); break;
        default: puts("bad op"); return 2;
        }
        printf("%ld\n", r);
    }
    return 0;
}
