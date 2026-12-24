package gates

import (
	"context"
	"crypto/sha256"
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
	// make verify-run audits 5% of the reused results: an audited one runs
	// again. This test counts the runs; the audit has its own (execcache_test.go).
	t.Setenv(envcfg.CacheAuditEnv, "0")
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
		input.Plans = testPlans("L2-dos")
		return input, path
	}
	shown := testPass("L2-dos")
	shown.DurationMs = 123
	pass := func() VerifyCacheResponse {
		return VerifyCacheResponse{Report: diag.Report{
			Phase: diag.PhaseVerify, Status: diag.StatusPass,
			Gates: []diag.GateResult{shown},
		}}
	}

	// CP 9.13b: the kernel's MemTotal moves by a few pages from boot to boot,
	// and each such boot used to miss every stored result.
	t.Run("key_survives_a_boot", func(t *testing.T) {
		in, _ := newInput(t)
		key := func(mem int64) string {
			ids := make([]int, 16)
			for i := range ids {
				ids[i] = i
			}
			in.setResources(envcfg.SandboxFor(envcfg.Host{CPUs: 16, MemoryBytes: mem}, "", ""), envcfg.BudgetFor(ids, mem, "", "", ""))
			return Key(in, "L1-gcc")
		}
		const total = int64(29205184512)
		if key(total) != key(total-64<<10) {
			t.Error("64 KiB less host memory gives another gate key")
		}
		if key(total) == key(total/2) {
			t.Error("half the host memory must give another gate key")
		}
	})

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
			// CP 7.19e: the gate's code digest replaces the host binary's.
			"code": func(t *testing.T, _ *CacheInput, _ string) {
				orig := gateCodeDigests
				t.Cleanup(func() { gateCodeDigests = orig })
				gateCodeDigests = map[string]string{runnerCodeRoot: strings.Repeat("c", 64)}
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
				if runs != 1 || !strings.HasSuffix(hit.Gates[0].Summary, "cached") || hit.Gates[0].DurationMs != 123 {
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

// TestGateCacheCode (CP 7.19e): the key carries the gate's own code digest
// (a registry invocation's closure, else the whole runner's), another
// digest misses, and an unusable code table gives no key at all (so the run
// is never cached).
func TestGateCacheCode(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "unit.c"), []byte("int foo(void);"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &contract.Manifest{Compliance: contract.ComplianceC89LP64}
	orig, origUsable := gateCodeDigests, gateCodeUsable
	t.Cleanup(func() { gateCodeDigests, gateCodeUsable = orig, origUsable })
	gateCodeUsable = func() error { return nil }
	gateCodeDigests = map[string]string{runnerCodeRoot: strings.Repeat("a", 64), "layer1": strings.Repeat("1", 64), "layer2": strings.Repeat("2", 64)}
	in, err := NewCacheInput(root, m, "sha256:one", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	verify, l1, l2 := Key(in, "verify"), Key(in, "layer1"), Key(in, "layer2")
	if gateCode("verify-fast") != strings.Repeat("a", 64) || gateCode("layer1") != strings.Repeat("1", 64) || gateCode(runnerCodeRoot) != strings.Repeat("a", 64) {
		t.Fatal("a registry gate keys on its own digest, every other name on the runner's")
	}
	gateCodeDigests = map[string]string{runnerCodeRoot: strings.Repeat("b", 64), "layer1": strings.Repeat("1", 64), "layer2": strings.Repeat("9", 64)}
	if Key(in, "verify") == verify || Key(in, "layer2") == l2 {
		t.Fatal("a changed code digest must miss")
	}
	if Key(in, "layer1") != l1 {
		t.Fatal("another gate's code change must keep this gate's key")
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
	gateCodeUsable = func() error { return os.ErrNotExist }
	if _, err := NewCacheInput(root, m, "sha256:one", nil, nil); err == nil {
		t.Fatal("an unusable code table must mean no key")
	}
	run(func() (CacheInput, error) { return NewCacheInput(root, m, "sha256:one", nil, nil) })
	run(func() (CacheInput, error) { return NewCacheInput(root, m, "sha256:one", nil, nil) })
	if runs != 2 {
		t.Fatalf("a run without a key was cached (runs %d)", runs)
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
		skip("L4-win-llp64", "skipped (no win-llp64 variant)"),
		skip("L4-spill", spillNoContainerReason),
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
