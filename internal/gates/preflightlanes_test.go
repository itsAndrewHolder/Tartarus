package gates

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/scripttest"
)

// TestPreflightL3Gates (CP 9.13b): for every core slice, the preflight asks
// for each L3 gate the slice has a lane for, once, and for no other. The
// lanes come from the code that runs them, not from the script's rule.
func TestPreflightL3Gates(t *testing.T) {
	manifests, err := filepath.Glob("../../core/*/" + contract.ManifestFilename)
	if err != nil || len(manifests) < 32 {
		t.Fatalf("core manifests: %d, %v", len(manifests), err)
	}
	stage := []string{"scripts"}
	var names []string
	want := map[string][]string{}
	for _, f := range manifests {
		dir := filepath.Dir(f)
		name := filepath.Base(dir)
		names = append(names, name)
		stage = append(stage, "core/"+name+"/"+contract.ManifestFilename)
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		// Asked for all four before; a gate has a lane here unless the runner
		// answers without starting anything.
		lanes := []string{sparc32Gate(m), kernelGate}
		if m.Env == "freestanding" {
			if out, _ := RunLayer3SPARC64(context.Background(), dir, m, nil); out.Gate.Summary != sparc64FreestandingReason {
				t.Fatalf("core/%s: L3-sparc64-user says %q", name, out.Gate.Summary)
			}
		} else {
			lanes = append(lanes, sparc64UserGate)
		}
		want[name] = lanes
	}
	root := scripttest.Stage(t, "../..", stage...)
	// No core slice is a kernel one or an adopted one without an env yet.
	for name, env := range map[string]string{"x_kernel": "kernel", "x_adopted": ""} {
		m := &contract.Manifest{Env: env}
		want[name] = []string{sparc32Gate(m), kernelGate, sparc64UserGate}
		names = append(names, name)
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, "core", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, contract.ManifestFilename), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile(filepath.Join(root, "scripts", "preflight-slices.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if start, _, _ := strings.Cut(gateNotForSliceReason, " ("); !strings.Contains(string(script), `startswith("`+start+`")`) {
		t.Errorf("preflight-slices.sh does not look for %q", start)
	}
	cmd := exec.Command("bash", append([]string{"-c",
		`set -eu; . scripts/preflight-slices.sh; for s in "$@"; do l3_gates "$s" | sed "s/^/$s /"; done`, "lanes"}, names...)...)
	cmd.Dir, cmd.Stderr = root, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		slice, gate, _ := strings.Cut(l, " ")
		got[slice] = append(got[slice], gate)
	}
	for _, n := range names {
		slices.Sort(want[n])
		slices.Sort(got[n])
		if !slices.Equal(got[n], want[n]) {
			t.Errorf("core/%s: the preflight asks for %v, the slice has %v", n, got[n], want[n])
		}
	}
}
