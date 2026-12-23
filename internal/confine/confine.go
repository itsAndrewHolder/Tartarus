// Package confine runs a gate's tools without the image files the gate's
// cache key leaves out (CP 9.13e, docs/gate-keys.md §1). A narrowed key says
// "this verdict does not depend on /opt/watcom"; the kernel makes that true: a
// process started through Run or Output cannot open a denied file, whatever
// the slice's own test program does. The mechanism is Landlock, which needs
// no privilege and which a child process can never undo.
package confine

import (
	"context"
	"os/exec"
)

type domainKey struct{}

// With returns a context whose tools run inside d. A nil d confines nothing.
func With(ctx context.Context, d *Domain) context.Context {
	return context.WithValue(ctx, domainKey{}, d)
}

// From is the context's domain, or nil.
func From(ctx context.Context) *Domain {
	d, _ := ctx.Value(domainKey{}).(*Domain)
	return d
}

// Run is cmd.Run inside the context's domain.
func Run(ctx context.Context, cmd *exec.Cmd) error {
	return From(ctx).do(cmd.Run)
}

// Output is cmd.Output inside the context's domain.
func Output(ctx context.Context, cmd *exec.Cmd) ([]byte, error) {
	var out []byte
	err := From(ctx).do(func() error {
		var err error
		out, err = cmd.Output()
		return err
	})
	return out, err
}
