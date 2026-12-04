// Package ledger holds the foreign-dependency ledger checks (CP 0.9, Q26).
//
// The ledger itself is data: docs/foreign-deps.json, rendered to
// docs/foreign-deps.md by scripts/gen-foreign-deps-md.sh. The tests in this
// package make it enforceable: every apt package, download and base image in
// docker/Dockerfile must be covered by an entry, every entry must be well
// formed, and no LLVM-based component may newly enter the image.
package ledger
