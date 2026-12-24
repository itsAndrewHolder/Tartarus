package contract

import (
	"fmt"
	"strings"
	"testing"
)

const limitsManifest = `{"schema_version":2,"name":"demo","mode":"greenfield","triage":"tartarus_core","purpose":"p",
"env":"hosted","concurrency":"pure","memory":"no_alloc","header":"demo.h","sources":["demo.c"],"tests":["test_demo.c"],
"unverified_boundary":"none","max_retries":%d,"max_amendments":%d}`

// TestLimitsHaveACeiling (CP 9.13i): a slice cannot give itself any number of
// tries or of changes to its contract.
func TestLimitsHaveACeiling(t *testing.T) {
	for _, tc := range []struct {
		retries, amendments int
		want                string
	}{
		{10, 3, ""},
		{10, 20, ""},
		{11, 3, "max_retries is 11"},
		{999999, 3, "max_retries is 999999"},
		{10, 21, "max_amendments is 21"},
		{10, 999999, "max_amendments is 999999"},
	} {
		dir := setupExecOracleSlice(t, fmt.Sprintf(limitsManifest, tc.retries, tc.amendments))
		_, err := LoadManifest(dir)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("max_retries %d, max_amendments %d: %v, want %q", tc.retries, tc.amendments, err, tc.want)
		}
	}
	sources := make([]string, 42)
	for i := range sources {
		sources[i] = fmt.Sprintf("s%d.c", i)
	}
	m := &Manifest{MaxRetries: 10, MaxAmendments: 42, Sources: sources}
	if err := m.validateLimits(); err != nil {
		t.Errorf("one amendment for each of 42 sources: %v", err)
	}
	adopted := `{"schema_version":2,"name":"a","mode":"adopted","triage":"adopted","purpose":"p","env":"hosted","concurrency":"pure","memory":"explicit_allocator","adopted":{"compdb":"compile_commands.json","test_cmd":"true"},"unverified_boundary":"all","max_retries":10,"max_amendments":%d}`
	for amendments, ok := range map[int]bool{3: true, 999999: false} {
		dir := t.TempDir()
		writeSliceFile(t, dir, "compile_commands.json", "[]")
		writeSliceFile(t, dir, ManifestFilename, fmt.Sprintf(adopted, amendments))
		if _, err := LoadManifest(dir); (err == nil) != ok {
			t.Errorf("adopted, max_amendments %d: %v", amendments, err)
		}
	}
}

// TestSliceHoldsNoHarnessHeader (CP 9.13i): the slice's folders are searched
// before the runtime's and the system's.
func TestSliceHoldsNoHarnessHeader(t *testing.T) {
	for name, refused := range map[string]bool{
		"tartarus.h": true, "TARTARUS.H": true, "tartarus_types.h": true, "limits.h": true, "StdDef.h": true,
		"demo_limits.h": false, "tartarus.c": false, "string_table.h": false,
	} {
		dir := setupExecOracleSlice(t, fmt.Sprintf(limitsManifest, 10, 3))
		writeSliceFile(t, dir, name, "/* a stand-in */\n")
		if _, err := LoadManifest(dir); (err != nil) != refused || refused && !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v, want refused %v", name, err, refused)
		}
	}
	// In the folder of a source, which quoted includes search first.
	dir := setupExecOracleSlice(t, strings.Replace(fmt.Sprintf(limitsManifest, 10, 3), `"demo.c"`, `"demo.c","sub/more.c"`, 1))
	writeSliceFile(t, dir, "sub/more.c", "int more(void);\n")
	writeSliceFile(t, dir, "sub/tartarus.h", "/* a stand-in */\n")
	if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "sub/tartarus.h") {
		t.Errorf("beside a source: %v", err)
	}
}
