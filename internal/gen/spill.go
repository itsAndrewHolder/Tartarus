package gen

import (
	"fmt"
	"strconv"
	"strings"
)

// spillContainer separates logical page numbers from physical frame indices.
// Each generated name owns one binding, since page callbacks take two indices.
// Codecs are total functions for a four-byte wire value, including all-zero.
// Pool, vec and list pages are arrays of slots/elements; a map page is a stripe of
// entries, index slots and key bytes (CP 7.19a); an sb page is chars, each
// spilled as the word of its byte (the built-in codec only).
func spillContainer(req ContainerRequest, hdr, src string) ([]OutputFile, error) {
	enc, dec, _ := strings.Cut(req.Codec, ",")
	builtin := req.Codec == "t_spill_encode_u32,t_spill_decode_u32"
	switch {
	case req.Kind == SbKind && !builtin:
		return nil, fmt.Errorf("%w: sb spills each char as one word: use --codec t_spill_encode_u32,t_spill_decode_u32", ErrUsage)
	case req.Kind != SbKind && req.TypeHeader == "" && (req.ElemType != "t_u32" || !builtin):
		return nil, fmt.Errorf("%w: supply --type-header for a custom four-byte codec", ErrUsage)
	}
	word := func(x string) string {
		if builtin {
			return x
		}
		return enc + "(" + x + ")"
	}
	read := func(x string) string {
		if builtin {
			return x
		}
		return dec + "(" + x + ")"
	}
	u := strings.ToUpper(req.Name)
	var wire, encLoop, decLoop string
	initCall := req.Name + "_init(v, space)"
	switch req.Kind {
	case MapKind:
		wire, encLoop, decLoop = mapSpillLoops(req, word, read)
	case SbKind:
		initCall = req.Name + "_init_paged(v, space)"
		wire = "4 * @U@_PER_PAGE"
		encLoop = `    for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {
        /* SAFETY: char and t_u8 (unsigned char) have the same size and
         * representation; only this one char is read through rep. */
        const t_u8 *rep = (const t_u8 *)&owner->frames[f][i];

        t_spill_encode_u32(&stage[i * 4U], (t_u32)*rep);
    }
`
		decLoop = `        t_u32 i;

        for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {
            /* SAFETY: char and t_u8 (unsigned char) have the same size and
             * representation; only this one char is written through rep. */
            t_u8 *rep = (t_u8 *)&owner->frames[f][i];

            *rep = (t_u8)t_spill_decode_u32(&stage[i * 4U]);
        }
`
	default:
		stride, at, item := "4", "at", "owner->frames[f][i]"
		encode, decode := "", ""
		if req.Kind == PoolKind {
			stride, at, item = "12", "at + 8U", item+".rec"
			encode = `t_spill_encode_u32(&stage[at], owner->frames[f][i].meta);
        t_spill_encode_u32(&stage[at + 4U], owner->frames[f][i].next);
        `
			decode = `owner->frames[f][i].meta = t_spill_decode_u32(&stage[at]);
            owner->frames[f][i].next = t_spill_decode_u32(&stage[at + 4U]);
            `
		} else if req.Kind == ListKind {
			stride, at, item = "20", "at + 16U", item+".rec.payload"
			encode = `t_spill_encode_u32(&stage[at], owner->frames[f][i].meta);
        t_spill_encode_u32(&stage[at + 4U], owner->frames[f][i].free_next);
        t_spill_encode_u32(&stage[at + 8U], owner->frames[f][i].rec.prev);
        t_spill_encode_u32(&stage[at + 12U], owner->frames[f][i].rec.next);
        `
			decode = `owner->frames[f][i].meta = t_spill_decode_u32(&stage[at]);
            owner->frames[f][i].free_next = t_spill_decode_u32(&stage[at + 4U]);
            owner->frames[f][i].rec.prev = t_spill_decode_u32(&stage[at + 8U]);
            owner->frames[f][i].rec.next = t_spill_decode_u32(&stage[at + 12U]);
            `
		}
		encode += "t_spill_encode_u32(&stage[" + at + "], " + word(item) + ");"
		decode += item + " = " + read("t_spill_decode_u32(&stage["+at+"])") + ";"
		wire = stride + " * @U@_PER_PAGE"
		encLoop = `    for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {
        t_u32 at = i * ` + stride + `U;

        ` + encode + `
    }
`
		decLoop = `        t_u32 i;

        for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {
            t_u32 at = i * ` + stride + `U;

            ` + decode + `
        }
`
	}
	// A map's init already pins pages (it wipes the index), so the
	// callbacks need owner before init runs; the others bind after it.
	bind := `            if (@INIT@ == @U@_OK) {
                owner = v;
            } else {
                st = T_PAGE_ERR_ARG;
            }
`
	if req.Kind == MapKind {
		bind = `            owner = v;
            if (@INIT@ != @U@_OK) {
                owner = NULL;
                st = T_PAGE_ERR_ARG;
            }
`
	}
	body := strings.NewReplacer("@BIND@", bind).Replace(spillSource)
	body = strings.NewReplacer("@ENCLOOP@", encLoop, "@DECLOOP@", decLoop, "@WIRE@", wire, "@INIT@", initCall).Replace(body)
	r := strings.NewReplacer("@N@", req.Name, "@U@", u)
	hdr = strings.Replace(hdr, "#include \"t_page.h\"", "#include \"t_spill.h\"", 1)
	hdr = strings.Replace(hdr, "#endif /* TGEN_", r.Replace(spillHeader)+"#endif /* TGEN_", 1)
	src += r.Replace(body)
	return []OutputFile{{RelPath: req.Name + ".h", Body: wrapLongLines(hdr, 100)}, {RelPath: req.Name + ".c", Body: wrapLongLines(src, 100)}}, nil
}

// mapSpillLoops gives a map stripe's wire size and its encode and decode
// loops: each entry as words (byte keys: key_off, key_len; u32 keys: key;
// then hash, live as 0 or 1, the value through the codec), then the index
// slots as words, then (byte keys) the key bytes.
func mapSpillLoops(req ContainerRequest, word, read func(string) string) (string, string, string) {
	type field struct{ enc, dec string }
	var fields []field
	if req.Key == MapKeyBytes {
		fields = append(fields, field{"e->key_off", "e->key_off = @W@;"}, field{"e->key_len", "e->key_len = @W@;"})
	} else {
		fields = append(fields, field{"e->key", "e->key = @W@;"})
	}
	fields = append(fields,
		field{"e->hash", "e->hash = @W@;"},
		field{"(e->live == T_TRUE) ? 1U : 0U", "e->live = (@W@ != 0U) ? T_TRUE : T_FALSE;"},
		field{word("e->value"), "e->value = " + read("@W@") + ";"})
	step := 4 * len(fields)
	geo := mapSpill
	slotAt := step << geo.shift
	keyAt := slotAt + 4<<geo.slotShift
	wire := strconv.Itoa(keyAt)
	if req.Key == MapKeyBytes {
		wire = strconv.Itoa(keyAt + 1<<geo.keyShift)
	}
	var e, d strings.Builder
	fmt.Fprintf(&e, "    for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {\n")
	fmt.Fprintf(&e, "        const @N@_entry_t *e = &owner->frames[f].e[i];\n        t_u32 at = i * %dU;\n\n", step)
	fmt.Fprintf(&d, "        t_u32 i;\n\n        for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {\n")
	fmt.Fprintf(&d, "            @N@_entry_t *e = &owner->frames[f].e[i];\n            t_u32 at = i * %dU;\n\n", step)
	for k, fl := range fields {
		off := "at"
		if k > 0 {
			off = fmt.Sprintf("at + %dU", 4*k)
		}
		fmt.Fprintf(&e, "        t_spill_encode_u32(&stage[%s], %s);\n", off, fl.enc)
		fmt.Fprintf(&d, "            %s\n", strings.Replace(fl.dec, "@W@", "t_spill_decode_u32(&stage["+off+"])", 1))
	}
	fmt.Fprintf(&e, "    }\n    for (i = 0U; i < (t_u32)@U@_SLOTS_PER_PAGE; ++i) {\n")
	fmt.Fprintf(&e, "        t_spill_encode_u32(&stage[%dU + (i * 4U)], owner->frames[f].slots.s[i]);\n    }\n", slotAt)
	fmt.Fprintf(&d, "        }\n        for (i = 0U; i < (t_u32)@U@_SLOTS_PER_PAGE; ++i) {\n")
	fmt.Fprintf(&d, "            owner->frames[f].slots.s[i] = t_spill_decode_u32(&stage[%dU + (i * 4U)]);\n        }\n", slotAt)
	if req.Key == MapKeyBytes {
		fmt.Fprintf(&e, "    for (i = 0U; i < (t_u32)@U@_KEY_PAGE_BYTES; ++i) {\n        stage[%dU + i] = owner->frames[f].k[i];\n    }\n", keyAt)
		fmt.Fprintf(&d, "        for (i = 0U; i < (t_u32)@U@_KEY_PAGE_BYTES; ++i) {\n            owner->frames[f].k[i] = stage[%dU + i];\n        }\n", keyAt)
	}
	return wire, e.String(), d.String()
}

const spillHeader = `
/* One active binding per generated name. Caller owns the typed frames,
 * table and space through stop. Logical capacity can exceed @U@_PAGES.
 * A custom codec maps one element to a t_u32 and back. The store uses
 * little-endian words. Decode must accept every bit pattern. A fresh page
 * decodes from all zeros. */
t_page_status_t @N@_start(@N@_t *v, t_page_space_t *space, t_page_entry_t *table, t_u32 pages);
t_page_status_t @N@_stop(void);

`

const spillSource = `
enum { WIRE_BYTES = @WIRE@ };
static t_u8 stage[WIRE_BYTES];
static t_spill_t file_store;
static @N@_t *owner;

static t_page_status_t write_frame(t_u32 page, t_u32 f)
{
    t_bytes_t src = { stage, (t_u32)WIRE_BYTES };
    t_u32 i;

    t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
@ENCLOOP@    return (t_spill_write_bytes(&file_store, page, src) == T_SPILL_OK)
        ? T_PAGE_OK : T_PAGE_BACKEND_FAULT;
}

static t_page_status_t read_frame(t_u32 page, t_u32 f)
{
    t_bytes_mut_t dst = { stage, (t_u32)WIRE_BYTES };
    t_page_status_t st = T_PAGE_BACKEND_FAULT;

    t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
    if (t_spill_read_bytes(&file_store, page, dst) == T_SPILL_OK) {
@DECLOOP@        st = T_PAGE_OK;
    }
    return st;
}

t_page_status_t @N@_start(@N@_t *v, t_page_space_t *space, t_page_entry_t *table, t_u32 pages)
{
    static const t_page_ops_t ops = { &read_frame, &write_frame };
    const t_page_ops_t *backend = &T_PAGE_OPS_NONE;
    t_u32 frames = t_page_lane()->frames;
    t_page_status_t st = T_PAGE_ERR_ARG;
    t_paging_state_t state;

    if (frames > (t_u32)@U@_PAGES) {
        frames = (t_u32)@U@_PAGES;
    }
    if ((owner == NULL) && (v != NULL) && (table != NULL) && (space != NULL)
        && (pages > 0U) && (pages <= (t_u32)65536UL)
        && (t_page_lane()->page_bytes >= (t_u32)WIRE_BYTES)) {
        t_assert((frames > 0U) ? T_TRUE : T_FALSE);
        st = t_page_policy_probe(&state);
        if ((pages > frames) && (state == T_PAGE_POLICY_SPILL_ALLOWED)) {
            if (t_spill_open(&file_store, (t_u32)WIRE_BYTES, pages) == T_SPILL_OK) {
                backend = &ops;
            } else {
                t_page_policy_degrade();
                pages = frames;
            }
        } else if (pages > frames) {
            pages = frames;
        } else {
            frames = pages;
        }
        if (st == T_PAGE_OK) {
            st = t_page_space_init(space, frames, table, pages, backend);
        }
        if (st == T_PAGE_OK) {
@BIND@        }
        if ((st != T_PAGE_OK) && (backend == &ops)) {
            (void)t_spill_close(&file_store);
        }
    }
    return st;
}

t_page_status_t @N@_stop(void)
{
    t_page_status_t st = T_PAGE_ERR_ARG;

    if (owner != NULL) {
        t_assert((owner->space != NULL) ? T_TRUE : T_FALSE);
        st = t_page_release(owner->space);
        if (st == T_PAGE_OK) {
            if (owner->space->ops != &T_PAGE_OPS_NONE) {
                if (t_spill_close(&file_store) != T_SPILL_OK) {
                    st = T_PAGE_BACKEND_FAULT;
                }
            }
            owner->space = NULL;
            owner = NULL;
        }
    }
    return st;
}
`
