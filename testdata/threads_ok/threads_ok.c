/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "threads_ok.h"

t_threads_status_t threads_ok_run(t_threads_pool_t *pool, const t_threads_cfg_t *cfg,
                                  t_threads_entry_t entry, void *arg)
{
    t_u32 handle = 0U;
    t_threads_status_t status = t_threads_init(pool, cfg);

    if (status == T_THREADS_OK) {
        t_threads_status_t shutdown_status;

        status = t_threads_start(pool, entry, arg, &handle);
        if (status == T_THREADS_OK) {
            t_assert((handle != 0U) ? T_TRUE : T_FALSE);
            status = t_threads_join(pool, handle);
        }
        shutdown_status = t_threads_shutdown(pool);
        if (status == T_THREADS_OK) {
            status = shutdown_status;
        }
    }
    return status;
}
