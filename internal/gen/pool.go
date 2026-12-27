package gen

import (
	"fmt"
	"strconv"
	"strings"
)

// PoolKind is the `tartarus gen container --kind pool` template (CP 7.5):
// a typed pool of fixed-size records over a resident t_page space, addressed
// by generational handles: packed t_u32 (Q19) or, with --handle wide, two
// t_u32. core/t_pool holds a reference instance of each form; `gen check`
// regenerates them and diffs the bytes.
const PoolKind = "pool"

// poolPerPage is the number of record slots in one page (1 << poolPageShift).
// It is a template constant so the handle slot field (20 bits) bounds the page
// count, not the record size; a power of two keeps the slot-to-page split a
// shift and a mask, which CBMC encodes far more cheaply than a division.
const (
	poolPageShift = 4
	poolPerPage   = 1 << poolPageShift
)

// poolMaxPages keeps every emitted enum constant within the 16-bit C89 int
// range (DOS lanes) and pages * poolPerPage well inside the 20-bit slot field.
const poolMaxPages = 32767

// poolLongestSuffix is the longest identifier suffix the template appends to
// --name (upper-cased "_ITER_INVALIDATED"); every emitted identifier must fit
// the 31 significant characters of Dir 1.1 (Q40).
const poolLongestSuffix = len("_ITER_INVALIDATED")

func init() {
	if err := DefaultRegistry.Register(PoolKind, TemplateFunc(generatePoolTemplate)); err != nil {
		panic(err)
	}
}

// generatePoolTemplate emits <name>.h and <name>.c for a pool of --type
// records with --resident-cap pages of 16 slots each. A codec adds a spill binding.
func generatePoolTemplate(req ContainerRequest) ([]OutputFile, error) {
	if req.ResidentCap > poolMaxPages {
		return nil, fmt.Errorf("%w: pool template --resident-cap must be <= %d (16-bit C89 enum limit)", ErrUsage, poolMaxPages)
	}
	if len(req.Name)+poolLongestSuffix > 31 {
		return nil, fmt.Errorf("%w: pool template --name %q is too long: %s%s exceeds 31 characters (use at most %d)",
			ErrUsage, req.Name, strings.ToUpper(req.Name), "_ITER_INVALIDATED", 31-poolLongestSuffix)
	}
	upper := strings.ToUpper(req.Name)
	logical := "(t_u32)" + upper + "_PAGES"
	slots := logical + " * (t_u32)" + upper + "_PER_PAGE"
	capDoc := "min(pages in the space, " + upper + "_PAGES) * " + upper + "_PER_PAGE"
	slotDoc := upper + "_PAGES * " + upper + "_PER_PAGE"
	if req.Codec != "none" {
		logical = "(t_u32)65536UL"
		slots = "(t_u32)0x100000UL"
		capDoc = "min(pages in the space, 65536) * " + upper + "_PER_PAGE"
		slotDoc = "2^20"
	}
	r := strings.NewReplacer(append(handleTokens(req),
		"@LOGICAL@", logical,
		"@SLOTS@", slots,
		"@CAPDOC@", capDoc,
		"@SLOTDOC@", slotDoc,
		"@TYPEINC@", typeHeaderInclude(req),
		"@ZERO@", poolZeroInit(req.ElemType),
		"@N@", req.Name,
		"@U@", strings.ToUpper(req.Name),
		"@R@", req.ElemType,
		"@PAGES@", strconv.Itoa(req.ResidentCap),
		"@PER@", strconv.Itoa(poolPerPage),
		"@SHIFT@", strconv.Itoa(poolPageShift),
	)...)
	guard := "TGEN_" + strings.ToUpper(req.Name) + "_H"
	hdr := "#ifndef " + guard + "\n#define " + guard + "\n" + r.Replace(selectHandleLines(poolHeaderBody, req.Handle)) + "\n#endif /* " + guard + " */\n"
	src := r.Replace(handleSource(poolSourceBody, req.Handle))
	if req.Handle == HandleWide {
		hdr, src = wrapLongLines(hdr, mapLineLimit), wrapLongLines(src, mapLineLimit)
	}
	if req.Codec != "none" {
		return spillContainer(req, hdr, src)
	}
	return []OutputFile{
		{RelPath: req.Name + ".h", Body: hdr},
		{RelPath: req.Name + ".c", Body: src},
	}, nil
}

// poolScalarTypes are record type spellings that take a scalar zero
// initializer; any other spelling without '*' is taken to be an aggregate
// (struct, union or array typedef) and gets {0}.
var poolScalarTypes = map[string]bool{
	"t_u8": true, "t_u16": true, "t_u32": true, "t_i8": true, "t_i16": true, "t_i32": true,
	"t_bool": true, "char": true, "signed char": true, "unsigned char": true, "short": true,
	"unsigned short": true, "int": true, "unsigned": true, "unsigned int": true, "long": true,
	"unsigned long": true, "float": true, "double": true, "long double": true,
}

// poolZeroInit is the initializer of the static const record alloc copies
// into a new slot: explicit, so no tool reads it as unassigned.
func poolZeroInit(elemType string) string {
	switch {
	case strings.Contains(elemType, "*"):
		return "NULL"
	case poolScalarTypes[elemType]:
		return "(" + elemType + ")0"
	default:
		return "{0}"
	}
}

const poolHeaderBody = `
#include "tartarus.h"
#include "t_page.h"
@TYPEINC@
/*
 * Pool of @R@ records over a resident page space (CP 7.5; Q19, Q39).
@P  * A record is named by a packed t_u32 handle, never by a pointer, so a
@P  * pool survives page eviction: bits @U@_GEN_LSB.. hold the slot's
@P  * generation (12 bits, 1..@U@_GEN_MAX), bits 0..@U@_SLOT_BITS-1 the slot
@P  * index, and 0 is the null handle, which alloc never returns.
@W  * A record is named by a handle of two words, never by a pointer, so a
@W  * pool survives page eviction: slot is the slot index and gen the slot's
@W  * generation (32 bits, 1..4,294,967,295). A handle with generation 0 is a
@W  * null handle, which alloc never returns. Two handles are the same when
@W  * both words are equal.
 *
 * The caller owns the page table and sets up the space (t_page_space_init
 * with T_PAGE_OPS_NONE and at most @U@_PAGES frames); the pool owns the
 * typed frames, @U@_PAGES pages of @U@_PER_PAGE slots, and is the only
 * user of the space. Slot s lives in page s / @U@_PER_PAGE, so the pool
 * holds up to @CAPDOC@ records.
@P  * Each slot keeps its metadata (generation, live bit, free-list link) in
@W  * Each slot keeps its metadata (generation, live mark, free-list link) in
 * the pool's pages beside the record. alloc reuses the most recently freed
 * slot; when none is free it hands out the next slot never used, in index
 * order.
 *
 * free advances the slot's generation, so every handle to the freed record
 * goes stale for good: is_live answers T_FALSE, get, put and free answer
 * @U@_STALE (PAGE_FAULT when its page cannot be pinned), and a double free
@P  * is a stale free. No generation of a slot is
@P  * used twice: a slot freed at @U@_GEN_MAX retires and is not handed out
@P  * again. The price: a slot serves @U@_GEN_MAX allocations, so a pool of
@P  * 4,096 slots ends after 16.7 million (4,096 * 4,095 = 16,773,120); from
@P  * then on alloc answers @U@_FULL. init starts every generation again at 1.
@W  * is a stale free. No generation of a slot is used twice: a slot freed at
@W  * its last generation retires and is not handed out again. A slot serves
@W  * 4,294,967,295 allocations, so a pool of 4,096 slots ends after 17.6
@W  * million million (at a million a second: after 203 days); from then on
@W  * alloc answers @U@_FULL. init starts every generation again at 1.
 *
 * alloc and free are structural changes: they bump the space's epoch, and
 * an iterator taken before one answers @U@_ITER_INVALIDATED.
 *
 * get_read and get_write pin the record's page and give a pointer into it;
 * the pointer is valid until the matching release, which must come before
 * the record is freed. get_copy and put copy the whole record and leave
 * nothing pinned. A failed call writes no output and changes no record,
@P  * handle or count of the pool; it may pin and release a page, which moves
@P  * the counters of the space and, with a spill backend, which pages are
@P  * resident.
@W  * handle or count of the pool; it may pin and release a page, which moves
@W  * the counters of the space, can mark that page DIRTY (a stale put, free or
@W  * get_write does) and, with a spill backend, moves which pages are resident.
 */

/* Status codes. */
typedef enum @N@_status_e {
    @U@_OK = 0,
    @U@_STALE = 1,
    @U@_FULL = 2,
    @U@_END = 3,
    @U@_ITER_INVALIDATED = 4,
    @U@_PAGE_FAULT = 5,
    @U@_EPOCH_LIMIT = 6,
    @U@_ERR_ARG = 7
} @N@_status_t;

/*
 * Geometry: pages (each with its own resident frame) and slots per page
 * (@U@_PER_PAGE = 1 << @U@_PAGE_SHIFT).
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
@P /*
@P  * One slot of a page. Treat the fields as private: meta holds the
@P  * generation and the live bit, next the free-list link of a free slot.
@P  */
@P typedef struct @N@_slot_s {
@P     t_u32 meta;
@P     t_u32 next;
@P     @R@ rec;
@P } @N@_slot_t;
@P
@W /*
@W  * A handle: a slot index and the generation the slot had when alloc gave the
@W  * handle out. The type belongs to this pool alone: neither a number nor the
@W  * handle of another container compiles in its place.
@W  */
@W typedef struct @N@_handle_s {
@W     t_u32 slot;
@W     t_u32 gen;
@W } @N@_handle_t;
@W
@W /*
@W  * One slot of a page. Treat the fields as private: gen is the generation, 0
@W  * once the slot has retired; next is 0xFFFFFFFE while the record is live,
@W  * and in a free slot the free-list link.
@W  */
@W typedef struct @N@_slot_s {
@W     t_u32 gen;
@W     t_u32 next;
@W     @R@ rec;
@W } @N@_slot_t;
@W
/*
 * The pool. Treat the fields as private. space is the caller's page space;
 * frames[f] is the page held by frame f; slots 0..high-1 have been handed
 * out at least once, live of them are live, and the free ones form a list
 * from free_head (0xFFFFFFFF when empty).
 */
typedef struct @N@_s {
    t_page_space_t *space;
    @N@_slot_t frames[@U@_PAGES][@U@_PER_PAGE];
    t_u32 free_head;
    t_u32 high;
    t_u32 live;
} @N@_t;

/* An iterator: the next slot to look at and the epoch it was taken at. */
typedef struct @N@_iter_s {
    t_u32 slot;
    t_page_count_t epoch;
} @N@_iter_t;

/*
 * Make p an empty pool over space, an initialised page space with at most
 * @U@_PAGES frames that no other container uses. ERR_ARG when p is NULL
 * or space is not an initialised space. Drop every handle from before an
@P  * init first: the generations start again, so it can name a new record.
@W  * init first: the generations start again, so it can name a new record. Drop
@W  * every iterator too: the epoch of a space set up again starts at 0.
 */
@N@_status_t @N@_init(@N@_t *p, t_page_space_t *space);

/*
@P  * Allocate a zeroed record and write its handle (never 0) to *h. FULL
@W  * Allocate a zeroed record and write its handle (never null) to *h. FULL
 * when no slot is left: none is free, and the next new one is past the last
 * (the pool has @SLOTDOC@ slots) or on a page the
 * space does not have. A retired slot counts as used, so FULL can come with
 * fewer live records than the pool has slots. EPOCH_LIMIT when the space's
@P  * epoch cannot advance; PAGE_FAULT when the page cannot be pinned or the
@P  * space gives it a frame past @U@_PAGES; ERR_ARG when p is not an
@P  * initialised pool or h is NULL.
@W  * epoch cannot advance, checked before FULL; PAGE_FAULT when the page cannot
@W  * be pinned or the space gives it a frame past @U@_PAGES; ERR_ARG when p is
@W  * not an initialised pool or h is NULL.
 */
@N@_status_t @N@_alloc(@N@_t *p, @H@ *h);

/* A record is given back once, and its handle names nothing after that:
 * @tartarus-resource acquire=@N@_alloc release=@N@_free
 *     after=@N@_is_live,@N@_handle_slot,@N@_handle_gen
 *     ok=@U@_OK */

/*
@P  * Free the record h names and advance its slot's generation; at
@P  * @U@_GEN_MAX the slot retires. STALE when h is null, stale or already
@W  * Free the record h names and advance its slot's generation; at the last
@W  * one the slot retires. STALE when h is null, stale or already
 * freed; EPOCH_LIMIT and PAGE_FAULT as for alloc; ERR_ARG when p is not an
 * initialised pool.
 */
@N@_status_t @N@_free(@N@_t *p, @H@ h);

/* @tartarus-resource acquire=@N@_get_read,@N@_get_write
 *     release=@N@_release key=h ok=@U@_OK */

/*
 * Pin the page of the record h names and write a pointer to the record to
 * *rec; it stays valid until @N@_release(p, h). STALE when h does not name
 * a live record; PAGE_FAULT when the page cannot be pinned; ERR_ARG when p
 * is not an initialised pool or rec is NULL.
 */
@N@_status_t @N@_get_read(@N@_t *p, @H@ h, const @R@ **rec);

/* As @N@_get_read, for writing (the page becomes DIRTY). */
@N@_status_t @N@_get_write(@N@_t *p, @H@ h, @R@ **rec);

/*
@P  * Release the pin a get_read or get_write of h took; call it exactly once
@P  * per successful get. It checks only that h names a slot handed out
@P  * before, not its generation, and pins are counted per page: an extra
@P  * release takes away a pin another get on the same page still holds.
@P  * STALE when h has generation 0 (as null has) or names no such slot; PAGE_FAULT when that page
@P  * holds no pin; ERR_ARG when p is not an initialised pool.
@W  * Release the pin a get_read or get_write of h took; call it exactly once
@W  * per successful get, before the record is freed: the handle of a freed
@W  * record is STALE here too, and the pin it took then stays. Pins are counted
@W  * per page: an extra release of a live record takes away the pin of another
@W  * get on the same page, or one that stayed. A release that answers OK reads
@W  * the generation, which counts as a hit. STALE when h does not
@W  * name a live record; PAGE_FAULT when its page holds no pin or, without
@W  * one, cannot be read; ERR_ARG when p is not an initialised pool.
 */
@N@_status_t @N@_release(@N@_t *p, @H@ h);

/* Copy the record h names to *out. Statuses as for get_read. */
@N@_status_t @N@_get_copy(@N@_t *p, @H@ h, @R@ *out);

/*
 * Overwrite the record h names with *in. Statuses as for get_read.
 * @tartarus-resource keeps=@N@_put:in
 */
@N@_status_t @N@_put(@N@_t *p, @H@ h, const @R@ *in);

/*
 * T_TRUE when h names a live record of p; T_FALSE otherwise, and also when
 * the record's page cannot be pinned.
 */
t_bool @N@_is_live(@N@_t *p, @H@ h);

/* The number of live records; 0 when p is not an initialised pool. */
t_u32 @N@_live_count(const @N@_t *p);

/*
 * Start *it at the first slot, at the space's current epoch. ERR_ARG when
 * p is not an initialised pool or it is NULL.
 */
@N@_status_t @N@_iter_begin(const @N@_t *p, @N@_iter_t *it);

/*
 * Write the handle of the next live record, in slot order, to *h. END when
 * none is left; ITER_INVALIDATED after an alloc or free since iter_begin;
 * PAGE_FAULT when a page cannot be pinned; ERR_ARG when p is not an
 * initialised pool or it or h is NULL.
 */
@N@_status_t @N@_iter_next(@N@_t *p, @N@_iter_t *it, @H@ *h);

@P /*
@P  * The handle of slot with generation gen; 0 (null) when slot does not fit
@P  * 20 bits or gen is not in 1..@U@_GEN_MAX.
@P  */
@P t_u32 @N@_handle_pack(t_u32 slot, t_u32 gen);
@P
@P /* The slot field (bits 0..19) of h. */
@P t_u32 @N@_handle_slot(t_u32 h);
@P
@P /* The generation field (bits 20..31) of h; 0 in no handle that alloc gave. */
@P t_u32 @N@_handle_gen(t_u32 h);
@P
@W /*
@W  * The handle of slot with generation gen; the null handle with both words 0
@W  * when gen is 0.
@W  */
@W @N@_handle_t @N@_handle_pack(t_u32 slot, t_u32 gen);
@W
@W /* The slot index of h. */
@W t_u32 @N@_handle_slot(@N@_handle_t h);
@W
@W /* The generation of h; 0 in no handle that alloc gave. */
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

const poolSourceBody = `#include "@N@.h"

/*
 * Pool of @R@ records (CP 7.5); the contract is in @N@.h. Invariants of an
 * initialised pool: high <= @SLOTDOC@; every slot below
@P  * high is live, on the free list exactly once, or retired (its metadata
@P  * word is 0: generation 0, not live, on no list), and slots at or above
@P  * high were never touched; the free list runs from free_head through next
@P  * words to 0xFFFFFFFF; live counts the live slots; a live or free slot has
@P  * a generation in 1..@U@_GEN_MAX. Slots are reached only as
@W  * high is live, on the free list exactly once, or retired (generation 0,
@W  * not live, on no list), and slots at or above high were never touched; the
@W  * free list runs from free_head through next words to 0xFFFFFFFF; live
@W  * counts the live slots, whose next word is 0xFFFFFFFE; a live or free slot
@W  * has a generation of at least 1. Slots are reached only as
 * p->frames[frame][pool_index(slot)] with the frame a pin returned (always
 * through the pool, never through a slot pointer), and every internal pin
 * is released before the function returns.
 */

/* The empty free list and the end of a free-list chain. */
static const t_u32 pool_nil = (t_u32)0xFFFFFFFFUL;
@W
@W /* The next word of a live slot; no slot index is that large. */
@W static const t_u32 pool_live = (t_u32)0xFFFFFFFEUL;

/* The number of slots. */
static t_u32 pool_slots(void)
{
    return @SLOTS@;
}

/* The page that holds slot. */
static t_u32 pool_page(t_u32 slot)
{
    return slot >> (t_u32)@U@_PAGE_SHIFT;
}

/* The index of slot within its page. */
static t_u32 pool_index(t_u32 slot)
{
    return slot & ((t_u32)@U@_PER_PAGE - 1U);
}

@P /* The generation stored in a metadata word. */
@P static t_u32 pool_meta_gen(t_u32 meta)
@P {
@P     return t_bits_get_u32(meta, (t_u32)@U@_META_GEN_LSB, (t_u32)@U@_GEN_BITS);
@P }
@P
@P /* The live bit of a metadata word (0 or 1). */
@P static t_u32 pool_meta_live(t_u32 meta)
@P {
@P     return t_bits_get_u32(meta, (t_u32)@U@_META_LIVE_BIT, 1U);
@P }
@P
@P /* A metadata word with generation gen and live bit live. */
@P static t_u32 pool_meta(t_u32 gen, t_u32 live)
@P {
@P     t_u32 m = t_bits_set_u32(0U, (t_u32)@U@_META_GEN_LSB, (t_u32)@U@_GEN_BITS, gen);
@P
@P     return t_bits_set_u32(m, (t_u32)@U@_META_LIVE_BIT, 1U, live);
@P }
@P
/* T_TRUE when p is an initialised pool whose counts are consistent. */
static t_bool pool_valid(const @N@_t *p)
{
    t_bool ok = T_FALSE;

    if ((p != NULL) && (p->space != NULL) && (p->high <= pool_slots()) && (p->live <= p->high)) {
        if ((p->free_head == pool_nil) || (p->free_head < p->high)) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/*
 * Pin the page holding slot (below the slot count) and write the frame
 * that holds it to *frame. FULL when the space has no such page;
 * PAGE_FAULT when the pin fails or the frame is past the pool's frames
 * (the pin is released). Slots are then reached as
 * p->frames[*frame][pool_index(slot)], always through the pool.
 */
static @N@_status_t pool_pin(@N@_t *p, t_u32 slot, t_bool for_write, t_u32 *frame)
{
    @N@_status_t st = @U@_PAGE_FAULT;
    t_u32 f = 0U;
    t_page_status_t ps;

    t_assert((slot < pool_slots()) ? T_TRUE : T_FALSE);
    ps = t_page_pin(p->space, pool_page(slot), for_write, &f);
    if (ps == T_PAGE_BAD_PAGE) {
        st = @U@_FULL;
    } else if (ps != T_PAGE_OK) {
        st = @U@_PAGE_FAULT;
    } else if (f >= (t_u32)@U@_PAGES) {
        (void)t_page_unpin(p->space, pool_page(slot));
        st = @U@_PAGE_FAULT;
    } else {
        *frame = f;
        st = @U@_OK;
    }
    return st;
}

/* Release the pin pool_pin took on the page holding slot. */
static void pool_unpin(@N@_t *p, t_u32 slot)
{
    t_page_status_t ps = t_page_unpin(p->space, pool_page(slot));

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

/*
 * Pin the slot h names and check that it is live with h's generation. OK
 * leaves the page pinned with *slot and *frame set; any other result
 * leaves nothing pinned (STALE for a null or stale handle).
 */
static @N@_status_t pool_open(@N@_t *p, @H@ h, t_bool for_write, t_u32 *slot, t_u32 *frame)
{
    @N@_status_t st = @U@_STALE;
    t_u32 s = @N@_handle_slot(h);
    t_u32 gen = @N@_handle_gen(h);

    if ((gen >= 1U) && (s < p->high)) {
        t_u32 f = 0U;

        st = pool_pin(p, s, for_write, &f);
        if (st == @U@_FULL) {
            /* A touched slot's page exists: only a space changed behind the pool. */
            st = @U@_PAGE_FAULT;
        } else if (st == @U@_OK) {
@P             t_u32 meta = p->frames[f][pool_index(s)].meta;
@P
@P             if ((pool_meta_live(meta) != 1U) || (pool_meta_gen(meta) != gen)) {
@W             t_u32 i = pool_index(s);
@W
@W             if ((p->frames[f][i].next != pool_live) || (p->frames[f][i].gen != gen)) {
                pool_unpin(p, s);
                st = @U@_STALE;
            } else {
@P                 t_assert((pool_meta_gen(meta) >= 1U) ? T_TRUE : T_FALSE);
@P                 *slot = s;
@W                 t_assert((p->live >= 1U) ? T_TRUE : T_FALSE);
@W                 *slot = s;
                *frame = f;
            }
        } else {
            /* PAGE_FAULT: nothing is pinned. */
            t_assert((st == @U@_PAGE_FAULT) ? T_TRUE : T_FALSE);
        }
    }
    return st;
}

/* T_TRUE when space's epoch is at its last value (both words 0xFFFFFFFF): no change fits. */
static t_bool pool_epoch_spent(const t_page_space_t *space)
{
    t_page_count_t now = t_page_epoch(space);

    return ((now.hi & now.lo) == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE;
}

/* Advance the space's epoch after a structural change (checked beforehand). */
static void pool_bump(@N@_t *p)
{
    t_page_status_t ps = t_page_epoch_bump(p->space);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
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

@N@_status_t @N@_init(@N@_t *p, t_page_space_t *space)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((p != NULL) && (space != NULL)) {
        if (t_page_check_epoch(space, t_page_epoch(space)) == T_PAGE_OK) {
            p->space = space;
            p->free_head = pool_nil;
            p->high = 0U;
            p->live = 0U;
            t_assert(pool_valid(p));
            st = @U@_OK;
        }
    }
    return st;
}

@N@_status_t @N@_alloc(@N@_t *p, @H@ *h)
{
    static const @R@ zero_rec = @ZERO@;
    @N@_status_t st = @U@_ERR_ARG;

    if ((pool_valid(p) == T_TRUE) && (h != NULL)) {
        if (pool_epoch_spent(p->space) == T_TRUE) {
            st = @U@_EPOCH_LIMIT;
        } else if ((p->free_head == pool_nil) && (p->high >= pool_slots())) {
            st = @U@_FULL;
        } else {
            t_bool fresh = (p->free_head == pool_nil) ? T_TRUE : T_FALSE;
            t_u32 slot = (fresh == T_TRUE) ? p->high : p->free_head;
            t_u32 i = pool_index(slot);
            t_u32 f = 0U;

            st = pool_pin(p, slot, T_TRUE, &f);
            if ((st == @U@_FULL) && (fresh == T_FALSE)) {
                /* A freed slot's page exists: only a space changed behind the pool. */
                st = @U@_PAGE_FAULT;
            }
            if (st == @U@_OK) {
                t_u32 gen = 1U;

                if (fresh == T_TRUE) {
                    p->high = p->high + 1U;
                } else {
@P                     t_assert((pool_meta_live(p->frames[f][i].meta) == 0U) ? T_TRUE : T_FALSE);
@P                     gen = pool_meta_gen(p->frames[f][i].meta);
@W                     t_assert((p->frames[f][i].next != pool_live) ? T_TRUE : T_FALSE);
@W                     gen = p->frames[f][i].gen;
                    p->free_head = p->frames[f][i].next;
                }
@P                 t_assert(((gen >= 1U) && (gen <= (t_u32)@U@_GEN_MAX)) ? T_TRUE : T_FALSE);
@P                 p->frames[f][i].meta = pool_meta(gen, 1U);
@P                 p->frames[f][i].next = pool_nil;
@W                 t_assert((gen >= 1U) ? T_TRUE : T_FALSE);
@W                 p->frames[f][i].gen = gen;
@W                 p->frames[f][i].next = pool_live;
                p->frames[f][i].rec = zero_rec;
                pool_unpin(p, slot);
                p->live = p->live + 1U;
                pool_bump(p);
                *h = @N@_handle_pack(slot, gen);
@P                 t_assert((*h != 0U) ? T_TRUE : T_FALSE);
@W                 t_assert((h->gen == gen) ? T_TRUE : T_FALSE);
            }
        }
    }
    return st;
}

@N@_status_t @N@_free(@N@_t *p, @H@ h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (pool_valid(p) == T_TRUE) {
        t_u32 slot = 0U;
        t_u32 f = 0U;

        st = pool_open(p, h, T_TRUE, &slot, &f);
        if (st == @U@_OK) {
            t_u32 i = pool_index(slot);

            if (pool_epoch_spent(p->space) == T_TRUE) {
                pool_unpin(p, slot);
                st = @U@_EPOCH_LIMIT;
            } else {
@P                 t_u32 gen = @N@_gen_next(pool_meta_gen(p->frames[f][i].meta));
@W                 t_u32 gen = @N@_gen_next(p->frames[f][i].gen);

                /* Generation 0: none is left, the slot retires off the free list. */
@P                 p->frames[f][i].meta = pool_meta(gen, 0U);
@W                 p->frames[f][i].gen = gen;
@W                 p->frames[f][i].next = pool_nil;
                if (gen != 0U) {
                    p->frames[f][i].next = p->free_head;
                    p->free_head = slot;
                }
                pool_unpin(p, slot);
                t_assert((p->live >= 1U) ? T_TRUE : T_FALSE);
                p->live = p->live - 1U;
                pool_bump(p);
            }
        }
    }
    return st;
}

@N@_status_t @N@_get_read(@N@_t *p, @H@ h, const @R@ **rec)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((pool_valid(p) == T_TRUE) && (rec != NULL)) {
        t_u32 slot = 0U;
        t_u32 f = 0U;

        st = pool_open(p, h, T_FALSE, &slot, &f);
        if (st == @U@_OK) {
            t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
            *rec = &p->frames[f][pool_index(slot)].rec;
        }
    }
    return st;
}

@N@_status_t @N@_get_write(@N@_t *p, @H@ h, @R@ **rec)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((pool_valid(p) == T_TRUE) && (rec != NULL)) {
        t_u32 slot = 0U;
        t_u32 f = 0U;

        st = pool_open(p, h, T_TRUE, &slot, &f);
        if (st == @U@_OK) {
            t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
            *rec = &p->frames[f][pool_index(slot)].rec;
        }
    }
    return st;
}

@N@_status_t @N@_release(@N@_t *p, @H@ h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (pool_valid(p) == T_TRUE) {
        t_u32 slot = @N@_handle_slot(h);

        if ((@N@_handle_gen(h) == 0U) || (slot >= p->high)) {
            st = @U@_STALE;
@P         } else if (t_page_unpin(p->space, pool_page(slot)) == T_PAGE_OK) {
@P             t_assert((slot < pool_slots()) ? T_TRUE : T_FALSE);
@P             st = @U@_OK;
@P         } else {
@P             st = @U@_PAGE_FAULT;
@P         }
@W         } else {
@W             /* Give the pin back first: at the pin limit no second one fits. */
@W             const t_u32 page = pool_page(slot);
@W             t_bool held = (t_page_unpin(p->space, page) == T_PAGE_OK) ? T_TRUE : T_FALSE;
@W             t_u32 f = 0U;
@W
@W             st = pool_open(p, h, T_FALSE, &slot, &f);
@W             if ((st == @U@_STALE) && (held == T_TRUE)) {
@W                 /* Not this record's pin: take it back for the get that holds it. */
@W                 t_page_status_t ps = t_page_pin(p->space, page, T_FALSE, &f);
@W
@W                 t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
@W             }
@W             if (st == @U@_OK) {
@W                 pool_unpin(p, slot);
@W                 st = (held == T_TRUE) ? @U@_OK : @U@_PAGE_FAULT;
@W             }
@W         }
    }
    return st;
}

@N@_status_t @N@_get_copy(@N@_t *p, @H@ h, @R@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((pool_valid(p) == T_TRUE) && (out != NULL)) {
        t_u32 slot = 0U;
        t_u32 f = 0U;

        st = pool_open(p, h, T_FALSE, &slot, &f);
        if (st == @U@_OK) {
            t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
            *out = p->frames[f][pool_index(slot)].rec;
            pool_unpin(p, slot);
        }
    }
    return st;
}

@N@_status_t @N@_put(@N@_t *p, @H@ h, const @R@ *in)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((pool_valid(p) == T_TRUE) && (in != NULL)) {
        t_u32 slot = 0U;
        t_u32 f = 0U;

        st = pool_open(p, h, T_TRUE, &slot, &f);
        if (st == @U@_OK) {
            t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
            p->frames[f][pool_index(slot)].rec = *in;
            pool_unpin(p, slot);
        }
    }
    return st;
}

t_bool @N@_is_live(@N@_t *p, @H@ h)
{
    t_bool live = T_FALSE;

    if (pool_valid(p) == T_TRUE) {
        t_u32 slot = 0U;
        t_u32 f = 0U;

        if (pool_open(p, h, T_FALSE, &slot, &f) == @U@_OK) {
            t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
            pool_unpin(p, slot);
            live = T_TRUE;
        }
    }
    return live;
}

t_u32 @N@_live_count(const @N@_t *p)
{
    t_u32 n = 0U;

    if (pool_valid(p) == T_TRUE) {
        n = p->live;
    }
    return n;
}

@N@_status_t @N@_iter_begin(const @N@_t *p, @N@_iter_t *it)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((pool_valid(p) == T_TRUE) && (it != NULL)) {
        it->slot = 0U;
        it->epoch = t_page_epoch(p->space);
        st = @U@_OK;
    }
    return st;
}

@N@_status_t @N@_iter_next(@N@_t *p, @N@_iter_t *it, @H@ *h)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((pool_valid(p) == T_TRUE) && (it != NULL) && (h != NULL)) {
        if (t_page_check_epoch(p->space, it->epoch) != T_PAGE_OK) {
            st = @U@_ITER_INVALIDATED;
        } else {
            t_u32 slot = it->slot;
@P             t_u32 found = 0U;
@W             @N@_handle_t found = { 0U, 0U };

            st = @U@_END;
            while ((st == @U@_END) && (slot < p->high)) {
                t_u32 f = 0U;

                st = pool_pin(p, slot, T_FALSE, &f);
                if (st == @U@_OK) {
@P                     t_u32 meta = p->frames[f][pool_index(slot)].meta;
@P
@P                     if (pool_meta_live(meta) == 1U) {
@P                         found = @N@_handle_pack(slot, pool_meta_gen(meta));
@W                     t_u32 i = pool_index(slot);
@W
@W                     if (p->frames[f][i].next == pool_live) {
@W                         found = @N@_handle_pack(slot, p->frames[f][i].gen);
                    } else {
                        st = @U@_END;
                    }
                    pool_unpin(p, slot);
                    slot = slot + 1U;
                } else {
                    st = @U@_PAGE_FAULT;
                }
            }
            if (st != @U@_PAGE_FAULT) {
                it->slot = slot;
            }
            if (st == @U@_OK) {
                t_assert((found@G@ != 0U) ? T_TRUE : T_FALSE);
                *h = found;
            }
        }
    }
    return st;
}
`
