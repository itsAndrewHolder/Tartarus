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

// A block that has a value is GNU C.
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
