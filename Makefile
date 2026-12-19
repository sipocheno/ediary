APP          := ediary
CMD          := ./cmd/ediary
BIN_DIR      := bin
DIST_DIR     := dist
LDFLAGS      := -s -w
VERSION      := $(shell awk -F'"' '/^const Version = / {print $$2}' internal/tui/app.go)
CONTEXT_CORE := ediary_part1_core.txt
CONTEXT_TUI  := ediary_part2_tui.txt

PLATFORMS := \
	linux/amd64 \
	linux/arm64 \
	darwin/amd64 \
	darwin/arm64 \
	windows/amd64 \
	windows/arm64

.DEFAULT_GOAL := help

.PHONY: help build run install tidy fmt fmt-check vet lint test cover cover-html bench smoke build-all check release-check context clean

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*##"; printf "\033[1mediary v$(VERSION)\033[0m — available targets:\n\n"} \
		/^[a-zA-Z0-9_-]+:.*?##/ {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build static binary (CGO_ENABLED=0) into bin/ediary
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BIN_DIR)/$(APP) $(CMD)

run: build ## Build and launch the TUI
	./$(BIN_DIR)/$(APP)

install: ## Install ediary into GOPATH/bin
	CGO_ENABLED=0 go install -trimpath -ldflags="$(LDFLAGS)" $(CMD)

tidy: ## Tidy and verify go.mod / go.sum
	go mod tidy
	go mod verify

fmt: ## Format source files with gofmt
	gofmt -w .

fmt-check: ## Verify formatting without modifying files
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

vet: ## Run go vet
	go vet ./...

lint: fmt-check vet ## Run full lint and vulnerability checks (staticcheck + govulncheck)
	go run honnef.co/go/tools/cmd/staticcheck@latest ./...
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

test: ## Run all unit tests with the race detector (-race)
	CGO_ENABLED=1 go test -v -race -count=1 -timeout=3m ./...

cover: ## Run tests and print total coverage percentage
	CGO_ENABLED=1 go test -race -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -n 1

cover-html: cover ## Open HTML coverage report in browser
	go tool cover -html=coverage.out

bench: ## Run domain benchmarks (2,000+ grades)
	go test -run=^$$ -bench=. -benchmem ./internal/domain

smoke: build ## Run headless CLI smoke test (grades, !, attendance, archive, summary, .html/.zip, completion, backup)
	@set -e; \
	tmp=$$(mktemp -d); \
	trap 'rm -rf "$$tmp"' EXIT; \
	./$(BIN_DIR)/$(APP) -version; \
	./$(BIN_DIR)/$(APP) -completion zsh | grep -q "_ediary"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -quarter 1 -quick-grade "Mathematics:5:1.5:@test Make Quiz 12:30"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -quarter 1 -quick-grade "Physics:!:Make test remark"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -quarter 1 -log-attendance "Physics:sick:2:Make smoke note"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -log-study "Mathematics:30:Make focus"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -freeze-quarter 1; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -summary > "$$tmp/summary.txt"; \
	grep -q "active remarks:" "$$tmp/summary.txt"; \
	grep -q "Attendance:" "$$tmp/summary.txt"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -export "$$tmp/report.html"; \
	grep -q "<svg" "$$tmp/report.html"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -export "$$tmp/bundle.zip"; \
	unzip -l "$$tmp/bundle.zip" | grep -q "diary.json"; \
	unzip -l "$$tmp/bundle.zip" | grep -q "report.md"; \
	unzip -l "$$tmp/bundle.zip" | grep -q "report.html"; \
	unzip -l "$$tmp/bundle.zip" | grep -q "grades.csv"; \
	unzip -l "$$tmp/bundle.zip" | grep -q "schedule.ics"; \
	./$(BIN_DIR)/$(APP) -file "$$tmp/diary.db" -backup; \
	test -d "$$tmp/.ediary_backups"; \
	echo "Smoke test OK"

build-all: ## Cross-compile 6 release archives into dist/ with SHA-256 checksums
	@set -e; \
	rm -rf $(DIST_DIR); \
	mkdir -p $(DIST_DIR); \
	for target in $(PLATFORMS); do \
		goos=$${target%/*}; \
		goarch=$${target#*/}; \
		ext=""; \
		if [ "$$goos" = "windows" ]; then ext=".exe"; fi; \
		pkg="$(APP)_v$(VERSION)_$${goos}_$${goarch}"; \
		stage="$(DIST_DIR)/stage/$${pkg}"; \
		mkdir -p "$$stage"; \
		echo "Building $$goos/$$goarch..."; \
		CGO_ENABLED=0 GOOS="$$goos" GOARCH="$$goarch" go build -trimpath -ldflags="$(LDFLAGS)" \
			-o "$$stage/$(APP)$$ext" $(CMD); \
		if [ -f README.md ]; then cp README.md "$$stage/"; fi; \
		if [ -f LICENSE ]; then cp LICENSE "$$stage/"; fi; \
		if [ "$$goos" = "windows" ]; then \
			(cd "$(DIST_DIR)/stage" && zip -rq "../$${pkg}.zip" "$${pkg}"); \
		else \
			tar -C "$(DIST_DIR)/stage" -czf "$(DIST_DIR)/$${pkg}.tar.gz" "$${pkg}"; \
		fi; \
	done; \
	rm -rf "$(DIST_DIR)/stage"; \
	(cd $(DIST_DIR) && \
		if command -v sha256sum >/dev/null 2>&1; then \
			sha256sum * > checksums.txt; \
		else \
			shasum -a 256 * > checksums.txt; \
		fi); \
	cat $(DIST_DIR)/checksums.txt

check: fmt-check vet test smoke ## Run local pre-push checks (mirrors CI)

release-check: check ## Verify clean git tree and binary version before tagging v$(VERSION)
	@set -e; \
	if [ -n "$$(git status --porcelain)" ]; then \
		echo "Error: working tree has uncommitted changes."; \
		exit 1; \
	fi; \
	actual=$$(./$(BIN_DIR)/$(APP) -version); \
	expected="$(APP) v$(VERSION)"; \
	if [ "$$actual" != "$$expected" ]; then \
		echo "Version mismatch: '$$actual' != '$$expected'"; \
		exit 1; \
	fi; \
	echo "Release v$(VERSION) ready to tag: git tag -a v$(VERSION) -m 'ediary v$(VERSION)'"

context: ## Bundle source files into 2 parts for chat handoff without truncation
	@set -e; \
	{ \
		for f in go.mod Makefile README.md LICENSE .gitignore; do \
			[ -f "$$f" ] || continue; \
			printf '===== FILE: %s =====\n' "$$f"; \
			cat "$$f"; \
			printf '\n\n'; \
		done; \
		for dir in .github cmd internal/clipboard internal/domain internal/i18n internal/notify internal/storage; do \
			[ -d "$$dir" ] || continue; \
			find "$$dir" -type f \( -name '*.go' -o -name '*.yml' -o -name '*.yaml' \); \
		done | LC_ALL=C sort | while IFS= read -r f; do \
			printf '===== FILE: %s =====\n' "$$f"; \
			cat "$$f"; \
			printf '\n\n'; \
		done; \
	} > $(CONTEXT_CORE); \
	{ \
		find internal/tui -type f -name '*.go' | LC_ALL=C sort | while IFS= read -r f; do \
			printf '===== FILE: %s =====\n' "$$f"; \
			cat "$$f"; \
			printf '\n\n'; \
		done; \
	} > $(CONTEXT_TUI); \
	echo "Part 1: $$(grep -c '^===== FILE: ' $(CONTEXT_CORE)) files, $$(wc -l < $(CONTEXT_CORE) | tr -d ' ') lines -> $(CONTEXT_CORE)"; \
	echo "Part 2: $$(grep -c '^===== FILE: ' $(CONTEXT_TUI)) files, $$(wc -l < $(CONTEXT_TUI) | tr -d ' ') lines -> $(CONTEXT_TUI)"

clean: ## Remove build artifacts, coverage, and context bundles
	rm -rf $(BIN_DIR) $(DIST_DIR) coverage.out $(APP) $(CONTEXT_CORE) $(CONTEXT_TUI) ediary_codebase.txt
