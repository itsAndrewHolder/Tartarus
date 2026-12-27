package export

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/arch"
	"github.com/itsAndrewHolder/Tartarus/internal/devmap"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// TartarusU64OptH is the embedded copy of include/tartarus_u64opt.h, shipped
// only when the slice's compliance tier allows native LP64 64-bit operators.
const TartarusU64OptH = `/*
 * Tartarus Tier 1+ Native 64-Bit Unsigned Operator Type (c89_lp64+)
 *
 * Offered only to LP64 lanes whose Dir 1.1 profile records a 64-bit
 * unsigned long. Tier 0 (portable) slices must use opaque t_u64 instead.
 */

#ifndef TARTARUS_U64OPT_H
#define TARTARUS_U64OPT_H

/* CP 8.13: t_u64n (unsigned long, size-checked to 8 bytes) comes from the
 * lane's generated tartarus_types.h, found first on the include path. */
#include <tartarus_types.h>

#endif /* TARTARUS_U64OPT_H */
`

// cycleRuntimeAssets returns the optional cycle-counter sources in modular
// exports. Compile the files selected for the target alongside the lane
// runtime. A lane that places device objects (arch/devices.json, CP 8.21c:
// the DOS BIOS tick word) also gets its generated device object,
// t_devices_<lane>.obj, beside its cycle source, to link with them.
func cycleRuntimeAssets(write func(string, string) error) error {
	if err := deviceObjectAssets(write); err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, lane := range lanes.All() {
		for _, source := range lane.CycleSources {
			if seen[source] {
				continue
			}
			seen[source] = true
			raw, err := fs.ReadFile(arch.CycleSources, source)
			if err != nil {
				return err
			}
			if err := write(path.Join("arch", source), string(raw)); err != nil {
				return err
			}
			// A C cycle source's private header beside it (CP 6.10c:
			// leon3/cycles.c includes t_leon3_regs.h) ships with it.
			for _, hdr := range localIncludes(string(raw)) {
				hpath := path.Join(path.Dir(source), hdr)
				hraw, err := fs.ReadFile(arch.CycleSources, hpath)
				if err != nil || seen[hpath] {
					continue
				}
				seen[hpath] = true
				if err := write(path.Join("arch", hpath), string(hraw)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// deviceObjectAssets writes each device-placing lane's generated linker
// object (internal/devmap), named DeviceObjectAsset(lane).
func deviceObjectAssets(write func(string, string) error) error {
	table, err := devmap.Load()
	if err != nil {
		return err
	}
	for _, lane := range table.Lanes() {
		obj, ok, err := table.WatcomOMF(lane)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		name, err := DeviceObjectAsset(lane)
		if err != nil {
			return err
		}
		if err := write(name, string(obj)); err != nil {
			return err
		}
	}
	return nil
}

// DeviceObjectAsset is the export path of lane's device object, beside the
// lane's cycle source, which reads what it places.
func DeviceObjectAsset(lane string) (string, error) {
	profile, ok := lanes.Get(lane)
	if !ok || len(profile.CycleSources) == 0 {
		return "", fmt.Errorf("devices: lane %q has no cycle source", lane)
	}
	return path.Join("arch", path.Dir(profile.CycleSources[0]), devmap.ObjectName(lane)), nil
}

// localIncludes returns the quoted #include names in src.
func localIncludes(src string) []string {
	var out []string
	for _, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "#include \"") {
			continue
		}
		name := strings.TrimPrefix(t, "#include \"")
		if i := strings.IndexByte(name, '"'); i > 0 {
			out = append(out, name[:i])
		}
	}
	return out
}

// dosExportBanner translates the C comment into equivalent MASM comments.
func dosExportBanner(banner string) string {
	banner = strings.TrimPrefix(banner, "/* ")
	banner = strings.TrimSuffix(banner, " */\n")
	return "; " + strings.ReplaceAll(banner, "\n * ", "\n; ") + "\n"
}

// TartarusCyclesH matches include/tartarus_cycles.h verbatim.
const TartarusCyclesH = `#ifndef TARTARUS_CYCLES_H
#define TARTARUS_CYCLES_H

#include "tartarus_types.h"

/*
 * Lane-local timing on native Linux x86, bare-metal LEON3, and DOS.
 * Values cannot be compared across lanes. QEMU readings are relative proxies.
 * Native x86 returns TSC ticks, at the reference frequency on invariant-TSC
 * CPUs. A sample costs three reads: hi, lo, then hi again. Accept the sample
 * when both high words agree and keep samples on the same CPU.
 * LEON3 returns GPTIMER ticks at the board's prescaler rate. It reads the
 * timer object t_leon3_gptimer1 that the Tartarus linker script places;
 * the Tartarus startup starts the timer before main. The high word is
 * zero. Subtract the low words modulo 2^32 for intervals under one wrap.
 * DOS combines the BIOS tick word and PIT phase into a 32-bit proxy with
 * a zero high word. A pending IRQ0 and the PIT mode can skew short samples.
 */

/* Read the low word of the lane's timing counter. */
t_u32 t_cycles_lo(void);

/* Read the high word, or return zero on the 32-bit counter lanes. */
t_u32 t_cycles_hi(void);

#endif /* TARTARUS_CYCLES_H */
`

// TartarusH matches include/tartarus.h for standalone modular exports.
const TartarusH = `#ifndef TARTARUS_H
#define TARTARUS_H

/*
 * Tartarus Audited C89 Runtime Contract Header
 *
 * Provides portable assertions, constant-time/volatile memory zeroing,
 * cross-architecture Differential Execution trace emitters, CBMC symbolic
 * nondeterminism hooks, audited modular 32-bit wrapping/rotation math, the
 * bit primitives, and the endian-exact wire primitives of tartarus_wire.h.
 */

#include <stddef.h>
#include "tartarus_types.h"
#include "tartarus_wire.h"

void t_assert(t_bool ok);
void t_hot_assert(t_bool ok);
/* Report an assertion failure at site and trap on the target. */
void t_assert_fail(t_u32 site);

/* Zero len bytes at ptr via volatile byte stores so the compiler cannot elide wiping. */
void t_secure_zero(void *ptr, size_t len);

/* Zero n_words whole t_u32 objects at p (so p is t_u32-aligned) via volatile word stores (CP 6.9). */
void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words);

/* Emit a deterministic 32-bit unsigned trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_u32(const char *tag, t_u32 val);

/* Emit a deterministic 32-bit signed trace event ("T_DIFF:<tag>=<val>") for L4-diff-exec. */
void t_emit_i32(const char *tag, t_i32 val);

/*
 * Emit the exact bit pattern of a double ("T_DIFF:<tag>=<16 hex digits>",
 * most significant first: 0.1 is 3fb999999999999a) for L4-diff-exec
 * (CP 6.10). Every NaN prints "nan" (Q35: NaN payloads differ by lane). D10:
 * scalar float results are bit-exact across lanes, so every GCC and Clang
 * lane builds with -ffp-contract=off (no fused multiply-add) and Open
 * Watcom never fuses (x87 has no fused operation). x87 extended-precision
 * lanes (DOS) hold intermediates in 80-bit registers: store each result in
 * a double object between operations so it is rounded to double before the
 * next one; the f64_bits_ok fixture traces a sum that a lane rounding twice
 * (to 64 bits, then to 53) gets wrong. Defined in include/tartarus_rt_f64.c,
 * which the DOS lanes link only when a slice calls this function (a double
 * in any Watcom object pulls in the x87 emulator).
 */
void t_emit_f64_bits(const char *tag, double v);

/* Return a symbolic 32-bit unsigned value under CBMC (L5-cbmc), or 0U natively. */
t_u32 t_nondet_u32(void);

/* Return a symbolic 8-bit unsigned value under CBMC (L5-cbmc), or 0U natively. */
t_u8 t_nondet_u8(void);

/* Take the guarded 64-byte scratch buffer (JPL Rule 10; DOS checks its ends), once: then NULL. */
t_u8 *t_canary_scratch(void);

/*
 * Mutex API (CP 5.12). t_mutex_t comes from the lane's generated
 * tartarus_types.h; the registry links the lane's sync backend
 * (tartarus_sync_pthreads.c or tartarus_sync_single.c).
 */
/* Initialize *m unlocked; returns 0, or non-zero if the backend refuses. */
t_i32 t_mutex_init(t_mutex_t *m);

/* Lock *m; the single-thread backend asserts it was unlocked. */
void t_mutex_lock(t_mutex_t *m);

/* Unlock *m; the single-thread backend asserts it was locked. */
void t_mutex_unlock(t_mutex_t *m);

/* Destroy an unlocked *m. */
void t_mutex_destroy(t_mutex_t *m);

/*
 * Runtime line printers (CP 3.5), defined in include/tartarus_rt_assert.c and
 * called by every lane runtime; output goes through t_rt_write
 * (include/tartarus_rt_asm.h). t_rt_print_line, which only the runtimes call,
 * is declared there with the lane's int and long (CP 8.13).
 */

/* Encode the site as eight hexadecimal digits after marker, emit it, then trap. */
void t_rt_report_site(const char *marker, t_u32 site);

/*
 * Audited modular 32-bit wrapping arithmetic and bit-rotation primitives,
 * defined in core/t_rtmath/t_rtmath.c. "tartarus export --std c99" emits them
 * as static inline definitions for C99 and C++ consumers (CP 5.11).
 */
/* Compute (a + b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_add_u32(t_u32 a, t_u32 b);

/* Compute (a - b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b);

/* Compute (a * b) mod 2^32 without unsigned integer wraparound UB. */
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b);

/* Rotate 32-bit unsigned word x left by (n & 31) bits. */
t_u32 t_rotl_u32(t_u32 x, t_u32 n);

/* Rotate 32-bit unsigned word x right by (n & 31) bits. */
t_u32 t_rotr_u32(t_u32 x, t_u32 n);

/*
 * Bit primitives (CP 6.3), defined in core/t_rtmath/t_rtmath.c. The field
 * helpers need width in 1..32 and lsb + width <= 32: out of range is a
 * t_assert failure (a trap on every lane), and where an assert does not
 * stop execution the helper returns x unchanged. Each is @tartarus-hot (no
 * out-of-line call, checked by L4-asm-check) and CBMC-proven equal to a
 * bitwise loop reference (core/t_rtmath/formal_t_rtmath.c).
 */
/* Return bits lsb..lsb+width-1 of x, shifted down to bit 0. */
t_u32 t_bits_get_u32(t_u32 x, t_u32 lsb, t_u32 width);

/* Return x with bits lsb..lsb+width-1 replaced by the low width bits of v. */
t_u32 t_bits_set_u32(t_u32 x, t_u32 lsb, t_u32 width, t_u32 v);

/* Count leading zero bits of x; t_clz_u32(0) is 32. */
t_u32 t_clz_u32(t_u32 x);

/* Count trailing zero bits of x; t_ctz_u32(0) is 32. */
t_u32 t_ctz_u32(t_u32 x);

/* Count the set bits of x. */
t_u32 t_popcnt_u32(t_u32 x);

/*
 * Non-aliasing check (CP 6.7), defined in core/t_rtmath/t_rtmath.c: T_TRUE
 * when [a_off, a_off + a_len) and [b_off, b_off + b_len), offsets within one
 * caller-known object, share no element (an empty range is disjoint from
 * every range); it never wraps. Start a function whose pointer parameters
 * carry @tartarus-restrict with t_assert(t_ranges_disjoint(...)); separate
 * objects are proven distinct in a CBMC harness instead (t_same_object).
 */
t_bool t_ranges_disjoint(t_u32 a_off, t_u32 a_len, t_u32 b_off, t_u32 b_len);

/*
 * Compensated summation (CP 6.11), defined in core/t_rtmath/t_rtmath_f64.c,
 * which a build links only when the program calls one of the two. The
 * order (W lanes of Neumaier steps, combined in lane order) is documented
 * line by line in core/t_rtmath/t_rtmath.h, so a SIMD kernel with the same
 * lane width returns the same bits. lanes is 1, 2, 4 or 8; t_f64_sum uses 4.
 * x points to n doubles (NULL only when n == 0); n == 0 returns +0.0.
 */
double t_f64_sum_lanes(const double *x, t_u32 n, t_u32 lanes);
double t_f64_sum(const double *x, t_u32 n);

/*
 * Saturating Q15/Q31 fixed point (CP 6.12), defined in core/t_fixed (a
 * program that calls them depends on that slice). t_q15 is value / 2^15 in
 * a t_i16, t_q31 is value / 2^31 in a t_i32 (tartarus_types.h). Each
 * function returns the exact result clamped to the type's range; mul rounds to nearest, ties away from
 * zero; shl saturates; shr is floor(a / 2^n); any shift count is accepted
 * (above 15 or 31 it acts as 15 or 31). Full contract: core/t_fixed/t_fixed.h.
 */
t_q15 t_q15_add(t_q15 a, t_q15 b);
t_q15 t_q15_sub(t_q15 a, t_q15 b);
t_q15 t_q15_mul(t_q15 a, t_q15 b);
t_q15 t_q15_shl(t_q15 a, t_u32 n);
t_q15 t_q15_shr(t_q15 a, t_u32 n);
t_q31 t_q31_add(t_q31 a, t_q31 b);
t_q31 t_q31_sub(t_q31 a, t_q31 b);
t_q31 t_q31_mul(t_q31 a, t_q31 b);
t_q31 t_q31_shl(t_q31 a, t_u32 n);
t_q31 t_q31_shr(t_q31 a, t_u32 n);

#endif /* TARTARUS_H */
`

// TartarusSyncH matches include/tartarus_sync.h verbatim.
const TartarusSyncH = `#ifndef TARTARUS_SYNC_H
#define TARTARUS_SYNC_H

/*
 * Tartarus mutex API. The t_mutex_* prototypes live in tartarus.h (the
 * runtime's public header, CP 5.12a); this header stays so existing
 * includes keep working. t_mutex_t comes from the lane's generated
 * tartarus_types.h (tartarus gen lanetypes); the registry links the lane's
 * sync backend (tartarus_sync_pthreads.c or tartarus_sync_single.c).
 */

#include "tartarus.h"

#endif /* TARTARUS_SYNC_H */
`

// TartarusSyncPthreadsC matches include/tartarus_sync_pthreads.c verbatim (CP 5.12).
const TartarusSyncPthreadsC = `/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * POSIX threads sync backend (CP 5.12): an OS adapter outside Tier 0 (until
 * CP 13.20), linked on every lane whose sync_backend is "pthreads". It is the
 * only code that views t_mutex_t storage as the native pthread_mutex_t; the
 * lane's generated tartarus_types.h gives that storage the native size and
 * alignment, measured with the lane's own compiler.
 */
#include <pthread.h>

#include "tartarus_sync.h"

static pthread_mutex_t *t_mutex_native(t_mutex_t *m)
{
    /* SAFETY: storage has the size and alignment of pthread_mutex_t on this
     * lane (gen lanetypes, re-proved by TestSyncBackend/abi_and_threads).
     * Neither this file nor Tier 0 reads or writes storage: only the pthread
     * functions access it, as pthread_mutex_t, through this pointer. */
    void *raw = m->storage;
    return (pthread_mutex_t *)raw;
}

t_i32 t_mutex_init(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_init(t_mutex_native(m), NULL);
    return (rc == 0) ? 0 : -1;
}

void t_mutex_lock(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_lock(t_mutex_native(m));
    t_assert(rc == 0);
}

void t_mutex_unlock(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_unlock(t_mutex_native(m));
    t_assert(rc == 0);
}

void t_mutex_destroy(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_destroy(t_mutex_native(m));
    t_assert(rc == 0);
}
`

// TartarusSyncSingleC matches include/tartarus_sync_single.c verbatim (CP 5.12).
const TartarusSyncSingleC = `/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * Single-thread sync backend (CP 5.12): the registry links it on every lane
 * whose sync_backend is "single". A lock is a checked flag.
 */
#include "tartarus_sync.h"

t_i32 t_mutex_init(t_mutex_t *m)
{
    t_assert(m != NULL);
    m->initialized = 1;
    m->locked = 0;
    return 0;
}

void t_mutex_lock(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
    t_assert(m->locked == 0);
    m->locked = 1;
}

void t_mutex_unlock(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
    t_assert(m->locked == 1);
    m->locked = 0;
}

void t_mutex_destroy(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
    t_assert(m->locked == 0);
    m->initialized = 0;
}
`

// TartarusWireH matches include/tartarus_wire.h (CP 6.2) except that it
// includes the shipped "tartarus_types.h" with quotes, like TartarusH.
const TartarusWireH = `#ifndef TARTARUS_WIRE_H
#define TARTARUS_WIRE_H

/*
 * Tartarus endian-exact wire primitives (CP 6.2), defined in
 * core/t_rtmath/t_rtmath.c. Each reads or writes exactly the named number of
 * bytes at p, one byte at a time through t_u8, so it never depends on the
 * host's byte order, alignment or aliasing. Precondition (the caller's, not
 * checked at run time): p is not null and points at that many bytes. None
 * can fail and none calls out of line (each is @tartarus-hot, checked by
 * L4-asm-check); CBMC proves the round trip, the byte positions and that no
 * byte outside the target changes (core/t_rtmath/formal_t_rtmath.c).
 */

#include "tartarus_types.h"

/* Read a 16-bit unsigned value stored little-endian at p[0..1]. */
t_u16 t_le16_read(const t_u8 *p);

/* Store v little-endian at p[0..1]. */
void t_le16_write(t_u8 *p, t_u16 v);

/* Read a 32-bit unsigned value stored little-endian at p[0..3]. */
t_u32 t_le32_read(const t_u8 *p);

/* Store v little-endian at p[0..3]. */
void t_le32_write(t_u8 *p, t_u32 v);

/* Read a 16-bit unsigned value stored big-endian at p[0..1]. */
t_u16 t_be16_read(const t_u8 *p);

/* Store v big-endian at p[0..1]. */
void t_be16_write(t_u8 *p, t_u16 v);

/* Read a 32-bit unsigned value stored big-endian at p[0..3]. */
t_u32 t_be32_read(const t_u8 *p);

/* Store v big-endian at p[0..3]. */
void t_be32_write(t_u8 *p, t_u32 v);

#endif /* TARTARUS_WIRE_H */
`

// TRtMathC matches core/t_rtmath/t_rtmath.c verbatim.
const TRtMathC = `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_wrap_add_u32(t_u32 a, t_u32 b)
{
    t_u32 rem = (t_u32)0xFFFFFFFFUL - a;
    if (b > rem) {
        return (b - rem) - (t_u32)1U;
    }
    return a + b;
}

/* @tartarus-inline */
t_u32 t_wrap_sub_u32(t_u32 a, t_u32 b)
{
    if (a >= b) {
        return a - b;
    }
    return ((t_u32)0xFFFFFFFFUL - (b - a)) + (t_u32)1U;
}

/* @tartarus-inline */
t_u32 t_wrap_mul_u32(t_u32 a, t_u32 b)
{
    t_u32 a_lo = a & (t_u32)0xFFFFU;
    t_u32 a_hi = (a >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 b_lo = b & (t_u32)0xFFFFU;
    t_u32 b_hi = (b >> (t_u32)16U) & (t_u32)0xFFFFU;
    t_u32 lo = a_lo * b_lo;
    t_u32 mid = t_wrap_add_u32(a_hi * b_lo, a_lo * b_hi);
    t_u32 mid_hi = (mid & (t_u32)0xFFFFU) << (t_u32)16U;
    return t_wrap_add_u32(lo, mid_hi);
}

/* @tartarus-inline */
t_u32 t_rotl_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    t_u32 shift_r;
    if (s == (t_u32)0U) {
        return x;
    }
    shift_r = (t_u32)32U - s;
    return (t_u32)(((x & (((t_u32)1U << shift_r) - (t_u32)1U)) << s) | (x >> shift_r));
}

/* @tartarus-inline */
t_u32 t_rotr_u32(t_u32 x, t_u32 n)
{
    t_u32 s = n & (t_u32)31U;
    if (s == (t_u32)0U) {
        return x;
    }
    return t_rotl_u32(x, (t_u32)32U - s);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u16 t_le16_read(const t_u8 *p)
{
    return (t_u16)((t_u16)p[0] | (t_u16)((t_u16)p[1] << (t_u16)8U));
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_le16_write(t_u8 *p, t_u16 v)
{
    p[0] = (t_u8)(v & (t_u16)0xFFU);
    p[1] = (t_u8)((v >> (t_u16)8U) & (t_u16)0xFFU);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_le32_read(const t_u8 *p)
{
    return (t_u32)p[0] | ((t_u32)p[1] << (t_u32)8U) |
           ((t_u32)p[2] << (t_u32)16U) | ((t_u32)p[3] << (t_u32)24U);
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_le32_write(t_u8 *p, t_u32 v)
{
    p[0] = (t_u8)(v & (t_u32)0xFFUL);
    p[1] = (t_u8)((v >> (t_u32)8U) & (t_u32)0xFFUL);
    p[2] = (t_u8)((v >> (t_u32)16U) & (t_u32)0xFFUL);
    p[3] = (t_u8)((v >> (t_u32)24U) & (t_u32)0xFFUL);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u16 t_be16_read(const t_u8 *p)
{
    return (t_u16)((t_u16)((t_u16)p[0] << (t_u16)8U) | (t_u16)p[1]);
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_be16_write(t_u8 *p, t_u16 v)
{
    p[0] = (t_u8)((v >> (t_u16)8U) & (t_u16)0xFFU);
    p[1] = (t_u8)(v & (t_u16)0xFFU);
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_be32_read(const t_u8 *p)
{
    return ((t_u32)p[0] << (t_u32)24U) | ((t_u32)p[1] << (t_u32)16U) |
           ((t_u32)p[2] << (t_u32)8U) | (t_u32)p[3];
}

/* @tartarus-inline */
/* @tartarus-hot */
void t_be32_write(t_u8 *p, t_u32 v)
{
    p[0] = (t_u8)((v >> (t_u32)24U) & (t_u32)0xFFUL);
    p[1] = (t_u8)((v >> (t_u32)16U) & (t_u32)0xFFUL);
    p[2] = (t_u8)((v >> (t_u32)8U) & (t_u32)0xFFUL);
    p[3] = (t_u8)(v & (t_u32)0xFFUL);
}

/*
 * Bit primitives (CP 6.3). The field helpers accept width in 1..32 and
 * lsb + width <= 32; anything else is a t_assert failure and returns x
 * unchanged. Every shift count stays in 0..31. The four
 * functions holding a t_assert are hot but not @tartarus-inline: the C99/C++
 * export copies inline bodies raw into the consumer header, where the
 * slice-private assertion runtime is not visible.
 */
/* room is what a field of width bits leaves of a word: 0..31, and more than 31
 * for a width that is 0 or, by wrapping, over 32. */
/* @tartarus-hot */
t_u32 t_bits_get_u32(t_u32 x, t_u32 lsb, t_u32 width)
{
    t_u32 r = x;
    t_u32 room;
    t_assert(((width <= (t_u32)32U) && (width != (t_u32)0U) && (lsb <= ((t_u32)32U - width)))
             ? T_TRUE : T_FALSE);
    room = (t_u32)32U - width;
    if ((room < (t_u32)32U) && (lsb <= room)) {
        r = (x << (room - lsb)) >> room;
    }
    return r;
}

/* @tartarus-hot */
t_u32 t_bits_set_u32(t_u32 x, t_u32 lsb, t_u32 width, t_u32 v)
{
    t_u32 r = x;
    t_u32 room;
    t_assert(((width <= (t_u32)32U) && (width != (t_u32)0U) && (lsb <= ((t_u32)32U - width)))
             ? T_TRUE : T_FALSE);
    room = (t_u32)32U - width;
    if ((room < (t_u32)32U) && (lsb <= room)) {
        t_u32 field = ((t_u32)0xFFFFFFFFUL >> room) << lsb;
        r = (x & ~field) | ((v << lsb) & field);
    }
    return r;
}

/* @tartarus-hot */
t_u32 t_clz_u32(t_u32 x)
{
    t_u32 n = (t_u32)32U;
    t_u32 y = x;
    t_u32 s = (t_u32)16U;
    while (s != (t_u32)0U) {
        t_u32 t = y >> s;
        if (t != (t_u32)0U) {
            n -= s;
            y = t;
        }
        s >>= (t_u32)1U;
    }
    /* The search leaves y at the top set bit (1), or 0 when x is 0. */
    t_assert(y <= (t_u32)1U);
    return n - y;
}

/* @tartarus-hot */
t_u32 t_ctz_u32(t_u32 x)
{
    t_u32 n = (t_u32)0U;
    t_u32 y = x;
    t_u32 s = (t_u32)16U;
    t_u32 m = (t_u32)0xFFFFU;
    if (y == (t_u32)0U) {
        return (t_u32)32U;
    }
    while (s != (t_u32)0U) {
        if ((y & m) == (t_u32)0U) {
            n += s;
            y >>= s;
        }
        s >>= (t_u32)1U;
        m >>= s;
    }
    /* x is non-zero here, so the search stops on its lowest set bit. */
    t_assert((y & (t_u32)1U) != (t_u32)0U);
    return n;
}

/* @tartarus-inline */
/* @tartarus-hot */
t_u32 t_popcnt_u32(t_u32 x)
{
    t_u32 y = x - ((x >> (t_u32)1U) & (t_u32)0x55555555UL);
    y = (y & (t_u32)0x33333333UL) + ((y >> (t_u32)2U) & (t_u32)0x33333333UL);
    y = (y + (y >> (t_u32)4U)) & (t_u32)0x0F0F0F0FUL;
    y = y + (y >> (t_u32)8U);
    y = y + (y >> (t_u32)16U);
    return y & (t_u32)0x3FU;
}

/*
 * Non-aliasing promise (CP 6.7). t_ranges_disjoint compares offsets within
 * one caller-known object, never pointers into unrelated objects (Rule 18.3
 * family), and subtracts only the smaller offset from the larger, so no
 * step wraps. An empty range is disjoint from every range.
 */
/* @tartarus-inline */
/* @tartarus-hot */
t_bool t_ranges_disjoint(t_u32 a_off, t_u32 a_len, t_u32 b_off, t_u32 b_len)
{
    t_u32 gap = (a_off <= b_off) ? (b_off - a_off) : (a_off - b_off);
    t_u32 first_len = (a_off <= b_off) ? a_len : b_len;
    t_bool disjoint = T_FALSE;
    if ((a_len == (t_u32)0U) || (b_len == (t_u32)0U) || (first_len <= gap)) {
        disjoint = T_TRUE;
    }
    return disjoint;
}

/*
 * The CP 6.7 demonstration: both pointers carry the restrict annotation,
 * which only export --std c99 --restrict turns into the C99 qualifier (Tier 0
 * source never spells it, Rule 8.14), and the entry assert checks the
 * promise on the offsets. Hot but not @tartarus-inline: it holds a t_assert.
 */
/* @tartarus-hot */
void t_rtmath_vec_add_u32(t_u32 * /* @tartarus-restrict */ dst,
                          const t_u32 * /* @tartarus-restrict */ src,
                          t_u32 dst_off, t_u32 src_off, t_u32 n)
{
    t_u32 i;
    t_assert(t_ranges_disjoint(dst_off, n, src_off, n));
    for (i = (t_u32)0U; i < n; ++i) {
        dst[i] = t_wrap_add_u32(dst[i], src[i]);
    }
}
`

// TRtMathF64C matches core/t_rtmath/t_rtmath_f64.c verbatim (CP 6.11). A
// modular export ships it only when the exported code calls t_f64_sum or
// t_f64_sum_lanes, so other exports carry no floating point.
const TRtMathF64C = `/* @tartarus-file version=` + version.Number + ` schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/*
 * Compensated summation (CP 6.11). The order of every operation is the one
 * documented in t_rtmath.h; change neither without the other. This file is
 * the only floating point in the slice's sources, so a program that never
 * calls t_f64_sum links none (on the DOS lanes, no x87 emulator).
 */

/* The lane width of t_f64_sum (W in t_rtmath.h). */
enum { RTM_SUM_DEFAULT_LANES = 4 };

/* The largest lane width t_f64_sum_lanes accepts. */
enum { RTM_SUM_MAX_LANES = 8 };

/* |v| without libm: -v for negative v, else v (-0.0 and NaN return as is). */
static double rtm_f64_abs(double v)
{
    return (v < 0.0) ? -v : v;
}

/*
 * One Neumaier step: add v into the running sum *s and the exact rounding
 * error of that addition into the compensation *c (step 2 in t_rtmath.h).
 */
static void rtm_neumaier_add(double *s, double *c, double v)
{
    double t = *s + v;
    if (rtm_f64_abs(*s) >= rtm_f64_abs(v)) {
        *c = *c + ((*s - t) + v);
    } else {
        *c = *c + ((v - t) + *s);
    }
    *s = t;
}

/* T_TRUE when lanes is 1, 2, 4 or 8. */
static t_bool rtm_sum_lanes_ok(t_u32 lanes)
{
    return ((lanes == (t_u32)1U) || (lanes == (t_u32)2U) || (lanes == (t_u32)4U) ||
            (lanes == (t_u32)RTM_SUM_MAX_LANES)) ? T_TRUE : T_FALSE;
}

double t_f64_sum_lanes(const double *x, t_u32 n, t_u32 lanes)
{
    double s[RTM_SUM_MAX_LANES];
    double c[RTM_SUM_MAX_LANES];
    double sum = 0.0;
    t_bool ok = rtm_sum_lanes_ok(lanes);

    if ((x == NULL) && (n != (t_u32)0U)) {
        ok = T_FALSE;
    }
    if (ok == T_TRUE) {
        double total_c;
        t_u32 i;
        t_u32 j;

        for (j = (t_u32)0U; j < lanes; ++j) {
            s[j] = 0.0;
            c[j] = 0.0;
        }
        /* Step 2: element i goes to lane i % lanes (lanes is a power of two). */
        for (i = (t_u32)0U; i < n; ++i) {
            j = i & (lanes - (t_u32)1U);
            rtm_neumaier_add(&s[j], &c[j], x[i]);
        }
        /* Step 3: combine the lanes in lane order. */
        sum = s[0];
        total_c = c[0];
        for (j = (t_u32)1U; j < lanes; ++j) {
            rtm_neumaier_add(&sum, &total_c, s[j]);
            total_c = total_c + c[j];
        }
        /* Step 4. */
        sum = sum + total_c;
    }
    t_assert(ok);
    return sum;
}

double t_f64_sum(const double *x, t_u32 n)
{
    return t_f64_sum_lanes(x, n, (t_u32)RTM_SUM_DEFAULT_LANES);
}
`

// ExportSiteRuntime supplies the assertion path for standalone hosted exports.
const ExportSiteRuntime = `#include <signal.h>
#include <stdlib.h>
#if defined(__WATCOMC__)
#include <stdio.h>
#elif defined(_WIN32)
#include <io.h>
#else
#include <unistd.h>
#endif

static long t_rt_write(int fd, const char *text, unsigned long len)
{
#if defined(__WATCOMC__)
    /* Its <io.h> does not compile for 32 bits without the extensions. */
    size_t done = fwrite(text, (size_t)1U, (size_t)len, stderr);
    (void)fd;
    (void)fflush(stderr);
    return (long)done;
#elif defined(_WIN32)
    return (long)_write(fd, text, (unsigned int)len);
#else
    return (long)write(fd, text, (size_t)len);
#endif
}

static void t_rt_trap(void)
{
    (void)raise(SIGILL);
    exit(EXIT_FAILURE);
}

void t_assert_fail(t_u32 site)
{
    char text[] = "TARTARUS_ASSERT site=00000000\n";
    unsigned long off = 0UL;
    unsigned int n;
    for (n = 0U; n < 8U; ++n) {
        unsigned int shift = (7U - n) * 4U;
        text[21U + n] = "0123456789abcdef"[(site >> shift) & (t_u32)15U];
    }
    while (off < (unsigned long)sizeof(text) - 1UL) {
        long count = t_rt_write(2, &text[off], (unsigned long)sizeof(text) - 1UL - off);
        if (count <= 0L) {
            break;
        }
        off += (unsigned long)count;
    }
    t_rt_trap();
}

void t_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail(0U);
    }
}

void t_hot_assert(t_bool ok)
{
    if (!ok) {
        t_assert_fail(0U);
    }
}
`

// TartarusRuntimeCBase is the non-sync runtime implementation for modular non-concurrent exports.
const TartarusRuntimeCBase = `#include <stdio.h>
#include <stdlib.h>

#include "tartarus.h"

static struct t_linux_scratch_s { t_u8 bytes[64]; t_u8 taken; } g_linux_scratch;

void t_secure_zero(void *ptr, size_t len)
{
    volatile unsigned char *p;
    size_t i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((ptr != NULL) || (len == 0U));
    if (ptr == NULL) {
        return;
    }
    /* SAFETY: ptr is non-NULL and owns len bytes; volatile keeps the stores. */
    p = (volatile unsigned char *)ptr;
    for (i = 0U; i < len; ++i) {
        p[i] = 0U;
    }
}

/*
 * Zero n_words whole words at p (CP 6.9). Every store goes through the
 * volatile-qualified p, so the compiler must keep each one: no dead-store
 * elimination and no memset call. This is the one volatile access to ordinary
 * data in the runtime, kept here on purpose (secrets are wiped word by word).
 */
void t_secure_zero_u32(volatile t_u32 *p, t_u32 n_words)
{
    t_u32 i;

    /* A NULL buffer is only valid when there is nothing to zero. */
    t_assert((p != NULL) || (n_words == 0U));
    if (p == NULL) {
        return;
    }
    for (i = 0U; i < n_words; ++i) {
        p[i] = 0U;
    }
}

void t_emit_u32(const char *tag, t_u32 val)
{
    const char *safe_tag = (tag != NULL) ? tag : "anon";
    (void)printf("T_DIFF:%s=%lu\n", safe_tag, (unsigned long)val);
    (void)fflush(stdout);
}

void t_emit_i32(const char *tag, t_i32 val)
{
    const char *safe_tag = (tag != NULL) ? tag : "anon";
    (void)printf("T_DIFF:%s=%ld\n", safe_tag, (long)val);
    (void)fflush(stdout);
}

/* CP 6.10: the bit pattern of v as 16 hex digits, most significant first,
 * read through an unsigned char view with a run-time byte-order probe;
 * "nan" for every NaN (Q35). Same rules as include/tartarus_rt_f64.c. */
void t_emit_f64_bits(const char *tag, double v)
{
    const char *safe_tag = (tag != NULL) ? tag : "anon";
    /* SAFETY: read-only byte view of v's object representation. */
    const unsigned char *src = (const unsigned char *)&v;
    t_u32 probe = (t_u32)0x01020304UL;
    /* SAFETY: read-only byte view of probe; only order[0] is read. */
    const unsigned char *order = (const unsigned char *)&probe;
    unsigned char le[8];
    char hex[17];
    unsigned int frac;
    unsigned int i;
    for (i = 0U; i < 8U; ++i) {
        le[i] = src[(order[0] == 4U) ? i : (7U - i)];
    }
    frac = (unsigned int)le[6] & 0x0FU;
    for (i = 0U; i < 6U; ++i) {
        frac |= (unsigned int)le[i];
    }
    if (((le[7] & 0x7FU) == 0x7FU) && ((le[6] & 0xF0U) == 0xF0U) && (frac != 0U)) {
        (void)printf("T_DIFF:%s=nan\n", safe_tag);
    } else {
        for (i = 0U; i < 8U; ++i) {
            hex[2U * i] = "0123456789abcdef"[(le[7U - i] >> 4U) & 15U];
            hex[(2U * i) + 1U] = "0123456789abcdef"[le[7U - i] & 15U];
        }
        hex[16] = '\0';
        (void)printf("T_DIFF:%s=%s\n", safe_tag, hex);
    }
    (void)fflush(stdout);
}

t_u32 t_nondet_u32(void)
{
    return 0U;
}

t_u8 t_nondet_u8(void)
{
    return 0U;
}

t_u8 *t_canary_scratch(void)
{
    t_u8 *scratch = (g_linux_scratch.taken == 0U) ? g_linux_scratch.bytes : NULL;
    g_linux_scratch.taken = 1U;
    return scratch;
}
`

// TartarusArchH ships the architecture hook contract beside the lane types.
const TartarusArchH = `#ifndef TARTARUS_ARCH_H
#define TARTARUS_ARCH_H

#include "tartarus.h"

/* The target HAL supplies these hooks (tests supply a mock). Save disables
 * local interrupts and returns the previous mask. Restore in LIFO order.
 * Relax hints to the CPU while waiting and must leave the mask intact. */
t_u32 t_arch_irq_disable_save(void);
void t_arch_irq_restore(t_u32 state);
void t_arch_cpu_relax(void);

#endif
`
