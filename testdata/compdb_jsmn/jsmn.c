#include "jsmn.h"

int jsmn_fixture_count(const char *s, unsigned long len)
{
    unsigned long i;
    int n = 0;
    if (s == (const char *)0) {
        return -1;
    }
    for (i = 0UL; i < len; ++i) {
        if (s[i] == '{' || s[i] == '[') {
            ++n;
        }
    }
    return n;
}
