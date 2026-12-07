#include "mylib.h"

int parse_digit(char c)
{
    // C99 comment for triage classification
    if (c >= '0' && c <= '9') {
        return (int)(c - '0');
    }
    return -1;
}
