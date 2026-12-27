/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "words.h"

int main(void)
{
    static char line[] = "one two";

    t_assert(words_count(line) == 2U);
    return 0;
}
