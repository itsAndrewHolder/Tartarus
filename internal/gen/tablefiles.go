package gen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// TableKind is the `tartarus gen` subcommand that renders a table data file.
const TableKind = "table"

// TableCommand is the canonical command recorded in a slice's generated
// entry; `gen check` replays it to byte-diff the committed outputs.
func TableCommand(specRel, outRel string) string {
	return "tartarus gen table --spec " + shellQuoteToken(specRel) + " --out " + shellQuoteToken(outRel)
}

// ParseTableArgs reads the --spec and --out flags of a recorded `gen table`
// command (the tokens after "table").
func ParseTableArgs(args []string) (specRel, outRel string, err error) {
	outRel = "."
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--spec", "--out":
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("%w: %s needs a value", ErrUsage, args[i])
			}
			if args[i] == "--spec" {
				specRel = args[i+1]
			} else {
				outRel = args[i+1]
			}
			i++
		default:
			return "", "", fmt.Errorf("%w: unexpected gen table argument %q", ErrUsage, args[i])
		}
	}
	if strings.TrimSpace(specRel) == "" {
		return "", "", fmt.Errorf("%w: gen table needs --spec <file.json>", ErrUsage)
	}
	return specRel, outRel, nil
}

// LoadTableSpec reads a table data file (JSON) from inside sliceDir.
func LoadTableSpec(sliceDir, specRel string) (TableSpec, error) {
	var spec TableSpec
	rel, err := validateTablePath(specRel, "table spec")
	if err != nil {
		return spec, err
	}
	raw, err := os.ReadFile(filepath.Join(sliceDir, filepath.FromSlash(rel)))
	if err != nil {
		return spec, err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return spec, fmt.Errorf("%w: table spec %s: %v", ErrUsage, rel, err)
	}
	return spec, nil
}

// RenderTableFiles renders the table at specRel (relative to sliceDir) into
// complete files under outRel: stamp line, generator banner and the recorded
// command, then the body, exactly as `gen container` wraps its outputs. View
// templates are read from sliceDir, so every expansion stays slice-local, and
// a view's output path is relative to sliceDir, not to outRel. m
// supplies the stamp metadata and may be nil.
func RenderTableFiles(sliceDir, specRel, outRel string, m *contract.Manifest) ([]RenderedFile, string, error) {
	outRel, err := validateRelSubdir(outRel)
	if err != nil {
		return nil, "", err
	}
	spec, err := LoadTableSpec(sliceDir, specRel)
	if err != nil {
		return nil, "", err
	}
	raw, err := RenderTable(spec, func(rel string) ([]byte, error) {
		return os.ReadFile(filepath.Join(sliceDir, filepath.FromSlash(rel)))
	})
	if err != nil {
		return nil, "", err
	}
	env, mem, compliance, reason, ver := "freestanding", "no_alloc", contract.CompliancePortable, "", version.Number
	if m != nil {
		if m.Env != "" {
			env = m.Env
		}
		if m.Memory != "" {
			mem = m.Memory
		}
		compliance, reason = m.EffectiveCompliance(), m.ComplianceReason
		if v := strings.TrimPrefix(strings.TrimSpace(m.TartarusVersion), "v"); v != "" {
			ver = v
		}
	}
	cmd := TableCommand(filepath.ToSlash(filepath.Clean(specRel)), outRel)
	head := contract.StampLineV2(ver, env, mem, compliance, reason) + "\n" +
		fmt.Sprintf("%sv%s - DO NOT EDIT. */", BannerPrefix, sanitizeBannerComment(version.Number)) + "\n" +
		formatCommandBanner(cmd) + "\n\n"
	out := make([]RenderedFile, 0, len(raw))
	for i, f := range raw {
		rel := filepath.ToSlash(filepath.Clean(f.RelPath))
		if i < 2 && outRel != "." { // <name>.h and <name>.c go under --out; views name their own path
			rel = filepath.ToSlash(filepath.Join(outRel, rel))
		}
		content := head + f.Body
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		if err := CheckNoFunctionLikeMacros(rel, content); err != nil {
			return nil, "", err
		}
		out = append(out, RenderedFile{RelPath: rel, Content: content})
	}
	return out, cmd, nil
}

// TableResult summarizes a `tartarus gen table` run.
type TableResult struct {
	Status       string                 `json:"status"`
	Command      string                 `json:"command"`
	Files        []string               `json:"files"`
	StaticChecks []contract.StaticCheck `json:"static_checks"`
	Next         string                 `json:"next"`
}

// GenerateTable renders the table and writes its files into sliceDir. An
// existing file without the generator banner is a hand-written file and is
// only replaced with force.
func GenerateTable(sliceDir, specRel, outRel string, force bool) (*TableResult, error) {
	m, _ := contract.LoadManifest(sliceDir)
	files, cmd, err := RenderTableFiles(sliceDir, specRel, outRel, m)
	if err != nil {
		return nil, err
	}
	spec, err := LoadTableSpec(sliceDir, specRel)
	if err != nil {
		return nil, err
	}
	checks, err := TableStaticChecks(spec)
	if err != nil {
		return nil, err
	}
	res := &TableResult{Status: "pass", Command: cmd, StaticChecks: checks}
	for _, f := range files {
		p := filepath.Join(sliceDir, filepath.FromSlash(f.RelPath))
		if old, rerr := os.ReadFile(p); rerr == nil && !force && !strings.Contains(string(old), BannerPrefix) {
			return nil, fmt.Errorf("%w: %s is not a tartarus gen output (use --force to overwrite)", ErrHandEdited, f.RelPath)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		if err := writeFileAtomic(p, []byte(f.Content), 0o644); err != nil {
			return nil, err
		}
		res.Files = append(res.Files, f.RelPath)
	}
	res.Next = "record a generated entry {tool: \"" + ToolName + "\", command: <command>, inputs: [spec and views], outputs: <files>} " +
		"and append static_checks to tartarus.json, then `tartarus amend` the slice; `tartarus gen check` replays the command"
	return res, nil
}

// ImportXMacro converts an X-macro file into a table spec written to specPath
// and returns the byte-diffable note of every line it dropped, which is
// written next to the spec as <spec>.note.
func ImportXMacro(xmacroPath, specPath string, force bool) (string, error) {
	src, err := os.ReadFile(xmacroPath)
	if err != nil {
		return "", err
	}
	spec, note, err := TableFromXMacro(string(src))
	if err != nil {
		return "", err
	}
	body, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return "", err
	}
	notePath := strings.TrimSuffix(specPath, ".json") + ".note"
	for _, p := range []string{specPath, notePath} {
		if _, serr := os.Stat(p); serr == nil && !force {
			return "", fmt.Errorf("%w: %s exists (use --force to overwrite)", ErrUsage, p)
		}
	}
	if err := writeFileAtomic(specPath, append(body, '\n'), 0o644); err != nil {
		return "", err
	}
	if !strings.HasSuffix(note, "\n") {
		note += "\n"
	}
	if err := writeFileAtomic(notePath, []byte(note), 0o644); err != nil {
		return "", err
	}
	return note, nil
}
