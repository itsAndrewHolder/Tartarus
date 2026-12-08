/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/* t_assert_fail and the runtime line printer, shared by every lane (CP 3.5,
 * Q39): no stdio, no string.h, no heap, no globals. Output goes through
 * t_rt_write and the program ends on t_rt_trap (isolated assembly per lane).
 * The marker format is a contract (CP 2.2, docs/runtime-markers.md); CP 5.7
 * extends this printer with the site marker. Everything here is on the
 * assert path, so nothing here may use T_ASSERT (it would recurse): each
 * function stays within the 10-line assert-density budget instead. */
#include <stddef.h>

#include "tartarus.h"
#include "tartarus_rt_asm.h"

#define T_RT_LINE_MAX 512UL
/* A name (file or tag) stops 64 bytes short of the end, so ":<line>: "
 * always fits and the host parser can still locate a truncated marker. */
#define T_RT_NAME_END (T_RT_LINE_MAX - 64UL)
/* The last index text may use: the final '\n' goes in the slot after it. */
#define T_RT_TEXT_END (T_RT_LINE_MAX - 1UL)
#define T_RT_ULONG_DIGITS 20UL
#define T_RT_WRITE_TRIES 64U

/* Copies s into buf from pos on, stopping before index end (at most
 * T_RT_LINE_MAX - 1, which leaves room for the final '\n'). */
static unsigned long t_rt_put_str(char *buf, unsigned long pos, const char *s, unsigned long end)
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

/* Copies a head or name, which stops early so ":<line>: " always fits. */
static unsigned long t_rt_put_name(char *buf, unsigned long pos, const char *s)
{
    return t_rt_put_str(buf, pos, s, T_RT_NAME_END);
}

/* Writes the decimal digits of v right-aligned into digits[0..19] (the
 * caller terminates digits[20]); returns the index of the first digit. */
static unsigned long t_rt_digits(char *digits, unsigned long v)
{
    unsigned long n = T_RT_ULONG_DIGITS;
    unsigned long x = v;
    do {
        --n;
        digits[n] = "0123456789"[x % 10UL];
        x /= 10UL;
    } while ((x != 0UL) && (n > 0UL));
    return n;
}

/* Appends v in decimal into buf from pos on, leaving room for the final '\n'. */
static unsigned long t_rt_put_ulong(char *buf, unsigned long pos, unsigned long v)
{
    char digits[T_RT_ULONG_DIGITS + 1UL];
    unsigned long first;
    digits[T_RT_ULONG_DIGITS] = '\0';
    first = t_rt_digits(digits, v);
    return t_rt_put_str(buf, pos, &digits[first], T_RT_TEXT_END);
}

/* Writes len bytes of text to fd; partial writes continue, and an error or a
 * zero write uses up one of at most 64 tries. */
static void t_rt_write_all(int fd, const char *text, unsigned long len)
{
    unsigned long off = 0UL;
    unsigned int tries = 0U;
    while ((off < len) && (tries < T_RT_WRITE_TRIES)) {
        long w = t_rt_write(fd, &text[off], len - off);
        off += (w > 0L) ? (unsigned long)w : 0UL;
        ++tries;
    }
}

void t_rt_report_site(const char *marker, t_u32 site)
{
    char text[32];
    unsigned long len = t_rt_put_str(text, 0UL, marker, 23UL);
    unsigned int n;
    for (n = 8U; n > 0U; --n) {
        unsigned int shift = (n - 1U) * 4U;
        text[len] = "0123456789abcdef"[(site >> shift) & (t_u32)15U];
        ++len;
    }
    text[len] = '\n';
    t_rt_write_all(2, text, len + 1UL);
    t_rt_trap();
}

void t_rt_print_line(int fd, const char *head, const char *name, const char *sep,
                     unsigned long value, const char *tail)
{
    char text[T_RT_LINE_MAX];
    unsigned long len = t_rt_put_name(text, t_rt_put_name(text, 0UL, head), name);
    len = t_rt_put_ulong(text, t_rt_put_str(text, len, sep, T_RT_TEXT_END), value);
    if (tail != NULL) {
        len = t_rt_put_str(text, t_rt_put_str(text, len, ": ", T_RT_TEXT_END), tail, T_RT_TEXT_END);
    }
    text[len] = '\n';
    t_rt_write_all(fd, text, len + 1UL);
}

void t_assert_fail(const char *file, unsigned long line, const char *expr)
{
    t_rt_print_line(2, "TARTARUS_ASSERT_FAIL: ", (file != NULL) ? file : "<unknown>",
                    ":", line, (expr != NULL) ? expr : "<unknown>");
    t_rt_trap();
}
