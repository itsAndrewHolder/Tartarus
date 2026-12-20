package slicetest

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

func TestAssertOpenCodeParity(t *testing.T) {
	t.Run("identical_output", func(t *testing.T) {
		image := os.Getenv("TARTARUS_IMAGE")
		if image == "" || runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
			t.Skip("requires the Tartarus image and the native Linux x86-64 runtime")
		}
		repo, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		fixture := filepath.Join(repo, "testdata", "site_assert_bench", "t_sha256")
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		raw, err := docker.RunInSandboxRaw(ctx, image, fixture, "opencode")
		if err != nil {
			t.Fatal(err)
		}
		var overlay opencode.Overlay
		if err := json.Unmarshal(raw, &overlay); err != nil {
			t.Fatal(err)
		}
		if len(overlay.Sources) == 0 {
			t.Fatal("open-coding produced no rewritten files")
		}
		tmp := t.TempDir()
		const subject = "t_sha256.c"
		result := overlay.Sources["t_sha256/"+subject]
		if got := bytes.Count(result, []byte("t_assert_fail(0x")); got != 13 {
			t.Fatalf("open-coded %d of 13 assertion sites in %s", got, subject)
		}
		if err := os.WriteFile(filepath.Join(tmp, subject), result, 0600); err != nil {
			t.Fatal(err)
		}
		var outputs [][]byte
		for i, dir := range []string{fixture, tmp} {
			bin := filepath.Join(tmp, []string{"raw", "lowered"}[i])
			cmd := exec.CommandContext(ctx, "cc",
				"-std=c89", "-pedantic-errors", "-O2", "-Wall", "-Wextra", "-Werror",
				"-I"+filepath.Join(repo, "include"), "-I"+fixture,
				filepath.Join(dir, subject), filepath.Join(fixture, "test_t_sha256.c"),
				filepath.Join(repo, "core", "t_rtmath", "t_rtmath.c"),
				filepath.Join(repo, "include", "tartarus_runtime.c"),
				filepath.Join(repo, "include", "tartarus_rt_assert.c"),
				filepath.Join(repo, "arch", "linux", "t_os_sys.x86_64.S"), "-o", bin)
			if buildOut, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("compile %s: %v\n%s", dir, err, buildOut)
			}
			trace, err := exec.CommandContext(ctx, bin).CombinedOutput()
			if err != nil {
				t.Fatalf("run %s: %v\n%s", bin, err, trace)
			}
			outputs = append(outputs, trace)
		}
		if len(outputs[0]) == 0 || !bytes.Equal(outputs[0], outputs[1]) {
			t.Fatalf("different native traces:\nraw %s\nopen-coded %s", outputs[0], outputs[1])
		}
	})
}
