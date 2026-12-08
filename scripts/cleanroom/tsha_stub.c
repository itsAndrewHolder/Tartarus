/* Host stubs for the runtime symbols the bench links (tooling, not Tier 0). */
#include <stdio.h>
#include <stdlib.h>
#include "tartarus.h"
#include "tartarus_rt_asm.h"

void t_rt_report_site(const char *marker, t_u32 site)
{
    fprintf(stderr, "%s%08lx\n", marker, (unsigned long)site);
    abort();
}

/* Same prototype as include/tartarus.h; the bench never emits. */
void t_rt_print_line(int fd, const char *head, const char *name, const char *sep,
                     unsigned long value, const char *tail)
{
    (void)fd;
    printf("%s%s%s%lu%s", head, name, sep, value, tail);
}
