package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// configs (CP 1.8, D16) are the ready-to-paste MCP client entries. claude
// (.mcp.json), gemini (settings.json) and cursor (.cursor/mcp.json) share the
// mcpServers JSON shape; codex uses a [mcp_servers.<name>] TOML table in
// ~/.codex/config.toml.
var configs = map[string]string{
	"claude": `{"mcpServers":{"tartarus":{"command":"tartarus","args":["mcp"]}}}`,
	"gemini": `{"mcpServers":{"tartarus":{"command":"tartarus","args":["mcp"]}}}`,
	"cursor": `{"mcpServers":{"tartarus":{"command":"tartarus","args":["mcp"]}}}`,
	"codex":  "[mcp_servers.tartarus]\ncommand = \"tartarus\"\nargs = [\"mcp\"]",
}

// Harnesses lists the supported --print-config names, sorted.
func Harnesses() []string {
	names := make([]string, 0, len(configs))
	for n := range configs {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// PrintConfig returns the client configuration for harness (JSON indented,
// or TOML for codex), or an error naming the supported harnesses.
func PrintConfig(harness string) (string, error) {
	cfg, ok := configs[strings.ToLower(strings.TrimSpace(harness))]
	if !ok {
		return "", fmt.Errorf("unknown harness %q; supported: %s", harness, strings.Join(Harnesses(), ", "))
	}
	if !strings.HasPrefix(cfg, "{") {
		return cfg, nil
	}
	var v any
	if err := json.Unmarshal([]byte(cfg), &v); err != nil {
		return "", err
	}
	out, err := json.MarshalIndent(v, "", "  ")
	return string(out), err
}
