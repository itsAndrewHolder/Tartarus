package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
)

// Per-lane literal substitution (CP 5.12a, GM obj-constants Q2/Q5). Tier 0
// keeps wide or unsigned constants as typed objects ('extern const t_u32 K;'
// plus a .c definition, or a block/file 'static const'). Open Watcom loads
// such an object from memory, so each lane's private copy of a slice replaces
// every use with the literal the object was initialised with, cast to the
// object's type. The locked tree is never edited.

// ConstDef is a const integer object with static storage and a literal
// initializer, as tartarus-lint --opencode-consts reports it.
type ConstDef struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Literal  string `json:"literal"`
	Internal bool   `json:"internal"`
	Begin    int    `json:"begin"`
	End      int    `json:"end"`
}

// ConstUse is one reference to a const integer object with static storage.
// Macro is set when the reference comes from a macro expansion, which the
// substitution cannot edit.
type ConstUse struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Internal bool   `json:"internal"`
	Macro    bool   `json:"macro"`
	Begin    int    `json:"begin"`
	End      int    `json:"end"`
}

// ConstReport is the parser's view of one file.
type ConstReport struct {
	Defs      []ConstDef `json:"defs"`
	Uses      []ConstUse `json:"uses"`
	AddrTaken []string   `json:"addr_taken"`
}

// ConstFile is one source file of a staged build: Key is unique across the
// build (tree index plus relative path), Body its current bytes.
type ConstFile struct {
	Key    string
	Body   []byte
	Report *ConstReport
}

// constObjectDef matches the start of an initialised const integer object
// ("const t_u32 K =", "static const unsigned long K ="): the cheap pre-filter
// before the parser runs. A miss only skips an optimisation, never a check.
var constObjectDef = regexp.MustCompile(`\bconst\s+(t_[ui](8|16|32)|unsigned|signed|int|long|short|char)\b[^;(){}]*=`)

// MayContainConstObjects reports whether a file may define a foldable typed
// constant (CP 5.12a).
func MayContainConstObjects(source []byte) bool {
	return constObjectDef.Match(source)
}

// ScanConstFiles runs tartarus-lint --opencode-consts once over paths with
// the given clang flags; each def and use names its main file.
func ScanConstFiles(ctx context.Context, paths []string, flags []string) (*ConstReport, error) {
	args := append([]string{"--opencode-consts"}, paths...)
	args = append(args, "--")
	args = append(args, flags...)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "tartarus-lint", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, lintError(fmt.Sprintf("scan typed constants in %v", paths), err, stderr.String())
	}
	var report ConstReport
	if err := json.Unmarshal(out, &report); err != nil {
		return nil, fmt.Errorf("read typed constants of %v: %w", paths, err)
	}
	return &report, nil
}

// Split returns the part of a multi-file report whose main file is path.
func (r *ConstReport) Split(path string) *ConstReport {
	out := &ConstReport{AddrTaken: r.AddrTaken}
	for _, d := range r.Defs {
		if d.File == path {
			out.Defs = append(out.Defs, d)
		}
	}
	for _, u := range r.Uses {
		if u.File == path {
			out.Uses = append(out.Uses, u)
		}
	}
	return out
}

// FoldConstants returns the files whose bytes change when every foldable use
// is replaced by "((<type>)<literal>)". An internal-linkage definition whose
// uses were all replaced is blanked (newlines kept, so line numbers and
// assertion site ordinals do not move); an external definition stays, since
// another translation unit may still link to it. A name defined twice with
// different values, or whose address is taken anywhere, is never folded.
func FoldConstants(files []ConstFile) (map[string][]byte, error) {
	type internalKey struct{ file, name string }
	external := make(map[string]*ConstDef)
	conflict := make(map[string]bool)
	internal := make(map[internalKey]*ConstDef)
	addr := make(map[string]bool)
	for _, f := range files {
		if f.Report == nil {
			continue
		}
		for _, name := range f.Report.AddrTaken {
			addr[name] = true
		}
		for i := range f.Report.Defs {
			d := &f.Report.Defs[i]
			if d.Begin < 0 || d.End > len(f.Body) || d.End <= d.Begin {
				return nil, fmt.Errorf("invalid constant definition range for %s in %s", d.Name, f.Key)
			}
			if d.Internal {
				internal[internalKey{f.Key, d.Name}] = d
				continue
			}
			if prev, ok := external[d.Name]; ok && (prev.Literal != d.Literal || prev.Type != d.Type) {
				conflict[d.Name] = true
			}
			external[d.Name] = d
		}
	}
	resolve := func(key string, u ConstUse) *ConstDef {
		if addr[u.Name] {
			return nil
		}
		if u.Internal {
			return internal[internalKey{key, u.Name}]
		}
		if conflict[u.Name] {
			return nil
		}
		return external[u.Name]
	}

	out := make(map[string][]byte)
	for _, f := range files {
		if f.Report == nil {
			continue
		}
		type span struct {
			begin, end int
			text       []byte
		}
		var spans []span
		kept := make(map[string]bool) // internal names with a use left unfolded
		for _, u := range f.Report.Uses {
			def := resolve(f.Key, u)
			if def == nil {
				continue
			}
			if u.Macro {
				kept[u.Name] = true
				continue
			}
			if u.Begin < 0 || u.End > len(f.Body) || u.End <= u.Begin || string(f.Body[u.Begin:u.End]) != u.Name {
				return nil, fmt.Errorf("invalid use range for %s in %s", u.Name, f.Key)
			}
			spans = append(spans, span{u.Begin, u.End, []byte("((" + def.Type + ")" + def.Literal + ")")})
		}
		for _, d := range f.Report.Defs {
			if !d.Internal || kept[d.Name] || addr[d.Name] {
				continue
			}
			blank := slices.Clone(f.Body[d.Begin:d.End])
			for i, c := range blank {
				if c != '\n' {
					blank[i] = ' '
				}
			}
			spans = append(spans, span{d.Begin, d.End, blank})
		}
		if len(spans) == 0 {
			continue
		}
		slices.SortFunc(spans, func(a, b span) int { return a.begin - b.begin })
		var buf bytes.Buffer
		offset := 0
		for _, s := range spans {
			if s.begin < offset {
				return nil, fmt.Errorf("overlapping constant substitutions in %s", f.Key)
			}
			buf.Write(f.Body[offset:s.begin])
			buf.Write(s.text)
			offset = s.end
		}
		buf.Write(f.Body[offset:])
		if !bytes.Equal(buf.Bytes(), f.Body) {
			out[f.Key] = buf.Bytes()
		}
	}
	return out, nil
}
