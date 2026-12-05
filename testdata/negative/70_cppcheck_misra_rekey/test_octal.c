#include "octal.h"

int main(void)
{
    return (octal_mask(31U) == 15U) ? 0 : 1;
}
