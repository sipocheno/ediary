#!/usr/bin/env bash
set -euo pipefail

# Generate a permanent Android release keystore for ediary so future APK updates
# install IN-PLACE without uninstalling (preserving local DB & Gosuslugi cookies).
OUT="${1:-ediary-release.keystore}"
ALIAS="${ANDROID_KEY_ALIAS:-ediary}"

if [[ -f "$OUT" ]]; then
  echo "ERROR: $OUT already exists. Refusing to overwrite." >&2
  exit 1
fi

keytool -genkeypair -v \
  -keystore "$OUT" \
  -alias "$ALIAS" \
  -keyalg RSA \
  -keysize 2048 \
  -validity 10000

echo ""
echo "Store these values in GitHub Repository Secrets (Settings -> Secrets and variables -> Actions):"
echo "  ANDROID_KEY_ALIAS=$ALIAS"
echo "  ANDROID_KEYSTORE_PASSWORD=<the store password you entered>"
echo "  ANDROID_KEY_PASSWORD=<the key password you entered>"
echo "  ANDROID_KEYSTORE_BASE64=<output of: base64 -i '$OUT' | tr -d '\\n'>"
echo ""
echo "IMPORTANT: Keep $OUT backed up safely and NEVER commit it to git!"
