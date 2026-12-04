package docker

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// digestPinRe matches an image reference pinned by a sha256 digest: name[:tag]@sha256:<64 hex>.
var digestPinRe = regexp.MustCompile(`@sha256:[0-9a-fA-F]{64}$`)

// downloadCmdRe finds a wget/curl invocation as a command word.
var downloadCmdRe = regexp.MustCompile(`(?i)(?:^|[^\w./-])(wget|curl)[ \t]`)

var sha256CheckRe = regexp.MustCompile(`sha256sum[ \t]+-c\b`)

var urlRe = regexp.MustCompile(`https?://`)

// TestDockerfilePinned enforces reproducible inputs in docker/Dockerfile (CP 0.2):
//   - every FROM image is "scratch" or carries an @sha256:<64 hex> digest;
//   - every RUN that downloads with wget/curl (a URL follows the command in the
//     same command segment) also verifies with "sha256sum -c" in that RUN.
//
// DOCKERFILE_PATH points the test at another file (used to prove it fails).
func TestDockerfilePinned(t *testing.T) {
	path := dockerfilePath(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read dockerfile %s: %v", path, err)
	}

	for _, ins := range dockerfileInstructions(string(data)) {
		fields := strings.Fields(ins.text)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "FROM":
			checkFrom(t, path, ins, fields)
		case "RUN":
			checkRun(t, path, ins, fields)
		}
	}
}

func checkFrom(t *testing.T, path string, ins instruction, fields []string) {
	t.Helper()

	idx := 1
	for idx < len(fields) && strings.HasPrefix(fields[idx], "--") {
		idx++
	}
	if idx >= len(fields) {
		t.Errorf("%s:%d: FROM with no image reference", path, ins.line)
		return
	}
	image := fields[idx]
	if strings.EqualFold(image, "scratch") {
		return
	}
	if !digestPinRe.MatchString(image) {
		t.Errorf("%s:%d: FROM image %q is not pinned by digest (want %s@sha256:<64 hex>)",
			path, ins.line, image, image)
	}
}

func checkRun(t *testing.T, path string, ins instruction, fields []string) {
	t.Helper()

	run := strings.TrimSpace(ins.text[len(fields[0]):])
	if run == "" {
		return
	}
	downloads := false
	for _, seg := range splitCommandSegments(run) {
		if segmentDownloads(seg) {
			downloads = true
			break
		}
	}
	if downloads && !sha256CheckRe.MatchString(run) {
		t.Errorf("%s:%d: RUN downloads with wget/curl but has no \"sha256sum -c\" check in the same RUN",
			path, ins.line)
	}
}

// segmentDownloads reports whether a shell segment runs wget/curl followed by
// an http(s) URL. A bare "wget" or "curl" in an apt-get install list has no
// URL in its segment and is not a download.
func segmentDownloads(seg string) bool {
	for _, loc := range downloadCmdRe.FindAllStringSubmatchIndex(seg, -1) {
		if urlRe.MatchString(seg[loc[1]:]) {
			return true
		}
	}
	return false
}

// splitCommandSegments splits a shell command on &&, || and ;. Pipes are kept
// inside a segment so "wget -qO- URL | gpg --dearmor" keeps its URL.
func splitCommandSegments(s string) []string {
	var segs []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if strings.HasPrefix(s[i:], "&&") || strings.HasPrefix(s[i:], "||") {
			segs = append(segs, cur.String())
			cur.Reset()
			i++
			continue
		}
		if s[i] == ';' {
			segs = append(segs, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	return append(segs, cur.String())
}

type instruction struct {
	line int
	text string
}

// dockerfileInstructions joins backslash-continued lines into logical
// instructions with the 1-based line where each starts. Blank lines and
// comments are dropped.
func dockerfileInstructions(data string) []instruction {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")

	var out []instruction
	var buf []string
	startLine := 0
	inComment := false

	for i, raw := range lines {
		trimmed := strings.TrimRight(raw, " \t")
		continued := strings.HasSuffix(trimmed, `\`)
		piece := strings.TrimSuffix(trimmed, `\`)

		if inComment {
			inComment = continued
			continue
		}
		if len(buf) == 0 {
			stripped := strings.TrimSpace(piece)
			if stripped == "" {
				continue
			}
			if strings.HasPrefix(stripped, "#") {
				inComment = continued
				continue
			}
			startLine = i + 1
		}
		buf = append(buf, piece)
		if !continued {
			out = append(out, instruction{line: startLine, text: strings.Join(strings.Fields(strings.Join(buf, " ")), " ")})
			buf = nil
		}
	}
	if len(buf) > 0 {
		out = append(out, instruction{line: startLine, text: strings.Join(strings.Fields(strings.Join(buf, " ")), " ")})
	}
	return out
}

// dockerfilePath returns $DOCKERFILE_PATH when set, otherwise docker/Dockerfile
// under the module root (the nearest ancestor directory with go.mod).
func dockerfilePath(t *testing.T) string {
	t.Helper()

	if env := strings.TrimSpace(os.Getenv("DOCKERFILE_PATH")); env != "" {
		p, err := filepath.Abs(env)
		if err != nil {
			t.Fatalf("resolve DOCKERFILE_PATH %q: %v", env, err)
		}
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("DOCKERFILE_PATH %q: %v", p, err)
		}
		return p
	}

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "docker", "Dockerfile")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repo root (go.mod) above %s; set DOCKERFILE_PATH", dir)
		}
		dir = parent
	}
}
