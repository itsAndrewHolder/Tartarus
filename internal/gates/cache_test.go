package gates

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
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
		if !cacheableGate(diag.GateResult{Status: diag.StatusSkipped, Summary: "inapplicable lane"}) {
			t.Fatal("deterministic skip should be cacheable")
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
