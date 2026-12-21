/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_threads.h"

static void formal_dummy_task(t_threads_ctx_t *ctx)
{
    (void)ctx;
}

static t_u32 formal_pick_state(t_u32 v)
{
    switch (v & 3U) {
    case 0U:
        return (t_u32)T_THREADS_PARKED;
    case 1U:
        return (t_u32)T_THREADS_ASSIGNED;
    case 2U:
        return (t_u32)T_THREADS_RUNNING;
    default:
        return (t_u32)T_THREADS_DONE;
    }
}

static void prove_class_and_routing(void)
{
    t_threads_cfg_t cfg;
    t_u32 need = t_nondet_u32();
    t_u32 cls = t_threads_class_for(need);
    t_u32 routed;
    t_u32 c0 = t_nondet_u32() & 1U;
    t_u32 c1 = t_nondet_u32() & 1U;
    t_u32 c2 = t_nondet_u32() & 1U;

    if ((need == 0U) || (need > 16384U)) {
        t_assert((cls == 0U) ? T_TRUE : T_FALSE);
    } else if (need <= 4096U) {
        t_assert((cls == 4096U) ? T_TRUE : T_FALSE);
    } else if (need <= 8192U) {
        t_assert((cls == 8192U) ? T_TRUE : T_FALSE);
    } else {
        t_assert((cls == 16384U) ? T_TRUE : T_FALSE);
    }

    cfg.classes[0].ceiling = c0;
    cfg.classes[1].ceiling = c1;
    cfg.classes[2].ceiling = c2;
    cfg.tasks = NULL;
    cfg.task_count = 0U;

    routed = t_threads_route(&cfg, need);
    if (cls == 0U) {
        t_assert((routed == 0U) ? T_TRUE : T_FALSE);
    } else if ((cls <= 4096U) && (c0 != 0U)) {
        t_assert((routed == 4096U) ? T_TRUE : T_FALSE);
    } else if ((cls <= 8192U) && (c1 != 0U)) {
        t_assert((routed == 8192U) ? T_TRUE : T_FALSE);
    } else if ((cls <= 16384U) && (c2 != 0U)) {
        t_assert((routed == 16384U) ? T_TRUE : T_FALSE);
    } else {
        t_assert((routed == 0U) ? T_TRUE : T_FALSE);
    }
}

static void prove_reserve_full_and_once(void)
{
    static const t_threads_task_t ok_task = { { &formal_dummy_task }, 4096U };
    static const t_threads_task_t big_task = { { &formal_dummy_task }, 16385U };
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    t_threads_status_t st;
    t_u32 i;
    t_u32 n;
    t_u32 expect;
    t_u32 idx = 0U;
    t_u32 handle = 0U;
    t_u32 gen_before;

    cfg.classes[0].ceiling = (t_u32)T_THREADS_MAX;
    cfg.classes[1].ceiling = 0U;
    cfg.classes[2].ceiling = 0U;
    cfg.tasks = &ok_task;
    cfg.task_count = 1U;

    pool.cfg = &cfg;
    pool.stopping = T_FALSE;
    n = (t_nondet_u32() & 7U) + 1U;
    pool.count = n;

    expect = (t_u32)T_THREADS_MAX;
    for (i = 0U; i < (t_u32)T_THREADS_MAX; ++i) {
        t_u32 stv = formal_pick_state(t_nondet_u32());
        pool.slots[i].bytes = 4096U;
        pool.slots[i].generation = t_nondet_u32() & 4095U;
        pool.slots[i].joining = T_FALSE;
        if (i >= n) {
            stv = (t_u32)T_THREADS_PARKED;
        }
        t_atomic_u32_init(&pool.slots[i].state, stv);
        if ((i < n) && (expect == (t_u32)T_THREADS_MAX) &&
            (stv == (t_u32)T_THREADS_PARKED)) {
            expect = i;
        }
    }

    gen_before = (expect < n) ? pool.slots[expect].generation : 0U;
    st = t_threads_reserve(&pool, &ok_task, NULL, &idx, &handle);
    if (expect == (t_u32)T_THREADS_MAX) {
        /* FULL iff no slot < count is PARKED. */
        t_assert((st == T_THREADS_FULL) ? T_TRUE : T_FALSE);
    } else {
        t_u32 gen_after;
        t_assert((st == T_THREADS_OK) ? T_TRUE : T_FALSE);
        t_assert((idx == expect) ? T_TRUE : T_FALSE);
        gen_after = pool.slots[idx].generation;
        t_assert((gen_after == t_threads_next(gen_before)) ? T_TRUE : T_FALSE);
        t_assert((handle == ((gen_after << 20U) | (idx + 1U))) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_relaxed(&pool.slots[idx].state)
                  == (t_u32)T_THREADS_ASSIGNED) ? T_TRUE : T_FALSE);
        /* Assigned, running, and DONE slots are never picked before join. */
        t_assert((t_threads_pick(&pool, 4096U) != idx) ? T_TRUE : T_FALSE);
        t_atomic_u32_store_release(&pool.slots[idx].state, (t_u32)T_THREADS_RUNNING);
        t_assert((t_threads_pick(&pool, 4096U) != idx) ? T_TRUE : T_FALSE);
        t_atomic_u32_store_release(&pool.slots[idx].state, (t_u32)T_THREADS_DONE);
        t_assert((t_threads_pick(&pool, 4096U) != idx) ? T_TRUE : T_FALSE);
    }

    t_assert((t_threads_reserve(&pool, &big_task, NULL, &idx, &handle)
              == T_THREADS_STACK_TOO_BIG) ? T_TRUE : T_FALSE);
}

static void prove_consume_reuse_and_generation(void)
{
    static const t_threads_task_t ok_task = { { &formal_dummy_task }, 4096U };
    t_threads_pool_t pool;
    t_threads_cfg_t cfg;
    t_threads_slot_t slot;
    t_u32 gen = t_nondet_u32() & 4095U;
    t_u32 next_exp = (gen == 4095U) ? 0U : (gen + 1U);
    t_u32 dist = t_nondet_u32() & 4095U;
    t_u32 stv = formal_pick_state(t_nondet_u32());
    t_u32 req_gen = (t_nondet_u8() == 0U) ? gen : (gen ^ 1U);
    t_threads_status_t st;
    t_bool ok;
    t_u32 idx = 0U;
    t_u32 h1 = 0U;
    t_u32 h2 = 0U;

    if (dist == 0U) {
        dist = 1U;
    }
    /* Exact step (+1 mod 4096) implies no repeat within 4095 reuses. */
    t_assert((t_threads_next(gen) == next_exp) ? T_TRUE : T_FALSE);
    t_assert((((gen + dist) & 4095U) != gen) ? T_TRUE : T_FALSE);

    /* Consume succeeds iff DONE and matching generation; then clears joining -> PARKED. */
    slot.bytes = 4096U;
    slot.generation = gen;
    slot.joining = T_TRUE;
    t_atomic_u32_init(&slot.state, stv);

    st = t_threads_consume(&slot, req_gen);
    ok = ((stv == (t_u32)T_THREADS_DONE) && (req_gen == gen)) ? T_TRUE : T_FALSE;
    if (ok == T_TRUE) {
        t_assert((st == T_THREADS_OK) ? T_TRUE : T_FALSE);
        t_assert((slot.joining == T_FALSE) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_relaxed(&slot.state)
                  == (t_u32)T_THREADS_PARKED) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_THREADS_BAD_HANDLE) ? T_TRUE : T_FALSE);
        t_assert((slot.joining == T_TRUE) ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_relaxed(&slot.state) == stv) ? T_TRUE : T_FALSE);
    }
    t_assert((slot.generation == gen) ? T_TRUE : T_FALSE);

    /* Concrete 1-slot lifecycle: reserve -> FULL while ASSIGNED/DONE -> consume -> reserve new handle. */
    cfg.classes[0].ceiling = 1U;
    cfg.classes[1].ceiling = 0U;
    cfg.classes[2].ceiling = 0U;
    cfg.tasks = &ok_task;
    cfg.task_count = 1U;
    pool.cfg = &cfg;
    pool.count = 1U;
    pool.stopping = T_FALSE;
    pool.slots[0].bytes = 4096U;
    pool.slots[0].generation = gen;
    pool.slots[0].joining = T_FALSE;
    t_atomic_u32_init(&pool.slots[0].state, (t_u32)T_THREADS_PARKED);

    t_assert((t_threads_reserve(&pool, &ok_task, NULL, &idx, &h1) == T_THREADS_OK)
             ? T_TRUE : T_FALSE);
    t_assert((idx == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_threads_reserve(&pool, &ok_task, NULL, &idx, &h2) == T_THREADS_FULL)
             ? T_TRUE : T_FALSE);
    t_atomic_u32_store_release(&pool.slots[0].state, (t_u32)T_THREADS_DONE);
    t_assert((t_threads_reserve(&pool, &ok_task, NULL, &idx, &h2) == T_THREADS_FULL)
             ? T_TRUE : T_FALSE);
    pool.slots[0].joining = T_TRUE;
    t_assert((t_threads_consume(&pool.slots[0], pool.slots[0].generation) == T_THREADS_OK)
             ? T_TRUE : T_FALSE);
    t_assert((pool.slots[0].joining == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_threads_reserve(&pool, &ok_task, NULL, &idx, &h2) == T_THREADS_OK)
             ? T_TRUE : T_FALSE);
    t_assert((h2 != h1) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_class_and_routing();
    prove_reserve_full_and_once();
    prove_consume_reuse_and_generation();
    return 0;
}
