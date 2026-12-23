//go:build !linux

package confine

import "errors"

// Domain needs Landlock; the runner only ever runs on Linux.
type Domain struct{}

// New fails: without Landlock a gate keeps the whole image in its key.
func New([]string) (*Domain, error) { return nil, errors.New("confine: needs Linux") }

// Close does nothing.
func (d *Domain) Close() {}

func (d *Domain) do(f func() error) error { return f() }
