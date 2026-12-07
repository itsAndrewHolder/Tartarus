#include "jsmn.h"

int example_run(void)
{
    const char *sample = "{}";
    return jsmn_fixture_count(sample, 2UL);
}
