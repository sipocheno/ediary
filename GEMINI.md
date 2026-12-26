# GEMINI.md — ediary

Project instructions, product principles, and architecture guide for **ediary v7.2.0** — a local-first desktop and Android academic diary and study planner built on Go + Wails v3 + a modern Web UI, while retaining a pure-Go headless CLI/TUI/Bot/MCP build.

## Product Paradigm: "Easy for Anyone With a Computer"

Every architectural, UX, and documentation decision must serve the primary goal: **any student or parent with zero terminal experience** can download an installer (`.dmg`, `.exe`, `.AppImage`), launch the app with a double-click, sign in to their school e-diary, and start using it within a minute.

- **Desktop-first, zero-terminal default:** Double-clicking the installed app opens a native window with system tray / menu-bar support. No terminal commands, no manual `#token=...` URL copying, and no editing JSON files by hand.
- **Progressive disclosure (Simple Mode by default):** New users start in Simple Mode showing only core daily workflows: **Overview**, **Grades** (with inline What-If calculator), **Remarks**, **Homework**, **Schedule**, and **Settings**. Power-user modules (Exam Prep tracks, Pomodoro/Focus, SM-2/FSRS-6 cards, Reading Pacer, 7-day Adaptive Planner, Weekly Review, Wrapped, Syllabus Rubrics / Drop Lowest N, Period Freezing, Obsidian/LWW sync, MCP server, event hooks) remain available behind an **Advanced Mode** toggle (and granular module switches) in Settings.
- **No technical jargon in GUI:** Keep internal concepts (`SQLite`, `WAL`, `schema v22`, `Value100`, `chmod 0600`, `external_links`, `tombstones`, `409 Conflict`, `Bearer token`, `stdio JSON-RPC`) out of user-facing screens. SQLite is the single default storage engine; JSON is export/import only. Present actionable, plain-language errors ("Retry", "Sign in again", "Restore backup").
- **GUI management for services:** Autostart on login, minimize-to-tray, OS notifications, LAN phone access (in-app QR code), Telegram bot setup wizard, and advanced developer actions (install `ediary` CLI into PATH, copy MCP config, diagnostics) are all accessible from Settings.

## Core Constraints & Dependency Policy

- **Go toolchain & dual builds:** Go `1.27.5+`, `encoding/json/v2` + `encoding/json/jsontext`, `modernc.org/sqlite`, Bubble Tea v2. Maintain two build targets from one codebase via Go build tags:
  - **Desktop build (`-tags desktop`):** Wails v3 (`v3.2.x+`, CGo enabled) wrapping the Web UI in a native window with tray, native menus, and native auth WebView. Running with CLI flags (`-tui`, `-mcp`, `-summary`, `-quick-grade`, `-export`, `-import`, `-bot`, `-web`, `-daemon`, `-doctor`, `-version`, etc.) must bypass GUI initialization completely.
  - **Headless CLI build (`CGO_ENABLED=0`, `!desktop`):** Pure Go with zero GUI/CGo dependencies for servers, SSH, Docker, and terminal-first workflows (TUI, CLI, Web/PWA, Bot, MCP, provider sync via token/`cURL`).
- **Always latest stable dependencies:** When adding or upgrading Go modules, Wails v3, frontend packages, or GitHub Actions, always select the latest stable releases (never legacy Wails v2 or deprecated action majors).
- **Modern Web UI build pipeline:** Build the frontend with **Bun** + Vite 8 + TypeScript + React 19 + Tailwind CSS v4 + Lucide icons, producing a compact production bundle embedded into Go via `go:embed`. Preserve PWA support (`manifest.json` + `sw.js`) and ensure `sw.js` **never** caches `/api/*`.
- **Architecture & compatibility (forward migration from v18 → v19 → v20 → v21 → v22):** Starting from `v18`, `OpenSQLite` performs safe transactional forward migrations (`v18` → `v19` → `v20` → `v21` → `v22`) preserving all user data, and quarantines only corrupted or older incompatible DB files (`< v18` or `> 22`). `OpenSQLiteReadOnly` accepts `v18` through `v22` cleanly.
- **Protect local user data:** Never modify, stage, or commit `diary.db` or compiled binaries (`./ediary`, `.app`, `.dmg`, `.exe`, etc.).

## Architecture Overview (v7.2.0)

| Path | Responsibility |
| :--- | :--- |
| `cmd/ediary/` | Unified entry point with `desktop && !android && !ios` / `!desktop && !android && !ios` / `android` build tags: GUI launch on zero args in desktop builds, native Android Wails v3 host on `GOOS=android`, headless CLI/TUI/Bot/Web/MCP dispatch when flags are passed (incl. `-reset-pin`). |
| `cmd/ediary-relay/` | Standalone zero-knowledge E2EE relay (`CGO_ENABLED=0` + `Dockerfile`) for blind `AES-256-GCM` delta sync between PC and Android even when PC is off. |
| `internal/mobile/` | Native Android Wails v3.2+ host (`//go:build android`), sandbox paths, Share Sheet export, status bar theming, and persistent auth handoff. |
| `internal/relay/` | Zero-knowledge relay HTTP handlers, Argon2id 6-digit one-time pairing (rate-limited + auto-burn), and `AES-256-GCM` delta framing. |
| `build/android/` | Native Android Gradle host (`compileSdk/targetSdk 35`, `minSdk 26`, adaptive icons, `FileProvider`, `PortalAuthActivity` WebView, `SyncWorker` WorkManager, notification channels, hardware Back). |
| `internal/desktop/` | Wails v3 desktop host (`//go:build desktop && !android && !ios`): main window, system tray / menu-bar (macOS template PNG + Windows/Linux color ICO/PNG + privacy masking), full macOS application menu bar, global Quick Capture mini-window + macOS `AXIsProcessTrusted` Accessibility check, OS autostart, PATH symlink helper, and multi-window native auth WebView with persistent profile and `HttpOnly` cookie extraction. |
| `internal/logging/` | Bounded rotating local logger (2 MB × 3 files, `0600`) with automatic secret and PII redaction (`[REDACTED]`). |
| `frontend/` | Modern Web UI source (Vite 8 + TypeScript + React 19 + Tailwind CSS v4, Simple/Advanced modes, onboarding, remarks tab & inline `!` pills, attestat/medal calculator, extracurricular activities, HW `Cmd/Ctrl+V` paste & DnD, Privacy Mode blur + PIN recovery screen, "Move to a new computer" bundle UI, diagnostic log buttons, e-diary sync UI, 18 themes + `auto`, RU/EN i18n, offline IndexedDB PWA). Production dist is embedded into `internal/web/assets/`. |
| `site/` | Standalone interactive GitHub Pages landing (Vite 8 + React 19 + Tailwind CSS v4, live What-If hero mockup, theme switcher, Simple/Advanced toggle, OS-aware GitHub Releases download button, RU/EN) deployed via `.github/workflows/pages.yml`. |
| `internal/ocr/` | Local offline system OCR layer with build-tag isolation: **Apple Vision** (`darwin && desktop`, ImageIO EXIF orientation, ARC + `CFRelease`), **Windows.Media.Ocr** (`windows && desktop`, WinRT + Tesseract fallback), and pure-Go **Tesseract** (`!desktop \|\| (!darwin && !windows)`). Metadata-only privacy logging. |
| `internal/caldav/` | Pure-Go RFC 4791 two-way CalDAV sync (`REPORT`/`PUT`/`DELETE`, same-origin `<D:href>`, weak ETags, external UIDs, tombstones) for exams and extracurricular activities. |
| `internal/syncdiscover/` | LAN UDP peer discovery (`_ediary-sync`) for zero-config PC ↔ Android Wi-Fi sync. |
| `internal/webpush/` | RFC 8291 / VAPID native Web Push encryption and safe HTTPS delivery (blocks private/loopback IPs post-DNS). |
| `internal/crash/` | Redacted crash dump writer (`crashes/crash-*.log`) and Safe Mode startup loop guard. |
| `internal/themes/` | Unified 18 built-in palettes (`themes.json`) shared between Web UI and TUI + WCAG AA contrast tests. |
| `internal/domain/` | Core `Diary` aggregate (`schema v22`, global UUID `sync_uid` for collision-free LWW sync), exact integer hundredths grading (`Value100`), scales, periods (`Name`, auto-detected `PeriodMode`), isolated `FinalGrades`, `SubjectBreakdown`, `BorderlineItem` radar, `Remark.Topic`, `Homework.Notes`, `Homework.DismissedAssessment`, `hw_parser.go`, `Activity`, `ComputeAttestat`, **10 EGE + 5 OGE** `BuiltinExamPresets`, SM-2 v2 + FSRS-6, Reading Pacer, `PinnedTimebox`, focus analytics, `AcademicHealthReport`, `ComputeStudyInsights`, `TimeCalibration`, `WorkloadForecast`, `WeekStudyPlan`, `WeeklyReview`, and `WrappedReport`. |
| `internal/providers/` | Modular Russian e-diary integration layer (`Provider`, `ProviderDescriptor`, `Registry`, `AnonymizedDumper`, normalized `SyncBundle` incl. `FinalGrades`, `ScrubJSONAnonymized`). **Stable:** `spb` (`dnevnik2.petersburgedu.ru`, real API weights, final-grade separation, remarks incl. lesson-attached, `DumpAnonymized`) and `mes` (`school.mos.ru`, `myschool.mosreg.ru`, custom URL). **Active Beta:** `dnevnikru`, `eljur`, `netcity`. |
| `internal/secrets/` | Secure secret storage: OS keyring mirrored to atomic `0600` `secrets.json` (resilient across macOS ad-hoc CDHash rebuilds) + env var overrides (`EDIARY_SPB_TOKEN`, `EDIARY_MES_TOKEN`, `EDIARY_TG_TOKEN`, `EDIARY_WEB_TOKEN`, `EDIARY_SYNC_PASS`, `EDIARY_BACKUP_PASS`). Secrets are **never** written to `diary.db`. |
| `internal/updater/` | 24h-cached GitHub Releases auto-updater with background download, `SHA256SUMS.txt` verification, progress tracking, and 1-click install/fallback. |
| `internal/service/` | Client-agnostic business logic shared across Desktop, Web UI, TUI, Bot, CLI, and MCP: grades/timer/undo helpers, `provider_sync.go` (non-destructive merge engine + period re-bucketing + contextual grade/final-grade notifications + background poller), `planner.go`, `weekly_review.go`, `mock_pipeline.go`, `cards_io.go`, `obsidian_sync.go`. |
| `internal/storage/` | `SQLiteStore` (`PRAGMA user_version = 22`, safe transactional forward migrations `v18 → v19 → v20 → v21 → v22`, auto-quarantine of corrupted or older `< v18` DBs, WAL mode + `CheckpointWAL`, `BEGIN IMMEDIATE` writes, `sync_uid` UUID columns, `final_grades`, `activities`, `hw_attachments` with 15 MB/file & 200 MB LRU cache, `undo_log`, `provider_accounts`, `external_links`, `weekly_reviews`, `reading_items`, `pinned_timeboxes`, `sync_tombstones` keyed by `tombstone_key`), `SwitchableStore` (isolated multi-profile DBs), portable migration bundles (`bundle.go`: `.ediary-bundle.zip` / AES-256-GCM `.enc` with checksums, preview & rollback), JSON export/import, AES-256-GCM backups & encrypted LWW folder sync (`sync_enc.go`), GFS backup rotation, and `QuarantineCorrupted`/`RestoreQuarantined`. |
| `internal/web/` | Embedded HTTP/PWA server, REST API `/api/v1/*` (incl. v6.3.0 local OCR `/ocr/status` & `/ocr/recognize`, homework parser `/homeworks/parse`, undo-logged `/apply-subtasks`, `/create-exam`, `/dismiss-assessment`, `/append-text`, plus v6.2 breakdown, radar, final-grades, periods, activities, attestat, privacy/PIN recovery, accessibility, diagnostic logs, portable bundle export/preview/restore, exam presets, HW notes/attachments, anonymized dump, cookie clear, updates, cloud sync, calendar status), LAN QR code (`qr.go`), SSE live updates & menu actions (`sse.go`), and embedded built frontend assets (`internal/web/assets/`). |
| `internal/tui/` | Bubble Tea v2 interactive TUI: tabs, overlays (`day_plan.go`, `weekly_review.go`, `wrapped.go`, `batch_quickcmd.go`, `health_view.go`, `calendar.go`, `palette.go`), 16 built-in themes + custom `themes.json`, and `viewCache`. |
| `internal/bot/` | Telegram Bot client (built-in RFC 1928/1929 `socks5://` & `socks5h://` proxy with optional auth), pairing/auth, inline menus, wizards, slash commands, provider sync notifications, and tracked reminder scheduler (`scheduler.go`). |
| `internal/mcp/` | Local stdio MCP server on `encoding/json/v2` + `encoding/json/jsontext` (JSON-RPC 2.0, `protocolVersion` negotiation, read-only by default, `-mcp-write` opts into `[MCP]` undo-logged mutations, strict `stdout` hygiene). |
| `internal/quickcmd/` | Shared quick-add parser/applier across CLI, TUI, Web/Desktop palette, Bot, and MCP. |
| `internal/config/` | Atomic `config.json` (`0600`) loading/saving, UI mode (`simple`/`advanced`), privacy mode, PBKDF2-SHA256 `PinHash` & `PinRecoveryHash`, provider sync intervals, Pomodoro presets, timezone `NowFunc`, category weights. |
| `internal/i18n/` | Full EN/RU localization catalogs (`internal/i18n/locales/{en,ru}/*.json`) shared/mirrored with the frontend. |
| `internal/clipboard/`, `internal/notify/` | Cross-platform clipboard, OS notifications, event hooks, and URL/file openers. |

## External E-Diary Integration Rules

- **Current provider scope:** Production-stable **`spb` (`dnevnik2.petersburgedu.ru`)** and **`mes` (`school.mos.ru`, `myschool.mosreg.ru`, custom regional URL)**; active **Beta** providers **`dnevnikru`**, **`eljur`**, and **`netcity`** implemented over the shared `internal/providers/` contract (defensive parsing, `DumpAnonymized` where supported, fixture unit tests, and honest "Beta" UI badge).
- **Native login & session persistence:** In desktop builds, sign in via a native WebView window backed by a persistent profile (`WKWebsiteDataStore` / `WebView2` UserDataDir / `WebKitGTK` data manager) so ESIA (Госуслуги) cookies persist across restarts. Intercept `X-JWT-Token` (including `HttpOnly`), update it on `Set-Cookie`, inspect JWT `exp`, and attempt silent refresh before prompting the user. Always support headless fallback via `cURL`/token input.
- **Non-destructive merge invariants:**
  - Deduplicate via `external_links (provider, account_id, entity_type, external_id, local_id, content_hash, synced_at)`.
  - Strictly separate numeric grades from attendance marks (`Н`, `Б`, `У`, `О`) and remarks coming from `dnevnik2`.
  - Never mutate or delete records in frozen periods (`IsPeriodFrozenForYear`).
  - Updating external homework or subjects must **never** overwrite local user state (completion checkboxes, subtasks, `#tags`, `EstMinutes`, Pomodoro sessions, draft grades `[~]`, personal targets, SM-2/FSRS-6 cards, exam prep tracks, reading progress).
  - Execute each sync apply in a single `BEGIN IMMEDIATE` transaction and record one `[SYNC]` entry in `undo_log` for single-click rollback.
  - Be defensive against missing, `null`, or changed fields in unofficial portal JSON responses.

## Important Invariants & Gotchas

- **JSON v2 (`encoding/json/v2`):** Use `encoding/json/v2` and `encoding/json/jsontext` across the entire Go codebase (never import v1 `encoding/json`). Use `omitzero` (not `omitempty`) on `bool`/numeric/`time.Time`/array struct fields when omitting zero values, `jsontext.Value` instead of `json.RawMessage`, `json.Marshal(v, jsontext.WithIndent("  "))`, `json.MarshalWrite`/`json.UnmarshalRead`, and `json.RejectUnknownMembers(true)` for strict config/locale decoding.
- **Build tag isolation:** Any CGo / Wails v3 / native WebView / OS keyring desktop code must be strictly guarded behind build tags so `CGO_ENABLED=0 go build ./cmd/ediary` always succeeds on Linux, macOS, and Windows.
- **Exact grading math:** Store and aggregate grades in integer hundredths (`Value100`) and guard against `math.IsNaN`/`math.IsInf` before converting floats. Always format grades using `d.EffectiveYearConfig(g.Period).GradingScale`.
- **Frozen periods & year scoping:** Never mutate grades or compute raw regression slopes in frozen periods (`period > 0 && d.IsPeriodFrozenForYear(year, period)`). Always verify `AcademicYear == d.ActiveYear()` before updating/deleting records by ID.
- **Focus goals contract:** `Settings.FocusDailyGoalMin == 0` / `FocusWeeklyGoalMin == 0` means **disabled**. Do not override `0` with config defaults anywhere.
- **Timezones:** Use `now.Location()` (fallback to `time.Local` only when `nil`) instead of hardcoding `time.Local`. Filter future study sessions past `endOfToday` in `loc` when computing insights.
- **Web JSON partial overrides:** For endpoints accepting both query params and JSON bodies (e.g., `handleCalc`), use pointer fields (`*int`, `*bool`) so explicit `0` or `false` in the body is not overwritten by query defaults.
- **Frontend quality & PWA safety:** Keep all 18 built-in themes (plus `auto` following OS preference and custom `themes.json`) WCAG AA readable with `tabular-nums` for numbers/dates/timers, support `prefers-reduced-motion`, keep Simple Mode uncluttered, and verify `sw.js` never caches `/api/*`.
- **TUI UTF-8, calendar, cache & forms:** Never align Cyrillic/Unicode with `fmt.Sprintf("%-Ns", ...)` — use `lipgloss.Width` / `.Width(N)` and clamp to `innerW`. Use `tr.Nav.CalWeekdays` (7 items) for 7-day views vs `tr.Nav.Weekdays` (6 items). Include any new computed-view fields in `diaryStamp` (`internal/tui/cache.go`) and invalidate cache on timezone changes. Never close TUI form overlays on real save errors.
- **Bot concurrency & caching:** Hold `b.diaryMu` across `RestoreUndo` (lock order: `b.diaryMu` → `b.store`), preserve `ActiveTimer` on undo, and clear `b.cachedDiary = nil` if `b.store.DiaryRevision()` fails after a write.
- **SQLite quarantine:** Preserve and restore `-wal`, `-shm`, and `-journal` sidecars in `QuarantineCorrupted` / `RestoreQuarantined`.
- **Localization:** Add/update both `en` and `ru` strings across Go and frontend catalogs whenever adding or changing UI copy, provider statuses, reports, or bot commands.

## Verification Commands

```bash
# Format Go code
make fmt

# Frontend verification (install, typecheck, lint, test, production build)
make frontend-install
make frontend-check
make frontend-build

# Dual Go builds
make build-cli        # Pure Go headless CLI (CGO_ENABLED=0)
make build-desktop    # Native Wails v3 desktop app (-tags desktop)

# Full local verification (check-fmt, check-json-v2, vet, frontend-check, test-race, build-cli, build-desktop)
make check

# Hot-reload desktop development
make dev
```

## Versioning, Packaging & Releases

Current target release: **`7.2.0`** (`schema v22`). When bumping versions, keep all references in sync (`Makefile`, Wails v3 config / app metadata, `internal/tui/app.go`, `internal/web/server.go`, `internal/desktop/app.go`, `internal/mobile/android.go`, `cmd/ediary/android_run.go`, `frontend/package.json`, `site/package.json`, `build/darwin/Info.plist`, `build/windows/installer.nsi`, `build/android/app/build.gradle.kts`, `packaging/`, release workflow defaults, `site/`, UI version pills, and docs). Documentation lives in `site/` (`#/docs/...`); `USER_GUIDE.md` has been removed. Security policy and legal non-affiliation disclaimer live in `SECURITY.md`. Unified themes live in `internal/themes/themes.json` (shared between Web UI and TUI).

Verification commands include `make icons`, `make site-check`, `make test-e2e` (Playwright), and `make check`.

- **CI (`.github/workflows/ci.yml`):** Runs on `ubuntu-latest`, `macos-latest`, `windows-latest` using the latest stable action versions — frontend checks/build, Go formatting/vet/`check-json-v2`/`test-race`, plus both `build-cli` (`CGO_ENABLED=0`) and `build-desktop`.
- **Releases (`.github/workflows/release.yml`):**
  - **macOS (`arm64`, `amd64`):** Builds `ediary.app` and `.dmg` with `/Applications` symlink. Performs free ad-hoc signing (`codesign --force --deep --sign -`) by default; automatically switches to full `Developer ID Application` signing + `notarytool` + `stapler` when Apple credentials are present in repository secrets.
  - **Windows (`amd64`):** Desktop `.exe` + NSIS installer.
  - **Linux (`amd64`):** `.AppImage`, `.deb`, and `.tar.gz`.
  - **Headless CLI:** Standalone `CGO_ENABLED=0` archives for macOS, Linux, and Windows + `SHA256SUMS.txt`.
- **Quick install scripts:** `scripts/install.sh` (macOS/Linux, bypasses browser quarantine on macOS) and `scripts/install.ps1` (Windows).

Release tags follow:
```bash
git tag -fa vX.Y.Z -m "ediary vX.Y.Z"
git push origin vX.Y.Z
```

