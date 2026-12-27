/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "desk.h"

enum { DESK_COUNT = 2 };

/* A drawer belongs to one caller, from desk_take to desk_put. */
typedef struct {
    t_bool taken;
    t_i32 number;
} drawer_t;

static t_mutex_t desk_lock;

/* The address goes out, and the mark in the drawer keeps the next call away. */
static drawer_t *desk_take(t_i32 number)
{
    static drawer_t drawers[DESK_COUNT];
    drawer_t *found = NULL;
    t_u32 i;

    t_assert(number > 0);
    t_mutex_lock(&desk_lock);
    for (i = 0U; i < (t_u32)DESK_COUNT; ++i) {
        if (drawers[i].taken == T_FALSE) {
            drawers[i].taken = T_TRUE;
            drawers[i].number = number;
            found = &drawers[i];
            break;
        }
    }
    t_mutex_unlock(&desk_lock);
    return found;
}

static void desk_put(drawer_t *drawer)
{
    t_assert(drawer != NULL);
    t_mutex_lock(&desk_lock);
    drawer->taken = T_FALSE;
    t_mutex_unlock(&desk_lock);
}

const char *desk_word(t_bool taken)
{
    static const char *const words[] = { "free", "taken" };

    return words[(taken != T_FALSE) ? 1 : 0];
}

void desk_label(t_u32 number, desk_text_t *text)
{
    static const char digits[] = "0123456789";

    t_assert(number <= 99U);
    if (text == NULL) {
        return;
    }
    text->letters[0] = digits[number / 10U];
    text->letters[1] = digits[number % 10U];
    text->letters[2] = '\0';
}

t_i32 desk_run(void)
{
    drawer_t *one;
    drawer_t *two;
    t_i32 sum = 0;

    if (t_mutex_init(&desk_lock) != 0) {
        return -1;
    }
    one = desk_take(1);
    two = desk_take(2);
    if ((one != NULL) && (two != NULL)) {
        t_assert(one != two);
        sum = one->number + two->number;
    }
    if (two != NULL) {
        desk_put(two);
    }
    if (one != NULL) {
        desk_put(one);
    }
    t_mutex_destroy(&desk_lock);
    return sum;
}
