# Gate keys: what the caches key on, the runner's place, per-gate code keys

Hand-written design note (CP 7.19d, Rev 8.3 Q4: S.1 with S.2 under one key design).
CP 7.19d implemented the runner part; CP 7.19e implemented the per-gate code key (§3).
Cards 7.19d and 7.19e name `docs/impl/gate-keys.md`; that folder holds only generated
lane profiles (`TestImplProfile` refuses any other file there), so the note lives here.

## 1. The two caches today (after CP 7.19e)

**Gate cache** (`internal/gates/cache.go`). One entry per gate and per layer invocation,
`<cache>/gates/<key>.json`, where `<cache>` is `TARTARUS_CACHE_DIR` or
`$HOME/.cache/tartarus`. `Key(in, gate)` is the sha256 of the JSON of
`{Version: gateCacheVersion, Slice: CacheInput, Gate: name, Code, Go}`, where `Code` is the
gate's own code digest (§3; cache version 7) and `Go` the toolchain (`runtime.Version()`;
`make build` builds the host and the runner with one `go`). `CacheInput` holds:

| Field | Source | Covers |
| :- | :- | :- |
| `Tree` | `CacheTreeDigest(slice)`: every file and mode, `.tartarus-state.json` and `assert_sites.json` skipped | the slice inputs (including `tartarus.json`) |
| `Image` | `docker.InspectVerifyImage`: the immutable image ID; for a narrowed invocation the content of the image files it can open (§6) | the pinned lane toolchains |
| `SDK` | `CacheSDKDigest(~/.cache/tartarus/msvc-sdk)` when present | the opt-in Windows SDK lane |
| `Dependencies` | `CacheTreeDigest` of each `/deps/<name>` mount | dependency slices |
| `Compliance`, `Std`, `LintDialect`, `GCCDriver`, `ClangDriver`, `Pedantic`, `Flags` | the manifest and the verify argv (plus formal timeout and the L5 skip mode) | the gate's configuration |
| `SandboxCPUs`, `SandboxMemory`, `L5Jobs`, `Island`, `BenchCPU` | `envcfg` | the resources the verdict was reached with |

Only a passing report with no diagnostics is stored (`cacheableReport`); `L4-bench` never is;
skips only with an allow-listed reason. A report is not stored either when the check's own end or
the kernel stopped one of its programs, since what ran beside it decided that; a program that
needed more than its share of the memory is an answer, because the key has the share. A missing key part (an unusable code table, §3) means
no key: nothing is read or stored. `HostBinary` (CP 7.15a) and `Runner` (CP 7.19d) left the
key at CP 7.19e: the per-gate `Code` covers both.

**Proof cache** (`internal/gates/proofcache.go`). One entry per L5 program run,
`<proofs>/v1/<image>/<slice>/<key>.json` under `TARTARUS_PROOF_DIR` or
`$HOME/.cache/tartarus/proofs`. `proofKeyInput` holds the schema, the engine and its
`--version` output, the image ID, the formal timeout, the step, the root-tree digests taken
before any program ran (`Roots`, the generated harness files included), the sites table, the
normalized argv and extra arguments, and the digest of every file or outside tree the argv
names (`Files`). Of the written proofs only exit 0 without timeout or signal is stored. CP
8.21e keys proofs on the goto program instead and moves the store to `v2/<slice>/` (§5).

**What a proof reaches** (CP 9.13m). After a program passes, the prover is asked for an input that
reaches its end, with 0 from `main`, and one that enters each exported function (step `reached`,
`internal/gates/reachproof.go`). The answer is stored under a proof key of its own, as the names
that were reached; the sampled audit compares the names, since the run exits 0 either way.

**A second try with 70 loop steps** (CP 9.13m). A written proof that lacks nothing but the end of a
loop is asked once more with `--unwind 70`, as the generated programs are, however long the first
try took: a rule that looks at the clock would give another verdict on a busy computer.
`--unwinding-assertions` stays on, so a loop that 70 steps do not end still fails. The second run
has a proof key of its own and takes the first one's place only when it holds or finds a failure.
The report has a note either way, and the summary says how many programs needed the 70 steps.

**Macros of the key** (CP 9.13m). `cbmc` reads C with the macros of gcc's own dialect, `goto-cc`
with those of the plain standard: `__STRICT_ANSI__` defined, `linux` and `unix` not. The goto
program of a key, and the one that the question above runs on, are therefore built with
`proverMacros`. Until then an edit that only the prover saw kept the old key.

**Runs without an answer** (CP 9.13m, Andrew 2026-12-24). Of the generated programs (step
`every-input`) and of the question above about them the store also remembers a run that ended at the formal
timeout without an answer, with the limit and the processor time that the run had (`limit_ms`, `processor_ms`). Its key is
the proof key with "any limit" in place of the timeout. The record is used again only for the same
program and a limit that is not higher; it replays as the timeout that it was, so the function is
never counted as proved. For a written proof "no answer" is a failure, so it is never kept and always
asked again. A stored proof of the program comes first. Not kept: a run that the
check's own end or its share of the memory cut short, and one that had the processor for less than
90% of its limit. The sampled audit runs such a program again; when it then fails, the check fails
with `T-CACHE-AUDIT` and the record is deleted.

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
**What assembly may write** (CP 9.14a). The prover gets a body for each assembly function that a
program calls, made from the function's frame (`internal/gates/asmframe.go`). The goto program of
the key has no such body, so the key of every proof of a slice that links assembly names the
functions that get one, the frame of each, and `standInVersion`, which says what the bodies do with a
frame. A changed size therefore proves again; whoever changes what `asmframe.go` writes from the same
frame has to raise `standInVersion`. A frame outside the program (a function that no harness calls)
is in the key too: that proves more than it must, never less.

**Each proof at once** (CP 9.14a, Andrew 2026-12-25). Until then every new proof came to the host at
the end of the check, so a check that was cut off lost them all. Now the runner writes each written
or generated proof that passed as one line on its stderr when it ends
(`internal/gates/proofstream.go`), and the host stores it before it reads the next line. The line
carries a seal, an HMAC with a key that the host makes for this one check and gives the runner on
stdin: programs of the slice run beside the runner, and none of them can write a proof. A line
without the right seal is ordinary output. Only what the store would have taken at the end goes out
early; a run without an answer, and an answer of the audit, still wait for the end. A check that is
cut off fails as before; the next one goes on where it stopped (`TestProofCacheCutOff`).

**One proof for two backends** (CP 9.14a, Andrew 2026-12-25). A harness that reaches a function which
differs between backends has one program for each. Before they run, the gate reduces each to what the
prover sees: `goto-instrument` adds the library, replaces calls through pointers, and only then drops
the functions that nothing calls. Two programs with the same functions, objects, first values, types
and check options are one question, so the first is asked and its answer stands for the others
(`internal/gates/sameprogram.go`). Generated programs are compared while the first one of each
function is already asked, since that one is asked in any case. The report names both backends. The rules:

- Only programs of one harness are compared, in the same assert form. The names or the kinds of the
  backends decide nothing.
- Any doubt proves both: a tool that fails, output that cannot be read, or a difference that means
  nothing, such as another order of two objects.
- An answer that stands for another program is not stored for it. The key is still the program's own,
  so the next check finds the one stored proof and compares again.
- Each backend keeps at least one written program that runs, so a build that is wrong on one backend
  is seen.
- Generated programs (step `every-input`) are compared between the backends of one function. Their
  answer also says what the gate read in the backend's sources (a call of assembly, a duty of the
  caller, a floating value), so that has to be the same too.
- Only a proof is taken, and of a generated program also that the prover needs more memory than its
  share: it does so for the same program again, and it claims nothing. After a failure, a run that
  ended at its time limit or one that this check cut short, each backend is asked itself.
- `TARTARUS_L5_SKIP_UNREACHED=0` turns it off with the older skip.

- **Keys.** The image ID no longer covers the runner, so the gate key gained `Runner`
  (cache version 5), replaced at CP 7.19e by each gate's code digest (§3). The proof
  key gains nothing: a proof is about the generated harness files, the argv and the prover,
  all already hashed, and a reused record replays the raw prover output, which the current
  runner classifies again (`proofcache.go`, CP 7.17a contract), so a runner change in how
  output is read still takes effect (one exception since CP 9.13l: of a generated program,
  step `every-input`, the record leaves out the lines of the properties that hold, so a reader
  that needs them has to name the step anew); a runner change that produces the same files and argv
  reuses the proof. Proof stores stay per image ID, so a runner or template
  edit (no image change) keeps every unaffected proof, where an image rebuild used to drop
  them all.
- **Toolchain.** The runner is now compiled by the host's Go (`go.mod` sets the language
  version), not the image's pinned `golang:1.24`; the digest records whichever compiler
  built it. Reproducible-build checks of the host binary and generators are Q20 (v0.4.1).
- **Image label.** `org.tartarus.verify-cache-protocol` stays: it still tells the host the
  image is cache-capable. An older image that still ships a runner works too: the mount
  shadows its copy.

## 3. Per-gate code keys (S.2, CP 7.19e, implemented)

**Goal.** Each gate key carries `Code`, the digest of the code that gate's verdict depends
on, so a host edit outside it keeps the cached result. The proof key is unchanged (it
already keys on generated files and prover inputs). Andrew chose the declaration walk plus
E2E reuse (STATE.md, "Andrew's ruling on CP 7.19e"); the package closure the card names
would have been one closure for every gate (measured at CP 7.19d: `internal/gates` alone is
20 of the runner's 21 module packages).

**What is keyed.** The cached units are the runner's verify invocations, one per entry of
the gate registry `verifyInvocationCalls` (`internal/gates/verify.go`, keyed like
`verifyInvocationNames`: `core-lock`, `exec-oracle`, `layer1-tools`, `layer1` … `layer5`), and the whole
report under the subcommand name (`verify`, `verify-fast`, `verify-only`). An invocation
keys on its own closure; every other name keys on `runner`, the whole runner's closure. A
whole-report miss with invocation hits still replays the unaffected layers.

**The walk** (`internal/closure`, stdlib `go/build`, `go/parser`, `go/types`; the
generator is `go run ./internal/gates/closuregen`, run first by `make build`):

1. Every module package is type-checked for `linux/amd64` (the runner's target; files other
   targets would build are hashed whole as file units of their package). The E2E package
   is checked with its test files.
2. The unit is the top-level declaration: function, method, type spec, variable spec,
   constant group; `init` functions are numbered per file. A unit's digest is the sha256 of
   its source text from its keyword to its end (no doc comment, no position), so a line
   shift or a comment between declarations changes nothing. Embedded files (`//go:embed`,
   resolved like the go command) and `go.mod` are file units hashed by content.
3. Edges (conservative): every identifier that names a module declaration (`types.Info.Uses`,
   generic instantiations by their origin); a reached type brings all its methods (a call
   through an interface reaches the methods of every reached type: a value's dynamic type
   is built by code that names it); a unit brings its package's `init` functions and the
   files its build constraints leave out, and a blank import the imported package's `init`
   functions; a reached package-level variable brings every
   declaration that may write it (assignment, `&v`, `v.M()`, `delete`/`clear`/`copy`,
   any use of a map, slice, pointer, channel or interface variable other than an index read,
   `len`/`cap`, `range`, a comparison or an argument of a listed read-only stdlib call),
   but only writers linked into the same binary (the runner side and the host side are
   walked separately; a host-only writer cannot change what the runner reads); a variable's
   `//go:embed` files; `go.mod` in every root.
   A variable marked `//tartarus:closure prose <Field>...` is two units (CP 9.13e): its text
   without those fields of its struct literals, and the text of the fields. The second is in
   the closure of the runner, the binary and the E2E tests, never in an invocation's. A
   declaration an invocation reaches may read such a field, or do anything with the struct
   besides selecting a field and handing it on under its own type (a conversion to an
   interface, a comparison, a call into another module), only with the mark
   `//tartarus:closure prose-reader`, which says that the text goes into a diagnostic (a
   result with a diagnostic is never stored); without it the walk fails, as it does for a
   literal without field names. `ruleRegistry` is the one marked variable (`Summary`,
   `Rationale`, `Hint`, `Example`).
4. Roots come from the source, never from a list in the generator: the registry entries;
   declarations marked `//tartarus:closure shared` (runner side: `prepareVerify`,
   `runInvocation`, `loadGateSlice`, `emitVerifyCacheResponse`, `DecodeVerifyCacheInput`,
   `NewProofSession`, `RunnerBuildEnv`, `RunnerBuildArgs`) and `//tartarus:closure host`
   (`runCheckGates`, `RunVerifyCachedWith`, `Key`) are in every gate's closure;
   `//tartarus:closure runner` marks the runner's `main` (root `runner`).
5. The table (`internal/gates/closure_gen.json`, schema `tartarus-closure/1`) is language-
   neutral: `files` (every file the walk read), `units` (id, file, sha256), `roots` (name,
   sha256 over the sorted id/digest lines, unit indexes, includes), `dynamic` (reflect method
   lookups a root reaches; must stay empty). `internal/gates/closure_gen.go` holds the gate
   digests, the source digest and the `//go:embed` patterns (the walk type-checks a fixed
   stub of that file, so a stale or missing one never breaks the regeneration). A later host (Ambrosia's) and Horkos's
   per-function verdict cache can read the same format.

**Which table a run trusts.** `gateCodeUsable`: a `make build` binary (runner pinned) was
built right after its table; a run from the source tree (`go run`, `go test`) recomputes
`srcdigest.Digest` (every non-test `.go` file, `go.mod`, the files the `//go:embed` patterns
match now, so a file added to an embedded directory counts) and has no key
when the table is older than the sources; a release binary outside the tree carries the
table of the sources it was built from. `TestGateClosureTable/fresh` fails on a stale
committed table.

**Measured shape (CP 7.19e, this tree).** 2934 units; each registry gate reaches 738 to 947
of them, 733 shared by all nine (cache machinery, assertion staging, size probes, the tier
matrix, manifest loading); a gate's own share is 5 (`core-lock`) to 214 (`layer4`). The
MISRA tables reach `layer1` only. Since CP 9.13e the rules do too: `ruleRegistry` is complete
when it is initialized (no `init` function writes it, which had put it into every gate's
closure), and what a whole report takes from it (`diag.Stamp`, `EnrichHints`,
`SortAndDedupe`, `SARIF`) is a function, not a method of `Report`. So a new rule runs Layer 1
again and no other layer, and `docs/misra/coverage.json` is in no invocation's closure
(`TestGateClosureKey/rules_reach_layer1`).

**What the walk cannot see**, and the guards: a call made only through `reflect` (the
`dynamic` list, `TestGateClosureTable/no_dynamic`); an `init` function whose only effect is
outside module variables (none today: the `init` functions of `internal/gen` and
`internal/lanes` write their registries, so they are writers); writes through an alias the
write rule does not see (an element of an index read kept and changed later); the runner's
flag parsing in `main` (only the `runner` root has it; the flags themselves are in the key).
Tests: `TestGateClosureKey/{outside_edit_keeps,inside_edit_misses,misra_table_misses,
seeded_mutant_per_gate}` (a `panic` mutant in a function only that gate reaches changes that
gate's key and no other); every milestone close runs the whole verification uncached.

**E2E selection** (`make test-e2e-affected`): the table also has a root per E2E test (its
own walk from the test function and `TestMain`; a test that reaches `requireE2E`, marked
`//tartarus:closure binary`, also includes `binary`, every main package's walk). A changed
file the table read is judged by declaration digests (the table committed at `BASE`
against a fresh walk of the working tree; no table at `BASE` selects the whole suite);
other paths by the data map `internal/e2e/affected.json` (schema 2, fixtures, docs,
scripts, the image's inputs). `closure_gen.go` and `closure_gen.json` are written from that
walk, so they select nothing themselves; when either is not what a fresh walk writes, the
whole suite runs (CP 9.13b). A committed `core/*/.tartarus-lock.json` never enters the image
(`.dockerignore`) and selects the tests that read one. Another test is never a test's writer (one test's writes
reach another only when both run).

**Options considered at CP 7.19d.**

| Option | Gain | Cost | Risk |
| :- | :- | :- | :- |
| Declaration closure (chosen) | template and generator edits miss only the gates that reach them | about 1.5 cards (a stdlib type walk) | missed dynamic reference (guarded above) |
| Package closure, as card 7.19e words it | edits in 5 host-only packages only; every gate shares one closure today | under 1 card | none, but near zero gain |
| Split `internal/gates` into per-layer packages, then package closure | real per-layer keys | several cards of refactor in Go that v0.6.0 deletes | churn before the port (reopened 2026-12-16: Go stays until Ambrosia, so CP 8.21e takes it if its timing shows real minutes won) |
| Creative: key on executed code (coverage profile of a reference run per gate) | the tightest key | about 1 card | an input that takes a path the reference run did not is a wrong cache hit; needs the static walk as a floor anyway |

## 4. One fresh run feeds the rest (CP 8.21d)

**The spine.** `scripts/card-verify.sh <cp>` runs four fixed steps before a card's own
Verify lines, stopping at the first failure: `scripts/card-preflight.sh <cp>` (the
five-minute check, below), `make image`, `make build`, then `VERIFY_RUN_KEEP=1 make
verify-run`. With `VERIFY_RUN_KEEP=1`, `make verify-run` keeps its fresh gate cache
(`$HOME/.cache/tartarus/runs/run-*`, dogfood and the whole E2E suite on one empty cache)
and prints `verify-run: kept gate cache <dir>` on exit, pass or fail; without it the
cache is removed on exit as before. card-verify exports `TARTARUS_CACHE_DIR=<dir>` to the
card's lines, so every later `check` of the same bytes replays the fresh run's results,
and removes the directory when it exits (pass, fail or signal). A card line that is
exactly a spine command (optionally behind `timeout <n>`) prints `card-verify: done by
the spine: <line>` and is not run again; every other line runs unchanged. The fresh-cache
rule (CP 7.15a) holds: the first gate run of each slice in a card is on an empty cache.

**The stamp of a verified card (CP 9.19a, Andrew 2026-12-28).** When the block of a card has
run to its end, `card-verify.sh` writes `~/.cache/tartarus/verify-stamps/cards/<plan>-<cp>.json`: the
digest of the block, a digest of the tree without the paperwork, and the id of the image.
`checkpoint-close.sh` refuses without a stamp that fits what it is about to close, and
`trailing-verify.sh start` refuses a commit that closes a card and does not fit. The
paperwork that may change after `card-verify` (STATE.md, the index, the card, the generated
views, the ledger, the card's own plan item and image row) is one list, `paperwork()` in
`scripts/closelib.py`; the block inside the card has its own digest. A run to the end is
shown by a token: the runner adds a last line that writes a random word of this run, and
only while `errexit` and `pipefail` are still on, so `exit 0`, `exec`, a trap or a `set +e`
that stays on is no pass, and a block without a command is refused. The stamp is a file of
this computer; it guards against a mistake, and somebody who writes it by hand can fool it.
`scripts/closelib.py` is also the one reader of the plan (`docs/v<X.Y.Z>/`): every script
that looks for a card uses it, it finds the columns ID and Status by their names, and it
refuses an index that it cannot read instead of finding no card in it. It refuses too when
STATE.md names a closed card that the history does not have, or when no close is newer than
the last tag although a commit since then has the name of a card. `strictness-check.sh` has
a reader of its own: CI runs the copy of `main` by itself.

**Fast close, trailing full run (CP 8.21j, Andrew 2026-12-16, ledger L-052).** The spine
above is now `card-verify.sh --full`. Both spines start by waiting while a trailing run
is going (`trailing-verify.sh wait-idle`): its timing step must not share the host with
the spine, since a busy host fails it as inconclusive and a failed run reopens its card.
The default spine ends after `make build` with
`make test-e2e-affected BASE=<base>` on the warm gate cache, where `<base>` is the newest
commit on HEAD's first-parent line with a trailing pass stamp (the whole suite when none
has one), then waits again before the card's lines; no cache is kept or exported, and a
card line `make verify-run` prints `card-verify: deferred to the trailing run`. The
unchanged fresh-cache `make verify-run` runs after the close commit, on a clean checkout
of that commit with its own image tag, in the background (`scripts/trailing-verify.sh
start <commit>`), after `make verify-units` (CP 9.19a: `go test -count=1 ./...` on that image and
the three lints, which `verify-run` leaves out; about 8 minutes), and writes `<sha> pass|fail <log>` under
`~/.cache/tartarus/verify-stamps/`. The next close (`checkpoint-close.sh`) and the
milestone PR, merge and tag (`git-app.sh`) wait for that stamp and refuse a missing or
failed one; a failed run reopens its card. The fresh-cache rule now holds per commit
rather than per card: every closed commit's first gate run of each slice is on an empty
cache, one card later. The run gets none of the caller's `TARTARUS_*`, `GIT_*`, make or
Go tuning variables, and holds the timing lock (`flock` on `verify-stamps/timing.lock`)
from start to end; `scripts/run-alone.sh` takes the same lock, so no timing test runs
beside a trailing run and none starts beside a timing test. Quiet mode (CP 8.21k):
`scripts/host-bounded.sh` registers every command it runs (a shared `flock` on
`verify-stamps/host-work.lock`, held by the command and its children until the last of
them ends), and `run-alone.sh`, holding the timing lock, closes `host-gate.lock` to new
registrations and waits for the exclusive lock, so a timing step starts on a quiet host and
new host-bounded work waits until it ends; its own registration (the make recipe around
it, or a trailing run's `make verify-run`) never counts. `wait-idle` and `check --wait`
refuse inside registered work while a run is going (its timing step would wait for them).
Since CP 8.21l the registration is `scripts/host-quiet.sh`, shared by `host-bounded.sh` and
`scripts/docker-bounded.sh`, and the `tartarus` binary registers the same way before its
first image pull or container (`internal/docker/hostwork_linux.go`), so every container
Tartarus starts is seen, whatever started it. A timing step also warns when a movable
interrupt can land on the bench CPU or its SMT sibling (`scripts/bench-irqs.sh check`),
and prints what the bench CPU took during the step. A milestone merge commit is a
close of its own (it flips rows against its first parent): its own trailing run must pass
before a tag on it and before the next milestone's first close.

**Who owns a trailing run** (CP 8.28a). A pid means nothing in another PID namespace: a
sandbox that shares the stamp directory used to read a live run as `crashed`. The run now
holds an exclusive `flock` on `<sha>.<pid>.<starttime>.live`, beside its `.running` record.

1. *Order.* `start` takes `start.lock`, looks, and launches the run, which inherits that
   lock. The run locks a file with a temporary name, renames it to its `.live` name, writes
   the `.running` record and only then drops `start.lock`. At the end it writes the stamp,
   removes the record, cleans up (checkout, script copy, image) and removes the `.live` file
   last; the lock goes with the process. A run that ends without a verdict leaves the file,
   unlocked, beside its record: a proven crash.
2. *Reading.* A final stamp wins, and is read again after the lock was looked at. Then: a
   held lock is `running`, wherever the reader is; a free one is `crashed`. Readers try a
   shared lock on a read-only descriptor, so they never disturb the run or each other. The
   timing lock says nothing about a run: other work takes it too.
3. *Children.* The run's own shell keeps the descriptor close-on-exec and passes it to
   nobody, so a step that outlives a killed run holds the timing lock, as before, and not
   the liveness lock.
4. *Without a `.live` lock* (a run started by an older script, a damaged record) only the
   host can tell: it sees every process. Anywhere else, and when a `.live` file cannot be
   read, the status is `uncertain <log>`. It counts as busy: no start, no sweep, no signal;
   waiters wait up to `TARTARUS_TRAILING_WAIT` and say what to run outside the sandbox.
5. *While a verdict is out and the cleanup still runs*, `status` and `check` answer at once;
   `start` waits for it for at most a minute and then refuses, and `wait-idle` waits.
6. *Sweeping.* `start` sweeps only when no run is live or uncertain. Outside the host's PID
   namespace it removes only what a free `.live` lock proves dead, and it signals a process
   only from the PID namespace the dead run was started in, only in that run's session, and
   never when the pid belongs to a newer process.

Changing harnesses during a run needs nothing: the run is detached, and the next harness
reads the same stamp directory. A sandbox must mount that directory itself (a bind mount);
locks do not cross a copy.

**`check --fast` shares Layer 1 with the full verify.** Layer 1 is two invocations (CP
9.13e): `layer1-tools` runs the compilers, clang-tidy and cppcheck, `layer1` runs
`tartarus-lint` and the checks of our own (`internal/gates/layer1.go`). Both read the
unstaged tree and manifest, in the full verify as in `verify-fast` (assertion fixes off). So
a `verify-fast` run is keyed with the verify mode (`checkCacheInput`, `cmd/tartarus`): its two
entries are the full verify's, each replayed when clean (`gates.RunVerifyFastWith`) and
stored when a new run is clean; its report keeps its own gate name (`verify-fast`) and so its own entry,
and is never stored. `--fast --assert-fixes` and `--no-cache` bypass the cache. On a
drifted contract `--fast` still runs and caches Layer 1 and fails with the lock finding.

**Counting reuse.** With `TARTARUS_CACHE_LOG=<file>` (card-verify sets it), a `check`
that went through the cache prints `gate cache: <slice>: <n> of <m> gates reused` and
appends `{"time", "slice", "cached", "gates"}` to the file; card-verify sums the records
per Verify line in its timing table (`gate cache` column) and JSON (`cache_hits`,
`cache_gates`, `cache_checks`), written to
`~/.cache/tartarus/card-timing/<cp>-<date>.json` with each line's wall time and the CPU
island's use.

**Amend after Layer 1.** `tartarus amend` refuses with `T-AMEND-REVIEW-STALE` while a
review attestation is stale against the manifest or sources, then with
`T-AMEND-L1-FIRST` while the gate cache lacks a clean entry of either half of Layer 1 for
the slice's current bytes (the full verify's key, which `check --fast` also stores). The review is
checked first because re-recording it changes the bytes Layer 1 is keyed on. Order: cap,
review, `check --fast`, amend. No flag skips either guard.

**The preflight** (`scripts/card-preflight.sh <cp> [--base <commit>] [--plan]`): build
freshness (`closuregen -check`, the osgen outputs, `make build`, `go vet`); drift-check,
strictness-check, asm-inventory with the card's caps, `make lint-go`, `make lint-docs`;
`go test` of the packages the diff touches (Go files, embedded files, `testdata/`) and
their importers; Layer 1 through the cache for every slice whose key inputs the diff
touches (its files or a dependency's, any image input, or the code digest of a half of Layer 1), then
the L3 lanes for every slice the uncommitted change touches (L3 has no cache, and every
committed checkpoint ran them all); and `git grep` for every deleted path: any mention
outside Markdown; in Markdown, link targets `](path)` resolved against the file's folder
(or the repo root for `/path`), outside code fences (Andrew 2026-12-16, ledger L-046).
The diff is against the newest commit on HEAD's first-parent line with a trailing
verify-run pass stamp when it is newer than the milestone base (`git merge-base HEAD
main`), else against the milestone base (CP 8.21j, Andrew 2026-12-16, ledger L-053:
everything up to that commit passed the full fresh-cache run), unless `--base` is given;
the deleted-path step alone always uses the milestone base, so a new mention of a path
deleted earlier in the milestone is still found. An uncommitted change that touches the image's inputs (the Dockerfile's COPY
sources for the built target) rebuilds the image before the slices are checked.
`--plan` prints what the diff touches and why, and runs nothing.

**Slices side by side, Go tests once** (CP 8.27a). The slices step starts several checks
at once (`scripts/preflight-slices.sh`), `TARTARUS_CHECK_JOBS` of them (default 3) at the
size every check takes, so Layer 1 shares its results with dogfood and the E2E run (§5). A
slice is asked for the L3 lanes it has, by its manifest's `env`: `L3-sparc-leon3` when
freestanding, `L3-sparc-user` and `L3-sparc64-user` otherwise, and `L3-kernel` always
(CP 9.13b; asked for both 32-bit lanes, a slice ran its own one twice). A lane the runner
says the slice does not have fails the step: the slice's own lane did not run.
The host-wide ledger (§5) still holds every sandbox inside the island and the memory
budget. Results are judged in list order, the first failure stops the running checks, and a
stopped preflight removes its own job's containers. The same (slice, gate) checks run as
one at a time, less the lanes a slice does not have (`TestPreflightSlices`,
`TestPreflightL3Gates`).

**`--only <gate>` runs what the gate needs** (CP 9.13b). A Layer 1 or Layer 4 gate runs
alone. `L4-size` and `L4-diff-exec` are built from other gates' binaries and traces, so they
run the lanes that give one: L2, the SPARC lanes and four native L4 builds for the size; L2,
the SPARC and kernel lanes and the two `-O2` builds for the traces (`verifyPartFor`,
`internal/gates/verify.go`). They run no Layer 1, no proof and no sanitizer. For the size
each lane links its first test program and measures it, but does not run it (CP 9.13g). Before, a Layer 1
or Layer 4 gate ran its whole layer and these two the whole verify, and the rest was dropped.
`TestOnlyIsTheFullVerdictE2E` holds each to what the full verify says of the gate. An
`--only` run still reads and writes no cache.

Go replays a package's test result while the files, directories and variables its tests
read are unchanged; a directory counts with the modification time of each entry. Four
things changed such an input with no source changed, so a card's `go test ./...` repeated
what the preflight had just passed: `make build` made a temporary file in `bin/` (it now
links in `~/.cache/tartarus/build/`), a `git status` behind a build touched `.git`
(`GIT_OPTIONAL_LOCKS=0` in both card scripts), the E2E paging test checked `core/t_spill`
in place and wrote its state there (it now checks a copy), and the quiet-mode descriptor
number was read through `os.Getenv`. Find the next one with `GODEBUG=gocachehash=1 go test <package>`
before and after, and compare the `testInputs` lines.

**Tests that start a script** (CP 8.27b). Go's test cache sees only what the test process
itself opens, stats or reads from the environment, never what a script it starts reads: a
test that just starts a script can replay an old pass although the script changed. So such a
test runs its script through `internal/scripttest`: `Stage` copies all of `scripts/` and the
other files the script reads into a fresh directory, and the script runs there. The copy is
the declaration: the test process opened every file, and a read nobody named is missing. A
test whose inputs cannot be declared calls `scripttest.NeverReplay`, which adds an input
that differs in every process, so Go always runs it. `TestReplay` holds both to the
installed Go. `TestCardPreflight` is the one such test (it depends on the whole repo, on git
and on the image); it skips inside a preflight and must run after it, so it has its own
package, `internal/cardpreflight`, and the other `cmd/tartarus` tests replay. Its fixture
worktrees hang off a scratch mirror, because a worktree added to this repo changes `.git`'s
modification time and with it every test that walks the repo.

## 5. Keyed by what runs (CP 8.21e, Hecatoncheires)

**Gyges: program runs keyed by the program.** The L2 DOS run, the L3 user and kernel
lanes, the L3 LEON3 run and every L4 run (profiles, sanitizers, musl, quarantine) go
through `runExec` (`internal/gates/execcache.go`). The key is the sha256 of the step
name, the deadline, the working directory, the runner or emulator binary, the argv, the
whole environment (by value; a path a gate passes itself is keyed by content too), the
outputs it writes and every file, tree or derived input the argv names. An ELF is keyed
by `ImageDigest`: its header, program headers and loaded segment bytes with the GNU
build-id zeroed (so debug info and link-time paths drop out, the code does not), plus
the shared objects its own loader lists (`<PT_INTERP> --list`, so glibc and musl both
key their libraries) and the QEMU data tree for `qemu-*`. Gate temp directories have
fixed-length names (`tartarus-<kind>-x<16 hex>`) and are masked before hashing, so a
path a sanitizer embeds in `.rodata` keys alike run to run. A kernel boot's random
token is a word of its own, replaced on replay. Records live on the host in
`<cache>/exec/v1/<slice>/<key>.json`, a sibling of `gates/` (so a fresh verification
starts cold), go to the runner on stdin with the proofs and come back as new records;
only runs whose gate passed, without timeout or signal, are stored. A run under
ThreadSanitizer (`TSAN_OPTIONS` in its environment) is never stored or reused: it sees one
order of the threads, so a pass is one sample (CP 9.13m). A reused run replays
its exit code, output and output files, and its gate's report says `reused: identical
program (<n> of <m> run(s))`. Timing (`L4-bench`, the ratio gates) and size gates never
go through `runExec`. `TARTARUS_EXEC_CACHE=off` turns it off; `--no-cache` bypasses it.

**Proofs keyed by the goto program.** An L5 program's key is the digest of the goto
binary that `goto-cc` builds from the front-end arguments and inputs (scratch and root
paths normalized), plus `goto-cc` and `cbmc` identities and versions, the check options,
the sites table, the assert form and the formal timeout. Sources, include trees and the
image ID leave the key: a comment, doc or unrelated header edit, or an image rebuild that
leaves the tools alone, reuses the proof. Front-end flags that change the program model
(`--16`/`--32`/`--64`, `--arch`, `--os`, endianness, `--include`, preprocessing modes)
or any failure of the keying compile fall back to the input key of §1. The store is
`<proofs>/v2/<slice>/<key>.json`, no longer split by image.

**One build for the key and the proof** (CP 9.14a). Until then `goto-cc` built each program three
times: for the key, for the proof, and once more before the proof was stored, in case a file had
changed meanwhile. Now the proof goes on with the file that its key was made from (`buildGoto` in
`internal/gates/proofcache.go`), so the key names the program that was proved and nothing can change
in between; the keys are the same as before. The digests of the slice's directories are still taken
again before a proof is stored. Where `cbmc` reads the C itself (a slice without assembly), the key's
build is not what is proved, and it is still made again. A build of `core/t_os` takes 1.1 s, more than
all other steps of most of its generated programs together.

**Sampled audit.** `TARTARUS_CACHE_AUDIT=<percent>` (0-100; default 5 in `make
verify-run`, 0 elsewhere) re-runs that share of reuse decisions: gate-cache report and
invocation hits on the host, exec records and proofs in the runner. A re-run whose
verdict differs fails the check with `T-CACHE-AUDIT` naming the kind, gate and key, and
the entry is deleted. The fresh-cache run at each card end stays.

**Briareus and Cottus: slices side by side.** Measured first (CP 8.21b/8.21d timing
files): the island was 9-30% busy in every Verify step, under the card's 60% line, so
`tartarus check <dir>...` over several slices runs `TARTARUS_CHECK_JOBS` (default 3 since
CP 9.13b, before that 2; clamped so each sandbox has at least 4 CPUs and 4 GiB) child
checks at once, prints each slice's output whole and in order under
`=== Checking <dir> ===`, and `make dogfood` checks all its slices in one such run.

**One sandbox size** (CP 9.13b). A sandbox takes one share of that split: island / jobs
CPUs, at most 8; the memory budget less the host scope, / jobs, at most 8 GiB. The size is
part of every gate key and of every program run's key, so whoever starts a check must start
it at the same size to reuse a result. From CP 8.21e to 9.13a the text here said dogfood and
the E2E run did; they did not (6 CPUs and 4), and nothing noticed, because a missed reuse
looks like work. Now a single check, the preflight, dogfood and the E2E run all take
`envcfg.SandboxResources`, and `TestSandboxKeyIsTheChecks` compares the keys. A size that
comes from the host's memory total is a whole number of 256 MiB steps
(`envcfg.SandboxMemoryStep`): the kernel's `MemTotal` moves by a few pages from boot to boot,
and each boot used to miss every stored gate. A total within a few pages of a step can still
change the size once. A size given in `TARTARUS_SANDBOX_MEMORY` is used as given, up to the
host's limit. `TARTARUS_CHECK_JOBS` sizes the checks only: whoever sets it sets
`TARTARUS_E2E_CONTAINERS` to the same number, or the E2E run keeps 3 and shares nothing. On
this desktop: 4 CPUs, 4352 MiB, 2 L5 programs at once per sandbox, 3 sandboxes.

Every sandbox container (`RunInSandboxWithDeps`, `RunToolInSandbox`) first takes CPU
tokens equal to its `--cpus` and reserves its `--memory` in a host-wide ledger
(`~/.cache/tartarus/tokens/ledger.json` under an flock, `internal/docker/tokens.go`):
the containers of every Tartarus process together never exceed the island's CPUs or the
memory budget less the host scope, and a start waits while free memory (`MemAvailable`)
less its reservation would fall below the RAM guard (`TARTARUS_RAM_GUARD`, default
2 GiB). A dead owner's entries are dropped by the next reader. Every container carries
`tartarus.job=<job>` (`TARTARUS_JOB`, default the owner value); a side-by-side check
stopped by SIGINT or SIGTERM stops its children, then runs `CleanupJobContainers` for its
own job only, and `tartarus cleanup --job <job>` does the same by hand. Every `tartarus`
process narrows itself to the island at start (`envcfg.PinToIsland`), however it was
started. `TestSchedulerHostSafety` (run by name) checks it all with more checks than the
island holds.

**One tool per CPU inside a sandbox** (CP 8.30). A check starts all its gates at once, so a
runner used to start over 20 compilers, analyzers and proofs on 6 CPUs, and every tool's
time limit ran while it shared them. `runCmd` (`internal/gates/executil.go`) now hands out
one slot per sandbox CPU (`envcfg.ToolSlots`): a tool waits for a slot, and its limit and
its reported duration start when it has one. No limit changed; the sandbox's own deadline
still bounds the whole check, waiting included. A tool stopped by its limit says so in its
diagnostic (`clang-20 timed out after 30s.`), and a build stopped that way has the fault
class `timeout`, so it no longer counts as the compile error a negative probe expects.

**No per-layer split.** Item 5 of the card (Andrew's Q8: only if timing shows real
minutes won): `internal/gates` stays one package. The per-gate code keys (§3) already
confine a gate edit to that gate's cached results, and the exec and proof keys above
reuse every run and proof whose program is unchanged, so a split could win back only
the package's own test time on a gate-code edit (132 s, CP 8.21e). Of that, 72 s is
five slice-library tests (`TestF64Div` 26 s, `TestFixedBoundaries` 17 s,
`TestRunSpillHost` 12 s, `TestMapStress` 6 s, `TestF64Mul` 5 s) that no per-layer
split would move; the remainder is spread over hundreds of tests under 4 s each.

**Slice tests apart (CP 8.21i).** The cheaper lever instead: the tests of the C slices
themselves, which call no gate code, live in their own package, `internal/slicetest`,
which never imports `internal/gates` (`TestSliceTestNoGates`). A gate-code edit re-runs
only `internal/gates` and its importers, and the slice tests stay `(cached)`:
`go test ./internal/gates` went from 128 s to 53 s, and the preflight's go test step
after a one-line gate edit from 138 s to 58 s. The few gate declarations those tests
build with (the C standard flag, the float policy flags) are copied there and kept
equal by `TestSliceTestCopiesMatch` in `internal/gates`. A new test that calls gate
code goes in `internal/gates`; one that only builds or reads slices goes in
`internal/slicetest` (sweep and rule: `docs/v0.4.0/research/cp8.21i-slice-tests.md`).

## 6. What a gate can read in the image (CP 9.13e)

The image's ID in a key means that any change to the image runs everything again, and 13 of
the 16 checkpoints before this one changed the image. A narrowed invocation keys on the
content of the image files it can open instead (`internal/gates/imagefiles.go`).

**The list is kept the other way round.** `imageParts` names ten tools that only some gates
use: `lint`, `core`, `style`, `watcom`, `dos`, `qemu-i386`, `leon`, `kernels`, `windows`,
`prover`. Every other file of the image, known or not, is in the part `base`, which is in
every key: the host compilers, the C libraries, the SPARC cross compilers, the lane headers
under `/opt/tartarus/include`, the shell. A file nobody thought of is therefore never left
out. `invocationReads` gives each invocation its parts:

| Invocation | Parts besides `base` |
| :- | :- |
| `core-lock` | `core` |
| `layer1-tools` | `style` |
| `layer1` | `lint`, `core`, `watcom`, `windows` |
| `layer2` | `watcom`, `dos`, `qemu-i386` |
| `layer3` | `leon` |
| `layer3-kernel` | `kernels`, `qemu-i386` |
| `layer3-sparc64` | none |
| `layer4` | `watcom`, `windows` |
| `layer5` | `prover` |
| `exec-oracle`, whole reports | the image's ID, as before |

`exec-oracle` runs the slice's own shell commands, so no list for it can be complete. The path,
type, mode, owner and link target of every file, left-out ones included, are in every narrowed
key, and so is the image's configuration without its labels.

**Where the content comes from.** `tartarus-runner image-files` reads every file of the image
as the user the gates run as, in a normal sandbox of that image (4 to 7 s). The host keeps the
result per image ID and part table in `<cache>/images/`, beside `gates/`, so a verification
with a fresh cache reads the image itself. If that fails, or the record is damaged, every key
holds the image's ID. It fails on purpose when something could be used without being known: a
file that can be run but not read, a directory that can be searched but not listed, or an image
that declares a volume (Docker fills it from the image, and the walk leaves mounts out).

**What stays outside.** The kernel refuses to open or run a file, not to ask for its size and
dates. A program that did so for a file outside its list could change its answer without a new
key. No gate and no slice does that, the traces cannot see it, and the audit is what would find
it.

**What a gate leaves out, it cannot open.** Its tools run in a Landlock domain that denies the
parts outside its list (`internal/confine`): the kernel refuses to open or run such a file,
for the tool, everything it starts and the slice's own test programs. Landlock needs no
privilege. On a kernel without it the run is not confined, and its result is stored under the
image's ID (`VerifyInvocation.Confined`, `invocationKey`). A missing entry in a list is thus a
failed gate, not a wrong reuse.

**`tartarus-lint` answers questions for Layers 2 to 5.** It finds the assertions and
constants they build from (`internal/opencode`) and the hot functions of `L4-asm-check`. The
tool is not in their keys. A stored result holds a digest of the answers it was built from,
by topic (`LintUse`: `native`, `hot-symbols`, `formal:<form>`), and the content of the tool that
gave them. Under another `tartarus-lint` the runner asks the same questions again, about 1 s
per slice, and reuses the result only if every answer is the same (`stillAnswered`). Every
such run goes through `internal/linttool`; for any other command of those layers the tool is
a denied file, so a question nobody recorded fails the gate.

**The audit.** Every audited result is one line of `<cache>/gates/audit.jsonl`, and the last
step of `make verify-run` fails if one of them differs, or if none was compared (unless the caller set the rate to 0)
(`scripts/cache-audit-check.sh`). Before CP 9.13e only the report said so, and a fixture that
must fail passes its test with one more error in it. Compared are each gate's status and what
the rest of the check takes from a stored result: traces, sizes, lock order and stack use. An
audited result that another `tartarus-lint` built from other answers than the fresh run's is
neither compared nor deleted: it would not have been reused. When the same `tartarus-lint`
gives other answers, the audit fails, whatever the verdict, and a replay is refused.

**Proof.** `TestNarrowedKey`: a change in a part changes the keys of the invocations that list
it, and no other. `TestImageTrace`: each narrowed invocation runs without its domain while the
kernel reports every file any process opens (`internal/imagetrace`, fanotify); no file is
outside the list, and every part of a list is opened. `TestNarrowedReuse`: on images where one
file has one byte more, by key for a compiler, a C library, a runtime header and five lane
files, and by a real check for `tartarus-lint` with the same answers (`layer1-tools` and
Layers 2 to 5 reused), with other answers (only `layer1-tools` reused) and for the DOS compiler
(`layer1-tools`, Layers 3 and 5 reused).
`TestInvocationPrograms`: a gate whose code names a program of a part lists that part, and
every process a narrowed gate starts goes through `internal/confine`. Measurement:
`docs/v0.4.0/research/cp9.13e-narrowed-keys.md`.

**A new tool in the image** needs nothing: it is in `base`, and every gate runs again when it
changes. To take one out of `base`, add it to `imageParts`, list it for the invocations that
use it, add its programs to `partPrograms` in the tests, and add a slice that opens it to
`tracedRuns`.
