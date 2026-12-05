package mcp

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

// ArgvBuilder turns validated tool arguments into the argv for the tartarus
// binary. It returns an error for arguments the schema cannot express (a NUL
// byte in a path, for example); that error surfaces as JSON-RPC -32602.
type ArgvBuilder func(args map[string]any) ([]string, error)

// Tool is one entry of the MCP tool registry.
type Tool struct {
	Name        string
	Description string
	InputSchema map[string]any
	Build       ArgvBuilder
}

var (
	mu       sync.RWMutex
	registry = map[string]Tool{}
)

// Register adds a tool to the package registry. It panics on a duplicate name
// or an incomplete registration: registering is an init-time action and a
// silent overwrite would hide a bug.
func Register(name, description string, schema map[string]any, build ArgvBuilder) {
	if name == "" {
		panic("mcp: Register with empty tool name")
	}
	if build == nil {
		panic("mcp: Register with nil ArgvBuilder for tool " + name)
	}
	mu.Lock()
	defer mu.Unlock()
	if _, ok := registry[name]; ok {
		panic("mcp: duplicate tool registration: " + name)
	}
	registry[name] = Tool{Name: name, Description: description, InputSchema: schema, Build: build}
}

// Tools returns the registered tools sorted by name.
func Tools() []Tool {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Tool, 0, len(registry))
	for _, t := range registry {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// lookup returns a tool by name.
func lookup(name string) (Tool, bool) {
	mu.RLock()
	defer mu.RUnlock()
	t, ok := registry[name]
	return t, ok
}

// objectSchema builds a strict object schema and adds the timeout_seconds
// argument every tool accepts.
func objectSchema(props map[string]any, required ...string) map[string]any {
	properties := make(map[string]any, len(props)+1)
	for k, v := range props {
		properties[k] = v
	}
	properties["timeout_seconds"] = map[string]any{
		"type":        "integer",
		"description": "Abort the run after this many seconds.",
		"default":     defaultTimeoutSeconds,
		"minimum":     1,
		"maximum":     maxTimeoutSeconds,
	}
	req := make([]any, 0, len(required))
	for _, r := range required {
		req = append(req, r)
	}
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             req,
		"additionalProperties": false,
	}
}

func stringProp(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func boolProp(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func dirProp() map[string]any {
	return stringProp("Project directory to operate on. Must not contain a NUL byte.")
}

// dirArg extracts and sanity-checks the required dir argument.
func dirArg(args map[string]any) (string, error) {
	raw, ok := args["dir"]
	if !ok {
		return "", errors.New(`missing required argument "dir"`)
	}
	dir, ok := raw.(string)
	if !ok {
		return "", errors.New(`argument "dir" must be a string`)
	}
	if dir == "" {
		return "", errors.New(`argument "dir" must not be empty`)
	}
	if strings.ContainsRune(dir, 0) {
		return "", errors.New(`argument "dir" must not contain a NUL byte`)
	}
	return dir, nil
}

// stringArg reads an optional string argument.
func stringArg(args map[string]any, name string) string {
	v, ok := args[name].(string)
	if !ok {
		return ""
	}
	return v
}

// boolArg reads an optional boolean argument.
func boolArg(args map[string]any, name string) bool {
	v, ok := args[name].(bool)
	return ok && v
}

func init() {
	Register(
		"check",
		"Run the tartarus gate suite on a project directory and return the JSON report.",
		objectSchema(map[string]any{
			"dir": dirProp(),
			"phase": map[string]any{
				"type":        "string",
				"description": "check phase to run.",
				"enum":        []any{"contract", "verify"},
				"default":     "verify",
			},
			"fast": boolProp("Run only the fast gates."),
			"only": stringProp("Run only the named gate."),
		}, "dir"),
		buildCheck,
	)

	Register(
		"fix",
		"Propose or apply deterministic fixes and return the JSON report.",
		objectSchema(map[string]any{
			"dir":   dirProp(),
			"apply": boolProp("Write the fixes instead of returning a dry run."),
		}, "dir"),
		buildFix,
	)

	Register(
		"explain",
		"Explain one rule: what it means, why it exists and how to fix it.",
		objectSchema(map[string]any{
			"rule": stringProp("Rule id such as T-L1-NO-RECURSION."),
		}, "rule"),
		buildExplain,
	)

	Register(
		"audit",
		"Print the Guideline Compliance Summary of a slice: every C90 MISRA guideline with its Tier 0 category, status and owner (JSON).",
		objectSchema(map[string]any{
			"dir":    dirProp(),
			"strict": boolProp("Also fail on any finding, unenforced or evidence-missing guideline."),
		}, "dir"),
		buildAudit,
	)

	Register(
		"guide",
		"Print the agent-facing usage guide.",
		objectSchema(map[string]any{}),
		buildGuide,
	)

	Register(
		"triage",
		"Group and prioritise the diagnostics of a project directory.",
		objectSchema(map[string]any{
			"dir": dirProp(),
		}, "dir"),
		buildTriage,
	)

	Register(
		"doctor",
		"Report the health of the tartarus installation and runtimes.",
		objectSchema(map[string]any{}),
		buildDoctor,
	)

	Register(
		"cleanup",
		"Remove orphaned sandbox resources and report what was removed.",
		objectSchema(map[string]any{}),
		buildCleanup,
	)
}

func buildCheck(args map[string]any) ([]string, error) {
	dir, err := dirArg(args)
	if err != nil {
		return nil, err
	}
	phase := stringArg(args, "phase")
	if phase == "" {
		phase = "verify"
	}
	argv := []string{"check", dir, "--phase", phase}
	if boolArg(args, "fast") {
		argv = append(argv, "--fast")
	}
	if only := stringArg(args, "only"); only != "" {
		argv = append(argv, "--only", only)
	}
	return append(argv, "--json"), nil
}

func buildFix(args map[string]any) ([]string, error) {
	dir, err := dirArg(args)
	if err != nil {
		return nil, err
	}
	argv := []string{"fix", dir}
	if boolArg(args, "apply") {
		argv = append(argv, "--apply")
	}
	return append(argv, "--json"), nil
}

func buildExplain(args map[string]any) ([]string, error) {
	rule, ok := args["rule"].(string)
	if !ok || rule == "" {
		return nil, errors.New(`missing required argument "rule"`)
	}
	if strings.ContainsRune(rule, 0) {
		return nil, errors.New(`argument "rule" must not contain a NUL byte`)
	}
	return []string{"explain", rule, "--json"}, nil
}

func buildAudit(args map[string]any) ([]string, error) {
	dir, err := dirArg(args)
	if err != nil {
		return nil, err
	}
	argv := []string{"audit", dir, "--gcs", "--json"}
	if boolArg(args, "strict") {
		argv = append(argv, "--strict")
	}
	return argv, nil
}

func buildGuide(args map[string]any) ([]string, error) {
	return []string{"guide"}, nil
}

func buildTriage(args map[string]any) ([]string, error) {
	dir, err := dirArg(args)
	if err != nil {
		return nil, err
	}
	return []string{"triage", dir, "--json"}, nil
}

func buildDoctor(args map[string]any) ([]string, error) {
	return []string{"doctor", "--json"}, nil
}

func buildCleanup(args map[string]any) ([]string, error) {
	return []string{"cleanup", "--json"}, nil
}

// Compile-time proof that every builder has the ArgvBuilder signature.
var (
	_ ArgvBuilder = buildAudit
	_ ArgvBuilder = buildCheck
	_ ArgvBuilder = buildFix
	_ ArgvBuilder = buildExplain
	_ ArgvBuilder = buildGuide
	_ ArgvBuilder = buildTriage
	_ ArgvBuilder = buildDoctor
	_ ArgvBuilder = buildCleanup
)
