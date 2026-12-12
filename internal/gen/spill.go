package gen

import (
	"fmt"
	"strings"
)

// spillContainer separates logical page numbers from physical frame indices.
// Each generated name owns one binding, since page callbacks take two indices.
// Codecs are total functions for a four-byte wire value, including all-zero.
func spillContainer(req ContainerRequest, hdr, src string) ([]OutputFile, error) {
	enc, dec, _ := strings.Cut(req.Codec, ",")
	if req.TypeHeader == "" && (req.ElemType != "t_u32" || enc != "t_spill_encode_u32" || dec != "t_spill_decode_u32") {
		return nil, fmt.Errorf("%w: supply --type-header for a custom four-byte codec", ErrUsage)
	}
	u := strings.ToUpper(req.Name)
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
	}
	word, read := item, "t_spill_decode_u32(&stage["+at+"])"
	if req.Codec != "t_spill_encode_u32,t_spill_decode_u32" {
		word = enc + "(" + word + ")"
		read = dec + "(" + read + ")"
	}
	encode += "t_spill_encode_u32(&stage[" + at + "], " + word + ");"
	decode += item + " = " + read + ";"
	r := strings.NewReplacer("@N@", req.Name, "@U@", u, "@ENC@", enc, "@DEC@", dec, "@STEP@", stride)
	hdr = strings.Replace(hdr, "#include \"t_page.h\"", "#include \"t_spill.h\"", 1)
	hdr = strings.Replace(hdr, "#endif /* TGEN_", r.Replace(spillHeader)+"#endif /* TGEN_", 1)
	body := strings.NewReplacer("@ENCODE@", encode, "@DECODE@", decode).Replace(spillSource)
	src += r.Replace(body)
	return []OutputFile{{RelPath: req.Name + ".h", Body: wrapLongLines(hdr, 100)}, {RelPath: req.Name + ".c", Body: wrapLongLines(src, 100)}}, nil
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
enum { WIRE_BYTES = @STEP@ * @U@_PER_PAGE };
static t_u8 stage[WIRE_BYTES];
static t_spill_t file_store;
static @N@_t *owner;

static t_page_status_t write_frame(t_u32 page, t_u32 f)
{
    t_bytes_t src = { stage, (t_u32)WIRE_BYTES };
    t_u32 i;

    t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {
        t_u32 at = i * @STEP@U;

        @ENCODE@
    }
    return (t_spill_write_bytes(&file_store, page, src) == T_SPILL_OK)
        ? T_PAGE_OK : T_PAGE_BACKEND_FAULT;
}

static t_page_status_t read_frame(t_u32 page, t_u32 f)
{
    t_bytes_mut_t dst = { stage, (t_u32)WIRE_BYTES };
    t_page_status_t st = T_PAGE_BACKEND_FAULT;

    t_assert((f < (t_u32)@U@_PAGES) ? T_TRUE : T_FALSE);
    if (t_spill_read_bytes(&file_store, page, dst) == T_SPILL_OK) {
        t_u32 i;

        for (i = 0U; i < (t_u32)@U@_PER_PAGE; ++i) {
            t_u32 at = i * @STEP@U;

            @DECODE@
        }
        st = T_PAGE_OK;
    }
    return st;
}

t_page_status_t @N@_start(@N@_t *v, t_page_space_t *space, t_page_entry_t *table, t_u32 pages)
{
    static const t_page_ops_t ops = { read_frame, write_frame };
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
            if (@N@_init(v, space) == @U@_OK) {
                owner = v;
            } else {
                st = T_PAGE_ERR_ARG;
            }
        }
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
