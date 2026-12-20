/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "t_os.h"
#include "reserved.h"

/* The lane answers: core/t_os was built for what its headers declare. */
t_u32 reserved_has_clock(void)
{
    return (t_os_clock_unit() != T_OS_UNIT_NONE) ? 1U : 0U;
}
