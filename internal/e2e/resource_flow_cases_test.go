package e2e

// More of what a user's own header can declare: a structure with a handle in
// it, acquirers of which one need not be given back, two results that mean
// success, a function that wraps another one.
const resourceFlowMoreHeader = `typedef struct { file_t fd; } holder_t;
typedef struct { int *p; } keep_t;
extern void consume(const int *p);
/* @tartarus-resource acquire=o_get,o_peek release=o_put key=h optional=o_peek ok=RES_OK */
extern res_t o_get(pool_t *p, unsigned int h, const int **rec);
extern res_t o_peek(pool_t *p, unsigned int h, const int **rec);
extern res_t o_put(pool_t *p, unsigned int h);
typedef enum { OK1 = 0, OK2 = 1, BAD1 = 2 } st_t;
/* @tartarus-resource acquire=s_open release=s_close ok=OK1,OK2 */
extern st_t s_open(int name, file_t *out);
extern st_t s_close(file_t f);
/* @tartarus-resource acquire=wrap_open release=f_close ok=RES_OK */
extern res_t wrap_open(file_t *out);
/* One type, written in two ways. */
typedef unsigned int u32_t;
/* @tartarus-resource acquire=sp_open release=sp_close ok=RES_OK */
extern res_t sp_open(int n, u32_t *out);
extern res_t sp_close(unsigned int f);
`

// The ways in which right code can look like a leak, and a leak like right
// code: a status that is copied or stored as a condition, a switch, a handle
// inside a structure, a helper that does a part of the work (CP 9.16).
const resourceFlowMore = `#include "res.h"
static lock_t gate;
res_t copy_status(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    res_t s = r;
    if (s != RES_OK) { return s; }
    r = f_write(f, v);
    return f_close(f);
}
res_t bool_status(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    int failed = (r != RES_OK);
    if (failed) { return r; }
    return f_close(f);
}
res_t switch_status(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    switch (r) {
    case RES_OK:
        r = f_close(f);
        break;
    default:
        return r;
    }
    return r;
}
res_t switch_leak(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f); /*@leak*/
    switch (r) {
    case RES_OK:
        break;
    default:
        r = RES_BAD;
        break;
    }
    return r;
}
res_t struct_copy(void) {
    holder_t a;
    holder_t b;
    res_t r = f_open(1, &a.fd);
    if (r != RES_OK) { return r; }
    b = a;
    return f_close(b.fd);
}
res_t arr_leak(int n) {
    file_t all[2] = { 0U, 0U };
    res_t r = f_open(1, &all[0]); /*@leak*/
    if (r != RES_OK) { return r; }
    if (n > 0) { r = f_close(all[0]); }
    return r;
}
static res_t close_if(file_t f, int yes) {
    if (yes) { return f_close(f); }
    return RES_OK;
}
res_t helper_conditional(int v, int yes) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_write(f, v);
    (void)close_if(f, yes);
    return r;
}
static res_t open_in_box(box_t *b) { return f_open(1, &b->log); }
res_t caller_box_leak(int v) {
    box_t b;
    res_t r = open_in_box(&b); /*@leak*/
    if (r != RES_OK) { return r; }
    return f_write(b.log, v);
}
res_t caller_box_ok(int v) {
    box_t b;
    res_t r = open_in_box(&b);
    if (r != RES_OK) { return r; }
    (void)f_write(b.log, v);
    return f_close(b.log);
}
static void cleanup(void) { (void)f_end(); }
res_t via_cleanup(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_write(f, v);
    cleanup();
    return r;
}
res_t wrap_open(file_t *out) {
    l_lock(&gate); /*@leak*/
    if (f_open(1, out) != RES_OK) {
        l_unlock(&gate);
        return RES_BAD;
    }
    return RES_OK;
}
int leak_fd_zero(void) {
    int d = d_open(1); /*@leak*/
    if (d < 0) { return -1; }
    if (d == 0) { return 0; }
    return d_close(d);
}
int minus_one(void) {
    int d = d_open(1);
    if (d == -1) { return -1; }
    return d_close(d);
}
int cond_leak(int v) {
    int *m = (v > 0)
                 ? m_new(1)  /*@leak*/
                 : m_new(2); /*@leak*/
    if (m == 0) { return -1; }
    *m = 3;
    return 0;
}
int cond_ok(int v) {
    int *m = (v > 0) ? m_new(1) : m_new(2);
    if (m == 0) { return -1; }
    m_free(m);
    return 0;
}
void arg_leak(int n) {
    consume(m_new(n)); /*@leak*/
}
typedef res_t (*close_fn_t)(file_t);
static close_fn_t const closer = f_close;
res_t close_via_ptr(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_write(f, v);
    return closer(f);
}
int key_copy(pool_t *p, unsigned int h) {
    const int *rec = 0;
    unsigned int k = h;
    int v = 0;
    if (p_get(p, h, &rec) != RES_OK) { return 0; }
    v = *rec;
    (void)p_put(p, k);
    return v;
}
static void take_gate(void) { l_lock(&gate); }
static void drop_gate(void) { l_unlock(&gate); }
void globals_ok(void) {
    take_gate();
    drop_gate();
}
int after_arith(pool_t *p, unsigned int h, int *out) {
    const int *rec = 0;
    res_t r = p_get(p, h, &rec);
    if (r != RES_OK) { return -1; }
    (void)p_put(p, h);
    *out = *(rec + 1); /*@after*/
    return 0;
}
static res_t open_use_close(file_t *out, int v) {
    res_t r = f_open(1, out);
    if (r != RES_OK) { return r; }
    r = f_write(*out, v);
    (void)f_close(*out);
    return r;
}
res_t call_closed_helper(int v) {
    file_t f = 0U;
    res_t r = open_use_close(&f, v);
    return r;
}
res_t alias_param(file_t *slot) {
    file_t *p = slot;
    res_t r = f_open(1, p);
    if (r != RES_OK) { return r; }
    return f_close(*slot);
}
static int pin_walk(pool_t *p, unsigned int h, int n) {
    const int *rec = 0;
    int v;
    (void)p_get(p, h, &rec);
    v = *rec;
    if (n > 0) { v += pin_walk(p, h, n - 1); }
    (void)p_put(p, h);
    return v;
}
int walk_it(pool_t *p) { return pin_walk(p, 1U, 3); }
st_t multi_ok(file_t *out) {
    file_t f = 0U;
    st_t r = s_open(1, &f);
    if ((r != OK1) && (r != OK2)) {
        return BAD1;
    }
    *out = f;
    return r;
}
res_t after_end(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_end();
    if (r != RES_OK) { return r; }
    r = f_write(f, v); /*@after*/
    return r;
}
static void sure_close(file_t f) {
    res_t r = f_close(f);
    if (r != RES_OK) { stop(); }
}
static void soft_close(file_t f) {
    res_t r = f_close(f);
    look(&f);
    (void)((r == RES_OK) ? YES : NO);
}
res_t closes_by_helpers(int v) {
    file_t f = 0U;
    file_t g = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_open(2, &g);
    if (r == RES_OK) {
        r = f_write(g, v);
        soft_close(g);
    }
    sure_close(f);
    return r;
}
res_t twice_optional(pool_t *p, unsigned int h) {
    const int *rec = 0;
    res_t r = o_get(p, h, &rec);
    if (r != RES_OK) { return r; }
    r = o_put(p, h);
    (void)o_put(p, h); /*@twice*/
    return r;
}
res_t peek_often(pool_t *p, unsigned int h) {
    const int *rec = 0;
    res_t r = o_peek(p, h, &rec);
    if (r != RES_OK) { return r; }
    r = o_put(p, h);
    return r;
}
static res_t finish_file(file_t f, int v) {
    res_t r = f_write(f, v);
    if (r != RES_OK) { return r; }
    return f_close(f);
}
res_t helper_forgets(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f); /*@leak*/
    if (r != RES_OK) { return r; }
    return finish_file(f, v);
}
res_t helper_forgets_caller_knows(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = finish_file(f, v);
    if (r != RES_OK) { (void)f_close(f); }
    return r;
}
static res_t guarded_finish(box_t *b, int v) {
    res_t r;
    if (b == 0) { return RES_BAD; }
    r = f_write(b->log, v);
    if (r != RES_OK) { return r; }
    return f_close(b->log);
}
res_t helper_guard_forgets(int v) {
    box_t b;
    res_t r = f_open(1, &b.log); /*@leak*/
    if (r != RES_OK) { return r; }
    return guarded_finish(&b, v);
}
static void close_if_open(box_t *b, int opened) { if (opened) { (void)f_close(b->log); } }
res_t cleanup_ok(int v) {
    box_t b;
    int opened = 0;
    res_t r = f_open(1, &b.log);
    if (r == RES_OK) {
        opened = 1;
        r = f_write(b.log, v);
    }
    close_if_open(&b, opened);
    return r;
}
res_t bool_call(int v) {
    file_t f = 0U;
    int ok = (f_open(1, &f) == RES_OK);
    if (!ok) { return RES_BAD; }
    (void)f_write(f, v);
    return f_close(f);
}
res_t both(int v) {
    file_t f = 0U;
    file_t g = 0U;
    int ok = f_open(1, &f) == RES_OK && /*@leak*/
             f_open(2, &g) == RES_OK;
    if (ok) {
        (void)f_write(f, v);
        (void)f_close(f);
        (void)f_close(g);
        return RES_OK;
    }
    return RES_BAD;
}
res_t both_leak(int v) {
    file_t f = 0U;
    file_t g = 0U;
    res_t r = f_open(1, &f);
    int ok = r == RES_OK;
    if (!ok) { return r; }
    ok = f_open(2, &g) == RES_OK; /*@leak*/
    if (!ok) { return f_close(f); }
    (void)f_write(g, v);
    return f_close(f);
}
static box_t made(void) {
    box_t b;
    b.log = 0U;
    if (f_open(1, &b.log) != RES_OK) { b.log = 0U; }
    return b;
}
res_t struct_result(int v) {
    box_t b = made();
    if (b.log == 0U) { return RES_BAD; }
    (void)f_write(b.log, v);
    return f_close(b.log);
}
res_t struct_result_leak(int v) {
    box_t b = made(); /*@leak*/
    if (b.log == 0U) { return RES_BAD; }
    return f_write(b.log, v);
}
static unsigned int pin_some(pool_t *p) {
    const int *rec = 0;
    unsigned int h = 3U;
    if (p_get(p, h, &rec) != RES_OK) { return 0U; }
    return h;
}
void key_result(pool_t *p) {
    unsigned int h = pin_some(p);
    if (h != 0U) { (void)p_put(p, h); }
}
res_t out_reset(file_t *out, int v) {
    res_t r = f_open(1, out);
    if (r != RES_OK) { return r; }
    r = f_write(*out, v);
    if (r != RES_OK) { *out = 0U; } /*@lost*/
    return r;
}
res_t through_member(box_t *b, res_t *seen, int v) {
    file_t f = 0U;
    *seen = f_open(1, &f);
    if (*seen != RES_OK) { return *seen; }
    b->log = f;
    *seen = f_write(f, v);
    if (*seen != RES_OK) {
        (void)f_close(f);
        b->log = 0U;
        return RES_BAD;
    }
    return RES_OK;
}
res_t many(int v) {
    file_t all[3];
    int i;
    int n = 0;
    res_t r = RES_OK;
    for (i = 0; (i < 3) && (r == RES_OK); i++) {
        r = f_open(i, &all[i]);
        if (r == RES_OK) { n++; }
    }
    for (i = 0; i < n; i++) {
        (void)f_write(all[i], v);
        (void)f_close(all[i]);
    }
    return r;
}
res_t two_elements(int v) {
    file_t all[2];
    res_t r = f_open(1, &all[0]);
    if (r != RES_OK) { return r; }
    r = f_open(2, &all[1]);
    if (r == RES_OK) {
        r = f_write(all[1], v);
        (void)f_close(all[1]);
    }
    (void)f_close(all[0]);
    return r;
}
void reuse_key(pool_t *p, unsigned int first) {
    const int *rec = 0;
    unsigned int cur = first;
    unsigned int next = 0U;
    while (cur != 0U) {
        unsigned int old = cur;
        if (p_get(p, cur, &rec) != RES_OK) { return; }
        next = (unsigned int)*rec;
        cur = next;
        (void)p_put(p, old);
    }
}
int dead_copy(pool_t *p, unsigned int h) {
    const int *rec = 0;
    const int *at = 0;
    if (p_get(p, h, &rec) != RES_OK) { return 0; }
    at = rec + 2;
    (void)p_put(p, h);
    return *at; /*@after*/
}
static file_t opened_or_none(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return 0U; }
    return f;
}
res_t from_value(int v) {
    file_t f = opened_or_none();
    if (f == 0U) { return RES_BAD; }
    (void)f_write(f, v);
    return f_close(f);
}
res_t from_value_leak(int v) {
    file_t f = opened_or_none(); /*@leak*/
    if (f == 0U) { return RES_BAD; }
    return f_write(f, v);
}
res_t either_way(int v, int w) {
    file_t f = 0U;
    res_t r = RES_BAD;
    int open = (v > 0 || w > 0) && f_open(1, &f) == RES_OK;
    if (open) {
        r = f_write(f, v);
        (void)f_close(f);
    }
    return r;
}
res_t wrong_element(int v) {
    file_t all[2] = { 0U, 0U };
    res_t r = f_open(1, &all[0]); /*@leak*/
    if (r != RES_OK) { return r; }
    r = f_write(all[0], v);
    (void)f_close(all[1]);
    return r;
}
res_t kept_flag(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    int failed = (r != RES_OK);
    if (failed) { return r; }
    r = f_write(f, v);
    if (failed) { return r; }
    return f_close(f);
}
res_t two_copies(void) {
    file_t f = 0U;
    file_t g;
    file_t h;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    g = f;
    h = f;
    f = 0U;
    r = f_close(g);
    return (h == f) ? r : RES_OK;
}
res_t two_copies_leak(int v) {
    file_t f = 0U;
    file_t g;
    file_t h;
    res_t r = f_open(1, &f); /*@leak*/
    if (r != RES_OK) { return r; }
    g = f;
    h = f;
    f = 0U;
    if (v > 0) { return f_close(h); }
    return f_write(g, v);
}
typedef struct { const int *rec; } view_t;
int after_member(pool_t *p, unsigned int h) {
    view_t w;
    w.rec = 0;
    if (p_get(p, h, &w.rec) != RES_OK) { return -1; }
    (void)p_put(p, h);
    return *w.rec; /*@after*/
}
int after_member_arg(pool_t *p, unsigned int h) {
    view_t w;
    w.rec = 0;
    if (p_get(p, h, &w.rec) != RES_OK) { return -1; }
    (void)p_put(p, h);
    consume(w.rec); /*@after*/
    return 0;
}
res_t spelled(int v) {
    u32_t f = 0U;
    res_t r = sp_open(1, &f); /*@leak*/
    if (r != RES_OK) { return r; }
    if (v > 0) { return RES_BAD; }
    return sp_close(f);
}
static int ping(pool_t *p, unsigned int h, int n);
static int pong(pool_t *p, unsigned int h, int n) {
    const int *rec = 0;
    int v;
    if (p_get(p, h, &rec) != RES_OK) { return -1; }
    v = *rec;
    if (p_put(p, h) != RES_OK) { return -1; }
    return (n > 0) ? ping(p, h, n - 1) : v;
}
static int ping(pool_t *p, unsigned int h, int n) {
    int v = 0;
    l_lock(&gate);
    v = gate.state;
    l_unlock(&gate);
    return (n > 0) ? pong(p, h, n - 1) : v;
}
int play(pool_t *p) { return ping(p, 1U, 4); }
static void even(file_t f, int n);
static void odd(file_t f, int n) { if (n > 0) { even(f, n - 1); } else { (void)f_close(f); } }
static void even(file_t f, int n) { if (n > 0) { odd(f, n - 1); } else { (void)f_close(f); } }
res_t walk_close(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    even(f, 3);
    return r;
}
res_t into_loop(int n) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    int i = 0;
    if (r != RES_OK) { return r; }
    goto inside;
    while (i < n) {
        r = f_open(i, &f);
        if (r != RES_OK) { break; }
inside:
        r = f_close(f);
        if (r != RES_OK) { break; }
        ++i;
    }
    return r;
}
`

// The same with what C99 added: lists that name their members.
const resourceFlowC99 = `#include "res.h"
res_t designated_copy(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    holder_t h = { .fd = f };
    return f_close(h.fd);
}
res_t designated_leak(void) {
    keep_t h = { .p = m_new(1) }; /*@leak*/
    return RES_OK;
}
res_t literal_copy(holder_t *out, int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_write(f, v);
    *out = (holder_t){ .fd = f };
    return RES_OK;
}
`

// A block that has a value is GNU C, and so is assembler that can jump.
const resourceFlowGNU = `#include "res.h"
int from_block(int n) {
    int *m = ({ int k = n + 1; m_new(k); });
    if (m == 0) { return -1; }
    m_free(m);
    return 0;
}
int from_block_leak(int n) {
    int *m = ({ int k = n + 1; m_new(k); }); /*@leak*/
    return (m == 0) ? 0 : 1;
}
int jump(int v) {
    int *m = m_new(v);
    __asm__("" : : "r"(v));
    __asm__ goto("" : : : : away);
    v = 0;
away:
    if (m != 0) { m_free(m); }
    return v;
}
int jump_leak(int v) {
    int *m = m_new(v); /*@leak*/
    __asm__("" : : "r"(v));
    __asm__ goto("" : : : : away);
    if (m != 0) { m_free(m); }
away:
    return v;
}
`

// What the whole program shares ends with main.
const resourceFlowMain = `#include "res.h"
static file_t log_file;
static void work(int v) { (void)f_write(log_file, v); }
int main(void) {
    if (f_open(1, &log_file) != RES_OK) { return 1; }
    if (whole_init(3) != RES_OK) { /*@leak*/
        (void)f_close(log_file);
        return 1;
    }
    work(2);
    (void)f_close(log_file);
    return 0;
}
`

const resourceFlowMainUnseen = `#include "res.h"
extern void finish_all(void);
int main(void) {
    if (whole_init(3) != RES_OK) { return 1; }
    finish_all();
    return 0;
}
`

// The calls of the system and of C11, whose headers declare no pair (CP 9.17):
// a leak and right code for each row of kSystemPairs in resources.cpp.
const resourceFlowSystem = `#define _GNU_SOURCE 1
#include <dirent.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/epoll.h>
#include <sys/eventfd.h>
#include <sys/inotify.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <sys/timerfd.h>
#include <time.h>
#include <unistd.h>
static pthread_mutex_t gate = PTHREAD_MUTEX_INITIALIZER;
static pthread_rwlock_t book = PTHREAD_RWLOCK_INITIALIZER;
static pthread_cond_t bell = PTHREAD_COND_INITIALIZER;
static int ready;
static int kept_fd;
int leak_open(const char *name, char *buf) {
    int fd = open(name, O_RDONLY); /*@leak*/
    if (fd < 0) { return -1; }
    if (read(fd, buf, 4U) != 4) { return -1; }
    return close(fd);
}
int ok_open(const char *name, char *buf) {
    int fd = open(name, O_RDONLY);
    int res = 0;
    if (fd < 0) { return -1; }
    if (read(fd, buf, 4U) != 4) { res = -1; }
    if (close(fd) != 0) { res = -1; }
    return res;
}
int leak_open_at(int dir, const char *name) {
    int fd = openat(dir, name, O_RDONLY); /*@leak*/
    return (fd >= 0) ? 0 : -1;
}
int ok_minus_one(const char *name) {
    int fd = creat(name, 0600);
    if (fd == -1) { return -1; }
    return close(fd);
}
int twice_close(const char *name) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    if (close(fd) != 0) { (void)close(fd); } /*@twice*/
    return 0;
}
int after_close(const char *name, char *buf) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    (void)close(fd);
    return (read(fd, buf, 1U) == 1) ? 0 : -1; /*@after*/
}
int lost_dup(int from) {
    int fd = dup(from);
    if (fd < 0) { return -1; }
    fd = dup(from); /*@lost*/
    if (fd < 0) { return -1; }
    return close(fd);
}
int leak_socket(const struct sockaddr *to, socklen_t n) {
    int s = socket(AF_INET, SOCK_STREAM, 0); /*@leak*/
    if (s < 0) { return -1; }
    if (connect(s, to, n) != 0) { return -1; }
    return close(s);
}
int ok_accept(int door) {
    int s = accept(door, NULL, NULL);
    if (s < 0) { return -1; }
    (void)shutdown(s, SHUT_RDWR);
    return close(s);
}
int leak_accept(int door) {
    int s = accept(door, NULL, NULL); /*@leak*/
    return (s < 0) ? -1 : shutdown(s, SHUT_RDWR);
}
int leak_temp(char *name) {
    int fd = mkstemp(name); /*@leak*/
    if (fd < 0) { return -1; }
    return unlink(name);
}
int ok_temp(char *name) {
    int fd = mkstemp(name);
    if (fd < 0) { return -1; }
    (void)unlink(name);
    return close(fd);
}
int leak_events(void) {
    int e = epoll_create1(0);
    int v = -1;
    if (e < 0) { return -1; }
    v = eventfd(0U, 0); /*@leak*/
    (void)close(e);
    return (v < 0) ? -1 : 0;
}
int ok_events(void) {
    int t = timerfd_create(CLOCK_MONOTONIC, 0);
    int n = -1;
    if (t < 0) { return -1; }
    n = inotify_init1(0);
    if (n >= 0) { (void)close(n); }
    return close(t);
}
int leak_shared(const char *name) {
    int fd = shm_open(name, O_RDWR, 0600); /*@leak*/
    if (fd < 0) { return -1; }
    return ftruncate(fd, 64);
}
int leak_map(size_t n) {
    int *p = (int *)mmap(NULL, n, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0); /*@leak*/
    if (p == (int *)MAP_FAILED) { return -1; }
    p[0] = 1;
    if (p[1] != 0) { return -1; }
    return munmap(p, n);
}
int ok_map(size_t n) {
    void *p = mmap(NULL, n, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (p == MAP_FAILED) { return -1; }
    *(int *)p = 1;
    return munmap(p, n);
}
int after_map(size_t n) {
    int *p = (int *)mmap(NULL, n, PROT_READ, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (p == (int *)MAP_FAILED) { return -1; }
    (void)munmap(p, n);
    return p[0]; /*@after*/
}
int leak_dir(const char *name) {
    DIR *d = opendir(name); /*@leak*/
    if (d == NULL) { return -1; }
    if (readdir(d) == NULL) { return -1; }
    return closedir(d);
}
int ok_dir(const char *name) {
    int n = 0;
    DIR *d = opendir(name);
    if (d == NULL) { return -1; }
    while (readdir(d) != NULL) { ++n; }
    (void)closedir(d);
    return n;
}
int ok_dir_from_number(const char *name) {
    int fd = open(name, O_RDONLY | O_DIRECTORY);
    DIR *d = NULL;
    if (fd < 0) { return -1; }
    d = fdopendir(fd);
    if (d == NULL) { (void)close(fd); return -1; }
    return closedir(d);
}
int ok_asked_twice(const char *name) {
    int fd = open(name, O_RDONLY);
    FILE *f = NULL;
    if (fd < 0) { return -1; }
    f = fdopen(fd, "r");
    if (f == NULL) { (void)close(fd); }
    if (f == NULL) { return -1; }
    return fclose(f);
}
FILE *ok_stream(const char *name) {
    int fd = open(name, O_RDONLY);
    FILE *f = NULL;
    if (fd < 0) { return NULL; }
    f = fdopen(fd, "r");
    if (f == NULL) { (void)close(fd); }
    return f;
}
int leak_refused_stream(const char *name) {
    int fd = open(name, O_RDONLY); /*@leak*/
    FILE *f = NULL;
    if (fd < 0) { return -1; }
    f = fdopen(fd, "r");
    if (f == NULL) { return -1; }
    return fclose(f);
}
int leak_refused_dir(const char *name) {
    int fd = open(name, O_RDONLY | O_DIRECTORY); /*@leak*/
    DIR *d = NULL;
    if (fd < 0) { return -1; }
    d = fdopendir(fd);
    if (!d) { return -1; }
    return closedir(d);
}
static void *serve(void *arg) {
    int s = *(int *)arg;
    (void)close(s);
    return NULL;
}
int ok_to_thread(pthread_t *t, int door) {
    int s = accept(door, NULL, NULL);
    int res = 0;
    if (s < 0) { return -1; }
    res = pthread_create(t, NULL, serve, &s);
    if (res != 0) { (void)close(s); }
    return res;
}
int leak_no_thread(pthread_t *t, int door) {
    int s = accept(door, NULL, NULL); /*@leak*/
    if (s < 0) { return -1; }
    if (pthread_create(t, NULL, serve, &s) != 0) { return -1; }
    return 0;
}
extern void open_again(void);
void ok_opened_again(void) {
    (void)close(kept_fd);
    open_again();
    (void)close(kept_fd);
}
void twice_kept(void) {
    (void)close(kept_fd);
    (void)close(kept_fd); /*@twice*/
}
int leak_new(const char *name) {
    int fd = creat(name, 0600); /*@leak*/
    return (fd == -1) ? -1 : 0;
}
int leak_program(const char *line, char *buf) {
    FILE *f = popen(line, "r"); /*@leak*/
    if (f == NULL) { return -1; }
    if (fgets(buf, 8, f) == NULL) { return -1; }
    return pclose(f);
}
int ok_program(const char *line, char *buf) {
    FILE *f = popen(line, "r");
    int res = 0;
    if (f == NULL) { return -1; }
    if (fgets(buf, 8, f) == NULL) { res = -1; }
    (void)pclose(f);
    return res;
}
int leak_mutex(int v) {
    if (pthread_mutex_lock(&gate) != 0) { return -1; } /*@leak*/
    ready = v;
    if (v < 0) { return -1; }
    return pthread_mutex_unlock(&gate);
}
int leak_mutex_unasked(int v) {
    (void)pthread_mutex_lock(&gate); /*@leak*/
    if (v < 0) { return -1; }
    return pthread_mutex_unlock(&gate);
}
int ok_mutex(int v) {
    if (pthread_mutex_lock(&gate) != 0) { return -1; }
    ready = v;
    return pthread_mutex_unlock(&gate);
}
int ok_mutex_try(int v) {
    if (pthread_mutex_trylock(&gate) == 0) {
        ready = v;
        (void)pthread_mutex_unlock(&gate);
    }
    return v;
}
int leak_mutex_try(int v) {
    if (pthread_mutex_trylock(&gate) == 0) { ready = v; } /*@leak*/
    return v;
}
int leak_mutex_timed(const struct timespec *until) {
    int res = pthread_mutex_timedlock(&gate, until); /*@leak*/
    if (res == 0) { ready = 1; }
    return res;
}
int ok_wait(void) {
    int res = 0;
    if (pthread_mutex_lock(&gate) != 0) { return -1; }
    while (ready == 0) { (void)pthread_cond_wait(&bell, &gate); }
    res = ready;
    (void)pthread_mutex_unlock(&gate);
    return res;
}
int leak_reader(int v) {
    if (pthread_rwlock_rdlock(&book) != 0) { return -1; } /*@leak*/
    if (v != ready) { return -1; }
    return pthread_rwlock_unlock(&book);
}
int ok_writer(int v) {
    int res = pthread_rwlock_wrlock(&book);
    if (res != 0) { return res; }
    ready = v;
    return pthread_rwlock_unlock(&book);
}
int leak_spin(pthread_spinlock_t *turn, int v) {
    if (pthread_spin_lock(turn) != 0) { return -1; } /*@leak*/
    if (v < 0) { return -1; }
    return pthread_spin_unlock(turn);
}
int ok_spin(pthread_spinlock_t *turn, int v) {
    if (pthread_spin_lock(turn) != 0) { return -1; }
    ready = v;
    return pthread_spin_unlock(turn);
}
int ok_two_locks(void) {
    if (pthread_mutex_lock(&gate) != 0) { return -1; }
    if (pthread_rwlock_rdlock(&book) != 0) { (void)pthread_mutex_unlock(&gate); return -1; }
    ready = 2;
    (void)pthread_rwlock_unlock(&book);
    return pthread_mutex_unlock(&gate);
}
int ok_returned(const char *name) { return open(name, O_RDONLY); }
int ok_stored_fd(const char *name) {
    kept_fd = open(name, O_RDONLY);
    return (kept_fd < 0) ? -1 : 0;
}
int ok_standard(void) { return close(0); }
void ok_ends(const char *name) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { exit(1); }
    exit(ready);
}
`

// The locks of C11. Rule 22.16 reports them in C11 and C17, at the end of the
// function (/*@held*/), and the pairs of the system in C23 and GNU C.
// ok_try is right, and Rule 22.16 reports it all the same: that check does not
// follow a result that is kept in a variable (docs/v0.4.1/details.md).
const resourceFlowThreads = `#include <threads.h>
#include <time.h>
static mtx_t gate;
static int ready;
int leak_lock(int v) {
    if (mtx_lock(&gate) != thrd_success) { return -1; } /*@leak*/
    ready = v;
    if (v < 0) { return -1; }
    return mtx_unlock(&gate);
} /*@held*/
int ok_lock(int v) {
    if (mtx_lock(&gate) != thrd_success) { return -1; }
    ready = v;
    return mtx_unlock(&gate);
}
int leak_try(int v) {
    if (mtx_trylock(&gate) == thrd_success) { ready = v; } /*@leak*/
    return v;
} /*@held*/
int ok_try(int v) {
    int res = mtx_trylock(&gate);
    if (res == thrd_busy) { return 0; }
    if (res != thrd_success) { return -1; }
    ready = v;
    return mtx_unlock(&gate);
} /*@held*/
int leak_timed(const struct timespec *until) {
    int res = mtx_timedlock(&gate, until); /*@leak*/
    return (res == thrd_success) ? ready : 0;
} /*@held*/
int leak_loose_lock(int v) {
    (void)mtx_lock(&gate); /*@leak*/
    return v;
} /*@held*/
int ok_wait(cnd_t *bell) {
    if (mtx_lock(&gate) != thrd_success) { return -1; }
    while (ready == 0) { (void)cnd_wait(bell, &gate); }
    return mtx_unlock(&gate);
}
`

// What a header of the user says about a call of the system: one more function
// that takes such a thing back counts, a milder word does not.
const resourceFlowSystemHeader = `#ifndef RES_H
#define RES_H
typedef enum { RES_OK = 0, RES_BAD = 1 } res_t;
/* @tartarus-resource acquire=open release=let_go optional=open */
extern int let_go(int fd);
/* @tartarus-resource acquire=log_open release=close ok=RES_OK */
extern res_t log_open(int *out);
/* @tartarus-resource acquire=note_open release=note_shut ok=RES_OK */
extern res_t note_open(int *out);
extern int note_shut(int fd);
/* @tartarus-resource keeps=fchmod:fd,lseek:fd,fchmod:__fd */
/* @tartarus-resource keeps=log_keep:fd */
extern void log_keep(int fd);
typedef struct { int busy; } door_t;
/* @tartarus-resource acquire=door_enter release=door_leave lock=d ok=0 */
extern int door_enter(door_t *d);
extern void door_leave(door_t *d);
#endif
`

const resourceFlowSystemOwn = `#define _GNU_SOURCE 1
#include "res.h"
#include <fcntl.h>
#include <pthread.h>
#include <sys/stat.h>
#include <unistd.h>
static pthread_mutex_t gate;
int ok_let_go(const char *name) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    return let_go(fd);
}
int leak_not_milder(const char *name) {
    int fd = open(name, O_RDONLY); /*@leak*/
    return (fd < 0) ? -1 : 0;
}
int ok_log(void) {
    int fd = 0;
    if (log_open(&fd) != RES_OK) { return -1; }
    return close(fd);
}
int leak_log(int v) {
    int fd = 0;
    if (log_open(&fd) != RES_OK) { return -1; } /*@leak*/
    return (v > 0) ? close(fd) : 0;
}
int ok_log_and_file(const char *name) {
    int fd = 0;
    int two = -1;
    if (log_open(&fd) != RES_OK) { return -1; }
    two = open(name, O_RDONLY);
    if (two >= 0) { (void)close(two); }
    return close(fd);
}
/* A pair of its own whose bodies stand in the same file: one thing, not two. */
res_t note_open(int *out) {
    const int fd = open("note", O_RDONLY);
    if (fd < 0) { return RES_BAD; }
    *out = fd;
    return RES_OK;
}
int note_shut(int fd) { return close(fd); }
int ok_note(void) {
    int fd = 0;
    const res_t res = note_open(&fd);
    if (res != RES_OK) { return -1; }
    return note_shut(fd);
}
int leak_note(int v) {
    int fd = 0;
    const res_t res = note_open(&fd); /*@leak*/
    if (res != RES_OK) { return -1; }
    return (v > 0) ? note_shut(fd) : 0;
}
int twice_note(void) {
    int fd = 0;
    if (note_open(&fd) != RES_OK) { return -1; }
    (void)note_shut(fd);
    return note_shut(fd); /*@twice*/
}
int twice_note_closed(void) {
    int fd = 0;
    if (note_open(&fd) != RES_OK) { return -1; }
    (void)note_shut(fd);
    return close(fd); /*@twice*/
}
int after_note(char *buf) {
    int fd = 0;
    if (note_open(&fd) != RES_OK) { return -1; }
    (void)note_shut(fd);
    return (int)read(fd, buf, 1U); /*@after*/
}
int ok_note_again(const char *name) {
    int fd = 0;
    if (note_open(&fd) != RES_OK) { return -1; }
    (void)note_shut(fd);
    fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    return close(fd);
}
int ok_shut_by_note(const char *name) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    return note_shut(fd);
}
int leak_shut_by_note(const char *name, int v) {
    int fd = open(name, O_RDONLY); /*@leak*/
    if (fd < 0) { return -1; }
    return (v > 0) ? note_shut(fd) : 0;
}
int twice_shut_by_note(const char *name) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    (void)note_shut(fd);
    return close(fd); /*@twice*/
}
static void shut(int fd) { (void)close(fd); }
int ok_both_by_helper(const char *name) {
    int fd = 0;
    int two = -1;
    if (log_open(&fd) != RES_OK) { return -1; }
    shut(fd);
    two = open(name, O_RDONLY);
    if (two >= 0) { shut(two); }
    return 0;
}
int twice_log(void) {
    int fd = 0;
    if (log_open(&fd) != RES_OK) { return -1; }
    shut(fd);
    return close(fd); /*@twice*/
}
int twice_file(const char *name) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    shut(fd);
    return close(fd); /*@twice*/
}
int after_file(const char *name, char *buf) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    (void)close(fd);
    return (int)read(fd, buf, 1U); /*@after*/
}
int leak_not_kept(const char *name) {
    int fd = open(name, O_RDONLY); /*@leak*/
    if (fd < 0) { return -1; }
    return fchmod(fd, 0600U);
}
int ok_kept(const char *name) {
    int fd = open(name, O_RDONLY);
    if (fd < 0) { return -1; }
    log_keep(fd);
    return 0;
}
static int take(void) { return pthread_mutex_lock(&gate); }
int ok_wrapped(void) {
    if (take() != 0) { return -1; }
    return pthread_mutex_unlock(&gate);
}
int leak_wrapped(int v) {
    if (take() != 0) { return -1; } /*@leak*/
    return (v > 0) ? pthread_mutex_unlock(&gate) : 0;
}
int ok_door(door_t *d) {
    if (door_enter(d) != 0) { return -1; }
    d->busy = 1;
    door_leave(d);
    return 0;
}
int leak_door(door_t *d) {
    const int res = door_enter(d); /*@leak*/
    if (res != 0) { return res; }
    if (d->busy != 0) { return 1; }
    door_leave(d);
    return 0;
}
`

// A program can have functions of its own with such names; what they do stands
// in their bodies.
const resourceFlowOwnNames = `static int number;
int open(const char *name) { number = (name != 0) ? 1 : 0; return number; }
int close(int n) { return n - number; }
int ok_own(const char *name) { return (open(name) > 0) ? 1 : 0; }
`

// A concurrent slice with the locks of C11. The lines with a mark have a finding
// of T-L1-CONCURRENT-LOCK, the others have none.
const c11LocksConcurrent = `#include <stddef.h>
#include <threads.h>
static mtx_t gate;
static int count;
/* A function of the user's own that is called like one of ours. */
static int t_atomic_u32_load_acquire(int x) { return x; }
int ok_same_name(void) { return t_atomic_u32_load_acquire(1); }
int ok_lock(void)
{
    if (mtx_lock(&gate) != thrd_success) { return 1; }
    count = count + 1;
    if (mtx_unlock(&gate) != thrd_success) { return 1; }
    return 0;
}
int ok_try(void)
{
    if (mtx_trylock(&gate) == thrd_success) {
        count = count + 1;
        (void)mtx_unlock(&gate);
    }
    return 0;
}
int bad_free(void)
{
    count = count + 1; /*@accessed without holding*/
    return 0;
}
int bad_failed(void)
{
    if (mtx_lock(&gate) != thrd_success) { count = 0; } /*@accessed without holding*/
    return mtx_unlock(&gate); /*@without holding it first*/
}
int leak_lock(int v)
{
    if (mtx_lock(&gate) != thrd_success) { return 1; }
    if (v > 0) { return 2; } /*@is still locked*/
    return mtx_unlock(&gate);
}
int leak_try(int v)
{
    if (mtx_trylock(&gate) == thrd_success) {
        if (v > 0) { return 2; } /*@is still locked*/
        (void)mtx_unlock(&gate);
    }
    return 0;
}
int bad_twice(void)
{
    if (mtx_lock(&gate) != thrd_success) { return 1; }
    (void)mtx_unlock(&gate);
    return mtx_unlock(&gate); /*@without holding it first*/
}
static struct { mtx_t gate; int count; thrd_t one; } both;
int ok_inside(void)
{
    if (mtx_lock(&both.gate) != thrd_success) { return 1; }
    both.count = both.count + 1;
    if (mtx_unlock(&both.gate) != thrd_success) { return 1; }
    return 0;
}
int bad_inside(void)
{
    return both.count; /*@accessed without holding*/
}
static int work(void *arg)
{
    (void)arg;
    return 0;
}
int ok_start(thrd_t *t)
{
    return (thrd_create(t, work, &both) == thrd_success) ? 0 : 1;
}
int ok_start_inside(void)
{
    if (thrd_create(&both.one, work, &both) != thrd_success) { return 1; }
    return (thrd_join(both.one, NULL) == thrd_success) ? 0 : 1;
}
int bad_start(thrd_t *t)
{
    return (thrd_create(t, work, &count) == thrd_success) ? 0 : 1; /*@accessed without holding*/
}
`
