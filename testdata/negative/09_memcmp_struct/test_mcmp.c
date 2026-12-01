#include "mcmp.h"
int main(void)
{
    struct mcmp_pair_s a = {1U, 2U};
    struct mcmp_pair_s b = {1U, 2U};
    return mcmp_eq(&a, &b) == T_TRUE ? 0 : 1;
}
