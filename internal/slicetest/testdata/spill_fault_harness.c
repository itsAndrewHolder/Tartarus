/* TestRefusedFaultPlanDisarms (CP 9.13m): prints whether the open after a refused
 * plan still fails, for a plan with nth 0, one whose kind is of another call,
 * and none. The t_os calls below stand for core/t_os and always succeed. */
#include <stdio.h>
#include <stdlib.h>

#include "t_spill_fault.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

void t_emit_u32(const char *name, t_u32 value)
{
    (void)name;
    (void)value;
}

t_os_status_t t_os_init(t_os_t *os)
{
    (void)os;
    return T_OS_OK;
}

t_os_status_t t_os_temp_open(t_os_t *os, t_os_fd_t *fd)
{
    (void)os;
    (void)fd;
    return T_OS_OK;
}

t_os_status_t t_os_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n, t_u32 *done)
{
    (void)os;
    (void)fd;
    (void)buf;
    *done = n;
    return T_OS_OK;
}

t_os_status_t t_os_write(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n, t_u32 *done)
{
    (void)os;
    (void)fd;
    (void)buf;
    *done = n;
    return T_OS_OK;
}

int main(void)
{
    const t_spill_fault_t good = { T_SPILL_FAULT_OP_OPEN, 1U, T_SPILL_FAULT_OPEN_FAIL };
    t_spill_fault_t bad[2];
    const t_spill_fault_t *plan[3];
    int k;

    bad[0] = good;
    bad[0].nth = 0U;
    bad[1] = good;
    bad[1].op = T_SPILL_FAULT_OP_READ;
    plan[0] = &bad[0];
    plan[1] = &bad[1];
    plan[2] = NULL;
    for (k = 0; k < 3; ++k) {
        t_bool armed = t_spill_fault_arm(&good, T_TRUE);
        t_bool refused = t_spill_fault_arm(plan[k], T_TRUE);

        printf("%d%d%d ", (int)armed, (int)refused,
               (int)(t_spill_fault_temp_open(NULL, NULL) != T_OS_OK));
    }
    printf("%d\n", (int)t_spill_fault_arm(&good, T_FALSE) +
                       (int)(t_spill_fault_temp_open(NULL, NULL) != T_OS_OK));
    return 0;
}
