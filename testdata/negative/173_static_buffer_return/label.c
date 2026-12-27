/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "label.h"

enum { LABEL_SIZE = 3 };

static t_mutex_t label_lock;

/* The lock guards the writing. It is open again when the caller reads. */
static const char *label_of(t_u32 number)
{
    static const char digits[] = "0123456789";
    static char buffer[LABEL_SIZE];
    const char *text;

    t_assert(number <= 99U);
    t_mutex_lock(&label_lock);
    buffer[0] = digits[number / 10U];
    buffer[1] = digits[number % 10U];
    buffer[2] = '\0';
    text = buffer;
    t_mutex_unlock(&label_lock);
    return text;
}

t_bool label_same(t_u32 one, t_u32 two)
{
    const char *first;
    const char *second;
    t_bool same;

    t_assert(one <= 99U);
    t_assert(two <= 99U);
    if (t_mutex_init(&label_lock) != 0) {
        return T_FALSE;
    }
    first = label_of(one);
    second = label_of(two);
    same = ((first[0] == second[0]) && (first[1] == second[1])) ? T_TRUE : T_FALSE;
    t_mutex_destroy(&label_lock);
    return same;
}
