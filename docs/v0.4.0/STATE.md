# v0.4.0 progress state

> Read `RESUME.md` first. This file is the single progress pointer. Workers update it at the end of every checkpoint.

| Field | Value |
| :- | :- |
| Plan revision | Rev 8.1 (Rev 8 + Q43/Q44 preprocessor-free Tier 0, 279 checkpoints), signed off by Andrew 2026-12-04 |
| Milestone | M0: Trust baseline and repo hygiene (in progress) |
| **Current** | none |
| **Next** | **CP 0.9: Commit the foreign-dependency ledger with a shrink-only CI check** |
| Milestone go-ahead (D1) | given for M0 (Andrew, 2026-12-04; local commits only, pushes and tags confirmed separately) |
| Branch | `m0` (local; Andrew pushes once at the end of M0, see RESUME "Milestone CI gate") |
| Last tag | `v0.3.0` |

## Done log

| Date | CP | Result |
| :- | :- | :- |
| 2026-12-04 | 0.0 | Plan pack installed at `docs/v0.4.0/` (19 checkpoint files); repo copy is canonical. |
| 2026-12-04 | 0.1 | `VERSION` is the single version source; `internal/version` (generated `Number`/`Tag`) replaces 32 Go literals, Makefile and Dockerfile read it; literal test guards regressions. |
| 2026-12-04 | 0.2 | All 6 `FROM`s pinned by digest; 5 downloads `sha256sum -c` checked (tamper test fails as intended); `scripts/docker-bounded.sh` (cgroup-capped buildx builder 6 GiB/2 CPU, timeouts, orphan trap) drives `make image`; doctor green. |
| 2026-12-04 | 0.3 | `.github/workflows/ci.yml` (lint-go, unit, tartarus-lint on LLVM 20, registry/schema tests; no image) green on PR #1, run 47315743900. PR #1 merged to `main` as `4188a95`. |
| 2026-12-04 | 0.4 | `.github/workflows/nightly.yml` (daily + dispatch + PR-on-self; free disk, bounded buildx build with GHCR registry cache, doctor, dogfood, e2e, `if: always()` orphan check). Local Verify green: image, doctor, dogfood (all gates), e2e 196 s, 0 orphans. Remote run deferred to the M0 CI gate. |
| 2026-12-04 | 0.5 | `tartarus doctor --image-report [--budget-file]` (`internal/gates/imagereport.go`): per-layer sizes, `T-IMAGE-OVER-BUDGET` (cap + Wine allowance, release + additions) and `T-IMAGE-BUDGET-FILE`; `docker/image-budget.json` cap 4500000000, release 3519517397 (measured); `make image-report`; nightly step. Verify green, tiny budget fails as intended. |
| 2026-12-04 | 0.6 | `.github/workflows/publish-image.yml` (tags `v*` + dispatch: bounded build, image budget, `scripts/check-image-contents.sh` (no MS SDK/MISRA text; negative test fails as intended), push with SBOM + `provenance=mode=max`, `attest-build-provenance`, SBOM SPDX check, digest to summary and artifact); `docker/image.digest` = `unpublished`; `image_digest_test.go`. Local checks green; publish deferred to the M0 CI gate. |
| 2026-12-04 | 0.7 | `docker.DefaultImage()` (`--image` > `TARTARUS_IMAGE` > embedded pinned digest > `tartarus:dev` while unpublished); `EnsureImage` inspects, pulls once (20 min, progress on stderr), never pulls local names, offline/auth/daemon error `T-IMAGE-PULL`; wired into check, amend, triage, doctor, ratchet, setup-msvc; 32 `make image` hints now the developer form; `make generate`. Verify green. |
| 2026-12-04 | 0.8 | `.github/workflows/release.yml` (tag `v*`: tag must equal `v$(cat VERSION)`, 6 CGO-free builds, tar.gz/zip, `SHA256SUMS`, `gh release`); `install.sh` (POSIX, no sudo, checksum-verified, latest or `TARTARUS_VERSION`); `scripts/test-install.sh` (offline, tamper fails); `ci.yml` cross-compile + shellcheck step. Six targets build, shellcheck clean (pinned container), `go install` prints v0.3.0. |

## Deferred to the milestone CI gate

Checked after Andrew's single end-of-milestone push, against the PR for the milestone branch.

| CP | Check | Status |
| :- | :- | :- |
| 0.4 | `nightly` workflow runs once (PR trigger on `nightly.yml`, then one `workflow_dispatch` after merge) and concludes `success` | open |
| 0.4 | The nightly run's "Orphan check (always)" step reports `removed 0 ` | open |
| 0.5 | Nightly "Image report" step passes on the CI-built image (see the size-drift note) | open |
| 0.6 | After merge: one `publish-image` `workflow_dispatch`; it passes (budget, contents, SBOM, attestation) | open |
| 0.6 | Commit the run's digest line to `docker/image.digest` and `make generate` (PR via `git-app.sh`); `TestImageDigestPinned` passes on the real digest | open |
| 0.6 | **Andrew:** make the `tartarus` GHCR package public (GitHub → Packages → tartarus → settings); then anonymous `scripts/docker-bounded.sh pull` of the digest and `inspect … '{{json .SBOM}}'` succeed | open |
| 0.8 | `ci.yml` cross-compile + shellcheck + `test-install.sh` step passes on the runner; first real `install.sh` run happens after the v0.4.0 release tag (Andrew) | open |
| 0.3 | Clear CI warnings: Node 20 deprecation (`actions/checkout@v4`, `setup-go@v5`) and setup-go cache warning (no `go.sum`) | fixed on `m0` (checkout@v7, setup-go@v7 with `cache: false`); confirm no warnings in the PR run |

## Notes for later

- CP 0.4 choices: the job also runs on a PR that changes `nightly.yml` (schedule/dispatch only see `main`, so the PR proves it before merge); `make build` runs before the image build because the helper's cleanup trap needs `bin/tartarus`; build step sets `DOCKER_TIMEOUT=5400` for cold builds. Both workflows moved to `actions/checkout@v7`, `setup-go@v7` (`cache: false`, no `go.sum`), `setup-buildx-action@v4`, `login-action@v4` (clears the CP 0.3 warnings; confirm at the gate).
- CP 0.5 choices: a missing or invalid budget file is its own error (`T-IMAGE-BUDGET-FILE`), never a guessed zero budget; history is read with `--human=false` so sizes are exact bytes; `release_bytes` = `docker image inspect` Size of today's local `tartarus:dev`. **Size-drift risk:** apt packages are not version-pinned and the CI runner may use a different image store, so the CI-built image can differ from 3519517397 bytes and trip the ratchet. If it does at the M0 gate, record the measured difference as an addition with its reason (or re-baseline `release_bytes` at the v0.4.0 release); do not add slack.
- CP 0.6 choices: the workflow does **not** open the digest PR itself (card Do 3); that would need `contents: write`, `pull-requests: write` and the repo setting that lets Actions create PRs. It writes the digest to the job summary and an `image-digest` artifact, and the agent commits it with the App. Dispatch builds are tagged `sha-<12 hex>`, tag pushes use the tag name. The content check targets the xwin SDK layout and MS `.lib` names (Open Watcom and mingw-w64 ship their own free `windows.h`, which are allowed). The push build reuses the loaded build's cache in the same job, so the budget/content checks see the pushed bytes. Subagent review applied: `--cache-to` on the first build, SPDX-presence SBOM check, wider `.lib` patterns.
- CP 0.7 choices: `export` gets no `EnsureImage` (card Do 3 lists it) because it never runs the sandbox (it compiles with host `cc`/`c++`), so it must not trigger a 4 GB pull; `ratchet` and `setup-msvc` do run the sandbox and were added. Local image names (no registry host) are never pulled; a missing one gets a build hint. The embedded copy is `internal/docker/image.digest` (`go generate ./internal/docker`, `make generate`; `TestEmbeddedDigestMatchesRepo`). When the M0 gate commits the real digest, run `make generate` in the same commit.
- CP 0.8 choices: Do 3 needed no code (CP 0.1 already defaults `main.Version` to `version.Tag`, so `go install` reports the right version). The host has no shellcheck; it ran in `koalaman/shellcheck@sha256:c9a9cafa…c00f` through `docker-bounded.sh` (no network); CI uses the runner's shellcheck.
- Plan change (Andrew, 2026-12-04): RESUME standing rule **Milestone CI gate**: remote CI is batched per milestone branch; one push from Andrew per milestone.

- CP 0.0 card: Do step 3 (edit repo `RESUME.md`) conflicts with Verify (repo `RESUME.md` byte-identical to the pack). Resolved by applying the same one-paragraph edit to the pack's `RESUME.md`; no test weakened. The pack folder is superseded.
- CP 0.0: `evidence.md` §4.3 still named the removed Rev 7 permits (Done-when bullet 5 failed). Replaced the 6 permit answers and the 19.2 "permit" row with the Rev 8 compliant mechanisms from `plan.md` §1, in both the pack and the repo copy (still byte-identical).
- **Plan-wide Verify defect (RESOLVED 2026-12-04, see the next note):** under `set -euo pipefail`, a `! cmd` line never aborts the script (bash ignores errexit for `!`-negated pipelines), so every `! grep …` expected-empty check in the cards passes even when it matches. `_TEMPLATE.md` line 16 prescribes this form. Proposed fix: one sweep rewriting each `! grep …` Verify line to `! grep … || false` (or `test "$(… | grep -c …)" -eq 0`), plus the template rule. Until then, workers append `|| false` when running Verify (stricter, never weaker). CP 0.0 was verified that way.
- 2026-12-04, plan fix applied at Andrew's request: all 72 negated Verify checks in `M*.md` now end in `|| false`; `_TEMPLATE.md` and `RESUME.md` state the rule. Also fixed 3 M10 Verify blocks (10.x cards at M10.md lines ~281/333/385) where a check had been spliced inside the `trap '…cleanup…' EXIT` string; all 279 Verify blocks now pass `bash -n`.
- CP 0.1 choices: generator lives at `internal/version/gen/main.go` (`//go:generate go run ./gen` is emitted into `version.go`; bootstrap with `go run ./gen` if `version.go` is ever deleted). Makefile variables are `VERSION_NUM` and `VERSION_TAG` (the old `VERSION ?=` override is gone; override with `make build VERSION_TAG=…`). `internal/diag/guide.go` imports the package as `tver` because `BuildGuide` has a `version` parameter. Test files (`diag_test.go`, `e2e_test.go`, `export_test.go`) also use `version.Number`, as the Done-when grep covers every `*.go` file.
- CP 0.1 card fix: GNU grep 3.8+ prints `grep -rn … .` paths without `./`, so the card's `grep -v '^./internal/version/version.go:'` never matched; changed to `'^\(\./\)\?internal/version/version.go:'` (both forms). Also, `git diff --exit-code internal/version` cannot see a stale untracked file; CP 0.1 was additionally checked with `cmp` before/after `go generate`.
- CP 0.2 choices: checksums are global `ARG`s at the top of `docker/Dockerfile`, redeclared per stage; the LLVM key is now saved, checked, then `gpg --dearmor`ed (was piped straight from `wget`). Builds run in the buildx builder `tartarus-bounded` (docker-container driver, memory=6g, cpu-quota 200000/100000, verified on the container) and `--load` the result; `make image` now depends on `build` so the cleanup trap has a binary; `make build-docker` also uses the helper. BuildKit warns `SecretsUsedInArgOrEnv` for `LLVM_KEY_SHA256` (name contains KEY; the value is a public checksum): harmless, name kept per the card.
- CP 0.2 card fix: the `systemd-run --user --scope` fallback bounds only the docker CLI client, not dockerd or the build containers; the card now says so and the helper warns when it falls back.
- Card audit of CP 0.3-0.13 (subagent, spot-checked), fixed in `M0.md`: CP 0.3 `gh run list --workflow ci.yml` cannot resolve a workflow that is only on a PR branch (now `--branch`); CP 0.6 Verify calls `docker-bounded.sh` before `./bin/tartarus` exists (now `make build` first); CP 0.7 Verify `doctor --json | head -c 400` dies of SIGPIPE under pipefail (now via a file), and its `make image` check would fail on 33 hint strings in `internal/diag/rules.go` that the card never touched (now in Do 4 and Files); CP 0.11 Verify required the `66_unchecked_write` subtest even when Do 3's documented second path is taken (now conditional).
- CP 0.3: `ci.yml` installs LLVM 20 from apt.llvm.org `noble` with the Dockerfile's key checksum and builds `tartarus-lint` with the Dockerfile's exact CMake line (build dir in `$RUNNER_TEMP`); registry/schema tests are `./internal/diag/...`, `./internal/contract/...`, `./internal/export/...`. actionlint is not installed and running it as a container was refused by the harness, so validation used the card's YAML-parse fallback.
- CP 0.3 card fix: Verify built `tools/tartarus-lint` on the host, which has no LLVM 20 (Arch host); it now builds the Dockerfile's `lint-builder` stage through `docker-bounded.sh`.
- CP 0.3 first CI run failed at `make lint-go`: gofmt 1.24 (CI, from `go.mod`) and gofmt 1.27 (local host) format a multi-line composite literal inside a `return` list differently (`internal/gates/layer4.go`, two sites). Restructured to build the values first, which both versions format identically; checked with the pinned `golang:1.24` image through `docker-bounded.sh`. Lesson: run `make lint-go` under the `go.mod` Go version before pushing. CI warnings left for later (need a workflow push): Node 20 deprecation for `actions/checkout@v4`/`setup-go@v5`; setup-go cache warns because the repo has no `go.sum`.
