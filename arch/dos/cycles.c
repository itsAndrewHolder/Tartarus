/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * DOS timing counter (CP 6.10c; t_cycles_lo moved from cycles.asm to C at
 * CP 8.21c). t_cycles_lo returns a 32-bit phase proxy: the BIOS tick word in
 * the high half and the inverted PIT channel 0 count in the low half, so it
 * rises with time and wraps with the tick word, the same value the assembly
 * returned. The tick word is a linker-placed object (t_dos_devices.h); the
 * PIT is reached through Open Watcom's inp/outp, which the lanes compile
 * inline with -oi (one in or out instruction each, no library call).
 *
 * Interrupts stay enabled. A read-again loop replaces the old cli: read the
 * tick word, latch and read the PIT, read the tick word again, and retry if
 * IRQ0 changed it in between, so the two halves belong together. IRQ0 comes
 * every 55 ms and one pass takes microseconds, so the second pass always
 * matches. The loop still stops after T_TICK_TRIES passes; if the tick moved
 * on every pass (a stalled host), the phase is dropped and the new tick's
 * start is returned, a value that still never goes backwards. A slow host
 * changes the reading, never the verdict, so there is no assert on it. The
 * BIOS INT 1Ah is not used: it clears the midnight flag DOS needs, and costs
 * a software interrupt per read.
 *
 * The 16-bit lane compiles this file with -zt0 (internal/gates
 * dosCycleFlags) and links t_devices_dos16.obj; the flat lane links
 * t_devices_dos32.obj. t_cycles_hi is always zero.
 */
#include <conio.h>
#include "tartarus.h"
#include "tartarus_cycles.h"
#include "t_dos_devices.h"

enum { T_PIT_CMD = 0x43, T_PIT_CH0 = 0x40, T_PIT_LATCH_CH0 = 0x00 };
enum { T_TICK_TRIES = 4 };

/* Latch PIT channel 0 and return its inverted count, which rises as the
 * counter falls: the low half of the phase proxy. */
static t_u16 pit_phase(void)
{
    t_u16 lo;
    t_u16 hi;
    (void)outp(T_PIT_CMD, T_PIT_LATCH_CH0);
    lo = (t_u16)(inp(T_PIT_CH0) & 0xFFU);
    hi = (t_u16)(inp(T_PIT_CH0) & 0xFFU);
    return (t_u16)(0xFFFFU - (t_u16)((t_u16)(hi << 8U) | lo));
}

/* One read-again pass: the tick word, the PIT phase, the tick word again.
 * *value gets the reading (the phase dropped when the tick moved, so the
 * new tick's start); the result says whether both tick reads matched. */
static t_bool tick_pass(t_u32 *value)
{
    t_u16 before = t_bios_tick;
    t_u16 phase = pit_phase();
    t_u16 after = t_bios_tick;
    *value = ((t_u32)after << 16U) | ((before == after) ? (t_u32)phase : (t_u32)0U);
    return (before == after) ? 1 : 0;
}

t_u32 t_cycles_lo(void)
{
    t_u32 value = (t_u32)0U;
    t_u16 tries;
    for (tries = 0U; tries < (t_u16)T_TICK_TRIES; ++tries) {
        if (tick_pass(&value) != 0) {
            break;
        }
    }
    return value;
}

t_u32 t_cycles_hi(void)
{
    return (t_u32)0U;
}
