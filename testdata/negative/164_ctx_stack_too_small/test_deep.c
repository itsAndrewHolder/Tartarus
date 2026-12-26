/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "deep.h"

/*
 * Planted: the body holds 1900 bytes and calls on, and the stack has 2048. It grows into
 * room, where it does no harm, so a lane without a stack check passes.
 */
typedef struct deep_memory_s {
    t_u8 room[6144];
    t_u8 stack[T_CTX_STACK_MIN];
} deep_memory_t;

int main(void)
{
    static deep_memory_t memory;

    return (deep_sum(memory.stack, (t_u32)T_CTX_STACK_MIN) == (t_u32)229778UL) ? 0 : 1;
}
