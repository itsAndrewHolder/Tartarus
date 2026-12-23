/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "builtexit.h"
#include "tartarus_rt_asm.h"

/* Prints head, "_EXIT:0" and a line end as one line of its own. */
static void say_exit(const char *head)
{
    t_rt_print_line(1, head, "_EXIT", ":", 0UL, NULL);
}

int main(void)
{
    say_exit("T_DOS");
    say_exit("T_LEON3");
    return builtexit_status();
}
