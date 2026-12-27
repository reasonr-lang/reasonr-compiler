GO ?= go
FUZZTIME ?= 20s
# The example models (examples/) are the source of the specification's
# models: the documentation (reasonr-docs) checks its RFC blocks against
# them. They require the auth module by version: make modules puts it into
# the module cache before the tests.
EXAMPLES = examples/taxi examples/bank

.PHONY: all check modules fmt-check vet lint test test-flags test-race examples bench fuzz scale update build install vscode api-diff

all: check

check: fmt-check vet lint test examples

modules: build
	for d in $(EXAMPLES); do (cd $$d && $(CURDIR)/bin/reasonr mod download) || exit 1; done

fmt-check:
	@out=$$(gofmt -l . | grep -v node_modules); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

lint:
	staticcheck ./...

test: modules
	$(GO) test ./...

test-race: modules
	$(GO) test -race ./...

# The tests once more with each build-time flag of the framework (compiler
# plan 0056, F2): the code a build tag reasonr_<name> compiles in.
BUILD_FLAGS = brnone
test-flags: modules
	@for f in $(BUILD_FLAGS); do echo "-tags reasonr_$$f"; $(GO) test -count=1 -tags reasonr_$$f ./... || exit 1; done

# The examples check with the compiler of this commit. Their acceptance
# tests run in the engine's tests (internal/testrun, TestExamples), which read
# them from this module: the compiler does not depend on the engine.
examples: modules
	for d in $(EXAMPLES); do (cd $$d && $(CURDIR)/bin/reasonr check) || exit 1; done

# Benchmarks of the interpreter (the targets are in RFC §29).
bench:
	$(GO) test ./internal/runtime/vm -run='^$$' -bench=. -benchmem

# A short run of the fuzz tests; the nightly run uses FUZZTIME=1h.
fuzz: modules
	$(GO) test ./internal/lexer -run='^$$' -fuzz=FuzzLexer -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/parser -run='^$$' -fuzz=FuzzParser -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/format -run='^$$' -fuzz=FuzzFormat -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/sema -run='^$$' -fuzz=FuzzCheck -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/check -run='^$$' -fuzz=FuzzAnalyzers -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/lower -run='^$$' -fuzz=FuzzLower -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/ir -run='^$$' -fuzz=FuzzDecode -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/compat -run='^$$' -fuzz=FuzzCompat -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/lsp -run='^$$' -fuzz=FuzzServer -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/runtime/dec -run='^$$' -fuzz=FuzzArith -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/runtime/record -run='^$$' -fuzz=FuzzDecode -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/runtime/jsonv -run='^$$' -fuzz=FuzzDecode -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/runtime/jsonv -run='^$$' -fuzz=FuzzRoundTrip -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/runtime/bytecode -run='^$$' -fuzz=FuzzDecode -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/codegen -run='^$$' -fuzz=FuzzCodegen -fuzztime=$(FUZZTIME)
	$(GO) test ./internal/runtime/vm -run='^$$' -fuzz=FuzzExec -fuzztime=$(FUZZTIME)

# Measurements at scale (docs/plans/0015): a synthetic model of SCALE lines
# (100k, 1m, 10m) in .scale/, the compiler's time and memory by phase with
# pprof profiles and budgets. The previous report is the comparison base: a
# phase 20 % slower is a failure. The engine measures the same model
# (make scale SCALE_MODEL=… in reasonr-engine).
SCALE ?= 1m
SCALE_DIR = $(CURDIR)/.scale
scale:
	mkdir -p $(SCALE_DIR)/model-$(SCALE)
	if [ -f $(SCALE_DIR)/compiler-$(SCALE).json ]; then cp $(SCALE_DIR)/compiler-$(SCALE).json $(SCALE_DIR)/compiler-$(SCALE).prev.json; fi
	$(GO) run ./internal/scale --lines $(SCALE) --model $(SCALE_DIR)/model-$(SCALE) --profile $(SCALE_DIR)/pprof-$(SCALE) --budget \
		$$([ -f $(SCALE_DIR)/compiler-$(SCALE).prev.json ] && echo --baseline $(SCALE_DIR)/compiler-$(SCALE).prev.json) -o $(SCALE_DIR)/compiler-$(SCALE).json

# Update the golden files of the packages whose tests import golden (the
# others have no -update flag).
GOLDEN = $(GO) list -f '{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}'
update: modules
	$(GO) test $$($(GOLDEN) ./... | grep /internal/golden | cut -d" " -f1) -update

build:
	$(GO) build -o bin/reasonr ./cmd/reasonr

install:
	$(GO) install ./cmd/reasonr

# The VS Code extension: dependencies, the build, the grammar check, the .vsix package.
vscode:
	cd vscode && npm ci && npm run compile && npm test && npm run package

# The Go API changes since the last release (compiler plan 0056, F3): an
# incompatible one fails unless a commit says why (Breaks-API: <why>).
api-diff:
	ci/api-diff.sh .

# The stages of continuous delivery (reasonr-release): commit — the fast
# checks, no service, run before every commit by .githooks/pre-commit
# (git config core.hooksPath .githooks) and first in a release, every
# repository at once; acceptance — the slower checks, against the
# services (REASONR_TEST_*), after it.
.PHONY: commit acceptance
commit: fmt-check vet lint test examples
acceptance:

# The candidate's artifacts, into REASONR_ARTIFACTS (the release's commit
# stage builds them once; the release publishes them): reasonr for the
# platforms reasonrd is released for, -trimpath and no cgo, and the VS
# Code extension.
.PHONY: artifacts
artifacts:
	@test -n "$(REASONR_ARTIFACTS)" && test -n "$(VERSION)" || { echo "REASONR_ARTIFACTS and VERSION"; exit 1; }
	for p in linux/amd64 linux/arm64 darwin/arm64; do \
	  os=$${p%/*} arch=$${p#*/}; rm -rf bin/$$os-$$arch && mkdir -p bin/$$os-$$arch && \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -o bin/$$os-$$arch/reasonr ./cmd/reasonr && \
	  tar -czf "$(REASONR_ARTIFACTS)/reasonr_$(VERSION)_$${os}_$${arch}.tar.gz" -C bin/$$os-$$arch reasonr -C $(CURDIR) LICENSE README.md || exit 1; \
	done
	cd vscode && npm ci --no-audit --no-fund && npm run compile && npm test && npx --yes @vscode/vsce package --out "$(REASONR_ARTIFACTS)/reasonr-$(VERSION).vsix"
