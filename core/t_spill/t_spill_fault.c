/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_spill_fault.h"

/* Test-only (CP 7.19): see t_spill_fault.h. Single-threaded workloads only. */

enum { FAULT_OPS = 3, FAULT_NAME_MAX = 32, KINDS = 5, NTH_DIGITS = 6 };

static t_spill_fault_t armed_plan;
static t_bool armed = T_FALSE;
static t_bool sticky = T_FALSE;
static t_bool pending = T_FALSE;
static t_u32 calls[FAULT_OPS];
static t_u32 hits;

static t_spill_fault_op_t kind_op(t_spill_fault_kind_t kind)
{
    t_spill_fault_op_t op = T_SPILL_FAULT_OP_WRITE;

    if (kind == T_SPILL_FAULT_OPEN_FAIL) {
        op = T_SPILL_FAULT_OP_OPEN;
    } else if (kind == T_SPILL_FAULT_READ_FAIL) {
        op = T_SPILL_FAULT_OP_READ;
    } else {
        t_assert((kind <= T_SPILL_FAULT_DISK_FULL) ? T_TRUE : T_FALSE);
    }
    return op;
}

t_bool t_spill_fault_arm(const t_spill_fault_t *plan, t_bool permanent)
{
    t_bool ok = T_FALSE;
    t_u32 i;

    if ((plan != NULL) && (plan->nth > 0U) && (plan->kind <= T_SPILL_FAULT_DISK_FULL)) {
        if (kind_op(plan->kind) == plan->op) {
            armed_plan = *plan;
            armed = T_TRUE;
            sticky = permanent;
            pending = T_FALSE;
            hits = 0U;
            for (i = 0U; i < (t_u32)FAULT_OPS; ++i) {
                calls[i] = 0U;
            }
            ok = T_TRUE;
        }
    }
    return ok;
}

void t_spill_fault_disarm(void)
{
    armed = T_FALSE;
    pending = T_FALSE;
}

t_u32 t_spill_fault_hits(void)
{
    return hits;
}

/* Count one call of op; T_TRUE when the armed plan fails it. */
static t_bool fires(t_spill_fault_op_t op)
{
    t_bool fire = T_FALSE;
    t_u32 i = (t_u32)op;

    t_assert((i < (t_u32)FAULT_OPS) ? T_TRUE : T_FALSE);
    if (calls[i] < (t_u32)0xFFFFFFFFUL) {
        ++calls[i];
    }
    if ((armed == T_TRUE) && (armed_plan.op == op)) {
        if ((calls[i] == armed_plan.nth) || ((sticky == T_TRUE) && (calls[i] > armed_plan.nth))) {
            fire = T_TRUE;
            if (hits < (t_u32)0xFFFFFFFFUL) {
                ++hits;
            }
        }
    }
    return fire;
}

t_os_status_t t_spill_fault_temp_open(t_os_t *os, t_os_fd_t *fd)
{
    t_os_status_t st = T_OS_ERR_IO;

    if (fires(T_SPILL_FAULT_OP_OPEN) == T_FALSE) {
        st = t_os_temp_open(os, fd);
    }
    return st;
}

t_os_status_t t_spill_fault_read(const t_os_t *os, t_os_fd_t fd, t_u8 *buf, t_u32 n, t_u32 *done)
{
    t_os_status_t st = T_OS_ERR_IO;
    t_bool fire = T_FALSE;

    if (fd > (t_os_fd_t)T_OS_STDERR) {
        fire = fires(T_SPILL_FAULT_OP_READ);
    }
    if (fire == T_FALSE) {
        st = t_os_read(os, fd, buf, n, done);
    } else if (done != NULL) {
        *done = 0U;
    } else {
        st = T_OS_ERR_IO;
    }
    return st;
}

/* How many of n bytes the armed write fault lets through. */
static t_u32 write_keep(t_u32 n)
{
    t_u32 keep = n;

    if (armed_plan.kind == T_SPILL_FAULT_SHORT_WRITE) {
        keep = (n > 0U) ? 1U : 0U;
    } else {
        t_assert((armed_plan.kind == T_SPILL_FAULT_DISK_FULL) ? T_TRUE : T_FALSE);
        keep = n / 2U;
        pending = T_TRUE;
    }
    return keep;
}

t_os_status_t t_spill_fault_write(const t_os_t *os, t_os_fd_t fd, const t_u8 *buf, t_u32 n,
                                  t_u32 *done)
{
    t_os_status_t st = T_OS_ERR_IO;
    t_bool fail = T_FALSE;
    t_u32 keep = n;

    if (fd > (t_os_fd_t)T_OS_STDERR) {
        if (pending == T_TRUE) {
            /* The write after a disk-full one fails: count it as a hit. */
            pending = T_FALSE;
            fail = T_TRUE;
            if (calls[T_SPILL_FAULT_OP_WRITE] < (t_u32)0xFFFFFFFFUL) {
                ++calls[T_SPILL_FAULT_OP_WRITE];
            }
            if (hits < (t_u32)0xFFFFFFFFUL) {
                ++hits;
            }
        } else if (fires(T_SPILL_FAULT_OP_WRITE) == T_TRUE) {
            if (armed_plan.kind == T_SPILL_FAULT_WRITE_FAIL) {
                fail = T_TRUE;
            } else {
                keep = write_keep(n);
            }
        } else {
            keep = n;
        }
    }
    if (fail == T_FALSE) {
        st = t_os_write(os, fd, buf, keep, done);
    } else if (done != NULL) {
        *done = 0U;
    } else {
        st = T_OS_ERR_IO;
    }
    return st;
}

/* T_TRUE when the two strings are equal and shorter than FAULT_NAME_MAX. */
static t_bool same(const char *a, const char *b)
{
    t_u32 i = 0U;
    t_bool eq = T_FALSE;

    while ((i < (t_u32)FAULT_NAME_MAX) && (a[i] != '\0') && (a[i] == b[i])) {
        ++i;
    }
    if ((i < (t_u32)FAULT_NAME_MAX) && (a[i] == b[i])) {
        eq = T_TRUE;
    }
    return eq;
}

/* Parse 1..999999 in decimal. */
static t_bool parse_nth(const char *s, t_u32 *out)
{
    t_u32 v = 0U;
    t_u32 i = 0U;
    t_bool ok = (s[0] != '\0') ? T_TRUE : T_FALSE;

    while ((ok == T_TRUE) && (i < (t_u32)NTH_DIGITS) && (s[i] != '\0')) {
        if ((s[i] < '0') || (s[i] > '9')) {
            ok = T_FALSE;
        } else {
            v = (v * 10U) + ((t_u32)s[i] - (t_u32)'0');
            ++i;
        }
    }
    if ((ok == T_TRUE) && ((s[i] != '\0') || (v == 0U))) {
        ok = T_FALSE;
    }
    if (ok == T_TRUE) {
        *out = v;
    }
    return ok;
}

t_bool t_spill_fault_parse(const char *kind, const char *nth, const char *mode,
                           t_spill_fault_t *plan, t_bool *permanent)
{
    static const char *const names[KINDS] = {
        "open-fail", "read-fail", "write-fail", "short-write", "disk-full"
    };
    static const t_spill_fault_kind_t kinds[KINDS] = {
        T_SPILL_FAULT_OPEN_FAIL, T_SPILL_FAULT_READ_FAIL, T_SPILL_FAULT_WRITE_FAIL,
        T_SPILL_FAULT_SHORT_WRITE, T_SPILL_FAULT_DISK_FULL
    };
    t_bool ok = T_FALSE;
    t_bool sticky_mode = T_FALSE;
    t_u32 found = (t_u32)KINDS;
    t_u32 i;
    t_u32 n = 0U;

    if ((kind != NULL) && (nth != NULL) && (mode != NULL) && (plan != NULL) &&
        (permanent != NULL)) {
        for (i = 0U; i < (t_u32)KINDS; ++i) {
            if (same(kind, names[i]) == T_TRUE) {
                found = i;
            }
        }
        if (same(mode, "permanent") == T_TRUE) {
            sticky_mode = T_TRUE;
            ok = T_TRUE;
        } else {
            ok = same(mode, "transient");
        }
        if ((ok == T_TRUE) && (found < (t_u32)KINDS)) {
            ok = parse_nth(nth, &n);
        } else {
            ok = T_FALSE;
        }
        if (ok == T_TRUE) {
            plan->kind = kinds[found];
            plan->op = kind_op(kinds[found]);
            plan->nth = n;
            *permanent = sticky_mode;
        }
    }
    return ok;
}

void t_spill_fault_note(const char *tag, t_u32 value)
{
    static const t_u8 head[8] = {
        (t_u8)'T', (t_u8)'_', (t_u8)'S', (t_u8)'P', (t_u8)'I', (t_u8)'L', (t_u8)'L', (t_u8)':'
    };
    t_u8 line[64];
    t_u8 digits[10];
    t_u32 len = 0U;
    t_u32 nd = 0U;
    t_u32 v = value;
    t_u32 i;
    t_u32 done = 0U;
    t_os_t os;

    for (i = 0U; i < 8U; ++i) {
        line[len] = head[i];
        ++len;
    }
    for (i = 0U; (i < (t_u32)FAULT_NAME_MAX) && (tag[i] != '\0'); ++i) {
        line[len] = (t_u8)tag[i];
        ++len;
    }
    line[len] = (t_u8)'=';
    ++len;
    do {
        digits[nd] = (t_u8)((t_u32)'0' + (v % 10U));
        ++nd;
        v /= 10U;
    } while ((v > 0U) && (nd < 10U));
    while (nd > 0U) {
        --nd;
        line[len] = digits[nd];
        ++len;
    }
    line[len] = (t_u8)'\n';
    ++len;
    if (t_os_init(&os) == T_OS_OK) {
        (void)t_os_write(&os, (t_os_fd_t)T_OS_STDOUT, line, len, &done);
    }
}
