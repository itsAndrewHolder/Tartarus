package gates

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvaluateImageBudget(t *testing.T) {
	cases := []struct {
		name                       string
		total                      int64
		budget                     ImageBudget
		wantAllowed                int64
		wantOverCap, wantOverRatch bool
	}{
		{"under budget passes", 900, ImageBudget{CapBytes: 1000, ReleaseBytes: 950}, 950, false, false},
		{"over cap fails", 1200, ImageBudget{CapBytes: 1000, ReleaseBytes: 5000}, 1000, true, false},
		{"over ratchet fails", 1200, ImageBudget{CapBytes: 5000, ReleaseBytes: 1000}, 1000, false, true},
		{"addition passes ratchet", 1200, ImageBudget{CapBytes: 5000, ReleaseBytes: 1000,
			Additions: []BudgetAddition{{Checkpoint: "1.1", Bytes: 300, Reason: "tool"}}}, 1300, false, false},
		{"addition never exceeds cap", 1200, ImageBudget{CapBytes: 1000, ReleaseBytes: 1000,
			Additions: []BudgetAddition{{Checkpoint: "1.1", Bytes: 500, Reason: "tool"}}}, 1000, true, false},
		{"negative addition ignored", 1100, ImageBudget{CapBytes: 5000, ReleaseBytes: 1000,
			Additions: []BudgetAddition{{Bytes: 200}, {Bytes: -400}}}, 1200, false, false},
		{"Wine allowance may exceed cap", 1400, ImageBudget{CapBytes: 1000, ReleaseBytes: 2000, WineAllowanceBytes: 500}, 1500, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allowed, overCap, overRatchet := EvaluateImageBudget(tc.total, tc.budget)
			if allowed != tc.wantAllowed || overCap != tc.wantOverCap || overRatchet != tc.wantOverRatch {
				t.Fatalf("got allowed=%d overCap=%v overRatchet=%v, want %d %v %v",
					allowed, overCap, overRatchet, tc.wantAllowed, tc.wantOverCap, tc.wantOverRatch)
			}
		})
	}
}

func TestParseImageHistory(t *testing.T) {
	raw := `{"CreatedBy":"WORKDIR /workspace/src","Size":"0"}
{"CreatedBy":"RUN apt-get install -y gcc","Size":"104857600"}

{"CreatedBy":"ADD rootfs","Size":"<missing>"}
`
	layers, err := ParseImageHistory([]byte(raw))
	if err != nil {
		t.Fatalf("ParseImageHistory: %v", err)
	}
	if len(layers) != 3 || layers[1].SizeBytes != 104857600 || layers[1].CreatedBy != "RUN apt-get install -y gcc" || layers[2].SizeBytes != 0 {
		t.Fatalf("unexpected layers: %+v", layers)
	}
	if _, err := ParseImageHistory([]byte(`{"CreatedBy":"x","Size":"12.3MB"}`)); err == nil {
		t.Fatal("human-readable size must be rejected (needs --human=false)")
	}
	if _, err := ParseImageHistory([]byte("not json\n")); err == nil {
		t.Fatal("non-JSON line must be rejected")
	}
}

type fakeInspector struct {
	total int64
	raw   string
	err   error
}

func (f fakeInspector) TotalBytes(context.Context, string) (int64, error) { return f.total, f.err }
func (f fakeInspector) History(context.Context, string) ([]byte, error)   { return []byte(f.raw), f.err }

func withFakeInspector(t *testing.T, f ImageInspector) {
	t.Helper()
	prev := imageInspector
	imageInspector = f
	t.Cleanup(func() { imageInspector = prev })
}

func TestInspectImageReportUnderBudget(t *testing.T) {
	withFakeInspector(t, fakeInspector{total: 2000, raw: `{"CreatedBy":"ADD rootfs","Size":"2000"}`})
	rep, err := InspectImageReport(context.Background(), "tartarus:dev", ImageBudget{
		CapBytes:     4000,
		ReleaseBytes: 4000,
		Additions: []BudgetAddition{
			{Checkpoint: "0.10", Bytes: 100, Reason: "growth"},
			{Name: "bison-flex", Checkpoint: "4.7", Bytes: 200, Reason: "bison and flex"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != "pass" || rep.AllowedBytes != 4000 || len(rep.Layers) != 1 || len(rep.Diagnostics) != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if len(rep.Deltas) != 2 || rep.Deltas[0].Name != "0.10" || rep.Deltas[1].Name != "bison-flex" {
		t.Fatalf("unexpected deltas: %+v", rep.Deltas)
	}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"image", "total_bytes", "cap_bytes", "release_bytes", "allowed_bytes",
		"wine_allowance_bytes", "deltas", "layers", "created_by", "size_bytes"} {
		if !strings.Contains(string(data), `"`+key+`"`) {
			t.Errorf("JSON is missing key %q: %s", key, data)
		}
	}
}

func TestInspectImageReportOverBudget(t *testing.T) {
	withFakeInspector(t, fakeInspector{total: 9000, raw: `{"CreatedBy":"ADD rootfs","Size":"9000"}`})
	rep, err := InspectImageReport(context.Background(), "tartarus:dev", ImageBudget{CapBytes: 4000, ReleaseBytes: 8000})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Status != "fail" || len(rep.Diagnostics) != 1 || rep.Diagnostics[0].RuleID != "T-IMAGE-OVER-BUDGET" {
		t.Fatalf("want one T-IMAGE-OVER-BUDGET failure, got %+v", rep)
	}
	rep.EnrichHints()
	if !strings.Contains(rep.Diagnostics[0].Hint, "docker/image-budget.json") {
		t.Fatalf("hint not filled from the registry: %q", rep.Diagnostics[0].Hint)
	}
	if !strings.Contains(rep.FormatHuman(), "T-IMAGE-OVER-BUDGET") {
		t.Fatal("human output lacks the rule id")
	}
}

func TestInspectImageReportDockerError(t *testing.T) {
	withFakeInspector(t, fakeInspector{err: errors.New("cannot connect to the Docker daemon")})
	if _, err := InspectImageReport(context.Background(), "tartarus:dev", ImageBudget{}); err == nil {
		t.Fatal("docker error must propagate")
	}
}

func TestLoadImageBudget(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadImageBudget(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing budget file must be an error")
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadImageBudget(bad); err == nil {
		t.Fatal("invalid JSON must be an error")
	}
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`{"cap_bytes":1,"release_bytes":1,"additions":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := LoadImageBudget(good)
	if err != nil || b.CapBytes != 1 || b.WineAllowanceBytes != 0 {
		t.Fatalf("got %+v, %v", b, err)
	}
}

// The repo's budget must respect Q12: cap at most 4.5 GB, no Wine allowance
// before CP 12.8.
func TestRepoImageBudget(t *testing.T) {
	b, err := LoadImageBudget(filepath.Join("..", "..", DefaultBudgetFile))
	if err != nil {
		t.Fatal(err)
	}
	if b.CapBytes <= 0 || b.CapBytes > 4500000000 {
		t.Fatalf("cap_bytes %d must be in (0, 4500000000]", b.CapBytes)
	}
	if b.ReleaseBytes <= 0 || b.ReleaseBytes > b.CapBytes {
		t.Fatalf("release_bytes %d must be in (0, cap_bytes]", b.ReleaseBytes)
	}
}
