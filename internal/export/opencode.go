package export

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

func (opts Options) readSource(dir, name, file string) ([]byte, error) {
	if lowered, ok := opts.assertSources[filepath.ToSlash(filepath.Join(name, file))]; ok {
		return lowered, nil
	}
	return os.ReadFile(filepath.Join(dir, filepath.Clean(file)))
}

// openCodeAssertions requests the sandbox overlay only for exports containing
// potential assertion sites. Lock verification uses the original inputs.
func (opts *Options) openCodeAssertions(m *contract.Manifest, deps []contract.ResolvedDep) error {
	if m.EffectiveCompliance() != contract.CompliancePortable {
		return nil
	}
	slices := append([]contract.ResolvedDep{{Name: m.Name, Dir: opts.SliceDir, Manifest: m}}, deps...)
	for _, slice := range slices {
		files := append([]string{slice.Manifest.Header}, slice.Manifest.AllSources()...)
		for _, file := range files {
			body, err := os.ReadFile(filepath.Join(slice.Dir, file))
			if err != nil {
				return err
			}
			if opencode.MayContainAssertions(body) {
				if opts.OpenCode == nil {
					return errors.New("assertion open-coding requires a Tartarus build sandbox")
				}
				opts.assertSources, err = opts.OpenCode()
				return err
			}
		}
	}
	return nil
}
