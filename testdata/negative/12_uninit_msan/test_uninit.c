#include "uninit.h"

int main(void)
{
    return (uninit_check(1U) == 0) ? 0 : 1;
}
