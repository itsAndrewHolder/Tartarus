/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#include "threads_ok.h"
#include "t_arch_mock.c"

static void record_id(t_threads_ctx_t *ctx)
{
    /* SAFETY: main passes a t_u32 that remains live through shutdown. */
    t_u32 *id = (t_u32 *)ctx->arg;

    *id = ctx->id;
}

int main(void)
{
    static const t_threads_task_t tasks[] = {
        { { &record_id }, 4096U }
    };
    t_threads_pool_t pool = { 0 };
    t_threads_cfg_t cfg = { 0 };
    t_threads_status_t status;
    t_threads_status_t bad_status;
    t_u32 id = 0U;
    t_bool ok;

    cfg.classes[0].ceiling = 1U;
    cfg.tasks = tasks;
    cfg.task_count = 1U;
    bad_status = threads_ok_run(NULL, &cfg, tasks[0].entry, &id);
    t_assert((bad_status == T_THREADS_BAD_ARG) ? T_TRUE : T_FALSE);
    status = threads_ok_run(&pool, &cfg, tasks[0].entry, &id);
    if (t_os_backend() == T_OS_BACKEND_POSIX) {
        ok = ((status == T_THREADS_OK) && (id != 0U)) ? T_TRUE : T_FALSE;
    } else {
        ok = ((status == T_THREADS_UNSUPPORTED) && (id == 0U)) ? T_TRUE : T_FALSE;
    }
    t_assert(ok);
    t_emit_u32("threads_ok", (ok == T_TRUE) ? 1U : 0U);
    return (ok == T_TRUE) ? 0 : 1;
}
