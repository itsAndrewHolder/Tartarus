package contract

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ExecOracleNormalizers is the closed set of output normalizers an exec_oracle
// may name (CP 4.11). Both streams are normalized before they are compared, so
// the set is closed: an unknown name would silently compare unnormalized bytes.
var ExecOracleNormalizers = []string{"strip_ansi", "sort_lines", "mask_paths"}

// ExecOracle declares an executable-level differential oracle (CP 4.11, Q8
// extended from the upstream test command to whole-program differential
// checks). Both commands run inside the sandbox over every case directory under
// CorpusDir; stdout, stderr and exit status must agree after normalization.
// Each case directory holds a regular `args` file (the argv tail) plus optional
// `stdin` and input files.
type ExecOracle struct {
	ReferenceCmd string   `json:"reference_cmd"`
	CandidateCmd string   `json:"candidate_cmd"`
	CorpusDir    string   `json:"corpus_dir"`
	Normalize    []string `json:"normalize,omitempty"`
}

// ValidExecOracleNormalizer reports whether name is one of ExecOracleNormalizers.
func ValidExecOracleNormalizer(name string) bool {
	return containsString(ExecOracleNormalizers, name)
}

// validateExecOracle enforces the Layer 0 contract for a manifest exec_oracle
// (CP 4.11): both commands must be non-empty one-line strings, corpus_dir must
// be a relative directory inside the slice, every normalizer must be known and
// unique, and the corpus must be a valid case tree whose files the lock can pin.
func validateExecOracle(sliceDir string, eo *ExecOracle) error {
	if eo == nil {
		return nil
	}
	for _, cmd := range []struct {
		name  string
		value string
	}{
		{"reference_cmd", eo.ReferenceCmd},
		{"candidate_cmd", eo.CandidateCmd},
	} {
		if strings.TrimSpace(cmd.value) == "" {
			return fmt.Errorf("exec_oracle.%s is required", cmd.name)
		}
		if strings.ContainsAny(cmd.value, "\x00\r\n") {
			return fmt.Errorf("exec_oracle.%s contains a NUL, CR, or LF byte", cmd.name)
		}
	}
	if strings.TrimSpace(eo.CorpusDir) == "" {
		return fmt.Errorf("exec_oracle.corpus_dir is required")
	}
	if err := validateExecOracleCorpusDir(sliceDir, eo.CorpusDir); err != nil {
		return err
	}
	seen := make(map[string]bool, len(eo.Normalize))
	for i, n := range eo.Normalize {
		if !ValidExecOracleNormalizer(n) {
			return fmt.Errorf("exec_oracle.normalize[%d]: %q is not a normalizer (one of %s)", i, n, strings.Join(ExecOracleNormalizers, ", "))
		}
		if seen[n] {
			return fmt.Errorf("exec_oracle.normalize[%d]: duplicate normalizer %q", i, n)
		}
		seen[n] = true
	}
	// The corpus is part of the contract, so it must be a well-formed case tree
	// before any lock is taken: at least one case subdirectory, none of them
	// reachable through a symlink.
	if _, err := ExecOracleCorpusFiles(sliceDir, &Manifest{ExecOracle: eo}); err != nil {
		return err
	}
	return nil
}

// validateExecOracleCorpusDir verifies corpusDir is a real (non-symlink)
// subdirectory strictly inside sliceDir (never "." or escaping via ".." or symlinks).
func validateExecOracleCorpusDir(sliceDir, corpusDir string) error {
	trimmed := strings.TrimSpace(corpusDir)
	if trimmed == "" {
		return fmt.Errorf("exec_oracle.corpus_dir is required")
	}
	if filepath.IsAbs(trimmed) {
		return fmt.Errorf("exec_oracle.corpus_dir %q must be a relative path inside the slice", corpusDir)
	}
	clean := filepath.Clean(filepath.FromSlash(trimmed))
	if clean == "." || clean == string(filepath.Separator) {
		return fmt.Errorf("exec_oracle.corpus_dir must name a subdirectory of the slice, not the slice root")
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("exec_oracle.corpus_dir %q escapes slice directory", corpusDir)
	}
	absSlice, err := filepath.Abs(sliceDir)
	if err != nil {
		return fmt.Errorf("exec_oracle.corpus_dir: resolve slice dir: %w", err)
	}
	corpusRoot := filepath.Join(absSlice, clean)
	if corpusRoot == absSlice || !strings.HasPrefix(corpusRoot, absSlice+string(filepath.Separator)) {
		return fmt.Errorf("exec_oracle.corpus_dir %q escapes slice directory", corpusDir)
	}
	info, err := os.Lstat(corpusRoot)
	if err != nil {
		return fmt.Errorf("exec_oracle.corpus_dir %q: %w", corpusDir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("exec_oracle.corpus_dir %q: symlinks are not allowed", corpusDir)
	}
	if !info.IsDir() {
		return fmt.Errorf("exec_oracle.corpus_dir %q is not a directory", corpusDir)
	}
	realSlice, err := filepath.EvalSymlinks(absSlice)
	if err == nil {
		realCorpus, rerr := filepath.EvalSymlinks(corpusRoot)
		if rerr != nil {
			return fmt.Errorf("exec_oracle.corpus_dir %q: %w", corpusDir, rerr)
		}
		if realCorpus == realSlice || !strings.HasPrefix(realCorpus, realSlice+string(filepath.Separator)) {
			return fmt.Errorf("exec_oracle.corpus_dir %q resolves outside the slice directory", corpusDir)
		}
	}
	return nil
}

// ExecOracleCorpusFiles returns every exec_oracle corpus file as a sorted,
// slash-separated path relative to sliceDir (CP 4.11). The walk is deliberately
// strict: corpus_dir itself must be a real subdirectory inside sliceDir; symlinks,
// dot-prefixed entries, stray root files, FIFOs, sockets, and devices are rejected.
// A nil manifest, or one without an exec_oracle, yields (nil, nil).
func ExecOracleCorpusFiles(sliceDir string, m *Manifest) ([]string, error) {
	if m == nil || m.ExecOracle == nil {
		return nil, nil
	}
	if err := validateExecOracleCorpusDir(sliceDir, m.ExecOracle.CorpusDir); err != nil {
		return nil, err
	}
	corpusRoot := filepath.Join(sliceDir, filepath.Clean(filepath.FromSlash(m.ExecOracle.CorpusDir)))
	entries, err := os.ReadDir(corpusRoot)
	if err != nil {
		return nil, fmt.Errorf("exec_oracle corpus_dir %q: %w", m.ExecOracle.CorpusDir, err)
	}
	cases := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			return nil, fmt.Errorf("exec_oracle corpus %s: dot-prefixed entries are not allowed under corpus_dir", e.Name())
		}
		full := filepath.Join(corpusRoot, e.Name())
		info, err := os.Lstat(full)
		if err != nil {
			return nil, fmt.Errorf("exec_oracle corpus %s: %w", e.Name(), err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("exec_oracle corpus %s: symlinks are not allowed under corpus_dir", e.Name())
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("exec_oracle corpus %s: only case directories are allowed at the corpus root", e.Name())
		}
		cases++
		args := filepath.Join(full, "args")
		argsInfo, err := os.Lstat(args)
		if err != nil {
			return nil, fmt.Errorf("exec_oracle case %s: requires a regular 'args' file: %w", e.Name(), err)
		}
		if !argsInfo.Mode().IsRegular() {
			return nil, fmt.Errorf("exec_oracle case %s: 'args' must be a regular file", e.Name())
		}
	}
	if cases == 0 {
		return nil, fmt.Errorf("exec_oracle corpus_dir %q requires at least one case subdirectory with an 'args' file", m.ExecOracle.CorpusDir)
	}
	var files []string
	err = filepath.WalkDir(corpusRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != corpusRoot && strings.HasPrefix(d.Name(), ".") {
			return fmt.Errorf("exec_oracle corpus %s: dot-prefixed entries are not allowed under corpus_dir", corpusRel(sliceDir, path))
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("exec_oracle corpus %s: symlinks are not allowed under corpus_dir", corpusRel(sliceDir, path))
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("exec_oracle corpus %s: only regular files are allowed under corpus_dir", corpusRel(sliceDir, path))
		}
		files = append(files, corpusRel(sliceDir, path))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// execOracleCorpusHashes pins every exec_oracle corpus file beside the digest,
// keyed by slice-relative path (CP 4.11), so editing, adding or removing a case
// after the contract lock names the file.
func execOracleCorpusHashes(sliceDir string, m *Manifest) (map[string]string, error) {
	files, err := ExecOracleCorpusFiles(sliceDir, m)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(files))
	for _, rel := range files {
		sum, err := FileSHA256(sliceDir, rel)
		if err != nil {
			return nil, fmt.Errorf("hash exec_oracle corpus file %s: %w", rel, err)
		}
		out[rel] = sum
	}
	return out, nil
}

// corpusRel renders an absolute corpus path as a clean, slash-separated path
// relative to sliceDir. It only falls back to the raw path when Rel fails,
// which cannot happen for a path WalkDir produced beneath sliceDir.
func corpusRel(sliceDir, path string) string {
	rel, err := filepath.Rel(sliceDir, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(filepath.Clean(rel))
}
