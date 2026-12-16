/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <errno.h>
#include <stdlib.h>
#include "t_os.h"

t_i32 t_os_parse(const char *s)
{
    t_i32 v;

    errno = 0;
    v = (t_i32)strtol(s, NULL, 10);
    return v;
}
