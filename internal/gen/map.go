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

// Map geometry (CP 7.19a: stripe pages). Every page is a stripe of
// entries, index slots (load factor at most 1/2, deleted entries included)
// and, for byte keys, key bytes, so any page fits any frame. A resident map
// (--codec none) has --resident-cap stripes of 16 entries, 32 slots and 512
// key bytes; a spill map (--codec) has stripes of 4 entries, 8 slots and 64
// key bytes, whose wire form (176 bytes for byte keys) fits the smallest
// lane's staging page (192 bytes), and as many stripes as its space has
// pages. The longest key is 512 bytes in both. Each split is a shift and a
// mask, as for vec and pool. With one stripe (the reference instances) every
// page index is the constant 0, so their pins touch a concrete page and the
// proofs stay small.
type mapGeometry struct {
	shift, slotShift, keyShift int
}

var (
	mapResident = mapGeometry{shift: 4, slotShift: 5, keyShift: 9}
	mapSpill    = mapGeometry{shift: 2, slotShift: 3, keyShift: 6}
)

// mapKeyMax is the longest key, in bytes, of every byte-key map.
const mapKeyMax = 512

// mapSpillPages is the most pages a spill map's space may have (the spill
// glue's own limit).
const mapSpillPages = "(t_u32)65536UL"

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
		valid:  " &&\n            (m->key_used <= @N@_nkey(m)) && (m->key_live <= m->key_used)",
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
// to --type values with --resident-cap stripes (frames). A codec adds a
// spill binding and the smaller spill stripe.
func generateMapTemplate(req ContainerRequest) ([]OutputFile, error) {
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
	spill := req.Codec != "none"
	geo := mapResident
	logical, minPages := "(t_u32)@U@_PAGES", "@U@_PAGES"
	capDoc := " * The capacity is @U@_CAPACITY entries over @U@_PAGES stripes, fixed at\n * generation time."
	initDoc := " * at least @U@_PAGES pages (the map uses @U@_PAGES) and at most\n * @U@_PAGES frames,"
	if spill {
		geo = mapSpill
		logical, minPages = mapSpillPages, "1"
		capDoc = " * The map has one stripe per page of its space (at most 65536); its\n" +
			" * capacity is @U@_PER_PAGE entries per stripe. @U@_CAPACITY and @U@_SLOTS\n" +
			" * are the values for @U@_PAGES stripes (as many as the frames)."
		initDoc = " * at least one page (one stripe per page, at most 65536) and at most\n * @U@_PAGES frames,"
	}
	pages := req.ResidentCap
	per, sper, kpb := 1<<geo.shift, 1<<geo.slotShift, 1<<geo.keyShift
	onePage := pages == 1 && !spill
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
		"@PAGES@", strconv.Itoa(pages),
		"@PER@", strconv.Itoa(per),
		"@SHIFT@", strconv.Itoa(geo.shift),
		"@CAP@", strconv.Itoa(pages*per),
		"@SLOTS@", strconv.Itoa(pages*sper),
		"@SPER@", strconv.Itoa(sper),
		"@SSHIFT@", strconv.Itoa(geo.slotShift),
		"@KPB@", strconv.Itoa(kpb),
		"@KSHIFT@", strconv.Itoa(geo.keyShift),
		"@KMAX@", strconv.Itoa(mapKeyMax),
	)
	// The mode pieces name @U@ themselves, so they go in before r runs.
	// Without a codec the space holds exactly the logical stripes (init
	// refuses fewer), so the clamp would be a constant condition.
	stripes := "(n < " + logical + ") ? n : " + logical
	if !spill {
		stripes = logical
	}
	mode := strings.NewReplacer("@STRIPES@", stripes, "@CAPDOC@", capDoc, "@INITDOC@", initDoc, "@LOGICAL@", logical,
		"@MINPAGES@", minPages)
	render := func(body string) string {
		return r.Replace(kind.Replace(mode.Replace(selectPageLines(selectKeyLines(body, req.Key), onePage))))
	}
	guard := "TGEN_" + strings.ToUpper(req.Name) + "_H"
	hdr := "#ifndef " + guard + "\n#define " + guard + "\n" + wrapLongLines(render(mapHeaderBody), mapLineLimit) +
		"\n#endif /* " + guard + " */\n"
	src := wrapLongLines(render(mapSourceBody), mapLineLimit)
	if spill {
		return spillContainer(req, hdr, src)
	}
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
	return selectMarkedLines(body, "@B", "@W", key == MapKeyBytes)
}

// selectMarkedLines keeps the lines of body that start with the marker first
// (when wantFirst) or second (when not), without the marker and its space,
// and every line that starts with neither.
func selectMarkedLines(body, first, second string, wantFirst bool) string {
	lines := strings.SplitAfter(body, "\n")
	var b strings.Builder
	for _, ln := range lines {
		marker, rest := "", ln
		switch {
		case strings.HasPrefix(ln, first+" ") || strings.HasPrefix(ln, second+" "):
			marker, rest = ln[:2], ln[3:]
		case ln == first+"\n" || ln == second+"\n":
			marker, rest = ln[:2], "\n"
		}
		switch {
		case marker == "":
			b.WriteString(ln)
		case (marker == first) == wantFirst:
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
 * Hash map from @KDESC@ keys to @E@ values over a page space (CP 7.8,
 * CP 7.19a; Q21, Q39b). Static geometry: a put of a new key into a full map
 * answers @U@_FULL and nothing ever grows.
 *
 * Layout. Every page of the map is a stripe (@N@_page_t) of
 * @U@_PER_PAGE entries (one dense array in insertion order across the
 * stripes),
@B  * @U@_KEY_PAGE_BYTES key bytes
 * and @U@_SLOTS_PER_PAGE index slots (open addressing with linear probing
 * over all the stripes' slots, so the load factor stays at or below 1/2,
 * deleted entries included).
@B  * A key is copied into the key bytes, so the map never keeps a pointer
@B  * into the caller's memory; a key may be 0 to @U@_KEY_MAX bytes long and
@B  * may run on from one stripe into the next.
@CAPDOC@
 * A stripe sits in whichever frame the space gives it: the map reaches a
 * stripe only through the frame its pin returns and pins one page at a
 * time, so a space with a single frame is enough.
 *
 * Hashing does not depend on pointer values, so the same operations give
 * the same layout and the same iteration order on every lane:
@B  * @N@_hash is 32-bit FNV-1a over the key bytes.
@W  * @N@_hash is a fixed integer mix of the key (Wang's hash32shift).
 *
 * Delete marks the entry dead; a slot whose entry is dead counts as a
 * deleted slot. When a new key does not fit after the last entry (or, for
 * byte keys, after the last key byte) but would fit without the dead
 * entries, put first compacts: the live entries slide down in their
 * insertion order,
@B  * their key bytes with them,
 * and the index is rebuilt. Iteration visits live entries in insertion
 * order.
 *
 * The caller owns the page table and sets up the space
 * (t_page_space_init with at most @U@_PAGES frames, none used yet) and
 * the map is its only user; the caller must own the space exclusively for
 * the duration of a call.
 *
 * put of a new key, del and clear are structural changes: they bump the
 * space's epoch, so an iterator taken before one answers
 * @U@_ITER_INVALIDATED. A put that replaces the value of a key already
 * present is not. A put that must compact first bumps the epoch twice:
 * when the compaction starts and when the key goes in.
 *
 * Faults. Over a spill backend every page switch can fail. A call that
 * answers @U@_PAGE_FAULT changed nothing a caller can see (keys, values,
 * insertion order), and repeating it gives the answer it would have given
 * without the fault. Work that spans pages (a compaction, the index wipe
 * of clear) is recorded in the map before it starts, and every call that
 * reads pages finishes it first: after a fault even get or iter_next may
 * write pages, and answers PAGE_FAULT while that work cannot finish. clear
 * needs no page: it empties the map at once and wipes the index then or,
 * after a fault, at the start of the next call.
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
 * Geometry: stripes (the frame count, and the page count of a resident
 * map), entries per stripe (@U@_PER_PAGE = 1 << @U@_PAGE_SHIFT), slots per
 * stripe (@U@_SLOTS_PER_PAGE = 1 << @U@_SLOT_SHIFT),
@B  * key bytes per stripe (1 << @U@_KEY_PAGE_SHIFT), the longest key,
 * and the capacity and slot count of @U@_PAGES stripes.
 */
enum {
    @U@_PAGES = @PAGES@,
    @U@_PER_PAGE = @PER@,
    @U@_PAGE_SHIFT = @SHIFT@,
    @U@_SLOTS_PER_PAGE = @SPER@,
    @U@_SLOT_SHIFT = @SSHIFT@,
@B     @U@_KEY_PAGE_BYTES = @KPB@,
@B     @U@_KEY_PAGE_SHIFT = @KSHIFT@,
@B     @U@_KEY_MAX = @KMAX@,
    @U@_CAPACITY = @CAP@,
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

/* The index slots of one stripe (a struct, so they clear in one assignment). */
typedef struct @N@_slot_page_s {
    t_u32 s[@U@_SLOTS_PER_PAGE];
} @N@_slot_page_t;

/* One stripe: entries, index slots and key bytes. Treat the fields as private. */
typedef struct @N@_page_s {
    @N@_entry_t e[@U@_PER_PAGE];
    @N@_slot_page_t slots;
@B     t_u8 k[@U@_KEY_PAGE_BYTES];
} @N@_page_t;

/*
 * The map. Treat the fields as private. space is the caller's page space
 * and frames[f] the stripe frame f holds; stripes is the map's page count;
 * entries 0..used-1 are taken (len of them live); a slot holds 0 (empty)
 * or p + 1 for entry p.
@B  * Key bytes 0..key_used-1 are taken, key_live of them by live entries.
 * job is the unfinished multi-page work (0 none, 1 compaction moving
 * entries, 2 index wipe, 3 index rebuild) and its cursors are jsrc and
@B  * jdst (jkoff and jkdone for the key bytes).
@W  * jdst.
 */
typedef struct @N@_s {
    t_page_space_t *space;
    @N@_page_t frames[@U@_PAGES];
    t_u32 stripes;
    t_u32 used;
    t_u32 len;
@B     t_u32 key_used;
@B     t_u32 key_live;
    t_u32 job;
    t_u32 jsrc;
    t_u32 jdst;
@B     t_u32 jkoff;
@B     t_u32 jkdone;
} @N@_t;

/* An iterator: the next entry to look at and the epoch it was taken at. */
typedef struct @N@_iter_s {
    t_u32 pos;
    t_page_count_t epoch;
} @N@_iter_t;

/*
 * Make m an empty map over space, an initialised page space with no page
@INITDOC@
 * used yet, and wipe its index. ERR_ARG when m or space is NULL, space is
 * not an initialised space, it has too few pages or a page is already in
 * a frame; PAGE_FAULT when a stripe cannot be pinned or the space gives a
 * frame past @U@_PAGES (m is then not initialised). Drop every iterator
 * from before an init first: the epoch of a space set up again starts at 0.
 */
@N@_status_t @N@_init(@N@_t *m, t_page_space_t *space);

/*
 * Map key to a copy of *value: replace the value when key is present,
 * otherwise add the key after the last one (compacting first when only
 * deleted entries are in the way). FULL when the map holds its capacity of
@B  * live keys or the live keys' bytes plus key.len exceed the key bytes;
@B  * RANGE when key.len > @U@_KEY_MAX;
@W  * live keys;
 * EPOCH_LIMIT when a new key is refused because the space's epoch cannot
 * advance (checked before FULL; a put that must compact needs two epoch
 * steps); PAGE_FAULT when a page cannot be pinned;
@B  * ERR_ARG when m is not an initialised map, value is NULL, or key.ptr is NULL
@B  * and key.len is not 0 (checked before RANGE).
@W  * ERR_ARG when m is not an initialised map or value is NULL.
 */
@N@_status_t @N@_put(@N@_t *m, @KP@, const @E@ *value);

/* It stores a copy of the value, and with it whatever that names:
 * @tartarus-resource keeps=@N@_put:value */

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

/*
 * The capacity: @U@_PER_PAGE entries per stripe; 0 when m is not an
 * initialised map.
 */
t_u32 @N@_cap(const @N@_t *m);

/*
 * Remove every key and bump the epoch, even when m is already empty. Needs
 * no page (see Faults above). EPOCH_LIMIT when the space's epoch cannot
 * advance; ERR_ARG when m is not an initialised map.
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
 * Index slot of a key: hash % the map's slot count (probing then walks up,
 * wrapping from the last slot to slot 0).
 */
t_u32 @N@_hash(@HASHP@);
`

const mapSourceBody = `#include "@N@.h"

/*
 * Hash map with @KDESC@ keys (CP 7.8, CP 7.19a); the contract is in @N@.h.
 * Invariants of an initialised map with no job pending: len <= used <= the
 * capacity; a slot holds 0 (empty) or p + 1 with p < used; every live
 * entry is reachable from its slot on its probe path, and a slot whose
 * entry is dead counts as deleted; at most used slots are not empty, so a
 * probe always meets an empty slot.
@B  * Entry p's key bytes are key_off..key_off+key_len-1, in entry order and
@B  * below key_used; key_live counts the bytes of live entries.
 * A pending job (a compaction or an index wipe) breaks these until it ends,
 * so every call that reads pages runs it to its end first (@N@_settle).
 * Every write before the one that makes a change visible lands where no
@B  * reader looks (an entry past used, key bytes past key_used), so a fault
@W  * reader looks (an entry past used), so a fault
 * before that write changes nothing.
 *
 * Pins: every entry or slot access pins its stripe and releases it at once;
 * a key byte loop holds one stripe at a time and drops it before it
 * returns, so at most one page is pinned at any moment and no call returns
 * with a page pinned. A stripe is reached only as m->frames[f] with the
 * frame f its pin returned. A call that changes the map pins for writing,
 * one that only reads pins for reading; a job always writes.
 */

/* Jobs: none, a compaction moving entries down, the index wipe, the index rebuild. */
static const t_u32 @N@_job_none = 0U;
static const t_u32 @N@_job_move = 1U;
static const t_u32 @N@_job_wipe = 2U;
static const t_u32 @N@_job_index = 3U;

/* No slot found yet. */
static const t_u32 @N@_no_slot = (t_u32)0xFFFFFFFFUL;
@B
@B /* No stripe held. */
@B static const t_u32 @N@_no_page = (t_u32)0xFFFFFFFFUL;

/*
 * A call's pin mode and (byte keys) the stripe a key loop holds, or the
 * no-page value, and the frame that stripe sits in.
 */
typedef struct @N@_held_s {
@B     t_u32 key;
@B     t_u32 kf;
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

/*
 * The capacity, the slot count and (byte keys) the key byte count of m.
 * With one stripe (the reference instances) each is a constant, which keeps
 * the CBMC encoding of every access small.
 */
static t_u32 @N@_ncap(const @N@_t *m)
{
@1     (void)m;
@1     return (t_u32)@U@_CAPACITY;
@M     return m->stripes << (t_u32)@U@_PAGE_SHIFT;
}

static t_u32 @N@_nslots(const @N@_t *m)
{
@1     (void)m;
@1     return (t_u32)@U@_SLOTS;
@M     return m->stripes << (t_u32)@U@_SLOT_SHIFT;
}
@B
@B static t_u32 @N@_nkey(const @N@_t *m)
@B {
@B @1     (void)m;
@B @1     return (t_u32)@U@_KEY_PAGE_BYTES;
@B @M     return m->stripes << (t_u32)@U@_KEY_PAGE_SHIFT;
@B }

/* T_TRUE when the stripe count, the pending job and the counts of m are consistent. */
static t_bool @N@_counts_ok(const @N@_t *m)
{
    t_bool ok = T_FALSE;

    if ((m->stripes >= 1U) && (m->stripes <= @LOGICAL@) && (m->job <= @N@_job_index)) {
        if ((m->used <= @N@_ncap(m)) && (m->len <= m->used)@KVALID@) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/* T_TRUE when m is an initialised map whose counts are consistent. */
static t_bool @N@_valid(const @N@_t *m)
{
    t_bool ok = T_FALSE;

    if ((m != NULL) && (m->space != NULL)) {
        ok = @N@_counts_ok(m);
    }
    return ok;
}

/*
 * Pin stripe pg and write the frame that holds it to *f. PAGE_FAULT when
 * the pin fails or the space gives a frame past @U@_PAGES (the pin is
 * released).
 */
static @N@_status_t @N@_pin(@N@_t *m, t_u32 pg, t_bool for_write, t_u32 *f)
{
    @N@_status_t st = @U@_PAGE_FAULT;
    t_u32 got = 0U;

    t_assert((pg < m->stripes) ? T_TRUE : T_FALSE);
    if (t_page_pin(m->space, pg, for_write, &got) == T_PAGE_OK) {
        if (got < (t_u32)@U@_PAGES) {
            *f = got;
            st = @U@_OK;
        } else {
            (void)t_page_unpin(m->space, pg);
        }
    }
    return st;
}

/* Release the pin @N@_pin took on stripe pg. */
static void @N@_unpin(@N@_t *m, t_u32 pg)
{
    t_page_status_t ps = t_page_unpin(m->space, pg);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

/* Start a call's held pins: none, in mode write. */
static void @N@_held_init(@N@_held_t *h, t_bool write)
{
@B     h->key = @N@_no_page;
@B     h->kf = 0U;
    h->write = write;
}

@B /*
@B  * Make h hold stripe pg for a key loop: nothing to do when it already
@B  * does, otherwise release the stripe it holds and pin pg. On failure it
@B  * holds nothing.
@B  */
@B static @N@_status_t @N@_hold(@N@_t *m, @N@_held_t *h, t_u32 pg)
@B {
@B     @N@_status_t st = @U@_OK;
@B
@B     t_assert((pg < m->stripes) ? T_TRUE : T_FALSE);
@B     if (h->key != pg) {
@B         if (h->key != @N@_no_page) {
@B             @N@_unpin(m, h->key);
@B             h->key = @N@_no_page;
@B         }
@B         st = @N@_pin(m, pg, h->write, &h->kf);
@B         if (st == @U@_OK) {
@B             h->key = pg;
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

/*
 * The epoch steps space still has, counted to 2: 0 at the last value (both
 * words 0xFFFFFFFF), 1 just before it, else 2 (the most one call takes).
 */
static t_u32 @N@_epoch_room(const t_page_space_t *space)
{
    t_page_count_t now = t_page_epoch(space);
    t_u32 room = 2U;

    if ((now.hi == (t_u32)0xFFFFFFFFUL) && (now.lo >= (t_u32)0xFFFFFFFEUL)) {
        room = (t_u32)0xFFFFFFFFUL - now.lo;
    }
    t_assert((room <= 2U) ? T_TRUE : T_FALSE);
    return room;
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
 * The stripe and the index within it of entry p and of slot s. With one
 * stripe (the reference instances) the stripe is the constant 0, which
 * keeps the CBMC encoding of every access small.
 */
static t_u32 @N@_ent_page(const @N@_t *m, t_u32 p)
{
    t_assert((p < @N@_ncap(m)) ? T_TRUE : T_FALSE);
@1     return 0U;
@M     return p >> (t_u32)@U@_PAGE_SHIFT;
}

static t_u32 @N@_index(t_u32 p)
{
    return p & ((t_u32)@U@_PER_PAGE - 1U);
}

static t_u32 @N@_slot_page(const @N@_t *m, t_u32 s)
{
    t_assert((s < @N@_nslots(m)) ? T_TRUE : T_FALSE);
@1     return 0U;
@M     return s >> (t_u32)@U@_SLOT_SHIFT;
}

static t_u32 @N@_slot_in(t_u32 s)
{
    return s & ((t_u32)@U@_SLOTS_PER_PAGE - 1U);
}

/*
 * The first slot of the probe for hash h (h % the slot count) and the slot
 * after s (wrapping to 0). With one stripe the slot count is a power of
 * two and a mask does both.
 */
static t_u32 @N@_slot_of(const @N@_t *m, t_u32 h)
{
@1     (void)m;
@1     return h & ((t_u32)@U@_SLOTS - 1U);
@M     return h % @N@_nslots(m);
}

static t_u32 @N@_slot_next(const @N@_t *m, t_u32 s)
{
    t_assert((s < @N@_nslots(m)) ? T_TRUE : T_FALSE);
@1     return (s + 1U) & ((t_u32)@U@_SLOTS - 1U);
@M     return ((s + 1U) < @N@_nslots(m)) ? (s + 1U) : 0U;
}

/* Copy slot s to *out. */
static @N@_status_t @N@_slot_get(@N@_t *m, const @N@_held_t *h, t_u32 s, t_u32 *out)
{
    t_u32 pg = @N@_slot_page(m, s);
    t_u32 f = 0U;
    @N@_status_t st = @N@_pin(m, pg, h->write, &f);

    if (st == @U@_OK) {
        *out = m->frames[f].slots.s[@N@_slot_in(s)];
        @N@_unpin(m, pg);
    }
    return st;
}

/* Write v to slot s. */
static @N@_status_t @N@_slot_set(@N@_t *m, const @N@_held_t *h, t_u32 s, t_u32 v)
{
    t_u32 pg = @N@_slot_page(m, s);
    t_u32 f = 0U;
    @N@_status_t st;

    t_assert((h->write == T_TRUE) ? T_TRUE : T_FALSE);
    st = @N@_pin(m, pg, h->write, &f);
    if (st == @U@_OK) {
        m->frames[f].slots.s[@N@_slot_in(s)] = v;
        @N@_unpin(m, pg);
    }
    return st;
}

/* Copy entry p to *out. */
static @N@_status_t @N@_ent_get(@N@_t *m, const @N@_held_t *h, t_u32 p, @N@_entry_t *out)
{
    t_u32 pg = @N@_ent_page(m, p);
    t_u32 f = 0U;
    @N@_status_t st = @N@_pin(m, pg, h->write, &f);

    if (st == @U@_OK) {
        *out = m->frames[f].e[@N@_index(p)];
        @N@_unpin(m, pg);
    }
    return st;
}

/* Write *in to entry p. */
static @N@_status_t @N@_ent_set(@N@_t *m, const @N@_held_t *h, t_u32 p, const @N@_entry_t *in)
{
    t_u32 pg = @N@_ent_page(m, p);
    t_u32 f = 0U;
    @N@_status_t st;

    t_assert((h->write == T_TRUE) ? T_TRUE : T_FALSE);
    st = @N@_pin(m, pg, h->write, &f);
    if (st == @U@_OK) {
        m->frames[f].e[@N@_index(p)] = *in;
        @N@_unpin(m, pg);
    }
    return st;
}

/* Empty the index slots of stripe pg. */
static @N@_status_t @N@_wipe_page(@N@_t *m, t_u32 pg)
{
    static const @N@_slot_page_t empty = {{0}};
    t_u32 f = 0U;
    @N@_status_t st = @N@_pin(m, pg, T_TRUE, &f);

    if (st == @U@_OK) {
        m->frames[f].slots = empty;
        @N@_unpin(m, pg);
    }
    return st;
}
@B
@B /* The stripe of key byte at (below the key byte count), and the offset within it. */
@B static t_u32 @N@_key_page(const @N@_t *m, t_u32 at)
@B {
@B     t_assert((at < @N@_nkey(m)) ? T_TRUE : T_FALSE);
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
@B /* Hold the stripe of key byte at (below the key byte count). */
@B static @N@_status_t @N@_key_at(@N@_t *m, @N@_held_t *h, t_u32 at)
@B {
@B     return @N@_hold(m, h, @N@_key_page(m, at));
@B }
@B
@B /* Drop the stripe pin @N@_key_at holds, if any. */
@B static void @N@_key_done(@N@_t *m, @N@_held_t *h)
@B {
@B     if (h->key != @N@_no_page) {
@B         @N@_unpin(m, h->key);
@B         h->key = @N@_no_page;
@B     }
@B }
@B
@B /*
@B  * The key byte loops below run over the byte count they are given and
@B  * nothing else, so their bound is the key's length; each holds one stripe
@B  * at a time and drops it before it returns.
@B  */
@B
@B /* Copy key[0..n-1] to key bytes off..off+n-1 (below the key byte count). */
@B static @N@_status_t @N@_key_store(@N@_t *m, @N@_held_t *h, t_u32 off, const t_u8 *key, t_u32 n)
@B {
@B     @N@_status_t st = @U@_OK;
@B     t_u32 i = 0U;
@B
@B     t_assert((n <= (@N@_nkey(m) - off)) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (i < n)) {
@B         st = @N@_key_at(m, h, off + i);
@B         if (st == @U@_OK) {
@B             m->frames[h->kf].k[@N@_key_in(off + i)] = key[i];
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
@B     t_assert((n <= (@N@_nkey(m) - off)) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (i < n)) {
@B         st = @N@_key_at(m, h, off + i);
@B         if (st == @U@_OK) {
@B             out[i] = m->frames[h->kf].k[@N@_key_in(off + i)];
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
@B     t_assert((n <= (@N@_nkey(m) - off)) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (i < n)) {
@B         st = @N@_key_at(m, h, off + i);
@B         if (st == @U@_OK) {
@B             if (m->frames[h->kf].k[@N@_key_in(off + i)] != key[i]) {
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
@B  * Move key bytes src+*done..src+n-1 down to dst+*done..dst+n-1 (dst <=
@B  * src), advancing *done (the compaction's byte cursor) after each byte.
@B  * A forward copy, so overlapping ranges are fine, and a move cut short by
@B  * a fault resumes where it stopped: no byte not yet read has been
@B  * overwritten. The byte is read before the destination's stripe is held,
@B  * so one stripe is held at a time.
@B  */
@B static @N@_status_t @N@_key_move(@N@_t *m, @N@_held_t *h, t_u32 src, t_u32 dst, t_u32 n,
@B                                  t_u32 *done)
@B {
@B     @N@_status_t st = @U@_OK;
@B
@B     t_assert(((dst <= src) && (n <= (@N@_nkey(m) - src)) && (*done <= n)) ? T_TRUE : T_FALSE);
@B     while ((st == @U@_OK) && (*done < n)) {
@B         t_u32 i = *done;
@B         t_u8 b = 0U;
@B
@B         st = @N@_key_at(m, h, src + i);
@B         if (st == @U@_OK) {
@B             b = m->frames[h->kf].k[@N@_key_in(src + i)];
@B             st = @N@_key_at(m, h, dst + i);
@B         }
@B         if (st == @U@_OK) {
@B             m->frames[h->kf].k[@N@_key_in(dst + i)] = b;
@B             *done = i + 1U;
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
 * (absent); a slot whose entry is dead is remembered as the insertion slot
 * if it is the first; a live entry is compared with the key and ends the
 * probe on a match.
 */
static @N@_status_t @N@_visit(@N@_t *m, @N@_held_t *hd, const @N@_kref_t *k, t_u32 s, t_u32 v,
                              @N@_probe_t *pr)
{
    @N@_status_t st = @U@_OK;
    t_bool vacant = T_TRUE;

    if (v != 0U) {
        @N@_entry_t e;
        t_bool hit = T_FALSE;

        t_assert(((v - 1U) < m->used) ? T_TRUE : T_FALSE);
        st = @N@_ent_get(m, hd, v - 1U, &e);
        if ((st == @U@_OK) && (e.live == T_TRUE)) {
            vacant = T_FALSE;
            st = @N@_matches(m, hd, &e, k, &hit);
        }
        if ((st == @U@_OK) && (hit == T_TRUE)) {
            pr->found = T_TRUE;
            pr->pos = v - 1U;
            pr->slot = s;
            pr->done = T_TRUE;
        }
    }
    if ((st == @U@_OK) && (vacant == T_TRUE)) {
        if (pr->slot == @N@_no_slot) {
            pr->slot = s;
        }
        pr->done = (v == 0U) ? T_TRUE : T_FALSE;
    }
    return st;
}

/*
 * Probe for *k from slot @N@_slot_of(m, k->h) and fill *pr (see
 * @N@_probe_t); the insertion slot is the first deleted slot on the probe
 * path, or the empty slot that ended it.
 */
static @N@_status_t @N@_find(@N@_t *m, @N@_held_t *hd, const @N@_kref_t *k, @N@_probe_t *pr)
{
    @N@_status_t st = @U@_OK;
    t_u32 s = @N@_slot_of(m, k->h);
    t_u32 steps = 0U;

    pr->found = T_FALSE;
    pr->done = T_FALSE;
    pr->slot = @N@_no_slot;
    pr->pos = 0U;
    while ((st == @U@_OK) && (pr->done == T_FALSE) && (steps < @N@_nslots(m))) {
        t_u32 v = 0U;

        st = @N@_slot_get(m, hd, s, &v);
        if (st == @U@_OK) {
            st = @N@_visit(m, hd, k, s, v, pr);
        }
        s = @N@_slot_next(m, s);
        steps = steps + 1U;
    }
    /* At most used <= half the slots are not empty: the probe met an empty slot or the key. */
    t_assert(((st != @U@_OK) || (pr->done == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

/* The first empty slot on the probe path of hash h (the rebuilt index has no deleted slots). */
static @N@_status_t @N@_free_slot(@N@_t *m, const @N@_held_t *hd, t_u32 h, t_u32 *slot)
{
    @N@_status_t st = @U@_OK;
    t_u32 s = @N@_slot_of(m, h);
    t_u32 steps = 0U;
    t_bool done = T_FALSE;

    while ((st == @U@_OK) && (done == T_FALSE) && (steps < @N@_nslots(m))) {
        t_u32 v = 0U;

        st = @N@_slot_get(m, hd, s, &v);
        if ((st == @U@_OK) && (v == 0U)) {
            *slot = s;
            done = T_TRUE;
        } else {
            s = @N@_slot_next(m, s);
            steps = steps + 1U;
        }
    }
    t_assert(((st != @U@_OK) || (done == T_TRUE)) ? T_TRUE : T_FALSE);
    return st;
}

/*
 * Job move: slide the live entries down in insertion order from entry jsrc
 * on; jdst is where the next live entry goes.
@B  * jkoff is where its key bytes go and jkdone counts the bytes of entry
@B  * jsrc already moved.
 * The source of every copy is still intact, so after a fault the job
 * resumes at its cursors. Then used becomes len
@B  * (and key_used key_live)
 * and the index wipe follows.
 */
@B static @N@_status_t @N@_move(@N@_t *m, @N@_held_t *hd)
@W static @N@_status_t @N@_move(@N@_t *m, const @N@_held_t *hd)
{
    @N@_status_t st = @U@_OK;

    while ((st == @U@_OK) && (m->jsrc < m->used)) {
        @N@_entry_t e;

        st = @N@_ent_get(m, hd, m->jsrc, &e);
        if ((st == @U@_OK) && (e.live == T_TRUE)) {
@B             if (e.key_off != m->jkoff) {
@B                 st = @N@_key_move(m, hd, e.key_off, m->jkoff, e.key_len, &m->jkdone);
@B                 e.key_off = m->jkoff;
@B             }
@B             if ((st == @U@_OK) && (m->jsrc != m->jdst)) {
@W             if (m->jsrc != m->jdst) {
                st = @N@_ent_set(m, hd, m->jdst, &e);
            }
            if (st == @U@_OK) {
@B                 m->jkoff = m->jkoff + e.key_len;
                m->jdst = m->jdst + 1U;
            }
        }
        if (st == @U@_OK) {
            m->jsrc = m->jsrc + 1U;
@B             m->jkdone = 0U;
        }
    }
    if (st == @U@_OK) {
        t_assert((m->jdst == m->len) ? T_TRUE : T_FALSE);
@B         t_assert((m->jkoff == m->key_live) ? T_TRUE : T_FALSE);
        m->used = m->jdst;
@B         m->key_used = m->jkoff;
        m->job = @N@_job_wipe;
        m->jsrc = 0U;
    }
    return st;
}

/* Job wipe: empty the index slots of every stripe from stripe jsrc on; the rebuild follows. */
static @N@_status_t @N@_wipe(@N@_t *m)
{
    @N@_status_t st = @U@_OK;

    t_assert((m->jsrc <= m->stripes) ? T_TRUE : T_FALSE);
    while ((st == @U@_OK) && (m->jsrc < m->stripes)) {
        st = @N@_wipe_page(m, m->jsrc);
        if (st == @U@_OK) {
            m->jsrc = m->jsrc + 1U;
        }
    }
    if (st == @U@_OK) {
        m->job = @N@_job_index;
        m->jsrc = 0U;
    }
    return st;
}

/*
 * Job index: put entries jsrc..used-1 (all live after a move or a clear)
 * back into the index from their stored hashes; entry jsrc is in the index
 * only once its slot write succeeded, so after a fault the job resumes at
 * jsrc.
 */
static @N@_status_t @N@_rebuild(@N@_t *m, const @N@_held_t *hd)
{
    @N@_status_t st = @U@_OK;

    while ((st == @U@_OK) && (m->jsrc < m->used)) {
        @N@_entry_t e;
        t_u32 s = 0U;

        st = @N@_ent_get(m, hd, m->jsrc, &e);
        if (st == @U@_OK) {
            t_assert(e.live);
            st = @N@_free_slot(m, hd, e.hash, &s);
        }
        if (st == @U@_OK) {
            st = @N@_slot_set(m, hd, s, m->jsrc + 1U);
        }
        if (st == @U@_OK) {
            m->jsrc = m->jsrc + 1U;
        }
    }
    if (st == @U@_OK) {
        m->job = @N@_job_none;
        m->jsrc = 0U;
    }
    return st;
}

/*
 * Run the pending job, if any, to its end (OK) or to its first fault (it
 * resumes there next time).
 */
static @N@_status_t @N@_settle(@N@_t *m)
{
    @N@_status_t st = @U@_OK;
    @N@_held_t hd;

    @N@_held_init(&hd, T_TRUE);
    if (m->job == @N@_job_move) {
        st = @N@_move(m, &hd);
    }
    if ((st == @U@_OK) && (m->job == @N@_job_wipe)) {
        st = @N@_wipe(m);
    }
    if ((st == @U@_OK) && (m->job == @N@_job_index)) {
        st = @N@_rebuild(m, &hd);
    }
    t_assert(((st != @U@_OK) || (m->job == @N@_job_none)) ? T_TRUE : T_FALSE);
    @N@_release(m, &hd);
    return st;
}

/* Start job job with every cursor at 0. */
static void @N@_job_start(@N@_t *m, t_u32 job)
{
    m->job = job;
    m->jsrc = 0U;
    m->jdst = 0U;
@B     m->jkoff = 0U;
@B     m->jkdone = 0U;
}

/* T_TRUE when a new key (of key_len bytes) fits after the last entry (and key byte). */
static t_bool @N@_tail_room(const @N@_t *m@KLENP@)
{
    t_bool ok = (m->used < @N@_ncap(m)) ? T_TRUE : T_FALSE;

@B     if (key_len > (@N@_nkey(m) - m->key_used)) {
@B         ok = T_FALSE;
@B     }
    return ok;
}

/* T_TRUE when a new key (of key_len bytes) fits once the deleted entries are gone. */
static t_bool @N@_live_room(const @N@_t *m@KLENP@)
{
    t_bool ok = (m->len < @N@_ncap(m)) ? T_TRUE : T_FALSE;

@B     if (key_len > (@N@_nkey(m) - m->key_live)) {
@B         ok = T_FALSE;
@B     }
    return ok;
}

/*
 * Add absent key *k (insertion slot slot from @N@_find) with *value. The
 * key bytes and the entry go past key_used and used first; the slot write
 * makes the key visible, and only memory writes follow it.
 */
@B static @N@_status_t @N@_insert(@N@_t *m, @N@_held_t *hd, const @N@_kref_t *k, t_u32 slot,
@W static @N@_status_t @N@_insert(@N@_t *m, const @N@_held_t *hd, const @N@_kref_t *k, t_u32 slot,
                               const @E@ *value)
{
    @N@_status_t st = @U@_OK;
    t_u32 s = slot;

    if (@N@_epoch_room(m->space) == 0U) {
        st = @U@_EPOCH_LIMIT;
    } else if (@N@_live_room(m@KREFLEN@) == T_FALSE) {
        st = @U@_FULL;
    } else if (@N@_tail_room(m@KREFLEN@) == T_FALSE) {
        if (@N@_epoch_room(m->space) == 1U) {
            st = @U@_EPOCH_LIMIT;
        } else {
            @N@_job_start(m, @N@_job_move);
            @N@_bump(m);
            st = @N@_settle(m);
        }
        if (st == @U@_OK) {
            st = @N@_free_slot(m, hd, k->h, &s);
        }
    } else {
        st = @U@_OK;
    }
    if (st == @U@_OK) {
        @N@_entry_t e;
        t_u32 p = m->used;

        t_assert(((p < @N@_ncap(m)) && (s < @N@_nslots(m))) ? T_TRUE : T_FALSE);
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
            t_u32 n = t_page_pages(space);

            if ((space->n_used == 0U) && (n >= (t_u32)@MINPAGES@)) {
                m->space = space;
                m->stripes = @STRIPES@;
                m->used = 0U;
                m->len = 0U;
@B                 m->key_used = 0U;
@B                 m->key_live = 0U;
                @N@_job_start(m, @N@_job_wipe);
                st = @N@_settle(m);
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
@B         st = @N@_key_check(key.ptr, key.len);
@B         if (st == @U@_OK) {
@B             st = @N@_settle(m);
@B         }
@W         st = @N@_settle(m);
        if (st == @U@_OK) {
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
    }
    return st;
}

@N@_status_t @N@_get(@N@_t *m, @KP@, @E@ *out)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((@N@_valid(m) == T_TRUE) && (out != NULL)) {
@B         st = @N@_key_check(key.ptr, key.len);
@B         if (st == @U@_OK) {
@B             st = @N@_settle(m);
@B         }
@W         st = @N@_settle(m);
        if (st == @U@_OK) {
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

/* Delete writes one entry (live = T_FALSE): its slot then counts as deleted. */
@N@_status_t @N@_del(@N@_t *m, @KP@)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (@N@_valid(m) == T_TRUE) {
@B         st = @N@_key_check(key.ptr, key.len);
@B         if (st == @U@_OK) {
@B             st = @N@_settle(m);
@B         }
@W         st = @N@_settle(m);
        if (st == @U@_OK) {
            @N@_held_t hd;
            @N@_kref_t k;
            @N@_probe_t pr;

            @N@_held_init(&hd, T_TRUE);
            @N@_kref(&k, @KA@);
            st = @N@_find(m, &hd, &k, &pr);
            if ((st == @U@_OK) && (pr.found == T_FALSE)) {
                st = @U@_NOT_FOUND;
            } else if ((st == @U@_OK) && (@N@_epoch_room(m->space) == 0U)) {
                st = @U@_EPOCH_LIMIT;
            } else if (st == @U@_OK) {
                @N@_entry_t e;

                st = @N@_ent_get(m, &hd, pr.pos, &e);
                if (st == @U@_OK) {
                    e.live = T_FALSE;
                    st = @N@_ent_set(m, &hd, pr.pos, &e);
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
        n = @N@_ncap(m);
    }
    return n;
}

/*
 * Clear empties the map in memory, then wipes the index (now or, after a
 * fault, on the next call).
 */
@N@_status_t @N@_clear(@N@_t *m)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (@N@_valid(m) == T_TRUE) {
        if (@N@_epoch_room(m->space) == 0U) {
            st = @U@_EPOCH_LIMIT;
        } else {
            m->used = 0U;
            m->len = 0U;
@B             m->key_used = 0U;
@B             m->key_live = 0U;
            @N@_job_start(m, @N@_job_wipe);
            @N@_bump(m);
            (void)@N@_settle(m);
            st = @U@_OK;
            t_assert(@N@_valid(m));
        }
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

/*
 * Find the first live entry at or after *p: OK with it in *e and *p at it,
 * END when there is none, or the fault that stopped the scan.
 */
static @N@_status_t @N@_next_live(@N@_t *m, const @N@_held_t *hd, t_u32 *p, @N@_entry_t *e)
{
    @N@_status_t st = @U@_OK;
    t_bool live = T_FALSE;

    while ((st == @U@_OK) && (live == T_FALSE) && (*p < m->used)) {
        st = @N@_ent_get(m, hd, *p, e);
        if ((st == @U@_OK) && (e->live == T_TRUE)) {
            live = T_TRUE;
        } else {
            *p = *p + 1U;
        }
    }
    if ((st == @U@_OK) && (live == T_FALSE)) {
        st = @U@_END;
    }
    t_assert(((st != @U@_OK) || (*p < m->used)) ? T_TRUE : T_FALSE);
    return st;
}

@N@_status_t @N@_iter_next(@N@_t *m, @N@_iter_t *it, @ITKEY@, @E@ *value)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((@N@_valid(m) == T_TRUE) && (it != NULL) && (value != NULL)@ITOK@) {
        if (t_page_check_epoch(m->space, it->epoch) != T_PAGE_OK) {
            st = @U@_ITER_INVALIDATED;
        } else {
            st = @N@_settle(m);
        }
        if (st == @U@_OK) {
            @N@_held_t hd;
            t_u32 p = it->pos;
            @N@_entry_t e;

            @N@_held_init(&hd, T_FALSE);
            st = @N@_next_live(m, &hd, &p, &e);
            if (st == @U@_OK) {
@B                 st = @N@_key_out(m, &hd, &e, key_out, key_cap, key_len);
@B                 if (st == @U@_OK) {
@B                     *value = e.value;
@B                     it->pos = p + 1U;
@B                 }
@W                 *key = e.key;
@W                 *value = e.value;
@W                 it->pos = p + 1U;
                t_assert(((st != @U@_OK) || (it->pos <= m->used)) ? T_TRUE : T_FALSE);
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
