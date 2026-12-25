BINARY := ediary
PKG := ./cmd/ediary
VERSION := 6.1.0
CGO_ENABLED := 0
FRONTEND_DIR := frontend

.PHONY: build build-cli build-desktop dev run test test-race \
	frontend-install frontend-check frontend-build \
	check-json-v2 check-fmt check bench vet fmt clean

UNAME_S := $(shell uname -s)
ifeq ($(UNAME_S),Darwin)
	DESKTOP_ENV := MACOSX_DEPLOYMENT_TARGET=13.0 CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
endif

build: build-cli

build-cli:
	CGO_ENABLED=$(CGO_ENABLED) go build -trimpath -ldflags="-s -w" -o $(BINARY) $(PKG)

build-desktop: frontend-build
	$(DESKTOP_ENV) go build -tags desktop -trimpath -ldflags="-s -w" -o $(BINARY)-desktop $(PKG)

dev:
	cd $(FRONTEND_DIR) && bun run dev

run:
	CGO_ENABLED=$(CGO_ENABLED) go run $(PKG)

frontend-install:
	cd $(FRONTEND_DIR) && bun install --frozen-lockfile

frontend-check:
	cd $(FRONTEND_DIR) && bun run check

frontend-build:
	cd $(FRONTEND_DIR) && bun run build

test:
	CGO_ENABLED=$(CGO_ENABLED) go test -count=1 ./...

test-race:
	go test -race -count=1 ./...

check-json-v2:
	@if grep -rn '"encoding/json"' cmd/ internal/ ; then \
		echo "ERROR: v1 encoding/json import detected; use encoding/json/v2"; \
		exit 1; \
	fi

check-fmt:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "Unformatted files:"; echo "$$unformatted"; exit 1; fi

check: check-fmt check-json-v2 vet frontend-check test-race build-cli build-desktop

bench:
	CGO_ENABLED=$(CGO_ENABLED) go test -bench=. -benchmem ./internal/domain ./internal/storage

vet:
	CGO_ENABLED=$(CGO_ENABLED) go vet ./...
	$(DESKTOP_ENV) go vet -tags desktop ./internal/desktop/... ./cmd/ediary/...

fmt:
	gofmt -s -w .

clean:
	rm -f $(BINARY) $(BINARY).exe $(BINARY)-desktop $(BINARY)-desktop.exe
