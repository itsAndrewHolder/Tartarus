#include "uwrap.h"
int main(void) { return uwrap_inc(0xFFFFFFFFUL) == 0U ? 0 : 1; }
