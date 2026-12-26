package gates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
)

func TestBuildTargetValidationAndOutDir(t *testing.T) {
	for _, tgt := range []string{BuildTargetNative, BuildTargetDOS, BuildTargetSPARC} {
		if !ValidBuildTarget(tgt) {
			t.Fatalf("expected target %q to be valid", tgt)
		}
		dir, err := DefaultBuildOutDir("ringbuf", tgt)
		if err != nil {
			t.Fatalf("DefaultBuildOutDir(ringbuf, %q) failed: %v", tgt, err)
		}
		want := filepath.Join("build", "ringbuf", tgt)
		if dir != want {
			t.Fatalf("DefaultBuildOutDir = %q, want %q", dir, want)
		}
	}
	if ValidBuildTarget("wasm") || ValidBuildTarget("") {
		t.Fatal("expected unknown target to be invalid")
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "bad name", "bad;name"} {
		if _, err := DefaultBuildOutDir(bad, BuildTargetNative); err == nil {
			t.Fatalf("expected DefaultBuildOutDir(%q) to fail", bad)
		}
		rep := RunBuild(context.Background(), &contract.Manifest{Name: bad}, BuildOptions{
			SliceDir: t.TempDir(),
			Target:   BuildTargetNative,
			OutDir:   t.TempDir(),
		})
		if rep.Status != diag.StatusFail || len(rep.Diagnostics) == 0 || rep.Diagnostics[0].RuleID != "T-BUILD-MANIFEST" {
			t.Fatalf("expected RunBuild with bad slice name %q to fail T-BUILD-MANIFEST, got %+v", bad, rep)
		}
	}
}

func TestBuildCompatibilityMatrix(t *testing.T) {
	tier1Dir := filepath.Join("..", "..", "testdata", "tier1_lp64_ok")
	m1, err := contract.LoadManifest(tier1Dir)
	if err != nil {
		t.Fatalf("load tier1_lp64_ok: %v", err)
	}

	// Tier 1 c89_lp64 must be refused on DOS and SPARC with "skipped (non-portable 64-bit...)".
	for _, tgt := range []string{BuildTargetDOS, BuildTargetSPARC} {
		_, reason, ok := CheckBuildCompatibility(m1, tgt)
		if ok {
			t.Fatalf("expected c89_lp64 to be refused on %s", tgt)
		}
		if !strings.HasPrefix(reason, "skipped (non-portable 64-bit") {
			t.Fatalf("target %s refusal reason = %q, want prefix 'skipped (non-portable 64-bit'", tgt, reason)
		}
	}
	// Tier 1 c89_lp64 must be allowed on native.
	ln, reason, ok := CheckBuildCompatibility(m1, BuildTargetNative)
	if !ok {
		t.Fatalf("expected c89_lp64 to be allowed on native, got %q", reason)
	}
	if ln.Name != lanes.LaneX8664GCC {
		t.Fatalf("native lane = %q, want %q", ln.Name, lanes.LaneX8664GCC)
	}

	// RunBuild on incompatible target must fail with T-BUILD-UNSUPPORTED-TARGET and matching summary.
	rep := RunBuild(context.Background(), m1, BuildOptions{
		SliceDir: tier1Dir,
		Target:   BuildTargetDOS,
		OutDir:   t.TempDir(),
	})
	if rep.Status != diag.StatusFail {
		t.Fatalf("RunBuild(tier1_lp64_ok, dos) status = %q, want fail", rep.Status)
	}
	if !strings.Contains(rep.Summary, "non-portable 64-bit") {
		t.Fatalf("RunBuild summary = %q, want substring 'non-portable 64-bit'", rep.Summary)
	}
	if len(rep.Diagnostics) == 0 || rep.Diagnostics[0].RuleID != "T-BUILD-UNSUPPORTED-TARGET" {
		t.Fatalf("expected T-BUILD-UNSUPPORTED-TARGET diagnostic, got %+v", rep.Diagnostics)
	}

	// Non-C89 tiers (C99, C++17) must be refused on DOS and SPARC, allowed on native.
	for _, tier := range []string{contract.ComplianceC99Strict, contract.ComplianceCxx17Strict} {
		m := &contract.Manifest{Name: "sample", Compliance: tier, Env: "freestanding"}
		for _, tgt := range []string{BuildTargetDOS, BuildTargetSPARC} {
			if _, reason, ok := CheckBuildCompatibility(m, tgt); ok {
				t.Fatalf("expected tier %s to be refused on %s", tier, tgt)
			} else if !strings.HasPrefix(reason, "skipped (") {
				t.Fatalf("tier %s target %s refusal = %q, want 'skipped (...)'", tier, tgt, reason)
			}
		}
		if _, reason, ok := CheckBuildCompatibility(m, BuildTargetNative); !ok {
			t.Fatalf("expected tier %s to be allowed on native, got %q", tier, reason)
		}
	}

	// Hosted portable slice resolves SPARC to sparc-user, freestanding to leon3-bare.
	mHosted := &contract.Manifest{Name: "h", Compliance: contract.CompliancePortable, Env: "hosted"}
	lnHosted, _, ok := CheckBuildCompatibility(mHosted, BuildTargetSPARC)
	if !ok || lnHosted.Name != lanes.LaneSPARCUser {
		t.Fatalf("hosted SPARC lane = %q (ok=%v), want %q", lnHosted.Name, ok, lanes.LaneSPARCUser)
	}
	mFree := &contract.Manifest{Name: "f", Compliance: contract.CompliancePortable, Env: "freestanding"}
	lnFree, _, ok := CheckBuildCompatibility(mFree, BuildTargetSPARC)
	if !ok || lnFree.Name != lanes.LaneLeon3Bare {
		t.Fatalf("freestanding SPARC lane = %q (ok=%v), want %q", lnFree.Name, ok, lanes.LaneLeon3Bare)
	}
}

func TestCollectBuildUnitsDeterministicAndArchFiltered(t *testing.T) {
	mA := &contract.Manifest{
		Name:    "parent",
		Sources: []string{"core.c", "sub/core.c", "fast.x86_64.S", "fast.sparc.S", "fast.dos16.asm", "fast.dos32.asm"},
		ResolvedDeps: []contract.ResolvedDep{
			{Name: "zeta", Dir: "/deps/zeta", Manifest: &contract.Manifest{Name: "zeta", Sources: []string{"util.c"}}},
			{Name: "alpha", Dir: "/deps/alpha", Manifest: &contract.Manifest{Name: "alpha", Sources: []string{"util.c"}}},
		},
	}
	mB := &contract.Manifest{
		Name:    "parent",
		Sources: []string{"core.c", "sub/core.c", "fast.x86_64.S", "fast.sparc.S", "fast.dos16.asm", "fast.dos32.asm"},
		ResolvedDeps: []contract.ResolvedDep{
			{Name: "alpha", Dir: "/deps/alpha", Manifest: &contract.Manifest{Name: "alpha", Sources: []string{"util.c"}}},
			{Name: "zeta", Dir: "/deps/zeta", Manifest: &contract.Manifest{Name: "zeta", Sources: []string{"util.c"}}},
		},
	}

	uA := collectBuildUnits("/src", mA, lanes.LaneX8664GCC)
	uB := collectBuildUnits("/src", mB, lanes.LaneX8664GCC)
	if len(uA) != 5 || len(uA) != len(uB) {
		t.Fatalf("expected 5 units for x86_64 (2 C + 1 x86_64 asm + 2 deps), got %d vs %d", len(uA), len(uB))
	}
	for i := range uA {
		if uA[i] != uB[i] {
			t.Fatalf("unit[%d] order not deterministic across dep permutations: %+v vs %+v", i, uA[i], uB[i])
		}
	}
	if uA[0].ObjStem == uA[1].ObjStem {
		t.Fatalf("duplicate basenames must get distinct object stems: %q", uA[0].ObjStem)
	}
	if uA[2].RelPath != "fast.x86_64.S" || !uA[2].IsAsm {
		t.Fatalf("expected x86_64 asm unit at index 2, got %+v", uA[2])
	}
	if uA[3].DisplayPath != "deps/alpha/util.c" || uA[4].DisplayPath != "deps/zeta/util.c" {
		t.Fatalf("expected deps sorted alpha then zeta, got %q, %q", uA[3].DisplayPath, uA[4].DisplayPath)
	}

	uDOS := collectBuildUnits("/src", mA, lanes.LaneDOS16)
	if len(uDOS) != 5 || uDOS[2].RelPath != "fast.dos16.asm" || !uDOS[2].IsAsm {
		t.Fatalf("expected dos asm unit at index 2, got %+v", uDOS)
	}
}

func makeOMFRecord(recType byte, payload []byte) []byte {
	recLen := uint16(len(payload) + 1)
	buf := make([]byte, 3+len(payload)+1)
	buf[0] = recType
	binary.LittleEndian.PutUint16(buf[1:3], recLen)
	copy(buf[3:], payload)
	var sum uint32
	for _, b := range buf[:len(buf)-1] {
		sum += uint32(b)
	}
	buf[len(buf)-1] = byte((256 - (sum & 0xFF)) & 0xFF)
	return buf
}

func makeSyntheticOMF(ts1, ts2 uint32) []byte {
	var out []byte
	// THEADR (0x80): len-prefixed module name
	name := "ringbuf.c"
	theadr := append([]byte{byte(len(name))}, []byte(name)...)
	out = append(out, makeOMFRecord(0x80, theadr)...)

	// Two COMENT (0x88) class 0xE9 Borland dependency records with timestamps.
	for i, ts := range []uint32{ts1, ts2} {
		dep := "ringbuf.h"
		if i == 0 {
			dep = "ringbuf.c"
		}
		p := make([]byte, 2+4+1+len(dep))
		p[0] = 0x80
		p[1] = 0xE9
		binary.LittleEndian.PutUint32(p[2:6], ts)
		p[6] = byte(len(dep))
		copy(p[7:], dep)
		out = append(out, makeOMFRecord(0x88, p)...)
	}

	// MODEND (0x8A)
	out = append(out, makeOMFRecord(0x8A, []byte{0x00})...)
	return out
}

func TestStripWatcomOMFTimestamps(t *testing.T) {
	// Golden check on a hand-computed COMENT(0x88) class 0xE9 record:
	// Header: 88 0B 00  Payload: 80 E9 [12 34 56 78] 03 'a' 'b' 'c'  Chksum
	// After zeroing timestamp bytes [5..8]:
	// Sum = 0x88 + 0x0B + 0x00 + 0x80 + 0xE9 + 0 + 0 + 0 + 0 + 0x03 + 0x61 + 0x62 + 0x63
	//     = 136 + 11 + 128 + 233 + 3 + 97 + 98 + 99 = 805 (0x325); (256 - 0x25) & 0xFF = 0xDB.
	goldenIn := []byte{
		0x88, 0x0B, 0x00, 0x80, 0xE9, 0x12, 0x34, 0x56, 0x78, 0x03, 'a', 'b', 'c', 0xC7,
		0x8A, 0x02, 0x00, 0x00, 0x74,
	}
	goldenWant := []byte{
		0x88, 0x0B, 0x00, 0x80, 0xE9, 0x00, 0x00, 0x00, 0x00, 0x03, 'a', 'b', 'c', 0xDB,
		0x8A, 0x02, 0x00, 0x00, 0x74,
	}
	gotGolden, changed, err := stripWatcomOMFTimestampsBytes(goldenIn)
	if err != nil || !changed || !bytes.Equal(gotGolden, goldenWant) {
		t.Fatalf("golden OMF strip mismatch: changed=%v err=%v got=%x want=%x", changed, err, gotGolden, goldenWant)
	}

	omfA := makeSyntheticOMF(0x50210000, 0x58123456)
	omfB := makeSyntheticOMF(0x5A998877, 0x5FABCDEF)
	if bytes.Equal(omfA, omfB) {
		t.Fatal("synthetic OMF inputs must differ before stripping")
	}

	cleanA, changedA, err := stripWatcomOMFTimestampsBytes(omfA)
	if err != nil {
		t.Fatalf("strip omfA: %v", err)
	}
	cleanB, changedB, err := stripWatcomOMFTimestampsBytes(omfB)
	if err != nil {
		t.Fatalf("strip omfB: %v", err)
	}
	if !changedA || !changedB {
		t.Fatalf("expected both OMF streams to report changed=true (got %v, %v)", changedA, changedB)
	}
	if !bytes.Equal(cleanA, cleanB) {
		t.Fatal("stripped OMF streams should be byte-identical")
	}

	// Second pass must be a no-op.
	cleanA2, changedA2, err := stripWatcomOMFTimestampsBytes(cleanA)
	if err != nil || changedA2 || !bytes.Equal(cleanA, cleanA2) {
		t.Fatalf("second pass should be idempotent (changed=%v err=%v)", changedA2, err)
	}
}

func TestStripWatcomLibTimestamps(t *testing.T) {
	const pageSize = 128
	buildLib := func(ts uint32) []byte {
		mod := makeSyntheticOMF(ts, ts+1)
		modPadded := ((len(mod) + pageSize - 1) / pageSize) * pageSize
		dictOff := pageSize + modPadded
		lib := make([]byte, dictOff+pageSize)
		// LIBHDR (0xF0): recLen = pageSize - 3, dictOffset at [3:7]
		lib[0] = 0xF0
		binary.LittleEndian.PutUint16(lib[1:3], uint16(pageSize-3))
		binary.LittleEndian.PutUint32(lib[3:7], uint32(dictOff))
		copy(lib[pageSize:], mod)
		lib[dictOff-1] = 0xF1 // LIBEND marker before dict
		return lib
	}

	libA := buildLib(0x50210000)
	libB := buildLib(0x5F112233)
	cleanA, changedA := stripWatcomLibTimestampsBytes(libA)
	cleanB, changedB := stripWatcomLibTimestampsBytes(libB)
	if !changedA || !changedB {
		t.Fatalf("expected both OMF libs to report changed=true (got %v, %v)", changedA, changedB)
	}
	if !bytes.Equal(cleanA, cleanB) {
		t.Fatal("stripped OMF libraries should be byte-identical")
	}

	// Bad pageSize (non-power-of-two) and out-of-range dictOffset must be safe no-ops.
	badPage := make([]byte, 64)
	badPage[0] = 0xF0
	binary.LittleEndian.PutUint16(badPage[1:3], 20) // pageSize=23
	if _, ch := stripWatcomLibTimestampsBytes(badPage); ch {
		t.Fatal("expected non-power-of-two pageSize to be a no-op")
	}
	badDict := make([]byte, 64)
	badDict[0] = 0xF0
	binary.LittleEndian.PutUint16(badDict[1:3], 13) // pageSize=16
	binary.LittleEndian.PutUint32(badDict[3:7], 9999)
	if _, ch := stripWatcomLibTimestampsBytes(badDict); ch {
		t.Fatal("expected out-of-range dictOffset to be a no-op")
	}
}

func makeArMember(name, mtime, uid, gid string, body []byte) []byte {
	hdr := make([]byte, 60)
	for i := range hdr {
		hdr[i] = ' '
	}
	copy(hdr[0:16], name)
	copy(hdr[16:28], mtime)
	copy(hdr[28:34], uid)
	copy(hdr[34:40], gid)
	copy(hdr[40:48], "100644")
	copy(hdr[48:58], strconv.Itoa(len(body)))
	hdr[58] = '`'
	hdr[59] = '\n'
	out := append(hdr, body...)
	if len(body)%2 == 1 {
		out = append(out, '\n')
	}
	return out
}

func TestStripArTimestamps(t *testing.T) {
	// Test archive with GNU symbol table ("/"), long-name table ("//"), odd-size and even-size members.
	buildAr := func(mtime, uid, gid string) []byte {
		var buf bytes.Buffer
		buf.WriteString("!<arch>\n")
		buf.Write(makeArMember("/", mtime, uid, gid, []byte{0, 0, 0, 0}))
		buf.Write(makeArMember("//", mtime, uid, gid, []byte("long_name.o/\n")))
		buf.Write(makeArMember("ringbuf.o/", mtime, uid, gid, []byte("hello"))) // odd size 5
		buf.Write(makeArMember("/0", mtime, uid, gid, []byte("even")))          // even size 4
		return buf.Bytes()
	}

	arA := buildAr("1700000001", "1000", "1000")
	arB := buildAr("1799999999", "0", "42")
	cleanA, changedA, err := stripArTimestampsBytes(arA)
	if err != nil {
		t.Fatalf("strip arA: %v", err)
	}
	cleanB, changedB, err := stripArTimestampsBytes(arB)
	if err != nil {
		t.Fatalf("strip arB: %v", err)
	}
	if !changedA || !changedB {
		t.Fatalf("expected both archives to change (got %v, %v)", changedA, changedB)
	}
	if !bytes.Equal(cleanA, cleanB) {
		t.Fatal("stripped archives should be byte-identical")
	}

	// Empty valid archive ("!<arch>\n") succeeds with changed=false.
	if _, ch, err := stripArTimestampsBytes([]byte("!<arch>\n")); err != nil || ch {
		t.Fatalf("empty archive: changed=%v err=%v", ch, err)
	}

	// Trailing junk in size field and truncated archive must error.
	badSize := append([]byte("!<arch>\n"), makeArMember("a.o/", "0", "0", "0", []byte("abcd"))...)
	copy(badSize[8+48:8+58], "4abc      ")
	if _, _, err := stripArTimestampsBytes(badSize); err == nil {
		t.Fatal("expected trailing junk in ar size field to error")
	}
	if _, _, err := stripArTimestampsBytes(arA[:len(arA)-2]); err == nil {
		t.Fatal("expected truncated ar archive to error")
	}
}

func TestWriteBuildArtifactsSafety(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"", ".", "..", "../evil.o", "/abs.o", "sub/file.o", `a\b.o`, BuildBreadcrumbFile, "build.json"} {
		err := WriteBuildArtifacts(dir, []BuildArtifactBlob{{
			Name:       bad,
			DataBase64: base64.StdEncoding.EncodeToString([]byte("x")),
		}}, nil)
		if err == nil {
			t.Fatalf("expected WriteBuildArtifacts to reject filename %q", bad)
		}
	}

	// Refuse writing into a non-empty directory without an existing BUILD.json.
	nonBuildDir := t.TempDir()
	userFile := filepath.Join(nonBuildDir, "important.txt")
	if err := os.WriteFile(userFile, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteBuildArtifacts(nonBuildDir, []BuildArtifactBlob{{
		Name:       "ringbuf.o",
		DataBase64: base64.StdEncoding.EncodeToString([]byte("obj")),
	}}, nil); err == nil {
		t.Fatal("expected WriteBuildArtifacts to refuse non-empty dir without BUILD.json")
	}
	if raw, err := os.ReadFile(userFile); err != nil || string(raw) != "keep me" {
		t.Fatalf("user file in refused dir was modified or deleted: %q err=%v", string(raw), err)
	}

	// Valid first write + rebuild removes stale artifact from prior BUILD.json only.
	bc1 := &BuildBreadcrumb{
		SchemaVersion:  BuildBreadcrumbSchemaVersion,
		Slice:          "ringbuf",
		Tier:           contract.CompliancePortable,
		Target:         BuildTargetNative,
		Lane:           lanes.LaneX8664GCC,
		ArtifactHashes: map[string]string{"old.o": "aaa", "ringbuf.o": "bbb"},
	}
	if err := WriteBuildArtifacts(dir, []BuildArtifactBlob{
		{Name: "old.o", DataBase64: base64.StdEncoding.EncodeToString([]byte("stale"))},
		{Name: "ringbuf.o", DataBase64: base64.StdEncoding.EncodeToString([]byte("v1"))},
	}, bc1); err != nil {
		t.Fatalf("first WriteBuildArtifacts failed: %v", err)
	}

	bc2 := &BuildBreadcrumb{
		SchemaVersion:  BuildBreadcrumbSchemaVersion,
		Slice:          "ringbuf",
		Tier:           contract.CompliancePortable,
		Target:         BuildTargetNative,
		Lane:           lanes.LaneX8664GCC,
		ArtifactHashes: map[string]string{"ringbuf.o": "ccc"},
	}
	if err := WriteBuildArtifacts(dir, []BuildArtifactBlob{
		{Name: "ringbuf.o", DataBase64: base64.StdEncoding.EncodeToString([]byte("v2"))},
	}, bc2); err != nil {
		t.Fatalf("second WriteBuildArtifacts failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.o")); !os.IsNotExist(err) {
		t.Fatalf("expected stale artifact old.o to be removed, err=%v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "ringbuf.o"))
	if err != nil || string(got) != "v2" {
		t.Fatalf("unexpected artifact content: %q (err=%v)", string(got), err)
	}

	// Symlink destination inside an existing build dir must be refused.
	victim := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(victim, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	symPath := filepath.Join(dir, "sym.o")
	if err := os.Symlink(victim, symPath); err != nil {
		t.Fatal(err)
	}
	if err := WriteBuildArtifacts(dir, []BuildArtifactBlob{{
		Name:       "sym.o",
		DataBase64: base64.StdEncoding.EncodeToString([]byte("evil")),
	}}, bc2); err == nil {
		t.Fatal("expected WriteBuildArtifacts to reject symlink target")
	}
	if raw, err := os.ReadFile(victim); err != nil || string(raw) != "untouched" {
		t.Fatalf("symlink victim was clobbered: %q err=%v", string(raw), err)
	}
}

func TestFormatBuildHuman(t *testing.T) {
	out := FormatBuildHuman(BuildReport{
		Status:     diag.StatusPass,
		Slice:      "ringbuf",
		Tier:       contract.CompliancePortable,
		Target:     BuildTargetNative,
		Lane:       lanes.LaneX8664GCC,
		Summary:    "built ringbuf for native (x86_64-gcc): 2 artifact(s)",
		OutDir:     "build/ringbuf/native",
		Breadcrumb: "build/ringbuf/native/BUILD.json",
		Artifacts:  []string{"libringbuf.a", "ringbuf.o"},
	})
	for _, want := range []string{"tartarus build [pass]", "slice=ringbuf", "tier=portable", "lane=x86_64-gcc", "libringbuf.a"} {
		if !strings.Contains(out, want) {
			t.Fatalf("FormatBuildHuman missing %q in:\n%s", want, out)
		}
	}
}

func copySliceWithMtime(t *testing.T, srcDir string, mtime time.Time) string {
	t.Helper()
	dst := t.TempDir()
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatalf("read %s: %v", srcDir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(srcDir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		p := filepath.Join(dst, e.Name())
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatalf("chtimes %s: %v", p, err)
		}
	}
	return dst
}

// TestBuildRingbufSandboxReproducible verifies CP 4.13 end-to-end inside the
// sandbox container for native, dos, and sparc: each target produces artifacts
// and a valid BUILD.json breadcrumb, and two separate builds with different
// source file mtimes (spanning years, defeating 2s DOS timestamp granularity)
// yield identical SHA-256 digests for every artifact.
func TestBuildRingbufSandboxReproducible(t *testing.T) {
	img, ok := sandboxImageForAdoptTest(t)
	if !ok {
		t.Skip("Docker or tartarus:dev image not available; skipping sandbox build test")
	}

	ringbufDir, err := filepath.Abs(filepath.Join("..", "..", "examples", "ringbuf"))
	if err != nil {
		t.Fatalf("resolve examples/ringbuf: %v", err)
	}
	srcOld := copySliceWithMtime(t, ringbufDir, time.Date(2020, 1, 2, 3, 4, 6, 0, time.UTC))
	srcNew := copySliceWithMtime(t, ringbufDir, time.Date(2026, 7, 8, 9, 10, 12, 0, time.UTC))

	wantLane := map[string]string{
		BuildTargetNative: lanes.LaneX8664GCC,
		BuildTargetDOS:    lanes.LaneDOS16,
		BuildTargetSPARC:  lanes.LaneLeon3Bare,
	}

	ctx := context.Background()
	for _, tgt := range BuildTargets {
		t.Run(tgt, func(t *testing.T) {
			runOnce := func(srcDir, outDir string) map[string]string {
				raw, runErr := docker.RunInSandboxRawWithDeps(ctx, img, srcDir, nil,
					"build", "--target", tgt)
				if runErr != nil {
					t.Fatalf("sandbox build %s failed: %v\nraw=%s", tgt, runErr, string(raw))
				}
				var payload BuildSandboxPayload
				if err := json.Unmarshal(raw, &payload); err != nil {
					t.Fatalf("decode payload for %s: %v\nraw=%s", tgt, err, string(raw))
				}
				if payload.Report.Status != diag.StatusPass {
					t.Fatalf("build %s status = %q: %s", tgt, payload.Report.Status, payload.Report.Summary)
				}
				bc := payload.Breadcrumb
				if bc == nil {
					t.Fatalf("build %s missing breadcrumb", tgt)
				}
				if bc.SchemaVersion != BuildBreadcrumbSchemaVersion {
					t.Fatalf("build %s schema_version = %d, want %d", tgt, bc.SchemaVersion, BuildBreadcrumbSchemaVersion)
				}
				if bc.Tier != contract.CompliancePortable || bc.Target != tgt || bc.Lane != wantLane[tgt] {
					t.Fatalf("build %s breadcrumb mismatch: tier=%q target=%q lane=%q", tgt, bc.Tier, bc.Target, bc.Lane)
				}
				if bc.Arch == "" || bc.DataModel == "" || bc.Endian == "" || bc.CompilerVersion == "" {
					t.Fatalf("build %s incomplete provenance fields: %+v", tgt, bc)
				}
				if len(bc.Flags) == 0 || len(bc.ReproFlags) == 0 || len(bc.SourceHashes) == 0 {
					t.Fatalf("build %s empty flags/repro/sources: %+v", tgt, bc)
				}
				if len(payload.Artifacts) < 2 {
					t.Fatalf("build %s expected >=2 artifacts (object + archive), got %d", tgt, len(payload.Artifacts))
				}
				if err := WriteBuildArtifacts(outDir, payload.Artifacts, bc); err != nil {
					t.Fatalf("write artifacts %s: %v", tgt, err)
				}
				hashes := make(map[string]string, len(payload.Artifacts))
				for _, blob := range payload.Artifacts {
					data, err := os.ReadFile(filepath.Join(outDir, blob.Name))
					if err != nil {
						t.Fatalf("read artifact %s: %v", blob.Name, err)
					}
					sum := sha256.Sum256(data)
					h := hex.EncodeToString(sum[:])
					hashes[blob.Name] = h
					if bc.ArtifactHashes[blob.Name] != h {
						t.Fatalf("BUILD.json artifact_hashes[%s] = %q, actual %q", blob.Name, bc.ArtifactHashes[blob.Name], h)
					}
				}
				return hashes
			}

			out1 := filepath.Join(t.TempDir(), "run1")
			out2 := filepath.Join(t.TempDir(), "run2")
			hashes1 := runOnce(srcOld, out1)
			hashes2 := runOnce(srcNew, out2)

			if len(hashes1) != len(hashes2) {
				t.Fatalf("artifact count mismatch for %s: %d vs %d", tgt, len(hashes1), len(hashes2))
			}
			for name, h1 := range hashes1 {
				h2, exists := hashes2[name]
				if !exists {
					t.Fatalf("artifact %s missing on second %s build", name, tgt)
				}
				if h1 != h2 {
					t.Fatalf("artifact %s on %s is not reproducible across mtimes: %s vs %s", name, tgt, h1, h2)
				}
			}
		})
	}
}

func TestRemapWatcomObjectPaths(t *testing.T) {
	record := func(typ byte, payload []byte) []byte {
		r := []byte{typ, 0, 0}
		binary.LittleEndian.PutUint16(r[1:3], uint16(len(payload)+1))
		r = append(r, payload...)
		var sum byte
		for _, b := range r {
			sum += b
		}
		return append(r, 0-sum)
	}
	name := "/tmp/build.x1/src/a.c"
	theadr := record(0x80, append([]byte{byte(len(name))}, name...))
	modend := record(0x8a, []byte{0x00})
	obj := append(append(append([]byte{}, theadr...), modend...), 0, 0, 0, 0)
	path := filepath.Join(t.TempDir(), "a.obj")
	if err := os.WriteFile(path, obj, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := remapWatcomObjectPaths(path, strings.NewReplacer("/tmp/build.x1/src/", "/workspace/src/")); err != nil {
		t.Fatalf("padding after MODEND must be kept, got %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	newName := "/workspace/src/a.c"
	want := append(append(record(0x80, append([]byte{byte(len(newName))}, newName...)), modend...), 0, 0, 0, 0)
	if !bytes.Equal(got, want) {
		t.Fatalf("remapped object\n got %x\nwant %x", got, want)
	}
	if err := os.WriteFile(path, append(append([]byte{}, theadr...), 0x80), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := remapWatcomObjectPaths(path, strings.NewReplacer()); err == nil {
		t.Fatal("trailing bytes without MODEND must fail")
	}
}
