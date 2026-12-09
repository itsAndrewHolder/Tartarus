#include "tok.h"

int example_run(void)
{
    const char *sample = "{}";
    return tok_fixture_count(sample, 2UL);
}
