// Package l5timing is the per-program timing channel of L5 (CP 7.19f).
//
// Each L5 program appends one JSON line when it starts and one when it
// ends to the run's timing file. The file lives in the sandbox's output
// directory (container tmpfs), never on stdout: a sandbox timeout drops
// stdout, so the host reads this file with `docker exec` before it removes
// the container and names the harnesses that never finished.
package l5timing

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// FileEnv names the timing file. Unset, programs record nothing (a
	// host-local run has no sandbox to time out).
	FileEnv = "TARTARUS_L5_TIMING_FILE"
	// SandboxFile is the timing file in every sandbox container: in the
	// container's writable /tmp, so it needs no host mount.
	SandboxFile = "/tmp/tartarus-out/l5-timing.jsonl"
	// StderrEnv=1 asks the runner to echo the timing file's JSONL lines to
	// stderr prefixed by StderrPrefix on exit, so a host caller that sets
	// FileEnv receives every record without mounting a host file writable.
	StderrEnv = "TARTARUS_L5_TIMING_STDERR"
	// StderrPrefix marks echoed timing records on runner stderr.
	StderrPrefix = "TARTARUS_L5_TIMING:"
)

// Event values of a Record.
const (
	EventStart = "start"
	EventEnd   = "end"
)

// Record is one line of the timing file. A start line carries ID, slice,
// harness, backend and StartMs; the end line repeats them and adds EndMs,
// ElapsedMs and Status.
type Record struct {
	ID        int64  `json:"id"`
	Event     string `json:"event"`
	Slice     string `json:"slice"`
	Harness   string `json:"harness"`
	Backend   string `json:"backend"`
	Form      string `json:"form,omitempty"`
	StartMs   int64  `json:"start_unix_ms"`
	EndMs     int64  `json:"end_unix_ms,omitempty"`
	ElapsedMs int64  `json:"elapsed_ms,omitempty"`
	Status    string `json:"status,omitempty"`
}

var (
	mu     sync.Mutex
	nextID int64
)

// NewID returns an ID no other program has: the process ID in the high
// half, so two processes writing one file never share an ID.
func NewID() int64 {
	mu.Lock()
	defer mu.Unlock()
	nextID++
	return int64(os.Getpid())<<32 | nextID&0xFFFFFFFF
}

// Path is the timing file this process writes, "" when none.
func Path() string {
	return strings.TrimSpace(os.Getenv(FileEnv))
}

// Append writes r as one line to path and closes the file, so the line is
// in the file before the program it describes runs on (or after it ended).
// An empty path records nothing.
func Append(path string, r Record) error {
	if path == "" {
		return nil
	}
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Unfinished returns the programs with a start line and no end line, the
// longest-running first. Lines that do not parse are ignored (a line cut
// by the timeout).
func Unfinished(data []byte) []Record {
	started := map[int64]Record{}
	ended := map[int64]bool{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			continue
		}
		switch r.Event {
		case EventStart:
			started[r.ID] = r
		case EventEnd:
			ended[r.ID] = true
		}
	}
	var out []Record
	for id, r := range started {
		if !ended[id] {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartMs != out[j].StartMs {
			return out[i].StartMs < out[j].StartMs
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// DescribeTimeout names every unfinished program of a timing file and how
// long it had run at now, or returns "" when every program finished.
func DescribeTimeout(data []byte, now time.Time) string {
	open := Unfinished(data)
	if len(open) == 0 {
		return ""
	}
	parts := make([]string, 0, len(open))
	for _, r := range open {
		elapsed := now.Sub(time.UnixMilli(r.StartMs)).Round(100 * time.Millisecond)
		if elapsed < 0 {
			elapsed = 0
		}
		parts = append(parts, fmt.Sprintf("%s (slice %s, backend %s) after %s", r.Harness, r.Slice, r.Backend, elapsed))
	}
	noun := "harness"
	if len(parts) > 1 {
		noun = "harnesses"
	}
	return fmt.Sprintf("unfinished L5 %s: %s", noun, strings.Join(parts, "; "))
}

// FlushToStderr echoes each line of path to os.Stderr prefixed with
// StderrPrefix when StderrEnv is "1". A missing file is a no-op.
func FlushToStderr(path string) {
	if path == "" || strings.TrimSpace(os.Getenv(StderrEnv)) != "1" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			fmt.Fprintln(os.Stderr, StderrPrefix+line)
		}
	}
}

// ForwardFromStderr parses StderrPrefix-marked records from runner stderr and
// appends them to hostPath.
func ForwardFromStderr(hostPath string, stderr []byte) {
	if hostPath == "" || len(stderr) == 0 {
		return
	}
	sc := bufio.NewScanner(bytes.NewReader(stderr))
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		raw, ok := strings.CutPrefix(sc.Text(), StderrPrefix)
		if !ok {
			continue
		}
		var r Record
		if json.Unmarshal([]byte(raw), &r) == nil {
			_ = Append(hostPath, r)
		}
	}
}
