BINARY := ediary
PKG := ./cmd/ediary
VERSION := 5.3.0
CGO_ENABLED := 0

.PHONY: build run test test-race check-js check-fmt check bench vet fmt clean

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

check-fmt:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "Unformatted files:"; echo "$$unformatted"; exit 1; fi

check: check-fmt vet check-js test-race build

bench:
	CGO_ENABLED=$(CGO_ENABLED) go test -bench=. -benchmem ./internal/domain ./internal/storage

vet:
	CGO_ENABLED=$(CGO_ENABLED) go vet ./...

fmt:
	gofmt -s -w .

clean:
	rm -f $(BINARY) $(BINARY).exe
