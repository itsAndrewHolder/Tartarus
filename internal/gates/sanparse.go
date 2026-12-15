package gates

import (
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// maxRestFrames bounds how many secondary frames ParseSanitizerTrace reports,
// so a deeply recursive crash cannot flood related[].
const maxRestFrames = 10

// sanitizerHeadlineMarkers identify the headline line of a sanitizer report
// (CP 2.1, D4). Order only matters for lines carrying several markers.
var sanitizerHeadlineMarkers = []string{
	"ERROR: AddressSanitizer",
	"WARNING: MemorySanitizer",
	"WARNING: ThreadSanitizer",
	"ERROR: LeakSanitizer",
	"TypeSanitizer",
	"runtime error:",
}

var (
	// sanitizerPIDRe matches the "==123==" pid prefix sanitizer runtimes add.
	sanitizerPIDRe = regexp.MustCompile(`^==\d+==`)
	// sanitizerFrameRe matches a stack frame line: "#0 <body>".
	sanitizerFrameRe = regexp.MustCompile(`^#(\d+)\s*(.*)$`)
	// sanitizerAddrRe matches a frame address token ("0x55a6e01528ed").
	sanitizerAddrRe = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)
	// sanitizerBuildIDRe matches the trailing "(BuildId: ...)" annotation.
	sanitizerBuildIDRe = regexp.MustCompile(`\s*\(BuildId:[^)]*\)`)
	// sanitizerLocTokenRe matches one frame token carrying file:line[:col].
	// ASan/MSan/UBSan write "#0 0xADDR in f /src/f.c:9:12"; TSan writes
	// "#0 f /src/f.c:15:5" (no address, no "in").
	sanitizerLocTokenRe = regexp.MustCompile(`^(.+?):(\d+)(?::(\d+))?$`)
	// sanitizerRuntimeErrRe matches a UBSan location headline, which is itself
	// a location: "/workspace/src/uwrap.c:4:14: runtime error: ...".
	sanitizerRuntimeErrRe = regexp.MustCompile(`^(.+?):(\d+)(?::(\d+))?:\s*(runtime error:.*)$`)
)

// ParseSanitizerTrace extracts the first in-slice location of a sanitizer
// report (CP 2.1, D4) plus the remaining frames as related locations.
//
// Both ASan/MSan/UBSan frames ("#0 0xADDR in f /workspace/src/f.c:9:12") and
// TSan frames ("#0 f /workspace/src/f.c:15:5") are understood, from every
// stack in the report, in order of appearance. A UBSan "runtime error:"
// headline is treated as a location too, so it wins as primary and is never
// repeated in rest.
//
// Paths are normalised by stripping tmpDir+"/" and then diag.CleanSlicePath. A
// location is in-slice iff the cleaned path is non-empty, relative, and is not
// a "<...>" or "??" placeholder; absolute paths (/usr/..., /lib/...,
// /opt/tartarus/...) stay out of slice. Frame numbers are not reset between
// stacks in TSan reports, which is fine: order of appearance is all that is
// used.
func ParseSanitizerTrace(out, tmpDir string) (primary *diag.Location, rest []diag.Location) {
	frames := make([]diag.Location, 0, 8)
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		line = sanitizerPIDRe.ReplaceAllString(line, "")
		if m := sanitizerRuntimeErrRe.FindStringSubmatch(line); m != nil {
			frames = append(frames, diag.Location{
				File:    normaliseTracePath(m[1], tmpDir),
				Line:    traceInt(m[2]),
				Column:  traceInt(m[3]),
				Message: strings.TrimSpace(m[4]),
			})
			continue
		}
		if m := sanitizerFrameRe.FindStringSubmatch(line); m != nil {
			frames = append(frames, parseSanitizerFrame(m[1], m[2], tmpDir))
		}
	}

	for i := range frames {
		if inSliceTracePath(frames[i].File) && !sanitizerRuntimeFrame(frames[i]) {
			loc := frames[i]
			primary = &loc
			break
		}
	}

	for _, f := range frames {
		if len(rest) >= maxRestFrames {
			break
		}
		if primary != nil && sameTraceLocation(f, *primary) {
			continue
		}
		rest = append(rest, f)
	}
	return primary, rest
}

// sanitizerHeadline returns the first line of out that names a sanitizer
// finding, trimmed and without the leading "==123==" pid prefix; "" when the
// output carries no such line.
func sanitizerHeadline(out string) string {
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		for _, marker := range sanitizerHeadlineMarkers {
			if strings.Contains(line, marker) {
				return strings.TrimSpace(sanitizerPIDRe.ReplaceAllString(line, ""))
			}
		}
	}
	return ""
}

// parseSanitizerFrame turns the body of one "#N ..." line into a location.
// Frames without file:line (libc, ld.so, runtime modules) keep File empty and
// carry their module text in Message.
func parseSanitizerFrame(num, body, tmpDir string) diag.Location {
	fields := strings.Fields(body)
	if len(fields) > 0 && sanitizerAddrRe.MatchString(fields[0]) {
		fields = fields[1:]
	}
	if len(fields) > 0 && fields[0] == "in" {
		fields = fields[1:]
	}
	for i, tok := range fields {
		m := sanitizerLocTokenRe.FindStringSubmatch(tok)
		if m == nil {
			continue
		}
		msg := "#" + num
		if i > 0 {
			msg += " " + strings.Join(fields[:i], " ")
		}
		return diag.Location{
			File:    normaliseTracePath(m[1], tmpDir),
			Line:    traceInt(m[2]),
			Column:  traceInt(m[3]),
			Message: msg,
		}
	}

	msg := "#" + num
	if len(fields) > 0 {
		msg += " " + strings.Join(fields, " ")
	}
	return diag.Location{Message: strings.TrimSpace(sanitizerBuildIDRe.ReplaceAllString(msg, ""))}
}

// normaliseTracePath turns a frame path into a slice-relative path: a tmpDir
// prefix (when known) is stripped before diag.CleanSlicePath does the rest.
func normaliseTracePath(raw, tmpDir string) string {
	p := strings.TrimSpace(raw)
	p = strings.TrimPrefix(p, "(")
	p = strings.TrimSuffix(p, ")")
	if tmpDir != "" {
		p = strings.TrimPrefix(p, strings.TrimRight(tmpDir, "/")+"/")
	}
	return diag.CleanSlicePath(p)
}

// inSliceTracePath reports whether p names a file inside the slice under test.
func inSliceTracePath(p string) bool {
	if p == "" || strings.HasPrefix(p, "<") || strings.HasPrefix(p, "??") || strings.Contains(p, "\\") {
		return false
	}
	if len(p) >= 2 && p[1] == ':' {
		return false
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "../") {
		return false
	}
	return true
}

// sanitizerRuntimeFrame reports a frame inside the sanitizer runtime itself
// (CP 8.16). LLVM's prebuilt runtime records relative build paths
// ("build-llvm/.../compiler-rt/lib/asan/asan_interceptors_memintrinsics.cpp"),
// which inSliceTracePath alone would take for a slice file, so an overflow
// inside an intercepted memcpy was placed in the runtime instead of at the
// slice's call. A frame is the runtime's when its path has a compiler-rt or
// libsanitizer directory, or its function name starts with "__": C reserves
// such names for the implementation, so no slice defines one.
func sanitizerRuntimeFrame(loc diag.Location) bool {
	for _, seg := range strings.Split(path.Clean(loc.File), "/") {
		if seg == "compiler-rt" || seg == "libsanitizer" {
			return true
		}
	}
	fields := strings.Fields(loc.Message)
	return len(fields) >= 2 && strings.HasPrefix(fields[0], "#") && strings.HasPrefix(fields[1], "__")
}

// sameTraceLocation reports whether two locations point at the same file
// position; used to keep the primary frame out of rest.
func sameTraceLocation(a, b diag.Location) bool {
	return a.File == b.File && a.Line == b.Line && a.Column == b.Column
}

// traceInt parses a frame number field, defaulting to 0 when absent.
func traceInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}
