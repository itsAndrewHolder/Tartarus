/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * t_emit_f64_bits (CP 6.10): the one definition on every lane. It lives
 * apart from the lane runtimes because Open Watcom pulls its x87 emulator
 * and math library into any object that has a double (about 20 KB on
 * dos16): every lane links this file only when a slice calls
 * t_emit_f64_bits, so other programs pay nothing. Output goes through
 * t_rt_write.
 */
#include "tartarus.h"
#include "tartarus_rt_asm.h"

/* A double is 8 bytes on every lane (Dir 1.1 profile). */
enum { T_F64_BYTES = 8 };
/* The line buffer, the tag limit (so "=" and 16 digits always fit) and the
 * bounded number of t_rt_write calls, as for t_rt_print_line. */
enum { T_F64_LINE_MAX = 512 };
enum { T_F64_TAG_END = T_F64_LINE_MAX - 64 };
enum { T_F64_WRITE_TRIES = 64 };

/* Copies the object representation of v into le[0..7], least significant
 * byte first. The bytes are read through an unsigned char view, which may
 * access any object (no union, and no cast to a non-character pointer). The
 * lane's byte order is probed at run time from a known t_u32 pattern and is
 * assumed to be the double's (true on every lane: x86 and SPARC store both
 * in one order). */
static void t_f64_le_bytes(t_u8 *le, double v)
{
    /* SAFETY: read-only byte view of v's 8-byte object representation;
     * unsigned char may access any object (C90 6.3), no type punning. */
    const unsigned char *src = (const unsigned char *)&v;
    t_u32 probe = (t_u32)0x01020304UL;
    /* SAFETY: read-only byte view of probe; only order[0] is read. */
    const unsigned char *order = (const unsigned char *)&probe;
    unsigned int i;
    t_assert((order[0] == 4U) || (order[0] == 1U));
    for (i = 0U; i < (unsigned int)T_F64_BYTES; ++i) {
        unsigned int from = (order[0] == 4U) ? i : (((unsigned int)T_F64_BYTES - 1U) - i);
        le[i] = src[from];
    }
}

/* T_TRUE when the little-endian bytes hold a NaN: all exponent bits set and
 * a non-zero fraction (an infinity has a zero fraction). */
static t_bool t_f64_is_nan(const t_u8 *le)
{
    t_bool exp_all = (((le[7] & 0x7FU) == 0x7FU) && ((le[6] & 0xF0U) == 0xF0U)) ? T_TRUE : T_FALSE;
    unsigned int frac = (unsigned int)le[6] & 0x0FU;
    unsigned int i;
    for (i = 0U; i < 6U; ++i) {
        frac |= (unsigned int)le[i];
    }
    return ((exp_all == T_TRUE) && (frac != 0U)) ? T_TRUE : T_FALSE;
}

/* Copies s into buf from pos on, stopping before index end. */
static unsigned long t_f64_put_str(char *buf, unsigned long pos, const char *s, unsigned long end)
{
    unsigned long i = pos;
    const char *p = s;
    while ((*p != '\0') && (i < end)) {
        buf[i] = *p;
        ++i;
        ++p;
    }
    return i;
}

/* Appends the bit pattern of v as 16 lowercase hex digits, most significant
 * first, or "nan" for every NaN (Q35: payloads differ by lane and are never
 * printed). pos is at most T_F64_TAG_END + 1, so the digits and the final
 * '\n' always fit. */
static unsigned long t_f64_put_bits(char *buf, unsigned long pos, double v)
{
    t_u8 le[T_F64_BYTES];
    unsigned long len = pos;
    unsigned int n;
    t_assert(pos <= ((unsigned long)T_F64_TAG_END + 1UL));
    if (sizeof(double) != (size_t)T_F64_BYTES) {
        t_assert(T_FALSE);
        return t_f64_put_str(buf, len, "nan", (unsigned long)T_F64_LINE_MAX - 1UL);
    }
    t_f64_le_bytes(le, v);
    if (t_f64_is_nan(le) == T_TRUE) {
        return t_f64_put_str(buf, len, "nan", (unsigned long)T_F64_LINE_MAX - 1UL);
    }
    for (n = (unsigned int)T_F64_BYTES; n > 0U; --n) {
        buf[len] = "0123456789abcdef"[(le[n - 1U] >> 4U) & 15U];
        buf[len + 1UL] = "0123456789abcdef"[le[n - 1U] & 15U];
        len += 2UL;
    }
    return len;
}

void t_emit_f64_bits(const char *tag, double v)
{
    char text[T_F64_LINE_MAX];
    unsigned long len = t_f64_put_str(text, 0UL, "T_DIFF:", (unsigned long)T_F64_TAG_END);
    unsigned long off = 0UL;
    unsigned int tries = 0U;
    len = t_f64_put_str(text, len, (tag != NULL) ? tag : "anon", (unsigned long)T_F64_TAG_END);
    text[len] = '=';
    len = t_f64_put_bits(text, len + 1UL, v);
    /* The tag stops at T_F64_TAG_END, so the line and its '\n' fit. */
    t_assert(len < (unsigned long)T_F64_LINE_MAX);
    text[len] = '\n';
    ++len;
    /* Partial writes continue; an error or a zero write uses up one try. */
    while ((off < len) && (tries < (unsigned int)T_F64_WRITE_TRIES)) {
        long w = t_rt_write(1, &text[off], len - off);
        off += (w > 0L) ? (unsigned long)w : 0UL;
        ++tries;
    }
}
