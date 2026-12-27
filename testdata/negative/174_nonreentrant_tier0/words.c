/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include "words.h"

#include <string.h>

enum { WORDS_MOST = 16 };

t_u32 words_count(char *line)
{
    const char *word;
    t_u32 count = 0U;

    t_assert((line != NULL) ? T_TRUE : T_FALSE);
    word = strtok(line, " ");
    while ((word != NULL) && (count < (t_u32)WORDS_MOST)) {
        ++count;
        word = strtok(NULL, " ");
    }
    return count;
}
