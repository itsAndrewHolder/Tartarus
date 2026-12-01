IMAGE ?= tartarus:dev
VERSION ?= v0.1.0
SKILL_SRC := $(abspath skills/tartarus)
SKILL_DST := $(HOME)/.gemini/config/skills/tartarus

.PHONY: all image build build-docker doctor lint-go test-unit test-e2e dogfood check-all install-skill clean

all: build image

image:
	docker build --build-arg TARTARUS_VERSION=$(VERSION) -t $(IMAGE) -f docker/Dockerfile .

build:
	mkdir -p bin
	go build -trimpath -ldflags "-X main.Version=$(VERSION)" -o bin/tartarus ./cmd/tartarus

build-docker:
	mkdir -p bin
	docker build --build-arg TARTARUS_VERSION=$(VERSION) --target cli-export --output ./bin -f docker/Dockerfile .

doctor: build
	./bin/tartarus doctor --image $(IMAGE)

lint-go:
	@unfmt=$$(gofmt -s -l .); if [ -n "$$unfmt" ]; then echo "Unformatted Go files:"; echo "$$unfmt"; exit 1; fi
	go vet ./...

test-unit:
	go test -v ./cmd/... ./internal/...

test-e2e: build
	TARTARUS_E2E=1 TARTARUS_BIN="$(abspath bin/tartarus)" TARTARUS_IMAGE="$(IMAGE)" \
		go test -v ./internal/e2e/...

dogfood: build
	@TMPD=$$(mktemp -d); trap 'rm -rf "$$TMPD"' EXIT; \
		cp -a core/t_cscan/. "$$TMPD/"; \
		printf '#include "t_cscan.h"\nvoid t_cscan_result_init(t_cscan_result_t *out) { (void)out; }\nt_bool t_cscan_buffer(const t_u8 *buf, size_t len, t_bool is_cpp_ext, t_cscan_result_t *out) { (void)buf; (void)len; (void)is_cpp_ext; (void)out; return T_FALSE; }\n' > "$$TMPD/t_cscan_lex.c"; \
		./bin/tartarus check "$$TMPD" --phase contract --image $(IMAGE) --json >/dev/null; \
		cp core/t_cscan/t_cscan_lex.c "$$TMPD/t_cscan_lex.c"; \
		./bin/tartarus check "$$TMPD" --phase verify --image $(IMAGE)

check-all: lint-go test-unit doctor dogfood test-e2e

install-skill:
	mkdir -p $(dir $(SKILL_DST))
	ln -sfn "$(SKILL_SRC)" "$(SKILL_DST)"
	@echo "Installed skill symlink: $(SKILL_DST) -> $(SKILL_SRC)"

clean:
	rm -rf bin tools/tartarus-lint/build
