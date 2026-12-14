package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"text/scanner"
)

// SanitizerNames distinguishes an absent list from an explicit JSON null.
type SanitizerNames []string

func (names *SanitizerNames) UnmarshalJSON(data []byte) error {
	var values []string
	if err := json.Unmarshal(data, &values); err != nil || values == nil {
		return fmt.Errorf("taint_sanitizers must be an array of function names")
	}
	*names = values
	return nil
}

func (m *Manifest) validateSanitizers(dir string, host bool) error {
	if len(m.TaintSanitizers) == 0 {
		return nil
	}
	seen := map[string]bool{}
	for i, name := range m.TaintSanitizers {
		if i >= 64 || !isCIdentifier(name) || seen[name] {
			return fmt.Errorf("taint_sanitizers[%d] %q: expected up to 64 unique C identifiers", i, name)
		}
		seen[name] = true
	}
	// The host checks declarations before locking. Sandbox mounts use remapped
	// dependency paths and the runner verifies the host's header and manifest hashes.
	if !host {
		return nil
	}
	declared := map[string]bool{}
	readHeader := func(base, header string) error {
		if header == "" {
			return nil
		}
		if err := validateRelPath(base, header); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(base, header))
		if err != nil {
			return err
		}
		collectPrototypes(data, declared)
		return nil
	}
	if err := readHeader(dir, m.Header); err != nil {
		return err
	}
	// Read only direct dependency metadata. Recursing into LoadManifest here
	// would bypass ResolveDeps' cycle guard.
	for _, rel := range m.Deps {
		if filepath.IsAbs(rel) {
			return fmt.Errorf("dep path %q must be relative", rel)
		}
		base := filepath.Join(dir, rel)
		raw, err := os.ReadFile(filepath.Join(base, ManifestFilename))
		if err != nil {
			return err
		}
		var dep struct{ Header string }
		if err := json.Unmarshal(raw, &dep); err != nil {
			return err
		}
		if err := readHeader(base, dep.Header); err != nil {
			return err
		}
	}
	for i, name := range m.TaintSanitizers {
		if !declared[name] {
			return fmt.Errorf("taint_sanitizers[%d] %q is not a function declared in the slice or dependency headers", i, name)
		}
	}
	return nil
}

// Recognize ordinary public C prototypes at file scope. Ignore comments,
// literals, directives, typedefs, initializers and calls inside bodies.
func collectPrototypes(data []byte, declared map[string]bool) {
	var s scanner.Scanner
	// Splice continued lines before dropping preprocessor directives.
	data = bytes.ReplaceAll(data, []byte("\\\r\n"), nil)
	data = bytes.ReplaceAll(data, []byte("\\\n"), nil)
	s.Init(bytes.NewReader(data))
	s.Mode = scanner.ScanIdents | scanner.ScanStrings | scanner.ScanChars | scanner.ScanComments | scanner.SkipComments
	s.Error = func(*scanner.Scanner, string) {}
	var tokens []string
	depth, skipLine := 0, 0
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		if tok == '#' {
			skipLine = s.Line
		}
		if s.Line == skipLine {
			continue
		}
		if tok == '{' {
			depth++
			tokens = nil
			continue
		}
		if tok == '}' {
			depth--
			tokens = nil
			continue
		}
		if depth != 0 {
			continue
		}
		if tok != ';' {
			tokens = append(tokens, s.TokenText())
			continue
		}
		for i, t := range tokens {
			if t == "typedef" || t == "=" || t == "[" {
				break
			}
			if t == "(" {
				if i >= 2 && isCIdentifier(tokens[i-1]) && tokens[len(tokens)-1] == ")" {
					declared[tokens[i-1]] = true
				}
				break
			}
		}
		tokens = nil
	}
}
