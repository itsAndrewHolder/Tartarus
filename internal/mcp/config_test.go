package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestMCPPrintConfig (CP 1.8): every harness prints a usable entry that
// launches `tartarus mcp`; an unknown harness errors and lists the others.
func TestMCPPrintConfig(t *testing.T) {
	for _, h := range []string{"claude", "gemini", "cursor"} {
		out, err := PrintConfig(h)
		if err != nil {
			t.Fatalf("%s: %v", h, err)
		}
		var cfg struct {
			MCPServers map[string]struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal([]byte(out), &cfg); err != nil {
			t.Fatalf("%s: not JSON: %v", h, err)
		}
		s := cfg.MCPServers["tartarus"]
		if s.Command != "tartarus" || len(s.Args) != 1 || s.Args[0] != "mcp" {
			t.Fatalf("%s: bad entry %+v", h, s)
		}
	}
	out, err := PrintConfig("codex")
	if err != nil || !strings.Contains(out, "[mcp_servers.tartarus]") || !strings.Contains(out, `command = "tartarus"`) || !strings.Contains(out, `args = ["mcp"]`) {
		t.Fatalf("codex: %v\n%s", err, out)
	}
	if _, err := PrintConfig("nosuchharness"); err == nil || !strings.Contains(err.Error(), "claude") {
		t.Fatalf("unknown harness must error and list claude: %v", err)
	}
}
