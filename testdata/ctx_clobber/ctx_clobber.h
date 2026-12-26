/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef CTX_CLOBBER_H
#define CTX_CLOBBER_H

#include "tartarus.h"
#include "t_ctx.h"

/*
 * Does a switch keep every register that it must (CP 9.14)? Two contexts fill
 * the same registers with opposite patterns, switch, and look. The registers
 * are the rows of arch/abi/conventions.json, from which internal/ctxgen writes
 * both the switch of core/t_ctx and the probe here. For each row there is also
 * a switch that forgets just that one: the probe has to see it.
 */

/* What a probe is told. The assembly reads the members in this order. */
typedef struct ctx_clobber_probe_s {
    t_ctx_t *self;
    t_ctx_t *peer;
    t_u32 which; /* 0: the switch of core/t_ctx; k: the one that forgets row k */
    t_u32 side;  /* 0 or 1: which of the two patterns this side puts in */
} ctx_clobber_probe_t;

/* What a look found; every member is 0 when nothing is wrong. */
typedef struct ctx_clobber_loss_s {
    t_u32 here;       /* one bit for each lost row, from bit 0 for row 1 on */
    t_u32 there;      /* the same on the other side */
    t_u32 misaligned; /* how far the stack of the new context was from its place */
    t_u32 control;    /* bits of the control words that it did not take over */
} ctx_clobber_loss_t;

/* Assembly: fill the registers, switch to peer, and return a bit for each row that was lost. */
t_u32 ctx_clobber_probe(ctx_clobber_probe_t *probe);

/* Assembly: how many rows the convention of this lane has. */
t_u32 ctx_clobber_rows(void);

/*
 * Assembly: the rows, as bits, that are no register but a word of the program.
 * All threads have one between them, so a look beside another thread cannot
 * judge it.
 */
t_u32 ctx_clobber_shared(void);

/* Assembly: 0 when the stack pointer is where the convention wants it as a function begins. */
t_u32 ctx_clobber_misaligned(void);

/* Assembly: the control words in use, the bits that a call keeps. */
t_u32 ctx_clobber_control(void);

/* Switch to and fro with the switch that forgets the given row (0 or no row: the real one). */
t_ctx_status_t ctx_clobber_look(ctx_clobber_loss_t *out, t_u8 *stack, t_u32 stack_bytes,
                                t_u32 row);

/*
 * Look at the real switch and at each forgetful one; return how many looks were
 * wrong. The rows in the bits of ignore are not judged.
 */
t_u32 ctx_clobber_all(t_u8 *stack, t_u32 stack_bytes, t_u32 ignore);

#endif /* CTX_CLOBBER_H */
