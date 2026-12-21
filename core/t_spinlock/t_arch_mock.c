/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_spinlock.h"
#include "tartarus_arch.h"

/* Each harness is a separate executable. Only the relax hook is shared
 * between workers. The IRQ tests simulate a single local CPU. */
static t_u32 mock_mask = 1U;
static t_u32 mock_saves;
static t_u32 mock_restores;
static t_atomic_u32 mock_relaxes = { 0U };

t_u32 t_arch_irq_disable_save(void)
{
    t_u32 prior = mock_mask;
    mock_mask = 0U;
    ++mock_saves;
    return prior;
}

void t_arch_irq_restore(t_u32 state)
{
    mock_mask = state;
    ++mock_restores;
}

void t_arch_cpu_relax(void)
{
    (void)t_atomic_u32_fetch_add_acqrel(&mock_relaxes, 1U);
}
