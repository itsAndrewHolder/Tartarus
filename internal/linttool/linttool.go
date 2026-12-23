// Package linttool runs tartarus-lint for the layers that only use its answers
// (CP 9.13e, docs/gate-keys.md §1). Layers 2 to 5 ask it where the assertions
// and constants of a slice are and which functions are hot, and build from the
// answers. Their cache keys leave the tool out; a stored result keeps the
// answers it was built from instead, and is reused under another tartarus-lint
// only when that one gives the same answers to the same questions.
//
// Every such run goes through Output or Note. Inside a verify invocation tartarus-lint
// is a denied file (internal/confine) for every other command, so a run that
// is not recorded here fails instead of going unnoticed.
package linttool

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/confine"
)

// Bin is the tool's name on the image's PATH.
const Bin = "tartarus-lint"

// Log records the answers one verify invocation was built from, by topic.
type Log struct {
	mu     sync.Mutex
	topics map[string][]string
	// domain is where the tool runs: the invocation's, plus the tool itself.
	domain *confine.Domain
	mask   func([]byte) []byte
}

// NewLog returns an empty log. The tool runs in domain (nil: unconfined); mask
// removes from an answer what differs between two runs of one build (the
// random part of a temporary directory's name).
func NewLog(domain *confine.Domain, mask func([]byte) []byte) *Log {
	return &Log{topics: map[string][]string{}, domain: domain, mask: mask}
}

type logKey struct{}

type topicLog struct {
	log   *Log
	topic string
}

// With returns a context whose lint runs are recorded in log under topic. The
// topic counts as asked even when no file needs a question; only "" (an answer
// that belongs to no topic) appears once it has one. A nil log records nothing.
func With(ctx context.Context, log *Log, topic string) context.Context {
	if log == nil {
		return ctx
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	if _, ok := log.topics[topic]; !ok && topic != "" {
		log.topics[topic] = nil
	}
	return context.WithValue(ctx, logKey{}, topicLog{log, topic})
}

// Topic is With for a context that already records: the same log, another
// topic.
func Topic(ctx context.Context, topic string) context.Context {
	t, _ := ctx.Value(logKey{}).(topicLog)
	return With(ctx, t.log, topic)
}

// Answers returns one digest per topic, over its answers in the order they were
// given.
func (l *Log) Answers() map[string]string {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string]string, len(l.topics))
	for topic, lines := range l.topics {
		sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
		out[topic] = hex.EncodeToString(sum[:])
	}
	return out
}

// Confined is the context a recorded run's command starts in: the
// invocation's domain with tartarus-lint allowed.
func Confined(ctx context.Context) context.Context {
	if t, _ := ctx.Value(logKey{}).(topicLog); t.log != nil {
		return confine.With(ctx, t.log.domain)
	}
	return ctx
}

// Output runs tartarus-lint, records the answer and returns its standard
// output and standard error. mode is the option that says what is asked, files
// the sources, flags the compiler flags after "--".
func Output(ctx context.Context, mode, files, flags []string) (stdout []byte, stderr string, err error) {
	cmd := exec.CommandContext(ctx, Bin, Args(mode, files, flags)...)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	stdout, err = confine.Output(Confined(ctx), cmd)
	Note(ctx, mode, files, stdout, err)
	return stdout, errBuf.String(), err
}

// Args is the tool's command line.
func Args(mode, files, flags []string) []string {
	return append(append(append(append([]string(nil), mode...), files...), "--"), flags...)
}

// Note records one answer, for a caller that runs the tool itself.
func Note(ctx context.Context, mode, files []string, stdout []byte, err error) {
	t, _ := ctx.Value(logKey{}).(topicLog)
	if t.log == nil {
		return
	}
	h := sha256.New()
	fmt.Fprintf(h, "%q", mode)
	for _, f := range files {
		fmt.Fprintf(h, " %q", filepath.Base(f))
	}
	if t.log.mask != nil {
		stdout = t.log.mask(stdout)
	}
	fmt.Fprintf(h, " failed=%t %d:%s", err != nil, len(stdout), stdout)
	t.log.mu.Lock()
	defer t.log.mu.Unlock()
	t.log.topics[t.topic] = append(t.log.topics[t.topic], hex.EncodeToString(h.Sum(nil)))
}
