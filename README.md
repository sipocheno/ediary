# ediary — Local-First Academic Diary & Study Planner

**ediary v7.2.0** is a free, local-first desktop and Android app for school students, university students, and parents. Grades, schedules, homework, chalkboard photos, and study progress stay privately on your device — **no cloud accounts, no subscriptions, no ads**.

- **Website & Downloads:** https://sipocheno.github.io/ediary/
- **Full Documentation (RU/EN):** https://sipocheno.github.io/ediary/#/docs/getting-started
- **Security & Threat Model:** [SECURITY.md](SECURITY.md)

## Highlights (v7.2.0)

- **Collision-free multi-device sync (`sync_uid`, schema v22):** every synced entity carries a global UUID v4 so simultaneous offline creations on fresh devices never collide on `ID=1`, paired with **TOFU TLS certificate fingerprint pinning** for HTTPS peer sync.
- **Two-way CalDAV sync (`internal/caldav/`):** sync exams and extracurricular activities bidirectionally with Nextcloud, iCloud, Yandex Calendar, or Fastmail (App Password stored in `secrets.json`, never in `diary.db`).
- **On-device Android offline OCR (`tesseract4android:4.9.0`):** recognize Russian/English chalkboard & notebook photos completely offline on Android with zero PC required.
- **Automatic evening digest scheduler:** delivers tomorrow's effective lessons, open homework, and exams at your chosen time while respecting quiet hours.

- **Calm, native-feeling redesign:** hairline `1px` surfaces, tabular numerals, refined paper light & graphite dark themes, zero clutter or marketing bloat across both the app and the documentation site.
- **School, University & Family modes:**
  - **School:** sync with **Petersburg Education** (`dnevnik2.petersburgedu.ru`) and **My School / MES** (`school.mos.ru`, `myschool.mosreg.ru`, custom URLs), plus **Beta** adapters for **Dnevnik.ru**, **ElJur**, and **NetCity**.
  - **University / BRS:** 100-point rating system (60/75/90 customizable cutoffs), exam/credit/diff-credit types, control points (modules, labs, colloquiums), session dates/rooms, and retake tracking.
  - **Family Overview:** unified read-only feed of grades, remarks (`!`), upcoming exams/homework, and borderline risks across isolated `profiles/*.db` databases.
- **Upgraded Chalkboard OCR & Smart Subtasks:** dual-pass offline preprocessing (auto-inversion for dark green/black boards, contrast stretch, sharpening, 2× upscale) on **Apple Vision Rev.3**, **Windows.Media.Ocr**, and **Tesseract** (`--oem 1 --psm 6`), paired with soft-wrapped line merging and improved Russian/English subtask splitting.
- **Clean Printable Grade Sheets:** print either a single quarter/semester or all periods (every period final, year grade, and overall average) — **without remarks**.
- **Offline-First PWA Outbox & Native Web Push:** queue homework toggles, new tasks, notes, and compressed board photos in `IndexedDB` while offline at school; receive **Web Push (RFC 8291 / VAPID)** alerts directly on your phone without Telegram setup (Telegram bot remains optional).
- **Security & Resilience:** `secrets.json` encrypted on disk with **Argon2id + AES-256-GCM** when local PIN is enabled, redacted crash dumps in `crashes/`, and automatic **Safe Mode** on startup crash loops.
- **Unified Themes:** 18 hand-crafted palettes + `auto` shared declaratively from `internal/themes/themes.json` between Web UI and TUI.

## Installation

Download the installer for your platform from the [website](https://sipocheno.github.io/ediary/) or [GitHub Releases](../../releases/latest):

| Platform | Asset |
| :--- | :--- |
| **macOS (Apple Silicon / Intel)** | `ediary-v7.2.0-darwin-arm64.dmg` / `ediary-v7.2.0-darwin-amd64.dmg` |
| **Windows (64-bit)** | `ediary-v7.2.0-windows-amd64-setup.exe` / `ediary-v7.2.0-windows-amd64-desktop.exe` |
| **Linux (64-bit)** | `ediary-v7.2.0-linux-amd64.AppImage` / `ediary-v7.2.0-linux-amd64.deb` / `ediary-v7.2.0-linux-amd64-desktop.tar.gz` |
| **Android (8.0+ / API 26+)** | `ediary-v7.2.0-android-arm64.apk` / `ediary-v7.2.0-android-universal.apk` |

Or use the quick install scripts (automatically removes macOS Gatekeeper quarantine):

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.sh | bash

# Windows (PowerShell)
irm https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.ps1 | iex
```

*(Ready-to-use packaging manifest templates live in `packaging/`, but ediary is currently distributed directly via GitHub Releases — not published in Homebrew, Winget, AUR, or Flathub yet.)*

## For Developers

Two build targets from one codebase:
- **Desktop (`-tags desktop`):** Wails v3 (`v3.2.0`) native shell + embedded React 19 / Vite 8 / Tailwind CSS v4 / TypeScript Web UI (`internal/web/assets/`).
- **Headless CLI (`CGO_ENABLED=0`):** pure-Go binary with zero GUI/CGo dependencies (TUI Bubble Tea v2, CLI, `-web`, `-bot`, `-daemon`, `-mcp`, `-reset-pin`, `-provider-auth`, `-provider-dump`).

```bash
make frontend-check   # typecheck + oxlint + vitest + vite build
make site-check       # typecheck & build landing + docs (site/)
make build-cli        # pure-Go headless CLI (CGO_ENABLED=0)
make build-desktop    # native Wails v3 desktop app
make check            # full verification suite
```

Schema version: **`v22`** (safe forward migrations **`v18 → v19 → v20 → v21 → v22`**). License: [MIT](LICENSE).

## Documentation

- [Online Documentation (RU/EN)](https://sipocheno.github.io/ediary/#/docs/getting-started)
- [Русская версия (README.ru.md)](README.ru.md)
- [Security Policy & Threat Model (SECURITY.md)](SECURITY.md)
- [Architecture Guide (GEMINI.md)](GEMINI.md)
