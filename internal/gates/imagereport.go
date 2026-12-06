package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// DefaultBudgetFile is the image budget read by `tartarus doctor --image-report`
// (CP 0.5, Q12: 4.5 GB cap, shrink-only per-release ratchet).
const DefaultBudgetFile = "docker/image-budget.json"

// ImageGateName labels every image-report diagnostic.
const ImageGateName = "doctor-image"

// imageInspectTimeout bounds each docker CLI call the report makes.
const imageInspectTimeout = 30 * time.Second

// BudgetAddition is one measured, justified growth of the image.
type BudgetAddition struct {
	Name       string `json:"name,omitempty"`
	Checkpoint string `json:"checkpoint"`
	Bytes      int64  `json:"bytes"`
	Reason     string `json:"reason"`
}

// ImageDelta is one named measured size change recorded in the image budget.
type ImageDelta struct {
	Name       string `json:"name"`
	Checkpoint string `json:"checkpoint"`
	Bytes      int64  `json:"bytes"`
	Reason     string `json:"reason"`
}

// ImageBudget mirrors docker/image-budget.json. Absent fields decode to zero.
type ImageBudget struct {
	CapBytes           int64            `json:"cap_bytes"`
	ReleaseBytes       int64            `json:"release_bytes"`
	Additions          []BudgetAddition `json:"additions"`
	WineAllowanceBytes int64            `json:"wine_allowance_bytes"`
}

// ImageLayer is one `docker history` row.
type ImageLayer struct {
	CreatedBy string `json:"created_by"`
	SizeBytes int64  `json:"size_bytes"`
}

// ImageReport is the --image-report payload: the documented size fields first,
// then the status/phase/diagnostics envelope shared with diag.Report.
type ImageReport struct {
	ReportSchema       int               `json:"report_schema"`
	Image              string            `json:"image"`
	TotalBytes         int64             `json:"total_bytes"`
	CapBytes           int64             `json:"cap_bytes"`
	ReleaseBytes       int64             `json:"release_bytes"`
	AllowedBytes       int64             `json:"allowed_bytes"`
	WineAllowanceBytes int64             `json:"wine_allowance_bytes"`
	Deltas             []ImageDelta      `json:"deltas"`
	Layers             []ImageLayer      `json:"layers"`
	Status             string            `json:"status"`
	Phase              string            `json:"phase"`
	Diagnostics        []diag.Diagnostic `json:"diagnostics"`
}

// ImageInspector isolates the two docker CLI calls so tests inject fake output.
type ImageInspector interface {
	TotalBytes(ctx context.Context, image string) (int64, error)
	History(ctx context.Context, image string) ([]byte, error)
}

// imageInspector is swapped by tests.
var imageInspector ImageInspector = dockerCLI{}

type dockerCLI struct{}

func (dockerCLI) TotalBytes(ctx context.Context, image string) (int64, error) {
	res := runCmd(ctx, imageInspectTimeout, nil, "", "docker",
		"image", "inspect", "--format", "{{.Size}}", image)
	if res.ExitCode != 0 {
		return 0, fmt.Errorf("docker image inspect %s: %s", image, strings.TrimSpace(res.Stderr+res.Stdout))
	}
	return parseSizeBytes(res.Stdout)
}

func (dockerCLI) History(ctx context.Context, image string) ([]byte, error) {
	// --human=false prints Size as an exact byte count.
	res := runCmd(ctx, imageInspectTimeout, nil, "", "docker",
		"history", "--no-trunc", "--human=false", "--format", "{{json .}}", image)
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("docker history %s: %s", image, strings.TrimSpace(res.Stderr+res.Stdout))
	}
	return []byte(res.Stdout), nil
}

// EvaluateImageBudget returns the binding ceiling, min(cap + Wine allowance,
// release + additions), and whether the image exceeds the cap or the ratchet.
// Additions never raise the cap; negative additions are ignored.
func EvaluateImageBudget(totalBytes int64, b ImageBudget) (allowed int64, overCap bool, overRatchet bool) {
	capCeiling := satAdd(b.CapBytes, b.WineAllowanceBytes)
	ratchetCeiling := satAdd(b.ReleaseBytes, additionsTotal(b))
	allowed = capCeiling
	if ratchetCeiling < allowed {
		allowed = ratchetCeiling
	}
	return allowed, totalBytes > capCeiling, totalBytes > ratchetCeiling
}

func additionsTotal(b ImageBudget) int64 {
	var sum int64
	for _, a := range b.Additions {
		if a.Bytes > 0 {
			sum = satAdd(sum, a.Bytes)
		}
	}
	return sum
}

// satAdd adds two non-negative-intended sizes without wrapping.
func satAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// LoadImageBudget reads and parses the budget file. A missing or invalid file is
// an error: the report never guesses a budget.
func LoadImageBudget(path string) (ImageBudget, error) {
	var b ImageBudget
	if strings.TrimSpace(path) == "" {
		path = DefaultBudgetFile
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return b, fmt.Errorf("read image budget %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return ImageBudget{}, fmt.Errorf("parse image budget %s: %v", path, err)
	}
	return b, nil
}

// ParseImageHistory decodes newline-delimited `docker history --format '{{json .}}'`
// output produced with --human=false.
func ParseImageHistory(raw []byte) ([]ImageLayer, error) {
	layers := []ImageLayer{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var row struct {
			CreatedBy string `json:"CreatedBy"`
			Size      string `json:"Size"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("parse docker history line %q: %v", clip(line, 120), err)
		}
		size, err := parseSizeBytes(row.Size)
		if err != nil {
			return nil, err
		}
		layers = append(layers, ImageLayer{CreatedBy: row.CreatedBy, SizeBytes: size})
	}
	return layers, nil
}

// parseSizeBytes parses a docker byte count; "<missing>" and "" mean 0.
func parseSizeBytes(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "<missing>" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("size %q is not a byte count (docker history needs --human=false): %v", s, err)
	}
	return n, nil
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func mib(n int64) float64 { return float64(n) / (1024 * 1024) }

// InspectImageReport queries docker and evaluates the image against budget.
// An error means the inspection itself failed.
func InspectImageReport(ctx context.Context, image string, budget ImageBudget) (ImageReport, error) {
	total, err := imageInspector.TotalBytes(ctx, image)
	if err != nil {
		return ImageReport{}, err
	}
	raw, err := imageInspector.History(ctx, image)
	if err != nil {
		return ImageReport{}, err
	}
	return BuildImageReport(image, total, raw, budget)
}

// BuildImageReport parses layers, evaluates the budget and attaches a
// T-IMAGE-OVER-BUDGET diagnostic on violation.
func BuildImageReport(image string, totalBytes int64, rawHistory []byte, budget ImageBudget) (ImageReport, error) {
	layers, err := ParseImageHistory(rawHistory)
	if err != nil {
		return ImageReport{}, err
	}
	allowed, overCap, overRatchet := EvaluateImageBudget(totalBytes, budget)
	deltas := make([]ImageDelta, 0, len(budget.Additions))
	for _, a := range budget.Additions {
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = a.Checkpoint
		}
		deltas = append(deltas, ImageDelta{
			Name:       name,
			Checkpoint: a.Checkpoint,
			Bytes:      a.Bytes,
			Reason:     a.Reason,
		})
	}
	rep := ImageReport{
		ReportSchema:       diag.ReportSchemaVersion,
		Image:              image,
		TotalBytes:         totalBytes,
		CapBytes:           budget.CapBytes,
		ReleaseBytes:       budget.ReleaseBytes,
		AllowedBytes:       allowed,
		WineAllowanceBytes: budget.WineAllowanceBytes,
		Deltas:             deltas,
		Layers:             layers,
		Status:             diag.StatusPass,
		Phase:              diag.PhaseDoctor,
		Diagnostics:        []diag.Diagnostic{},
	}
	if !overCap && !overRatchet {
		return rep, nil
	}
	var exceeded []string
	if overCap {
		exceeded = append(exceeded, fmt.Sprintf("cap %d + Wine allowance %d", budget.CapBytes, budget.WineAllowanceBytes))
	}
	if overRatchet {
		exceeded = append(exceeded, fmt.Sprintf("release %d + additions %d", budget.ReleaseBytes, additionsTotal(budget)))
	}
	rep.Status = diag.StatusFail
	rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
		Gate: ImageGateName, Tool: "docker", RuleID: "T-IMAGE-OVER-BUDGET", Severity: "error",
		Message: fmt.Sprintf("image %s is %d bytes (%.1f MiB), over allowed_bytes %d by %d: exceeds %s",
			image, totalBytes, mib(totalBytes), allowed, totalBytes-allowed, strings.Join(exceeded, " and ")),
	})
	return rep, nil
}

// EnrichHints fills each diagnostic's hint from the rule registry.
func (r *ImageReport) EnrichHints() {
	for i := range r.Diagnostics {
		if strings.TrimSpace(r.Diagnostics[i].Hint) != "" {
			continue
		}
		if doc, ok := diag.LookupRule(r.Diagnostics[i].RuleID); ok && strings.TrimSpace(doc.Hint) != "" {
			r.Diagnostics[i].Hint = doc.Hint
		}
	}
}

// FormatHuman renders the layer table, budget totals and diagnostics.
func (r *ImageReport) FormatHuman() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tartarus [%s] status=%s image=%s\n", r.Phase, strings.ToUpper(r.Status), r.Image)
	fmt.Fprintf(&b, "  %12s  %10s  %s\n", "SIZE_BYTES", "MIB", "CREATED_BY")
	for _, l := range r.Layers {
		fmt.Fprintf(&b, "  %12d  %10.1f  %s\n", l.SizeBytes, mib(l.SizeBytes), clip(l.CreatedBy, 100))
	}
	fmt.Fprintf(&b, "  total_bytes          %d (%.1f MiB)\n", r.TotalBytes, mib(r.TotalBytes))
	fmt.Fprintf(&b, "  cap_bytes            %d\n", r.CapBytes)
	fmt.Fprintf(&b, "  wine_allowance_bytes %d\n", r.WineAllowanceBytes)
	fmt.Fprintf(&b, "  release_bytes        %d\n", r.ReleaseBytes)
	fmt.Fprintf(&b, "  allowed_bytes        %d (%.1f MiB)\n", r.AllowedBytes, mib(r.AllowedBytes))
	for _, d := range r.Diagnostics {
		fmt.Fprintf(&b, "  [%s] %s (%s): %s\n", d.Gate, d.RuleID, d.Severity, d.Message)
		if d.Hint != "" {
			fmt.Fprintf(&b, "      hint: %s\n", d.Hint)
		}
	}
	return b.String()
}
