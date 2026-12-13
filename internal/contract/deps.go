package contract

import (
	"fmt"
	"os"
	"path/filepath"
)

// ResolvedDep represents a validated, topologically ordered slice dependency.
type ResolvedDep struct {
	Name     string
	Dir      string
	Manifest *Manifest
	Lock     *Lockfile
}

// DepLockError reports a missing or tampered dependency contract lock.
type DepLockError struct {
	DepName string
	RuleID  string
	Err     error
}

func (e *DepLockError) Error() string {
	return fmt.Sprintf("dependency %q lock check failed: %v", e.DepName, e.Err)
}

func (e *DepLockError) Unwrap() error {
	return e.Err
}

func canonicalDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if realPath, err := filepath.EvalSymlinks(abs); err == nil {
		return realPath, nil
	}
	return abs, nil
}

// ResolveDeps recursively resolves m.Deps relative to sliceDir in topological order
// (dependencies before dependents), rejecting cycles and name collisions, then
// checks the tier firewall on every edge (*TierContagionError).
func ResolveDeps(sliceDir string, m *Manifest) ([]ResolvedDep, error) {
	if m == nil || len(m.Deps) == 0 {
		return nil, nil
	}
	rootCanon, err := canonicalDir(sliceDir)
	if err != nil {
		return nil, fmt.Errorf("resolve root slice dir: %w", err)
	}

	visiting := map[string]bool{rootCanon: true}
	visited := make(map[string]bool)
	byName := map[string]string{m.Name: rootCanon}
	manifests := map[string]*Manifest{rootCanon: m}
	var order []ResolvedDep
	var edges []depEdge
	seenEdge := make(map[[2]*Manifest]bool)
	addEdge := func(dir string, from, to *Manifest) {
		k := [2]*Manifest{from, to}
		if !seenEdge[k] {
			seenEdge[k] = true
			edges = append(edges, depEdge{from: from, to: to, fromDir: dir})
		}
	}

	var dfs func(parentDir string, parentM *Manifest) error
	dfs = func(parentDir string, parentM *Manifest) error {
		for _, relDep := range parentM.Deps {
			candDir := filepath.Join(parentDir, filepath.Clean(relDep))
			depCanon, err := canonicalDir(candDir)
			if err != nil {
				return fmt.Errorf("resolve dep %q: %w", relDep, err)
			}
			if visiting[depCanon] {
				return fmt.Errorf("dependency cycle detected involving %q", relDep)
			}
			if visited[depCanon] {
				addEdge(parentDir, parentM, manifests[depCanon])
				continue
			}

			depM, err := LoadManifest(depCanon)
			if err != nil {
				return fmt.Errorf("load dep %q: %w", relDep, err)
			}
			addEdge(parentDir, parentM, depM)
			manifests[depCanon] = depM
			if prevDir, exists := byName[depM.Name]; exists && prevDir != depCanon {
				return fmt.Errorf("duplicate dependency name %q across %s and %s", depM.Name, prevDir, depCanon)
			}
			byName[depM.Name] = depCanon

			visiting[depCanon] = true
			if err := dfs(depCanon, depM); err != nil {
				return err
			}
			delete(visiting, depCanon)
			visited[depCanon] = true

			lf, lerr := LoadLock(depCanon)
			if lerr != nil && !os.IsNotExist(lerr) {
				return fmt.Errorf("load dep %q lock: %w", depM.Name, lerr)
			}
			order = append(order, ResolvedDep{
				Name:     depM.Name,
				Dir:      depCanon,
				Manifest: depM,
				Lock:     lf,
			})
		}
		return nil
	}

	if err := dfs(rootCanon, m); err != nil {
		return nil, err
	}
	for _, edge := range edges {
		if err := edge.from.checkHostDependency(edge.to); err != nil {
			return nil, err
		}
	}
	if bad := checkTierContagion(edges); len(bad) > 0 {
		return nil, &TierContagionError{Edges: bad}
	}
	return order, nil
}

// VerifyDepsLocked ensures every resolved dependency has a valid, up-to-date .tartarus-lock.json.
func VerifyDepsLocked(deps []ResolvedDep) error {
	for _, d := range deps {
		if d.Lock == nil {
			return &DepLockError{
				DepName: d.Name,
				RuleID:  "T-L0-DEP-UNLOCKED",
				Err:     fmt.Errorf("missing %s in %s: run 'tartarus check --phase contract' on dependency first", LockFilename, d.Dir),
			}
		}
		if err := VerifyLock(d.Dir, d.Manifest); err != nil {
			ruleID := "T-L0-DEP-DRIFT"
			if dl, ok := err.(*DepLockError); ok {
				return dl
			}
			if os.IsNotExist(err) {
				ruleID = "T-L0-DEP-UNLOCKED"
			}
			return &DepLockError{
				DepName: d.Name,
				RuleID:  ruleID,
				Err:     err,
			}
		}
	}
	return nil
}

// VerifyMountedLock checks the root and every flattened read-only dependency
// mount. The host resolves and validates declared paths before flattening.
func VerifyMountedLock(dir string, m *Manifest) error {
	if len(m.Deps) == 0 && len(m.ResolvedDeps) == 0 {
		return VerifyLock(dir, m)
	}
	if len(m.Deps) == 0 || len(m.ResolvedDeps) == 0 {
		return fmt.Errorf("benchmark dependency mounts do not match the slice manifest")
	}
	locks := make(map[string]*Lockfile, len(m.ResolvedDeps))
	pins := make(map[string]string, len(m.ResolvedDeps))
	for _, dep := range m.ResolvedDeps {
		if _, exists := locks[dep.Name]; exists || dep.Name == m.Name {
			return fmt.Errorf("duplicate mounted slice %q", dep.Name)
		}
		lock, err := LoadLock(dep.Dir)
		if err != nil {
			return fmt.Errorf("read mounted dependency %q lock: %w", dep.Name, err)
		}
		locks[dep.Name] = lock
		pins[dep.Name] = lock.LockDigest
	}
	for _, dep := range m.ResolvedDeps {
		locked := locks[dep.Name].DepLocks
		if (len(locked) == 0) != (len(dep.Manifest.Deps) == 0) {
			return fmt.Errorf("mounted dependency %q lock does not match its manifest", dep.Name)
		}
		children := make(map[string]string, len(locked))
		for name := range locked {
			digest, exists := pins[name]
			if !exists || name == dep.Name {
				return fmt.Errorf("mounted dependency %q has an invalid lock pin for %q", dep.Name, name)
			}
			children[name] = digest
		}
		if err := verifyLock(dep.Dir, dep.Manifest, children); err != nil {
			return fmt.Errorf("verify mounted dependency %q lock: %w", dep.Name, err)
		}
	}
	return verifyLock(dir, m, pins)
}

// UsesSync reports whether a build of m calls t_mutex_* and so links the
// lane's sync backend: m is concurrent or any resolved dependency is (CP
// 7.18: a pure slice such as t_spill may depend on a concurrent one such as
// t_page_policy). deps is the transitive list ResolveDeps returns.
func UsesSync(m *Manifest, deps []ResolvedDep) bool {
	if m == nil {
		return false
	}
	if m.Concurrency == "concurrent" {
		return true
	}
	for _, d := range deps {
		if d.Manifest != nil && d.Manifest.Concurrency == "concurrent" {
			return true
		}
	}
	return false
}
