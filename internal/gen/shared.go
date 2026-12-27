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

// sharedNull is what a wrapped call answers for a NULL self, by return type:
// what the plain call answers for a NULL container.
var sharedNull = map[string]string{"@N@_status_t": "@U@_ERR_ARG", "t_bool": "T_FALSE", "t_u32": "0U"}

// sharedResource is the resource declaration beside a wrapped call that takes
// a record or stores what it is given, by kind and operation.
var sharedResource = map[string]string{
	PoolKind + " alloc": "\n * @tartarus-resource acquire=@N@_shared_alloc release=@N@_shared_free" +
		"\n *     after=@N@_shared_is_live,@N@_handle_slot,@N@_handle_gen\n *     ok=@U@_OK",
	PoolKind + " put": "\n * @tartarus-resource keeps=@N@_shared_put:in",
	VecKind + " push": "\n * @tartarus-resource keeps=@N@_shared_push:in",
	VecKind + " set":  "\n * @tartarus-resource keeps=@N@_shared_set:in",
}

func sharedPlanFor(kind string) (sharedPlan, error) {
	const status = "@N@_status_t"
	switch kind {
	case PoolKind:
		return sharedPlan{
			wrapped: []sharedOp{
				{status, "iter_begin", ", @N@_iter_t *it", ", it"},
				{status, "alloc", ", @H@ *h", ", h"},
				{status, "free", ", @H@ h", ", h"},
				{status, "get_copy", ", @H@ h, @R@ *out", ", h, out"},
				{status, "put", ", @H@ h, const @R@ *in", ", h, in"},
				{"t_bool", "is_live", ", @H@ h", ", h"},
				{"t_u32", "live_count", "", ""},
				{status, "iter_next", ", @N@_iter_t *it, @H@ *h", ", it, h"},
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
 * call a shared function between enter and leave. leave without enter is
 * T_PAGE_SHARED_NOT_LOCKED. A handle, where the container has them, is a
 * value checked under the lock; iterators are thread-local and see
 * ITER_INVALIDATED after another worker's structural change. Spill I/O runs
 * under the lock. Secret spaces stay resident-only.
 *
 * A NULL self is refused without a lock: each call answers as the plain one
 * does for a NULL container (ERR_ARG, T_FALSE or 0), enter returns NULL and
 * leave T_PAGE_SHARED_ERR_ARG. Any other
 * self must come from a successful @STARTDOC@: that is not checked.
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
	// locked is one call inside the guard; a NULL self keeps the answer the
	// plain call gives a NULL container, and no lock exists to take.
	locked := func(sig, ret, null, call string) {
		fmt.Fprintf(&c, "\n%s\n{\n    %s result = %s;\n\n    if (self != NULL) {\n", sig, ret, null)
		c.WriteString("        t_page_shared_status_t left;\n\n        t_page_shared_enter(&self->guard);\n")
		fmt.Fprintf(&c, "        result = %s;\n", call)
		c.WriteString("        left = t_page_shared_leave(&self->guard);\n" +
			"        t_assert((left == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);\n    }\n    return result;\n}\n")
	}
	// bind runs a lifecycle call and binds the guard once it succeeded.
	bind := func(sig, ret, null, call, ok string) {
		fmt.Fprintf(&c, "\n%s\n{\n    %s result = %s;\n\n    if (self != NULL) {\n", sig, ret, null)
		fmt.Fprintf(&c, "        result = %s;\n        if (result == %s) {\n", call, ok)
		c.WriteString("            t_assert((t_page_shared_init(&self->guard, space) == T_PAGE_SHARED_OK)\n" +
			"                     ? T_TRUE : T_FALSE);\n        }\n    }\n    return result;\n}\n")
	}

	// Lifecycle: bind the guard once the container accepted the space.
	sig := "@N@_status_t @N@_shared_init(@N@_shared_t *self, t_page_space_t *space)"
	decl("Initialize the container and bind its guard before publication.", sig)
	bind(sig, "@N@_status_t", "@U@_ERR_ARG", "@N@_init(&self->value, space)", "@U@_OK")
	if req.Codec != "none" {
		sig = "t_page_status_t @N@_shared_start(@N@_shared_t *self, t_page_space_t *space, " +
			"t_page_entry_t *table, t_u32 pages)"
		decl("Start the spilling instance and bind its guard before publication.\n"+
			" * @tartarus-resource acquire=@N@_shared_start release=@N@_shared_stop\n"+
			" *     object=self ok=T_PAGE_OK", sig)
		bind(sig, "t_page_status_t", "T_PAGE_ERR_ARG", "@N@_start(&self->value, space, table, pages)", "T_PAGE_OK")
		sig = "t_page_status_t @N@_shared_stop(@N@_shared_t *self)"
		decl("Stop the spilling instance after every worker joined and every pin was\n"+
			" * released. While a page is pinned @N@_stop answers T_PAGE_NO_VICTIM; this\n"+
			" * call holds the lock, which no pin may cross, and ends at an assertion.", sig)
		locked(sig, "t_page_status_t", "T_PAGE_ERR_ARG", "@N@_stop()")
	}

	// The bracket for pointer access.
	sig = "@N@_t *@N@_shared_enter(@N@_shared_t *self)"
	decl("Lock and return the container for pointer access through the plain API.\n"+
		" * @tartarus-resource acquire=@N@_shared_enter release=@N@_shared_leave\n"+
		" *     lock=self ok=T_PAGE_SHARED_OK", sig)
	fmt.Fprintf(&c, "\n%s\n{\n    @N@_t *value = NULL;\n\n    if (self != NULL) {\n"+
		"        t_page_shared_enter(&self->guard);\n        value = &self->value;\n    }\n    return value;\n}\n", sig)
	sig = "t_page_shared_status_t @N@_shared_leave(@N@_shared_t *self)"
	decl("Unlock; T_PAGE_SHARED_PIN_ACROSS_UNLOCK keeps the lock while a page is pinned.", sig)
	fmt.Fprintf(&c, "\n%s\n{\n    t_page_shared_status_t result = T_PAGE_SHARED_ERR_ARG;\n\n    if (self != NULL) {\n"+
		"        result = t_page_shared_leave(&self->guard);\n    }\n    return result;\n}\n", sig)

	// By-value calls, each entirely inside the lock.
	for _, w := range plan.wrapped {
		sig = w.ret + " @N@_shared_" + w.op + "(@N@_shared_t *self" + w.params + ")"
		decl("Shared "+w.op+": one locked call (see the protocol above)."+sharedResource[req.Kind+" "+w.op], sig)
		null, ok := sharedNull[w.ret]
		if !ok {
			return fmt.Errorf("%w: --shared has no NULL answer for return type %q", ErrUsage, w.ret)
		}
		locked(sig, w.ret, null, "@N@_"+w.op+"(&self->value"+w.args+")")
	}

	startDoc := "@N@_shared_init"
	if req.Codec != "none" {
		startDoc += " or _start"
	}
	r := strings.NewReplacer(append(handleTokens(req), "@STARTDOC@", strings.ReplaceAll(startDoc, "@N@", n),
		"@N@", n, "@U@", strings.ToUpper(n), "@R@", req.ElemType)...)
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
