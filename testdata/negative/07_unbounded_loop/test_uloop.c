#include "uloop.h"
int main(void) { return uloop_run(5U) == 5U ? 0 : 1; }
