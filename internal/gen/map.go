package gen

import (
	"fmt"
	"strconv"
	"strings"
)

// MapKind is the `tartarus gen container --kind map` template (CP 7.8): an
// open-addressing hash map with fixed-size values over a resident t_page
// space, keyed by byte strings (--key bytes) or by t_u32 (--key u32), with
// static capacity, tombstone delete, an order-preserving compaction and
// deterministic iteration in insertion order (Q21, Q39b). core/t_map holds
// one reference instance of each key kind; `gen check` regenerates both.
const MapKind = "map"

// Map key kinds (--key).
const (
	MapKeyBytes = "bytes"
	MapKeyU32   = "u32"
)

// Map geometry. Every region has --resident-cap pages, one per entry page:
// 16 entries, 32 index slots (load factor at most 1/2, tombstones included)
// and, for byte keys, 512 key bytes (32 per entry on average; also the
// longest key). Each split is a shift and a mask, as for vec and pool.
// Equal region sizes let the page of an index be (index >> shift) % pages,
// the identity for every index in range that CBMC folds to a constant when
// a region has one page (the reference instances), so their pins touch
// concrete pages and the proofs stay small.
const (
	mapPageShift    = 4
	mapPerPage      = 1 << mapPageShift
	mapSlotShift    = 5
	mapSlotsPerPage = 1 << mapSlotShift
	mapKeyPageShift = 9
	mapKeyPageBytes = 1 << mapKeyPageShift
)

// mapMaxPages keeps every emitted enum constant (slots = 32 per entry page)
// within the 16-bit C89 int range (DOS lanes).
const mapMaxPages = 1023

// mapLongestSuffix is the longest identifier suffix the template appends to
// --name (upper-cased "_ITER_INVALIDATED"); every emitted identifier must fit
// the 31 significant characters of Dir 1.1 (Q40).
const mapLongestSuffix = len("_ITER_INVALIDATED")

func init() {
	if err := DefaultRegistry.Register(MapKind, TemplateFunc(generateMapTemplate)); err != nil {
		panic(err)
	}
}

// mapKeyParts are the inline pieces that differ by key kind.
type mapKeyParts struct {
	desc   string // header wording for the key
	params string // key parameters of put, get, del and the finder
	args   string // the matching arguments
	klen   string // ", key_len" for the room checks, or ""
	klenP  string // the matching parameter
	kref   string // ", k->len" for the room checks inside map_insert, or ""
	valid  string // extra map_valid conjuncts
	itKey  string // key output parameters of iter_next
	itOK   string // extra iter_next argument conjuncts
	hashP  string // parameters of <name>_hash
}

var mapParts = map[string]mapKeyParts{
	MapKeyBytes: {
		desc:   "byte-string",
		params: "t_bytes_t key",
		args:   "key",
		klen:   ", key_len",
		klenP:  ", t_u32 key_len",
		kref:   ", k->len",
		valid:  " &&\n            (m->key_used <= @N@_key_bytes) && (m->key_live <= m->key_used)",
		itKey:  "t_u8 *key_out, t_u32 key_cap, t_u32 *key_len",
		itOK:   " && (key_len != NULL) && ((key_out != NULL) || (key_cap == 0U))",
		hashP:  "const t_u8 *key, t_u32 key_len",
	},
	MapKeyU32: {
		desc:   "t_u32",
		params: "t_u32 key",
		args:   "key",
		klen:   "",
		valid:  "",
		itKey:  "t_u32 *key",
		itOK:   " && (key != NULL)",
		hashP:  "t_u32 key",
	},
}

// generateMapTemplate emits <name>.h and <name>.c for a map from --key keys
// to --type values with --resident-cap entry pages of 16 entries each. Only
// --codec none is accepted: the spill backend arrives with CP 7.18.
func generateMapTemplate(req ContainerRequest) ([]OutputFile, error) {
	if req.Codec != "none" {
		return nil, fmt.Errorf("%w: map template supports only --codec none until the spill backend (CP 7.18)", ErrUsage)
	}
	parts, ok := mapParts[req.Key]
	if !ok {
		return nil, fmt.Errorf("%w: map template needs --key %s or --key %s", ErrUsage, MapKeyBytes, MapKeyU32)
	}
	if req.ResidentCap > mapMaxPages {
		return nil, fmt.Errorf("%w: map template --resident-cap must be <= %d (16-bit C89 enum limit)", ErrUsage, mapMaxPages)
	}
	if len(req.Name)+mapLongestSuffix > 31 {
		return nil, fmt.Errorf("%w: map template --name %q is too long: %s%s exceeds 31 characters (use at most %d)",
			ErrUsage, req.Name, strings.ToUpper(req.Name), "_ITER_INVALIDATED", 31-mapLongestSuffix)
	}
	entryPages := req.ResidentCap
	indexPages := entryPages
	keyPages := 0
	if req.Key == MapKeyBytes {
		keyPages = entryPages
	}
	// Two passes: the key-kind pieces may themselves name @U@ and friends.
	kind := strings.NewReplacer(
		"@KDESC@", parts.desc,
		"@KP@", parts.params,
		"@KA@", parts.args,
		"@KLENP@", parts.klenP,
		"@KLEN@", parts.klen,
		"@KREFLEN@", parts.kref,
		"@KVALID@", parts.valid,
		"@ITKEY@", parts.itKey,
		"@ITOK@", parts.itOK,
		"@HASHP@", parts.hashP,
	)
	r := strings.NewReplacer(
		"@TYPEINC@", typeHeaderInclude(req),
		"@N@", req.Name,
		"@U@", strings.ToUpper(req.Name),
		"@E@", req.ElemType,
		"@EPAGES@", strconv.Itoa(entryPages),
		"@IPAGES@", strconv.Itoa(indexPages),
		"@KPAGES@", strconv.Itoa(keyPages),
		"@PAGES@", strconv.Itoa(entryPages+indexPages+keyPages),
		"@IBASE@", strconv.Itoa(entryPages),
		"@KBASE@", strconv.Itoa(entryPages+indexPages),
		"@PER@", strconv.Itoa(mapPerPage),
		"@SHIFT@", strconv.Itoa(mapPageShift),
		"@CAP@", strconv.Itoa(entryPages*mapPerPage),
		"@SLOTS@", strconv.Itoa(indexPages*mapSlotsPerPage),
		"@SPER@", strconv.Itoa(mapSlotsPerPage),
		"@SSHIFT@", strconv.Itoa(mapSlotShift),
		"@KPB@", strconv.Itoa(mapKeyPageBytes),
		"@KSHIFT@", strconv.Itoa(mapKeyPageShift),
	)
	render := func(body string) string {
		return r.Replace(kind.Replace(selectPageLines(selectKeyLines(body, req.Key), entryPages == 1)))
	}
	guard := "TGEN_" + strings.ToUpper(req.Name) + "_H"
	hdr := "#ifndef " + guard + "\n#define " + guard + "\n" + wrapLongLines(render(mapHeaderBody), mapLineLimit) +
		"\n#endif /* " + guard + " */\n"
	src := wrapLongLines(render(mapSourceBody), mapLineLimit)
	return []OutputFile{
		{RelPath: req.Name + ".h", Body: hdr},
		{RelPath: req.Name + ".c", Body: src},
	}, nil
}

// mapLineLimit is the column limit of the Tartarus lint (T-L1-LINE-LEN).
const mapLineLimit = 100

// wrapLongLines breaks every code line of src longer than limit columns, so
// that names of any length stay within the lint's limit. A line breaks after
// its last ", " or before its last " && " or " || " that leaves the first
// part within the limit, and the rest continues one column after the
// innermost parenthesis still open at the break (the usual alignment of
// arguments and conditions), or 8 columns in from the statement when that
// parenthesis sits past mapWrapMaxAlign; the rest is wrapped again, at the
// same alignment, if it is still too long. Comment lines and lines with a
// literal are left alone: the template keeps them short.
func wrapLongLines(src string, limit int) string {
	lines := strings.SplitAfter(src, "\n")
	var b strings.Builder
	for _, ln := range lines {
		body := strings.TrimSuffix(ln, "\n")
		nl := ln[len(body):]
		trim := strings.TrimLeft(body, " ")
		// A line with a string or character literal is never broken: the
		// break points are found without lexing, so one could fall inside it.
		if strings.HasPrefix(trim, "/*") || strings.HasPrefix(trim, "*") || strings.ContainsAny(body, "\"'") {
			b.WriteString(ln)
			continue
		}
		lead := len(body) - len(trim)
		align := -1
		for len(body) > limit {
			cut, rest, indent, ok := wrapPoint(body, limit, align, lead)
			if !ok {
				break
			}
			b.WriteString(cut + "\n")
			body, align = rest, indent
		}
		b.WriteString(body + nl)
	}
	return b.String()
}

// mapWrapMaxAlign is the deepest column wrapLongLines aligns a continuation
// to; past it a continuation is indented 8 columns from the statement.
const mapWrapMaxAlign = 48

// wrapPoint finds the break wrapLongLines makes in line: the part that stays
// (trailing spaces dropped), the continuation (indented) and its indent.
// align is the indent of a continuation line (its open parenthesis lies on an
// earlier line), or -1; lead is the statement's own indent. ok is false when
// no break point leaves the first part within limit.
func wrapPoint(line string, limit, align, lead int) (string, string, int, bool) {
	var open []int
	best, bestIndent := -1, 0
	for i := 0; i < len(line) && i < limit; i++ {
		switch line[i] {
		case '(':
			open = append(open, i)
		case ')':
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		}
		indent := align
		if len(open) > 0 {
			indent = open[len(open)-1] + 1
		}
		if indent < 0 {
			continue
		}
		if indent > mapWrapMaxAlign {
			indent = lead + 8
		}
		switch {
		case strings.HasPrefix(line[i:], ", ") && i+1 <= limit:
			best, bestIndent = i+1, indent
		case (strings.HasPrefix(line[i:], " && ") || strings.HasPrefix(line[i:], " || ")) && i <= limit:
			best, bestIndent = i, indent
		}
	}
	if best <= 0 {
		return "", "", 0, false
	}
	return strings.TrimRight(line[:best], " "), strings.Repeat(" ", bestIndent) + line[best+1:], bestIndent, true
}

// selectPageLines keeps the lines of body meant for the region size: a line
// that starts with "@1 " is for one-page regions only, "@M " for regions of
// several pages only (the marker and its space are dropped); every other line
// is kept. With one page per region every page index is the constant 0, which
// keeps the CBMC encoding of each access small.
func selectPageLines(body string, onePage bool) string {
	lines := strings.SplitAfter(body, "\n")
	var b strings.Builder
	for _, ln := range lines {
		switch {
		case strings.HasPrefix(ln, "@1 "):
			if onePage {
				b.WriteString(ln[3:])
			}
		case strings.HasPrefix(ln, "@M "):
			if !onePage {
				b.WriteString(ln[3:])
			}
		default:
			b.WriteString(ln)
		}
	}
	return b.String()
}

// selectKeyLines keeps the lines of body meant for key kind: a line that
// starts with "@B " is for byte keys only, "@W " for t_u32 keys only (the
// marker and its space are dropped; a line of just "@B" or "@W" is an empty
// line for that kind); every other line is kept.
func selectKeyLines(body, key string) string {
	lines := strings.SplitAfter(body, "\n")
	var b strings.Builder
	for _, ln := range lines {
		marker, rest := "", ln
		switch {
		case strings.HasPrefix(ln, "@B ") || strings.HasPrefix(ln, "@W "):
			marker, rest = ln[:2], ln[3:]
		case ln == "@B\n" || ln == "@W\n":
			marker, rest = ln[:2], "\n"
		}
		switch {
		case marker == "":
			b.WriteString(ln)
		case (marker == "@B") == (key == MapKeyBytes):
			b.WriteString(rest)
		}
	}
	return b.String()
}

const mapHeaderBody = `
#include "tartarus.h"
#include "t_page.h"
@TYPEINC@
/*
 * Hash map from @KDESC@ keys to @E@ values over a resident page space
 * (CP 7.8; Q21, Q39b). Static capacity: at most @U@_CAP entries, fixed at
 * generation time; a put of a new key into a full map answers @U@_FULL and
 * nothing ever grows or moves out of the map's own arrays.
 *
 * Layout. The space's pages are split into regions: @U@_ENTRY_PAGES pages
 * of entries (a dense array in insertion order, 16 per page), then
 * @U@_INDEX_PAGES pages of index slots (32 per page: open addressing with
 * linear probing over @U@_SLOTS slots, so the load factor stays at or
 * below 1/2,
@B  * deleted entries included), then @U@_KEY_PAGES pages of key bytes
@B  * (@U@_KEY_PAGE_BYTES per page). A key is copied into the key pages, so
@B  * the map never keeps a pointer into the caller's memory; a key may be
@B  * 0 to @U@_KEY_MAX bytes long and may start in one key page and end in
@B  * the next.
@W  * deleted entries included).
 *
 * Hashing does not depend on pointer values, so the same operations give
 * the same layout and the same iteration order on every lane:
@B  * @N@_hash is 32-bit FNV-1a over the key bytes.
@W  * @N@_hash is a fixed integer mix of the key (Wang's hash32shift).
 *
 * Delete marks the entry dead and turns its index slot into a tombstone.
 * When a new key does not fit after the last entry (or, for byte keys,
 * after the last key byte) but would fit without the dead entries, put
 * first compacts: the live entries slide down in their insertion order,
@B  * their key bytes with them,
 * and the index is rebuilt. Iteration visits live entries in insertion
 * order.
 *
 * The caller owns the page table and sets up the space
 * (t_page_space_init with T_PAGE_OPS_NONE and at least @U@_PAGES pages,
 * none of them used yet); init touches every page in order, so page p sits
 * in frame p, and the map is the only user of the space.
 *
 * put of a new key, del and clear are structural changes (a compaction
 * only happens inside a put that adds a key): they bump the space's epoch,
 * so an iterator taken before one answers @U@_ITER_INVALIDATED. A put that
 * replaces the value of a key already present is not.
 *
 * Mutators reserve all regions before writing, including compaction
 * and clear. A failed reservation drops its pins without changing keys,
 * values, insertion order or epoch. The caller must own the space
 * exclusively for the duration of a call.
 */

/* Status codes. */
typedef enum @N@_status_e {
    @U@_OK = 0,
    @U@_FULL = 1,
    @U@_NOT_FOUND = 2,
    @U@_RANGE = 3,
    @U@_END = 4,
    @U@_ITER_INVALIDATED = 5,
    @U@_PAGE_FAULT = 6,
    @U@_EPOCH_LIMIT = 7,
    @U@_ERR_ARG = 8
} @N@_status_t;

/*
 * Geometry: pages per region and their first page, entries per page
 * (@U@_PER_PAGE = 1 << @U@_PAGE_SHIFT), slots per page
 * (@U@_SLOTS_PER_PAGE = 1 << @U@_SLOT_SHIFT), the capacity and the slot
 * count.
 */
enum {
    @U@_ENTRY_PAGES = @EPAGES@,
    @U@_INDEX_PAGES = @IPAGES@,
    @U@_INDEX_BASE = @IBASE@,
@B     @U@_KEY_PAGES = @KPAGES@,
@B     @U@_KEY_BASE = @KBASE@,
@B     @U@_KEY_PAGE_BYTES = @KPB@,
@B     @U@_KEY_PAGE_SHIFT = @KSHIFT@,
@B     @U@_KEY_MAX = @KPB@,
    @U@_PAGES = @PAGES@,
    @U@_PER_PAGE = @PER@,
    @U@_PAGE_SHIFT = @SHIFT@,
    @U@_SLOTS_PER_PAGE = @SPER@,
    @U@_SLOT_SHIFT = @SSHIFT@,
    @U@_CAP = @CAP@,
    @U@_SLOTS = @SLOTS@
};

/* One entry. Treat the fields as private. */
typedef struct @N@_entry_s {
@B     t_u32 key_off;
@B     t_u32 key_len;
@W     t_u32 key;
    t_u32 hash;
    t_bool live;
    @E@ value;
} @N@_entry_t;

/* One page of index slots (a struct, so a page clears in one assignment). */
typedef struct @N@_slot_page_s {
    t_u32 s[@U@_SLOTS_PER_PAGE];
} @N@_slot_page_t;

/*
 * The map. Treat the fields as private. space is the caller's page space;
 * entries 0..used-1 are taken (len of them live); a slot holds 0 (empty),
 * 0xFFFFFFFF (a deleted entry) or p + 1 for entry p.
@B  * Key bytes 0..key_used-1 are taken, key_live of them by live entries.
 */
typedef struct @N@_s {
    t_page_space_t *space;
    t_bool reserved;
    @N@_entry_t entries[@U@_ENTRY_PAGES][@U@_PER_PAGE];
    @N@_slot_page_t slots[@U@_INDEX_PAGES];
@B     t_u8 keys[@U@_KEY_PAGES][@U@_KEY_PAGE_BYTES];
    t_u32 used;
    t_u32 len;
@B     t_u32 key_used;
@B     t_u32 key_live;
} @N@_t;

/* An iterator: the next entry to look at and the epoch it was taken at. */
typedef struct @N@_iter_s {
    t_u32 pos;
    t_u32 epoch;
} @N@_iter_t;

/*
 * Make m an empty map over space: an initialised page space with at least
 * @U@_PAGES pages, none used yet (init places page p in frame p).
 * ERR_ARG when m or space is NULL, space is not an initialised space, it
 * has too few pages or a page is already in a frame; PAGE_FAULT when a page
 * cannot be pinned.
 */
@N@_status_t @N@_init(@N@_t *m, t_page_space_t *space);

/*
 * Map key to a copy of *value: replace the value when key is present,
 * otherwise add the key after the last one (compacting first when only
 * deleted entries are in the way). FULL when the map holds @U@_CAP live
@B  * keys or the live keys' bytes plus key.len exceed the key pages; RANGE
@B  * when key.len > @U@_KEY_MAX;
@W  * keys;
 * EPOCH_LIMIT when a new key is refused because the
 * space's epoch cannot advance (checked before FULL); PAGE_FAULT when a
 * page cannot be pinned;
@B  * ERR_ARG when m is not an initialised map, value is NULL, or key.ptr is NULL
@B  * and key.len is not 0 (checked before RANGE).
@W  * ERR_ARG when m is not an initialised map or value is NULL.
 */
@N@_status_t @N@_put(@N@_t *m, @KP@, const @E@ *value);

/*
 * Copy the value of key to *out. NOT_FOUND when key is absent; RANGE,
 * PAGE_FAULT and ERR_ARG as for put (out for value).
 */
@N@_status_t @N@_get(@N@_t *m, @KP@, @E@ *out);

/*
 * Remove key. NOT_FOUND when key is absent; EPOCH_LIMIT when key is
 * present but the epoch cannot advance (NOT_FOUND is checked first); RANGE,
 * PAGE_FAULT and ERR_ARG as for put.
 */
@N@_status_t @N@_del(@N@_t *m, @KP@);

/* The number of live keys; 0 when m is not an initialised map. */
t_u32 @N@_len(const @N@_t *m);

/* The capacity @U@_CAP; 0 when m is not an initialised map. */
t_u32 @N@_cap(const @N@_t *m);

/*
 * Remove every key and bump the epoch, even when m is already empty.
 * EPOCH_LIMIT when the space's epoch cannot advance; PAGE_FAULT when an
 * index page cannot be pinned; ERR_ARG when m is not an initialised map.
 */
@N@_status_t @N@_clear(@N@_t *m);

/*
 * Start *it before the first key, at the space's current epoch. ERR_ARG
 * when m is not an initialised map or it is NULL.
 */
@N@_status_t @N@_iter_begin(const @N@_t *m, @N@_iter_t *it);

/*
 * Copy the next live key and its value, in insertion order:
@B  * the key's bytes to key_out[0..*key_len-1] (key_cap bytes available),
@W  * the key to *key,
 * the value to *value. END when no key is left; ITER_INVALIDATED after a
 * structural change since iter_begin;
@B  * RANGE when the key is longer than key_cap (the iterator stays put);
 * PAGE_FAULT when a page cannot be pinned; ERR_ARG when m is not an
@B  * initialised map, it, key_len or value is NULL, or key_out is NULL and
@B  * key_cap is not 0.
@W  * initialised map or it, key or value is NULL.
 */
@N@_status_t @N@_iter_next(@N@_t *m, @N@_iter_t *it, @ITKEY@, @E@ *value);

/*
@B  * The hash of key[0..key_len-1]: 32-bit FNV-1a (offset basis 2166136261,
@B  * prime 16777619) in modular t_u32 arithmetic, the multiplication written
@B  * as shifts and adds; key may be NULL only when key_len is 0 (a NULL key
@B  * hashes as the empty key).
@W  * The hash of key (Wang's hash32shift, modular t_u32 arithmetic):
@W  * x = ~x + (x << 15); x ^= x >> 12; x += x << 2; x ^= x >> 4;
@W  * x *= 2057; x ^= x >> 16 (the multiplication as shifts and adds).
 * Index slot of a key: hash % @U@_SLOTS (probing then walks up, wrapping
 * from the last slot to slot 0).
 */
t_u32 @N@_hash(@HASHP@);
`

const mapSourceBody = `#include "@N@.h"

/*
 * Hash map with @KDESC@ keys (CP 7.8); the contract is in @N@.h.
 * Invariants of an initialised map: page p sits in frame p for every page
 * of the map; len <= used <= the capacity; a slot holds 0 (empty), the
 * tombstone value or p + 1 with p < used, and exactly the live entries are
 * reachable from a non-tombstone slot on their probe path; at most used
 * slots are not empty, so a probe always meets an empty slot.
@B  * Entry p's key bytes are key_off..key_off+key_len-1, in entry order and
@B  * below key_used; key_live counts the bytes of live entries.
 *
 * Pins: every entry or slot access pins its page and releases it at once;
 * a key byte loop holds one key page at a time and drops it before it
 * returns, so no call returns with a page pinned. A call that changes the
 * map pins for writing, one that only reads pins for reading.
 */

/* The largest epoch: a structural change at this epoch is refused. */
static const t_u32 @N@_epoch_max = (t_u32)0xFFFFFFFFUL;

/* Index slot value of a deleted entry. */
static const t_u32 @N@_tomb = (t_u32)0xFFFFFFFFUL;

/* No slot found yet (one past the last slot). */
static const t_u32 @N@_no_slot = (t_u32)@U@_SLOTS;
@B
@B /* No key page held. */
@B static const t_u32 @N@_no_page = (t_u32)0xFFFFFFFFUL;
@B
@B /* Key bytes across all key pages. */
@B static const t_u32 @N@_key_bytes =
@B     (t_u32)@U@_KEY_PAGES * (t_u32)@U@_KEY_PAGE_BYTES;

/*
 * A call's pin mode and (byte keys) the key page a key loop holds, or the
 * no-page value.
 */
typedef struct @N@_held_s {
@B     t_u32 key;
    t_bool write;
} @N@_held_t;

/* A key and its hash, passed as one argument. */
typedef struct @N@_kref_s {
@B     const t_u8 *key;
@B     t_u32 len;
@W     t_u32 key;
    t_u32 h;
} @N@_kref_t;

/*
 * A probe's state and outcome (@N@_find): found tells whether the key is
 * present, then pos is its entry and slot the slot that holds it; otherwise
 * slot is where an insertion goes. done ends the probe.
 */
typedef struct @N@_probe_s {
    t_bool found;
    t_bool done;
    t_u32 slot;
    t_u32 pos;
} @N@_probe_t;

/* T_TRUE when m is an initialised map whose counts are consistent. */
static t_bool @N@_valid(const @N@_t *m)
{
    t_bool ok = T_FALSE;

    if ((m != NULL) && (m->space != NULL)) {
        if ((m->used <= (t_u32)@U@_CAP) && (m->len <= m->used)@KVALID@) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/*
 * Pin page and check that it sits in its own frame (init placed page p in
 * frame p). PAGE_FAULT when the pin fails or the frame differs (the pin is
 * released).
 */
static @N@_status_t @N@_pin(@N@_t *m, t_u32 page, t_bool for_write)
{
    @N@_status_t st = @U@_PAGE_FAULT;
    t_u32 f = 0U;

    t_assert((page < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
    if (m->reserved == T_TRUE) {
        st = @U@_OK;
    } else if (t_page_pin(m->space, page, for_write, &f) == T_PAGE_OK) {
        if (f == page) {
            st = @U@_OK;
        } else {
            (void)t_page_unpin(m->space, page);
        }
    } else {
        st = @U@_PAGE_FAULT;
    }
    return st;
}

/* Release the pin @N@_pin took on page. */
static void @N@_unpin(@N@_t *m, t_u32 page)
{
    if (m->reserved == T_FALSE) {
        t_page_status_t ps = t_page_unpin(m->space, page);

        t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    }
}

/* The exclusive owner can reserve each resident region once. This
 * lets nested accesses reuse the held pin without changing pin counts.
 * No allocation, table remap or external I/O can occur mid-mutation. */
static void @N@_drop(@N@_t *m, t_u32 count)
{
    t_u32 p;

    m->reserved = T_FALSE;
    for (p = 0U; p < count; ++p) {
        @N@_unpin(m, p);
    }
}

static @N@_status_t @N@_reserve(@N@_t *m)
{
    t_u32 p = 0U;
    @N@_status_t st = @U@_OK;

    while ((p < (t_u32)@U@_PAGES) && (st == @U@_OK)) {
        if (m->space->table[p].pins != 0U) {
            st = @U@_PAGE_FAULT;
        } else {
            st = @N@_pin(m, p, T_TRUE);
            if (st == @U@_OK) {
                p += 1U;
            }
        }
    }
    if (st != @U@_OK) {
        @N@_drop(m, p);
    } else {
        m->reserved = T_TRUE;
        t_assert((p == (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
    }
    return st;
}

/* Start a call's held pins: none, in mode write. */
static void @N@_held_init(@N@_held_t *h, t_bool write)
{
@B     h->key = @N@_no_page;
    h->write = write;
}

@B /*
@B  * Make *held (a region starting at page base) hold page pg of the region:
@B  * nothing to do when it already does, otherwise release the page it holds
@B  * and pin pg. On failure the region holds nothing.
@B  */
@B static @N@_status_t @N@_hold(@N@_t *m, t_u32 *held, t_u32 base, t_u32 pg, t_bool write)
@B {
@B     @N@_status_t st = @U@_OK;
@B
@B     t_assert(((base + pg) < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
@B     if (*held != pg) {
@B         if (*held != @N@_no_page) {
@B             @N@_unpin(m, base + *held);
@B             *held = @N@_no_page;
@B         }
@B         st = @N@_pin(m, base + pg, write);
@B         if (st == @U@_OK) {
@B             *held = pg;
@B         }
@B     }
@B     return st;
@B }
@B
/* A call ends holding no pin: entry and slot accesses unpin at once, key loops drop theirs. */
static void @N@_release(@N@_t *m, @N@_held_t *h)
{
    (void)m;
@B     t_assert((h->key == @N@_no_page) ? T_TRUE : T_FALSE);
    h->write = T_FALSE;
}

/* Advance the space's epoch after a structural change (checked beforehand). */
static void @N@_bump(@N@_t *m)
{
    t_page_status_t ps = t_page_epoch_bump(m->space);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

/*
 * x << n mod 2^32 (0 < n < 32), with the bits that would leave the word
 * masked off first so no shift overflows. The hashes are built from shifts
 * and modular adds only: no multiplication, which keeps their CBMC
 * encoding small (a 32-bit multiplier made a single put/get proof time out).
 */
static t_u32 @N@_shl(t_u32 x, t_u32 n)
{
    return (x & ((t_u32)0xFFFFFFFFUL >> n)) << n;
}

/*
 * The page (within its region) and the index within that page of entry p
 * and of slot s. Every region has the same page count; with one page per
 * region (the reference instances) the page is the constant 0, which keeps
 * the CBMC encoding of every access small.
 */
static t_u32 @N@_ent_page(t_u32 p)
{
    t_assert((p < (t_u32)@U@_CAP) ? T_TRUE : T_FALSE);
@1     return 0U;
@M     return p >> (t_u32)@U@_PAGE_SHIFT;
}

static t_u32 @N@_index(t_u32 p)
{
    return p & ((t_u32)@U@_PER_PAGE - 1U);
}

static t_u32 @N@_slot_page(t_u32 s)
{
    t_assert((s < (t_u32)@U@_SLOTS) ? T_TRUE : T_FALSE);
@1     return 0U;
@M     return s >> (t_u32)@U@_SLOT_SHIFT;
}

static t_u32 @N@_slot_in(t_u32 s)
{
    return s & ((t_u32)@U@_SLOTS_PER_PAGE - 1U);
}

/*
 * The first slot of the probe for hash h (h % @U@_SLOTS) and the slot after
 * s (wrapping to 0). With one index page the slot count is a power of two
 * and a mask does both.
 */
static t_u32 @N@_slot_of(t_u32 h)
{
@1     return h & ((t_u32)@U@_SLOTS - 1U);
@M     return h % (t_u32)@U@_SLOTS;
}

static t_u32 @N@_slot_next(t_u32 s)
{
    t_assert((s < (t_u32)@U@_SLOTS) ? T_TRUE : T_FALSE);
@1     return (s + 1U) & ((t_u32)@U@_SLOTS - 1U);
@M     return ((s + 1U) < (t_u32)@U@_SLOTS) ? (s + 1U) : 0U;
}

/* Copy slot s to *out. */
static @N@_status_t @N@_slot_get(@N@_t *m, const @N@_held_t *h, t_u32 s, t_u32 *out)
{
    t_u32 pg = @N@_slot_page(s);
    @N@_status_t st;

    t_assert((s < (t_u32)@U@_SLOTS) ? T_TRUE : T_FALSE);
    st = @N@_pin(m, (t_u32)@U@_INDEX_BASE + pg, h->write);
    if (st == @U@_OK) {
        *out = m->slots[pg].s[@N@_slot_in(s)];
        @N@_unpin(m, (t_u32)@U@_INDEX_BASE + pg);
    }
    return st;
}

/* Write v to slot s. */
static @N@_status_t @N@_slot_set(@N@_t *m, const @N@_held_t *h, t_u32 s, t_u32 v)
{
    t_u32 pg = @N@_slot_page(s);
    @N@_status_t st;

    t_assert(((s < (t_u32)@U@_SLOTS) && (h->write == T_TRUE)) ? T_TRUE : T_FALSE);
    st = @N@_pin(m, (t_u32)@U@_INDEX_BASE + pg, h->write);
    if (st == @U@_OK) {
        m->slots[pg].s[@N@_slot_in(s)] = v;
        @N@_unpin(m, (t_u32)@U@_INDEX_BASE + pg);
    }
    return st;
}

/* Copy entry p to *out. */
static @N@_status_t @N@_ent_get(@N@_t *m, const @N@_held_t *h, t_u32 p, @N@_entry_t *out)
{
    t_u32 pg = @N@_ent_page(p);
    @N@_status_t st;

    t_assert((p < (t_u32)@U@_CAP) ? T_TRUE : T_FALSE);
    st = @N@_pin(m, pg, h->write);
    if (st == @U@_OK) {
        *out = m->entries[pg][@N@_index(p)];
        @N@_unpin(m, pg);
    }
    return st;
}

/* Write *in to entry p. */
static @N@_status_t @N@_ent_set(@N@_t *m, const @N@_held_t *h, t_u32 p, const @N@_entry_t *in)
{
    t_u32 pg = @N@_ent_page(p);
    @N@_status_t st;

    t_assert(((p < (t_u32)@U@_CAP) && (h->write == T_TRUE)) ? T_TRUE : T_FALSE);
    st = @N@_pin(m, pg, h->write);
    if (st == @U@_OK) {
        m->entries[pg][@N@_index(p)] = *in;
        @N@_unpin(m, pg);
    }
    return st;
}

/* Empty every index slot, a page at a time. */
static @N@_status_t @N@_index_clear(@N@_t *m, const @N@_held_t *h)
{
    static const @N@_slot_page_t empty = {{0}};
    @N@_status_t st = @U@_OK;
    t_u32 pg = 0U;

    t_assert((h->write == T_TRUE) ? T_TRUE : T_FALSE);
    while ((st == @U@_OK) && (pg < (t_u32)@U@_INDEX_PAGES)) {
        st = @N@_pin(m, (t_u32)@U@_INDEX_BASE + pg, T_TRUE);
        if (st == @U@_OK) {
            m->slots[pg] = empty;
            @N@_unpin(m, (t_u32)@U@_INDEX_BASE + pg);
            pg = pg + 1U;
        }
    }
    t_assert(((st != @U@_OK) || (pg == (t_u32)@U@_INDEX_PAGES)) ? T_TRUE : T_FALSE);
    return st;
}
@B
@B /* The key page of key byte at (as above), and the offset within it. */
@B static t_u32 @N@_key_page(t_u32 at)
@B {
@B     t_assert((at < @N@_key_bytes) ? T_TRUE : T_FALSE);
@B @1     return 0U;
@B @M     return at >> (t_u32)@U@_KEY_PAGE_SHIFT;
@B }
@B
@B static t_u32 @N@_key_in(t_u32 at)
@B {
@B     return at & ((t_u32)@U@_KEY_PAGE_BYTES - 1U);
@B }
@B
@B /* OK for a usable key/key_len: ERR_ARG for a NULL key with bytes (first), RANGE when too long. */
@B static @N@_status_t @N@_key_check(const t_u8 *key, t_u32 key_len)
@B {
@B     @N@_status_t st = @U@_OK;
@B
@B     if ((key == NULL) && (key_len != 0U)) {
@B         st = @U@_ERR_ARG;
@B     } else if (key_len > (t_u32)@U@_KEY_MAX) {
@B         st = @U@_RANGE;
@B     } else {
@B         st = @U@_OK;
@B     }
@B     t_assert(((st != @U@_OK) || (key != NULL) || (key_len == 0U)) ? T_TRUE : T_FALSE);
@B     return st;
@B }
@B
@B /* Hold the key page of key byte at (below @N@_key_bytes). */
@B static @N@_status_t @N@_key_at(@N@_t *m, @N@_held_t *h, t_u32 at)
@B {
@B     t_assert((at < @N@_key_bytes) ? T_TRUE : T_FALSE);
@B     return @N@_hold(m, &h->key, (t_u32)@U@_KEY_BASE, @N@_key_page(at), h->write);
@B }
@B
@B /* Drop the key page pin @N@_key_at holds, if any. */
@B static void @N@_key_done(@N@_t *m, @N@_held_t *h)
@B {
@B     if (h->key != @N@_no_page) {
@B         @N@_unpin(m, (t_u32)@U@_KEY_BASE + h->key);
@B         h->key = @N@_no_page;
@B     }
@B }
@B
@B /*
@B  * The key byte loops below run over the byte count they are given and
@B  * nothing else, so their bound is the key's length; each holds one key
@B  * page at a time and drops it before it returns.
@B  */
@B
@B /* Copy key[0..n-1] to key bytes off..off+n-1 (below @N@_key_bytes). */
@B static @N@_status_t @N@_key_store(@N@_t *m, @N@_held_t *h, t_u32 off, const t_u8 *key, t_u32 n)
@B {
@B     @N@_status_t st = @U@_OK;
@B     t_u32 i = 0U;
@B
@B     t_assert((n <= (@N@_key_bytes - off)) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (i < n)) {
@B         st = @N@_key_at(m, h, off + i);
@B         if (st == @U@_OK) {
@B             m->keys[h->key][@N@_key_in(off + i)] = key[i];
@B             i = i + 1U;
@B         }
@B     }
@B     @N@_key_done(m, h);
@B     return st;
@B }
@B
@B /* Copy key bytes off..off+n-1 to out[0..n-1]. */
@B static @N@_status_t @N@_key_load(@N@_t *m, @N@_held_t *h, t_u32 off, t_u8 *out, t_u32 n)
@B {
@B     @N@_status_t st = @U@_OK;
@B     t_u32 i = 0U;
@B
@B     t_assert((n <= (@N@_key_bytes - off)) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (i < n)) {
@B         st = @N@_key_at(m, h, off + i);
@B         if (st == @U@_OK) {
@B             out[i] = m->keys[h->key][@N@_key_in(off + i)];
@B             i = i + 1U;
@B         }
@B     }
@B     @N@_key_done(m, h);
@B     return st;
@B }
@B
@B /* *eq = T_TRUE when key bytes off..off+n-1 equal key[0..n-1]. */
@B static @N@_status_t @N@_key_equal(@N@_t *m, @N@_held_t *h, t_u32 off, const t_u8 *key, t_u32 n,
@B                                   t_bool *eq)
@B {
@B     @N@_status_t st = @U@_OK;
@B     t_u32 i = 0U;
@B     t_bool same = T_TRUE;
@B
@B     t_assert((n <= (@N@_key_bytes - off)) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (i < n)) {
@B         st = @N@_key_at(m, h, off + i);
@B         if (st == @U@_OK) {
@B             if (m->keys[h->key][@N@_key_in(off + i)] != key[i]) {
@B                 same = T_FALSE;
@B             }
@B             i = i + 1U;
@B         }
@B     }
@B     @N@_key_done(m, h);
@B     if (st == @U@_OK) {
@B         *eq = same;
@B     }
@B     return st;
@B }
@B
@B /*
@B  * Move key bytes src..src+n-1 down to dst..dst+n-1 (dst <= src); a forward
@B  * copy, so overlapping ranges are fine. The byte is read before the
@B  * destination's page is held, so the region holds one page at a time.
@B  */
@B static @N@_status_t @N@_key_move(@N@_t *m, @N@_held_t *h, t_u32 src, t_u32 dst, t_u32 n)
@B {
@B     @N@_status_t st = @U@_OK;
@B     t_u32 i = 0U;
@B
@B     t_assert(((dst <= src) && (n <= (@N@_key_bytes - src))) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (i < n)) {
@B         t_u8 b = 0U;
@B
@B         st = @N@_key_at(m, h, src + i);
@B         if (st == @U@_OK) {
@B             b = m->keys[h->key][@N@_key_in(src + i)];
@B             st = @N@_key_at(m, h, dst + i);
@B         }
@B         if (st == @U@_OK) {
@B             m->keys[h->key][@N@_key_in(dst + i)] = b;
@B             i = i + 1U;
@B         }
@B     }
@B     @N@_key_done(m, h);
@B     return st;
@B }
@B
@B /* *eq = T_TRUE when live entry *e holds key *k. */
@B static @N@_status_t @N@_matches(@N@_t *m, @N@_held_t *hd, const @N@_entry_t *e,
@B                                 const @N@_kref_t *k, t_bool *eq)
@B {
@B     @N@_status_t st = @U@_OK;
@B     t_bool same = T_FALSE;
@B
@B     if ((e->hash == k->h) && (e->key_len == k->len)) {
@B         st = @N@_key_equal(m, hd, e->key_off, k->key, k->len, &same);
@B     }
@B     *eq = same;
@B     return st;
@B }
@W
@W /* *eq = T_TRUE when live entry *e holds key *k. */
@W static @N@_status_t @N@_matches(@N@_t *m, @N@_held_t *hd, const @N@_entry_t *e,
@W                                 const @N@_kref_t *k, t_bool *eq)
@W {
@W     (void)m;
@W     (void)hd;
@W     *eq = ((e->hash == k->h) && (e->key == k->key)) ? T_TRUE : T_FALSE;
@W     return @U@_OK;
@W }

/* Fill *k with key and its hash. */
static void @N@_kref(@N@_kref_t *k, @KP@)
{
@B     k->key = key.ptr;
@B     k->len = key.len;
@W     k->key = key;
@B     k->h = @N@_hash(key.ptr, key.len);
@W     k->h = @N@_hash(key);
}

/*
 * One step of a probe for *k: slot s holds v. An empty slot ends the probe
 * (absent); a tombstone is remembered as the insertion slot if it is the
 * first; an entry is compared with the key and ends the probe on a match.
 */
static @N@_status_t @N@_visit(@N@_t *m, @N@_held_t *hd, const @N@_kref_t *k, t_u32 s, t_u32 v,
                              @N@_probe_t *pr)
{
    @N@_status_t st = @U@_OK;

    if ((v == 0U) || (v == @N@_tomb)) {
        if (pr->slot == @N@_no_slot) {
            pr->slot = s;
        }
        pr->done = (v == 0U) ? T_TRUE : T_FALSE;
    } else {
        @N@_entry_t e;
        t_bool hit = T_FALSE;

        t_assert(((v - 1U) < m->used) ? T_TRUE : T_FALSE);
        st = @N@_ent_get(m, hd, v - 1U, &e);
        if (st == @U@_OK) {
            t_assert(e.live);
            st = @N@_matches(m, hd, &e, k, &hit);
        }
        if ((st == @U@_OK) && (hit == T_TRUE)) {
            pr->found = T_TRUE;
            pr->pos = v - 1U;
            pr->slot = s;
            pr->done = T_TRUE;
        }
    }
    return st;
}

/*
 * Probe for *k from slot @N@_slot_of(k->h) and fill *pr (see
 * @N@_probe_t); the insertion slot is the first tombstone on the probe
 * path, or the empty slot that ended it.
 */
static @N@_status_t @N@_find(@N@_t *m, @N@_held_t *hd, const @N@_kref_t *k, @N@_probe_t *pr)
{
    @N@_status_t st = @U@_OK;
    t_u32 s = @N@_slot_of(k->h);
    t_u32 steps = 0U;

    pr->found = T_FALSE;
    pr->done = T_FALSE;
    pr->slot = @N@_no_slot;
    pr->pos = 0U;
    while ((st == @U@_OK) && (pr->done == T_FALSE) && (steps < (t_u32)@U@_SLOTS)) {
        t_u32 v = 0U;

        st = @N@_slot_get(m, hd, s, &v);
        if (st == @U@_OK) {
            st = @N@_visit(m, hd, k, s, v, pr);
        }
        s = @N@_slot_next(s);
        steps = steps + 1U;
    }
    /* At most used <= half the slots are not empty: the probe met an empty slot or the key. */
    t_assert(((st != @U@_OK) || (pr->done == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

/* The first empty slot on the probe path of hash h (the index has no tombstones). */
static @N@_status_t @N@_free_slot(@N@_t *m, const @N@_held_t *hd, t_u32 h, t_u32 *slot)
{
    @N@_status_t st = @U@_OK;
    t_u32 s = @N@_slot_of(h);
    t_u32 steps = 0U;
    t_bool done = T_FALSE;

    while ((st == @U@_OK) && (done == T_FALSE) && (steps < (t_u32)@U@_SLOTS)) {
        t_u32 v = 0U;

        st = @N@_slot_get(m, hd, s, &v);
        if ((st == @U@_OK) && (v == 0U)) {
            *slot = s;
            done = T_TRUE;
        } else {
            s = @N@_slot_next(s);
            steps = steps + 1U;
        }
    }
    t_assert(((st != @U@_OK) || (done == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

/*
 * Slide the live entries down in order (byte keys move with them) and
 * rebuild the index from their stored hashes. The contents do not change;
 * used becomes len (and key_used key_live for byte keys).
 */
@B static @N@_status_t @N@_compact(@N@_t *m, @N@_held_t *hd)
@W static @N@_status_t @N@_compact(@N@_t *m, const @N@_held_t *hd)
{
    @N@_status_t st = @U@_OK;
    t_u32 src = 0U;
    t_u32 dst = 0U;
@B     t_u32 koff = 0U;

    while ((st == @U@_OK) && (src < m->used)) {
        @N@_entry_t e;

        st = @N@_ent_get(m, hd, src, &e);
        if ((st == @U@_OK) && (e.live == T_TRUE)) {
@B             if (e.key_off != koff) {
@B                 st = @N@_key_move(m, hd, e.key_off, koff, e.key_len);
@B                 e.key_off = koff;
@B             }
@B             koff = koff + e.key_len;
@B             if ((st == @U@_OK) && (src != dst)) {
@W             if (src != dst) {
                st = @N@_ent_set(m, hd, dst, &e);
            }
            dst = dst + 1U;
        }
        src = src + 1U;
    }
    if (st == @U@_OK) {
        t_assert((dst == m->len) ? T_TRUE : T_FALSE);
@B         t_assert((koff == m->key_live) ? T_TRUE : T_FALSE);
        m->used = dst;
@B         m->key_used = koff;
        st = @N@_index_clear(m, hd);
    }
    src = 0U;
    while ((st == @U@_OK) && (src < m->used)) {
        @N@_entry_t e;
        t_u32 s = 0U;

        st = @N@_ent_get(m, hd, src, &e);
        if (st == @U@_OK) {
            st = @N@_free_slot(m, hd, e.hash, &s);
        }
        if (st == @U@_OK) {
            st = @N@_slot_set(m, hd, s, src + 1U);
        }
        src = src + 1U;
    }
    return st;
}

/* T_TRUE when a new key (of key_len bytes) fits after the last entry (and key byte). */
static t_bool @N@_tail_room(const @N@_t *m@KLENP@)
{
    t_bool ok = (m->used < (t_u32)@U@_CAP) ? T_TRUE : T_FALSE;

@B     if (key_len > (@N@_key_bytes - m->key_used)) {
@B         ok = T_FALSE;
@B     }
    return ok;
}

/* T_TRUE when a new key (of key_len bytes) fits once the deleted entries are gone. */
static t_bool @N@_live_room(const @N@_t *m@KLENP@)
{
    t_bool ok = (m->len < (t_u32)@U@_CAP) ? T_TRUE : T_FALSE;

@B     if (key_len > (@N@_key_bytes - m->key_live)) {
@B         ok = T_FALSE;
@B     }
    return ok;
}

/* Add absent key *k (insertion slot slot from @N@_find) with *value. */
@B static @N@_status_t @N@_insert(@N@_t *m, @N@_held_t *hd, const @N@_kref_t *k, t_u32 slot,
@W static @N@_status_t @N@_insert(@N@_t *m, const @N@_held_t *hd, const @N@_kref_t *k, t_u32 slot,
                               const @E@ *value)
{
    @N@_status_t st = @U@_OK;
    t_u32 s = slot;

    if (t_page_epoch(m->space) == @N@_epoch_max) {
        st = @U@_EPOCH_LIMIT;
    } else if (@N@_live_room(m@KREFLEN@) == T_FALSE) {
        st = @U@_FULL;
    } else if (@N@_tail_room(m@KREFLEN@) == T_FALSE) {
        st = @N@_compact(m, hd);
        if (st == @U@_OK) {
            st = @N@_free_slot(m, hd, k->h, &s);
        }
    } else {
        st = @U@_OK;
    }
    if (st == @U@_OK) {
        @N@_entry_t e;
        t_u32 p = m->used;

        t_assert(((p < (t_u32)@U@_CAP) && (s < (t_u32)@U@_SLOTS)) ? T_TRUE : T_FALSE);
@B         e.key_off = m->key_used;
@B         e.key_len = k->len;
@B         st = @N@_key_store(m, hd, e.key_off, k->key, k->len);
@W         e.key = k->key;
        e.hash = k->h;
        e.live = T_TRUE;
        e.value = *value;
@B         if (st == @U@_OK) {
@B             st = @N@_ent_set(m, hd, p, &e);
@B         }
@W         st = @N@_ent_set(m, hd, p, &e);
        if (st == @U@_OK) {
            st = @N@_slot_set(m, hd, s, p + 1U);
        }
        if (st == @U@_OK) {
            m->used = p + 1U;
            m->len = m->len + 1U;
@B             m->key_used = m->key_used + k->len;
@B             m->key_live = m->key_live + k->len;
            @N@_bump(m);
        }
    }
    return st;
}

@N@_status_t @N@_init(@N@_t *m, t_page_space_t *space)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((m != NULL) && (space != NULL)) {
        if (t_page_check_epoch(space, t_page_epoch(space)) == T_PAGE_OK) {
            /* No codec for the three separate map regions. */
            if ((space->ops == &T_PAGE_OPS_NONE) && (space->n_used == 0U)
                && (t_page_pages(space) >= (t_u32)@U@_PAGES)) {
                @N@_held_t hd;
                t_u32 p = 0U;

                m->space = space;
                m->reserved = T_FALSE;
                m->used = 0U;
                m->len = 0U;
@B                 m->key_used = 0U;
@B                 m->key_live = 0U;
                st = @U@_OK;
                /* First pins in page order: page p takes frame p. */
                while ((st == @U@_OK) && (p < (t_u32)@U@_PAGES)) {
                    st = @N@_pin(m, p, T_FALSE);
                    if (st == @U@_OK) {
                        @N@_unpin(m, p);
                        p = p + 1U;
                    }
                }
                if (st == @U@_OK) {
                    @N@_held_init(&hd, T_TRUE);
                    st = @N@_index_clear(m, &hd);
                    @N@_release(m, &hd);
                }
                if (st != @U@_OK) {
                    m->space = NULL;
                }
                t_assert(((st != @U@_OK) || (@N@_valid(m) == T_TRUE)) ? T_TRUE : T_FALSE);
            }
        }
    }
    return st;
}

@N@_status_t @N@_put(@N@_t *m, @KP@, const @E@ *value)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((@N@_valid(m) == T_TRUE) && (value != NULL)) {
        st = @N@_reserve(m);
    }
    if (st == @U@_OK) {
@B         st = @N@_key_check(key.ptr, key.len);
@B         if (st == @U@_OK) {
@W         {
            @N@_held_t hd;
            @N@_kref_t k;
            @N@_probe_t pr;

            @N@_held_init(&hd, T_TRUE);
            @N@_kref(&k, @KA@);
            st = @N@_find(m, &hd, &k, &pr);
            if ((st == @U@_OK) && (pr.found == T_TRUE)) {
                @N@_entry_t e;

                st = @N@_ent_get(m, &hd, pr.pos, &e);
                if (st == @U@_OK) {
                    e.value = *value;
                    st = @N@_ent_set(m, &hd, pr.pos, &e);
                }
            } else if (st == @U@_OK) {
                st = @N@_insert(m, &hd, &k, pr.slot, value);
            } else {
                t_assert((st != @U@_OK) ? T_TRUE : T_FALSE);
            }
            @N@_release(m, &hd);
        }
        @N@_drop(m, (t_u32)@U@_PAGES);
    }
    return st;
}

@N@_status_t @N@_get(@N@_t *m, @KP@, @E@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((@N@_valid(m) == T_TRUE) && (out != NULL)) {
@B         st = @N@_key_check(key.ptr, key.len);
@B         if (st == @U@_OK) {
@W         {
            @N@_held_t hd;
            @N@_kref_t k;
            @N@_probe_t pr;

            @N@_held_init(&hd, T_FALSE);
            @N@_kref(&k, @KA@);
            st = @N@_find(m, &hd, &k, &pr);
            if ((st == @U@_OK) && (pr.found == T_FALSE)) {
                st = @U@_NOT_FOUND;
            } else if (st == @U@_OK) {
                @N@_entry_t e;

                st = @N@_ent_get(m, &hd, pr.pos, &e);
                if (st == @U@_OK) {
                    *out = e.value;
                }
            } else {
                t_assert((st != @U@_OK) ? T_TRUE : T_FALSE);
            }
            @N@_release(m, &hd);
        }
    }
    return st;
}

@N@_status_t @N@_del(@N@_t *m, @KP@)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (@N@_valid(m) == T_TRUE) {
        st = @N@_reserve(m);
    }
    if (st == @U@_OK) {
@B         st = @N@_key_check(key.ptr, key.len);
@B         if (st == @U@_OK) {
@W         {
            @N@_held_t hd;
            @N@_kref_t k;
            @N@_probe_t pr;

            @N@_held_init(&hd, T_TRUE);
            @N@_kref(&k, @KA@);
            st = @N@_find(m, &hd, &k, &pr);
            if ((st == @U@_OK) && (pr.found == T_FALSE)) {
                st = @U@_NOT_FOUND;
            } else if ((st == @U@_OK) && (t_page_epoch(m->space) == @N@_epoch_max)) {
                st = @U@_EPOCH_LIMIT;
            } else if (st == @U@_OK) {
                @N@_entry_t e;

                st = @N@_ent_get(m, &hd, pr.pos, &e);
                if (st == @U@_OK) {
                    e.live = T_FALSE;
                    st = @N@_ent_set(m, &hd, pr.pos, &e);
                }
                if (st == @U@_OK) {
                    st = @N@_slot_set(m, &hd, pr.slot, @N@_tomb);
                }
                if (st == @U@_OK) {
                    t_assert((m->len > 0U) ? T_TRUE : T_FALSE);
                    m->len = m->len - 1U;
@B                     m->key_live = m->key_live - e.key_len;
                    @N@_bump(m);
                }
            } else {
                t_assert((st != @U@_OK) ? T_TRUE : T_FALSE);
            }
            @N@_release(m, &hd);
        }
        @N@_drop(m, (t_u32)@U@_PAGES);
    }
    return st;
}

t_u32 @N@_len(const @N@_t *m)
{
    t_u32 n = 0U;

    if (@N@_valid(m) == T_TRUE) {
        n = m->len;
    }
    return n;
}

t_u32 @N@_cap(const @N@_t *m)
{
    t_u32 n = 0U;

    if (@N@_valid(m) == T_TRUE) {
        n = (t_u32)@U@_CAP;
    }
    return n;
}

@N@_status_t @N@_clear(@N@_t *m)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (@N@_valid(m) == T_TRUE) {
        st = @N@_reserve(m);
    }
    if (st == @U@_OK) {
        if (t_page_epoch(m->space) == @N@_epoch_max) {
            st = @U@_EPOCH_LIMIT;
        } else {
            @N@_held_t hd;

            @N@_held_init(&hd, T_TRUE);
            st = @N@_index_clear(m, &hd);
            @N@_release(m, &hd);
            if (st == @U@_OK) {
                m->used = 0U;
                m->len = 0U;
@B                 m->key_used = 0U;
@B                 m->key_live = 0U;
                @N@_bump(m);
                t_assert(@N@_valid(m));
            }
        }
        @N@_drop(m, (t_u32)@U@_PAGES);
    }
    return st;
}

@N@_status_t @N@_iter_begin(const @N@_t *m, @N@_iter_t *it)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((@N@_valid(m) == T_TRUE) && (it != NULL)) {
        it->pos = 0U;
        it->epoch = t_page_epoch(m->space);
        st = @U@_OK;
    }
    return st;
}
@B
@B /* Copy the key of *e to key_out (key_cap bytes) and its length to *key_len. */
@B static @N@_status_t @N@_key_out(@N@_t *m, @N@_held_t *hd, const @N@_entry_t *e, t_u8 *key_out,
@B                                 t_u32 key_cap, t_u32 *key_len)
@B {
@B     @N@_status_t st = @U@_RANGE;
@B
@B     if (e->key_len <= key_cap) {
@B         st = @N@_key_load(m, hd, e->key_off, key_out, e->key_len);
@B         if (st == @U@_OK) {
@B             *key_len = e->key_len;
@B         }
@B     }
@B     return st;
@B }

@N@_status_t @N@_iter_next(@N@_t *m, @N@_iter_t *it, @ITKEY@, @E@ *value)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((@N@_valid(m) == T_TRUE) && (it != NULL) && (value != NULL)@ITOK@) {
        if (t_page_check_epoch(m->space, it->epoch) != T_PAGE_OK) {
            st = @U@_ITER_INVALIDATED;
        } else {
            @N@_held_t hd;
            t_u32 p = it->pos;
            t_bool live = T_FALSE;
            @N@_entry_t e;

            @N@_held_init(&hd, T_FALSE);
            st = @U@_OK;
            while ((st == @U@_OK) && (live == T_FALSE) && (p < m->used)) {
                st = @N@_ent_get(m, &hd, p, &e);
                if ((st == @U@_OK) && (e.live == T_TRUE)) {
                    live = T_TRUE;
                } else {
                    p = p + 1U;
                }
            }
            if ((st == @U@_OK) && (live == T_FALSE)) {
                st = @U@_END;
            } else if (st == @U@_OK) {
@B                 st = @N@_key_out(m, &hd, &e, key_out, key_cap, key_len);
@B                 if (st == @U@_OK) {
@B                     *value = e.value;
@B                     it->pos = p + 1U;
@B                 }
@W                 *key = e.key;
@W                 *value = e.value;
@W                 it->pos = p + 1U;
                t_assert(((st != @U@_OK) || (it->pos <= m->used)) ? T_TRUE : T_FALSE);
            } else {
                t_assert((st != @U@_OK) ? T_TRUE : T_FALSE);
            }
            @N@_release(m, &hd);
        }
    }
    return st;
}
@B
@B t_u32 @N@_hash(const t_u8 *key, t_u32 key_len)
@B {
@B     t_u32 h = (t_u32)2166136261UL;
@B
@B     if (key != NULL) {
@B         t_u32 i;
@B
@B         for (i = 0U; i < key_len; ++i) {
@B             h = h ^ (t_u32)key[i];
@B             /* h * 16777619 = h * (2^24 + 2^8 + 2^7 + 2^4 + 2^1 + 1), mod 2^32. */
@B             h = t_wrap_add_u32(t_wrap_add_u32(t_wrap_add_u32(@N@_shl(h, 24U), @N@_shl(h, 8U)),
@B                                               t_wrap_add_u32(@N@_shl(h, 7U), @N@_shl(h, 4U))),
@B                                t_wrap_add_u32(@N@_shl(h, 1U), h));
@B         }
@B     }
@B     t_assert(((key != NULL) || (h == (t_u32)2166136261UL)) ? T_TRUE : T_FALSE);
@B     return h;
@B }
@W
@W t_u32 @N@_hash(t_u32 key)
@W {
@W     t_u32 h = key;
@W
@W     h = t_wrap_add_u32(~h, @N@_shl(h, 15U));
@W     h = h ^ (h >> 12);
@W     h = t_wrap_add_u32(h, @N@_shl(h, 2U));
@W     h = h ^ (h >> 4);
@W     /* h * 2057 = h * (1 + 2^3 + 2^11), mod 2^32. */
@W     h = t_wrap_add_u32(t_wrap_add_u32(h, @N@_shl(h, 3U)), @N@_shl(h, 11U));
@W     h = h ^ (h >> 16);
@W     return h;
@W }
`
