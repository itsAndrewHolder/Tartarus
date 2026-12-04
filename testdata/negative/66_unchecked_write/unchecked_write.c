/* Fixture 66 (CP 0.11): the pre-fix tartarus-core output shape. Both write
 * returns are discarded, so a closed or full stdout looks like success.
 * No v0.4.0 gate flags this (MISRA C:2025 Rule 17.7 checking lands in M8);
 * TestTartarusCoreFullDisk scans this file with tartarus-core writing to
 * /dev/full and requires exit code 2. */
#include <stdio.h>

static void emit_quoted(const unsigned char *buf, unsigned long len)
{
    (void)putchar('"');
    (void)fwrite(buf, 1U, (size_t)len, stdout);
    (void)putchar('"');
}

int main(void)
{
    static const unsigned char msg[2] = { 0x6FU, 0x6BU };

    emit_quoted(msg, 2UL);
    return 0;
}
