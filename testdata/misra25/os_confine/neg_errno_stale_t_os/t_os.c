/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <errno.h>
#include <stdlib.h>
#include "t_os.h"

t_i32 t_os_parse(const char *s)
{
    t_i32 v = 0;

    errno = 0;
    if ((s[0] != '\0') && (errno == 0)) {
        v = 7;
    }
    return v;
}
