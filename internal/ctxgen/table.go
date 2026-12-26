// Package ctxgen writes the context switch (CP 9.14, assembly ruling A2) from
// arch/abi/conventions.json: core/t_ctx/t_ctx.<arch>.{S,asm}, one file for
// each calling convention, and the probes of testdata/ctx_clobber, which fill
// every register of the same rows with a pattern, switch, and look. A row that
// one side has and the other does not cannot happen: both come from here.
package ctxgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/arch"
)

//go:generate go run ./gen

// TablePath is the repository-relative path of the convention table.
const TablePath = "arch/abi/conventions.json"

// The assembly functions of core/t_ctx, and the C function a new context
// starts in.
const (
	SwapSymbol  = "t_ctx_swap"
	FrameSymbol = "t_ctx_frame"
	EnterSymbol = "t_ctx_enter"
)

// Table is arch/abi/conventions.json.
type Table struct {
	Schema      int          `json:"schema"`
	Doc         string       `json:"doc"`
	Slice       string       `json:"slice"`
	Fixture     string       `json:"fixture"`
	Reason      string       `json:"reason"`
	Formats     []Format     `json:"formats"`
	Conventions []Convention `json:"conventions"`
}

// Format is an object format: how a file names a function and ends.
type Format struct {
	Name     string   `json:"name"`
	Suffix   string   `json:"suffix"`
	Symbol   string   `json:"symbol"`
	Label    string   `json:"label"`
	Global   string   `json:"global"`
	Function []string `json:"function,omitempty"`
	End      []string `json:"end,omitempty"`
}

// Convention is one calling convention.
type Convention struct {
	Name         string    `json:"name"`
	Arch         string    `json:"arch"` // the asm_arch token of the lanes that use it
	Format       string    `json:"format"`
	Source       string    `json:"source"`
	PointerBytes int       `json:"pointer_bytes"`
	Args         []string  `json:"args"`      // where the first two pointers are
	Result       string    `json:"result"`    // where a t_bool is returned
	Scratch      []string  `json:"scratch"`   // the called function's in a call of two pointers
	Saved        []string  `json:"saved"`     // the caller's, beside the stack pointer
	Control      []Control `json:"control"`   // control words that are the caller's too
	Untouched    []string  `json:"untouched"` // the system's: the switch never writes them
	Stack        Stack     `json:"stack"`

	format Format
}

// Control is a control word: the instructions that store and load it, the bits
// that are kept, and two values that differ in them.
type Control struct {
	Name     string    `json:"name"`
	Bytes    int       `json:"bytes"`
	Store    string    `json:"store"`
	Load     string    `json:"load"`
	Keep     uint32    `json:"keep"`
	Patterns [2]uint32 `json:"patterns"`
	Why      string    `json:"why"`
}

// Stack is what a convention asks of a stack.
type Stack struct {
	Align       int    `json:"align"`
	AtEntry     int    `json:"at_entry,omitempty"`     // the stack pointer modulo Align when a function begins
	RedZone     int    `json:"red_zone,omitempty"`     // bytes below the stack pointer that no call keeps
	Bias        int    `json:"bias,omitempty"`         // added to the stack pointer to get the address
	FrameMin    int    `json:"frame_min,omitempty"`    // the smallest frame of a function that calls
	WindowBytes int    `json:"window_bytes,omitempty"` // register window save area at the stack pointer
	Windows     int    `json:"windows,omitempty"`      // windows to push out one by one; 0: flushw does it
	LimitWord   string `json:"limit_word,omitempty"`   // the runtime's word with the lowest address of the stack
	DataGroup   string `json:"data_group,omitempty"`   // the segment group that every stack must lie in
}

// Parse reads and checks a convention table.
func Parse(raw []byte) (*Table, error) {
	var t Table
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("ctxgen: %w", err)
	}
	if t.Schema != 1 || t.Slice == "" || t.Fixture == "" || t.Reason == "" || len(t.Conventions) == 0 {
		return nil, fmt.Errorf("ctxgen: want schema 1, a slice, a fixture, a reason and conventions")
	}
	seen := map[string]bool{}
	for i := range t.Conventions {
		c := &t.Conventions[i]
		at := slices.IndexFunc(t.Formats, func(f Format) bool { return f.Name == c.Format })
		if at < 0 {
			return nil, fmt.Errorf("ctxgen: %s: no object format %q", c.Name, c.Format)
		}
		c.format = t.Formats[at]
		if err := c.check(); err != nil {
			return nil, fmt.Errorf("ctxgen: %s: %w", c.Name, err)
		}
		if seen[c.Arch] {
			return nil, fmt.Errorf("ctxgen: two conventions for %s", c.Arch)
		}
		seen[c.Arch] = true
	}
	return &t, nil
}

func (c *Convention) check() error {
	if emitters[c.Arch] == nil {
		return fmt.Errorf("no emitter for arch %q", c.Arch)
	}
	if c.Source == "" || c.Result == "" || len(c.Args) != 2 || len(c.Saved) == 0 || len(c.Scratch) == 0 || len(c.Untouched) == 0 {
		return fmt.Errorf("source, result, two args, saved, scratch and untouched are all needed")
	}
	if c.PointerBytes != 4 && c.PointerBytes != 8 {
		return fmt.Errorf("pointer_bytes %d", c.PointerBytes)
	}
	if a := c.Stack.Align; a < 2 || a&(a-1) != 0 || c.Stack.AtEntry%c.PointerBytes != 0 || c.Stack.AtEntry >= a {
		return fmt.Errorf("stack align %d, at entry %d", a, c.Stack.AtEntry)
	}
	owner := map[string]string{}
	for name, regs := range map[string][]string{"scratch": c.Scratch, "saved": c.Saved, "untouched": c.Untouched} {
		for _, r := range regs {
			if prev, dup := owner[r]; dup {
				return fmt.Errorf("%s is %s and %s", r, prev, name)
			}
			owner[r] = name
		}
	}
	for _, w := range c.Control {
		a, b := w.Patterns[0]&w.Keep, w.Patterns[1]&w.Keep
		if w.Store == "" || w.Load == "" || w.Why == "" || w.Keep == 0 || a^b != w.Keep {
			return fmt.Errorf("control word %s: store, load, why and two patterns that differ in every kept bit", w.Name)
		}
	}
	return nil
}

// Load reads the table built into Tartarus.
func Load() (*Table, error) { return Parse(arch.ConventionsJSON) }

// LoadFromRepo reads the table of a repository.
func LoadFromRepo(root string) (*Table, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(TablePath)))
	if err != nil {
		return nil, fmt.Errorf("ctxgen: %w", err)
	}
	return Parse(raw)
}

// file is the name of a generated file of the convention.
func (c *Convention) file(dir, stem string) string {
	return path.Join(dir, stem+"."+c.Arch+c.format.Suffix)
}

// SwitchPath is the convention's file of the slice.
func (t *Table) SwitchPath(c *Convention) string { return c.file(t.Slice, "t_ctx") }

// ProbePath is the convention's file of the fixture.
func (t *Table) ProbePath(c *Convention) string { return c.file(t.Fixture, "ctx_probe") }

// Generate renders every file that the table owns, by repository path.
func Generate(root string) (map[string][]byte, error) {
	t, err := LoadFromRepo(root)
	if err != nil {
		return nil, err
	}
	return t.GenerateAll(), nil
}

// GenerateAll renders the switch and the probes of every convention.
func (t *Table) GenerateAll() map[string][]byte {
	out := map[string][]byte{}
	for i := range t.Conventions {
		c := &t.Conventions[i]
		out[t.SwitchPath(c)] = t.EmitSwitch(c, "")
		out[t.ProbePath(c)] = t.EmitProbe(c)
	}
	return out
}

// Rows are what a switch of the convention has to carry over and a probe can
// see is lost: the saved registers, the control words and the stack limit.
// SPARC's saved registers are not among them, because a switch that loses one
// of those does not come back: Derailing has them.
func (c *Convention) Rows() []string {
	var rows []string
	if c.Stack.WindowBytes == 0 {
		rows = append(rows, c.Saved...)
	}
	for _, w := range c.Control {
		rows = append(rows, w.Name)
	}
	if c.Stack.LimitWord != "" {
		rows = append(rows, LimitRow)
	}
	return rows
}

// The rows that are no register.
const (
	LimitRow   = "limit"
	StackRow   = "stack pointer"
	WindowsRow = "windows"
	AlignRow   = "alignment"
	StartRow   = "control words of a new context"
)

// Derailing are the rows whose loss no probe can report: the program then runs
// on a wrong stack, or the loss is there before the first probe.
func (c *Convention) Derailing() []string {
	rows := []string{StackRow}
	if c.Stack.WindowBytes != 0 {
		rows = append(rows, append(slices.Clone(c.Saved), WindowsRow)...)
	}
	return append(rows, AlignRow, StartRow)
}

// Shared are the rows that are a word of the program and no register: threads
// have one between them, so a look beside another thread cannot judge it.
func (c *Convention) Shared() uint32 {
	if i := slices.Index(c.Rows(), LimitRow); i >= 0 {
		return 1 << i
	}
	return 0
}

// Lookup returns the convention of an arch token.
func (t *Table) Lookup(archToken string) *Convention {
	for i := range t.Conventions {
		if t.Conventions[i].Arch == archToken {
			return &t.Conventions[i]
		}
	}
	return nil
}

// LimitWord is the runtime's word with the lowest address of the running stack
// in the convention of an arch token, or "" where there is none.
func LimitWord(archToken string) string {
	t, err := Load()
	if err != nil {
		return ""
	}
	if c := t.Lookup(archToken); c != nil {
		return c.Stack.LimitWord
	}
	return ""
}

// comment wraps a header text for the format.
func (f Format) comment(lines ...string) []string {
	if f.Name == "omf" {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = strings.TrimRight("; "+l, " ")
		}
		return out
	}
	out := []string{"/*"}
	for _, l := range lines {
		out = append(out, strings.TrimRight(" * "+l, " "))
	}
	return append(out, " */")
}
