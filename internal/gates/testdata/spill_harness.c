#include <assert.h>
#include <string.h>
#include "sv.h"
#include "rv.h"
#include "sp.h"
#include "rp.h"

extern int fault;
extern int calls;
extern int dirty_close;
static sv_t v;
static rv_t ref;
static sp_t pool;
static rp_t full;
static t_page_space_t space, resident;
static t_page_entry_t table[256], all[256];

static void compare(void)
{
    static t_u32 handles[4096];
    t_u32 i, h, a, b, x;

    fault = 4;
    assert(t_page_space_init(&resident, 256U, all, 256U, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    assert(rv_init(&ref, &resident) == RV_OK);
    assert(sv_start(&v, &space, table, 256U) == T_PAGE_OK);
    assert(space.n_frames == 8U && sv_cap(&v) == rv_cap(&ref));
    for (i = 0U; i < 4096U; ++i) {
        x = i * 12345U;
        assert(rv_push(&ref, &x) == RV_OK && sv_push(&v, &x) == SV_OK);
    }
    for (i = 0U; i < 4096U; ++i) {
        assert(rv_pop(&ref, &a) == RV_OK && sv_pop(&v, &b) == SV_OK && a == b);
    }
    assert(space.stats.evictions > 0U && sv_stop() == T_PAGE_OK);
    assert(t_page_space_init(&resident, 256U, all, 256U, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    assert(rp_init(&full, &resident) == RP_OK);
    assert(sp_start(&pool, &space, table, 256U) == T_PAGE_OK);
    assert(space.n_frames == 8U);
    for (i = 0U; i < 4096U; ++i) {
        x = i * 379U;
        assert(rp_alloc(&full, &h) == RP_OK && sp_alloc(&pool, &handles[i]) == SP_OK);
        assert(h == handles[i]);
        assert(rp_put(&full, h, &x) == RP_OK && sp_put(&pool, h, &x) == SP_OK);
    }
    for (i = 0U; i < 4096U; ++i) {
        h = handles[(i * 113U) & 4095U];
        assert(rp_get_copy(&full, h, &a) == RP_OK && sp_get_copy(&pool, h, &b) == SP_OK);
        assert(a == b);
        assert(rp_free(&full, h) == RP_OK && sp_free(&pool, h) == SP_OK);
    }
    for (i = 0U; i < 4096U; ++i) {
        assert(rp_alloc(&full, &h) == RP_OK && sp_alloc(&pool, &a) == SP_OK && h == a);
    }
    assert(space.stats.evictions > 0U && sp_stop() == T_PAGE_OK && !dirty_close);
}

static void faults(void)
{
    static t_page_entry_t before[256];
    t_u32 i, value = 123U, output = 0U;
    t_page_count_t tick;
    assert(sv_start(&v, &space, table, 256U) == T_PAGE_OK);
    for (i = 0U; i < 128U; ++i) {
        assert(sv_push(&v, &value) == SV_OK);
    }
    memcpy(before, table, sizeof(table));
    fault = 2;
    assert(sv_push(&v, &value) == SV_PAGE_FAULT);
    assert(!memcmp(before, table, sizeof(table)) && sv_len(&v) == 128U);
    assert((table[0].flags & 3U) == T_PAGE_DIRTY && space.stats.evictions == 0U);
    fault = 0;
    assert(sv_push(&v, &value) == SV_OK);
    assert(table[0].flags == 0U);
    memcpy(before, table, sizeof(table));
    tick = space.tick;
    fault = 3;
    assert(sv_get(&v, 0U, &output) == SV_PAGE_FAULT);
    assert(!memcmp(before, table, sizeof(table)) && !memcmp(&space.tick, &tick, sizeof(tick)) && !output);
    fault = 0;
    assert(sv_get(&v, 0U, &output) == SV_OK && output == value);
    assert(sv_stop() == T_PAGE_OK && !dirty_close);
}

static t_page_status_t forbidden(t_u32 p, t_u32 f)
{
    (void)p;
    (void)f;
    assert(0);
    return T_PAGE_BACKEND_FAULT;
}

static void policy(void)
{
    static const t_page_ops_t backend = { forbidden, forbidden };
    t_paging_state_t state;
    t_u32 data[2] = { 10U, 11U };
    int saved = calls;

    assert(t_page_policy_flags(&state, T_PAGE_SECRET) == T_PAGE_OK);
    assert(state == T_PAGE_POLICY_RESIDENT_ONLY);
    assert(t_page_secret_init(&space, 1U, table, &backend, data, 2U)
           == T_PAGE_SECRET_NO_SPILL);
    assert(t_page_secret_init(&space, 1U, table, &T_PAGE_OPS_NONE, data, 2U) == T_PAGE_OK);
    assert(t_page_release(&space) == T_PAGE_OK && !data[0] && !data[1] && saved == calls);
    fault = 5;
    assert(sv_start(&v, &space, table, 256U) == T_PAGE_OK);
    assert(space.n_pages == 8U && sv_stop() == T_PAGE_OK);
    assert(t_page_policy_flags(&state, T_PAGE_SECRET) == T_PAGE_OK);
    assert(state == T_PAGE_POLICY_RESIDENT_ONLY && t_page_policy_state() == T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY);
    for (fault = 1; fault <= 3; ++fault) {
        assert(sv_start(&v, &space, table, 256U) == T_PAGE_OK);
        assert(t_page_policy_state() == T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY);
        assert(space.n_pages == 8U && sv_cap(&v) == 128U);
        assert(sv_stop() == T_PAGE_OK);
    }
}

int main(int argc, char **argv)
{
    assert(argc == 2);
    assert(t_page_policy_init() == T_PAGE_OK);
    if (!strcmp(argv[1], "compare")) {
        compare();
    } else if (!strcmp(argv[1], "policy")) {
        policy();
    } else {
        assert(!strcmp(argv[1], "fault"));
        faults();
    }
    t_page_policy_destroy();
    return 0;
}
