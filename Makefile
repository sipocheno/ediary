BINARY      := ediary
PKG         := ./cmd/ediary
VERSION     := 5.0.0
DIST_DIR    := dist
COVER_OUT   := coverage.out
CONTEXT_OUT ?= ediary_context.txt
DB          ?= diary.db

GO          ?= go
LDFLAGS     := -s -w
BUILD_FLAGS := -trimpath -ldflags="$(LDFLAGS)"

TARGETS := \
	darwin/arm64 \
	darwin/amd64 \
	linux/amd64 \
	linux/arm64 \
	windows/amd64

.DEFAULT_GOAL := help

.PHONY: help build install run bot web daemon \
	test test-race cover bench \
	fmt fmt-check vet tidy lint check \
	context context-code \
	dist checksums clean

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*##"; printf "ediary v$(VERSION) — Makefile targets:\n\n"} \
		/^[a-zA-Z0-9_-]+:.*##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Build pure-Go binary (CGO_ENABLED=0)
	CGO_ENABLED=0 $(GO) build $(BUILD_FLAGS) -o $(BINARY) $(PKG)

install: ## Install ediary into GOPATH/bin
	CGO_ENABLED=0 $(GO) install $(BUILD_FLAGS) $(PKG)

run: build ## Build and launch interactive TUI
	./$(BINARY) -db "$(DB)"

bot: build ## Build and start local Telegram bot
	./$(BINARY) -db "$(DB)" -bot

web: build ## Build and start local Web UI & REST API
	./$(BINARY) -db "$(DB)" -web

daemon: build ## Build and run Telegram bot + Web UI together
	./$(BINARY) -db "$(DB)" -daemon

test: ## Run all unit and integration tests
	$(GO) test -count=1 ./...

test-race: ## Run all tests with Go race detector
	$(GO) test -race -count=1 ./...

cover: ## Run tests with coverage summary and coverage.html
	$(GO) test -count=1 -coverprofile=$(COVER_OUT) ./...
	@$(GO) tool cover -func=$(COVER_OUT) | tail -n 1
	@$(GO) tool cover -html=$(COVER_OUT) -o coverage.html
	@echo "Coverage report written to coverage.html"

bench: ## Run domain analytics benchmarks
	$(GO) test -bench=. -benchmem ./internal/domain

fmt: ## Format all Go source files with gofmt
	gofmt -s -w .

fmt-check: ## Fail if any Go file is not gofmt-formatted
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

vet: ## Run go vet across all packages
	$(GO) vet ./...

tidy: ## Sync and verify go.mod / go.sum
	$(GO) mod tidy
	$(GO) mod verify

lint: fmt-check vet ## Run formatting check, go vet, and optional golangci-lint
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	fi

check: fmt-check vet test-race build ## Full local CI check (fmt, vet, race tests, build)

context: ## Pack full project source + tests into $(CONTEXT_OUT) for LLM context
	@OUT="$(CONTEXT_OUT)"; \
	rm -f "$$OUT"; \
	{ \
		echo "# ediary v$(VERSION) — Project Context"; \
		echo "# Generated: $$(date -u '+%Y-%m-%dT%H:%M:%SZ')"; \
		echo ""; \
		echo "## File Tree"; \
		find cmd internal .github -type f \( -name '*.go' -o -name '*.html' -o -name '*.yml' -o -name '*.yaml' \) 2>/dev/null | LC_ALL=C sort; \
		for f in go.mod Makefile README.md; do [ -f "$$f" ] && echo "$$f"; done; \
		echo ""; \
	} > "$$OUT"; \
	FILES=$$( { \
		for f in go.mod Makefile README.md; do [ -f "$$f" ] && echo "$$f"; done; \
		find .github cmd internal -type f \( -name '*.go' -o -name '*.html' -o -name '*.yml' -o -name '*.yaml' \) 2>/dev/null | LC_ALL=C sort; \
	} ); \
	COUNT=0; \
	for f in $$FILES; do \
		COUNT=$$((COUNT + 1)); \
		{ \
			echo "================================================================================"; \
			echo "FILE: $$f"; \
			echo "================================================================================"; \
			cat "$$f"; \
			echo ""; \
		} >> "$$OUT"; \
	done; \
	LINES=$$(wc -l < "$$OUT" | tr -d ' '); \
	SIZE_KB=$$(du -k "$$OUT" | awk '{print $$1}'); \
	echo "Packed $$COUNT files ($$LINES lines, $${SIZE_KB} KB) -> $$OUT"

context-code: ## Pack project source WITHOUT *_test.go into $(CONTEXT_OUT)
	@OUT="$(CONTEXT_OUT)"; \
	rm -f "$$OUT"; \
	{ \
		echo "# ediary v$(VERSION) — Source Context (excluding tests)"; \
		echo "# Generated: $$(date -u '+%Y-%m-%dT%H:%M:%SZ')"; \
		echo ""; \
		echo "## File Tree"; \
		find cmd internal .github -type f \( -name '*.go' -o -name '*.html' -o -name '*.yml' -o -name '*.yaml' \) ! -name '*_test.go' 2>/dev/null | LC_ALL=C sort; \
		for f in go.mod Makefile README.md; do [ -f "$$f" ] && echo "$$f"; done; \
		echo ""; \
	} > "$$OUT"; \
	FILES=$$( { \
		for f in go.mod Makefile README.md; do [ -f "$$f" ] && echo "$$f"; done; \
		find .github cmd internal -type f \( -name '*.go' -o -name '*.html' -o -name '*.yml' -o -name '*.yaml' \) ! -name '*_test.go' 2>/dev/null | LC_ALL=C sort; \
	} ); \
	COUNT=0; \
	for f in $$FILES; do \
		COUNT=$$((COUNT + 1)); \
		{ \
			echo "================================================================================"; \
			echo "FILE: $$f"; \
			echo "================================================================================"; \
			cat "$$f"; \
			echo ""; \
		} >> "$$OUT"; \
	done; \
	LINES=$$(wc -l < "$$OUT" | tr -d ' '); \
	SIZE_KB=$$(du -k "$$OUT" | awk '{print $$1}'); \
	echo "Packed $$COUNT source files ($$LINES lines, $${SIZE_KB} KB) -> $$OUT"

dist: ## Cross-compile release binaries for all platforms into dist/
	@rm -rf $(DIST_DIR)
	@mkdir -p $(DIST_DIR)
	@for target in $(TARGETS); do \
		GOOS=$${target%/*}; \
		GOARCH=$${target#*/}; \
		EXT=""; \
		if [ "$$GOOS" = "windows" ]; then EXT=".exe"; fi; \
		OUT="$(DIST_DIR)/$(BINARY)-$(VERSION)-$$GOOS-$$GOARCH$$EXT"; \
		echo "Building $$OUT ..."; \
		CGO_ENABLED=0 GOOS=$$GOOS GOARCH=$$GOARCH $(GO) build $(BUILD_FLAGS) -o "$$OUT" $(PKG) || exit 1; \
	done
	@$(MAKE) --no-print-directory checksums

checksums: ## Generate SHA-256 checksums for dist/ artifacts
	@cd $(DIST_DIR) && \
	if command -v sha256sum >/dev/null 2>&1; then \
		sha256sum $(BINARY)-* > checksums.txt; \
	else \
		shasum -a 256 $(BINARY)-* > checksums.txt; \
	fi
	@echo "Checksums written to $(DIST_DIR)/checksums.txt"

clean: ## Remove build artifacts, coverage reports, and context dumps
	rm -rf $(BINARY) $(BINARY).exe $(DIST_DIR) $(COVER_OUT) coverage.html $(CONTEXT_OUT)
