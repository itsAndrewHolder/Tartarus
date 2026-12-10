/*
 * Host runtime for the t_fmt gate tests (CP 7.11): t_assert aborts and
 * t_emit_u32 prints "tag value", so a fixture written for the Tartarus
 * runtime (core/t_fmt/test_fmt_overflow_sticky.c) runs unchanged on the
 * host lanes and the Go test reads its trace.
 */
#include <stdio.h>
#include <stdlib.h>
#include "tartarus.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

void t_hot_assert(t_bool ok)
{
    t_assert(ok);
}

void t_emit_u32(const char *tag, t_u32 val)
{
    printf("%s %lu\n", tag, (unsigned long)val);
}
