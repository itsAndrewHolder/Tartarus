/* Host stubs for the runtime symbols the bench links (tooling, not Tier 0). */
#include <stdio.h>
#include <stdlib.h>
void t_assert_fail(const char *file, unsigned long line, const char *expr)
{
    fprintf(stderr, "assert %s:%lu %s\n", file, line, expr);
    abort();
}
/* Same prototype as include/tartarus_rt_asm.h; the bench never emits. */
void t_rt_print_line(int fd, const char *head, const char *name, const char *sep,
                     unsigned long value, const char *tail)
{
    (void)fd;
    printf("%s%s%s%lu%s", head, name, sep, value, tail);
}
