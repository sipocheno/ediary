BINARY := ediary
PKG := ./cmd/ediary
VERSION := 5.2.0
CGO_ENABLED := 0

.PHONY: build run test test-race bench vet fmt clean

build:
	CGO_ENABLED=$(CGO_ENABLED) go build -trimpath -ldflags="-s -w" -o $(BINARY) $(PKG)

run:
	CGO_ENABLED=$(CGO_ENABLED) go run $(PKG)

test:
	CGO_ENABLED=$(CGO_ENABLED) go test ./...

test-race:
	go test -race -count=1 ./...

bench:
	CGO_ENABLED=$(CGO_ENABLED) go test -bench=. -benchmem ./internal/domain ./internal/storage

vet:
	CGO_ENABLED=$(CGO_ENABLED) go vet ./...

fmt:
	gofmt -s -w .

clean:
	rm -f $(BINARY) $(BINARY).exe
