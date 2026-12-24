# GEMINI.md — ediary

Project instructions and architecture guide for working on **ediary** (pure-Go local-first academic diary and study planner).

## Core Constraints

- **Go toolchain:** Go `1.27.5`, built with `CGO_ENABLED=0` (`modernc.org/sqlite`, Bubble Tea v2, Bubbles v2, Lip Gloss v2, `encoding/json/v2` + `encoding/json/jsontext`).
- **Dependencies:** Prefer the Go standard library (including `encoding/json/v2`) and existing packages. New well-maintained pure-Go dependencies may be added to `go.mod`/`go.sum` when they meaningfully simplify or harden the codebase (e.g., Web UI, Telegram Bot, MCP) and preserve `CGO_ENABLED=0`.
- **No build step for Web UI:** `internal/web/assets/` is embedded vanilla HTML/CSS/JS. Keep it zero-build.
- **Protect local user data:** Never modify, stage, or commit `diary.db` or the built `./ediary` binary.
- **Architecture & compatibility:** You may refactor the architecture and break backward compatibility when needed for a cleaner, simpler, or more capable design (just keep tests, docs, and verification passing).

## Architecture Overview

| Path | Responsibility |
| :--- | :--- |
| `cmd/ediary/` | CLI entry point, flags, read-only modes, onboarding (`OnboardingModel`) and recovery (`RecoveryModel`) startup flow. |
| `internal/domain/` | Core `Diary` aggregate (`schema v16`), exact integer hundredths grading (`Value100`), scales, periods/snapshots, schedule/parity/overrides/holidays, SM-2 v2 + optional **FSRS-6** (`cloze.go`, `cram.go`, `fsrs.go`), **Reading Pacer** (`reading.go`), **PinnedTimebox**, focus analytics, `AcademicHealthReport`, `ComputeStudyInsights`, `TimeCalibration` (`calibration.go`), `WorkloadForecast` (`forecast.go`), `WeekStudyPlan` (`week_planner.go`), `WeeklyReview` (`weekly_review.go`), and `WrappedReport` (`wrapped.go`). |
| `internal/service/` | Shared client-agnostic operations used by TUI, Web UI, Bot, CLI, and MCP (e.g., grades/timer/undo helpers, `planner.go`, `weekly_review.go`, `mock_pipeline.go`, `cards_io.go`, `obsidian_sync.go`). |
| `internal/storage/` | `SQLiteStore` (`PRAGMA user_version = 16`, WAL mode + `CheckpointWAL`, automatic `v13`→`v14`→`v15`→`v16` migration, RO compatibility with `v13`/`v14`/`v15`, `BEGIN IMMEDIATE` writes, `undo_log`, `weekly_reviews`, `reading_items`, `pinned_timeboxes`, `sync_tombstones`), JSON store, AES-256-GCM backups & encrypted LWW folder sync (`sync_enc.go`, rejects newer schema packets), GFS backup rotation (`PruneBackupsGFS`), status bar (`bar.go`), CSV/ICS import, HTML/Markdown/Obsidian/ICS (`BuildLiveICSBytes`)/ZIP/Wrapped export, and `QuarantineCorrupted`/`RestoreQuarantined`. |
| `internal/tui/` | Bubble Tea v2 interactive TUI: tabs, overlays (`day_plan.go` Day/Week/30-60d Forecast, `weekly_review.go`, `wrapped.go`, `batch_quickcmd.go`, `health_view.go`, `calendar.go`, `palette.go`), 16 built-in themes + custom `themes.json` (`theme.go`), and `viewCache` (`cache.go`). |
| `internal/web/` | Localhost HTTP/PWA server (`server.go`, `qr.go` LAN QR code via `github.com/skip2/go-qrcode`), Bearer/cookie/CSRF-protected `/api/v1/*` handlers (`api_academic.go`, `api_planning.go`, `api_study.go`, `api_tools.go`, `api_weekly_wrapped.go`, `api_v56.go`, `api_v16.go` for live ICS with isolated `calendar_token`, Reading Pacer, and pinned timeboxes), and SSE live updates (`sse.go`). |
| `internal/web/assets/` | Vanilla JS modules (`i18n.js`, `charts.js`, `views.js`, `app.js`), `styles.css`, `index.html`, and PWA shell (`manifest.json`, `sw.js`, `icon.svg`; API never cached). |
| `internal/bot/` | Telegram Bot client (built-in RFC 1928/1929 `socks5://` & `socks5h://` proxy with optional user/pass auth), auth/pairing, inline menus, wizards, slash commands (`/plan forecast`, `/weekly`, `/wrapped`, multiline batch), and tracked reminder scheduler (`scheduler.go`). |
| `internal/mcp/` | Local stdio MCP server using `encoding/json/v2` + `encoding/json/jsontext` (JSON-RPC 2.0, `protocol.go` with `protocolVersion` negotiation, `server.go`, `tools_read.go` including `list_reading`, `tools_write.go` including `log_reading_progress`, `resources.go`, `prompts.go`), read-only by default, `-mcp-write` opts into `[MCP]` undo-logged mutations. |
| `internal/config/` | Config file loading/saving (`chmod 0600`), Pomodoro presets, timezone `NowFunc`, category weights. |
| `internal/i18n/` | EN/RU localization catalogs (`internal/i18n/locales/{en,ru}/*.json`). |
| `internal/quickcmd/` | Parser and applier for quick-add commands shared across CLI, TUI palette, Web palette, Bot, and MCP. |
| `internal/clipboard/`, `internal/notify/` | Cross-platform clipboard and OS notification helpers. |

## Important Invariants & Gotchas

- **Exact grading math:** Store and aggregate grades in integer hundredths (`Value100`) and check `math.IsNaN`/`math.IsInf` before converting floats to ints or ratios. Always format grades with `d.EffectiveYearConfig(g.Period).GradingScale` when mixing periods/records.
- **Frozen periods:** When `period > 0 && d.IsPeriodFrozenForYear(year, period)`, do not mutate grades or compute raw regression slopes in forecasts.
- **Year scoping:** Always filter and verify `AcademicYear == d.ActiveYear()` before updating/deleting records by ID (in Web handlers, Bot callbacks/text wizards, and TUI actions).
- **Focus goals contract:** `Settings.FocusDailyGoalMin == 0` / `FocusWeeklyGoalMin == 0` means **disabled**. Do not override `0` with config defaults in goal-progress or health displays across Web, TUI, or Bot.
- **Timezones:** Use `now.Location()` (with fallback to `time.Local` only when `nil`) instead of hardcoding `time.Local`. Filter future study sessions past `endOfToday` in `loc` when computing insights.
- **TUI UTF-8 alignment & width:** Never align Cyrillic/Unicode strings with `fmt.Sprintf("%-Ns", ...)`; use `lipgloss.NewStyle().Width(N).Render(...)` or `lipgloss.Width`. Clamp column widths to `innerW`/`avail` on narrow terminals.
- **TUI `CalWeekdays` vs `Weekdays`:** `tr.Nav.Weekdays` has **6** elements (Mon–Sat). For 7-day calendars/planners where `weekday` can be `6` (Sunday), always use `tr.Nav.CalWeekdays` (7 elements).
- **TUI cache invalidation:** When adding a field to `Settings` or `Diary` that affects computed views/streaks, include it in `diaryStamp` in `internal/tui/cache.go` (e.g., `restMask`, `language`). Call `m.cache.Invalidate()` when runtime timezone changes.
- **TUI forms:** Do not close a form overlay when `commitUpdate` / `commitMutation` returns `false` on a real save error (only close on success or explicit no-op).
- **Web UI vanilla JS modules:** Every helper referenced in `views.js`, `charts.js`, or `app.js` from `window.ED_I18N` / `window.ED_CHARTS` must be destructured locally (avoid `ReferenceError` like missing `getLang`).
- **Web JSON partial overrides:** When an endpoint accepts both query params and JSON body (e.g., `handleCalc`), use pointer fields (`*int`, `*bool`) so explicit `0` or `false` in the body is not overwritten by query defaults.
- **JSON v2 (`encoding/json/v2`):** Use `encoding/json/v2` and `encoding/json/jsontext` across the entire repo (never import v1 `encoding/json`). Use `omitzero` (not `omitempty`) on `bool`/numeric/`time.Time`/array struct fields when omitting zero values, `jsontext.Value` instead of `json.RawMessage`, `json.Marshal(v, jsontext.WithIndent("  "))`, `json.MarshalWrite`/`json.UnmarshalRead`, and `json.RejectUnknownMembers(true)` for strict config/locale decoding.
- **Theme parity:** Keep the 15 Web themes strictly in sync across:
  - `internal/web/assets/index.html` (`#theme-select` `<option>` list)
  - `internal/web/assets/styles.css` (`:root` for `light` + `html[data-theme="..."]` blocks)
  - `internal/web/assets/app.js` (`VALID_THEMES` Set)
- **Bot concurrency & caching:** Hold `b.diaryMu` across `RestoreUndo` (same lock order as `mutateDiary`: `b.diaryMu` → `b.store`), preserve `ActiveTimer` when undoing, and clear `b.cachedDiary = nil` if `b.store.DiaryRevision()` fails after a write.
- **SQLite quarantine:** Preserve and restore `-wal`, `-shm`, and `-journal` sidecars in `QuarantineCorrupted` / `RestoreQuarantined`.
- **Localization:** Add/update both `en` and `ru` strings whenever changing UI copy, reports, or bot commands.

## Verification Commands

```bash
# Format code
make fmt

# Full local verification (check-fmt, vet, check-js, test-race, build)
make check

# Individual checks
make check-fmt
make vet
make check-js
make test-race
make build
./ediary -version
```

Note: `make check` runs `check-fmt`, `check-json-v2` (rejects v1 `encoding/json`), `vet`, `check-js` (syntax + `node scripts/smoke_web.mjs` rendering all `ED_VIEWS` in `en`/`ru` + 15-theme parity + `sw.js` safety), `test-race`, and `build`.

## Versioning & Releases

When bumping a release version (e.g., `5.5.0`), update all hardcoded references:
- `Makefile` (`VERSION := ...`)
- `internal/tui/app.go` (`const Version = "..."`)
- `internal/web/assets/index.html` (`<title>` and `.ver-pill` spans)
- `internal/domain/demo.go` (demo task text, optional)

Release tags follow:
```bash
git tag -fa vX.Y.Z -m "ediary vX.Y.Z"
git push origin vX.Y.Z
```
