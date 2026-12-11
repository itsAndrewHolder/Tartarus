package gates

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func writeAged(t *testing.T, path string, age time.Duration, now time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ts := now.Add(-age)
	if err := os.Chtimes(path, ts, ts); err != nil {
		t.Fatal(err)
	}
}

func ageDir(t *testing.T, dir string, age time.Duration, now time.Time) {
	t.Helper()
	ts := now.Add(-age)
	if err := os.Chtimes(dir, ts, ts); err != nil {
		t.Fatal(err)
	}
}

func TestGateCacheSweep(t *testing.T) {
	now := time.Now()
	c := GateCache{Dir: t.TempDir()}
	writeAged(t, filepath.Join(c.Dir, "old.json"), 15*24*time.Hour, now)
	writeAged(t, filepath.Join(c.Dir, ".gate-partial"), 15*24*time.Hour, now)
	writeAged(t, filepath.Join(c.Dir, "fresh.json"), time.Hour, now)
	writeAged(t, filepath.Join(c.Dir, "notes.txt"), 30*24*time.Hour, now)
	res := c.Sweep(GateCacheMaxAge, now)
	if res.Removed != 2 {
		t.Fatalf("removed %d, want 2 (old.json and .gate-partial)", res.Removed)
	}
	for name, want := range map[string]bool{"old.json": false, ".gate-partial": false, "fresh.json": true, "notes.txt": true} {
		_, err := os.Stat(filepath.Join(c.Dir, name))
		if (err == nil) != want {
			t.Errorf("%s present=%v, want %v", name, err == nil, want)
		}
	}
}

func TestCacheHitRefreshesEntry(t *testing.T) {
	c := GateCache{Dir: t.TempDir()}
	c.write("k", map[string]int{"a": 1})
	path := filepath.Join(c.Dir, "k.json")
	old := time.Now().Add(-20 * 24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	var got map[string]int
	if !c.read("k", &got) || got["a"] != 1 {
		t.Fatalf("read failed: %v", got)
	}
	info, err := os.Stat(path)
	if err != nil || time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("a hit did not refresh the entry: %v %v", info.ModTime(), err)
	}
	if c.Sweep(GateCacheMaxAge, time.Now()).Removed != 0 {
		t.Fatal("a refreshed entry was evicted")
	}
}

func TestSweepTempDirs(t *testing.T) {
	now := time.Now()
	root := t.TempDir()
	age := 30 * time.Hour // over TempMaxIdle, and over twice it where /proc is missing
	for _, name := range []string{"tartarus-l3-old", "tartarus040-old", "tartarus-inuse", "other-old"} {
		writeAged(t, filepath.Join(root, name, "f"), age, now)
		ageDir(t, filepath.Join(root, name), age, now)
	}
	writeAged(t, filepath.Join(root, "tartarus-fresh", "f"), time.Hour, now)
	f, err := os.Open(filepath.Join(root, "tartarus-inuse", "f"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	res := SweepTempDirs(root, TempMaxIdle, now)
	want := map[string]bool{"tartarus-l3-old": false, "tartarus040-old": false, "tartarus-fresh": true, "other-old": true, "tartarus-inuse": true}
	if runtime.GOOS != "linux" {
		want["tartarus-inuse"] = false // no /proc: only the age decides
	}
	for name, keep := range want {
		_, err := os.Stat(filepath.Join(root, name))
		if (err == nil) != keep {
			t.Errorf("%s present=%v, want %v", name, err == nil, keep)
		}
	}
	if res.Removed < 2 {
		t.Fatalf("removed %d, want at least 2", res.Removed)
	}
}

func TestAutoTidyOncePerDay(t *testing.T) {
	now := time.Now()
	base := t.TempDir()
	t.Setenv("TMPDIR", t.TempDir())
	c := GateCache{Dir: filepath.Join(base, "gates")}
	writeAged(t, filepath.Join(c.Dir, "a.json"), 20*24*time.Hour, now)
	AutoTidy(c, now)
	if _, err := os.Stat(filepath.Join(c.Dir, "a.json")); err == nil {
		t.Fatal("the first run did not sweep")
	}
	writeAged(t, filepath.Join(c.Dir, "b.json"), 20*24*time.Hour, now)
	AutoTidy(c, now.Add(time.Hour))
	if _, err := os.Stat(filepath.Join(c.Dir, "b.json")); err != nil {
		t.Fatal("a second run within a day swept again")
	}
	AutoTidy(c, now.Add(25*time.Hour))
	if _, err := os.Stat(filepath.Join(c.Dir, "b.json")); err == nil {
		t.Fatal("a run after a day did not sweep")
	}
}
