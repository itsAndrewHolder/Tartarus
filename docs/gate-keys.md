# Gate keys: what the caches key on, the runner's place, per-gate code keys

Hand-written design note (CP 7.19d, Rev 8.3 Q4: S.1 with S.2 under one key design).
CP 7.19d implements the runner part; CP 7.19e implements the per-gate code key.
Cards 7.19d and 7.19e name `docs/impl/gate-keys.md`; that folder holds only generated
lane profiles (`TestImplProfile` refuses any other file there), so the note lives here.

## 1. The two caches today (after CP 7.19d)

**Gate cache** (`internal/gates/cache.go`). One entry per gate and per layer invocation,
`<cache>/gates/<key>.json`, where `<cache>` is `TARTARUS_CACHE_DIR` or
`$HOME/.cache/tartarus`. `Key(in, gate)` is the sha256 of the JSON of
`{Version: gateCacheVersion, Slice: CacheInput, Gate: name}`. `CacheInput` holds:

| Field | Source | Covers |
| :- | :- | :- |
| `Tree` | `CacheTreeDigest(slice)`: every file and mode, `.tartarus-state.json` and `assert_sites.json` skipped | the slice inputs (including `tartarus.json`) |
| `Image` | `docker.InspectVerifyImage`: the immutable image ID | the pinned lane toolchains |
| `Runner` *(new, CP 7.19d; version 5)* | `docker.ResolveRunner().Digest`: sha256 of the mounted runner file | the code that runs every gate in the sandbox |
| `HostBinary` | sha256 of `os.Executable()` | the host side: report merge, ratchet, gate selection |
| `SDK` | `CacheSDKDigest(~/.cache/tartarus/msvc-sdk)` when present | the opt-in Windows SDK lane |
| `Dependencies` | `CacheTreeDigest` of each `/deps/<name>` mount | dependency slices |
| `Compliance`, `Std`, `LintDialect`, `GCCDriver`, `ClangDriver`, `Pedantic`, `Flags` | the manifest and the verify argv (plus formal timeout and the L5 skip mode) | the gate's configuration |
| `SandboxCPUs`, `SandboxMemory`, `L5Jobs`, `Island`, `BenchCPU` | `envcfg` | the resources the verdict was reached with |

Only a passing report with no diagnostics is stored (`cacheableReport`); `L4-bench` never is;
skips only with an allow-listed reason. A missing key part (no host digest, no runner) means
no key: nothing is read or stored.

**Proof cache** (`internal/gates/proofcache.go`). One entry per L5 program run,
`<proofs>/v1/<image>/<slice>/<key>.json` under `TARTARUS_PROOF_DIR` or
`$HOME/.cache/tartarus/proofs`. `proofKeyInput` holds the schema, the engine and its
`--version` output, the image ID, the formal timeout, the step, the root-tree digests taken
before any program ran (`Roots`, the generated harness files included), the sites table, the
normalized argv and extra arguments, and the digest of every file or outside tree the argv
names (`Files`). Only exit 0 without timeout or signal is stored.

## 2. The runner's place (S.1, CP 7.19d)

- **Built on the host.** `make build` runs `go run ./internal/docker/installrunner`, which
  builds `cmd/tartarus-runner` with the one definition of the flags
  (`internal/docker.RunnerBuildEnv`, `RunnerBuildArgs`: `CGO_ENABLED=0 GOOS=linux
  GOARCH=amd64 go build -trimpath -ldflags=-s -w`, the flags the image's `go-builder`
  stage used), installs it at `$HOME/.cache/tartarus/runner/<sha256>/tartarus-runner`
  (mode 0555, atomic rename) and prints the digest. `bin/tartarus` is then linked with
  `-X .../internal/docker.runnerDigest=<sha256>`: the host pins the runner; the runner
  never holds its own digest.
- **Mounted, never baked.** Every sandbox `docker run` that runs the runner adds
  `--mount type=bind,source=<path>,target=/usr/local/bin/tartarus-runner,readonly`
  (`buildSandboxArgs`; `--mount` so a Windows drive letter is no separator, and a missing
  source fails instead of being created). Image tool runs (`RunToolInSandbox`) and the raw
  `docker run` sites in the E2E suite run image tools only and mount nothing. The image no longer contains the runner
  (`docker/Dockerfile`; `scripts/check-image-contents.sh` fails if it does).
- **The file read is the file hashed.** `ResolveRunner` re-hashes the file before every
  sandbox start and compares it with the digest that names its directory; a missing,
  non-regular or changed file fails the run with a next-action error (run `make build`).
  Resolution order: the build-time pin (when its file is missing, a `tartarus-runner`
  beside the executable with that digest is installed), else `TARTARUS_RUNNER_DIGEST`;
  else, inside the Tartarus source tree (tests, `go run`), build from that tree with the
  same flags; else a `tartarus-runner` beside the executable (a release archive),
  installed by its digest. A pin always wins over the env. What the check does not catch:
  a `bin/tartarus` that was not rebuilt after a source change still mounts its old, intact
  runner (`make build` is the step); and the hash is checked on the path just before
  `docker run`, so a process rewriting the user's own read-only cache file in that instant
  would not be seen (the cache is the user's, mode 0555).
- **Keys.** The image ID no longer covers the runner, so the gate key gains `Runner`
  (cache version 5; `NewCacheInput` resolves it, and no runner means no key). The proof
  key gains nothing: a proof is about the generated harness files, the argv and the prover,
  all already hashed, and a reused record replays the raw prover output, which the current
  runner classifies again (`proofcache.go`, CP 7.17a contract), so a runner change in how
  output is read still takes effect; a runner change that produces the same files and argv
  reuses the proof. Proof stores stay per image ID, so a runner or template
  edit (no image change) keeps every unaffected proof, where an image rebuild used to drop
  them all.
- **Toolchain.** The runner is now compiled by the host's Go (`go.mod` sets the language
  version), not the image's pinned `golang:1.24`; the digest records whichever compiler
  built it. Reproducible-build checks of the host binary and generators are Q20 (v0.4.1).
- **Image label.** `org.tartarus.verify-cache-protocol` stays: it still tells the host the
  image is cache-capable. An older image that still ships a runner works too: the mount
  shadows its copy.

## 3. Per-gate code keys (S.2, CP 7.19e)

**Goal.** Replace `HostBinary` and `Runner` in each gate key by `Code`, the digest of the
code that gate's verdict depends on, so a host edit outside it keeps the cached result.
The proof key is unchanged (it already keys on generated files and prover inputs).

**Measured at CP 7.19d (go list, module packages only):** the host binary links 25
packages, the runner 21, and `internal/gates` alone 20 of the runner's 21 (everything but
`cmd/tartarus-runner`). The five host-only packages are `cmd/tartarus`, `internal/audit`,
`internal/cleanroom`, `internal/mcp`, `internal/upgrade`. Every gate lives in the one
package `internal/gates`, which imports the generators (`internal/gen`, `internal/osgen`,
`internal/export`) and `internal/opencode`, `internal/misra`, `docs/misra`. So a closure at
**package** granularity (`go list -deps` per gate entry package, as the card words it) is
the same set for every gate: almost the whole runner. It would only spare edits in the five
host-only packages and in packages no gate imports, and a generator-template edit would
still miss every gate.

**Design (recommended).** The unit is the **declaration**, not the package:

1. A generator (`go run ./internal/gates/closuregen`, stdlib only: `go/parser`,
   `go/types`, `go/importer`) loads the module, and for each registered gate finds its
   entry functions from the gate registry (never a hand-kept list).
2. From those roots it walks every referenced top-level declaration (functions, methods,
   types, variables, constants) across module packages. Conservative rules: a reached type
   brings all its methods; a call through an interface brings every method of that name
   on every type of the module that satisfies it; a function value or method value counts
   as a reference; `init` functions and package-level variable initialisers of every
   reached package are always in; `//go:embed` files of a reached variable are in by
   content (MISRA tables reach gates as `docs/misra` embeds).
3. Each declaration is hashed by its source text without position data (so a comment or
   line shift elsewhere in the file changes nothing); the gate's `Code` digest is the
   sha256 over the sorted (package path, declaration name, text digest) list, plus the
   embedded file digests, `go.mod`, the Go version and `RunnerBuildArgs`.
4. Host-side code that shapes a cached report (report merge, ratchet, `Key` itself,
   `cacheableReport`) is a shared root of every gate.
5. The table is written to `internal/gates/closure_gen.go` by `make build`; a drift check
   (the `gen check` pattern) fails when the committed table differs from a fresh run.

Failure mode: a reference the walk misses (reflection, a method reached only through
`reflect` or a dynamically chosen interface outside the module) would keep a stale key.
Guards: the conservative rules above; a test that seeds a mutant in each gate's reached
code and expects a miss; `go vet`-style check that `internal/gates` makes no `reflect`
method calls; the full verification at milestone close runs with the gate cache off.

**Options considered.**

| Option | Gain | Cost | Risk |
| :- | :- | :- | :- |
| Declaration closure (recommended) | template and generator edits miss only the gates that reach them | about 1.5 cards (a stdlib type walk) | missed dynamic reference (guarded above) |
| Package closure, as card 7.19e words it | edits in 5 host-only packages only; every gate shares one closure today | under 1 card | none, but near zero gain |
| Split `internal/gates` into per-layer packages, then package closure | real per-layer keys | several cards of refactor in Go that v0.6.0 deletes | churn before the port |
| Creative: key on executed code (coverage profile of a reference run per gate) | the tightest key | about 1 card | an input that takes a path the reference run did not is a wrong cache hit; needs the static walk as a floor anyway |

The card's Do list names `go list -deps`; the declaration walk replaces that step and keeps
the card's tests (`outside_edit_keeps`, `inside_edit_misses`, `misra_table_misses`) and its
"no hand-kept list" and "no key that ignores embedded data" rules. The choice is Andrew's at
the start of CP 7.19e (STATE.md, carry-forward row 7.19e).
