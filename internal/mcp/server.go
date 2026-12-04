// Package mcp implements a Model Context Protocol server over stdio.
//
// The server speaks newline-delimited JSON-RPC 2.0 on an io.Reader/io.Writer
// pair. Nothing but protocol messages is ever written to the output writer;
// diagnostics go to Log. Only the standard library is used.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strings"
	"time"
)

// ProtocolVersion is the MCP revision this server prefers.
const ProtocolVersion = "2025-06-18"

// supportedVersions is the set of protocol revisions this server accepts. It is
// deliberately a history list: initialize echoes the client's revision when it
// appears here, otherwise it falls back to ProtocolVersion.
var supportedVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Version is reported as serverInfo.version in the initialize reply. Callers
// (cmd/tartarus) may set it before calling Serve.
var Version = "0.4.0"

const (
	// maxMessageBytes caps a single newline-delimited message at 16 MiB.
	maxMessageBytes = 16 << 20

	// defaultTimeoutSeconds and maxTimeoutSeconds bound every tool run.
	defaultTimeoutSeconds = 1800
	maxTimeoutSeconds     = 1800
)

// JSON-RPC 2.0 error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

// Server serves MCP over a single stdio session.
//
// Bin is the executable every tool invocation runs (normally os.Executable()).
// Out receives protocol messages, one JSON object per line. Log receives child
// stderr and any other diagnostics; it is never Out.
type Server struct {
	Bin string
	Out io.Writer
	Log io.Writer
}

// rpcRequest is an incoming JSON-RPC 2.0 request or notification.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// rpcResponse is an outgoing JSON-RPC 2.0 response.
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is a JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type initializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    serverCapabilities `json:"capabilities"`
	ServerInfo      implementation     `json:"serverInfo"`
}

type serverCapabilities struct {
	Tools toolsCapability `json:"tools"`
}

type toolsCapability struct {
	ListChanged bool `json:"listChanged"`
}

type implementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type toolDescriptor struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type listToolsResult struct {
	Tools []toolDescriptor `json:"tools"`
}

type callToolParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type callToolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError"`
}

// Serve reads newline-delimited JSON-RPC messages until EOF or ctx is done and
// writes one JSON line per response. It returns nil on a clean EOF.
func (s *Server) Serve(ctx context.Context, in io.Reader) error {
	if s.Out == nil {
		return errors.New("mcp: server has no output writer")
	}
	if in == nil {
		return errors.New("mcp: server has no input reader")
	}
	logw := s.Log
	if logw == nil {
		logw = io.Discard
	}

	out := bufio.NewWriter(s.Out)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), maxMessageBytes)

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		resp := s.handleLine(ctx, line, logw)
		if resp == nil {
			continue
		}
		payload, err := json.Marshal(resp)
		if err != nil {
			// Cannot happen for our own response types; drop the message
			// rather than corrupt the stream.
			fmt.Fprintf(logw, "mcp: marshal response: %v\n", err)
			continue
		}
		if _, err := out.Write(payload); err != nil {
			return err
		}
		if err := out.WriteByte('\n'); err != nil {
			return err
		}
		if err := out.Flush(); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return out.Flush()
}

// handleLine decodes one line and dispatches it. A nil result means no reply
// (notifications).
func (s *Server) handleLine(ctx context.Context, line string, logw io.Writer) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		return errorResponse(json.RawMessage("null"), codeParseError, "parse error: "+err.Error())
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		// Notifications never get a reply.
		return nil
	}
	if len(req.ID) == 0 || string(req.ID) == "null" {
		// Requests without an id are notifications.
		return nil
	}
	if req.Method == "" {
		return errorResponse(req.ID, codeInvalidRequest, "invalid request: missing method")
	}
	result, rerr := s.dispatch(ctx, req, logw)
	if rerr != nil {
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rerr}
	}
	return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func errorResponse(id json.RawMessage, code int, message string) *rpcResponse {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return &rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}}
}

func (s *Server) dispatch(ctx context.Context, req rpcRequest, logw io.Writer) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p initializeParams
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &p); err != nil {
				return nil, invalidParams("initialize params: " + err.Error())
			}
		}
		version := ProtocolVersion
		if isSupportedVersion(p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		return initializeResult{
			ProtocolVersion: version,
			Capabilities:    serverCapabilities{Tools: toolsCapability{ListChanged: false}},
			ServerInfo:      implementation{Name: "tartarus", Version: Version},
		}, nil
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		return s.listTools(), nil
	case "tools/call":
		return s.callTool(ctx, req.Params, logw)
	}
	return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: " + req.Method}
}

func (s *Server) listTools() listToolsResult {
	tools := Tools()
	out := make([]toolDescriptor, 0, len(tools))
	for _, t := range tools {
		out = append(out, toolDescriptor{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return listToolsResult{Tools: out}
}

// callTool validates the arguments, builds the argv and runs the tool.
func (s *Server) callTool(ctx context.Context, raw json.RawMessage, logw io.Writer) (any, *rpcError) {
	var p callToolParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, invalidParams("tools/call params: " + err.Error())
		}
	}
	if p.Name == "" {
		return nil, invalidParams(`missing tool name`)
	}
	tool, ok := lookup(p.Name)
	if !ok {
		return nil, invalidParams("unknown tool " + strconvQuote(p.Name))
	}
	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}
	if err := validateArgs(tool.InputSchema, p.Arguments); err != nil {
		return nil, invalidParams(err.Error())
	}
	timeout, err := toolTimeout(p.Arguments)
	if err != nil {
		return nil, invalidParams(err.Error())
	}
	argv, err := tool.Build(p.Arguments)
	if err != nil {
		return nil, invalidParams(err.Error())
	}
	text, isErr := s.runTool(ctx, argv, timeout, logw)
	return callToolResult{
		Content: []textContent{{Type: "text", Text: text}},
		IsError: isErr,
	}, nil
}

// runTool executes the tool binary with no stdin and returns its trimmed stdout
// plus whether the run should be reported as an error.
func (s *Server) runTool(ctx context.Context, argv []string, timeout time.Duration, logw io.Writer) (string, bool) {
	if s.Bin == "" {
		return "mcp: no binary configured for tool execution", true
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, s.Bin, argv...)
	// Never inherit stdin: a tool must not consume the protocol stream.
	cmd.Stdin = strings.NewReader("")
	cmd.Stderr = logw
	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	err := cmd.Run()
	text := strings.TrimSpace(stdout.String())
	if err == nil {
		return text, false
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if text == "" {
			text = exitErr.Error()
		}
		return text, true
	}
	// The process never started (bad binary, timeout before exec, ...).
	msg := strings.TrimSpace(err.Error())
	if text == "" {
		return msg, true
	}
	return text + "\n" + msg, true
}

func invalidParams(msg string) *rpcError {
	return &rpcError{Code: codeInvalidParams, Message: "invalid params: " + msg}
}

func strconvQuote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `"` + s + `"`
	}
	return string(b)
}

func isSupportedVersion(v string) bool {
	for _, s := range supportedVersions {
		if s == v {
			return true
		}
	}
	return false
}

// toolTimeout reads timeout_seconds (default maxTimeoutSeconds).
func toolTimeout(args map[string]any) (time.Duration, error) {
	raw, ok := args["timeout_seconds"]
	if !ok {
		return defaultTimeoutSeconds * time.Second, nil
	}
	f, ok := raw.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, errors.New("timeout_seconds must be an integer")
	}
	secs := int(f)
	if float64(secs) != f {
		return 0, errors.New("timeout_seconds must be an integer")
	}
	if secs < 1 || secs > maxTimeoutSeconds {
		return 0, fmt.Errorf("timeout_seconds must be between 1 and %d", maxTimeoutSeconds)
	}
	return time.Duration(secs) * time.Second, nil
}

// validateArgs enforces the tool schema: required members, known members only
// (additionalProperties is false in every schema), primitive types and bounds.
func validateArgs(schema map[string]any, args map[string]any) error {
	props, _ := schema["properties"].(map[string]any)
	for _, name := range schemaStrings(schema["required"]) {
		if _, ok := args[name]; !ok {
			return fmt.Errorf("missing required argument %q", name)
		}
	}
	for name, value := range args {
		spec, ok := props[name].(map[string]any)
		if !ok {
			return fmt.Errorf("unknown argument %q", name)
		}
		if err := checkValue(name, value, spec); err != nil {
			return err
		}
	}
	return nil
}

func checkValue(name string, value any, spec map[string]any) error {
	switch typ, _ := spec["type"].(string); typ {
	case "string":
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("argument %q must be a string", name)
		}
		if enum := schemaStrings(spec["enum"]); len(enum) > 0 {
			for _, e := range enum {
				if e == s {
					return nil
				}
			}
			return fmt.Errorf("argument %q must be one of %s", name, strings.Join(enum, ", "))
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("argument %q must be a boolean", name)
		}
	case "integer":
		f, ok := value.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
			return fmt.Errorf("argument %q must be an integer", name)
		}
		if err := checkBounds(name, f, spec); err != nil {
			return err
		}
	case "number":
		f, ok := value.(float64)
		if !ok {
			return fmt.Errorf("argument %q must be a number", name)
		}
		if err := checkBounds(name, f, spec); err != nil {
			return err
		}
	case "object":
		if _, ok := value.(map[string]any); !ok {
			return fmt.Errorf("argument %q must be an object", name)
		}
	case "array":
		if _, ok := value.([]any); !ok {
			return fmt.Errorf("argument %q must be an array", name)
		}
	default:
		// No type constraint declared: nothing to check.
	}
	return nil
}

func checkBounds(name string, f float64, spec map[string]any) error {
	if min, ok := spec["minimum"].(float64); ok && f < min {
		return fmt.Errorf("argument %q must be >= %v", name, min)
	}
	if max, ok := spec["maximum"].(float64); ok && f > max {
		return fmt.Errorf("argument %q must be <= %v", name, max)
	}
	return nil
}

// schemaStrings reads a list-valued schema member that may be []string or []any
// (the latter after a round-trip through encoding/json).
func schemaStrings(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
