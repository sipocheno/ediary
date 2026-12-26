#!/usr/bin/env bash
set -euo pipefail

# Compile Go + Wails v3 c-shared library (libwails.so) for Android ABIs.
# Usage: ./scripts/build-android-so.sh [arm64|amd64|all]
TARGET="${1:-all}"
MIN_SDK="${MIN_SDK:-26}"
BUILD_TAGS="${BUILD_TAGS:-production,android}"
LDFLAGS="${LDFLAGS:--s -w}"

SDK_ROOT="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
NDK_ROOT="${ANDROID_NDK_HOME:-}"
if [[ -z "$NDK_ROOT" && -n "$SDK_ROOT" ]]; then
  NDK_ROOT="$(ls -d "$SDK_ROOT"/ndk/* 2>/dev/null | sort -V | tail -n1 || true)"
fi
if [[ -z "$NDK_ROOT" || ! -d "$NDK_ROOT" ]]; then
  echo "ERROR: Android NDK not found. Set ANDROID_NDK_HOME or ANDROID_HOME." >&2
  exit 1
fi

case "$(uname -s)" in
  Darwin) HOST_TAG="darwin-x86_64" ;;
  Linux)  HOST_TAG="linux-x86_64" ;;
  *) echo "ERROR: Unsupported host OS: $(uname -s)" >&2; exit 1 ;;
esac

TOOLCHAIN="$NDK_ROOT/toolchains/llvm/prebuilt/$HOST_TAG"

build_arch() {
  local arch="$1"
  local jni_dir cc cxx
  case "$arch" in
    arm64)
      jni_dir="arm64-v8a"
      cc="$TOOLCHAIN/bin/aarch64-linux-android${MIN_SDK}-clang"
      cxx="$TOOLCHAIN/bin/aarch64-linux-android${MIN_SDK}-clang++"
      ;;
    amd64|x86_64)
      arch="amd64"
      jni_dir="x86_64"
      cc="$TOOLCHAIN/bin/x86_64-linux-android${MIN_SDK}-clang"
      cxx="$TOOLCHAIN/bin/x86_64-linux-android${MIN_SDK}-clang++"
      ;;
    *)
      echo "ERROR: Unsupported Android arch: $arch" >&2
      exit 1
      ;;
  esac

  if [[ ! -x "$cc" ]]; then
    echo "ERROR: NDK compiler not found: $cc" >&2
    exit 1
  fi

  local out="build/android/app/src/main/jniLibs/${jni_dir}/libwails.so"
  mkdir -p "$(dirname "$out")"
  echo "==> Building libwails.so for android/${arch} (${jni_dir})..."
  CGO_ENABLED=1 GOOS=android GOARCH="$arch" CC="$cc" CXX="$cxx" \
    go build -buildmode=c-shared -tags "$BUILD_TAGS" -trimpath -ldflags="$LDFLAGS" \
    -o "$out" ./cmd/ediary
  ls -lh "$out"
}

case "$TARGET" in
  arm64) build_arch arm64 ;;
  amd64|x86_64) build_arch amd64 ;;
  all) build_arch arm64; build_arch amd64 ;;
  *) echo "Usage: $0 [arm64|amd64|all]" >&2; exit 1 ;;
esac
