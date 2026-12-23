/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "lockdeep.h"

static t_mutex_t g_a;
static t_mutex_t g_b;

/* The second lock is ten calls below the function that holds the first. */
static void d10(void)
{
    t_mutex_lock(&g_b);
    t_mutex_unlock(&g_b);
}
static void d9(void) { d10(); }
static void d8(void) { d9(); }
static void d7(void) { d8(); }
static void d6(void) { d7(); }
static void d5(void) { d6(); }
static void d4(void) { d5(); }
static void d3(void) { d4(); }
static void d2(void) { d3(); }
static void d1(void) { d2(); }

static void ab(void)
{
    t_mutex_lock(&g_a);
    d1();
    t_mutex_unlock(&g_a);
}

static void ba(void)
{
    t_mutex_lock(&g_b);
    t_mutex_lock(&g_a);
    t_mutex_unlock(&g_a);
    t_mutex_unlock(&g_b);
}

t_i32 lockdeep_run(void)
{
    if (t_mutex_init(&g_a) != 0) {
        return 0;
    }
    if (t_mutex_init(&g_b) != 0) {
        t_mutex_destroy(&g_a);
        return 0;
    }
    ab();
    ba();
    t_mutex_destroy(&g_b);
    t_mutex_destroy(&g_a);
    return 1;
}
