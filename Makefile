BINARY := ediary
PKG := ./cmd/ediary
VERSION := 5.6.0
CGO_ENABLED := 0

.PHONY: build run test test-race check-js check-json-v2 check-fmt check bench vet fmt clean

build:
	CGO_ENABLED=$(CGO_ENABLED) go build -trimpath -ldflags="-s -w" -o $(BINARY) $(PKG)

run:
	CGO_ENABLED=$(CGO_ENABLED) go run $(PKG)

test:
	CGO_ENABLED=$(CGO_ENABLED) go test -count=1 ./...

test-race:
	go test -race -count=1 ./...

check-js:
	node --check internal/web/assets/app.js
	node --check internal/web/assets/charts.js
	node --check internal/web/assets/i18n.js
	node --check internal/web/assets/views.js
	node --check internal/web/assets/sw.js
	node scripts/smoke_web.mjs

check-json-v2:
	@if grep -rn '"encoding/json"' cmd/ internal/ ; then \
		echo "ERROR: v1 encoding/json import detected; use encoding/json/v2"; \
		exit 1; \
	fi

check-fmt:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "Unformatted files:"; echo "$$unformatted"; exit 1; fi

check: check-fmt check-json-v2 vet check-js test-race build

bench:
	CGO_ENABLED=$(CGO_ENABLED) go test -bench=. -benchmem ./internal/domain ./internal/storage

vet:
	CGO_ENABLED=$(CGO_ENABLED) go vet ./...

fmt:
	gofmt -s -w .

clean:
	rm -f $(BINARY) $(BINARY).exe
