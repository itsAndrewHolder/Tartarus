package gen

import (
	"fmt"
	"strings"
)

// sharedPlan is how --shared treats every public function of a container
// kind (CP 9.9, Q39b). Each base function is in exactly one list, and
// TestSharedCoversEveryFunction fails when a template grows a function that
// is in none, so a new operation can never ship without a decision here.
type sharedPlan struct {
	// wrapped: by-value calls, generated as one enter/call/leave bracket.
	wrapped []sharedOp
	// pointer: calls that pin a page or release a pin. A pin must not cross
	// an unlock, so they are reached only between <name>_shared_enter and
	// <name>_shared_leave, on the container enter returns.
	pointer []string
	// arithmetic: pure handle arithmetic, which touches no container.
	arithmetic []string
	// lifecycle: init (all kinds), start and stop (codec instances), which
	// run before publication or after every worker joined.
	lifecycle []string
}

// sharedOp is one wrapped call: return type, operation, extra parameters
// and the matching arguments.
type sharedOp struct {
	ret, op, params, args string
}

func sharedPlanFor(kind string) (sharedPlan, error) {
	const status = "@N@_status_t"
	switch kind {
	case PoolKind:
		return sharedPlan{
			wrapped: []sharedOp{
				{status, "iter_begin", ", @N@_iter_t *it", ", it"},
				{status, "alloc", ", t_u32 *h", ", h"},
				{status, "free", ", t_u32 h", ", h"},
				{status, "get_copy", ", t_u32 h, @R@ *out", ", h, out"},
				{status, "put", ", t_u32 h, const @R@ *in", ", h, in"},
				{"t_bool", "is_live", ", t_u32 h", ", h"},
				{"t_u32", "live_count", "", ""},
				{status, "iter_next", ", @N@_iter_t *it, t_u32 *h", ", it, h"},
			},
			pointer:    []string{"get_read", "get_write", "release"},
			arithmetic: []string{"handle_pack", "handle_slot", "handle_gen", "gen_next"},
			lifecycle:  []string{"init", "start", "stop"},
		}, nil
	case VecKind:
		return sharedPlan{
			wrapped: []sharedOp{
				{status, "iter_begin", ", @N@_iter_t *it", ", it"},
				{status, "push", ", const @R@ *in", ", in"},
				{status, "pop", ", @R@ *out", ", out"},
				{status, "get", ", t_u32 i, @R@ *out", ", i, out"},
				{status, "set", ", t_u32 i, const @R@ *in", ", i, in"},
				{"t_u32", "len", "", ""},
				{"t_u32", "cap", "", ""},
				{status, "clear", "", ""},
				{status, "reserve", ", t_u32 n", ", n"},
				{status, "iter_next", ", @N@_iter_t *it, @R@ *out", ", it, out"},
			},
			pointer:   []string{"pin_read", "pin_write", "unpin"},
			lifecycle: []string{"init", "start", "stop"},
		}, nil
	}
	return sharedPlan{}, fmt.Errorf("%w: --shared has no plan for kind %q", ErrUsage, kind)
}

// sharedHeaderDoc is the protocol every shared instance documents.
const sharedHeaderDoc = `
/*
 * Shared owner (CP 9.9, Q39b). Initialize before publication and stop only
 * after every worker joined. Each by-value call below runs entirely inside
 * the guard's spinlock. For pointer access call @N@_shared_enter, use the
 * plain @N@_* API on the container it returns, release every pin and call
 * @N@_shared_leave: it refuses with T_PAGE_SHARED_PIN_ACROSS_UNLOCK while a
 * page is pinned and keeps the lock, so a pin never crosses an unlock.
 * Only the thread that entered may leave, and entry is not recursive: never
 * call a shared function between enter and leave. Handles are values
 * checked under the lock; iterators are thread-local and see
 * ITER_INVALIDATED after another worker's structural change. Spill I/O runs
 * under the lock. Secret spaces stay resident-only.
 */
typedef struct @N@_shared_s {
    @N@_t value;
    t_page_shared_t guard;
} @N@_shared_t;
`

// addShared keeps the ordinary single-owner API and emits an opt-in shared
// owner beside it: the guard's header joins the include block, and the
// shared type and functions follow the plain API.
func addShared(req ContainerRequest, files []OutputFile) error {
	n := req.Name
	if len(files) != 2 || files[0].RelPath != n+".h" || files[1].RelPath != n+".c" {
		return fmt.Errorf("%w: --shared requires a header and implementation pair", ErrUsage)
	}
	plan, err := sharedPlanFor(req.Kind)
	if err != nil {
		return err
	}
	var h, c strings.Builder
	h.WriteString(sharedHeaderDoc)
	decl := func(doc, sig string) {
		fmt.Fprintf(&h, "\n/* %s */\n%s;\n", doc, sig)
	}
	const leaveOK = "    left = t_page_shared_leave(&self->guard);\n" +
		"    t_assert((left == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);\n"

	// Lifecycle: bind the guard once the container accepted the space.
	sig := "@N@_status_t @N@_shared_init(@N@_shared_t *self, t_page_space_t *space)"
	decl("Initialize the container and bind its guard before publication.", sig)
	fmt.Fprintf(&c, "\n%s\n{\n    @N@_status_t result;\n\n", sig)
	c.WriteString("    result = @N@_init(&self->value, space);\n")
	c.WriteString("    if (result == @U@_OK) {\n" +
		"        t_assert((t_page_shared_init(&self->guard, space) == T_PAGE_SHARED_OK)\n" +
		"                 ? T_TRUE : T_FALSE);\n    }\n    return result;\n}\n")
	if req.Codec != "none" {
		sig = "t_page_status_t @N@_shared_start(@N@_shared_t *self, t_page_space_t *space, " +
			"t_page_entry_t *table, t_u32 pages)"
		decl("Start the spilling instance and bind its guard before publication.", sig)
		fmt.Fprintf(&c, "\n%s\n{\n    t_page_status_t result;\n\n", sig)
		c.WriteString("    result = @N@_start(&self->value, space, table, pages);\n")
		c.WriteString("    if (result == T_PAGE_OK) {\n" +
			"        t_assert((t_page_shared_init(&self->guard, space) == T_PAGE_SHARED_OK)\n" +
			"                 ? T_TRUE : T_FALSE);\n    }\n    return result;\n}\n")
		sig = "t_page_status_t @N@_shared_stop(@N@_shared_t *self)"
		decl("Stop the spilling instance after every worker joined.", sig)
		fmt.Fprintf(&c, "\n%s\n{\n    t_page_status_t result;\n    t_page_shared_status_t left;\n\n", sig)
		c.WriteString("    t_page_shared_enter(&self->guard);\n    result = @N@_stop();\n")
		c.WriteString(leaveOK + "    return result;\n}\n")
	}

	// The bracket for pointer access.
	sig = "@N@_t *@N@_shared_enter(@N@_shared_t *self)"
	decl("Lock and return the container for pointer access through the plain API.", sig)
	fmt.Fprintf(&c, "\n%s\n{\n    t_page_shared_enter(&self->guard);\n    return &self->value;\n}\n", sig)
	sig = "t_page_shared_status_t @N@_shared_leave(@N@_shared_t *self)"
	decl("Unlock; T_PAGE_SHARED_PIN_ACROSS_UNLOCK keeps the lock while a page is pinned.", sig)
	fmt.Fprintf(&c, "\n%s\n{\n    return t_page_shared_leave(&self->guard);\n}\n", sig)

	// By-value calls, each entirely inside the lock.
	for _, w := range plan.wrapped {
		sig = w.ret + " @N@_shared_" + w.op + "(@N@_shared_t *self" + w.params + ")"
		decl("Shared "+w.op+": one locked call (see the protocol above).", sig)
		fmt.Fprintf(&c, "\n%s\n{\n    %s result;\n    t_page_shared_status_t left;\n\n", sig, w.ret)
		c.WriteString("    t_page_shared_enter(&self->guard);\n")
		fmt.Fprintf(&c, "    result = @N@_%s(&self->value%s);\n", w.op, w.args)
		c.WriteString(leaveOK + "    return result;\n}\n")
	}

	r := strings.NewReplacer("@N@", n, "@U@", strings.ToUpper(n), "@R@", req.ElemType)
	head, err := withSharedInclude(files[0].Body)
	if err != nil {
		return err
	}
	files[0].Body = strings.Replace(head, "#endif /* TGEN_", wrapLongLines(r.Replace(h.String()), 100)+"\n#endif /* TGEN_", 1)
	files[1].Body += wrapLongLines(r.Replace(c.String()), 100)
	return nil
}

// withSharedInclude adds the guard's header after the last include of the
// header's leading include block (MISRA C:2025 Rule 20.1: no include after
// a declaration).
func withSharedInclude(body string) (string, error) {
	const inc = "#include \""
	last := strings.LastIndex(body, "\n"+inc)
	if last < 0 {
		return "", fmt.Errorf("%w: --shared found no include block in the header", ErrUsage)
	}
	if strings.Contains(body[:last], "\ntypedef ") {
		return "", fmt.Errorf("%w: --shared found an include after a declaration in the header", ErrUsage)
	}
	end := strings.Index(body[last+1:], "\n")
	if end < 0 {
		return "", fmt.Errorf("%w: --shared found an unterminated include", ErrUsage)
	}
	at := last + 1 + end + 1
	return body[:at] + "#include \"t_page_shared.h\"\n" + body[at:], nil
}
