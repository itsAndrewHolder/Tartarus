/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "desk.h"

int main(void)
{
    desk_text_t one;
    desk_text_t two;

    t_assert(desk_run() == 3);
    t_assert(desk_run() == 3);
    t_assert(desk_word(T_TRUE)[0] == 't');
    t_assert(desk_word(T_FALSE)[0] == 'f');
    desk_label(20U, &one);
    desk_label(7U, &two);
    t_assert(one.letters[0] == '2');
    t_assert(one.letters[1] == '0');
    t_assert(two.letters[0] == '0');
    t_assert(two.letters[1] == '7');
    t_assert(two.letters[2] == '\0');
    return 0;
}
