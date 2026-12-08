package gates

import (
	"context"
	"fmt"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/export"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

// InlineScan runs the clang AST dump over the sources of a slice and its
// mounted dependencies and returns their @tartarus-inline definitions
// (tartarus-runner inline-scan, CP 5.11). The compiler is the x86_64-clang
// lane's toolchain and the flags are the slice's own standard and includes.
func InlineScan(ctx context.Context, sliceDir string, m *contract.Manifest) ([]export.InlineFunc, error) {
	lane, ok := lanes.Get(lanes.LaneX8664Clang)
	if !ok {
		return nil, fmt.Errorf("lane %s missing from the registry", lanes.LaneX8664Clang)
	}
	slices := append([]contract.ResolvedDep{{Name: m.Name, Dir: sliceDir, Manifest: m}}, m.ResolvedDeps...)
	var out []export.InlineFunc
	for _, s := range slices {
		args := append(cStdArgs(s.Manifest), cIncludeRuntimeArgsForLane(s.Dir, s.Manifest, lanes.LaneX8664Clang)...)
		funcs, err := export.ScanInlineAST(ctx, lane.Toolchain, args, s.Name, s.Dir, s.Manifest.AllSources())
		if err != nil {
			return nil, err
		}
		out = append(out, funcs...)
	}
	if out == nil {
		out = []export.InlineFunc{}
	}
	return out, nil
}
