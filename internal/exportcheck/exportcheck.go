// Package exportcheck is the plan `tartarus export` hands to the sandbox
// (CP 9.13f): the exported files laid out as slices for Layer 1, and the
// slice's test programs to build from the export with a plain cc. It is a
// leaf that the exporter and the runner share.
package exportcheck

// MountDir is where the sandbox sees the staged directory. It is outside
// /workspace/src, which the gates cut from a path to name a slice's file.
const MountDir = "/export"

// PlanFile is the plan's name in the staged directory.
const PlanFile = "export-check.json"

// UnitsDir holds one directory for each unit, named after its slice, so a
// unit finds the slices it depends on beside it.
const UnitsDir = "units"

// Plan is what the sandbox checks. Paths are relative to the staged directory.
type Plan struct {
	Units    []Unit    `json:"units"`
	Programs []Program `json:"programs"`
	// Compile is set when the host cannot build for the export's lane.
	Compile *Compile `json:"compile,omitempty"`
}

// CompileGate names the Compile step in the report.
const CompileGate = "export-compile"

// Compile is the exported C under the compiler of its lane, without a link.
type Compile struct {
	Lane  string   `json:"lane"`
	Unit  string   `json:"unit"` // the unit whose manifest names the standard
	Files []string `json:"files"`
}

// Unit is one slice as the export carries it: its files, the core's tests
// and the core's manifest, under UnitsDir/<Name>.
type Unit struct {
	Name string   `json:"name"`
	Deps []string `json:"deps,omitempty"`
	// Digest is the SHA-256 of the unit's files and of its dependencies'
	// digests: equal units need one check.
	Digest string `json:"digest"`
}

// Program is one test of the slice, built from the exported files.
type Program struct {
	Name string   `json:"name"`
	Args []string `json:"args"`           // cc's arguments, -o apart
	Exit int      `json:"exit,omitempty"` // the exit status the manifest expects
}
