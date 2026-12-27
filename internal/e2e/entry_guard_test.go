package e2e

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// The examples hand out an entry of a table, or a part of a buffer. A function
// whose name starts with w does it past the condition that should guard it, and
// one that starts with r does it right (CP 9.18).

// entryEnds has numbers of 8 bits that start again at zero, masks, sums that
// wrap, and ways around a condition.
const entryEnds = `typedef struct { t_u32 used; t_u32 val; } slot_t;
static t_u8 arena[256];
t_u8 *w1_twice(t_u8 n) { static t_u8 at; if ((t_u32)at + n <= 250U) { at = (t_u8)(at + n); at = (t_u8)(at + n); return &arena[at]; } return NULL; }
t_u8 *w1_loop(t_u8 n, t_u32 k) { static t_u8 at; t_u32 i; if ((t_u32)at + n <= 250U) { for (i = 0U; i < k; ++i) { at = (t_u8)(at + n); } return &arena[at]; } return NULL; }
t_u8 *w1_twice_known(void) { static t_u8 at; if (at < 250U) { at = (t_u8)(at + 4U); at = (t_u8)(at + 4U); return &arena[at]; } return NULL; }
t_u8 *w1_loop_known(t_u32 k) { static t_u8 at; t_u32 i; if (at < 250U) { for (i = 0U; i < k; ++i) { at = (t_u8)(at + 4U); } return &arena[at]; } return NULL; }
t_u8 *w2_cast(t_u32 n) { static t_u8 at; if ((t_u32)at + (t_u8)n <= 250U) { at = (t_u8)(at + n); return &arena[at]; } return NULL; }
t_u8 *w2_neg(int n) { static t_u8 at; if (at + n <= 250) { at = (t_u8)(at + n); return &arena[at]; } return NULL; }
t_u8 *w3_mask(t_u8 n) { static t_u8 at; static t_u8 buf[16]; if ((t_u32)at + n <= 200U) { at = (t_u8)(at + n); return &buf[at & 15U]; } return NULL; }
t_u8 *w3_mask_known(void) { static t_u8 at; static t_u8 buf[16]; if (at < 200U) { at = (t_u8)(at + 1U); return &buf[at & 15U]; } return NULL; }
slot_t *w4_bypass(t_u32 owner, t_u32 bypass) { static slot_t e; if (bypass != 0U) { goto give; } if (e.used == owner) { give: e.val = 1U; return &e; } return NULL; }
static slot_t shared_one; static slot_t *raw(void) { return &shared_one; }
static t_u32 tags[2];
slot_t *w5_unrelated(t_u32 i, t_u32 k) { if (tags[i & 1U] == k) { slot_t *p = raw(); p->val = 1U; return p; } return NULL; }
slot_t *w5_unrelated_direct(t_u32 i, t_u32 k) { static slot_t one; if (tags[i & 1U] == k) { one.val = 1U; return &one; } return NULL; }
t_u8 *w6_alias(void) { static t_u32 at; static t_u8 buf[256]; static t_u8 *alias; alias = buf; at += 1U; alias[0] = 0U; return &buf[at & 255U]; }
t_u8 *w6_first(void) { static t_u32 at; static t_u8 buf[256]; at += 1U; buf[0] = 1U; return &buf[at]; }
t_u8 *w6_either(t_u32 k) { static t_u32 at; static t_u8 buf[256]; if (k == 0U) { return buf; } at += 1U; return &buf[at]; }
`

// entryWays has more ways around a condition, and right code beside them.
const entryWays = `typedef struct { t_u32 used; t_u32 val; } slot_t;
static t_u8 arena[256];
static slot_t shared_one; static slot_t *raw(void) { return &shared_one; }
static t_u32 tags[4]; static slot_t recs[4]; static slot_t owned[4];
slot_t *w4_or(t_u32 owner, t_u32 bypass) { static slot_t e; if ((bypass != 0U) || (e.used == owner)) { e.val = 1U; return &e; } return NULL; }
slot_t *w4_force(t_u32 force) { static slot_t e; static t_u32 taken; if ((force != 0U) || (taken == 0U)) { taken = 1U; e.val = 1U; return &e; } return NULL; }
slot_t *w4_force_jump(t_u32 force) { static slot_t e; static t_u32 taken; if (force != 0U) { goto give; } if (taken == 0U) { taken = 1U; give: e.val = 1U; return &e; } return NULL; }
t_u8 *w4_room_or(t_u8 n, t_u32 force) { static t_u8 at; if ((force != 0U) || ((t_u32)at + n <= 250U)) { at = (t_u8)(at + n); return &arena[at]; } return NULL; }
t_u8 *w2_sum_wraps(t_u32 n) { static t_u8 at; if (at + n <= 250U) { at = (t_u8)(at + n); return &arena[at]; } return NULL; }
t_u8 *w3_mask32(void) { static t_u32 at; static t_u8 buf[16]; if (at < 200U) { at += 1U; buf[at & 15U] = 0U; return &buf[at & 15U]; } return NULL; }
t_u8 *w3_rem32(void) { static t_u32 at; static t_u8 buf[16]; if (at < 200U) { at += 1U; buf[at % 16U] = 0U; return &buf[at % 16U]; } return NULL; }
slot_t *w7_helper_all(t_u32 owner) { slot_t *p = raw(); if (p->used == owner) { p->val = 1U; } return p; }
slot_t *w5_first_of(t_u32 i, t_u32 k) { if (tags[i & 3U] == k) { recs[0].val = 1U; return &recs[0]; } return NULL; }
slot_t *r_free_or_mine(t_u32 owner) { static slot_t e; if ((e.used == 0U) || (e.used == owner)) { e.used = owner; e.val = 1U; return &e; } return NULL; }
t_u8 *r_neg_checked(int n) { static t_u8 at; t_u8 *p; if ((n < 0) || (at + n > 250)) { return NULL; } p = &arena[at]; p[0] = 0U; at = (t_u8)(at + n); return p; }
t_u8 *r_neg_checked2(int n) { static t_u8 at; t_u8 *p = NULL; if ((n >= 0) && (at + n <= 250)) { p = &arena[at]; at = (t_u8)(at + n); } return p; }
t_u8 *r_two_checks(t_u32 n) { static t_u8 at; t_u8 *p; if ((n > 250U) || (at + n > 250U)) { return NULL; } p = &arena[at]; p[0] = 0U; at = (t_u8)(at + n); return p; }
t_u8 *r_sub32(t_u32 n) { static t_u16 at; t_u8 *p; if (n > (256U - at)) { return NULL; } p = &arena[at]; p[0] = 0U; at = (t_u16)(at + n); return p; }
t_u8 *r_sub32_cast(t_u32 n) { static t_u16 at; t_u8 *p; if (n > (256U - at)) { return NULL; } p = &arena[at]; p[0] = 0U; at = (t_u16)(at + (t_u16)n); return p; }
t_u8 *r_mask_fits(void) { static t_u8 at; static t_u8 buf[16]; t_u8 *p; if (at >= 16U) { return NULL; } p = &buf[at & 15U]; p[0] = 0U; ++at; return p; }
t_u8 *r_mask_fits32(void) { static t_u32 at; static t_u8 buf[16]; t_u8 *p; if (at >= 16U) { return NULL; } p = &buf[at & 15U]; p[0] = 0U; ++at; return p; }
slot_t *r_parallel(t_u32 k) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (tags[i] == k) { recs[i].val = 1U; return &recs[i]; } } return NULL; }
slot_t *r_one_handout(t_u32 owner) { static slot_t e; slot_t *p = &e; if (p->used == owner) { p->val = 1U; return p; } return NULL; }
slot_t *r_loop_break(t_u32 k) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (owned[i].used == k) { break; } } if (i >= 4U) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_loop_ptr(t_u32 k) { slot_t *p = NULL; t_u32 i; for (i = 0U; i < 4U; ++i) { if (owned[i].used == k) { p = &owned[i]; } } if (p != NULL) { p->val = 1U; } return p; }
t_u8 *r_two_steps(t_u32 big) { static t_u8 at; t_u8 *p; if (at > 240U) { return NULL; } p = &arena[at]; p[0] = 0U; if (big != 0U) { at = (t_u8)(at + 4U); } else { at = (t_u8)(at + 2U); } return p; }
slot_t *r_helper_one(t_u32 owner) { slot_t *p = raw(); if (p->used == owner) { p->val = 1U; return p; } return NULL; }
`

// entrySearch has the loops that C uses to find an entry or a free one.
const entrySearch = `typedef struct { t_u32 used; t_u32 val; } slot_t;
#define N 4U
static slot_t owned[N]; static t_u32 busy[N]; static slot_t pool[N]; static t_u8 texts[N][16]; static t_u32 keys[N];
static int take_mark(t_u32 *m) { if (*m == 0U) { *m = 1U; return 1; } return 0; }
slot_t *r_key_break(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { break; } } if (i == N) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_key_break_if(t_u32 k) { slot_t *p = NULL; t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { break; } } if (i < N) { owned[i].val = 1U; p = &owned[i]; } return p; }
slot_t *r_key_while(t_u32 k) { t_u32 i = 0U; while ((i < N) && (owned[i].used != k)) { ++i; } if (i >= N) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_key_ptr(t_u32 k) { slot_t *p = NULL; t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { p = &owned[i]; break; } } if (p == NULL) { return NULL; } p->val = 1U; return p; }
slot_t *r_key_walk(t_u32 k) { slot_t *p; for (p = owned; p < &owned[N]; ++p) { if (p->used == k) { p->val = 1U; return p; } } return NULL; }
slot_t *r_key_continue(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used != k) { continue; } owned[i].val = 1U; return &owned[i]; } return NULL; }
slot_t *r_pool_break(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { break; } } if (i == N) { return NULL; } busy[i] = 1U; pool[i].val = a; return &pool[i]; }
slot_t *r_pool_while(t_u32 a) { t_u32 i = 0U; while ((i < N) && (busy[i] != 0U)) { ++i; } if (i == N) { return NULL; } busy[i] = 1U; pool[i].val = a; return &pool[i]; }
slot_t *r_pool_own(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (pool[i].used == 0U) { break; } } if (i >= N) { return NULL; } pool[i].used = 1U; pool[i].val = a; return &pool[i]; }
slot_t *r_pool_found(t_u32 a) { slot_t *p = NULL; t_u32 i; for (i = 0U; (i < N) && (p == NULL); ++i) { if (busy[i] == 0U) { busy[i] = 1U; p = &pool[i]; } } if (p != NULL) { p->val = a; } return p; }
slot_t *r_pool_mark(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (take_mark(&busy[i]) != 0) { pool[i].val = a; return &pool[i]; } } return NULL; }
t_u8 *r_text_break(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (keys[i] == k) { break; } } if (i == N) { return NULL; } texts[i][0] = 1U; return texts[i]; }
slot_t *r_key_or_free(t_u32 k) { t_u32 i; t_u32 at = N; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { return &owned[i]; } if ((owned[i].used == 0U) && (at == N)) { at = i; } } if (at == N) { return NULL; } owned[at].used = k; return &owned[at]; }
slot_t *w_key_break_first(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { break; } } if (i == N) { i = 0U; } owned[i].val = 1U; return &owned[i]; }
slot_t *w_key_break_all(t_u32 k) { t_u32 i; for (i = 0U; i < 3U; ++i) { if (owned[i].used == k) { break; } } owned[i].val = 1U; return &owned[i]; }
slot_t *w_key_break_wrong(t_u32 k) { t_u32 i; for (i = 0U; i < 3U; ++i) { if (owned[i].used == k) { break; } } if (i == N) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *w_pool_break_wrong(t_u32 a) { t_u32 i; for (i = 0U; i < 3U; ++i) { if (busy[i] == 0U) { break; } } if (i == N) { return NULL; } busy[i] = 1U; pool[i].val = a; return &pool[i]; }
slot_t *w_pool_break_all(t_u32 a) { t_u32 i; for (i = 0U; i < 3U; ++i) { if (busy[i] == 0U) { break; } } busy[i] = 1U; pool[i].val = a; return &pool[i]; }
slot_t *w_taken_or_force(t_u32 force) { static slot_t e; static t_u32 taken; if ((taken == 0U) || (force != 0U)) { taken = 1U; e.val = 1U; return &e; } return NULL; }
slot_t *w_mark_or_force(t_u32 force) { static slot_t e; static t_u32 mark; if ((take_mark(&mark) != 0) || (force != 0U)) { e.val = 1U; return &e; } return NULL; }
slot_t *w_force_or_mark(t_u32 force) { static slot_t e; static t_u32 mark; if ((force != 0U) || (take_mark(&mark) != 0)) { e.val = 1U; return &e; } return NULL; }
`

// entryShapes has flags, pointers, bounds that are no number, lists, helper
// functions, and the entry next to the right one.
const entryShapes = `typedef struct { t_u32 used; t_u32 val; char name[8]; } slot_t;
typedef struct node { struct node *next; t_u32 val; } node_t;
#define N 4U
extern int strcmp(const char *a, const char *b);
static slot_t owned[N + 1U]; static t_u32 busy[N + 1U]; static slot_t pool[N + 1U]; static t_u32 count; static node_t *free_list; static t_u32 mask; static t_u32 stack[N]; static t_u32 top; static slot_t grid[N][N]; static slot_t *last; static node_t nodes[N];
static void pick(t_u32 *i) { *i = 0U; }
static slot_t *find(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { return &owned[i]; } } return NULL; }
slot_t *w_next_one(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { owned[i + 1U].val = 1U; return &owned[i + 1U]; } } return NULL; }
slot_t *w_next_ptr(t_u32 k) { slot_t *p; for (p = owned; p < &owned[N]; ++p) { if (p->used == k) { ++p; p->val = 1U; return p; } } return NULL; }
slot_t *w_next_idx(t_u32 k) { slot_t *p; for (p = owned; p < &owned[N]; ++p) { if (p->used == k) { p[1].val = 1U; return &p[1]; } } return NULL; }
slot_t *w_moved(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { pick(&i); owned[i].val = 1U; return &owned[i]; } } return NULL; }
slot_t *w_flag_wrong(t_u32 k) { t_u32 i; t_u32 found = 0U; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { found = 1U; break; } } if (found == 0U) { i = 0U; } owned[i].val = 1U; return &owned[i]; }
slot_t *w_hand_first(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { owned[i].val = 1U; return &owned[0]; } } return NULL; }
slot_t *w_mark_first(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { busy[0] = 1U; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_unchecked(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { busy[i] = 1U; break; } } pool[i].val = a; return &pool[i]; }
slot_t *w_last_reused(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { break; } } if (i >= N) { i = N - 1U; } busy[i] = 1U; pool[i].val = a; return &pool[i]; }
slot_t *w_other_index(t_u32 k) { t_u32 i; t_u32 j = 0U; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { owned[j].val = 1U; return &owned[j]; } } return NULL; }
slot_t *w_key_or_any(t_u32 k, t_u32 any) { t_u32 i; for (i = 0U; i < N; ++i) { if ((owned[i].used == k) || (any != 0U)) { owned[i].val = 1U; return &owned[i]; } } return NULL; }
slot_t *r_find_helper(t_u32 k) { slot_t *p = find(k); if (p == NULL) { return NULL; } p->val = 1U; return p; }
slot_t *r_find_helper_if(t_u32 k) { slot_t *p = find(k); if (p != NULL) { p->val = 1U; } return p; }
slot_t *r_flag(t_u32 k) { t_u32 i; t_u32 found = 0U; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { found = 1U; break; } } if (found == 0U) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_flag_loop(t_u32 k) { t_u32 i = 0U; int found = 0; while ((i < N) && !found) { if (owned[i].used == k) { found = 1; } else { ++i; } } if (!found) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_down(t_u32 k) { t_u32 i; for (i = N; i > 0U; --i) { if (owned[i - 1U].used == k) { break; } } if (i == 0U) { return NULL; } owned[i - 1U].val = 1U; return &owned[i - 1U]; }
slot_t *r_signed_down(t_u32 k) { int i; for (i = 3; i >= 0; --i) { if (owned[i].used == k) { break; } } if (i < 0) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_signed_none(t_u32 k) { int i; int at = -1; for (i = 0; i < 4; ++i) { if (owned[i].used == k) { at = i; break; } } if (at < 0) { return NULL; } owned[at].val = 1U; return &owned[at]; }
slot_t *r_signed_eq(t_u32 k) { int i; int at = -1; for (i = 0; i < 4; ++i) { if (owned[i].used == k) { at = i; } } if (at == -1) { return NULL; } owned[at].val = 1U; return &owned[at]; }
slot_t *r_ptr_end(t_u32 k) { slot_t *p; for (p = owned; p != &owned[N]; ++p) { if (p->used == k) { break; } } if (p == &owned[N]) { return NULL; } p->val = 1U; return p; }
slot_t *r_counted(t_u32 k) { t_u32 i; for (i = 0U; i < count; ++i) { if (owned[i].used == k) { break; } } if (i == count) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_counted_ge(t_u32 k) { t_u32 i = 0U; while ((i < count) && (owned[i].used != k)) { i += 1U; } if (i >= count) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_add_new(t_u32 k) { t_u32 i; for (i = 0U; i < count; ++i) { if (owned[i].used == k) { return &owned[i]; } } if (count >= N) { return NULL; } i = count; ++count; owned[i].used = k; owned[i].val = 0U; return &owned[i]; }
slot_t *r_string(const char *name) { t_u32 i; for (i = 0U; i < N; ++i) { if (strcmp(owned[i].name, name) == 0) { break; } } if (i == N) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_grid(t_u32 k) { t_u32 i; t_u32 j; for (i = 0U; i < N; ++i) { for (j = 0U; j < N; ++j) { if (grid[i][j].used == k) { grid[i][j].val = 1U; return &grid[i][j]; } } } return NULL; }
slot_t *r_last(t_u32 k) { slot_t *p; if ((last != NULL) && (last->used == k)) { return last; } p = find(k); if (p != NULL) { last = p; } return p; }
node_t *r_free_list(t_u32 a) { node_t *n = free_list; if (n == NULL) { return NULL; } free_list = n->next; n->next = NULL; n->val = a; return n; }
slot_t *r_bitmap(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if ((mask & ((t_u32)1U << i)) == 0U) { mask |= (t_u32)1U << i; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_bitmap_break(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if ((mask & ((t_u32)1U << i)) == 0U) { break; } } if (i == N) { return NULL; } mask |= (t_u32)1U << i; pool[i].val = a; return &pool[i]; }
slot_t *r_index_stack(t_u32 a) { t_u32 i; if (top == 0U) { return NULL; } --top; i = stack[top]; pool[i].val = a; return &pool[i]; }
slot_t *r_alias_mark(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { slot_t *s = &pool[i]; if (pool[i].used == 0U) { s->used = 1U; s->val = a; return s; } } return NULL; }
slot_t *r_goto(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { goto found; } } return NULL; found: owned[i].val = 1U; return &owned[i]; }
slot_t *r_do(t_u32 k) { t_u32 i = 0U; do { if (owned[i].used == k) { owned[i].val = 1U; return &owned[i]; } ++i; } while (i < N); return NULL; }
static slot_t *take(void) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { busy[i] = 1U; return &pool[i]; } } return NULL; }
static slot_t *any_one(t_u32 k) { return &owned[k & 3U]; }
static slot_t *find_or_first(t_u32 k) { slot_t *p = find(k); if (p == NULL) { p = &owned[0]; } return p; }
slot_t *r_take_helper(t_u32 a) { slot_t *p = take(); if (p != NULL) { p->val = a; } return p; }
slot_t *r_find_or_take(t_u32 k) { slot_t *p = find(k); if (p == NULL) { p = take(); if (p != NULL) { p->used = k; } } return p; }
slot_t *r_find_twice(t_u32 k) { slot_t *p = r_find_helper(k); if (p != NULL) { p->used = k; } return p; }
slot_t *w_find_same(t_u32 a) { slot_t *p = find(0U); if (p != NULL) { p->val = a; } return p; }
slot_t *w_any_one(t_u32 k) { slot_t *p = any_one(k); p->val = 1U; return p; }
slot_t *w_find_or_first(t_u32 k) { slot_t *p = find_or_first(k); p->val = 1U; return p; }
static slot_t the_one; static t_u32 seen; static slot_t *shared(void) { ++seen; return &the_one; } static slot_t *maybe(void) { return (seen == 3U) ? NULL : &the_one; }
slot_t *w_shared_checked(t_u32 a) { slot_t *p = shared(); if (p != NULL) { p->val = a; } return p; }
slot_t *w_maybe_checked(t_u32 a) { slot_t *p = maybe(); if (p == NULL) { return NULL; } p->val = a; ++seen; return p; }
`

// entryMore has a hash table, two keys, the smallest entry, a ?: that hands out
// nothing, a switch on the mark, and a count that takes more than one step.
const entryMore = `typedef struct { t_u32 used; t_u32 val; t_u32 key; } slot_t;
#define N 4U
static slot_t owned[N + 1U]; static t_u32 busy[N + 1U]; static slot_t pool[N + 1U]; static t_u8 arena[256]; static t_u16 fill; static t_u32 owner_of[N]; static slot_t *table[N]; static t_u32 hash_used[N];
slot_t *r_ternary(t_u32 k) { t_u32 i; for (i = 0U; (i < N) && (owned[i].used != k); ++i) { } if (i < N) { owned[i].val = 1U; } return (i < N) ? &owned[i] : NULL; }
slot_t *r_ternary_ptr(t_u32 k) { slot_t *p; t_u32 i; for (i = 0U; (i < N) && (owned[i].used != k); ++i) { } p = (i < N) ? &owned[i] : NULL; if (p != NULL) { p->val = 1U; } return p; }
slot_t *r_mark_copy(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { t_u32 u = busy[i]; if (u == 0U) { busy[i] = 1U; pool[i].val = a; return &pool[i]; } } return NULL; }
t_u8 *r_two_parts(t_u16 n) { t_u8 *p; if (n > (t_u16)(200U - fill)) { return NULL; } p = &arena[fill]; fill = (t_u16)(fill + n); return p; }
t_u8 *r_step_twice(void) { static t_u16 at; t_u8 *p; if (at > 200U) { return NULL; } at = (t_u16)(at + 4U); p = &arena[at]; at = (t_u16)(at + 8U); return p; }
slot_t *r_two_loops(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { owned[i].val = 1U; return &owned[i]; } } for (i = 0U; i < N; ++i) { if (owned[i].used == 0U) { owned[i].used = k; owned[i].val = 0U; return &owned[i]; } } return NULL; }
slot_t *r_hash(t_u32 k) { t_u32 i = k & 3U; t_u32 n; for (n = 0U; n < N; ++n) { if (owned[i].key == k) { owned[i].val = 1U; return &owned[i]; } i = (i + 1U) & 3U; } return NULL; }
slot_t *r_hash_free(t_u32 k) { t_u32 i = k & 3U; t_u32 n = 0U; while ((n < N) && (owned[i].used != 0U)) { i = (i + 1U) & 3U; ++n; } if (n == N) { return NULL; } owned[i].used = 1U; owned[i].key = k; return &owned[i]; }
slot_t *r_two_keys(t_u32 a, t_u32 b) { t_u32 i; for (i = 0U; i < N; ++i) { if ((owned[i].used == a) && (owned[i].key == b)) { break; } } if (i >= N) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *r_state_three(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (pool[i].used == 2U) { pool[i].used = 3U; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_generation(t_u32 a) { static t_u32 gen; t_u32 i; ++gen; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { busy[i] = gen; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_owner_beside(t_u32 k) { t_u32 i; slot_t *p = NULL; for (i = 0U; i < N; ++i) { if (owner_of[i] == k) { p = &pool[i]; } } if (p == NULL) { return NULL; } p->val = 1U; return p; }
slot_t *r_table_ptr(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if ((table[i] != NULL) && (table[i]->key == k)) { table[i]->val = 1U; return table[i]; } } return NULL; }
slot_t *r_min(t_u32 k) { t_u32 i; t_u32 best = N; for (i = 0U; i < N; ++i) { if ((owned[i].used == k) && ((best == N) || (owned[i].val < owned[best].val))) { best = i; } } if (best == N) { return NULL; } owned[best].val = 1U; return &owned[best]; }
int r_status(t_u32 k, slot_t **out) { t_u32 i; if (out == NULL) { return 1; } for (i = 0U; i < N; ++i) { if (owned[i].used == k) { break; } } if (i == N) { *out = NULL; return 2; } owned[i].val = 1U; *out = &owned[i]; return 0; }
slot_t *r_switch(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { switch (owned[i].used) { case 0U: owned[i].used = 1U; owned[i].key = k; return &owned[i]; default: break; } } return NULL; }
slot_t *r_switch_key(t_u32 k) { slot_t *p = NULL; t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].key == k) { p = &owned[i]; } } switch (k) { case 0U: p = NULL; break; default: break; } if (p != NULL) { p->val = 1U; } return p; }
slot_t *w_ternary(t_u32 k) { t_u32 i; for (i = 0U; (i < N) && (owned[i].used != k); ++i) { } if (i < N) { owned[i].val = 1U; } return (i < N) ? &owned[i] : &owned[0]; }
slot_t *w_ternary_write(t_u32 k) { slot_t *p; t_u32 i; for (i = 0U; (i < N) && (owned[i].used != k); ++i) { } p = (i < N) ? &owned[i] : &owned[0]; p->val = 1U; return p; }
slot_t *w_switch_default(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { switch (owned[i].used) { case 0U: owned[i].used = 1U; break; default: break; } owned[i].key = k; return &owned[i]; } return NULL; }
slot_t *w_switch_kept(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { switch (owned[i].used) { case 0U: case 2U: owned[i].used = 2U; owned[i].key = k; return &owned[i]; default: break; } } return NULL; }
t_u8 *w_three_steps(void) { static t_u8 at; static t_u8 b[256]; if (at > 240U) { return NULL; } at = (t_u8)(at + 4U); at = (t_u8)(at + 8U); at = (t_u8)(at + 8U); return &b[at]; }
`

// entryTypes has a mark that is set and taken back, a constant of 64 bits, more
// conditions than the check tries, and types whose names look like a lock's.
const entryTypes = `#include <string.h>
typedef struct { t_u32 used; t_u32 val; } slot_t;
typedef struct { t_u32 val; t_u8 bytes[16]; } block_t; typedef struct { t_u32 val; } second_t; typedef struct { t_u32 val; } my_cond_t; typedef struct { t_u32 val; } response_once_t;
static slot_t owned[4]; static t_u32 m1; static t_u32 m2; static t_u32 m3; static t_u32 m4; static t_u32 m5; static t_u32 m6;
static int take_mark(t_u32 *m) { if (*m == 0U) { *m = 1U; return 1; } return 0; }
slot_t *w_toggle(t_u32 a) { static slot_t e; static t_u32 taken; if (taken == 0U) { taken = 1U; } else { taken = 0U; } e.val = a; return &e; }
slot_t *w_toggle_not(t_u32 a) { static slot_t e; static t_u32 taken; if (taken != 0U) { taken = 0U; } else { taken = 1U; } e.val = a; return &e; }
slot_t *w_far_const(t_u32 k) { t_u32 i; for (i = 0U; i < 4U; ++i) { if (owned[i].used == k) { break; } } if (i != 0xFFFFFFFFFFFFFFFFULL) { if (i > 4U) { return NULL; } owned[i & 3U].val = 1U; return &owned[i & 3U]; } return NULL; }
block_t *w_block_type(t_u32 a) { static block_t b; b.val = a; return &b; }
second_t *w_second_type(t_u32 a) { static second_t b; b.val = a; return &b; }
my_cond_t *w_cond_type(t_u32 a) { static my_cond_t b; b.val = a; return &b; }
response_once_t *w_once_type(t_u32 a) { static response_once_t b; b.val = a; return &b; }
slot_t *w_many_asked(t_u32 a) { static slot_t e; t_u32 n = 0U; if (take_mark(&m1) != 0) { n += 1U; } if (take_mark(&m2) != 0) { n += 1U; } if (take_mark(&m3) != 0) { n += 1U; } if (take_mark(&m4) != 0) { n += 1U; } if (take_mark(&m5) != 0) { n += 1U; } if (take_mark(&m6) != 0) { n += 1U; } e.val = a + n; return &e; }
slot_t *r_release_else(t_u32 a) { static slot_t e; static t_u32 taken; if (taken == 0U) { taken = 1U; e.val = a; return &e; } return NULL; }
extern void fill_block(block_t *b, t_u32 a);
block_t *w_block_set(t_u32 a) { static block_t b; (void)memset(&b, (int)a, sizeof b); return &b; }
block_t *w_block_copy(const block_t *from) { static block_t b; b = *from; return &b; }
block_t *w_block_fill(t_u32 a) { static block_t b; fill_block(&b, a); return &b; }
my_cond_t *w_cond_copy(const my_cond_t *from) { static my_cond_t b; b = *from; return &b; }
slot_t *r_asked_two(t_u32 a) { static slot_t e; if (take_mark(&m1) == 0) { return NULL; } if (take_mark(&m2) == 0) { return NULL; } e.val = a; return &e; }
`

// entryChanges has locals and bounds that something else changes, marks that are
// set on some of the paths, and marks that a round of the program gives back.
const entryChanges = `typedef struct { t_u32 used; t_u32 val; t_u32 key; t_u32 gen; t_u32 next; } slot_t;
#define N 4U
static slot_t owned[N + 1U]; static slot_t pool[N + 1U]; static t_u32 busy[N + 1U]; static t_u32 other[N + 1U]; static t_u32 head; static t_u32 clock_now; static t_u32 limit;
static void shrink(void) { limit = 0U; }
slot_t *w_byte_counter(t_u32 k) { t_u8 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { break; } } if (i == 200U) { return NULL; } owned[i & 3U].val = 1U; return &owned[i & 3U]; }
slot_t *w_alias_ptr(t_u32 k) { t_u32 i; t_u32 *q = &i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { *q = 0U; owned[i].val = 1U; return &owned[i]; } } return NULL; }
slot_t *w_other_mark(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { other[i] = 1U; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_cleared_again(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { busy[i] = 1U; pool[i].val = a; busy[i] = 0U; return &pool[i]; } } return NULL; }
slot_t *w_limit_moved(t_u32 k) { t_u32 i; for (i = 0U; i < limit; ++i) { if (owned[i].used == k) { break; } } shrink(); if (i == limit) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *w_goto_back(t_u32 k) { t_u32 i = 0U; again: if (owned[i].used == k) { owned[i].val = 1U; return &owned[i]; } ++i; if (i < N) { goto again; } i = 0U; owned[i].val = 1U; return &owned[i]; }
slot_t *w_continue(t_u32 k) { slot_t *p = &owned[0]; t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used != k) { continue; } p = &owned[i]; } p->val = 1U; return p; }
slot_t *w_step_back(t_u32 k) { slot_t *p; for (p = &owned[1]; p < &owned[N]; ++p) { if (p->used == k) { p--; p->val = 1U; return p; } } return NULL; }
slot_t *w_step_far(t_u32 k, t_u32 n) { slot_t *p; for (p = owned; p < &owned[N]; ++p) { if (p->used == k) { p += n; p->val = 1U; return p; } } return NULL; }
slot_t *w_comma(t_u32 k) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { i = 0U, owned[i].val = 1U; return &owned[i]; } } return NULL; }
slot_t *w_signed_mix(t_u32 k) { int i; for (i = 0; i < 4; ++i) { if (owned[i].used == k) { break; } } if ((t_u32)i > 4U) { return NULL; } owned[i].val = 1U; return &owned[i]; }
slot_t *w_evict(t_u32 k) { t_u32 i; t_u32 best = 0U; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { return &owned[i]; } if (owned[i].gen < owned[best].gen) { best = i; } } owned[best].used = k; owned[best].gen = ++clock_now; return &owned[best]; }
int w_out_param(t_u32 k, slot_t **out) { t_u32 i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { break; } } if (i == N) { i = 0U; } owned[i].val = 1U; *out = &owned[i]; return 0; }
slot_t *w_static_key(t_u32 a) { static t_u32 cur; t_u32 i; ++cur; for (i = 0U; i < N; ++i) { if (owned[i].used == (cur & 1U)) { owned[i].val = a; return &owned[i]; } } return NULL; }
slot_t *r_linked(t_u32 k) { t_u32 i = head; while (i != N) { if (owned[i].key == k) { owned[i].val = 1U; return &owned[i]; } i = owned[i].next; } return NULL; }
slot_t *r_sentinel(t_u32 k) { slot_t *p = owned; while (p->used != 0U) { if (p->key == k) { p->val = 1U; return p; } ++p; } return NULL; }
slot_t *r_generation2(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if ((pool[i].gen & 1U) == 0U) { ++pool[i].gen; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_flag_bits(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if ((pool[i].used & 0x80U) == 0U) { pool[i].used |= 0x80U; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_free_index(t_u32 a) { t_u32 i = head; if (i >= N) { return NULL; } head = pool[i].next; pool[i].val = a; return &pool[i]; }
slot_t *r_early_out(t_u32 k) { t_u32 i = 0U; if (k == 0U) { return NULL; } while (i < N) { if (owned[i].used == k) { break; } ++i; } if (!(i < N)) { return NULL; } { slot_t *const p = &owned[i]; p->val = 1U; return p; } }
slot_t *w_guard_other(t_u32 a) { static t_u32 at; t_u32 i = at & 3U; if (busy[0] == 0U) { busy[i] = 1U; pool[i].val = a; return &pool[i]; } return NULL; }
slot_t *w_mark_sometimes(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { if (a != 0U) { busy[i] = 1U; } pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_stands_still(t_u32 a) { static t_u32 at; slot_t *p; if (at >= N) { return NULL; } p = &pool[at]; p->val = a; if (a != 0U) { ++at; } return p; }
int w_out_unmarked(t_u32 a, slot_t **out) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { *out = &pool[i]; pool[i].val = a; if (a > 3U) { busy[i] = 1U; } return 0; } } return 1; }
slot_t *w_setup_sometimes(t_u32 a) { static slot_t e; static t_u32 ready; if (ready == 0U) { e.val = a; if (a > 3U) { ready = 1U; } } return &e; }
static slot_t *slot_at(t_u32 i) { return &owned[i]; }
slot_t *r_indirect(t_u32 a) { static t_u32 at; slot_t *p; if (at >= 4U) { return NULL; } p = slot_at(at); p->val = a; ++at; return p; }
slot_t *w_indirect(t_u32 a) { static t_u32 at; slot_t *p = slot_at(at & 3U); p->val = a; ++at; return p; }
slot_t *r_mark_after(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { pool[i].val = a; if (a > 9U) { return NULL; } busy[i] = 1U; return &pool[i]; } } return NULL; }
slot_t *r_mark_both(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == 0U) { if (a > 9U) { busy[i] = 2U; } else { busy[i] = 1U; } pool[i].val = a; return &pool[i]; } } return NULL; }
static t_u32 round_now;
slot_t *r_round(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] != round_now) { busy[i] = round_now; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_round(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] == round_now) { busy[i] = round_now; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_round_unset(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] != round_now) { pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_given_before(t_u32 a) { static t_u32 taken; static slot_t e; taken = a; if (taken == 1U) { e.val = a; return &e; } return NULL; }
slot_t *w_given_before_copy(t_u32 a) { static t_u32 taken; static slot_t e; t_u32 was; taken = a; was = taken; if (was == 1U) { e.val = a; return &e; } return NULL; }
slot_t *w_given_before_switch(t_u32 a) { static t_u32 taken; static slot_t e; taken = a; switch (taken) { case 1U: e.val = a; return &e; default: break; } return NULL; }
slot_t *r_given_after_read(t_u32 a) { static t_u32 taken; static slot_t e; const t_u32 was = taken; taken = a; if (was == 0U) { e.val = a; return &e; } return NULL; }
slot_t *r_given_after_test(t_u32 a) { static t_u32 taken; static slot_t e; if (taken == 0U) { taken = a; e.val = a; return &e; } return NULL; }
slot_t *r_counted_before(t_u32 a) { static t_u32 calls; static slot_t e; if (calls > 9U) { return NULL; } ++calls; if (calls == 1U) { e.val = a; return &e; } return NULL; }
slot_t *w_alias_byte(t_u32 k) { t_u32 i; unsigned char *q = (unsigned char *)&i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { *q = 0U; owned[i].val = 1U; return &owned[i]; } } return NULL; }
slot_t *w_alias_sign(t_u32 k) { t_u32 i; int *q = (int *)&i; for (i = 0U; i < N; ++i) { if (owned[i].used == k) { *q = 0; owned[i].val = 1U; return &owned[i]; } } return NULL; }
static void now_is(t_u32 *mark) { *mark = round_now; }
slot_t *r_round_helper(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] != round_now) { now_is(&busy[i]); pool[i].val = a; return &pool[i]; } } return NULL; }
static void never(t_u32 *mark) { *mark = 0U; }
slot_t *w_round_helper_zero(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] != round_now) { never(&busy[i]); pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_round_helper_beside(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] != round_now) { now_is(&other[i]); pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_round_helper_some(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] != round_now) { if (a > 9U) { now_is(&busy[i]); } pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *w_round_helper_other(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busy[i] != round_now) { now_is(&busy[0]); pool[i].val = a; return &pool[i]; } } return NULL; }
`

// entryMarks has marks that belong to another entry than the one that was tested,
// and conditions that the check cannot read as a comparison.
const entryMarks = `typedef struct { t_u32 used; t_u32 val; } slot_t;
#define N 4U
static slot_t pool[N + 1U]; static t_u32 clock_now;
static t_u32 taken; static slot_t e;
slot_t *w_asked_unmarked(t_u32 a) { t_u32 was = 0U; was = taken; if (a > 9U) { taken = 1U; } if (was == 0U) { e.val = a; return &e; } return NULL; }
slot_t *r_asked_marked(t_u32 a) { t_u32 was = 0U; was = taken; if (was == 0U) { taken = 1U; e.val = a; return &e; } return NULL; }
slot_t *w_wrong_const(t_u32 a) { static t_u32 busy2[N]; if (busy2[0] == 0U) { busy2[1] = 1U; e.val = a; return &e; } return NULL; }
slot_t *r_right_const(t_u32 a) { static t_u32 busy3[N]; if (busy3[1] == 0U) { busy3[1] = 1U; e.val = a; return &e; } return NULL; }
slot_t *w_asked_wrong_entry(t_u32 a) { static t_u32 busy4[N]; t_u32 was = 1U; was = busy4[0]; if (was == 0U) { busy4[1] = 1U; e.val = a; return &e; } return NULL; }
slot_t *w_wrong_other(t_u32 a) { static t_u32 busy5[N]; t_u32 i; for (i = 0U; i < (N - 1U); ++i) { if (busy5[i] == 0U) { busy5[i + 1U] = 1U; e.val = a; return &e; } } return NULL; }
slot_t *w_wrong_slot(t_u32 a) { static t_u32 busy6[N]; t_u32 i; for (i = 0U; i < (N - 1U); ++i) { if (busy6[i] == 0U) { busy6[i + 1U] = 1U; pool[i].val = a; return &pool[i]; } } return NULL; }
static t_u8 deep1(void) { return 0U; }
t_u8 *w_deep_local(t_u32 n) { static t_u8 at; static t_u8 buf[256]; t_u32 a1 = at; t_u32 a2 = a1; t_u32 a3 = a2; t_u32 a4 = a3; t_u32 a5 = a4; t_u32 a6 = a5; t_u8 *p = &buf[a6]; ++at; *p = (t_u8)(n + deep1()); return p; }
slot_t *w_moved_on(t_u32 a) { static t_u32 busy7[N + 1U]; t_u32 i; slot_t *p; for (i = 0U; i < N; ++i) { if (busy7[i] == 0U) { p = &pool[i]; ++i; busy7[i] = 1U; p->val = a; return p; } } return NULL; }
slot_t *w_next_local(t_u32 a) { static t_u32 busy8[N + 1U]; t_u32 i; t_u32 j; for (i = 0U; i < N; ++i) { if (busy8[i] == 0U) { j = i + 1U; busy8[j] = 1U; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_same_local(t_u32 a) { static t_u32 busy9[N + 1U]; t_u32 i; t_u32 j; for (i = 0U; i < N; ++i) { if (busy9[i] == 0U) { j = i; busy9[j] = 1U; pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_two_flags(t_u32 a) { static t_u32 flag[2]; if (flag[0] == 0U) { flag[0] = 1U; flag[1] = 0U; e.val = a; return &e; } return NULL; }
static void set_one(t_u32 *mark) { *mark = 1U; }
slot_t *w_helper_next(t_u32 a) { static t_u32 busyA[N + 1U]; t_u32 i; for (i = 0U; i < N; ++i) { if (busyA[i] == 0U) { set_one(&busyA[i + 1U]); pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_helper_same(t_u32 a) { static t_u32 busyB[N + 1U]; t_u32 i; for (i = 0U; i < N; ++i) { if (busyB[i] == 0U) { set_one(&busyB[i]); pool[i].val = a; return &pool[i]; } } return NULL; }
static t_u32 busyC[N + 1U]; static void set_at(t_u32 at) { busyC[at] = 1U; }
slot_t *r_helper_number(t_u32 a) { t_u32 i; for (i = 0U; i < N; ++i) { if (busyC[i] == 0U) { set_at(i); pool[i].val = a; return &pool[i]; } } return NULL; }
slot_t *r_found_then(t_u32 a) { static t_u32 busyD[N + 1U]; t_u32 i; t_u32 at = N; for (i = 0U; i < N; ++i) { if ((busyD[i] == 0U) && (at == N)) { at = i; } } if (at == N) { return NULL; } busyD[at] = 1U; pool[at].val = a; return &pool[at]; }
slot_t *w_round_next(t_u32 a) { static t_u32 busyE[N + 1U]; t_u32 i; for (i = 0U; i < N; ++i) { if (busyE[i] != clock_now) { busyE[i + 1U] = clock_now; pool[i].val = a; return &pool[i]; } } return NULL; }
t_u8 *r_deep_wide(t_u32 n) { static t_u32 at; static t_u8 buf[16]; t_u32 a1 = at; t_u32 a2 = a1; t_u32 a3 = a2; t_u32 a4 = a3; t_u32 a5 = a4; t_u8 *p; if (a5 >= 16U) { return NULL; } p = &buf[a5]; ++at; *p = (t_u8)n; return p; }
static t_u8 spare_buf[8]; static t_u8 *spare = spare_buf; static slot_t spare_slot; static slot_t *spare_one = &spare_slot; static slot_t *kept_one = &spare_slot;
static t_u8 again_buf[8]; static t_u8 *again = again_buf; static t_u8 part_buf[8]; static t_u8 *part = part_buf; static t_u8 back_buf[8]; static t_u8 *back = back_buf;
t_u8 *r_take_once(void) { t_u8 *p = spare; spare = NULL; return p; }
slot_t *r_take_write(t_u32 a) { slot_t *p = spare_one; spare_one = NULL; if (p != NULL) { p->val = a; } return p; }
void r_put_back(slot_t *p) { spare_one = p; }
t_u8 *w_take_never(void) { t_u8 *p = again; return p; }
t_u8 *w_take_some(t_u32 a) { t_u8 *p = part; if (a > 9U) { part = NULL; } return p; }
t_u8 *w_take_undone(void) { t_u8 *p = back; back = NULL; back = back_buf; return p; }
slot_t *w_take_by_name(t_u32 a) { static slot_t own; static slot_t *left = &own; slot_t *p = left; left = NULL; own.val = a; return p; }
slot_t *w_take_other(t_u32 a) { static slot_t own2; static slot_t *left2 = &own2; static slot_t *more2 = &own2; slot_t *p = left2; more2 = NULL; p->val = a; return p; }
slot_t *w_take_beside(t_u32 a) { slot_t *p = kept_one; if (p == NULL) { kept_one = NULL; } p->val = a; return p; }
static slot_t two_slots[2]; static slot_t *first_of = &two_slots[1]; static slot_t *second_of = &two_slots[1]; static slot_t *lone = &two_slots[0]; static slot_t *lone2 = &two_slots[0];
slot_t *w_take_twin(t_u32 a) { slot_t *p = first_of; second_of->val = a; second_of = NULL; return p; }
static t_u8 on_buf[8]; static t_u8 *on = on_buf; static t_u8 on2_buf[8]; static t_u8 *on2 = on2_buf;
static t_u8 *r_take_help(void) { t_u8 *p = on; on = NULL; return p; }
static t_u8 *r_take_help2(void) { t_u8 *p = on2; on2 = NULL; return p; }
static slot_t *r_take_help3(void) { slot_t *p = lone; lone = NULL; return p; }
t_u8 *r_hand_on(void) { return r_take_help(); }
t_u8 *r_hand_on_write(t_u8 a) { t_u8 *p = r_take_help2(); if (p != NULL) { p[0] = a; } return p; }
slot_t *r_hand_on_slot(t_u32 a) { slot_t *p = r_take_help3(); if (p != NULL) { p->val = a; } return p; }
t_u32 *r_take_member(t_u32 a) { slot_t *p = lone2; lone2 = NULL; if (p == NULL) { return NULL; } p->val = a; return &p->val; }
static t_u8 no_buf[8]; static t_u8 *no = no_buf;
static t_u8 *take_not(void) { t_u8 *p = no; return p; }
t_u8 *w_hand_on_not(t_u8 a) { t_u8 *p = take_not(); p[0] = a; return p; }
static slot_t chained;
static slot_t *w_chain_low(t_u32 a) { chained.val = a; return &chained; }
static slot_t *r_chain_mid(t_u32 a) { return w_chain_low(a); }
static slot_t *r_chain_high(t_u32 a) { return r_chain_mid(a + 1U); }
slot_t *r_chain_top(t_u32 a) { return r_chain_high(a + 1U); }
static void wipe(t_u8 *p) { p[0] = 0U; }
static t_u8 lent1[8]; static t_u8 *free1 = lent1; static t_u8 *r_lend1(void) { t_u8 *p = free1; free1 = NULL; return p; }
t_u8 *w_beside_before(t_u32 a) { if (a > 3U) { lent1[0] = 1U; } return r_lend1(); }
static t_u8 lent2[8]; static t_u8 *free2 = lent2; static t_u8 *r_lend2(void) { t_u8 *p = free2; free2 = NULL; return p; }
t_u8 *w_beside_after(void) { t_u8 *p = r_lend2(); lent2[1] = 2U; return p; }
static t_u8 lent3[8]; static t_u8 *free3 = lent3; static t_u8 *r_lend3(void) { t_u8 *p = free3; free3 = NULL; return p; }
t_u8 *w_beside_null(void) { t_u8 *p = r_lend3(); if (p == NULL) { lent3[1] = 2U; } return p; }
static t_u8 lent4[8]; static t_u8 *free4 = lent4; static t_u8 *r_lend4(void) { t_u8 *p = free4; free4 = NULL; return p; }
t_u8 *w_beside_call(void) { wipe(lent4); return r_lend4(); }
static slot_t lent5; static t_u32 gone5; static slot_t *r_lend5(void) { if (gone5 != 0U) { return NULL; } gone5 = 1U; return &lent5; }
slot_t *w_beside_slot(t_u32 a) { lent5.val = a; return r_lend5(); }
static t_u8 lent6[8]; static t_u8 *free6 = lent6; static t_u8 *r_lend6(void) { t_u8 *p = free6; free6 = NULL; return p; }
t_u8 *r_beside_name(void) { t_u8 *p = r_lend6(); if (p != NULL) { lent6[0] = 1U; } return p; }
static t_u8 lent7[8]; static t_u8 *free7 = lent7; static t_u8 *r_lend7(void) { t_u8 *p = free7; free7 = NULL; return p; }
t_u8 *r_beside_back(void) { t_u8 *p = r_lend7(); if (!p) { return NULL; } lent7[0] = 1U; wipe(lent7); return p; }
static t_u8 lent8[8]; static t_u8 *free8 = lent8; static t_u8 *r_lend8(void) { t_u8 *p = free8; free8 = NULL; return p; }
t_u8 *r_beside_moved(void) { t_u8 *p = r_lend8(); t_u8 *q; if (p == NULL) { return NULL; } q = p + 1; *q = 4U; wipe(p); (&p[2])[0] = 3U; return p; }
static slot_t lent9; static t_u32 gone9; static slot_t *r_lend9(void) { if (gone9 != 0U) { return NULL; } gone9 = 1U; return &lent9; }
slot_t *r_beside_both(t_u32 a) { slot_t *p = r_lend9(); if (p != NULL) { p->val = a; lent9.val = a; } return p; }
static slot_t rows[N]; static slot_t *r_row(void) { t_u32 i; for (i = 0U; i < N; ++i) { if (rows[i].used == 0U) { rows[i].used = 1U; return &rows[i]; } } return NULL; }
slot_t *r_swap(t_u32 k) { if (k < N) { rows[k].used = 0U; } return r_row(); }
slot_t *r_swap_first(void) { rows[0].used = 0U; return r_row(); }
slot_t *w_beside_row(t_u32 a) { slot_t *p = r_row(); rows[0].val = a; return p; }
slot_t *r_beside_row(t_u32 a) { slot_t *p = r_row(); if (p != NULL) { p->val = a; } return p; }
static t_u8 two_buf[8]; static t_u8 *two_a = two_buf; static t_u8 *two_b = two_buf;
t_u8 *r_two_marks(void) { t_u8 *p = two_a; t_u8 *q = two_b; switch (p != NULL) { case 1: p[0] = 1U; break; default: break; } two_a = NULL; two_b = NULL; return q; }
static t_u8 half_buf[8]; static t_u8 *half_a = half_buf; static t_u8 *half_b = half_buf;
t_u8 *w_half_marked(void) { t_u8 *p = half_a; t_u8 *q = half_b; switch (p != NULL) { case 1: p[0] = 1U; break; default: break; } half_a = NULL; return q; }
`

// entryIterators has iterators, captures and a reference to another entry.
const entryIterators = `#include <algorithm>
#include <array>
#include <cstddef>
#include <cstdint>
#include <algorithm>
struct slot_t { std::uint32_t used; std::uint32_t val; std::uint32_t next; };
namespace { constexpr std::uint32_t N = 4U; slot_t owned[N]; std::array<slot_t, N> arr; std::uint32_t busy[N]; }
slot_t *w_capture(std::uint32_t k) { std::uint32_t i = 0U; auto reset = [&i]() { i = 0U; }; for (; i < N; ++i) { if (owned[i].used == k) { reset(); owned[i].val = 1U; return &owned[i]; } } return nullptr; }
slot_t *w_ref_other(std::uint32_t k) { for (std::uint32_t i = 0U; i < N; ++i) { if (owned[i].used == k) { slot_t &s = owned[0]; s.val = 1U; return &s; } } return nullptr; }
slot_t *r_iter(std::uint32_t k) { for (auto it = arr.begin(); it != arr.end(); ++it) { if (it->used == k) { it->val = 1U; return &*it; } } return nullptr; }
slot_t *r_iter_end(std::uint32_t k) { auto it = arr.begin(); for (; it != arr.end(); ++it) { if (it->used == k) { break; } } if (it == arr.end()) { return nullptr; } it->val = 1U; return &*it; }
slot_t *r_find_if(std::uint32_t k) { auto it = std::find_if(arr.begin(), arr.end(), [k](const slot_t &s) { return s.used == k; }); if (it == arr.end()) { return nullptr; } it->val = 1U; return &*it; }
slot_t *r_index_cast(std::uint32_t k) { for (std::size_t i = 0U; i < arr.size(); ++i) { if (arr[i].used == k) { auto *p = &arr[i]; p->val = 1U; return p; } } return nullptr; }
slot_t *r_at(std::uint32_t k) { for (std::size_t i = 0U; i < arr.size(); ++i) { if (arr.at(i).used == k) { arr.at(i).val = 1U; return &arr.at(i); } } return nullptr; }
`

// entrySpan needs C++20.
const entrySpan = `#include <cstdint>
#include <span>
struct slot_t { std::uint32_t used; std::uint32_t val; };
namespace { slot_t owned[4]; }
slot_t *r_span(std::uint32_t k) { std::span<slot_t> all(owned); for (auto &s : all) { if (s.used == k) { s.val = 1U; return &s; } } return nullptr; }
`

// entryCxx has references, a loop over a range and std::array.
const entryCxx = `#include <array>
#include <cstddef>
#include <cstdint>
struct slot_t { std::uint32_t used; std::uint32_t val; };
namespace { constexpr std::uint32_t N = 4U; slot_t owned[N]; std::array<slot_t, N> arr; std::uint32_t busy[N]; }
slot_t *r_range(std::uint32_t k) { for (slot_t &s : owned) { if (s.used == k) { s.val = 1U; return &s; } } return nullptr; }
slot_t *r_range_ptr(std::uint32_t k) { slot_t *p = nullptr; for (slot_t &s : owned) { if (s.used == k) { p = &s; break; } } if (p == nullptr) { return nullptr; } p->val = 1U; return p; }
slot_t *r_array(std::uint32_t k) { for (std::size_t i = 0U; i < arr.size(); ++i) { if (arr[i].used == k) { arr[i].val = 1U; return &arr[i]; } } return nullptr; }
slot_t *r_array_break(std::uint32_t k) { std::size_t i = 0U; for (; i < arr.size(); ++i) { if (arr[i].used == k) { break; } } if (i == arr.size()) { return nullptr; } arr[i].val = 1U; return &arr[i]; }
slot_t *r_array_range(std::uint32_t k) { for (auto &s : arr) { if (s.used == k) { s.val = 1U; return &s; } } return nullptr; }
slot_t *r_alias(std::uint32_t k) { for (std::uint32_t i = 0U; i < N; ++i) { slot_t &s = owned[i]; if (s.used == k) { s.val = 1U; return &s; } } return nullptr; }
slot_t *r_pool(std::uint32_t a) { for (std::uint32_t i = 0U; i < N; ++i) { if (busy[i] == 0U) { busy[i] = 1U; slot_t &s = owned[i]; s.val = a; return &s; } } return nullptr; }
slot_t *r_init(std::uint32_t a) { if (std::uint32_t i = 0U; busy[i] == 0U) { busy[i] = 1U; owned[i].val = a; return &owned[i]; } return nullptr; }
slot_t *w_range(std::uint32_t k) { slot_t *p = &owned[0]; for (slot_t &s : owned) { if (s.used == k) { p = &s; } } p->val = 1U; return p; }
slot_t *w_or(std::uint32_t k, bool force) { for (slot_t &s : owned) { if (force || s.used == k) { s.val = 1U; return &s; } } return nullptr; }
slot_t *w_array_first(std::uint32_t k) { std::size_t i = 0U; for (; i < arr.size(); ++i) { if (arr[i].used == k) { break; } } if (i == arr.size()) { i = 0U; } arr[i].val = 1U; return &arr[i]; }
`

var entryFunction = regexp.MustCompile(`^(?:static )?(?:\w+ \*|int )([wr]\w*_\w+)\(`)

// TestEntryGuards wants T-L1-NONREENTRANT for each wrong function and for no
// right one, in each language tier.
func TestEntryGuards(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	const types = "typedef unsigned char t_u8; typedef unsigned short t_u16; typedef unsigned int t_u32;\n#define NULL ((void *)0)\n"
	c := []string{entryEnds, entryWays, entrySearch, entryShapes, entryMore, entryTypes, entryChanges, entryMarks}
	for compliance, std := range map[string]string{
		contract.CompliancePortable:    "c89",
		contract.ComplianceC99Strict:   "c99",
		contract.ComplianceC11Strict:   "c11",
		contract.ComplianceC17Strict:   "c17",
		contract.ComplianceC23Strict:   "c23",
		contract.ComplianceGNU11Linux:  "gnu11",
		contract.ComplianceCxx17Strict: "c++17",
		contract.ComplianceCxx20Strict: "c++20",
		contract.ComplianceCxx23Strict: "c++23",
	} {
		t.Run(compliance, func(t *testing.T) {
			t.Parallel()
			release := acquireProcessSlot(t)
			defer release()
			head, sources := types, c
			if strings.HasPrefix(std, "c++") {
				head = strings.Replace(types, "((void *)0)", "nullptr", 1)
				sources = append(c[:len(c):len(c)], entryCxx, entryIterators)
				if std != "c++17" {
					sources = append(sources, entrySpan)
				}
			}
			for _, source := range sources {
				entryFindings(t, image, compliance, std, head+source)
			}
		})
	}
}

func entryFindings(t *testing.T, image, compliance, std, source string) {
	t.Helper()
	found := map[int]bool{}
	for _, d := range lintProbe(t, image, compliance, std, "concurrent", "", source) {
		if d.RuleID == diag.NonreentrantRuleID {
			found[d.Line] = true
		}
	}
	asked := 0 // a source in which no function is found tests nothing
	for i, line := range strings.Split(source, "\n") {
		name := entryFunction.FindStringSubmatch(line)
		if name == nil {
			continue
		}
		asked++
		if wrong := name[1][0] == 'w'; wrong != found[i+1] {
			t.Errorf("found is %t, want %t:\n%s", found[i+1], wrong, line)
		}
	}
	if asked < 1 {
		t.Fatalf("%d functions were compared", asked)
	}
}

// TestHiddenStateLimit wants a finding when a pointer can lead to more objects
// than the check keeps: then it cannot tell what is handed out, and says so.
func TestHiddenStateLimit(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	source := func(objects int) string {
		var out strings.Builder
		for i := range objects {
			fmt.Fprintf(&out, "static unsigned char b%d[2];\n", i)
		}
		out.WriteString("unsigned char *pick(int n)\n{\n    unsigned char *p = b0;\n    switch (n) {\n")
		for i := 1; i < objects; i++ {
			fmt.Fprintf(&out, "    case %d: p = b%d; break;\n", i, i)
		}
		out.WriteString("    default: break;\n    }\n    return p;\n}\n")
		return out.String()
	}
	for objects, want := range map[int]bool{100: false, 140: true} {
		release := acquireProcessSlot(t)
		ds := lintProbe(t, image, contract.ComplianceC11Strict, "c11", "concurrent", "", source(objects))
		release()
		got := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool {
			return d.RuleID == diag.NonreentrantRuleID && strings.Contains(d.Message, "so many objects")
		})
		if got != want {
			t.Errorf("%d objects: the check says that it cannot tell: %v, want %v", objects, got, want)
		}
	}
}

// TestHiddenStateWide: an index that goes through 40 locals, each of which comes
// from the one before in four ways. A walk over every way would never end. The
// index of the wrong one starts again at zero, at the far end of the chain.
func TestHiddenStateWide(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	source := func(first string) string {
		var out strings.Builder
		fmt.Fprintf(&out, "static unsigned int at;\nstatic unsigned char buf[256];\nunsigned char *next(unsigned int a)\n{\n    unsigned int v0 = %s;\n", first)
		for i := 1; i < 40; i++ {
			fmt.Fprintf(&out, "    unsigned int v%[1]d = v%[2]d + a;\n    if (a > %[1]dU) { v%[1]d = v%[2]d + 3U; }\n    if (a > 5%[1]dU) { v%[1]d = v%[2]d + v%[2]d; }\n", i, i-1)
		}
		out.WriteString("    if (v39 >= 256U) { return 0; }\n    at = at + 1U;\n    buf[v39] = 1U;\n    return &buf[v39];\n}\n")
		return out.String()
	}
	for first, want := range map[string]bool{"at": false, "at % 256U": true} {
		release := acquireProcessSlot(t)
		ds := lintProbe(t, image, contract.ComplianceC11Strict, "c11", "concurrent", "", source(first))
		release()
		got := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.RuleID == diag.NonreentrantRuleID })
		if got != want {
			t.Errorf("an index that starts from %q: finding %v, want %v", first, got, want)
		}
	}
}
