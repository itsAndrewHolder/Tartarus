/* TestSafetyCommentAtTheLastByte (CP 9.13m): one line of 2^32 - 1 bytes that
 * starts with the marker, asked for line 4. The bytes after the first page are
 * the kernel's page of zeros, so the range costs address space only. */
#define _DEFAULT_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>

#include "t_pcheck.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

int main(void)
{
    const t_u32 len = 0xFFFFFFFFU;
    t_u8 *text = mmap(NULL, (size_t)len, PROT_READ | PROT_WRITE,
                      MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE, -1, 0);

    if (text == MAP_FAILED) {
        puts("no address space");
        return 0;
    }
    memcpy(text, "SAFETY:", 7);
    printf("line 1 %d, line 4 %d\n", (int)t_pcheck_has_safety_comment(text, len, 1U),
           (int)t_pcheck_has_safety_comment(text, len, 4U));
    return 0;
}
