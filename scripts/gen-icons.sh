#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

command -v rsvg-convert >/dev/null 2>&1 || { echo "ERROR: rsvg-convert is required (brew install librsvg / apt install librsvg2-bin)"; exit 1; }

echo "==> Generating app icons from build/icon-master.svg..."
rsvg-convert -w 1024 -h 1024 build/icon-master.svg -o build/appicon.png

if command -v iconutil >/dev/null 2>&1 && [[ "$(uname -s)" == "Darwin" ]]; then
  ICONSET="$(mktemp -d)/ediary.iconset"
  mkdir -p "$ICONSET"
  for s in 16 32 128 256 512; do
    rsvg-convert -w "$s" -h "$s" build/icon-master.svg -o "$ICONSET/icon_${s}x${s}.png"
    s2=$((s * 2))
    rsvg-convert -w "$s2" -h "$s2" build/icon-master.svg -o "$ICONSET/icon_${s}x${s}@2x.png"
  done
  iconutil -c icns "$ICONSET" -o build/appicon.icns
  rm -rf "$(dirname "$ICONSET")"
fi

if command -v magick >/dev/null 2>&1; then
  magick build/appicon.png -define icon:auto-resize=256,128,64,48,32,16 build/appicon.ico
fi

echo "==> Generating tray template icons from build/tray-template.svg..."
rsvg-convert -w 22 -h 22 build/tray-template.svg -o build/tray-template.png
rsvg-convert -w 44 -h 44 build/tray-template.svg -o build/tray-template@2x.png

# Strip ancillary PNG chunks (such as bKGD white background written by librsvg) for clean macOS NSImage rendering.
if command -v magick >/dev/null 2>&1; then
  magick build/tray-template.png -strip PNG32:build/tray-template.png
  magick build/tray-template@2x.png -strip PNG32:build/tray-template@2x.png
fi

mkdir -p internal/desktop/assets
cp build/tray-template.png internal/desktop/assets/tray-template.png
cp build/tray-template@2x.png internal/desktop/assets/tray-template@2x.png
rsvg-convert -w 256 -h 256 build/icon-master.svg -o internal/desktop/assets/appicon.png
if command -v magick >/dev/null 2>&1; then
  magick internal/desktop/assets/appicon.png -strip PNG32:internal/desktop/assets/appicon.png
fi
if [ -f build/appicon.ico ]; then
  cp build/appicon.ico internal/desktop/assets/appicon.ico
fi

echo "==> Generating PWA icons from frontend/public/icon.svg..."
rsvg-convert -w 180 -h 180 frontend/public/icon.svg -o frontend/public/apple-touch-icon.png
rsvg-convert -w 192 -h 192 frontend/public/icon.svg -o frontend/public/icon-192.png
rsvg-convert -w 512 -h 512 frontend/public/icon.svg -o frontend/public/icon-512.png

echo "==> Generating macOS DMG background and Windows NSIS installer art..."
mkdir -p build/darwin build/windows
cat > build/darwin/dmg-background.svg <<'EOF'
<svg xmlns="http://www.w3.org/2000/svg" width="640" height="400" viewBox="0 0 640 400">
  <defs>
    <linearGradient id="bg" x1="0%" y1="0%" x2="100%" y2="100%">
      <stop offset="0%" stop-color="#f6f7fb"/>
      <stop offset="100%" stop-color="#e8ecf8"/>
    </linearGradient>
    <linearGradient id="arrow" x1="0%" y1="0%" x2="100%" y2="0%">
      <stop offset="0%" stop-color="#6366f1" stop-opacity="0.35"/>
      <stop offset="100%" stop-color="#4f46e5" stop-opacity="0.95"/>
    </linearGradient>
  </defs>
  <rect width="640" height="400" fill="url(#bg)"/>
  <circle cx="96" cy="56" r="110" fill="#4f46e5" opacity="0.06"/>
  <circle cx="556" cy="350" r="140" fill="#4f46e5" opacity="0.05"/>
  <text x="320" y="64" text-anchor="middle" font-family="-apple-system, BlinkMacSystemFont, Inter, sans-serif" font-size="22" font-weight="700" fill="#1e293b">ediary</text>
  <text x="320" y="88" text-anchor="middle" font-family="-apple-system, BlinkMacSystemFont, Inter, sans-serif" font-size="13" fill="#64748b">Перетащите ediary в папку «Программы» / Drag ediary to Applications</text>
  <path d="M 248 214 L 382 214" stroke="url(#arrow)" stroke-width="4" stroke-linecap="round"/>
  <path d="M 370 202 L 386 214 L 370 226" fill="none" stroke="#4f46e5" stroke-width="4" stroke-linecap="round" stroke-linejoin="round"/>
</svg>
EOF
rsvg-convert -w 640 -h 400 build/darwin/dmg-background.svg -o build/darwin/dmg-background.png

cat > build/windows/sidebar.svg <<'EOF'
<svg xmlns="http://www.w3.org/2000/svg" width="164" height="314" viewBox="0 0 164 314">
  <defs>
    <linearGradient id="sb" x1="0%" y1="0%" x2="0%" y2="100%">
      <stop offset="0%" stop-color="#3730a3"/>
      <stop offset="55%" stop-color="#4f46e5"/>
      <stop offset="100%" stop-color="#1e1b4b"/>
    </linearGradient>
  </defs>
  <rect width="164" height="314" fill="url(#sb)"/>
  <circle cx="140" cy="40" r="68" fill="#ffffff" opacity="0.08"/>
  <circle cx="24" cy="286" r="80" fill="#818cf8" opacity="0.14"/>
  <rect x="46" y="72" width="72" height="72" rx="18" fill="#ffffff" fill-opacity="0.18"/>
  <rect x="61" y="88" width="42" height="40" rx="6" fill="none" stroke="#ffffff" stroke-width="3.5"/>
  <line x1="70" y1="100" x2="94" y2="100" stroke="#ffffff" stroke-width="3" stroke-linecap="round"/>
  <line x1="70" y1="109" x2="94" y2="109" stroke="#ffffff" stroke-width="3" stroke-linecap="round"/>
  <line x1="70" y1="118" x2="86" y2="118" stroke="#ffffff" stroke-width="3" stroke-linecap="round"/>
  <text x="82" y="176" text-anchor="middle" font-family="Segoe UI, Inter, sans-serif" font-size="22" font-weight="700" fill="#ffffff">ediary</text>
  <text x="82" y="198" text-anchor="middle" font-family="Segoe UI, Inter, sans-serif" font-size="11" fill="#e0e7ff">Учебный дневник</text>
  <text x="82" y="214" text-anchor="middle" font-family="Segoe UI, Inter, sans-serif" font-size="11" fill="#c7d2fe">и планировщик учёбы</text>
</svg>
EOF
rsvg-convert -w 164 -h 314 build/windows/sidebar.svg -o build/windows/sidebar.png

if command -v magick >/dev/null 2>&1; then
  magick build/windows/sidebar.png -alpha off -type TrueColor BMP3:build/windows/sidebar.bmp
  rm -f build/windows/sidebar.png
fi

echo "==> Done generating icons and installer art."
