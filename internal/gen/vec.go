package gen

import (
	"fmt"
	"strconv"
	"strings"
)

// VecKind is the `tartarus gen container --kind vec` template (CP 7.6): a
// typed vector of fixed-size elements over a resident t_page space, with
// static capacity (never reallocates), copy and pinned access, epoch-checked
// iteration and a LIFO worklist mode, the sanctioned replacement for
// recursion (Q21, Q22, Q39b). core/t_vec is its reference instance; `gen
// check` regenerates it and diffs the bytes.
const VecKind = "vec"

// vecPageShift and vecPerPage: elements per page (1 << vecPageShift). As for
// the pool, a power of two keeps the index-to-page split a shift and a mask,
// which CBMC encodes far more cheaply than a division.
const (
	vecPageShift = 4
	vecPerPage   = 1 << vecPageShift
)

// vecMaxPages keeps every emitted enum constant within the 16-bit C89 int
// range (DOS lanes); pages * vecPerPage stays far below 2^32.
const vecMaxPages = 32767

// vecLongestSuffix is the longest identifier suffix the template appends to
// --name (upper-cased "_ITER_INVALIDATED"); every emitted identifier must fit
// the 31 significant characters of Dir 1.1 (Q40).
const vecLongestSuffix = len("_ITER_INVALIDATED")

func init() {
	if err := DefaultRegistry.Register(VecKind, TemplateFunc(generateVecTemplate)); err != nil {
		panic(err)
	}
}

// generateVecTemplate emits <name>.h and <name>.c for a vector of --type
// elements with --resident-cap pages of 16 elements each. A codec adds a spill binding.
func generateVecTemplate(req ContainerRequest) ([]OutputFile, error) {
	if req.ResidentCap > vecMaxPages {
		return nil, fmt.Errorf("%w: vec template --resident-cap must be <= %d (16-bit C89 enum limit)", ErrUsage, vecMaxPages)
	}
	if len(req.Name)+vecLongestSuffix > 31 {
		return nil, fmt.Errorf("%w: vec template --name %q is too long: %s%s exceeds 31 characters (use at most %d)",
			ErrUsage, req.Name, strings.ToUpper(req.Name), "_ITER_INVALIDATED", 31-vecLongestSuffix)
	}
	upper := strings.ToUpper(req.Name)
	logical := "(t_u32)" + upper + "_PAGES"
	slots := logical + " * (t_u32)" + upper + "_PER_PAGE"
	pageDoc := upper + "_PAGES"
	if req.Codec != "none" {
		pageDoc = "65536"
		logical = "(t_u32)65536UL"
		slots = "(t_u32)0x100000UL"
	}
	r := strings.NewReplacer(
		"@LOGICAL@", logical,
		"@SLOTS@", slots,
		"@PAGEDOC@", pageDoc,
		"@TYPEINC@", typeHeaderInclude(req),
		"@N@", req.Name,
		"@U@", strings.ToUpper(req.Name),
		"@E@", req.ElemType,
		"@PAGES@", strconv.Itoa(req.ResidentCap),
		"@PER@", strconv.Itoa(vecPerPage),
		"@SHIFT@", strconv.Itoa(vecPageShift),
	)
	guard := "TGEN_" + strings.ToUpper(req.Name) + "_H"
	hdr := "#ifndef " + guard + "\n#define " + guard + "\n" + r.Replace(vecHeaderBody) + "\n#endif /* " + guard + " */\n"
	src := r.Replace(vecSourceBody)
	if req.Codec != "none" {
		return spillContainer(req, hdr, src)
	}
	return []OutputFile{
		{RelPath: req.Name + ".h", Body: hdr},
		{RelPath: req.Name + ".c", Body: src},
	}, nil
}

const vecHeaderBody = `
#include "tartarus.h"
#include "t_page.h"
@TYPEINC@
/*
 * Vector of @E@ elements over a resident page space (CP 7.6; Q21, Q22,
 * Q39b). Element i lives in page i / @U@_PER_PAGE at index
 * i % @U@_PER_PAGE. The capacity is fixed when the vector starts:
 * min(pages in the space, @PAGEDOC@) * @U@_PER_PAGE. A push on a full
 * vector answers @U@_FULL; nothing ever grows or moves.
 *
 * The caller owns the page table and sets up the space (t_page_space_init
 * with T_PAGE_OPS_NONE and at most @U@_PAGES frames); the vector owns the
 * typed frames and is the only user of the space (a page another user
 * already pinned can take a frame the vector lacks: PAGE_FAULT below cap).
 *
 * get and set copy a whole element and leave nothing pinned. pin_read and
 * pin_write pin the element's page and give a pointer into it, valid until
 * the matching unpin, which must come before the element is popped or the
 * vector cleared. push, pop and clear are structural changes: they
 * bump the space's epoch, so an iterator taken before one answers
 * @U@_ITER_INVALIDATED (set does not). A failed call writes no output and
 * changes no element, length or capacity; it may pin and release a page,
 * which moves the counters of the space and, with a spill backend, which
 * pages are resident.
 *
 * Worklist (Q22): push and pop make the vector a LIFO stack of frames,
 * the sanctioned replacement for recursion. A frame is a struct that holds
 * the locals of one recursive call; a full worklist answers @U@_FULL
 * instead of overflowing the C stack. A recursive tree walk
 *     visit(n) { use(n); for each child c of n: visit(c); }
 * becomes, with walk_frame_t { t_u32 node; t_u32 next; } and a vector wl
 * generated for it (--type walk_frame_t --type-header walk.h --name
 * walk_vec, so the calls are walk_vec_push and walk_vec_pop):
 *     walk_frame_t f; walk_frame_t c;
 *     f.node = root; f.next = 0U;
 *     st = walk_vec_push(&wl, &f);
 *     while ((st == WALK_VEC_OK) && (walk_vec_len(&wl) > 0U)) {
 *         st = walk_vec_pop(&wl, &f);
 *         if ((st == WALK_VEC_OK) && (f.next == 0U)) { use(f.node); }
 *         if ((st == WALK_VEC_OK) && (f.next < child_count(f.node))) {
 *             c.node = child(f.node, f.next); c.next = 0U;
 *             f.next = f.next + 1U;
 *             st = walk_vec_push(&wl, &f);
 *             if (st == WALK_VEC_OK) { st = walk_vec_push(&wl, &c); }
 *         }
 *     }
 * The order matches the recursion: a frame is pushed back with its next
 * child before the child itself, so the child runs first. The loop ends
 * with st OK when the walk is complete, or FULL when the tree is deeper
 * than the worklist holds (the walk was cut short; report it).
 */

/* Status codes. */
typedef enum @N@_status_e {
    @U@_OK = 0,
    @U@_FULL = 1,
    @U@_EMPTY = 2,
    @U@_RANGE = 3,
    @U@_END = 4,
    @U@_ITER_INVALIDATED = 5,
    @U@_PAGE_FAULT = 6,
    @U@_EPOCH_LIMIT = 7,
    @U@_ERR_ARG = 8
} @N@_status_t;

/*
 * Geometry: pages (each with its own resident frame) and elements per page
 * (@U@_PER_PAGE = 1 << @U@_PAGE_SHIFT).
 */
enum {
    @U@_PAGES = @PAGES@,
    @U@_PER_PAGE = @PER@,
    @U@_PAGE_SHIFT = @SHIFT@
};

/*
 * The vector. Treat the fields as private. space is the caller's page
 * space; frames[f] is the page held by frame f; elements 0..len-1 are
 * live and cap is the capacity fixed by init.
 */
typedef struct @N@_s {
    t_page_space_t *space;
    @E@ frames[@U@_PAGES][@U@_PER_PAGE];
    t_u32 len;
    t_u32 cap;
} @N@_t;

/* An iterator: the next index to read and the epoch it was taken at. */
typedef struct @N@_iter_s {
    t_u32 index;
    t_page_count_t epoch;
} @N@_iter_t;

/*
 * Make v an empty vector over space, an initialised page space with at
 * most @U@_PAGES frames that no other container uses. ERR_ARG when v is
 * NULL or space is not an initialised space. Drop every iterator from before
 * an init first: the epoch of a space set up again starts at 0.
 */
@N@_status_t @N@_init(@N@_t *v, t_page_space_t *space);

/*
 * Append a copy of *in. FULL when len equals the capacity, checked before
 * EPOCH_LIMIT; EPOCH_LIMIT when the space's epoch cannot advance; PAGE_FAULT
 * when the page cannot be pinned or the space gives it a frame past
 * @U@_PAGES; ERR_ARG when v is not an initialised vector or in is NULL.
 */
@N@_status_t @N@_push(@N@_t *v, const @E@ *in);

/* Both store a copy of the element, and with it whatever it names:
 * @tartarus-resource keeps=@N@_push:in,@N@_set:in */

/*
 * Remove the last element and copy it to *out. EMPTY when len is 0;
 * EPOCH_LIMIT and PAGE_FAULT as for push; ERR_ARG when v is not an
 * initialised vector or out is NULL.
 */
@N@_status_t @N@_pop(@N@_t *v, @E@ *out);

/*
 * Copy element i to *out. RANGE when i >= len; PAGE_FAULT as for push;
 * ERR_ARG when v is not an initialised vector or out is NULL.
 */
@N@_status_t @N@_get(@N@_t *v, t_u32 i, @E@ *out);

/* Overwrite element i with *in. Statuses as for get (in for out). */
@N@_status_t @N@_set(@N@_t *v, t_u32 i, const @E@ *in);

/* @tartarus-resource acquire=@N@_pin_read,@N@_pin_write
 *     release=@N@_unpin key=i ok=@U@_OK */

/*
 * Pin the page of element i and write a pointer to the element to *out;
 * it stays valid until @N@_unpin(v, i), which must come before the element
 * is popped. Statuses as for get.
 */
@N@_status_t @N@_pin_read(@N@_t *v, t_u32 i, const @E@ **out);

/* As @N@_pin_read, for writing (the page becomes DIRTY). */
@N@_status_t @N@_pin_write(@N@_t *v, t_u32 i, @E@ **out);

/*
 * Release the pin a pin_read or pin_write of element i took; call it
 * exactly once per successful pin. Pins are counted per page: an extra
 * unpin takes away a pin another pin on the same page still holds. RANGE
 * when i >= the capacity; PAGE_FAULT when that page holds no pin; ERR_ARG
 * when v is not an initialised vector.
 */
@N@_status_t @N@_unpin(@N@_t *v, t_u32 i);

/* The number of elements; 0 when v is not an initialised vector. */
t_u32 @N@_len(const @N@_t *v);

/* The capacity fixed by init; 0 when v is not an initialised vector. */
t_u32 @N@_cap(const @N@_t *v);

/*
 * Remove every element and bump the epoch, even when v is already empty.
 * EPOCH_LIMIT when the space's epoch cannot advance; ERR_ARG when v is not
 * an initialised vector.
 */
@N@_status_t @N@_clear(@N@_t *v);

/*
 * OK when n more elements fit (len + n <= the capacity), FULL when they do
 * not; nothing is allocated or changed. ERR_ARG when v is not an
 * initialised vector.
 */
@N@_status_t @N@_reserve(const @N@_t *v, t_u32 n);

/*
 * Start *it at element 0, at the space's current epoch. ERR_ARG when v is
 * not an initialised vector or it is NULL.
 */
@N@_status_t @N@_iter_begin(const @N@_t *v, @N@_iter_t *it);

/*
 * Copy the next element, in index order, to *out. END when none is left;
 * ITER_INVALIDATED after a push, pop or clear since iter_begin; PAGE_FAULT
 * as for push; ERR_ARG when v is not an initialised vector or it or out is
 * NULL.
 */
@N@_status_t @N@_iter_next(@N@_t *v, @N@_iter_t *it, @E@ *out);
`

const vecSourceBody = `#include "@N@.h"

/*
 * Vector of @E@ elements (CP 7.6); the contract is in @N@.h. Invariants of
 * an initialised vector: cap is a multiple of @U@_PER_PAGE in
 * @U@_PER_PAGE..@PAGEDOC@ * @U@_PER_PAGE and every page below
 * cap / @U@_PER_PAGE exists in the space; len <= cap. Elements are reached
 * only as v->frames[frame][vec_index(i)] with the frame a pin returned,
 * and every internal pin is released before the function returns.
 */

/* The page that holds element i. */
static t_u32 vec_page(t_u32 i)
{
    return i >> (t_u32)@U@_PAGE_SHIFT;
}

/* The index of element i within its page. */
static t_u32 vec_index(t_u32 i)
{
    return i & ((t_u32)@U@_PER_PAGE - 1U);
}

/* T_TRUE when v is an initialised vector whose counts are consistent. */
static t_bool vec_valid(const @N@_t *v)
{
    t_bool ok = T_FALSE;
    const t_u32 most = @SLOTS@;

    if ((v != NULL) && (v->space != NULL) && (v->cap >= (t_u32)@U@_PER_PAGE)) {
        if ((v->cap <= most) && (vec_index(v->cap) == 0U) && (v->len <= v->cap)) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/*
 * Pin the page holding element i (below the capacity) and write the frame
 * that holds it to *frame. PAGE_FAULT when the pin fails or the frame is
 * past the vector's frames (the pin is released).
 */
static @N@_status_t vec_pin(@N@_t *v, t_u32 i, t_bool for_write, t_u32 *frame)
{
    @N@_status_t st = @U@_PAGE_FAULT;
    t_u32 f = 0U;
    t_page_status_t ps;

    t_assert((i < v->cap) ? T_TRUE : T_FALSE);
    ps = t_page_pin(v->space, vec_page(i), for_write, &f);
    if (ps != T_PAGE_OK) {
        st = @U@_PAGE_FAULT;
    } else if (f >= (t_u32)@U@_PAGES) {
        (void)t_page_unpin(v->space, vec_page(i));
        st = @U@_PAGE_FAULT;
    } else {
        *frame = f;
        st = @U@_OK;
    }
    return st;
}

/* Release the pin vec_pin took on the page holding element i. */
static void vec_unpin_page(@N@_t *v, t_u32 i)
{
    t_page_status_t ps = t_page_unpin(v->space, vec_page(i));

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

/* T_TRUE when space's epoch is at its last value (both words 0xFFFFFFFF): no change fits. */
static t_bool vec_epoch_spent(const t_page_space_t *space)
{
    t_page_count_t now = t_page_epoch(space);

    return ((now.hi & now.lo) == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE;
}

/* Advance the space's epoch after a structural change (checked beforehand). */
static void vec_bump(@N@_t *v)
{
    t_page_status_t ps = t_page_epoch_bump(v->space);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

@N@_status_t @N@_init(@N@_t *v, t_page_space_t *space)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((v != NULL) && (space != NULL)) {
        if (t_page_check_epoch(space, t_page_epoch(space)) == T_PAGE_OK) {
            /* The one read of a space field; t_page_pages gives the same value. */
            t_u32 pages = space->n_pages;

            if (pages > @LOGICAL@) {
                pages = @LOGICAL@;
            }
            v->space = space;
            v->len = 0U;
            v->cap = pages << (t_u32)@U@_PAGE_SHIFT;
            t_assert(vec_valid(v));
            st = @U@_OK;
        }
    }
    return st;
}

@N@_status_t @N@_push(@N@_t *v, const @E@ *in)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (in != NULL)) {
        if (v->len >= v->cap) {
            st = @U@_FULL;
        } else if (vec_epoch_spent(v->space) == T_TRUE) {
            st = @U@_EPOCH_LIMIT;
        } else {
            t_u32 i = v->len;
            t_u32 f = 0U;

            st = vec_pin(v, i, T_TRUE, &f);
            if (st == @U@_OK) {
                v->frames[f][vec_index(i)] = *in;
                vec_unpin_page(v, i);
                v->len = i + 1U;
                t_assert((v->len <= v->cap) ? T_TRUE : T_FALSE);
                vec_bump(v);
            }
        }
    }
    return st;
}

@N@_status_t @N@_pop(@N@_t *v, @E@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (out != NULL)) {
        if (v->len == 0U) {
            st = @U@_EMPTY;
        } else if (vec_epoch_spent(v->space) == T_TRUE) {
            st = @U@_EPOCH_LIMIT;
        } else {
            t_u32 i = v->len - 1U;
            t_u32 f = 0U;

            st = vec_pin(v, i, T_FALSE, &f);
            if (st == @U@_OK) {
                *out = v->frames[f][vec_index(i)];
                vec_unpin_page(v, i);
                v->len = i;
                t_assert((v->len < v->cap) ? T_TRUE : T_FALSE);
                vec_bump(v);
            }
        }
    }
    return st;
}

@N@_status_t @N@_get(@N@_t *v, t_u32 i, @E@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (out != NULL)) {
        if (i >= v->len) {
            st = @U@_RANGE;
        } else {
            t_u32 f = 0U;

            st = vec_pin(v, i, T_FALSE, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                *out = v->frames[f][vec_index(i)];
                vec_unpin_page(v, i);
            }
        }
    }
    return st;
}

@N@_status_t @N@_set(@N@_t *v, t_u32 i, const @E@ *in)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (in != NULL)) {
        if (i >= v->len) {
            st = @U@_RANGE;
        } else {
            t_u32 f = 0U;

            st = vec_pin(v, i, T_TRUE, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                v->frames[f][vec_index(i)] = *in;
                vec_unpin_page(v, i);
            }
        }
    }
    return st;
}

@N@_status_t @N@_pin_read(@N@_t *v, t_u32 i, const @E@ **out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (out != NULL)) {
        if (i >= v->len) {
            st = @U@_RANGE;
        } else {
            t_u32 f = 0U;

            st = vec_pin(v, i, T_FALSE, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                *out = &v->frames[f][vec_index(i)];
            }
        }
    }
    return st;
}

@N@_status_t @N@_pin_write(@N@_t *v, t_u32 i, @E@ **out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (out != NULL)) {
        if (i >= v->len) {
            st = @U@_RANGE;
        } else {
            t_u32 f = 0U;

            st = vec_pin(v, i, T_TRUE, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                *out = &v->frames[f][vec_index(i)];
            }
        }
    }
    return st;
}

@N@_status_t @N@_unpin(@N@_t *v, t_u32 i)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (vec_valid(v) == T_TRUE) {
        if (i >= v->cap) {
            st = @U@_RANGE;
        } else if (t_page_unpin(v->space, vec_page(i)) == T_PAGE_OK) {
            t_assert((vec_page(i) < @LOGICAL@) ? T_TRUE : T_FALSE);
            st = @U@_OK;
        } else {
            st = @U@_PAGE_FAULT;
        }
    }
    return st;
}

t_u32 @N@_len(const @N@_t *v)
{
    t_u32 n = 0U;

    if (vec_valid(v) == T_TRUE) {
        n = v->len;
    }
    return n;
}

t_u32 @N@_cap(const @N@_t *v)
{
    t_u32 n = 0U;

    if (vec_valid(v) == T_TRUE) {
        n = v->cap;
    }
    return n;
}

@N@_status_t @N@_clear(@N@_t *v)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (vec_valid(v) == T_TRUE) {
        if (vec_epoch_spent(v->space) == T_TRUE) {
            st = @U@_EPOCH_LIMIT;
        } else {
            v->len = 0U;
            vec_bump(v);
            t_assert(vec_valid(v));
            st = @U@_OK;
        }
    }
    return st;
}

@N@_status_t @N@_reserve(const @N@_t *v, t_u32 n)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (vec_valid(v) == T_TRUE) {
        st = (n <= (v->cap - v->len)) ? @U@_OK : @U@_FULL;
    }
    return st;
}

@N@_status_t @N@_iter_begin(const @N@_t *v, @N@_iter_t *it)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (it != NULL)) {
        it->index = 0U;
        it->epoch = t_page_epoch(v->space);
        st = @U@_OK;
    }
    return st;
}

@N@_status_t @N@_iter_next(@N@_t *v, @N@_iter_t *it, @E@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((vec_valid(v) == T_TRUE) && (it != NULL) && (out != NULL)) {
        if (t_page_check_epoch(v->space, it->epoch) != T_PAGE_OK) {
            st = @U@_ITER_INVALIDATED;
        } else if (it->index >= v->len) {
            st = @U@_END;
        } else {
            t_u32 i = it->index;
            t_u32 f = 0U;

            st = vec_pin(v, i, T_FALSE, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                *out = v->frames[f][vec_index(i)];
                vec_unpin_page(v, i);
                it->index = i + 1U;
                t_assert((it->index <= v->len) ? T_TRUE : T_FALSE);
            }
        }
    }
    return st;
}
`
