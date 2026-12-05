package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

// TestHelperProcess is not a real test. It is the child half of the standard Go
// helper-process pattern: the MCP server under test runs this test binary as if
// it were the tartarus binary. See wrapToolsForHelperProcess.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	args := helperArgs()
	code := 0
	switch {
	case len(args) > 0 && args[0] == "explain":
		os.Stdout.WriteString(`{"id":"T-L1-NO-RECURSION"}` + "\n")
	case len(args) > 1 && args[0] == "check":
		if strings.Contains(args[1], "failing") {
			os.Stdout.WriteString(`{"status":"fail"}` + "\n")
			code = 1
		} else {
			os.Stdout.WriteString(`{"status":"pass"}` + "\n")
		}
	default:
		os.Stdout.WriteString(`{"status":"noop"}` + "\n")
	}
	os.Exit(code)
}

// helperArgs returns the tool argv passed after the "--" separator.
func helperArgs() []string {
	for i, a := range os.Args {
		if a == "--" {
			return os.Args[i+1:]
		}
	}
	return nil
}

// helperProcessWrapped guards against applying the argv prefix twice.
var helperProcessWrapped bool

// wrapToolsForHelperProcess rewrites every registered builder so that the test
// binary runs TestHelperProcess with the tool argv after "--". The registry is
// package state, so this is done once and only under the registry lock.
func wrapToolsForHelperProcess() {
	mu.Lock()
	defer mu.Unlock()
	if helperProcessWrapped {
		return
	}
	for name, tool := range registry {
		orig := tool.Build
		tool.Build = func(args map[string]any) ([]string, error) {
			argv, err := orig(args)
			if err != nil {
				return nil, err
			}
			out := make([]string, 0, len(argv)+2)
			out = append(out, "-test.run=TestHelperProcess", "--")
			out = append(out, argv...)
			return out, nil
		}
		registry[name] = tool
	}
	helperProcessWrapped = true
}

// newTestServer builds a Server whose Bin is this test binary.
func newTestServer(t *testing.T) (*Server, *bytes.Buffer) {
	t.Helper()
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	wrapToolsForHelperProcess()
	out := &bytes.Buffer{}
	return &Server{Bin: os.Args[0], Out: out, Log: io.Discard}, out
}

// envelope is a decoded response line.
type envelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// serve feeds the given lines to the server and returns the decoded responses.
func serve(t *testing.T, s *Server, out *bytes.Buffer, lines ...string) []envelope {
	t.Helper()
	input := strings.Join(lines, "\n") + "\n"
	if err := s.Serve(context.Background(), strings.NewReader(input)); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	text := strings.TrimRight(out.String(), "\n")
	if text == "" {
		return nil
	}
	var resps []envelope
	for _, line := range strings.Split(text, "\n") {
		var env envelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			t.Fatalf("response line is not JSON (%v): %q", err, line)
		}
		resps = append(resps, env)
	}
	return resps
}

// toolsCallLine builds a tools/call request line.
func toolsCallLine(t *testing.T, id int, name string, args map[string]any) string {
	t.Helper()
	if args == nil {
		args = map[string]any{}
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  "tools/call",
		"params":  map[string]any{"name": name, "arguments": args},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal tools/call: %v", err)
	}
	return string(raw)
}

// callResult decodes a tools/call result.
type callResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

func decodeCallResult(t *testing.T, env envelope) callResult {
	t.Helper()
	if env.Error != nil {
		t.Fatalf("unexpected JSON-RPC error %d: %s", env.Error.Code, env.Error.Message)
	}
	var res callResult
	if err := json.Unmarshal(env.Result, &res); err != nil {
		t.Fatalf("decode tools/call result: %v (%s)", err, string(env.Result))
	}
	if len(res.Content) != 1 {
		t.Fatalf("content length = %d, want 1", len(res.Content))
	}
	if res.Content[0].Type != "text" {
		t.Fatalf("content type = %q, want text", res.Content[0].Type)
	}
	return res
}

func TestMCPConformance(t *testing.T) {
	s, out := newTestServer(t)

	resps := serve(t, s, out,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		toolsCallLine(t, 3, "explain", map[string]any{"rule": "T-L1-NO-RECURSION"}),
		`{"jsonrpc":"2.0","id":4,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":9,"method":"nope"}`,
		`this is not json`,
	)

	// initialize, tools/list, tools/call, ping, -32601, -32700.
	// notifications/initialized gets no reply.
	if len(resps) != 6 {
		t.Fatalf("got %d response lines, want 6: %+v", len(resps), resps)
	}
	for i, env := range resps {
		if env.JSONRPC != "2.0" {
			t.Fatalf("line %d: jsonrpc = %q, want 2.0", i, env.JSONRPC)
		}
	}

	// 1. initialize
	if got := string(resps[0].ID); got != "1" {
		t.Fatalf("initialize id = %s, want 1", got)
	}
	var initRes struct {
		ProtocolVersion string `json:"protocolVersion"`
		Capabilities    struct {
			Tools struct {
				ListChanged bool `json:"listChanged"`
			} `json:"tools"`
		} `json:"capabilities"`
		ServerInfo struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(resps[0].Result, &initRes); err != nil {
		t.Fatalf("decode initialize result: %v", err)
	}
	if initRes.ProtocolVersion != ProtocolVersion {
		t.Fatalf("protocolVersion = %q, want %q", initRes.ProtocolVersion, ProtocolVersion)
	}
	if initRes.Capabilities.Tools.ListChanged {
		t.Fatal("capabilities.tools.listChanged = true, want false")
	}
	if initRes.ServerInfo.Name != "tartarus" {
		t.Fatalf("serverInfo.name = %q, want tartarus", initRes.ServerInfo.Name)
	}
	if initRes.ServerInfo.Version != Version {
		t.Fatalf("serverInfo.version = %q, want %q", initRes.ServerInfo.Version, Version)
	}

	// 2. tools/list: sorted, every entry described and schema'd.
	var list listToolsResult
	if err := json.Unmarshal(resps[1].Result, &list); err != nil {
		t.Fatalf("decode tools/list result: %v", err)
	}
	if len(list.Tools) != len(Tools()) {
		t.Fatalf("tools/list returned %d tools, want %d", len(list.Tools), len(Tools()))
	}
	if len(list.Tools) == 0 {
		t.Fatal("tools/list returned no tools")
	}
	for i, tool := range list.Tools {
		if i > 0 && list.Tools[i-1].Name >= tool.Name {
			t.Fatalf("tools not sorted: %q before %q", list.Tools[i-1].Name, tool.Name)
		}
		if tool.Description == "" {
			t.Fatalf("tool %q has no description", tool.Name)
		}
		if tool.InputSchema == nil {
			t.Fatalf("tool %q has no inputSchema", tool.Name)
		}
		if typ, _ := tool.InputSchema["type"].(string); typ != "object" {
			t.Fatalf("tool %q inputSchema.type = %q, want object", tool.Name, typ)
		}
	}

	// 3. tools/call explain.
	if got := string(resps[2].ID); got != "3" {
		t.Fatalf("tools/call id = %s, want 3", got)
	}
	explain := decodeCallResult(t, resps[2])
	if !strings.Contains(explain.Content[0].Text, "T-L1-NO-RECURSION") {
		t.Fatalf("explain text = %q, want it to contain T-L1-NO-RECURSION", explain.Content[0].Text)
	}
	if explain.IsError {
		t.Fatal("explain isError = true, want false")
	}

	// 4. ping.
	if got := strings.TrimSpace(string(resps[3].Result)); got != "{}" {
		t.Fatalf("ping result = %s, want {}", got)
	}

	// 5. unknown method.
	if resps[4].Error == nil || resps[4].Error.Code != codeMethodNotFound {
		t.Fatalf("unknown method error = %+v, want code %d", resps[4].Error, codeMethodNotFound)
	}
	if got := string(resps[4].ID); got != "9" {
		t.Fatalf("unknown method id = %s, want 9", got)
	}

	// 6. parse error, with a null id.
	if resps[5].Error == nil || resps[5].Error.Code != codeParseError {
		t.Fatalf("parse error = %+v, want code %d", resps[5].Error, codeParseError)
	}
	if got := string(resps[5].ID); got != "null" {
		t.Fatalf("parse error id = %s, want null", got)
	}
}

func TestMCPCheckIsError(t *testing.T) {
	s, out := newTestServer(t)

	resps := serve(t, s, out,
		toolsCallLine(t, 1, "check", map[string]any{"dir": "/x/failing"}),
		toolsCallLine(t, 2, "check", map[string]any{"dir": "/x/ok"}),
		toolsCallLine(t, 3, "check", map[string]any{}),
		toolsCallLine(t, 4, "nosuchtool", map[string]any{}),
		toolsCallLine(t, 5, "check", map[string]any{"dir": "/x/\x00y"}),
		toolsCallLine(t, 6, "check", map[string]any{"dir": "/x/ok", "timeout_seconds": 0}),
	)
	if len(resps) != 6 {
		t.Fatalf("got %d responses, want 6", len(resps))
	}

	failing := decodeCallResult(t, resps[0])
	if !failing.IsError {
		t.Fatal("check on /x/failing: isError = false, want true")
	}
	if !strings.Contains(failing.Content[0].Text, "fail") {
		t.Fatalf("check on /x/failing: text = %q, want the failing report", failing.Content[0].Text)
	}

	passing := decodeCallResult(t, resps[1])
	if passing.IsError {
		t.Fatalf("check on /x/ok: isError = true, want false (%q)", passing.Content[0].Text)
	}
	if !strings.Contains(passing.Content[0].Text, "pass") {
		t.Fatalf("check on /x/ok: text = %q, want the passing report", passing.Content[0].Text)
	}

	invalid := []struct {
		idx  int
		id   string
		name string
	}{
		{2, "3", "missing dir"},
		{3, "4", "unknown tool"},
		{4, "5", "NUL byte in dir"},
		{5, "6", "timeout_seconds out of range"},
	}
	for _, c := range invalid {
		env := resps[c.idx]
		if env.Error == nil {
			t.Fatalf("%s: no JSON-RPC error (result %s)", c.name, string(env.Result))
		}
		if env.Error.Code != codeInvalidParams {
			t.Fatalf("%s: error code = %d, want %d (%s)", c.name, env.Error.Code, codeInvalidParams, env.Error.Message)
		}
		if got := string(env.ID); got != c.id {
			t.Fatalf("%s: id = %s, want %s", c.name, got, c.id)
		}
	}
}

func TestMCPToolsRegistry(t *testing.T) {
	tools := Tools()
	if len(tools) == 0 {
		t.Fatal("no tools registered")
	}

	want := []string{"audit", "check", "cleanup", "doctor", "explain", "fix", "guide", "triage"}
	got := make([]string, 0, len(tools))
	seen := map[string]bool{}
	for i, tool := range tools {
		if i > 0 && tools[i-1].Name >= tool.Name {
			t.Fatalf("tools not sorted: %q before %q", tools[i-1].Name, tool.Name)
		}
		if seen[tool.Name] {
			t.Fatalf("duplicate tool %q", tool.Name)
		}
		seen[tool.Name] = true
		got = append(got, tool.Name)

		if tool.Description == "" {
			t.Fatalf("tool %q has no description", tool.Name)
		}
		if tool.Build == nil {
			t.Fatalf("tool %q has no argv builder", tool.Name)
		}
		if tool.InputSchema == nil {
			t.Fatalf("tool %q has no input schema", tool.Name)
		}
		if typ, _ := tool.InputSchema["type"].(string); typ != "object" {
			t.Fatalf("tool %q inputSchema.type = %q, want object", tool.Name, typ)
		}
		props, ok := tool.InputSchema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("tool %q inputSchema has no properties", tool.Name)
		}
		if _, ok := tool.InputSchema["required"].([]any); !ok {
			t.Fatalf("tool %q inputSchema has no required list", tool.Name)
		}
		if ap, ok := tool.InputSchema["additionalProperties"].(bool); !ok || ap {
			t.Fatalf("tool %q inputSchema.additionalProperties must be false", tool.Name)
		}
		if _, ok := props["timeout_seconds"]; !ok {
			t.Fatalf("tool %q inputSchema lacks timeout_seconds", tool.Name)
		}
	}

	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("registered tools = %v, want %v", got, want)
	}
}

// TestMCPNoStrayOutput: notifications and blank lines must produce no output.
func TestMCPNoStrayOutput(t *testing.T) {
	s, out := newTestServer(t)
	resps := serve(t, s, out,
		``,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
	)
	if len(resps) != 0 {
		t.Fatalf("got %d responses for pure notifications, want 0", len(resps))
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
}
