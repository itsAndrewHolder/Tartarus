package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

func TestGateCache(t *testing.T) {
	ctx := context.Background()
	newInput := func(t *testing.T) (CacheInput, string) {
		t.Helper()
		root := t.TempDir()
		path := filepath.Join(root, "unit.c")
		if err := os.WriteFile(path, []byte("int foo(void);"), 0o600); err != nil {
			t.Fatal(err)
		}
		m := &contract.Manifest{Compliance: contract.ComplianceC89LP64}
		input, err := NewCacheInput(root, m, "sha256:one", []string{"verify"}, map[string]string{"dep": "original"})
		if err != nil {
			t.Fatal(err)
		}
		return input, path
	}
	pass := func() VerifyCacheResponse {
		return VerifyCacheResponse{Report: diag.Report{
			Phase: diag.PhaseVerify, Status: diag.StatusPass,
			Gates: []diag.GateResult{{Name: "L1-gcc", Status: diag.StatusPass, DurationMs: 123}},
		}}
	}

	t.Run("key_changes", func(t *testing.T) {
		for name, mutate := range map[string]func(*testing.T, *CacheInput, string){
			"source": func(t *testing.T, in *CacheInput, path string) {
				if err := os.WriteFile(path, []byte("int bar(void);"), 0o600); err != nil {
					t.Fatal(err)
				}
				var err error
				in.Tree, err = CacheTreeDigest(filepath.Dir(path))
				if err != nil {
					t.Fatal(err)
				}
			},
			"dependency": func(_ *testing.T, in *CacheInput, _ string) {
				in.Dependencies["dep"] = "modified"
			},
			"flags": func(_ *testing.T, in *CacheInput, _ string) {
				in.Flags = append(in.Flags, "-DTEST")
			},
			"image": func(_ *testing.T, in *CacheInput, _ string) {
				in.Image = "sha256:two"
			},
			"compliance": func(t *testing.T, in *CacheInput, path string) {
				m := &contract.Manifest{Compliance: contract.ComplianceC23Strict}
				var err error
				*in, err = NewCacheInput(filepath.Dir(path), m, in.Image, in.Flags, in.Dependencies)
				if err != nil {
					t.Fatal(err)
				}
			},
			"lint_dialect": func(_ *testing.T, in *CacheInput, _ string) {
				in.LintDialect = "-std=c23"
			},
			"sdk": func(_ *testing.T, in *CacheInput, _ string) {
				in.SDK = "changed-sdk"
			},
			"clang_driver": func(_ *testing.T, in *CacheInput, _ string) {
				in.ClangDriver = "clang++-20"
			},
			"driver": func(_ *testing.T, in *CacheInput, _ string) {
				in.GCCDriver = "g++"
			},
			// CP 7.15a: each new field is part of the key.
			"host_binary": func(_ *testing.T, in *CacheInput, _ string) {
				in.HostBinary = "another-build"
			},
			"sandbox_cpus": func(_ *testing.T, in *CacheInput, _ string) {
				in.SandboxCPUs++
			},
			"sandbox_memory": func(_ *testing.T, in *CacheInput, _ string) {
				in.SandboxMemory += 1 << 30
			},
			"l5_jobs": func(_ *testing.T, in *CacheInput, _ string) {
				in.L5Jobs++
			},
			"island": func(_ *testing.T, in *CacheInput, _ string) {
				in.Island = "0-15"
			},
			"bench_cpu": func(_ *testing.T, in *CacheInput, _ string) {
				in.BenchCPU = 15
			},
			"sandbox_env": func(t *testing.T, in *CacheInput, path string) {
				t.Setenv(envcfg.SandboxCPUsEnv, "2")
				t.Setenv(envcfg.L5JobsEnv, "1")
				t.Setenv(envcfg.HostReserveCPUsEnv, "0")
				var err error
				*in, err = NewCacheInput(filepath.Dir(path), &contract.Manifest{Compliance: contract.ComplianceC89LP64}, in.Image, in.Flags, in.Dependencies)
				if err != nil {
					t.Fatal(err)
				}
			},
		} {
			t.Run(name, func(t *testing.T) {
				in, path := newInput(t)
				cache := GateCache{Dir: t.TempDir()}
				key := Key(in, "verify")
				runs := 0
				check := func() diag.Report {
					report, err := RunVerifyCached(ctx, cache, func() (CacheInput, error) { return in, nil },
						"verify", func(VerifyInvocations) (VerifyCacheResponse, error) {
							runs++
							return pass(), nil
						})
					if err != nil {
						t.Fatal(err)
					}
					return report
				}
				check()
				hit := check()
				if runs != 1 || hit.Gates[0].Summary != "cached" || hit.Gates[0].DurationMs != 123 {
					t.Fatalf("warm result did not retain timing: %+v, runs=%d", hit.Gates, runs)
				}
				mutate(t, &in, path)
				if Key(in, "verify") == key {
					t.Fatal("key unchanged")
				}
				check()
				if runs != 2 {
					t.Fatalf("expected gate to rerun, got %d runs", runs)
				}
			})
		}
	})

	t.Run("failure_never_cached", func(t *testing.T) {
		in, _ := newInput(t)
		cache := GateCache{Dir: t.TempDir()}
		runs := 0
		for i := 0; i < 2; i++ {
			rep, err := RunVerifyCached(ctx, cache, func() (CacheInput, error) { return in, nil },
				"verify", func(VerifyInvocations) (VerifyCacheResponse, error) {
					runs++
					r := pass()
					r.Status = diag.StatusFail
					r.Gates[0].Status = diag.StatusFail
					r.Invocations = VerifyInvocations{"layer1": {Gates: r.Gates}}
					return r, nil
				})
			if err != nil || rep.Status != diag.StatusFail {
				t.Fatalf("expected failure on run %d: %s, %v", i, rep.Status, err)
			}
		}
		entries, err := os.ReadDir(cache.Dir)
		if err != nil || len(entries) != 0 || runs != 2 {
			t.Fatalf("failure reused or persisted: runs=%d, entries=%v, err=%v", runs, entries, err)
		}
	})

	t.Run("corrupted_entry", func(t *testing.T) {
		in, _ := newInput(t)
		cache := GateCache{Dir: t.TempDir()}
		key := Key(in, "verify")
		cache.Put(key, pass().Report)
		if err := os.WriteFile(filepath.Join(cache.Dir, key+".json"), []byte(`{"Key":"broken"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := cache.Get(key); ok {
			t.Fatal("corrupted cache entry accepted")
		}
	})

	t.Run("old_cache_version", func(t *testing.T) {
		in, _ := newInput(t)
		cache := GateCache{Dir: t.TempDir()}
		key := Key(in, "verify")
		payload, err := json.Marshal(pass().Report)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(gateCacheRecord{
			Version: gateCacheVersion - 1, Key: key, Digest: sha256.Sum256(payload), Report: payload,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cache.Dir, key+".json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := cache.Get(key); ok {
			t.Fatal("old cache schema accepted")
		}
	})

	t.Run("interrupted_skip", func(t *testing.T) {
		in, _ := newInput(t)
		cache := GateCache{Dir: t.TempDir()}
		_, err := RunVerifyCached(ctx, cache, func() (CacheInput, error) { return in, nil },
			"verify", func(VerifyInvocations) (VerifyCacheResponse, error) {
				r := pass()
				r.Gates[0].Status = diag.StatusSkipped
				r.Gates[0].Summary = "optional lane unavailable"
				runCtx, interrupted := trackCacheInterruption(ctx)
				markCacheInterruption(runCtx)
				r.Uncacheable = interrupted.Load()
				r.Invocations = VerifyInvocations{"layer1": {Gates: r.Gates, Interrupted: interrupted.Load()}}
				return r, nil
			})
		entries, readErr := os.ReadDir(cache.Dir)
		if err != nil || readErr != nil || len(entries) != 0 {
			t.Fatalf("interrupted result persisted: entries=%v, errors=%v/%v", entries, err, readErr)
		}
		// CP 7.15a: deterministic means allow-listed (TestCachedSkipAllowList).
		if !cacheableGate(diag.GateResult{Status: diag.StatusSkipped, Summary: "skipped (no test program selected on this lane)"}) {
			t.Fatal("deterministic skip should be cacheable")
		}
		if cacheableGate(diag.GateResult{Status: diag.StatusSkipped, Summary: "optional lane unavailable"}) {
			t.Fatal("a skip reason outside the allow-list must not be cacheable")
		}
	})

	t.Run("partial_hit", func(t *testing.T) {
		in, _ := newInput(t)
		cache := GateCache{Dir: t.TempDir()}
		for i := 0; i < 2; i++ {
			_, err := RunVerifyCached(ctx, cache, func() (CacheInput, error) { return in, nil },
				"verify", func(inputs VerifyInvocations) (VerifyCacheResponse, error) {
					_, hasPass := inputs["layer1"]
					_, hasFailure := inputs["layer2"]
					if hasPass != (i == 1) || hasFailure {
						t.Fatalf("unexpected cached invocations: %+v", inputs)
					}
					r := pass()
					r.Status = diag.StatusFail
					r.Invocations = VerifyInvocations{
						"layer1": {Gates: r.Gates},
						"layer2": {Gates: []diag.GateResult{{Name: "L2-dos", Status: diag.StatusFail, Summary: "timeout"}}},
					}
					return r, nil
				})
			if err != nil {
				t.Fatal(err)
			}
		}
	})
}

// TestGateCacheHostBinary (CP 7.15a): the key carries the running binary's
// sha256, an edited binary misses, and a binary that cannot be hashed gives
// no key at all (so the run is never cached).
func TestGateCacheHostBinary(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "unit.c"), []byte("int foo(void);"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &contract.Manifest{Compliance: contract.ComplianceC89LP64}
	in, err := NewCacheInput(root, m, "sha256:one", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(raw); in.HostBinary != hex.EncodeToString(sum[:]) {
		t.Fatalf("HostBinary %s is not the sha256 of %s", in.HostBinary, exe)
	}
	orig := hostBinaryDigest
	t.Cleanup(func() { hostBinaryDigest = orig })
	edited := filepath.Join(t.TempDir(), "tartarus")
	if err := os.WriteFile(edited, append(raw, 0), 0o700); err != nil {
		t.Fatal(err)
	}
	hostBinaryDigest = func() (string, error) {
		b, err := os.ReadFile(edited)
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:]), err
	}
	again, err := NewCacheInput(root, m, "sha256:one", nil, nil)
	if err != nil || Key(again, "verify") == Key(in, "verify") {
		t.Fatalf("an edited host binary must miss: err %v", err)
	}
	cache := GateCache{Dir: t.TempDir()}
	runs := 0
	run := func(input func() (CacheInput, error)) {
		_, err := RunVerifyCached(context.Background(), cache, input, "verify", func(VerifyInvocations) (VerifyCacheResponse, error) {
			runs++
			return VerifyCacheResponse{Report: diag.Report{Phase: diag.PhaseVerify, Status: diag.StatusPass,
				Gates: []diag.GateResult{{Name: "L1-gcc", Status: diag.StatusPass}}}}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	run(func() (CacheInput, error) { return in, nil })
	run(func() (CacheInput, error) { return again, nil })
	if runs != 2 {
		t.Fatalf("the edited binary replayed the first binary's verdict (runs %d)", runs)
	}
	hostBinaryDigest = func() (string, error) { return "", os.ErrNotExist }
	if _, err := NewCacheInput(root, m, "sha256:one", nil, nil); err == nil {
		t.Fatal("no host binary digest must mean no key")
	}
	run(func() (CacheInput, error) { return NewCacheInput(root, m, "sha256:one", nil, nil) })
	run(func() (CacheInput, error) { return NewCacheInput(root, m, "sha256:one", nil, nil) })
	if runs != 4 {
		t.Fatalf("a run without a key was cached (runs %d)", runs)
	}
}

// TestGateCacheRunner (CP 7.19d): the runner left the image, so the key
// carries the mounted runner file's digest; another runner misses and no
// runner gives no key.
func TestGateCacheRunner(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "unit.c"), []byte("int foo(void);"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &contract.Manifest{Compliance: contract.ComplianceC89LP64}
	orig := runnerFileDigest
	t.Cleanup(func() { runnerFileDigest = orig })
	runnerFileDigest = func() (string, error) { return strings.Repeat("a", 64), nil }
	in, err := NewCacheInput(root, m, "sha256:one", nil, nil)
	if err != nil || in.Runner != strings.Repeat("a", 64) {
		t.Fatalf("Runner %q, err %v", in.Runner, err)
	}
	runnerFileDigest = func() (string, error) { return strings.Repeat("b", 64), nil }
	again, err := NewCacheInput(root, m, "sha256:one", nil, nil)
	if err != nil || Key(again, "verify") == Key(in, "verify") {
		t.Fatalf("another runner must miss: err %v", err)
	}
	runnerFileDigest = func() (string, error) { return "", os.ErrNotExist }
	if _, err := NewCacheInput(root, m, "sha256:one", nil, nil); err == nil {
		t.Fatal("no runner digest must mean no key")
	}
}

// TestCachedSkipAllowList (CP 7.15a): a skip is cached only when every part
// of its reason follows from keyed inputs; timing gates are never cached.
func TestCachedSkipAllowList(t *testing.T) {
	skip := func(name, summary string) diag.GateResult {
		return diag.GateResult{Name: name, Status: diag.StatusSkipped, Summary: summary}
	}
	var tierSkip string
	for _, row := range Matrix {
		for comp, cell := range row {
			if cell.Mode == ModeSkip && cell.Reason != "" {
				tierSkip = "skipped for " + comp + ": " + cell.Reason
			}
		}
	}
	if tierSkip == "" {
		t.Fatal("the tier matrix has no skip cell to test with")
	}
	for _, g := range []diag.GateResult{
		skip("L3-sparc64-user", sparc64FreestandingReason),
		skip("L3-kernel", kernelNoOSReason),
		skip("L3-kernel", kernelNoOSReason+" (cached)"),
		skip("L2-dos", "skipped (no dos variant)"),
		skip("L4-musl", tierSkip),
		skip("L4-asan-ubsan", "test_a: skipped (no test program selected on this lane); test_b: skipped (no test program selected on this lane)"),
		skip("L4-tsan", "gate does not run for this slice (its env, triage or toolchain excludes it)"),
		{Name: "L1-gcc", Status: diag.StatusPass},
	} {
		if !cacheableGate(g) {
			t.Errorf("keyed skip not cached: %s %q", g.Name, g.Summary)
		}
	}
	for _, g := range []diag.GateResult{
		skip("L5-cbmc", "skipped (cbmc front-end: unsupported construct at x.c:3; raw: boom)"),
		skip("L4-size", "no lane produced a measurable artifact"),
		skip("L4-diff-exec", "skipped (no Linux reference execution completed)"),
		skip("L5-cbmc", NoFormalSummary),
		skip("L4-asan-ubsan", "test_a: skipped (no test program selected on this lane); test_b: timed out"),
		skip("L1-gcc", ""),
		{Name: "L4-bench", Status: diag.StatusPass, Summary: "ratio 1.02x"},
	} {
		if cacheableGate(g) {
			t.Errorf("skip or timing gate cached: %s %q", g.Name, g.Summary)
		}
	}
}
