package gen

import (
	"fmt"
	"strconv"
	"strings"
)

// SbKind is the `tartarus gen container --kind sb` template (CP 7.11): the
// t_sb string builder, a varargs-free replacement for sprintf, snprintf and
// open_memstream with a sticky failure status, over either a caller's
// static char buffer (fixed mode) or typed char pages in a resident t_page
// space (paged mode, for output larger than one buffer; Q21, Q39). Its
// number appends call core/t_fmt. core/t_sb/t_sb.{h,c} is the reference
// instance, in its own slice so that every exported name carries the slice
// prefix; `gen check` regenerates it and diffs the bytes.
const SbKind = "sb"

// sbPageShift and sbPerPage: chars per page (1 << sbPageShift). Small pages
// keep every CBMC loop over a page within the slice's unwind bound.
const (
	sbPageShift = 4
	sbPerPage   = 1 << sbPageShift
)

// sbMaxPages keeps the emitted page-count constant within the 16-bit C89
// int range (DOS lanes); pages * sbPerPage stays far below 2^32.
const sbMaxPages = 32767

// sbLongestSuffix is the longest identifier suffix the template appends to
// --name ("_append_u32_dec"); every emitted identifier must fit the 31
// significant characters of Dir 1.1 (Q40).
const sbLongestSuffix = len("_append_u32_dec")

func init() {
	if err := DefaultRegistry.Register(SbKind, TemplateFunc(generateSbTemplate)); err != nil {
		panic(err)
	}
}

// generateSbTemplate emits <name>.h and <name>.c for a string builder with
// --resident-cap pages of 16 chars for paged mode. --type must be char (the
// builder holds characters, Q39). A codec (the built-in word codec only) adds
// a spill binding (CP 7.19a).
func generateSbTemplate(req ContainerRequest) ([]OutputFile, error) {
	if req.ElemType != "char" {
		return nil, fmt.Errorf("%w: sb template needs --type char (got %q)", ErrUsage, req.ElemType)
	}
	if req.TypeHeader != "" {
		return nil, fmt.Errorf("%w: sb template takes no --type-header (char needs none)", ErrUsage)
	}
	if req.ResidentCap > sbMaxPages {
		return nil, fmt.Errorf("%w: sb template --resident-cap must be <= %d (16-bit C89 enum limit)", ErrUsage, sbMaxPages)
	}
	if len(req.Name)+sbLongestSuffix > 31 {
		return nil, fmt.Errorf("%w: sb template --name %q is too long: %s%s exceeds 31 characters (use at most %d)",
			ErrUsage, req.Name, req.Name, "_append_u32_dec", 31-sbLongestSuffix)
	}
	// A spill builder (--codec) keeps @U@_PAGES frames but may have up to
	// 65536 pages, like a spill vec.
	logDoc := strings.ToUpper(req.Name) + "_PAGES"
	logical := "(t_u32)" + logDoc
	if req.Codec != "none" {
		logical, logDoc = "(t_u32)65536UL", "65536"
	}
	r := strings.NewReplacer(
		"@LOGICAL@", logical,
		"@LOGDOC@", logDoc,
		"@N@", req.Name,
		"@U@", strings.ToUpper(req.Name),
		"@PAGES@", strconv.Itoa(req.ResidentCap),
		"@PER@", strconv.Itoa(sbPerPage),
		"@SHIFT@", strconv.Itoa(sbPageShift),
	)
	guard := "TGEN_" + strings.ToUpper(req.Name) + "_H"
	hdr := "#ifndef " + guard + "\n#define " + guard + "\n" +
		wrapLongLines(r.Replace(sbHeaderBody), mapLineLimit) + "\n#endif /* " + guard + " */\n"
	src := wrapLongLines(r.Replace(sbSourceBody), mapLineLimit)
	if req.Codec != "none" {
		return spillContainer(req, hdr, src)
	}
	return []OutputFile{
		{RelPath: req.Name + ".h", Body: hdr},
		{RelPath: req.Name + ".c", Body: src},
	}, nil
}

const sbHeaderBody = `
#include "tartarus.h"
#include "t_page.h"
#include "t_fmt.h"

/*
 * String builder (CP 7.11; Q21, Q39): appends characters, strings and
 * numbers with no varargs and no format string, in place of sprintf,
 * snprintf, strcpy, strcat and open_memstream. Two modes, chosen by init:
 *   - fixed: over the caller's char buffer of cap chars (often static).
 *     The content is buf[0 .. len-1], followed by a NUL whenever
 *     len < cap, so a buffer one char longer than the longest content
 *     always holds a C string; @N@_view gives it.
 *   - paged: over a resident page space, in pages of @U@_PER_PAGE chars,
 *     capacity min(pages in the space, @LOGDOC@) * @U@_PER_PAGE; the
 *     builder owns the typed frames and is the only user of the space
 *     (set up by the caller with t_page_space_init and T_PAGE_OPS_NONE).
 *     The content is read back with @N@_copy_out. An instance used only
 *     in fixed mode can be generated with --resident-cap 1.
 *
 * Sticky status: an append is all or nothing. The first one that fails
 * (OVERFLOW when it does not fit, ERR_ARG for a bad argument, PAGE_FAULT
 * when a page cannot be pinned) leaves len and the content unchanged and
 * records its status (a PAGE_FAULT may already have filled chars past len
 * in pages it reached; they are not content and the next clear reuses
 * them); every later append is a no-op that returns it, so a caller makes all its
 * appends and checks @N@_status once at the end:
 *     (void)@N@_append_str(&sb, "id=");
 *     (void)@N@_append_u32_dec(&sb, id);
 *     (void)@N@_append_char(&sb, '\n');
 *     if (@N@_status(&sb) != @U@_OK) { report the overflow }
 * @N@_clear empties the builder and resets the status. Nothing is read or
 * written past the capacity; nothing is ever allocated.
 */

/* Status codes. */
typedef enum @N@_status_e {
    @U@_OK = 0,
    @U@_OVERFLOW = 1,
    @U@_PAGE_FAULT = 2,
    @U@_RANGE = 3,
    @U@_ERR_ARG = 4
} @N@_status_t;

/*
 * Paged-mode geometry: pages (each with its own resident frame) and chars
 * per page (@U@_PER_PAGE = 1 << @U@_PAGE_SHIFT).
 */
enum {
    @U@_PAGES = @PAGES@,
    @U@_PER_PAGE = @PER@,
    @U@_PAGE_SHIFT = @SHIFT@
};

/*
 * The builder. Treat the fields as private. Fixed mode: buf is the
 * caller's buffer and space is NULL; paged mode: space is the caller's page
 * space, buf is NULL and frames[f] is the page held by frame f. len chars
 * are live, cap is fixed by init and status is the first failure (OK when
 * none).
 */
typedef struct @N@_s {
    char *buf;
    t_page_space_t *space;
    char frames[@U@_PAGES][@U@_PER_PAGE];
    t_u32 len;
    t_u32 cap;
    @N@_status_t status;
} @N@_t;

/*
 * Start sb empty in fixed mode over buf[0 .. cap-1] and write a NUL at
 * buf[0]. ERR_ARG when sb or buf is NULL or cap is 0.
 */
@N@_status_t @N@_init_fixed(@N@_t *sb, char *buf, t_u32 cap);

/*
 * Start sb empty in paged mode over space, an initialised page space with
 * at most @U@_PAGES frames that no other container uses. ERR_ARG when sb
 * is NULL or space is not an initialised space.
 */
@N@_status_t @N@_init_paged(@N@_t *sb, t_page_space_t *space);

/*
 * Append src[0 .. n-1] (NUL bytes included). OVERFLOW when n > cap - len;
 * ERR_ARG when src is NULL and n > 0; PAGE_FAULT when a page cannot be
 * pinned or the space gives it a frame past @U@_PAGES. Every append
 * returns the builder's status after the call (the recorded one when an
 * earlier append failed), or ERR_ARG when sb is not an initialised
 * builder. src must be apart from the builder, its buffer and its page
 * space: when they overlap, the chars appended are not promised.
 */
@N@_status_t @N@_append_bytes(@N@_t *sb, const char *src, t_u32 n);

/*
 * Append the C string s without its NUL. Reads s only up to its NUL or
 * cap - len + 1 chars, whichever comes first: a longer string is OVERFLOW.
 * ERR_ARG when s is NULL. s must be apart as src above.
 */
@N@_status_t @N@_append_str(@N@_t *sb, const char *s);

/* Append c. */
@N@_status_t @N@_append_char(@N@_t *sb, char c);

/* Append v in decimal (t_fmt_u32_dec). */
@N@_status_t @N@_append_u32_dec(@N@_t *sb, t_u32 v);

/*
 * Append v in lower-case hex, zero-padded to at least width digits
 * (t_fmt_u32_hex); ERR_ARG when width > T_FMT_WIDTH_MAX.
 */
@N@_status_t @N@_append_u32_hex(@N@_t *sb, t_u32 v, t_u32 width);

/* Append v in decimal with a leading '-' when v < 0 (t_fmt_i32_dec). */
@N@_status_t @N@_append_i32_dec(@N@_t *sb, t_i32 v);

/* Append v in decimal (t_fmt_u64_dec). */
@N@_status_t @N@_append_u64_dec(@N@_t *sb, t_u64 v);

/* Append v in hex, padded as for @N@_append_u32_hex (t_fmt_u64_hex). */
@N@_status_t @N@_append_u64_hex(@N@_t *sb, t_u64 v, t_u32 width);

/* The number of chars appended; 0 when sb is not an initialised builder. */
t_u32 @N@_len(const @N@_t *sb);

/* The capacity fixed by init; 0 when sb is not an initialised builder. */
t_u32 @N@_cap(const @N@_t *sb);

/*
 * The recorded status: OK, or the first failure since init or clear.
 * ERR_ARG when sb is not an initialised builder.
 */
@N@_status_t @N@_status(const @N@_t *sb);

/*
 * Fixed mode only: write the content's start to *ptr and its length to
 * *len. *ptr then holds a NUL at index *len when *len < cap. Returns the
 * recorded failure and writes nothing when an append failed; ERR_ARG when
 * sb is not an initialised fixed-mode builder or ptr or len is NULL.
 */
@N@_status_t @N@_view(const @N@_t *sb, const char **ptr, t_u32 *len);

/*
 * Copy chars offset .. offset + n - 1 of the content to dst[0 .. n-1], in
 * either mode and whatever the recorded status. RANGE when offset + n is
 * above len; PAGE_FAULT as for append (dst may then hold a part); ERR_ARG when sb is not an
 * initialised builder or dst is NULL and n > 0. dst must be apart from the
 * builder, its buffer and its page space: when they overlap, neither dst
 * nor the content is promised afterwards.
 */
@N@_status_t @N@_copy_out(@N@_t *sb, t_u32 offset, char *dst, t_u32 n);

/*
 * Empty the builder and reset the recorded status to OK (fixed mode writes
 * a NUL at buf[0]). ERR_ARG when sb is not an initialised builder.
 */
@N@_status_t @N@_clear(@N@_t *sb);
`

const sbSourceBody = `#include "@N@.h"

/*
 * String builder (CP 7.11); the contract is in @N@.h. Invariants of an
 * initialised builder: exactly one of buf and space is set; len <= cap;
 * in fixed mode cap >= 1; in paged mode cap is a whole number of pages,
 * 1 to @LOGDOC@ of @U@_PER_PAGE chars, and every page below
 * cap / @U@_PER_PAGE exists in the space. Every append checks
 * n <= cap - len before it writes, so no index reaches cap; paged chars
 * are reached only as sb->frames[frame][index] with the frame a pin
 * returned, and every pin is released before the function returns.
 */

/* The page that holds char i. */
static t_u32 sb_page(t_u32 i)
{
    return i >> (t_u32)@U@_PAGE_SHIFT;
}

/* The index of char i within its page. */
static t_u32 sb_index(t_u32 i)
{
    return i & ((t_u32)@U@_PER_PAGE - 1U);
}

/* T_TRUE when the counts of a paged builder are consistent. */
static t_bool sb_paged_ok(const @N@_t *sb)
{
    t_bool ok = T_FALSE;
    const t_u32 most = @LOGICAL@ * (t_u32)@U@_PER_PAGE;

    if ((sb->buf == NULL) && (sb->cap >= (t_u32)@U@_PER_PAGE) && (sb->cap <= most)) {
        if (sb_index(sb->cap) == 0U) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/* T_TRUE when sb is an initialised builder whose counts are consistent. */
static t_bool sb_valid(const @N@_t *sb)
{
    t_bool ok = T_FALSE;

    if ((sb != NULL) && (sb->len <= sb->cap) && ((t_u32)sb->status <= (t_u32)@U@_ERR_ARG)) {
        if (sb->space != NULL) {
            ok = sb_paged_ok(sb);
        } else if ((sb->buf != NULL) && (sb->cap >= 1U)) {
            ok = T_TRUE;
        } else {
            ok = T_FALSE;
        }
    }
    t_assert(((ok == T_FALSE) || (sb->len <= sb->cap)) ? T_TRUE : T_FALSE);
    return ok;
}

/* Record st unless a failure is already recorded; return the recorded one. */
static @N@_status_t sb_fail(@N@_t *sb, @N@_status_t st)
{
    t_assert((st != @U@_OK) ? T_TRUE : T_FALSE);
    if (sb->status == @U@_OK) {
        sb->status = st;
    }
    return sb->status;
}

/*
 * Pin page (below the capacity) and write the frame that holds it to
 * *frame. PAGE_FAULT when the pin fails or the frame is past the builder's
 * frames (the pin is released).
 */
static @N@_status_t sb_pin(@N@_t *sb, t_u32 page, t_bool for_write, t_u32 *frame)
{
    @N@_status_t st = @U@_PAGE_FAULT;
    t_u32 f = 0U;
    t_page_status_t ps;

    t_assert((page < sb_page(sb->cap)) ? T_TRUE : T_FALSE);
    ps = t_page_pin(sb->space, page, for_write, &f);
    if (ps != T_PAGE_OK) {
        st = @U@_PAGE_FAULT;
    } else if (f >= (t_u32)@U@_PAGES) {
        (void)t_page_unpin(sb->space, page);
        st = @U@_PAGE_FAULT;
    } else {
        *frame = f;
        st = @U@_OK;
    }
    return st;
}

/* Release the pin sb_pin took on page. */
static void sb_unpin(@N@_t *sb, t_u32 page)
{
    t_page_status_t ps = t_page_unpin(sb->space, page);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
}

/*
 * The chars of positions at .. at + n - 1 (at most to the end of at's
 * page): how many lie in at's page.
 */
static t_u32 sb_chunk(t_u32 at, t_u32 n)
{
    t_u32 room = (t_u32)@U@_PER_PAGE - sb_index(at);

    return (n < room) ? n : room;
}

/*
 * Paged mode: write src[0 .. n-1] at positions len .. len + n - 1 (checked
 * to fit) page by page. len does not move; PAGE_FAULT leaves the chars
 * already written past len, where nothing reads them.
 */
static @N@_status_t sb_write_paged(@N@_t *sb, const char *src, t_u32 n)
{
    @N@_status_t st = @U@_OK;
    t_u32 done = 0U;
    t_u32 pass;

    t_assert((n <= (sb->cap - sb->len)) ? T_TRUE : T_FALSE);
    /*
     * n fits, so it spans at most @LOGDOC@ pages: a constant bound. After a
     * failed pin the remaining passes do nothing.
     */
    for (pass = 0U; (pass < @LOGICAL@) && (done < n); ++pass) {
        if (st == @U@_OK) {
            t_u32 at = sb->len + done;
            t_u32 chunk = sb_chunk(at, n - done);
            t_u32 f = 0U;

            st = sb_pin(sb, sb_page(at), T_TRUE, &f);
            if (st == @U@_OK) {
                t_u32 k;
                t_u32 base = sb_index(at);

                for (k = 0U; k < chunk; ++k) {
                    sb->frames[f][base + k] = src[done + k];
                }
                sb_unpin(sb, sb_page(at));
                done = done + chunk;
            }
        }
    }
    t_assert(((st != @U@_OK) || (done == n)) ? T_TRUE : T_FALSE);
    return st;
}

/*
 * Paged mode: copy positions at .. at + n - 1 (checked to be below len)
 * to dst[0 .. n-1] page by page.
 */
static @N@_status_t sb_read_paged(@N@_t *sb, t_u32 at, char *dst, t_u32 n)
{
    @N@_status_t st = @U@_OK;
    t_u32 done = 0U;
    t_u32 pass;

    t_assert(((at <= sb->len) && (n <= (sb->len - at))) ? T_TRUE : T_FALSE);
    /* The range is inside the content: at most @LOGDOC@ pages, as above. */
    for (pass = 0U; (pass < @LOGICAL@) && (done < n); ++pass) {
        if (st == @U@_OK) {
            t_u32 pos = at + done;
            t_u32 chunk = sb_chunk(pos, n - done);
            t_u32 f = 0U;

            st = sb_pin(sb, sb_page(pos), T_FALSE, &f);
            if (st == @U@_OK) {
                t_u32 k;
                t_u32 base = sb_index(pos);

                for (k = 0U; k < chunk; ++k) {
                    dst[done + k] = sb->frames[f][base + k];
                }
                sb_unpin(sb, sb_page(pos));
                done = done + chunk;
            }
        }
    }
    t_assert(((st != @U@_OK) || (done == n)) ? T_TRUE : T_FALSE);
    return st;
}

/*
 * Append src[0 .. n-1] to a valid builder with no recorded failure, all or
 * nothing; record any failure.
 */
static @N@_status_t sb_put(@N@_t *sb, const char *src, t_u32 n)
{
    @N@_status_t st = @U@_OK;

    t_assert((sb->status == @U@_OK) ? T_TRUE : T_FALSE);
    if (n > (sb->cap - sb->len)) {
        st = sb_fail(sb, @U@_OVERFLOW);
    } else if (sb->buf != NULL) {
        t_u32 k;

        for (k = 0U; k < n; ++k) {
            sb->buf[sb->len + k] = src[k];
        }
        sb->len = sb->len + n;
        if (sb->len < sb->cap) {
            sb->buf[sb->len] = '\0';
        }
    } else {
        st = sb_write_paged(sb, src, n);
        if (st == @U@_OK) {
            sb->len = sb->len + n;
        } else {
            st = sb_fail(sb, st);
        }
    }
    t_assert((sb->len <= sb->cap) ? T_TRUE : T_FALSE);
    return st;
}

/* The common append: argument checks, the sticky status, then sb_put. */
static @N@_status_t sb_append(@N@_t *sb, const char *src, t_u32 n)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (sb_valid(sb) == T_TRUE) {
        if (sb->status != @U@_OK) {
            st = sb->status;
        } else if ((src == NULL) && (n > 0U)) {
            st = sb_fail(sb, @U@_ERR_ARG);
        } else {
            t_assert(((src != NULL) || (n == 0U)) ? T_TRUE : T_FALSE);
            st = sb_put(sb, src, n);
        }
    }
    return st;
}

/* Append formatted digits, or record ERR_ARG when formatting refused. */
static @N@_status_t sb_digits(@N@_t *sb, t_fmt_status_t fs, const t_fmt_digits_t *dg)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (fs == T_FMT_OK) {
        t_assert((dg->len <= (t_u32)T_FMT_WIDTH_MAX) ? T_TRUE : T_FALSE);
        st = sb_append(sb, dg->d, dg->len);
    } else if ((sb_valid(sb) == T_TRUE) && (sb->status == @U@_OK)) {
        st = sb_fail(sb, @U@_ERR_ARG);
    } else if (sb_valid(sb) == T_TRUE) {
        st = sb->status;
    } else {
        st = @U@_ERR_ARG;
    }
    return st;
}

@N@_status_t @N@_init_fixed(@N@_t *sb, char *buf, t_u32 cap)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((sb != NULL) && (buf != NULL) && (cap > 0U)) {
        sb->buf = buf;
        sb->space = NULL;
        sb->len = 0U;
        sb->cap = cap;
        sb->status = @U@_OK;
        buf[0] = '\0';
        t_assert(sb_valid(sb));
        st = @U@_OK;
    }
    return st;
}

@N@_status_t @N@_init_paged(@N@_t *sb, t_page_space_t *space)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((sb != NULL) && (space != NULL)) {
        if (t_page_check_epoch(space, t_page_epoch(space)) == T_PAGE_OK) {
            /* The one read of a space field: t_page has no page-count accessor. */
            t_u32 pages = space->n_pages;

            if (pages > @LOGICAL@) {
                pages = @LOGICAL@;
            }
            sb->buf = NULL;
            sb->space = space;
            sb->len = 0U;
            sb->cap = pages << (t_u32)@U@_PAGE_SHIFT;
            sb->status = @U@_OK;
            t_assert(sb_valid(sb));
            st = @U@_OK;
        }
    }
    return st;
}

@N@_status_t @N@_append_bytes(@N@_t *sb, const char *src, t_u32 n)
{
    return sb_append(sb, src, n);
}

@N@_status_t @N@_append_str(@N@_t *sb, const char *s)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (sb_valid(sb) == T_TRUE) {
        if (sb->status != @U@_OK) {
            st = sb->status;
        } else if (s == NULL) {
            st = sb_fail(sb, @U@_ERR_ARG);
        } else {
            t_u32 room = sb->cap - sb->len;
            t_u32 n = 0U;

            while ((n < room) && (s[n] != '\0')) {
                n = n + 1U;
            }
            t_assert((n <= room) ? T_TRUE : T_FALSE);
            /* s[n] exists: either s's NUL or a char before it. */
            st = (s[n] == '\0') ? sb_put(sb, s, n) : sb_fail(sb, @U@_OVERFLOW);
        }
    }
    return st;
}

@N@_status_t @N@_append_char(@N@_t *sb, char c)
{
    char one[1];

    one[0] = c;
    return sb_append(sb, one, 1U);
}

@N@_status_t @N@_append_u32_dec(@N@_t *sb, t_u32 v)
{
    t_fmt_digits_t dg;
    t_fmt_status_t fs = t_fmt_u32_dec(v, &dg);

    return sb_digits(sb, fs, &dg);
}

@N@_status_t @N@_append_u32_hex(@N@_t *sb, t_u32 v, t_u32 width)
{
    t_fmt_digits_t dg;
    t_fmt_status_t fs = t_fmt_u32_hex(v, width, &dg);

    return sb_digits(sb, fs, &dg);
}

@N@_status_t @N@_append_i32_dec(@N@_t *sb, t_i32 v)
{
    t_fmt_digits_t dg;
    t_fmt_status_t fs = t_fmt_i32_dec(v, &dg);

    return sb_digits(sb, fs, &dg);
}

@N@_status_t @N@_append_u64_dec(@N@_t *sb, t_u64 v)
{
    t_fmt_digits_t dg;
    t_fmt_status_t fs = t_fmt_u64_dec(v, &dg);

    return sb_digits(sb, fs, &dg);
}

@N@_status_t @N@_append_u64_hex(@N@_t *sb, t_u64 v, t_u32 width)
{
    t_fmt_digits_t dg;
    t_fmt_status_t fs = t_fmt_u64_hex(v, width, &dg);

    return sb_digits(sb, fs, &dg);
}

t_u32 @N@_len(const @N@_t *sb)
{
    return (sb_valid(sb) == T_TRUE) ? sb->len : 0U;
}

t_u32 @N@_cap(const @N@_t *sb)
{
    return (sb_valid(sb) == T_TRUE) ? sb->cap : 0U;
}

@N@_status_t @N@_status(const @N@_t *sb)
{
    return (sb_valid(sb) == T_TRUE) ? sb->status : @U@_ERR_ARG;
}

@N@_status_t @N@_view(const @N@_t *sb, const char **ptr, t_u32 *len)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((sb_valid(sb) == T_TRUE) && (sb->buf != NULL) && (ptr != NULL) && (len != NULL)) {
        if (sb->status != @U@_OK) {
            st = sb->status;
        } else {
            t_assert((sb->len <= sb->cap) ? T_TRUE : T_FALSE);
            *ptr = sb->buf;
            *len = sb->len;
            st = @U@_OK;
        }
    }
    return st;
}

@N@_status_t @N@_copy_out(@N@_t *sb, t_u32 offset, char *dst, t_u32 n)
{
    @N@_status_t st = @U@_ERR_ARG;

    if ((sb_valid(sb) == T_TRUE) && ((dst != NULL) || (n == 0U))) {
        if ((offset > sb->len) || (n > (sb->len - offset))) {
            st = @U@_RANGE;
        } else if (sb->buf != NULL) {
            t_u32 k;

            t_assert((n <= (sb->len - offset)) ? T_TRUE : T_FALSE);
            for (k = 0U; k < n; ++k) {
                dst[k] = sb->buf[offset + k];
            }
            st = @U@_OK;
        } else {
            st = sb_read_paged(sb, offset, dst, n);
        }
    }
    return st;
}

@N@_status_t @N@_clear(@N@_t *sb)
{
    @N@_status_t st = @U@_ERR_ARG;

    if (sb_valid(sb) == T_TRUE) {
        t_assert((sb->cap >= 1U) ? T_TRUE : T_FALSE);
        sb->len = 0U;
        sb->status = @U@_OK;
        if (sb->buf != NULL) {
            sb->buf[0] = '\0';
        }
        st = @U@_OK;
    }
    return st;
}
`
