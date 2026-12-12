/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_policy.h"
#include "t_os.h"

static t_mutex_t policy_lock;
static t_paging_state_t policy = T_PAGE_POLICY_RESIDENT_ONLY;

static void remember(t_paging_state_t state)
{
    t_mutex_lock(&policy_lock);
    policy = state;
    t_mutex_unlock(&policy_lock);
}

t_page_status_t t_page_policy_init(void)
{
    t_page_status_t st = T_PAGE_BACKEND_FAULT;

    if (t_mutex_init(&policy_lock) == 0) {
        remember(T_PAGE_POLICY_RESIDENT_ONLY);
        st = T_PAGE_OK;
    }
    return st;
}

void t_page_policy_destroy(void)
{
    t_mutex_destroy(&policy_lock);
}

static t_bool round_trip(const t_os_t *os, t_os_fd_t fd)
{
    static const t_u8 marker[1] = { 0U };
    t_u32 done = 0U;
    t_bool ok = T_FALSE;

    if (t_os_write(os, fd, marker, 1U, &done) == T_OS_OK) {
        if (done == 1U) {
            t_u32 pos = 0U;
            t_os_status_t st = t_os_seek(os, fd, 0, T_OS_SEEK_SET, &pos);
            if (st == T_OS_OK) {
                t_u8 byte[1] = { 91U };
                st = t_os_read(os, fd, byte, 1U, &done);
                t_assert((done <= 1U) ? T_TRUE : T_FALSE);
                if ((st == T_OS_OK) && (done == 1U) && (byte[0] == marker[0])) {
                    ok = T_TRUE;
                }
            }
        }
    }
    return ok;
}

static t_paging_state_t probe_file(void)
{
    t_os_t os;
    t_os_fd_t fd = 0U;
    t_paging_state_t state = T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY;

    if (t_os_init(&os) == T_OS_OK) {
        if (t_os_temp_open(&os, &fd) == T_OS_OK) {
            t_bool ok = round_trip(&os, fd);
            t_assert((fd > (t_os_fd_t)T_OS_STDERR) ? T_TRUE : T_FALSE);
            if ((t_os_close(&os, fd) == T_OS_OK) && (ok == T_TRUE)) {
                state = T_PAGE_POLICY_SPILL_ALLOWED;
            }
        }
    }
    return state;
}

static void policy_trace(t_paging_state_t state)
{
    static const t_u8 resident[] = "T_PAGING:state=RESIDENT_ONLY\n";
    static const t_u8 allowed[] = "T_PAGING:state=SPILL_ALLOWED\n";
    static const t_u8 degraded[] = "T_PAGING:state=DEGRADED_RESIDENT_ONLY\n";
    t_os_t os;
    const t_u8 *line = resident;
    t_u32 n = (t_u32)sizeof(resident) - 1U;
    t_u32 done = 0U;

    if (state == T_PAGE_POLICY_SPILL_ALLOWED) {
        line = allowed;
        n = (t_u32)sizeof(allowed) - 1U;
    } else if (state == T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY) {
        line = degraded;
        n = (t_u32)sizeof(degraded) - 1U;
    } else {
        t_assert((state == T_PAGE_POLICY_RESIDENT_ONLY) ? T_TRUE : T_FALSE);
    }
    if (t_os_init(&os) == T_OS_OK) {
        (void)t_os_write(&os, (t_os_fd_t)T_OS_STDOUT, line, n, &done);
    }
}

t_page_status_t t_page_policy_flags(t_paging_state_t *out, t_u32 flags)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if ((out != NULL) && (flags <= (t_u32)T_PAGE_SECRET)) {
        *out = T_PAGE_POLICY_RESIDENT_ONLY;
        if (flags == 0U) {
            if ((t_page_lane()->hosted == T_TRUE) && (t_os_backend() == T_OS_BACKEND_POSIX)) {
                *out = probe_file();
            }
            remember(*out);
            policy_trace(*out);
        }
        t_assert(((flags == 0U) || (*out == T_PAGE_POLICY_RESIDENT_ONLY)) ? T_TRUE : T_FALSE);
        st = T_PAGE_OK;
    }
    return st;
}

t_page_status_t t_page_policy_probe(t_paging_state_t *out)
{
    return t_page_policy_flags(out, 0U);
}

t_paging_state_t t_page_policy_state(void)
{
    t_paging_state_t state;

    t_mutex_lock(&policy_lock);
    state = policy;
    t_mutex_unlock(&policy_lock);
    return state;
}

void t_page_policy_degrade(void)
{
    remember(T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY);
    policy_trace(T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY);
}
