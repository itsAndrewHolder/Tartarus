/*
 * CP 9.13j: what the readers of t_cscan and t_pcheck see in one text. Reads
 * "<bytes>\n<text>" records from standard input and prints one line for each:
 * whether t_cscan saw the include and the word, the line of the #undef that
 * t_pcheck reports, and the line of its extern "C".
 */
#include <stdio.h>
#include <stdlib.h>
#include "t_cscan.h"
#include "t_pcheck.h"

/* The runtime's assertion, which this program does not link. */
void t_assert(t_bool cond)
{
    if (!cond) {
        exit(2);
    }
}

int main(void)
{
    unsigned long n;

    while (scanf("%lu", &n) == 1) {
        t_u8 *text = (t_u8 *)malloc((size_t)n + 1U);
        t_cscan_result_t r;
        t_pcheck_finding_t found[16];
        t_pcheck_summary_t sum;
        unsigned long undef_line = 0UL;
        unsigned long linkage_line = 0UL;
        t_u32 i;

        if ((text == NULL) || (getchar() != '\n') || (fread(text, 1U, (size_t)n, stdin) != n)) {
            return 1;
        }
        if ((t_cscan_buffer(text, (size_t)n, T_FALSE, &r) != T_TRUE) ||
            (t_pcheck_scan_file(text, (t_u32)n, T_TRUE, found, 16U, &sum) != T_PCHECK_OK) ||
            (sum.dropped_findings != 0U)) {
            return 1;
        }
        for (i = 0U; i < sum.finding_count; ++i) {
            if (found[i].kind == T_PCHECK_KIND_UNDEF) {
                undef_line = found[i].line;
            }
            if (found[i].kind == T_PCHECK_KIND_HEADER_EXTERN_C) {
                linkage_line = found[i].line;
            }
        }
        printf("%d %d %lu %lu\n", (r.feature_flags & T_CSCAN_FEAT_WIN32_HDR) != 0U,
               (r.feature_flags & T_CSCAN_FEAT_CPP_KW) != 0U, undef_line, linkage_line);
        free(text);
    }
    return 0;
}
