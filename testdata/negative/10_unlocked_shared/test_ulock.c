#include "ulock.h"
int main(void) { return ulock_read() == 7U ? 0 : 1; }
