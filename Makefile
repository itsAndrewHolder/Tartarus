IMAGE ?= tartarus:dev
# The CBMC (L5) timeout for this repo's own verification (dogfood, test-e2e,
# verify-run, card Verify blocks): 210 s unless the caller sets one (Andrew
# 2026-12-18 for the power-saver profile, ledger L-071; 120 s before, L-032).
# `tartarus check` keeps its own 30 s default for everyone else. The note
# about a slow proof stays at about 60 s: 28% of the limit.
# TestRepoFormalTimeout holds every copy of both numbers to these.
TARTARUS_FORMAL_TIMEOUT ?= 210
export TARTARUS_FORMAL_TIMEOUT
TARTARUS_L5_BUDGET_SHARE ?= 28
export TARTARUS_L5_BUDGET_SHARE
# VERSION (repo root) is the only place the version number is written.
VERSION_NUM := $(shell cat VERSION 2>/dev/null)
$(if $(VERSION_NUM),,$(error VERSION file missing or empty))
VERSION_TAG := v$(VERSION_NUM)
# CP 7.15a: every recipe line runs inside the host budget: on the CPU island
# (the desktop keeps TARTARUS_HOST_RESERVE_CPUS, default 4), nice 10,
# GOMAXPROCS at the island's size and a 4 GiB user scope. Set after the
# $(shell) calls above, which need no bounds.
SHELL := $(dir $(abspath $(firstword $(MAKEFILE_LIST))))scripts/host-bounded.sh
.SHELLFLAGS := /bin/sh -c
SKILL_SRC := $(abspath skills/tartarus)
SKILL_DST ?= $(HOME)/.agents/skills/tartarus

.PHONY: all image image-report build build-docker doctor impl-profile impl-profile-check generate lint-go lint-docs test-unit test-image test-e2e test-e2e-affected transcripts-regen test-timing test-timing-e2e dogfood verify-run verify-units core-sizes core-sizes-record check-all lint-runtimes sarif-validate install-skill clean

all: build image

# All Docker builds go through the bounded helper (timeout, cgroup-limited
# builder, orphan-cleanup trap); see scripts/docker-bounded.sh.
# Before overwriting tartarus:dev, preserve its previous ID as tartarus:pre-last
# unless an explicit tartarus:pre-* rollback tag already points to it.
image: build
	@if [ "$(IMAGE)" = "tartarus:dev" ]; then scripts/image-rollback.sh auto-save; fi
	scripts/docker-bounded.sh build --build-arg TARTARUS_VERSION=$(VERSION_TAG) -t $(IMAGE) -f docker/Dockerfile .

# CP 7.19d: the runner is built on the host, installed by digest under
# $HOME/.cache/tartarus/runner/ and mounted read-only into every sandbox;
# bin/tartarus pins that digest (the runner itself never holds it).
# Local `make build` also sets devBuild=1 so `./bin/tartarus` defaults to
# `tartarus:dev` instead of an older published GHCR digest (released binaries
# leave devBuild unset and keep defaulting to docker/image.digest).
RUNNER_DIGEST_VAR := github.com/itsAndrewHolder/Tartarus/internal/docker.runnerDigest
DEV_BUILD_VAR := github.com/itsAndrewHolder/Tartarus/internal/docker.devBuild
# CP 7.19e: the gate code closure table (internal/gates/closure_gen.json and
# closure_gen.go, docs/gate-keys.md §3) is regenerated first, so the host
# binary and the runner built next carry the table of their own sources;
# TestGateClosureTable/fresh fails when a commit leaves it stale.
# CP 8.21e: bin/tartarus is replaced only when its bytes change, so the Go
# test cache (which keys on the mtime of files a test reads) survives a no-op
# build: tests reading bin/tartarus re-ran on every preflight before.
# CP 8.27a: the binary is linked outside the repo (one file, overwritten by
# the next build, under a lock because two checkouts may build at once) and
# enters bin/ only when it differs. Tests that walk the repo (internal/gates,
# 210 s) key on bin/'s own mtime, which a temporary file there changed on
# every build. Without flock (not Linux) the link stays in this checkout's bin/.
BUILD_LINK_DIR := $(HOME)/.cache/tartarus/build
build:
	mkdir -p bin "$(BUILD_LINK_DIR)"
	go run ./internal/gates/closuregen || { echo "build: gate code table FAILED" >&2; exit 1; }
	@RD=$$(go run ./internal/docker/installrunner) || { echo "build: runner build FAILED" >&2; exit 1; }; \
		NEW="$(BUILD_LINK_DIR)/tartarus"; \
		if command -v flock >/dev/null 2>&1; then \
		exec 9>"$(BUILD_LINK_DIR)/lock"; flock 9 || { echo "build: lock FAILED" >&2; exit 1; }; \
		else NEW=bin/.tartarus.link; fi; \
		go build -trimpath -ldflags "-X main.Version=$(VERSION_TAG) -X $(RUNNER_DIGEST_VAR)=$$RD -X $(DEV_BUILD_VAR)=1" -o "$$NEW" ./cmd/tartarus || \
		{ echo "build: tartarus build FAILED" >&2; exit 1; }; \
		cmp -s "$$NEW" bin/tartarus || \
		{ cp "$$NEW" bin/.tartarus.new && mv -f bin/.tartarus.new bin/tartarus; } || \
		{ echo "build: installing bin/tartarus FAILED" >&2; exit 1; }; \
		echo "build: bin/tartarus pins runner $$RD" >&2

build-docker:
	mkdir -p bin
	scripts/docker-bounded.sh build --build-arg TARTARUS_VERSION=$(VERSION_TAG) --target cli-export --output ./bin -f docker/Dockerfile .

# Regenerate embedded inputs (docker/image.digest -> internal/docker/image.digest, VERSION).
generate:
	go generate ./internal/docker ./internal/version ./internal/osgen ./internal/atomgen ./internal/ctxgen

doctor: build
	./bin/tartarus doctor --image $(IMAGE)

# CP 2.10: re-probe each lane's implementation-defined behaviour into
# docs/impl (Dir 1.1); the check target fails when the committed docs drift.
impl-profile: build
	./bin/tartarus doctor --image $(IMAGE) --impl-profile --write-docs docs/impl

impl-profile-check: impl-profile
	git diff --exit-code -- docs/impl
	! git status --porcelain -- docs/impl | grep .

image-report: build
	./bin/tartarus doctor --image $(IMAGE) --image-report

lint-go:
	@unfmt=$$(gofmt -s -l .); if [ -n "$$unfmt" ]; then echo "Unformatted Go files:"; echo "$$unfmt"; exit 1; fi
	go vet ./...

# CP 7.19i (Rev 8.3 Q17): verify generated CLI command list (skills/tartarus/SKILL.md)
# and human rule reference (docs/rules.md) stay in sync with CLI help and ruleRegistry.
lint-docs:
	scripts/gen-skill-commands.sh --check
	scripts/gen-rules-md.sh --check

test-unit:
	go test -v ./cmd/... ./internal/...

# CP 9.13c: every Go test that needs the image, outside internal/e2e, and no
# skip that scripts/image-tests.sh does not list. Without it those tests ran only
# when someone set TARTARUS_IMAGE by hand.
test-image: build
	TARTARUS_IMAGE="$(IMAGE)" scripts/image-tests.sh

# CP 7.15a: the objconst pre-conversion commit is fetched first, serially
# (the test still fetches it itself and fails, never skips, without it); the
# suite runs; then its timing test runs alone (test-timing-e2e).
#
# CP 7.19b: independent tests run in parallel (E2E_PARALLEL at once); the
# sandbox containers they start are capped run-wide by
# TARTARUS_E2E_CONTAINERS (default 3 since CP 8.21j, measured faster with the same verdicts;
# 2 from CP 7.19b, Andrew 2026-12-12; at most what the host budget holds;
# each has the size every check takes (CP 9.13b), so the run reuses what dogfood
# passed; internal/e2e/run_test.go).
# Shared fixtures are copied once per run. test-e2e-affected BASE=<commit>
# runs only the tests the change since BASE reaches (Go code by the closure
# table, CP 7.19e; other paths by internal/e2e/affected.json; a path neither
# covers selects the whole suite): checkpoint edit loops and the fast card
# close (scripts/card-verify.sh, CP 8.21j, BASE = the newest commit with a
# trailing pass stamp), never a milestone close; make verify-run runs the
# whole suite, in the trailing run of every closed commit.
# -count=1: go's test cache cannot see what the run reads (the image, the
# binary's sandboxes, the env TestMain reads), so it would replay a pass.
OBJCONST_PRE := 4d27dde860fb2b6fca1313d589f4d6d22d309091
TARTARUS_E2E_CONTAINERS ?= 3
E2E_PARALLEL ?= 64
E2E_ENV = TARTARUS_E2E=1 TARTARUS_BIN="$(abspath bin/tartarus)" TARTARUS_IMAGE="$(IMAGE)" TARTARUS_E2E_CONTAINERS="$(TARTARUS_E2E_CONTAINERS)"
test-e2e: build
	git cat-file -e $(OBJCONST_PRE)^{commit} 2>/dev/null || timeout 300 git fetch --no-tags --depth=1 origin $(OBJCONST_PRE) || \
		echo "warning: $(OBJCONST_PRE) is not available; TestObjConstZeroCostE2E/bench will fail" >&2
	$(E2E_ENV) go test -v -count=1 -timeout 55m -parallel $(E2E_PARALLEL) ./internal/e2e
	$(MAKE) --no-print-directory test-timing-e2e

test-e2e-affected: build
	@test -n "$(BASE)" || { echo "usage: make test-e2e-affected BASE=<commit>" >&2; exit 2; }
	@RUN=$$(go run ./internal/e2e/affected/select --base "$(BASE)") || exit 1; \
		if [ -z "$$RUN" ]; then echo "e2e-affected: no E2E test reads the change; nothing to run"; exit 0; fi; \
		case "$$RUN" in .|*TestObjConstZeroCostE2E*) \
			git cat-file -e $(OBJCONST_PRE)^{commit} 2>/dev/null || timeout 300 git fetch --no-tags --depth=1 origin $(OBJCONST_PRE) || \
				echo "warning: $(OBJCONST_PRE) is not available; TestObjConstZeroCostE2E/bench will fail" >&2;; esac; \
		$(E2E_ENV) go test -v -count=1 -timeout 55m -parallel $(E2E_PARALLEL) ./internal/e2e -run "$$RUN" || exit 1; \
		case "$$RUN" in .|*TestObjConstZeroCostE2E*) $(MAKE) --no-print-directory test-timing-e2e;; esac

# CP 7.19c (Rev 8.3 Q13): new E2E tests are transcripts
# (internal/e2e/transcripts/*.txt, docs/transcripts.md), replayed by
# TestTranscripts inside test-e2e. transcripts-regen reruns them, rewrites each
# file's exit code and normalized stdout, and prints the diff to review.
transcripts-regen: build
	$(E2E_ENV) TARTARUS_TRANSCRIPTS_REGEN=1 go test -count=1 -timeout 30m -parallel $(E2E_PARALLEL) ./internal/e2e -run '^TestTranscripts$$'
	@git status --short -- internal/e2e/transcripts
	@git diff --stat -- internal/e2e/transcripts
	@git --no-pager diff -- internal/e2e/transcripts

# CP 7.15a: timing tests run in their own invocation with nothing else of
# Tartarus running, one at a time, on the bench CPU (TARTARUS_BENCH_CPU,
# default the island's last). The pass rule is the paired one (ratio >=
# 1 - A/A spread) with a 5% spread ceiling: above it a test measures once
# more, then fails "timing inconclusive"; rerun the timing set when quiet.
# scripts/run-alone.sh fails unless each named test printed --- PASS (a -run
# that matches nothing, or a skip, exits 0). CP 8.21j: it first takes the
# timing lock (scripts/trailing-verify.sh timing-lock), which a trailing
# verify-run holds from start to end, so no timing test runs beside one.
# CP 8.21k quiet mode: every recipe line is registered host work
# (scripts/host-bounded.sh, this file's SHELL); run-alone.sh then closes the
# gate to new registrations and waits for the others to finish, so a timing
# test runs on a quiet host. Its own registration (this recipe's) never
# counts.
test-timing-e2e: build
	TARTARUS_E2E=1 TARTARUS_E2E_CONTAINERS=1 TARTARUS_BIN="$(abspath bin/tartarus)" TARTARUS_IMAGE="$(IMAGE)" scripts/run-alone.sh TestObjConstZeroCostE2E/bench -- \
		go test -v -count=1 -timeout 55m ./internal/e2e -run '^TestObjConstZeroCostE2E$$/^bench$$'

test-timing: build
	scripts/run-alone.sh TestPairedVerdict,TestSlowSyntheticCoreFails -- go test -v -count=1 ./internal/timing -run '^(TestPairedVerdict|TestSlowSyntheticCoreFails)$$'
	TARTARUS_IMAGE="$(IMAGE)" scripts/run-alone.sh TestBenchRepeatStability/within_3_percent -- go test -v -count=1 -timeout 15m ./internal/gates -run '^TestBenchRepeatStability$$'
	TARTARUS_IMAGE="$(IMAGE)" scripts/run-alone.sh TestBenchRatioStability/within_3_percent -- go test -v -count=1 -timeout 15m ./internal/gates -run '^TestBenchRatioStability$$'
	TARTARUS_IMAGE="$(IMAGE)" scripts/run-alone.sh TestSiteAssertGate -- go test -v -count=1 -timeout 30m ./internal/gates -run '^TestSiteAssertGate$$'
	TARTARUS_IMAGE="$(IMAGE)" scripts/run-alone.sh TestInlineParity/c99_matches_baseline -- go test -v -count=1 -timeout 15m ./internal/export -run '^TestInlineParity$$/^c99_matches_baseline$$'
	TARTARUS_IMAGE="$(IMAGE)" scripts/run-alone.sh TestRestrictParity/c99_not_slower -- go test -v -count=1 -timeout 15m ./internal/export -run '^TestRestrictParity$$/^c99_not_slower$$'
	$(MAKE) --no-print-directory test-timing-e2e

# CP 7.17a (Q6): the red-phase rehearsals of t_cscan and t_json keep the
# red-phase contract run and a green run of the lock and contract gates
# under the stub-derived lock (host L0 gates incl. VerifyLock, then the core
# lock verifier, which must have run and passed); L1-L5 on those sources run
# once, in the slice loop (TestDogfoodRehearsalInputs proves the green copy
# has no other input). The slice loop copies each slice before the ones that
# depend on it, spill deps included (CP 7.19, 7.19a, 7.24: t_pool, t_vec, t_map, t_sb and t_list link t_spill).
# CP 9.9: t_atomic, t_spinlock and t_page_shared come before the shared t_pool and t_vec.
# CP 8.21e: every slice is copied first, then one `tartarus check` over all of
# them runs $$TARTARUS_CHECK_JOBS (default 3) side by side on the island, each
# sandbox taking CPU tokens and memory from the host-wide ledger; the output
# comes per slice, in this order, under "=== Checking <dir> ===".
dogfood: build
	@TMPD=$$(mktemp -d); trap 'rm -rf "$$TMPD"' EXIT; \
		mkdir -p "$$TMPD/red_cscan" "$$TMPD/core/red_tjson" "$$TMPD/docs"; \
		git init -q "$$TMPD"; \
		for d in docs/specs docs/cleanroom; do [ -d "$$d" ] && cp -a "$$d" "$$TMPD/docs/"; done; \
		cp -a core/t_cscan/. "$$TMPD/red_cscan/"; \
		rm -f "$$TMPD/red_cscan/.tartarus-lock.json" "$$TMPD/red_cscan/.tartarus-state.json"; \
		printf '/* @tartarus-file version=$(VERSION_NUM) schema=1 env=freestanding mem=no_alloc */\n#include "t_cscan.h"\nvoid t_cscan_result_init(t_cscan_result_t *out) { (void)out; }\nt_bool t_cscan_buffer(const t_u8 *buf, size_t len, t_bool is_cpp_ext, t_cscan_result_t *out) { (void)buf; (void)len; (void)is_cpp_ext; (void)out; return T_FALSE; }\n' > "$$TMPD/red_cscan/t_cscan_lex.c"; \
		grep -E '^const .*=' core/t_cscan/t_cscan_lex.c >> "$$TMPD/red_cscan/t_cscan_lex.c"; \
		./bin/tartarus check "$$TMPD/red_cscan" --phase contract --image $(IMAGE) --json >/dev/null || exit 1; \
		cp core/t_cscan/t_cscan_lex.c "$$TMPD/red_cscan/t_cscan_lex.c"; \
		./bin/tartarus check "$$TMPD/red_cscan" --phase verify --only L0-core-lock-verify --image $(IMAGE) --json | jq -e '.status == "pass" and any(.gates[]; .name == "L0-core-lock-verify" and .status == "pass")' >/dev/null || exit 1; \
		cp -a core/t_json/. "$$TMPD/core/red_tjson/"; \
		rm -f "$$TMPD/core/red_tjson/.tartarus-lock.json" "$$TMPD/core/red_tjson/.tartarus-state.json"; \
		printf '/* @tartarus-file version=$(VERSION_NUM) schema=2 env=freestanding mem=no_alloc compliance=portable */\n#include "t_json.h"\nt_json_status_t t_json_init(t_json_parser_t *p) { (void)p; return T_JSON_ERR_ARG; }\nt_json_status_t t_json_parse(t_json_parser_t *p, const t_u8 *buf, t_u32 len, t_json_tok_t *tokens, t_u32 max_tokens, t_u32 *out_count) { (void)p; (void)buf; (void)len; (void)tokens; (void)max_tokens; (void)out_count; return T_JSON_ERR_ARG; }\nt_json_status_t t_json_escape_str(const t_u8 *src, t_u32 src_len, t_u8 *dst, t_u32 dst_cap, t_u32 *out_len) { (void)src; (void)src_len; (void)dst; (void)dst_cap; (void)out_len; return T_JSON_ERR_ARG; }\nt_u32 t_json_table_entry(t_json_table_t tbl, t_u8 b) { (void)tbl; (void)b; return 0U; }\n' > "$$TMPD/core/red_tjson/t_json.c"; \
		grep -E '^const .*=' core/t_json/t_json.c >> "$$TMPD/core/red_tjson/t_json.c"; \
		./bin/tartarus check "$$TMPD/core/red_tjson" --phase contract --image $(IMAGE) --json >/dev/null || exit 1; \
		cp core/t_json/t_json.c "$$TMPD/core/red_tjson/t_json.c"; \
		./bin/tartarus check "$$TMPD/core/red_tjson" --phase verify --only L0-core-lock-verify --image $(IMAGE) --json | jq -e '.status == "pass" and any(.gates[]; .name == "L0-core-lock-verify" and .status == "pass")' >/dev/null || exit 1; \
		DIRS=; for s in t_rtmath t_cscan t_json t_sha256 t_diff t_pcheck t_lock t_u64 t_f64 t_fixed t_arena t_page t_os t_host t_page_policy t_spill t_atomic t_spinlock t_page_shared t_pool t_vec t_map t_str t_fmt t_sb t_opt t_topo t_ring t_threads t_list t_sort t_prng t_ctx; do \
			cp -a "core/$$s" "$$TMPD/core/$$s" || exit 1; \
			rm -f "$$TMPD/core/$$s/.tartarus-state.json"; \
			DIRS="$$DIRS $$TMPD/core/$$s"; \
		done; \
		./bin/tartarus check $$DIRS --phase verify --image $(IMAGE) || exit 1

# CP 9.13g: every core's own size on every lane, against docs/core-size.json
# (TestCoreSizesE2E does the same in make test-e2e). core-sizes-record writes
# the rows of the cores that changed; REASON says why they grew.
core-sizes: build
	go run ./internal/coresize/measure -image $(IMAGE)

core-sizes-record: build
	@[ -n "$(CORES)" ] || { echo 'usage: make core-sizes-record CORES="t_x ..." REASON="why they grew" (CORES=all: every core)' >&2; exit 2; }
	go run ./internal/coresize/measure -image $(IMAGE) -record "$(CORES)" -reason "$(REASON)"

# CP 7.17a (Q3): one verification = make dogfood then make test-e2e (and, since
# CP 9.13c, make test-image) sharing
# one fresh gate cache, so e2e never re-runs a gate dogfood already ran and
# nothing from an earlier run counts for L1-L4 (L5 proofs come from the
# persistent proof store on an exact key). The run cache lives under
# ~/.cache/tartarus/runs (never /tmp) and is removed on exit; a killed run's
# is swept by check's daily tidy and tartarus cleanup after 2 days.
# CP 8.21d: VERIFY_RUN_KEEP=1 keeps the fresh cache and prints
# "verify-run: kept gate cache <dir>" on exit, pass or fail, so the caller
# (scripts/card-verify.sh's spine) reuses it for the card's lines and removes
# it itself. Without it the cache is removed on exit, as before.
# CP 8.21e: TARTARUS_CACHE_AUDIT defaults to 5 here (re-run 5% of reused
# results and fail on a different verdict); 0 everywhere else.
verify-run: build
	@mkdir -p "$$HOME/.cache/tartarus/runs" || exit 1; \
		RUN=$$(mktemp -d "$$HOME/.cache/tartarus/runs/run-XXXXXX") || exit 1; \
		if [ "$${VERIFY_RUN_KEEP:-}" = 1 ]; then trap 'echo "verify-run: kept gate cache $$RUN" >&2' EXIT; else trap 'rm -rf "$$RUN"' EXIT; fi; \
		echo "verify-run: gate cache $$RUN" >&2; \
		export TARTARUS_CACHE_AUDIT="$${TARTARUS_CACHE_AUDIT:-5}"; \
		TARTARUS_CACHE_DIR="$$RUN" $(MAKE) --no-print-directory dogfood || exit 1; \
		TARTARUS_CACHE_DIR="$$RUN" $(MAKE) --no-print-directory test-e2e || exit 1; \
		TARTARUS_CACHE_DIR="$$RUN" $(MAKE) --no-print-directory test-image || exit 1; \
		scripts/cache-audit-check.sh "$$RUN" "$$TARTARUS_CACHE_AUDIT" || exit 1

# CP 9.19a: what make verify-run leaves out, for the trailing run that earns a
# commit its stamp (scripts/trailing-verify.sh): every Go test and the lints. The
# tests read the image by name, so it is always the one of this commit.
# TestVerifyUnitsIsWhole (internal/cards) holds the four parts.
verify-units: build
	TARTARUS_IMAGE="$(IMAGE)" go test -count=1 ./...
	$(MAKE) --no-print-directory lint-go
	$(MAKE) --no-print-directory lint-docs
	$(MAKE) --no-print-directory lint-runtimes

check-all: lint-go lint-docs test-unit doctor verify-run lint-runtimes

install-skill:
	mkdir -p $(dir $(SKILL_DST))
	ln -sfn "$(SKILL_SRC)" "$(SKILL_DST)"
	@echo "Installed skill symlink: $(SKILL_DST) -> $(SKILL_SRC)"

clean:
	rm -rf bin tools/tartarus-lint/build

# CP 0.13: tartarus-lint over the runtime sources (bounded Docker); fails on any
# finding not recorded in docs/misra/own-findings.json (CP 2.12).
lint-runtimes: build
	TARTARUS_IMAGE=$(IMAGE) scripts/lint-runtimes.sh

# CP 1.4: TestSarifE2E writes the SARIF report of a locked copy of fixture 03
# to a temporary file (CP 7.15a: never into the repo tree); the pinned check-jsonschema validates it
# against the vendored OASIS schema.
sarif-validate: build
	@OUT=$$(mktemp "$${TMPDIR:-/tmp}/tartarus-sarif.XXXXXX") || exit 1; trap 'rm -f "$$OUT"' EXIT; \
		TARTARUS_E2E=1 TARTARUS_BIN=$(CURDIR)/bin/tartarus TARTARUS_IMAGE=$(IMAGE) \
		TARTARUS_SARIF_OUT="$$OUT" \
		go test ./internal/e2e/... -run 'TestSarifE2E' -count=1 || exit 1; \
		scripts/check-jsonschema.sh --schemafile schemas/sarif-schema-2.1.0.json "$$OUT" || exit 1
