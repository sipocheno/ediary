#!/usr/bin/env bash
set -euo pipefail

REPO="${EDIARY_REPO:-sipocheno/ediary}"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

API_URL="https://api.github.com/repos/${REPO}/releases/latest"
TAG="$(curl -fsSL "$API_URL" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)"
if [ -z "$TAG" ]; then
  echo "Could not resolve latest release tag from ${REPO}" >&2
  exit 1
fi

echo "Installing ediary ${TAG} (${OS}/${ARCH})..."

if [ "$OS" = "darwin" ]; then
  TMP="$(mktemp -d)"
  trap 'rm -rf "$TMP"' EXIT
  DMG="ediary-${TAG}-darwin-${ARCH}.dmg"
  URL="https://github.com/${REPO}/releases/download/${TAG}/${DMG}"
  if curl -fsSL "$URL" -o "${TMP}/${DMG}"; then
    MOUNT_DIR="${TMP}/mnt"
    mkdir -p "$MOUNT_DIR"
    hdiutil attach -nobrowse -readonly -mountpoint "$MOUNT_DIR" "${TMP}/${DMG}" >/dev/null
    rm -rf /Applications/ediary.app
    cp -R "${MOUNT_DIR}/ediary.app" /Applications/ediary.app
    hdiutil detach "$MOUNT_DIR" >/dev/null || true
    # Strip browser quarantine attribute for ad-hoc signed builds.
    xattr -dr com.apple.quarantine /Applications/ediary.app 2>/dev/null || true
    echo "Installed /Applications/ediary.app"
    exit 0
  fi
fi

# Headless CLI archive fallback (Linux or when DMG unavailable)
ARCHIVE="ediary-${TAG}-${OS}-${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/download/${TAG}/${ARCHIVE}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
curl -fsSL "$URL" -o "${TMP}/${ARCHIVE}"
tar -C "$TMP" -xzf "${TMP}/${ARCHIVE}"
DEST="/usr/local/bin"
if [ ! -w "$DEST" ]; then
  DEST="${HOME}/.local/bin"
  mkdir -p "$DEST"
fi
install -m 0755 "${TMP}/ediary" "${DEST}/ediary"
echo "Installed ${DEST}/ediary"
