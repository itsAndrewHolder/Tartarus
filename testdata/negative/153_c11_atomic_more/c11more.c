/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="Orders of C11 atomic operations (CP 9.13l)" */
#include <stdatomic.h>
#include "c11more.h"

typedef struct {
    _Atomic(t_u32) flag;
    t_u32 data;
} c11more_rec;

typedef struct {
    c11more_rec *at;
} c11more_box;

static c11more_rec g_rec = { 0U, 0U };
static c11more_rec g_plain = { 0U, 0U };
static _Atomic(c11more_rec *) g_to = &g_plain;
static _Atomic(t_u32 *) g_num = &g_plain.data;
static _Atomic(c11more_box) g_box;
static _Atomic(t_u32) g_store_acquire = 0U;
static _Atomic(t_u32) g_store_acq_rel = 0U;
static _Atomic(t_u32) g_load_release = 0U;
static _Atomic(t_u32) g_fail_release = 0U;
static _Atomic(t_u32) g_cast = 0U;
static _Atomic(t_u32) g_row[2] = { 0U, 0U };
static _Atomic(t_u32) g_next[2] = { 0U, 0U };
static _Atomic(t_u32) g_lent = 0U;
static _Atomic(t_u32) g_asked = 0U;
static _Atomic(t_u32) g_ready = 0U;
static _Atomic(t_u32) g_word = 0U;
static _Atomic(_Atomic(t_u32) *) g_slot;
static atomic_flag g_flag = ATOMIC_FLAG_INIT;
static t_u32 g_data = 0U;
static t_u32 g_want = 0U;
static t_u32 g_from = 0U;

t_u32 c11more_run(t_u32 v)
{
    t_u32 e = 0U;
    t_u32 sum = 0U;
    t_assert(v <= 1U);
    atomic_store_explicit(&g_store_acquire, v, memory_order_acquire);
    atomic_store_explicit(&g_store_acq_rel, v, memory_order_acq_rel);
    sum += atomic_load_explicit(&g_load_release, memory_order_release);
    (void)atomic_compare_exchange_strong_explicit(&g_fail_release, &e, v, memory_order_seq_cst,
                                                  memory_order_release);
    sum += atomic_load(&g_rec.flag);
    sum += atomic_load((_Atomic(t_u32) *)&g_cast);
    sum += atomic_load(g_row);
    sum += atomic_load(g_next + 1);
    if (atomic_load(&g_ready) != 0U) { /* accepted: the operation, not what it guards */
        sum += g_data;
    }
    (void)atomic_compare_exchange_strong(&g_word, &g_want, v);
    atomic_store(&g_word, g_from);
    atomic_store(&g_slot, &g_lent);
    sum += (t_u32)atomic_is_lock_free(&g_asked);
    sum += atomic_load(&g_row[atomic_load(&g_word) & 1U]); /* accepted */
    (void)atomic_flag_test_and_set_explicit(&g_flag, memory_order_relaxed);
    atomic_load(&g_to)->data += v; /* the order protects the address, not the record */
    *atomic_load(&g_num) += v;
    if (sum > 1000U) {
        atomic_load(&g_box).at->data = v;
    }
    return sum;
}
