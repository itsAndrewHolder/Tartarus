package gen

import (
	"fmt"
	"strconv"
	"strings"
)

// ListKind is the `tartarus gen container --kind list` template (CP 7.24):
// a doubly linked list whose nodes live in a typed generational slot pool
// over a resident t_page space, linked by handles: packed t_u32 (Q19, Q39b)
// or, with --handle wide, two t_u32. core/t_list holds a reference instance
// of each form; `gen check` regenerates them and diffs the bytes.
const ListKind = "list"

// listPerPage is the number of node slots in one page (1 << listPageShift).
// A power of two keeps the slot-to-page split a shift and a mask, which
// CBMC encodes cheaply without division.
const (
	listPageShift = 3
	listPerPage   = 1 << listPageShift
)

// listMaxPages keeps every emitted enum constant within the 16-bit C89 int
// range (DOS lanes) and pages * listPerPage well inside the 20-bit slot field.
const listMaxPages = 32767

// listLongestSuffix is the longest identifier suffix the template appends to
// --name (upper-cased "_ITER_INVALIDATED"); every emitted identifier must fit
// the 31 significant characters of Dir 1.1 (Q40).
const listLongestSuffix = len("_ITER_INVALIDATED")

func init() {
	if err := DefaultRegistry.Register(ListKind, TemplateFunc(generateListTemplate)); err != nil {
		panic(err)
	}
}

// generateListTemplate emits <name>.h and <name>.c for a doubly linked list
// of --type payloads with --resident-cap pages of 8 slots each. A codec
// adds a spill binding.
func generateListTemplate(req ContainerRequest) ([]OutputFile, error) {
	if req.ResidentCap > listMaxPages {
		return nil, fmt.Errorf("%w: list template --resident-cap must be <= %d (16-bit C89 enum limit)", ErrUsage, listMaxPages)
	}
	if len(req.Name)+listLongestSuffix > 31 {
		return nil, fmt.Errorf("%w: list template --name %q is too long: %s%s exceeds 31 characters (use at most %d)",
			ErrUsage, req.Name, strings.ToUpper(req.Name), "_ITER_INVALIDATED", 31-listLongestSuffix)
	}
	upper := strings.ToUpper(req.Name)
	logical := "(t_u32)" + upper + "_PAGES"
	slotDoc := upper + "_PAGES * " + upper + "_PER_PAGE"
	if req.Codec != "none" {
		logical = "(t_u32)65536UL"
		slotDoc = "65536 * " + upper + "_PER_PAGE"
	}
	slots := logical + " * (t_u32)" + upper + "_PER_PAGE"
	r := strings.NewReplacer(append(handleTokens(req),
		"@SLOTS@", slots,
		"@SLOTDOC@", slotDoc,
		"@TYPEINC@", typeHeaderInclude(req),
		"@ZERO@", poolZeroInit(req.ElemType),
		"@N@", req.Name,
		"@U@", upper,
		"@R@", req.ElemType,
		"@PAGES@", strconv.Itoa(req.ResidentCap),
		"@PER@", strconv.Itoa(listPerPage),
		"@SHIFT@", strconv.Itoa(listPageShift),
	)...)
	guard := "TGEN_" + upper + "_H"
	hdr := "#ifndef " + guard + "\n#define " + guard + "\n" + r.Replace(selectHandleLines(listHeaderBody, req.Handle)) + "\n#endif /* " + guard + " */\n"
	src := r.Replace(handleSource(listSourceBody, req.Handle))
	if req.Codec != "none" {
		return spillContainer(req, hdr, src)
	}
	return []OutputFile{
		{RelPath: req.Name + ".h", Body: wrapLongLines(hdr, mapLineLimit)},
		{RelPath: req.Name + ".c", Body: wrapLongLines(src, mapLineLimit)},
	}, nil
}

const listHeaderBody = `
#include "tartarus.h"
#include "t_page.h"
@TYPEINC@
/*
 * Doubly linked list of @R@ payloads over a paged generational slot pool
@P  * (CP 7.24; Q19, Q39b). Nodes are addressed and linked exclusively by packed
@P  * t_u32 handles (never raw pointers), so a list survives page eviction and
@P  * removed node handles go stale: bits @U@_GEN_LSB.. hold the slot's
@P  * generation (12 bits, 1..@U@_GEN_MAX), bits 0..@U@_SLOT_BITS-1 the slot
@P  * index, and 0 is the null handle, which push and insert never return.
@W  * (CP 7.24; Q19, Q39b). Nodes are addressed and linked exclusively by
@W  * handles of two words (never raw pointers), so a list survives page
@W  * eviction and removed node handles go stale: slot is the slot index and
@W  * gen the slot's generation (32 bits, 1..4,294,967,295). A handle with
@W  * generation 0 is a null handle, which push and insert never return. Two
@W  * handles are the same when both words are equal.
 *
 * The caller owns the page table and sets up the space (t_page_space_init
 * with T_PAGE_OPS_NONE and at most @U@_PAGES frames; an instance with a
 * codec has @N@_start for a spill backend). The list owns the
 * typed frames and is the only user of the space. At most one page is
 * pinned internally at any time, so a
 * minimum cache of one resident frame works across multiple spilled pages
 * provided no get_read/get_write pin is outstanding. Multi-node link
 * updates record an undo log in the list header so a mid-operation
 * PAGE_FAULT rolls back without leaving a torn list.
 *
 * Operations on a null or out-of-range handle return @U@_STALE immediately
 * without flushing undo or touching the list. A handle of a used slot first
 * replays any pending undo and pins its page, so it can answer
@P  * @U@_PAGE_FAULT; when it is stale, @U@_STALE follows. Only release looks at
@P  * the slot alone: it replays nothing and does not see a stale handle.
@W  * @U@_PAGE_FAULT; when it is stale, @U@_STALE follows. Only release replays
@W  * nothing.
 *
 * Removing or popping a node advances its slot's generation, so every
 * handle to that node goes stale for good. No generation of a slot is used
@P  * twice: a slot freed at @U@_GEN_MAX retires and is not handed out again.
@P  * The price: a slot serves @U@_GEN_MAX nodes, so a list of 4,096 slots ends
@P  * after 16.7 million (4,096 * 4,095 = 16,773,120); from then on push and
@P  * insert_after answer @U@_FULL. init starts every generation again at 1.
@W  * twice: a slot freed at its last generation retires and is not handed out
@W  * again. A slot serves 4,294,967,295 nodes, so a list of 4,096 slots ends
@W  * after 17.6 million million (at a million a second: after 203 days); from
@W  * then on push answers @U@_FULL, and so does insert_after of a live
@W  * node. init starts every generation again at 1.
 *
 * Structural changes (push, pop, insert_after, remove, and
 * move_to_front of a non-first node) bump the space's epoch so live
 * iterators answer @U@_ITER_INVALIDATED.
 *
 * get_read and get_write pin the node's page and return a typed pointer to
 * its payload, valid until the matching @N@_release(l, h), which must come
 * before any mutating call. get_copy and put copy the payload by value and
 * leave nothing pinned.
 */

/* Status codes. */
typedef enum @N@_status_e {
    @U@_OK = 0,
    @U@_STALE = 1,
    @U@_FULL = 2,
    @U@_EMPTY = 3,
    @U@_END = 4,
    @U@_ITER_INVALIDATED = 5,
    @U@_PAGE_FAULT = 6,
    @U@_EPOCH_LIMIT = 7,
    @U@_ERR_ARG = 8
} @N@_status_t;

/*
 * Geometry: pages (each with its own resident frame) and node slots per
 * page (@U@_PER_PAGE = 1 << @U@_PAGE_SHIFT).
 */
enum {
    @U@_PAGES = @PAGES@,
    @U@_PER_PAGE = @PER@,
    @U@_PAGE_SHIFT = @SHIFT@
};

@P /* Handle layout (Q19): slot in bits 0..19, generation in bits 20..31. */
@P enum {
@P     @U@_SLOT_LSB = 0,
@P     @U@_SLOT_BITS = 20,
@P     @U@_GEN_LSB = 20,
@P     @U@_GEN_BITS = 12,
@P     @U@_GEN_MAX = 4095
@P };
@P
@P /* Slot metadata word: generation in bits 0..11, live bit at bit 12. */
@P enum {
@P     @U@_META_GEN_LSB = 0,
@P     @U@_META_LIVE_BIT = 12
@P };
@P
@P /* One list node stored inside a pool slot. Treat fields as private. */
@P typedef struct @N@_node_s {
@P     t_u32 prev;
@P     t_u32 next;
@P     @R@ payload;
@P } @N@_node_t;
@P
@P /* One pool slot of a page. Treat fields as private. */
@P typedef struct @N@_slot_s {
@P     t_u32 meta;
@P     t_u32 free_next;
@P     @N@_node_t rec;
@P } @N@_slot_t;
@P
@W /*
@W  * A handle: a slot index and the generation the slot had when push or
@W  * insert_after gave the handle out. The type belongs to this list alone:
@W  * neither a number nor the handle of another container compiles in its place.
@W  */
@W typedef struct @N@_handle_s {
@W     t_u32 slot;
@W     t_u32 gen;
@W } @N@_handle_t;
@W
@W /* One list node stored inside a pool slot. Treat fields as private. */
@W typedef struct @N@_node_s {
@W     @N@_handle_t prev;
@W     @N@_handle_t next;
@W     @R@ payload;
@W } @N@_node_t;
@W
@W /*
@W  * One pool slot of a page. Treat fields as private: gen is the generation, 0
@W  * once the slot has retired. A used slot without a node has 0xFFFFFFFF in
@W  * rec.prev.slot and, while it is free, the free-list link in rec.next.slot.
@W  */
@W typedef struct @N@_slot_s {
@W     t_u32 gen;
@W     @N@_node_t rec;
@W } @N@_slot_t;
@W
/*
 * The list. Treat fields as private. space is the caller's page space;
 * frames[f] is the page held by frame f; head and tail are the end handles
@P  * (0 when empty);
@W  * (null when empty);
 * free_head, high and live track the slot pool; undo_* holds rollback data
 * for a mid-operation page fault over a spill backend.
 */
typedef struct @N@_s {
    t_page_space_t *space;
    @N@_slot_t frames[@U@_PAGES][@U@_PER_PAGE];
    t_u32 free_head;
    t_u32 high;
    t_u32 live;
    @H@ head;
    @H@ tail;
    t_u32 undo_slot[3];
    @H@ undo_val[3];
    t_u32 undo_kind[3];
    t_u32 undo_len;
} @N@_t;

/* An iterator: the next node handle to yield and the epoch at begin. */
typedef struct @N@_iter_s {
    @H@ cur;
    t_page_count_t epoch;
} @N@_iter_t;

/*
 * Initialise l as an empty list over space, an initialised page space with
 * at most @U@_PAGES frames that no other container uses. ERR_ARG when l is
 * NULL or space is not an initialised space. Drop every handle from before
@P  * an init first: the generations start again, so it can name a new node.
@W  * an init first: the generations start again, so it can name a new node.
@W  * Drop every iterator too: the epoch of a space set up again starts at 0.
 */
@N@_status_t @N@_init(@N@_t *l, t_page_space_t *space);

/*
 * Insert a new node carrying *val at the front of l and write its non-null
 * handle to *out_h. FULL when no slot is left: none is free, and the next
 * new one is past the last (the list has @SLOTDOC@
 * slots) or on a page the space does not have; a retired slot counts as
 * used, so FULL can come with fewer live nodes than the list has slots.
@P  * EPOCH_LIMIT when the epoch cannot advance; PAGE_FAULT on pin failure;
@P  * ERR_ARG on NULL inputs.
@W  * EPOCH_LIMIT when the epoch cannot advance, checked before FULL; PAGE_FAULT
@W  * on pin failure; ERR_ARG on NULL inputs.
 */
@N@_status_t @N@_push_front(@N@_t *l, const @R@ *val, @H@ *out_h);

/*
 * Insert a new node carrying *val at the back of l and write its non-null
 * handle to *out_h. Statuses as for @N@_push_front.
 */
@N@_status_t @N@_push_back(@N@_t *l, const @R@ *val, @H@ *out_h);

/* These store a copy of the payload, and with it whatever it names:
 * @tartarus-resource keeps=@N@_push_front:val,@N@_push_back:val,
 *     @N@_insert_after:val,@N@_put:in */

/*
 * Remove the front node, copy its payload to *out, and free its slot as
 * @N@_remove does. EMPTY when l is empty; EPOCH_LIMIT, PAGE_FAULT and ERR_ARG
 * as for push_front.
 */
@N@_status_t @N@_pop_front(@N@_t *l, @R@ *out);

/*
 * Remove the back node, copy its payload to *out, and free its slot as
 * @N@_remove does. Statuses as for @N@_pop_front.
 */
@N@_status_t @N@_pop_back(@N@_t *l, @R@ *out);

/*
 * Insert a new node carrying *val immediately after live node h and write
 * its non-null handle to *out_h. STALE when h is null or stale (checked
 * before FULL and EPOCH_LIMIT): no node changes and *out_h is not written.
 * A stale h of a used slot first replays a pending undo, so it can answer
 * PAGE_FAULT. FULL, EPOCH_LIMIT, PAGE_FAULT and ERR_ARG as for push_front.
 */
@N@_status_t @N@_insert_after(@N@_t *l, @H@ h, const @R@ *val, @H@ *out_h);

/*
@P  * Unlink live node h from l, free its slot and advance the slot's
@P  * generation; at @U@_GEN_MAX the slot retires. STALE when h is null or
@W  * Unlink live node h from l, free its slot and advance the slot's
@W  * generation; at the last one the slot retires. STALE when h is null or
 * stale: no node changes. A stale h of a used slot first replays a pending
 * undo, so it can answer PAGE_FAULT. EPOCH_LIMIT, PAGE_FAULT and ERR_ARG as
 * for push_front.
 */
@N@_status_t @N@_remove(@N@_t *l, @H@ h);

/*
 * Move live node h to the front of l (LRU promotion). If h is already
 * first, returns OK without modifying links or the epoch. STALE when h is
 * null or stale: no node changes. A stale h of a used slot first replays a
 * pending undo, so it can answer PAGE_FAULT. EPOCH_LIMIT, PAGE_FAULT and
 * ERR_ARG as for push_front.
 */
@N@_status_t @N@_move_to_front(@N@_t *l, @H@ h);

@P /* Handle of the first node in l; 0 when l is empty or invalid. */
@W /* Handle of the first node in l; null when l is empty or invalid. */
@H@ @N@_first(const @N@_t *l);

@P /* Handle of the last node in l; 0 when l is empty or invalid. */
@W /* Handle of the last node in l; null when l is empty or invalid. */
@H@ @N@_last(const @N@_t *l);

/*
@P  * Write the handle of the node after h to *out_next (0 when h is last).
@W  * Write the handle of the node after h to *out_next (null when h is last).
 * STALE when h is null or stale (*out_next is not written); PAGE_FAULT,
 * ERR_ARG.
 */
@N@_status_t @N@_next(@N@_t *l, @H@ h, @H@ *out_next);

/*
@P  * Write the handle of the node before h to *out_prev (0 when h is first).
@W  * Write the handle of the node before h to *out_prev (null when h is first).
 * STALE when h is null or stale (*out_prev is not written); PAGE_FAULT,
 * ERR_ARG.
 */
@N@_status_t @N@_prev(@N@_t *l, @H@ h, @H@ *out_prev);

/* Number of live nodes in l; 0 when l is invalid. */
t_u32 @N@_len(const @N@_t *l);

/*
 * T_TRUE when h names a live node of l; T_FALSE otherwise, and also when a
 * page it needs cannot be pinned.
 */
t_bool @N@_is_live(@N@_t *l, @H@ h);

/* Copy the payload of live node h to *out. STALE, PAGE_FAULT, ERR_ARG. */
@N@_status_t @N@_get_copy(@N@_t *l, @H@ h, @R@ *out);

/* Overwrite the payload of live node h with *in. STALE, PAGE_FAULT, ERR_ARG. */
@N@_status_t @N@_put(@N@_t *l, @H@ h, const @R@ *in);

/* @tartarus-resource acquire=@N@_get_read,@N@_get_write
 *     release=@N@_release key=h ok=@U@_OK */

/*
 * Pin the page of live node h and write a const pointer to its payload to
 * *out; valid until @N@_release(l, h). STALE, PAGE_FAULT, ERR_ARG.
 */
@N@_status_t @N@_get_read(@N@_t *l, @H@ h, const @R@ **out);

/* As @N@_get_read, for writing (marks the page DIRTY). */
@N@_status_t @N@_get_write(@N@_t *l, @H@ h, @R@ **out);

/*
 * Release one pin taken by get_read or get_write on h. Call once per
@P  * successful get. It checks the slot and not the generation, and pins are
@P  * counted per page: an extra release, or one of a stale handle, takes away a
@P  * pin another get on the same page still holds. STALE when h is null, has
@P  * generation 0 or names a slot never handed out; PAGE_FAULT when the page
@P  * holds no pin; ERR_ARG when l is invalid.
@W  * successful get, before the node is removed: the handle of a removed node
@W  * is STALE here too, and the pin it took then stays. Pins are counted per
@W  * page: an extra release of a live node takes away the pin of another get on
@W  * the same page, or one that stayed. A release that answers OK reads the
@W  * generation, which counts as a hit. STALE when h does not name a live node;
@W  * PAGE_FAULT when its page holds no pin or, without one, cannot be read;
@W  * ERR_ARG when l is invalid.
 */
@N@_status_t @N@_release(@N@_t *l, @H@ h);

/* Start *it at the first node at the space's current epoch. ERR_ARG on NULL. */
@N@_status_t @N@_iter_begin(const @N@_t *l, @N@_iter_t *it);

/*
 * Write the next node handle in list order to *out_h. END when exhausted;
 * ITER_INVALIDATED after a structural change since iter_begin; PAGE_FAULT,
 * ERR_ARG.
 */
@N@_status_t @N@_iter_next(@N@_t *l, @N@_iter_t *it, @H@ *out_h);

@P /*
@P  * Pack slot and gen into a handle; 0 when slot >= 2^20 or gen is outside
@P  * 1..@U@_GEN_MAX.
@P  */
@P t_u32 @N@_handle_pack(t_u32 slot, t_u32 gen);
@P
@P /* Slot field (bits 0..19) of handle h. */
@P t_u32 @N@_handle_slot(t_u32 h);
@P
@P /* Generation field (bits 20..31) of handle h; 0 in no handle that push or
@P  * insert_after gave. */
@P t_u32 @N@_handle_gen(t_u32 h);
@P
@W /*
@W  * The handle of slot with generation gen; the null handle with both words 0
@W  * when gen is 0.
@W  */
@W @N@_handle_t @N@_handle_pack(t_u32 slot, t_u32 gen);
@W
@W /* The slot index of handle h. */
@W t_u32 @N@_handle_slot(@N@_handle_t h);
@W
@W /* The generation of handle h; 0 in no handle that push or insert_after gave. */
@W t_u32 @N@_handle_gen(@N@_handle_t h);
@W
@P /*
@P  * The generation after gen: gen + 1 for 1..@U@_GEN_MAX - 1, and 0 (none is
@P  * left) for any other gen.
@P  */
@W /*
@W  * The generation after gen: gen + 1 for 1..4,294,967,294, and 0 (none is
@W  * left) for any other gen.
@W  */
t_u32 @N@_gen_next(t_u32 gen);
`

const listSourceBody = `#include "@N@.h"

/*
 * Doubly linked list of @R@ payloads over a paged generational slot pool
 * (CP 7.24); contract in @N@.h. At most one page is pinned internally at
 * any point. Multi-node mutations record link patches in undo_* and commit
 * head/tail/live/high/free_head/epoch only after the final slot write.
@P  * Every slot below high is live, on the free list exactly once, or retired
@P  * (its metadata word is 0: generation 0, not live, on no list).
@W  * Every slot below high is live, on the free list exactly once, or retired
@W  * (generation 0, not live, on no list).
 */

/* Sentinel for the empty free list. */
static const t_u32 list_nil = (t_u32)0xFFFFFFFFUL;
@W
@W /* rec.prev.slot of a slot without a node; no slot index is that large. */
@W static const t_u32 list_unused = (t_u32)0xFFFFFFFFUL;
@W
@W /* The null handle. */
@W static const @N@_handle_t list_null = { 0U, 0U };

/* Link field tags stored in undo_kind[]. */
enum {
    LIST_UNDO_PREV = 0,
    LIST_UNDO_NEXT = 1
};

/* Prepared slot allocation (read-only phase before link updates). */
typedef struct list_alloc_s {
    t_u32 slot;
    t_u32 gen;
    t_u32 next_free;
    t_bool fresh;
} list_alloc_t;

/* Snapshot of a live node's slot index, generation and neighbour handles. */
typedef struct list_links_s {
    t_u32 slot;
    t_u32 gen;
    @H@ prev;
    @H@ next;
} list_links_t;

/* Total addressable slots. */
static t_u32 list_slots(void)
{
    return @SLOTS@;
}

/* Page holding slot. */
static t_u32 list_page(t_u32 slot)
{
    return slot >> (t_u32)@U@_PAGE_SHIFT;
}

/* Index of slot within its page. */
static t_u32 list_index(t_u32 slot)
{
    return slot & ((t_u32)@U@_PER_PAGE - 1U);
}

@P /* Generation field of a metadata word. */
@P static t_u32 list_meta_gen(t_u32 meta)
@P {
@P     return t_bits_get_u32(meta, (t_u32)@U@_META_GEN_LSB, (t_u32)@U@_GEN_BITS);
@P }
@P
@P /* Live bit of a metadata word (0 or 1). */
@P static t_u32 list_meta_live(t_u32 meta)
@P {
@P     return t_bits_get_u32(meta, (t_u32)@U@_META_LIVE_BIT, 1U);
@P }
@P
@P /* Compose a metadata word from generation and live bit. */
@P static t_u32 list_meta(t_u32 gen, t_u32 live)
@P {
@P     t_u32 m = t_bits_set_u32(0U, (t_u32)@U@_META_GEN_LSB, (t_u32)@U@_GEN_BITS, gen);
@P
@P     return t_bits_set_u32(m, (t_u32)@U@_META_LIVE_BIT, 1U, live);
@P }
@P
/* T_TRUE when l is an initialised list with consistent header fields. */
static t_bool list_valid(const @N@_t *l)
{
    if ((l == NULL) || (l->space == NULL) || (l->high > list_slots()) || (l->live > l->high)
            || (l->undo_len > 3U)
            || ((l->free_head != list_nil) && (l->free_head >= l->high))) {
        return T_FALSE;
    }
    return (((l->live == 0U) && (l->head@G@ == 0U) && (l->tail@G@ == 0U))
            || ((l->live > 0U) && (l->head@G@ != 0U) && (l->tail@G@ != 0U))) ? T_TRUE : T_FALSE;
}

/* Pin the page holding slot; FULL on BAD_PAGE, PAGE_FAULT otherwise. */
static @N@_status_t list_pin(@N@_t *l, t_u32 slot, t_bool for_write, t_u32 *frame)
{
    @N@_status_t st = @U@_PAGE_FAULT;
    t_u32 f = 0U;
    t_page_status_t ps;

    t_assert((slot < list_slots()) ? T_TRUE : T_FALSE);
    ps = t_page_pin(l->space, list_page(slot), for_write, &f);
    if (ps == T_PAGE_BAD_PAGE) {
        st = @U@_FULL;
    } else if (ps != T_PAGE_OK) {
        st = @U@_PAGE_FAULT;
    } else if (f >= (t_u32)@U@_PAGES) {
        (void)t_page_unpin(l->space, list_page(slot));
        st = @U@_PAGE_FAULT;
    } else {
        *frame = f;
        st = @U@_OK;
    }
    return st;
}

/* Release the pin list_pin took on slot's page. */
static void list_unpin(@N@_t *l, t_u32 slot)
{
    t_page_status_t ps = t_page_unpin(l->space, list_page(slot));

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

/* T_TRUE when space's epoch is at its last value (both words 0xFFFFFFFF): no change fits. */
static t_bool list_epoch_spent(const t_page_space_t *space)
{
    t_page_count_t now = t_page_epoch(space);

    return ((now.hi & now.lo) == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE;
}

/* Advance the space epoch after a structural change (checked beforehand). */
static void list_bump(@N@_t *l)
{
    t_page_status_t ps = t_page_epoch_bump(l->space);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

/* Non-mutating pre-check: T_TRUE when h has a non-zero gen and slot < high. */
static t_bool list_h_in_range(const @N@_t *l, @H@ h)
{
    return ((@N@_handle_gen(h) != 0U) && (@N@_handle_slot(h) < l->high)) ? T_TRUE : T_FALSE;
}

/* Replay pending undo entries LIFO until empty or a page fault occurs. */
static @N@_status_t list_flush_undo(@N@_t *l)
{
    @N@_status_t st = @U@_OK;

    if (l->undo_len != 0U) {
        t_u32 step;

        for (step = 0U; (step < 3U) && (l->undo_len > 0U) && (st == @U@_OK); ++step) {
            t_u32 k = l->undo_len - 1U;
            t_u32 slot = l->undo_slot[k];
            t_u32 f = 0U;

            t_assert((slot < l->high) ? T_TRUE : T_FALSE);
            st = list_pin(l, slot, T_TRUE, &f);
            if (st == @U@_FULL) {
                st = @U@_PAGE_FAULT;
            }
            if (st == @U@_OK) {
                t_u32 i = list_index(slot);

                if (l->undo_kind[k] == (t_u32)LIST_UNDO_PREV) {
                    l->frames[f][i].rec.prev = l->undo_val[k];
                } else {
                    l->frames[f][i].rec.next = l->undo_val[k];
                }
                list_unpin(l, slot);
                l->undo_len = k;
            }
        }
    }
    return st;
}

/* Pin live handle h; on OK leaves page pinned with *slot and *frame set. */
static @N@_status_t list_open(@N@_t *l, @H@ h, t_bool for_write, t_u32 *slot, t_u32 *frame)
{
    @N@_status_t st = @U@_STALE;
    t_u32 s = @N@_handle_slot(h);
    t_u32 gen = @N@_handle_gen(h);

    if ((gen >= 1U) && (s < l->high)) {
        t_u32 f = 0U;

        st = list_pin(l, s, for_write, &f);
        if (st == @U@_FULL) {
            st = @U@_PAGE_FAULT;
        } else if (st == @U@_OK) {
@P             t_u32 meta = l->frames[f][list_index(s)].meta;
@P
@P             if ((list_meta_live(meta) != 1U) || (list_meta_gen(meta) != gen)) {
@W             t_u32 i = list_index(s);
@W
@W             if ((l->frames[f][i].rec.prev.slot == list_unused) || (l->frames[f][i].gen != gen)) {
                list_unpin(l, s);
                st = @U@_STALE;
            } else {
@P                 t_assert((list_meta_gen(meta) >= 1U) ? T_TRUE : T_FALSE);
@W                 t_assert((l->live >= 1U) ? T_TRUE : T_FALSE);
                *slot = s;
                *frame = f;
            }
        } else {
            t_assert((st == @U@_PAGE_FAULT) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

/* Read live node h's slot, generation, prev and next; leaves nothing pinned. */
static @N@_status_t list_read_links(@N@_t *l, @H@ h, list_links_t *out)
{
    t_u32 s = 0U;
    t_u32 f = 0U;
    @N@_status_t st = list_open(l, h, T_FALSE, &s, &f);

    if (st == @U@_OK) {
        t_u32 i = list_index(s);

        out->slot = s;
@P         out->gen = list_meta_gen(l->frames[f][i].meta);
@W         out->gen = l->frames[f][i].gen;
        out->prev = l->frames[f][i].rec.prev;
        out->next = l->frames[f][i].rec.next;
        list_unpin(l, s);
        t_assert((out->gen >= 1U) ? T_TRUE : T_FALSE);
    }
    return st;
}

/* Update one prev/next field of live handle h, reading its pre-image into undo. */
static @N@_status_t list_write_link(@N@_t *l, @H@ h, t_u32 kind, @H@ new_val)
{
    t_u32 slot = @N@_handle_slot(h);
    t_u32 f = 0U;
    @N@_status_t st;

    t_assert(((slot < l->high) && (l->undo_len < 3U)) ? T_TRUE : T_FALSE);
    st = list_pin(l, slot, T_TRUE, &f);
    if (st == @U@_FULL) {
        st = @U@_PAGE_FAULT;
    }
    if (st == @U@_OK) {
        t_u32 i = list_index(slot);
        t_u32 k = l->undo_len;
        @H@ old_val;

        if (kind == (t_u32)LIST_UNDO_PREV) {
            old_val = l->frames[f][i].rec.prev;
            l->frames[f][i].rec.prev = new_val;
        } else {
            old_val = l->frames[f][i].rec.next;
            l->frames[f][i].rec.next = new_val;
        }
        list_unpin(l, slot);
        l->undo_slot[k] = slot;
        l->undo_val[k] = old_val;
        l->undo_kind[k] = kind;
        l->undo_len = k + 1U;
    }
    return st;
}

/* Prepare the next slot to allocate without mutating the list or pages. */
static @N@_status_t list_alloc_prepare(@N@_t *l, list_alloc_t *al)
{
    @N@_status_t st = @U@_OK;

    if (list_epoch_spent(l->space) == T_TRUE) {
        st = @U@_EPOCH_LIMIT;
    } else if (l->free_head == list_nil) {
        if ((l->high >= list_slots()) || (list_page(l->high) >= t_page_pages(l->space))) {
            st = @U@_FULL;
        } else {
            al->slot = l->high;
            al->gen = 1U;
            al->next_free = list_nil;
            al->fresh = T_TRUE;
        }
    } else {
        t_u32 s = l->free_head;
        t_u32 f = 0U;

        st = list_pin(l, s, T_FALSE, &f);
        if (st == @U@_FULL) {
            st = @U@_PAGE_FAULT;
        }
        if (st == @U@_OK) {
            t_u32 i = list_index(s);
@P             t_u32 meta = l->frames[f][i].meta;
@P
@P             t_assert((list_meta_live(meta) == 0U) ? T_TRUE : T_FALSE);
@P             al->slot = s;
@P             al->gen = list_meta_gen(meta);
@P             al->next_free = l->frames[f][i].free_next;
@W
@W             t_assert((l->frames[f][i].rec.prev.slot == list_unused) ? T_TRUE : T_FALSE);
@W             al->slot = s;
@W             al->gen = l->frames[f][i].gen;
@W             al->next_free = l->frames[f][i].rec.next.slot;
            al->fresh = T_FALSE;
            list_unpin(l, s);
@P             t_assert(((al->gen >= 1U) && (al->gen <= (t_u32)@U@_GEN_MAX)) ? T_TRUE : T_FALSE);
@W             t_assert((al->gen >= 1U) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

/* Write the new node slot and commit pool metadata; rolls back undo on fault. */
@P static @N@_status_t list_alloc_commit(@N@_t *l, const list_alloc_t *al, t_u32 prev_h,
@P                                       t_u32 next_h, const @R@ *val)
@W static @N@_status_t list_alloc_commit(@N@_t *l, const list_alloc_t *al, @H@ prev_h, @H@ next_h, const @R@ *val)
{
    t_u32 f = 0U;
    @N@_status_t st = list_pin(l, al->slot, T_TRUE, &f);

    if (st == @U@_FULL) {
        st = @U@_PAGE_FAULT;
    }
    if (st == @U@_OK) {
        t_u32 i = list_index(al->slot);

@P         t_assert(((al->gen >= 1U) && (al->gen <= (t_u32)@U@_GEN_MAX)) ? T_TRUE : T_FALSE);
@P         l->frames[f][i].meta = list_meta(al->gen, 1U);
@P         l->frames[f][i].free_next = list_nil;
@W         t_assert(((al->gen >= 1U) && (prev_h.slot != list_unused)) ? T_TRUE : T_FALSE);
@W         l->frames[f][i].gen = al->gen;
        l->frames[f][i].rec.prev = prev_h;
        l->frames[f][i].rec.next = next_h;
        l->frames[f][i].rec.payload = *val;
        list_unpin(l, al->slot);
        if (al->fresh == T_TRUE) {
            l->high = l->high + 1U;
        } else {
            l->free_head = al->next_free;
        }
        l->live = l->live + 1U;
        l->undo_len = 0U;
        list_bump(l);
    } else {
        (void)list_flush_undo(l);
    }
    return st;
}

/* Free a live node slot and commit pool metadata; rolls back undo on fault. */
static @N@_status_t list_free_slot(@N@_t *l, t_u32 slot, t_u32 gen)
{
    static const @R@ zero_rec = @ZERO@;
    t_u32 f = 0U;
    @N@_status_t st = list_pin(l, slot, T_TRUE, &f);

    if (st == @U@_FULL) {
        st = @U@_PAGE_FAULT;
    }
    if (st == @U@_OK) {
        t_u32 i = list_index(slot);
        t_u32 g = @N@_gen_next(gen);

        t_assert((l->live >= 1U) ? T_TRUE : T_FALSE);
        /* Generation 0: none is left, the slot retires off the free list. */
@P         l->frames[f][i].meta = list_meta(g, 0U);
@P         l->frames[f][i].free_next = (g != 0U) ? l->free_head : list_nil;
@P         l->frames[f][i].rec.prev = 0U;
@P         l->frames[f][i].rec.next = 0U;
@W         l->frames[f][i].gen = g;
@W         l->frames[f][i].rec.prev.slot = list_unused;
@W         l->frames[f][i].rec.prev.gen = 0U;
@W         l->frames[f][i].rec.next.slot = (g != 0U) ? l->free_head : list_nil;
@W         l->frames[f][i].rec.next.gen = 0U;
        l->frames[f][i].rec.payload = zero_rec;
        list_unpin(l, slot);
        if (g != 0U) {
            l->free_head = slot;
        }
        l->live = l->live - 1U;
        l->undo_len = 0U;
        list_bump(l);
    } else {
        (void)list_flush_undo(l);
    }
    return st;
}

@P t_u32 @N@_handle_pack(t_u32 slot, t_u32 gen)
@P {
@P     const t_u32 slot_limit = (t_u32)0x100000UL;
@P     t_u32 h = 0U;
@P
@P     if ((slot < slot_limit) && (gen >= 1U) && (gen <= (t_u32)@U@_GEN_MAX)) {
@P         h = t_bits_set_u32(0U, (t_u32)@U@_SLOT_LSB, (t_u32)@U@_SLOT_BITS, slot);
@P         h = t_bits_set_u32(h, (t_u32)@U@_GEN_LSB, (t_u32)@U@_GEN_BITS, gen);
@P     }
@P     return h;
@P }
@P
@P t_u32 @N@_handle_slot(t_u32 h)
@P {
@P     return t_bits_get_u32(h, (t_u32)@U@_SLOT_LSB, (t_u32)@U@_SLOT_BITS);
@P }
@P
@P t_u32 @N@_handle_gen(t_u32 h)
@P {
@P     return t_bits_get_u32(h, (t_u32)@U@_GEN_LSB, (t_u32)@U@_GEN_BITS);
@P }
@P
@W @N@_handle_t @N@_handle_pack(t_u32 slot, t_u32 gen)
@W {
@W     @N@_handle_t h = { 0U, 0U };
@W
@W     if (gen != 0U) {
@W         h.slot = slot;
@W         h.gen = gen;
@W     }
@W     return h;
@W }
@W
@W t_u32 @N@_handle_slot(@N@_handle_t h)
@W {
@W     return h.slot;
@W }
@W
@W t_u32 @N@_handle_gen(@N@_handle_t h)
@W {
@W     return h.gen;
@W }
@W
t_u32 @N@_gen_next(t_u32 gen)
{
@W     /* A slot freed at the last generation retires. */
@W     const t_u32 last = (t_u32)0xFFFFFFFFUL;
    t_u32 g = 0U;

@P     if ((gen >= 1U) && (gen < (t_u32)@U@_GEN_MAX)) {
@W     if ((gen >= 1U) && (gen < last)) {
        g = gen + 1U;
    }
    return g;
}

@N@_status_t @N@_init(@N@_t *l, t_page_space_t *space)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((l != NULL) && (space != NULL)) {
        if (t_page_check_epoch(space, t_page_epoch(space)) == T_PAGE_OK) {
            l->space = space;
            l->free_head = list_nil;
            l->high = 0U;
            l->live = 0U;
            l->head = @NUL@;
            l->tail = @NUL@;
            l->undo_slot[0] = 0U;
            l->undo_slot[1] = 0U;
            l->undo_slot[2] = 0U;
            l->undo_val[0] = @NUL@;
            l->undo_val[1] = @NUL@;
            l->undo_val[2] = @NUL@;
            l->undo_kind[0] = 0U;
            l->undo_kind[1] = 0U;
            l->undo_kind[2] = 0U;
            l->undo_len = 0U;
            t_assert(list_valid(l));
            st = @U@_OK;
        }
    }
    return st;
}

@N@_status_t @N@_push_front(@N@_t *l, const @R@ *val, @H@ *out_h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (val != NULL) && (out_h != NULL)) {
        st = list_flush_undo(l);
        if (st == @U@_OK) {
            list_alloc_t al;

            st = list_alloc_prepare(l, &al);
            if (st == @U@_OK) {
                @H@ new_h = @N@_handle_pack(al.slot, al.gen);
                @H@ old_head = l->head;

                t_assert((new_h@G@ != 0U) ? T_TRUE : T_FALSE);
                if (old_head@G@ != 0U) {
                    st = list_write_link(l, old_head, (t_u32)LIST_UNDO_PREV, new_h);
                }
                if (st == @U@_OK) {
                    st = list_alloc_commit(l, &al, @NUL@, old_head, val);
                }
                if (st == @U@_OK) {
                    l->head = new_h;
                    if (old_head@G@ == 0U) {
                        l->tail = new_h;
                    }
                    *out_h = new_h;
                }
            }
        }
    }
    return st;
}

@N@_status_t @N@_push_back(@N@_t *l, const @R@ *val, @H@ *out_h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (val != NULL) && (out_h != NULL)) {
        st = list_flush_undo(l);
        if (st == @U@_OK) {
            list_alloc_t al;

            st = list_alloc_prepare(l, &al);
            if (st == @U@_OK) {
                @H@ new_h = @N@_handle_pack(al.slot, al.gen);
                @H@ old_tail = l->tail;

                t_assert((new_h@G@ != 0U) ? T_TRUE : T_FALSE);
                if (old_tail@G@ != 0U) {
                    st = list_write_link(l, old_tail, (t_u32)LIST_UNDO_NEXT, new_h);
                }
                if (st == @U@_OK) {
                    st = list_alloc_commit(l, &al, old_tail, @NUL@, val);
                }
                if (st == @U@_OK) {
                    l->tail = new_h;
                    if (old_tail@G@ == 0U) {
                        l->head = new_h;
                    }
                    *out_h = new_h;
                }
            }
        }
    }
    return st;
}

@N@_status_t @N@_pop_front(@N@_t *l, @R@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (out != NULL)) {
        st = list_flush_undo(l);
        if (st == @U@_OK) {
            if (l->head@G@ == 0U) {
                st = @U@_EMPTY;
            } else if (list_epoch_spent(l->space) == T_TRUE) {
                st = @U@_EPOCH_LIMIT;
            } else {
                @H@ h = l->head;
                t_u32 s = 0U;
                t_u32 f = 0U;

                st = list_open(l, h, T_FALSE, &s, &f);
                if (st == @U@_OK) {
                    t_u32 i = list_index(s);
@P                     t_u32 gen = list_meta_gen(l->frames[f][i].meta);
@W                     t_u32 gen = l->frames[f][i].gen;
                    @H@ next_h = l->frames[f][i].rec.next;
                    @R@ val = l->frames[f][i].rec.payload;

                    list_unpin(l, s);
                    t_assert((gen >= 1U) ? T_TRUE : T_FALSE);
                    if (next_h@G@ != 0U) {
                        st = list_write_link(l, next_h, (t_u32)LIST_UNDO_PREV, @NUL@);
                    }
                    if (st == @U@_OK) {
                        st = list_free_slot(l, s, gen);
                    }
                    if (st == @U@_OK) {
                        l->head = next_h;
                        if (next_h@G@ == 0U) {
                            l->tail = @NUL@;
                        }
                        *out = val;
                    }
                }
            }
        }
    }
    return st;
}

@N@_status_t @N@_pop_back(@N@_t *l, @R@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (out != NULL)) {
        st = list_flush_undo(l);
        if (st == @U@_OK) {
            if (l->tail@G@ == 0U) {
                st = @U@_EMPTY;
            } else if (list_epoch_spent(l->space) == T_TRUE) {
                st = @U@_EPOCH_LIMIT;
            } else {
                @H@ h = l->tail;
                t_u32 s = 0U;
                t_u32 f = 0U;

                st = list_open(l, h, T_FALSE, &s, &f);
                if (st == @U@_OK) {
                    t_u32 i = list_index(s);
@P                     t_u32 gen = list_meta_gen(l->frames[f][i].meta);
@W                     t_u32 gen = l->frames[f][i].gen;
                    @H@ prev_h = l->frames[f][i].rec.prev;
                    @R@ val = l->frames[f][i].rec.payload;

                    list_unpin(l, s);
                    t_assert((gen >= 1U) ? T_TRUE : T_FALSE);
                    if (prev_h@G@ != 0U) {
                        st = list_write_link(l, prev_h, (t_u32)LIST_UNDO_NEXT, @NUL@);
                    }
                    if (st == @U@_OK) {
                        st = list_free_slot(l, s, gen);
                    }
                    if (st == @U@_OK) {
                        l->tail = prev_h;
                        if (prev_h@G@ == 0U) {
                            l->head = @NUL@;
                        }
                        *out = val;
                    }
                }
            }
        }
    }
    return st;
}

@N@_status_t @N@_insert_after(@N@_t *l, @H@ h, const @R@ *val, @H@ *out_h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (val != NULL) && (out_h != NULL)) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            list_links_t lnk;

            st = list_read_links(l, h, &lnk);
            if (st == @U@_OK) {
                list_alloc_t al;

                st = list_alloc_prepare(l, &al);
                if (st == @U@_OK) {
                    @H@ new_h = @N@_handle_pack(al.slot, al.gen);

                    t_assert((new_h@G@ != 0U) ? T_TRUE : T_FALSE);
                    st = list_write_link(l, h, (t_u32)LIST_UNDO_NEXT, new_h);
                    if ((st == @U@_OK) && (lnk.next@G@ != 0U)) {
                        st = list_write_link(l, lnk.next, (t_u32)LIST_UNDO_PREV, new_h);
                        if (st != @U@_OK) {
                            (void)list_flush_undo(l);
                        }
                    }
                    if (st == @U@_OK) {
                        st = list_alloc_commit(l, &al, h, lnk.next, val);
                    }
                    if (st == @U@_OK) {
                        if (lnk.next@G@ == 0U) {
                            l->tail = new_h;
                        }
                        *out_h = new_h;
                    }
                }
            }
        }
    }
    return st;
}

@N@_status_t @N@_remove(@N@_t *l, @H@ h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (list_valid(l) == T_TRUE) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            list_links_t lnk;

            st = list_read_links(l, h, &lnk);
            if (st == @U@_OK) {
                if (list_epoch_spent(l->space) == T_TRUE) {
                    st = @U@_EPOCH_LIMIT;
                } else {
                    t_assert((l->live >= 1U) ? T_TRUE : T_FALSE);
                    if (lnk.prev@G@ != 0U) {
                        st = list_write_link(l, lnk.prev, (t_u32)LIST_UNDO_NEXT, lnk.next);
                    }
                    if ((st == @U@_OK) && (lnk.next@G@ != 0U)) {
                        st = list_write_link(l, lnk.next, (t_u32)LIST_UNDO_PREV, lnk.prev);
                        if (st != @U@_OK) {
                            (void)list_flush_undo(l);
                        }
                    }
                    if (st == @U@_OK) {
                        st = list_free_slot(l, lnk.slot, lnk.gen);
                    }
                    if (st == @U@_OK) {
                        if (lnk.prev@G@ == 0U) {
                            l->head = lnk.next;
                        }
                        if (lnk.next@G@ == 0U) {
                            l->tail = lnk.prev;
                        }
                    }
                }
            }
        }
    }
    return st;
}

@N@_status_t @N@_move_to_front(@N@_t *l, @H@ h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (list_valid(l) == T_TRUE) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            list_links_t lnk;

            st = list_read_links(l, h, &lnk);
            if ((st == @U@_OK) && (lnk.prev@G@ != 0U)) {
                if (list_epoch_spent(l->space) == T_TRUE) {
                    st = @U@_EPOCH_LIMIT;
                } else {
                    @H@ old_head = l->head;

@P                     t_assert(((old_head != 0U) && (old_head != h)) ? T_TRUE : T_FALSE);
@W                     t_assert(((old_head.gen != 0U) && (old_head.slot != h.slot)) ? T_TRUE : T_FALSE);
                    st = list_write_link(l, lnk.prev, (t_u32)LIST_UNDO_NEXT, lnk.next);
                    if ((st == @U@_OK) && (lnk.next@G@ != 0U)) {
                        st = list_write_link(l, lnk.next, (t_u32)LIST_UNDO_PREV, lnk.prev);
                        if (st != @U@_OK) {
                            (void)list_flush_undo(l);
                        }
                    }
                    if (st == @U@_OK) {
                        st = list_write_link(l, old_head, (t_u32)LIST_UNDO_PREV, h);
                        if (st != @U@_OK) {
                            (void)list_flush_undo(l);
                        }
                    }
                    if (st == @U@_OK) {
                        t_u32 f = 0U;

                        st = list_pin(l, lnk.slot, T_TRUE, &f);
                        if (st == @U@_FULL) {
                            st = @U@_PAGE_FAULT;
                        }
                        if (st == @U@_OK) {
                            t_u32 i = list_index(lnk.slot);

                            l->frames[f][i].rec.prev = @NUL@;
                            l->frames[f][i].rec.next = old_head;
                            list_unpin(l, lnk.slot);
                            l->head = h;
                            if (lnk.next@G@ == 0U) {
                                l->tail = lnk.prev;
                            }
                            l->undo_len = 0U;
                            list_bump(l);
                        } else {
                            (void)list_flush_undo(l);
                        }
                    }
                }
            }
        }
    }
    return st;
}

@H@ @N@_first(const @N@_t *l)
{
    @H@ h = @NUL@;

    if (list_valid(l) == T_TRUE) {
        h = l->head;
    }
    return h;
}

@H@ @N@_last(const @N@_t *l)
{
    @H@ h = @NUL@;

    if (list_valid(l) == T_TRUE) {
        h = l->tail;
    }
    return h;
}

@N@_status_t @N@_next(@N@_t *l, @H@ h, @H@ *out_next)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (out_next != NULL)) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            list_links_t lnk;

            st = list_read_links(l, h, &lnk);
            if (st == @U@_OK) {
                t_assert((lnk.gen >= 1U) ? T_TRUE : T_FALSE);
                *out_next = lnk.next;
            }
        }
    }
    return st;
}

@N@_status_t @N@_prev(@N@_t *l, @H@ h, @H@ *out_prev)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (out_prev != NULL)) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            list_links_t lnk;

            st = list_read_links(l, h, &lnk);
            if (st == @U@_OK) {
                t_assert((lnk.gen >= 1U) ? T_TRUE : T_FALSE);
                *out_prev = lnk.prev;
            }
        }
    }
    return st;
}

t_u32 @N@_len(const @N@_t *l)
{
    t_u32 n = 0U;

    if (list_valid(l) == T_TRUE) {
        n = l->live;
    }
    return n;
}

t_bool @N@_is_live(@N@_t *l, @H@ h)
{
    t_bool live = T_FALSE;

    if ((list_valid(l) == T_TRUE) && (list_h_in_range(l, h) == T_TRUE)) {
        if (list_flush_undo(l) == @U@_OK) {
            t_u32 s = 0U;
            t_u32 f = 0U;

            if (list_open(l, h, T_FALSE, &s, &f) == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                list_unpin(l, s);
                live = T_TRUE;
            }
        }
    }
    return live;
}

@N@_status_t @N@_get_copy(@N@_t *l, @H@ h, @R@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (out != NULL)) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            t_u32 s = 0U;
            t_u32 f = 0U;

            st = list_open(l, h, T_FALSE, &s, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                *out = l->frames[f][list_index(s)].rec.payload;
                list_unpin(l, s);
            }
        }
    }
    return st;
}

@N@_status_t @N@_put(@N@_t *l, @H@ h, const @R@ *in)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (in != NULL)) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            t_u32 s = 0U;
            t_u32 f = 0U;

            st = list_open(l, h, T_TRUE, &s, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                l->frames[f][list_index(s)].rec.payload = *in;
                list_unpin(l, s);
            }
        }
    }
    return st;
}

@N@_status_t @N@_get_read(@N@_t *l, @H@ h, const @R@ **out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (out != NULL)) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            t_u32 s = 0U;
            t_u32 f = 0U;

            st = list_open(l, h, T_FALSE, &s, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                *out = &l->frames[f][list_index(s)].rec.payload;
            }
        }
    }
    return st;
}

@N@_status_t @N@_get_write(@N@_t *l, @H@ h, @R@ **out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (out != NULL)) {
        if (list_h_in_range(l, h) != T_TRUE) {
            st = @U@_STALE;
        } else {
            st = list_flush_undo(l);
        }
        if (st == @U@_OK) {
            t_u32 s = 0U;
            t_u32 f = 0U;

            st = list_open(l, h, T_TRUE, &s, &f);
            if (st == @U@_OK) {
                t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
                *out = &l->frames[f][list_index(s)].rec.payload;
            }
        }
    }
    return st;
}

@N@_status_t @N@_release(@N@_t *l, @H@ h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (list_valid(l) == T_TRUE) {
        t_u32 slot = @N@_handle_slot(h);

        if ((@N@_handle_gen(h) == 0U) || (slot >= l->high)) {
            st = @U@_STALE;
@P         } else if (t_page_unpin(l->space, list_page(slot)) == T_PAGE_OK) {
@P             t_assert((slot < list_slots()) ? T_TRUE : T_FALSE);
@P             st = @U@_OK;
@P         } else {
@P             st = @U@_PAGE_FAULT;
@P         }
@W         } else {
@W             /* Give the pin back first: at the pin limit no second one fits. */
@W             const t_u32 page = list_page(slot);
@W             t_bool held = (t_page_unpin(l->space, page) == T_PAGE_OK) ? T_TRUE : T_FALSE;
@W             t_u32 f = 0U;
@W
@W             st = list_open(l, h, T_FALSE, &slot, &f);
@W             if ((st == @U@_STALE) && (held == T_TRUE)) {
@W                 /* Not this node's pin: take it back for the get that holds it. */
@W                 t_page_status_t ps = t_page_pin(l->space, page, T_FALSE, &f);
@W
@W                 t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
@W             }
@W             if (st == @U@_OK) {
@W                 list_unpin(l, slot);
@W                 st = (held == T_TRUE) ? @U@_OK : @U@_PAGE_FAULT;
@W             }
@W         }
    }
    return st;
}

@N@_status_t @N@_iter_begin(const @N@_t *l, @N@_iter_t *it)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (it != NULL)) {
        it->cur = l->head;
        it->epoch = t_page_epoch(l->space);
        st = @U@_OK;
    }
    return st;
}

@N@_status_t @N@_iter_next(@N@_t *l, @N@_iter_t *it, @H@ *out_h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((list_valid(l) == T_TRUE) && (it != NULL) && (out_h != NULL)) {
        if (t_page_check_epoch(l->space, it->epoch) != T_PAGE_OK) {
            st = @U@_ITER_INVALIDATED;
        } else if (it->cur@G@ == 0U) {
            st = @U@_END;
        } else {
            st = list_flush_undo(l);
            if (st == @U@_OK) {
                @H@ h = it->cur;
                list_links_t lnk;

                st = list_read_links(l, h, &lnk);
                if (st == @U@_OK) {
                    t_assert((h@G@ != 0U) ? T_TRUE : T_FALSE);
                    it->cur = lnk.next;
                    *out_h = h;
                }
            }
        }
    }
    return st;
}
`
