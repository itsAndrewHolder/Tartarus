package gen

import (
	"regexp"
)

// The two handle forms of a pool or list (CP 9.13k). Packed is the default:
// slot and generation share one t_u32 (20 and 12 bits). Wide is a structure
// of two t_u32, one for each, so a slot lives 2^32 - 1 uses instead of
// 4,095. An instance has one form; nothing converts between them.
const (
	HandlePacked = "packed"
	HandleWide   = "wide"
)

// handleTokens are the replacements by which the pool and list templates
// name the handle form: @H@ its type, @G@ the member that is 0 in a null
// handle and @NUL@ the null handle. Lines for one form only carry a marker
// instead (selectHandleLines).
func handleTokens(req ContainerRequest) []string {
	if req.Handle == HandleWide {
		return []string{"@H@", req.Name + "_handle_t", "@G@", ".gen", "@NUL@", req.Name + "_null"}
	}
	return []string{"@H@", "t_u32", "@G@", "", "@NUL@", "0U"}
}

// selectHandleLines keeps the lines of body meant for the handle form: "@P "
// marks a line of the packed form, "@W " one of the wide form.
func selectHandleLines(body, handle string) string {
	return selectMarkedLines(body, "@P", "@W", handle != HandleWide)
}

var privateNameRe = regexp.MustCompile(`\b(?:pool|list|LIST)_`)

// handleSource picks the form's lines of a source template. The packed form
// calls its private names pool_... or list_..., the same in every instance.
// A slice holds a wide instance beside a packed one, and MISRA Rule 5.9
// wants names of internal linkage to differ between files, so the wide form
// starts them with the container's name, as the map template does.
func handleSource(body, handle string) string {
	body = selectHandleLines(body, handle)
	if handle != HandleWide {
		return body
	}
	return privateNameRe.ReplaceAllStringFunc(body, func(m string) string {
		if m == "LIST_" {
			return "@U@_"
		}
		return "@N@_"
	})
}
