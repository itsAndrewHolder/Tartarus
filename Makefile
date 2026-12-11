IMAGE ?= tartarus:dev
# VERSION (repo root) is the only place the version number is written.
VERSION_NUM := $(shell cat VERSION 2>/dev/null)
$(if $(VERSION_NUM),,$(error VERSION file missing or empty))
VERSION_TAG := v$(VERSION_NUM)
SKILL_SRC := $(abspath skills/tartarus)
SKILL_DST ?= $(HOME)/.agents/skills/tartarus

.PHONY: all image image-report build build-docker doctor impl-profile impl-profile-check generate lint-go test-unit test-e2e dogfood check-all lint-runtimes sarif-validate install-skill clean

all: build image

# All Docker builds go through the bounded helper (timeout, cgroup-limited
# builder, orphan-cleanup trap); see scripts/docker-bounded.sh.
image: build
	scripts/docker-bounded.sh build --build-arg TARTARUS_VERSION=$(VERSION_TAG) -t $(IMAGE) -f docker/Dockerfile .

build:
	mkdir -p bin
	go build -trimpath -ldflags "-X main.Version=$(VERSION_TAG)" -o bin/tartarus ./cmd/tartarus

build-docker:
	mkdir -p bin
	scripts/docker-bounded.sh build --build-arg TARTARUS_VERSION=$(VERSION_TAG) --target cli-export --output ./bin -f docker/Dockerfile .

# Regenerate embedded inputs (docker/image.digest -> internal/docker/image.digest, VERSION).
generate:
	go generate ./internal/docker ./internal/version ./internal/osgen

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

test-unit:
	go test -v ./cmd/... ./internal/...

test-e2e: build
	TARTARUS_E2E=1 TARTARUS_BIN="$(abspath bin/tartarus)" TARTARUS_IMAGE="$(IMAGE)" \
		go test -v -timeout 55m ./internal/e2e/...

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
		./bin/tartarus check "$$TMPD/red_cscan" --phase verify --image $(IMAGE) || exit 1; \
		cp -a core/t_json/. "$$TMPD/core/red_tjson/"; \
		rm -f "$$TMPD/core/red_tjson/.tartarus-lock.json" "$$TMPD/core/red_tjson/.tartarus-state.json"; \
		printf '/* @tartarus-file version=$(VERSION_NUM) schema=2 env=freestanding mem=no_alloc compliance=portable */\n#include "t_json.h"\nt_json_status_t t_json_init(t_json_parser_t *p) { (void)p; return T_JSON_ERR_ARG; }\nt_json_status_t t_json_parse(t_json_parser_t *p, const t_u8 *buf, t_u32 len, t_json_tok_t *tokens, t_u32 max_tokens, t_u32 *out_count) { (void)p; (void)buf; (void)len; (void)tokens; (void)max_tokens; (void)out_count; return T_JSON_ERR_ARG; }\nt_json_status_t t_json_escape_str(const t_u8 *src, t_u32 src_len, t_u8 *dst, t_u32 dst_cap, t_u32 *out_len) { (void)src; (void)src_len; (void)dst; (void)dst_cap; (void)out_len; return T_JSON_ERR_ARG; }\nt_u32 t_json_table_entry(t_json_table_t tbl, t_u8 b) { (void)tbl; (void)b; return 0U; }\n' > "$$TMPD/core/red_tjson/t_json.c"; \
		grep -E '^const .*=' core/t_json/t_json.c >> "$$TMPD/core/red_tjson/t_json.c"; \
		./bin/tartarus check "$$TMPD/core/red_tjson" --phase contract --image $(IMAGE) --json >/dev/null || exit 1; \
		cp core/t_json/t_json.c "$$TMPD/core/red_tjson/t_json.c"; \
		./bin/tartarus check "$$TMPD/core/red_tjson" --phase verify --image $(IMAGE) || exit 1; \
		for s in t_rtmath t_cscan t_json t_sha256 t_diff t_pcheck t_lock t_u64 t_f64 t_fixed t_arena t_page t_pool t_vec t_map t_str t_fmt t_sb t_os; do \
			echo "=== Dogfood verifying core/$$s (22 gates) ==="; \
			cp -a "core/$$s" "$$TMPD/core/$$s"; \
			rm -f "$$TMPD/core/$$s/.tartarus-state.json"; \
			./bin/tartarus check "$$TMPD/core/$$s" --phase verify --image $(IMAGE) || exit 1; \
		done

check-all: lint-go test-unit doctor dogfood test-e2e lint-runtimes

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
# to .tartarus/sarif/out.sarif; the pinned check-jsonschema validates it
# against the vendored OASIS schema.
sarif-validate: build
	mkdir -p .tartarus/sarif
	TARTARUS_E2E=1 TARTARUS_BIN=$(CURDIR)/bin/tartarus TARTARUS_IMAGE=$(IMAGE) \
		TARTARUS_SARIF_OUT=$(CURDIR)/.tartarus/sarif/out.sarif \
		go test ./internal/e2e/... -run 'TestSarifE2E' -count=1
	scripts/check-jsonschema.sh --schemafile schemas/sarif-schema-2.1.0.json .tartarus/sarif/out.sarif
