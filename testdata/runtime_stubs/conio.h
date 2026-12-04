/* Host-parse stub for Open Watcom's <conio.h> (CP 0.13). Used only by
 * scripts/lint-runtimes.sh so tartarus-lint can parse the DOS runtime; it is
 * never compiled into a DOS build, which uses the real Watcom header. */
#ifndef TARTARUS_RUNTIME_STUB_CONIO_H
#define TARTARUS_RUNTIME_STUB_CONIO_H

unsigned int inp(unsigned int port);
unsigned int outp(unsigned int port, unsigned int value);

#endif
