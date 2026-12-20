// Package slicetest holds the Go tests of the C slices themselves (CP 8.21i):
// tests that build or read core slices, runtimes and fixtures through the
// host compiler, the lint or another Tartarus package, and that call no code
// of internal/gates. They lived in internal/gates until CP 8.21i; here a
// gate-code edit no longer re-runs them, and go test ./... runs them beside
// the gate tests. TestSliceTestNoGates fails if this package ever imports
// internal/gates, directly or through another package.
//
// The few declarations these tests share with internal/gates are copied in
// copies_test.go (and f64mul_test.go, nocore_linux_test.go);
// TestSliceTestCopiesMatch in internal/gates fails when a copy and its
// original differ.
package slicetest
