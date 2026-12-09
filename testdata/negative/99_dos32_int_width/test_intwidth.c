#include "intwidth.h"
int main(void) { return intwidth_check((t_u32)sizeof(int)) == 16U ? 0 : 1; }
