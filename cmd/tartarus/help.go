package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// cliCommandDoc is the single authoritative help record for one public CLI
// command. Both `tartarus help` (text) and `tartarus help --json` (consumed by
// scripts/gen-skill-commands.sh for skills/tartarus/SKILL.md) render from it.
type cliCommandDoc struct {
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	Usage   []string `json:"usage"`
	Note    string   `json:"note,omitempty"`
}

// helpJSON is the deterministic schema for `tartarus help --json` (CP 7.19i).
// It intentionally omits build-time Version so generated docs stay stable across
// `go run` and `-ldflags` builds.
type helpJSON struct {
	SchemaVersion int             `json:"schema_version"`
	Commands      []cliCommandDoc `json:"commands"`
}

// hiddenCLICommands lists internal subcommands dispatched by runCLI that are
// intentionally excluded from public help and skills/tartarus/SKILL.md.
var hiddenCLICommands = map[string]bool{
	"misra-findings": true,
}

// cliCommands is the ordered, single-source-of-truth command catalogue.
// TestHelpCoversRunCLI verifies parity with runCLI's switch cases.
var cliCommands = []cliCommandDoc{
	{
		Name:    "doctor",
		Summary: "Verify all toolchains, emulators, sanitizers, CBMC, and t_cscan",
		Usage: []string{
			"tartarus doctor [--image tartarus:dev] [--max-diagnostics 50] [--format text|json|sarif] [--json] [--image-report [--budget-file docker/image-budget.json]] [--impl-profile [--write-docs docs/impl]]",
		},
	},
	{
		Name:    "image-size",
		Summary: "Report sandbox image layer sizes against docker/image-budget.json",
		Usage: []string{
			"tartarus image-size [--image tartarus:dev] [--budget-file docker/image-budget.json] [--max-diagnostics 50] [--format text|json|sarif] [--json]",
		},
	},
	{
		Name:    "init",
		Summary: "Scaffold a greenfield Tartarus C89 slice with polyglot header & stub",
		Usage: []string{
			"tartarus init <dir> [--name <name>] [--env freestanding|hosted] [--concurrency pure|concurrent] [--memory no_alloc|static|paged]",
		},
	},
	{
		Name:    "check",
		Summary: "Run Layer 0 contract lock/red-phase or batched Layer 1-5 verification",
		Usage: []string{
			"tartarus check <dir> [--phase contract|verify] [--fast | --only <gate> | --no-formal] [--lane-profile <dir>] [--no-cache] [--max-diagnostics 50] [--format text|json|sarif] [--image tartarus:dev] [--json]",
			"tartarus check <dir> <dir>... [same flags]   (several slices side by side: TARTARUS_CHECK_JOBS, default 3; output per slice, in order)",
		},
	},
	{
		Name:    "diff",
		Summary: "Compare a slice's test traces across native, DOS and SPARC (L4-diff-exec)",
		Usage: []string{
			"tartarus diff <dir> [--no-cache] [--image tartarus:dev] [--json]",
		},
	},
	{
		Name:    "bench",
		Summary: "Build and time locked slice benchmarks on one CPU",
		Usage: []string{
			"tartarus bench <dir> [--image tartarus:dev] [--lint-only] [--aa] [--no-cache] [--json]",
		},
	},
	{
		Name:    "amend",
		Summary: "Record a justified Layer 0 contract update against amendment budget",
		Usage: []string{
			"tartarus amend <dir> --reason \"<why>\" [--image tartarus:dev] [--json]",
		},
	},
	{
		Name:    "fix",
		Summary: "Show or apply mechanical fixes for unlocked slice files (dry-run by default)",
		Usage: []string{
			"tartarus fix <dir> [--apply] [--image tartarus:dev] [--json]",
		},
	},
	{
		Name:    "triage",
		Summary: "Classify a brownfield repo (Tier 0/1A/1B/1C/2) with C99-C23 checklist",
		Usage: []string{
			"tartarus triage <dir> [--max-diagnostics 50] [--format text|json|sarif] [--image tartarus:dev] [--json]",
			"tartarus triage --compdb <compile_commands.json> [--write] [--json] [<dir>]",
		},
	},
	{
		Name:    "adopt",
		Summary: "Verify an existing project as-is in sandbox (oracle, ASan/UBSan/LSan, C++ split)",
		Usage: []string{
			"tartarus adopt <dir> [--fuzz <harness>] [--max-diagnostics 50] [--format text|json|sarif] [--image tartarus:dev] [--json]",
		},
		Note: "note: --format sarif emits findings only; use --json for full units/fuzz/baseline output",
	},
	{
		Name:    "ratchet",
		Summary: "Initialize or inspect a shrink-only L1 baseline on a brownfield slice",
		Usage: []string{
			"tartarus ratchet <init|status> <dir> [--max-diagnostics 50] [--format text|json|sarif] [--image tartarus:dev] [--json]",
		},
	},
	{
		Name:    "export",
		Summary: "Export a verified slice as a standalone 2-file or --modular bundle in its own C standard",
		Usage: []string{
			"tartarus export <slice_dir> --out <out_dir> [--modular] [--std c89|c99 [--restrict]] [--release-hotpath [--preconditions <file>]] [--lane <id>] [--no-verify] [--image tartarus:dev] [--json]",
		},
	},
	{
		Name:    "explain",
		Summary: "Show rationale, C89 example, and fix for any Tartarus rule ID",
		Usage: []string{
			"tartarus explain <RULE_ID> [--misra-texts <file>] [--json]",
			"tartarus explain --list [--json]",
			"tartarus explain --tiers [--json]",
			"tartarus explain --misra <guideline id> [--misra-texts <file>] [--json]",
			"tartarus explain --misra --list [--json]",
		},
	},
	{
		Name:    "audit",
		Summary: "Guideline Compliance Summary (--gcs, the default; <dir> defaults to . and a project root gives the repository summary), contract-lock report (--locks), clean-room audit (--clean-room), or UB ledger (--ub); every report states Tartarus's limitations",
		Usage: []string{
			"tartarus audit [<dir>] [--gcs] [--report <file>] [--strict] [--image tartarus:dev] [--json]",
			"tartarus audit <dir> --clean-room [--upstream <path>] [--json]",
			"tartarus audit <path> --locks [--json]",
			"tartarus audit --ub [--json]",
		},
	},
	{
		Name:    "review",
		Summary: "Record a review attestation for a non-mechanical directive",
		Usage: []string{
			"tartarus review <dir> --directive <id> --evidence \"<text>\" [--reviewer <name>] [--json]",
		},
	},
	{
		Name:    "upgrade",
		Summary: "Migrate a slice to a newer release (dry run unless --apply)",
		Usage: []string{
			"tartarus upgrade <dir> --to 0.4.0 [--apply] [--renames] [--json]",
		},
	},
	{
		Name:    "repin",
		Summary: "Re-lock a slice on its dependencies' amended locks (own contract unchanged; no budget spent)",
		Usage: []string{
			"tartarus repin <dir> --deps --reason \"<why>\" [--json]",
		},
		Note: "Refuses unless the slice's own contract matches its lock byte for byte, every dependency matches its own lock, and each moved pin follows that dependency's logged amendment chain. Re-pin bottom-up.",
	},
	{
		Name:    "migrate",
		Summary: "Migrate a slice toward a stricter tier with shrink-only TierRatchet",
		Usage: []string{
			"tartarus migrate --to <tier> <dir> [--dry-run] [--extract] [--image tartarus:dev] [--format text|json] [--json]",
		},
	},
	{
		Name:    "build",
		Summary: "Compile a slice for a target lane (native|dos|sparc) with BUILD.json provenance",
		Usage: []string{
			"tartarus build <dir> [--target native|dos|sparc] [--out <dir>] [--image tartarus:dev] [--format text|json] [--json]",
		},
	},
	{
		Name:    "gen",
		Summary: "Generate plain C89 files from registered templates and verify with gen check",
		Usage: []string{
			"tartarus gen container --kind <kind> --type <elem_type> [--type-header <file.h>] [--key bytes|u32] --name <name> --resident-cap <N> [--handle packed|wide] [--shared] [--codec <encode,decode|none>] [--out <dir>] [--slice <dir>] [--force] [--json]",
			"tartarus gen check <slice> [--json]",
			"tartarus gen check --all [--json]",
			"tartarus gen lanetypes [--force] [--json]",
			"tartarus gen table --spec <file.json> [--out <dir>] [--slice <dir>] [--force] [--json]",
			"tartarus gen table --from-xmacro <file> --spec <file.json> [--force] [--json]",
			"tartarus gen const --rows <file.json> [--std c89|c99] [--u64] [--json]",
		},
		Note: "--handle is for --kind pool and list. packed (the default) is one t_u32, and a slot ends after 4,095 uses; wide is a structure of two t_u32, and a slot ends after 4,294,967,295. docs/handles.md says when to choose which.",
	},
	{
		Name:    "guide",
		Summary: "Print the compact built-in Tartarus C89 & workflow playbook",
		Usage: []string{
			"tartarus guide [--persona <name>|list] [--json]",
		},
	},
	{
		Name:    "mcp",
		Summary: "Run the stdio MCP server or print client config for a coding harness",
		Usage: []string{
			"tartarus mcp [--print-config claude|gemini|cursor|codex]",
		},
	},
	{
		Name:    "cleanup",
		Summary: "Remove any orphaned ephemeral Tartarus sandbox containers",
		Usage: []string{
			"tartarus cleanup [--job <job>] [--json]",
		},
	},
	{
		Name:    "setup-msvc",
		Summary: "Opt-in download of Windows SDK/UCRT via xwin into local user cache",
		Usage: []string{
			"tartarus setup-msvc --accept-ms-eula [--image tartarus:dev] [--dir <path>]",
		},
	},
	{
		Name:    "version",
		Summary: "Print CLI version",
		Usage: []string{
			"tartarus version",
		},
	},
	{
		Name:    "help",
		Summary: "Show help for a command (or --json for machine-readable command catalogue)",
		Usage: []string{
			"tartarus help [<command>] [--json]",
		},
	},
}

func lookupCLICommand(sub string) (cliCommandDoc, bool) {
	for _, c := range cliCommands {
		if c.Name == sub {
			return c, true
		}
	}
	return cliCommandDoc{}, false
}

func formatCommandUsage(c cliCommandDoc) string {
	var b strings.Builder
	for i, line := range c.Usage {
		if i == 0 {
			fmt.Fprintf(&b, "usage: %s\n", line)
		} else {
			fmt.Fprintf(&b, "       %s\n", line)
		}
	}
	if c.Note != "" {
		fmt.Fprintf(&b, "       (%s)\n", c.Note)
	}
	return b.String()
}

func commandUsageText(sub string) string {
	c, ok := lookupCLICommand(sub)
	if !ok {
		return ""
	}
	return strings.TrimSuffix(formatCommandUsage(c), "\n")
}

func printUsageTo(w io.Writer, sub string) {
	if sub != "" {
		if c, ok := lookupCLICommand(sub); ok {
			fmt.Fprint(w, formatCommandUsage(c))
			return
		}
	}
	fmt.Fprintf(w, "Tartarus %s — agent-agnostic Docker-sandboxed C89 verification harness\n\n", Version)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  tartarus <command> [args...]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	for _, c := range cliCommands {
		summary := c.Summary
		if c.Name == "version" {
			summary = fmt.Sprintf("%s (%s)", c.Summary, Version)
		}
		fmt.Fprintf(w, "  %-11s %s\n", c.Name, summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "First time here? Run 'tartarus guide' or 'tartarus explain <RULE_ID>'.")
	fmt.Fprintln(w, "Flags may appear either before or after positional arguments.")
	fmt.Fprintln(w, "Run 'tartarus help <command>' or 'tartarus <command> --help' for command flags.")
}

func printUsage(sub string) {
	printUsageTo(os.Stdout, sub)
}

func buildHelpJSON() helpJSON {
	cmds := make([]cliCommandDoc, len(cliCommands))
	copy(cmds, cliCommands)
	return helpJSON{
		SchemaVersion: 1,
		Commands:      cmds,
	}
}

func cmdHelp(args []string) int {
	asJSON := false
	var pos []string
	for _, a := range args {
		switch a {
		case "--json", "-json":
			asJSON = true
		case "-h", "--help":
			printUsage("help")
			return 0
		default:
			if strings.HasPrefix(a, "-") && a != "-" {
				fmt.Fprintf(os.Stderr, "unknown flag %q\n%s\n", a, commandUsageText("help"))
				return 2
			}
			pos = append(pos, a)
		}
	}
	if len(pos) > 1 {
		fmt.Fprintf(os.Stderr, "unexpected arguments %q\n%s\n", pos[1:], commandUsageText("help"))
		return 2
	}
	topic := ""
	if len(pos) == 1 {
		topic = pos[0]
	}
	if !asJSON {
		printUsage(topic)
		return 0
	}
	enc := newJSONOut()
	enc.SetIndent("", "  ")
	if topic != "" {
		c, ok := lookupCLICommand(topic)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown command %q (run 'tartarus help --json' for all commands)\n", topic)
			return 2
		}
		if err := enc.Encode(c); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		return 0
	}
	if err := enc.Encode(buildHelpJSON()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

const (
	skillCommandsBeginMarker = "<!-- BEGIN GENERATED: skill-commands (source: tartarus help --json; generator: scripts/gen-skill-commands.sh; do not edit) -->"
	skillCommandsEndMarker   = "<!-- END GENERATED: skill-commands -->"
)

// renderSkillCommandsFromJSON renders the markdown block placed inside
// skills/tartarus/SKILL.md from raw `tartarus help --json` output.
func renderSkillCommandsFromJSON(raw []byte) (string, error) {
	var payload helpJSON
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("parse help --json: %w", err)
	}
	if payload.SchemaVersion != 1 || len(payload.Commands) == 0 {
		return "", fmt.Errorf("unexpected help --json payload (schema_version=%d, commands=%d)", payload.SchemaVersion, len(payload.Commands))
	}
	canon, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)

	var b bytes.Buffer
	fmt.Fprintf(&b, "<!-- source-sha256: %s -->\n\n", hex.EncodeToString(sum[:]))
	fmt.Fprintf(&b, "Generated from `tartarus help --json` (%d commands). Run `tartarus help <command>` for detailed usage or `scripts/gen-skill-commands.sh` after changing CLI commands or flags.\n\n", len(payload.Commands))
	fmt.Fprintln(&b, "| Command | Summary | Usage |")
	fmt.Fprintln(&b, "| :--- | :--- | :--- |")
	for _, c := range payload.Commands {
		var forms []string
		for _, u := range c.Usage {
			forms = append(forms, "`"+diag.EscapeMDCell(u)+"`")
		}
		usageCell := strings.Join(forms, "<br>")
		if c.Note != "" {
			usageCell += "<br>_" + diag.EscapeMDCell(c.Note) + "_"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", diag.EscapeMDCell(c.Name), diag.EscapeMDCell(c.Summary), usageCell)
	}
	return b.String(), nil
}
