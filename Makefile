BINARY := ediary
PKG := ./cmd/ediary
VERSION := 7.0.1
CGO_ENABLED := 0
FRONTEND_DIR := frontend
SITE_DIR := site

.PHONY: build build-cli build-desktop build-relay dev run test test-race test-e2e icons \
	frontend-install frontend-check frontend-build site-build site-check \
	android-doctor build-android-debug build-android-release android-run android-run-device android-logs \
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

build-relay:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ediary-relay ./cmd/ediary-relay

android-doctor:
	@echo "=== Android Environment ==="
	@echo "ANDROID_HOME=$${ANDROID_HOME:-<unset>}"
	@echo "ANDROID_NDK_HOME=$${ANDROID_NDK_HOME:-<unset>}"
	@which java javac adb sdkmanager gradle wails3 2>&1 || true
	@java -version 2>&1 | head -n 2 || true

build-android-debug: frontend-build
	BUILD_TAGS=android,debug LDFLAGS="" ./scripts/build-android-so.sh all
	cd build/android && gradle assembleDebug

build-android-release: frontend-build
	./scripts/build-android-so.sh all
	cd build/android && gradle assembleRelease

android-run:
	adb install -r build/android/app/build/outputs/apk/debug/*arm64-v8a*.apk && adb shell am start -n io.github.sipocheno.ediary/com.wails.app.MainActivity

android-run-device: android-run

android-logs:
	adb logcat -s Wails:V ediary:V AndroidRuntime:E

icons:
	chmod +x scripts/gen-icons.sh
	./scripts/gen-icons.sh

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

site-build:
	mkdir -p $(SITE_DIR)/public && cp $(FRONTEND_DIR)/public/icon.svg $(SITE_DIR)/public/icon.svg
	cd $(SITE_DIR) && bun run build

site-check:
	mkdir -p $(SITE_DIR)/public && cp $(FRONTEND_DIR)/public/icon.svg $(SITE_DIR)/public/icon.svg
	cd $(SITE_DIR) && bun run check

test:
	CGO_ENABLED=$(CGO_ENABLED) go test -count=1 ./...

test-race:
	go test -race -count=1 ./...

test-e2e: frontend-build
	chmod +x scripts/run-e2e.sh
	./scripts/run-e2e.sh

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
