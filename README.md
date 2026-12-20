# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary written in Go. Powered by [Bubble Tea v2](https://charm.land/bubbletea/v2), [Bubbles v2](https://charm.land/bubbles/v2), [Lip Gloss v2](https://charm.land/lipgloss/v2), pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), zero CGO), and the Go standard library (`archive/zip` for 5-file bundle exports).

## What's New in v4.1

- **Per-Year Academic Configuration (`YearConfig`) & Non-Destructive Switching:** Grading scale, period mode, thresholds, and subject notes are now isolated per academic year in SQLite schema v6 (`PRAGMA user_version = 6`). Switching grading scales (`S`) or period modes never clamps or truncates historical grades or periods, and archive years hide current operational schedule/homework queues while protecting current-year subjects during `RenameSubject`.
- **Modular TUI Overlay Architecture & Height-Computed Hit-Testing:** All overlays and forms implement a unified `overlay` interface with declarative field-ID forms (`forms.go`), a dedicated Remark (`!`) form decoupled from Grade input, an extracted Period Calculator (`calculator.go`), `ThemeRegistry` without package-global state, and `lipgloss.Height`-computed overlay click coordinates.
- **SQLite v6 Generic Sync & Safe Read-Only Mode:** Incremental per-table SQLite saves run through a single generic `syncTableTx[T, K]` with a clean `config` table. Backup validation (`ValidateBackup` / `LoadBackup`) and headless read-only CLI commands (`-summary`, `-export`) open storage strictly read-only — never creating or overwriting empty/missing files.
- **Side-Effect-Free CLI `-year` & Testable Runner:** Logging grades, attendance, CSV imports, or freezing periods with `-year` targets that specific year without permanently mutating the stored active year.

## Features

### Academic Analytics & Grading

- **5 Grading Scales (`S`):** `5` (`1–5`), `10` (`1–10`), `12` (`1–12`), `100%` (`0–100%`), and `4.0 GPA / ECTS` (`F/D/C/B/A`), evaluated in exact integer hundredths across averages, targets, What-If (`1`–`4`), Scenarios, dynamic Y-axis charts, sparklines, distributions, drift/anomaly detection, CSV import, and HTML/SVG/Markdown reports.
- **Flexible Academic Periods & Multi-Year Archive (`Y`):** Switch per year between **Quarters (4)**, **Trimesters (3)**, and **Semesters (2)**, keep multiple academic years isolated in one SQLite v6 database, and freeze closed periods into immutable snapshots (`Z`).
- **Work Categories (`hw`, `classwork`, `quiz`, `test`, `exam`):** Auto-fills standard weights when left blank and breaks down performance by category in Stats, Markdown, and HTML.
- **Dedicated Remarks (`!`) & Attendance (`A`):** Stored in isolated SQLite tables (`remarks`, `attendance`) scoped per academic year so they never affect grade averages. Add or edit remarks via `M` → `a`/`r`.

### Planning, Focus & Notifications

- **Bell Schedule & Live Lesson Timer (`g` in Schedule):** Configure exact lesson start/end slots (`bell_schedule` table) and default lesson length (`15–180` min) for exact `.ics` end times and a real-time class/break/upcoming countdown on the Dashboard, header badge, terminal title, and CLI `-summary`.
- **Homework Subtasks (`s` in HW) & Recurrence (`weekly` / `biweekly` / `weekdays`):** Interactive checklists with `[done/total]` progress badges and searchable titles, plus recurring assignments (`@weekly`, `@biweekly`, `@weekdays` in Quick-Add) that atomically spawn the next due date with reset subtasks (single-step Undo).
- **Monthly Calendar (`K`) & Conflict / Overload Detection:** Interactive Monday–Sunday grid highlighting exams, homework, remarks, attendance, focus minutes, and overloaded days; parity-aware schedule conflicts surface automatically.
- **Smart Priority Queue ("Do Next") & Drift-Free Pomodoro:** Ranks incomplete homework and unprepared exams by urgency, priority, exam weight, and subject pressure; press `F` to bind to the deadline-tracked Pomodoro timer with OS notifications (`osascript` / `notify-send` / WinRT Toast) and clickable 12-week heatmap.

### TUI Ergonomics, Data Integrity & Formats

- **Command Palette & One-Line Quick-Add (`:` / `Ctrl+P`):**
  - `add Math 5 x2 @test Unit test` (or `add "Computer Science" A @exam draft`)
  - `hw Physics +3d ! @weekly Lab problems`
  - `rem Physics Forgot lab notebook`
  - `att Physics sick 2 Medical note`
  - `study Mathematics 45 Integrals`
- **Portal CSV Auto-Detection & Count-Based Deduplication (`i` / `-import-csv`):** Automatically detects **Dnevnik.ru**, **MESH (МЭШ)**, **ElJur (ЭлЖур)**, **NetCity (Сетевой Город)**, **Google Sheets**, and **ediary** CSV/TSV files, deduplicates against the target year while preserving genuine same-day identical marks, and lets you toggle duplicate skipping (`Space` or `-skip-duplicates`).
- **8 Built-in Themes + Custom `~/.config/ediary/themes.json` (`t`):** `auto`, `light` (Gruvbox Light), `dark`, `gruvbox-dark`, `catppuccin-latte`, `catppuccin-mocha`, `nord`, `tokyo-night`, plus validated custom hex palettes.
- **First-Launch Onboarding Wizard & Corrupted-DB Recovery:** Guided 3-step Demo vs. Clean setup on first launch; interactive read-only backup verification and quarantine recovery if SQLite fails `PRAGMA quick_check(1)`.
- **Multi-Format Export & Clipboard Yank (`y`):** Atomic export (with `~/` expansion) to `.json`, `.md`, `.html` (zero-JS standalone report with inline SVG charts), `.csv` (UTF-8 BOM), `.ics` (RFC 5545 with exact bell end times and bi-weekly `INTERVAL=2`), and `.zip` (5-file bundle); native OS clipboard yank + OSC 52 fallback.

## Requirements

- Go 1.27+ (pure Go, no C compiler / CGO required)

## Installation

```bash
git clone [https://github.com/sipocheno/ediary.git](https://github.com/sipocheno/ediary.git)
cd ediary
go build -ldflags="-s -w" -o ediary ./cmd/ediary
```

Run the interactive TUI:

```bash
./ediary
```

## CLI Flags

| Flag               | Default                | Description                                                                                                  |
| ------------------ | ---------------------- | ------------------------------------------------------------------------------------------------------------ |
| `-file`            | `diary.db`             | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite v6, `.json` for JSON; supports `~/...`)                  |
| `-lang`            | `""` (`en` for new DB) | Override UI and report language (`en` or `ru`)                                                               |
| `-year`            | `""`                   | Target academic year (e.g. `2026/2027`) without permanently altering stored active year                      |
| `-period`          | `0`                    | Period filter for CLI export/summary/quick-grade/log-attendance (`0` = all / auto)                           |
| `-freeze-period`   | `0`                    | Freeze a closed period (`1`–`N`) into an immutable archive snapshot and exit                                 |
| `-summary`         | `false`                | Print academic, live lesson, attendance, conflict/overload, smart queue & focus summary (read-only)          |
| `-export`          | `""`                   | Headless read-only export to `.json`, `.md`, `.html`, `.csv`, `.ics`, or `.zip` (5-file bundle)              |
| `-import-csv`      | `""`                   | Append grades and remarks (`!`) from portal CSV/TSV without launching the TUI                                |
| `-skip-duplicates` | `true`                 | Skip duplicate rows against target-year records during `-import-csv`                                         |
| `-include-drafts`  | `false`                | Include draft/forecast grades in statistics, summary, export, and TUI                                        |
| `-no-notify`       | `false`                | Disable OS desktop notifications for the Pomodoro timer in this session                                      |
| `-quick-grade`     | `""`                   | Log grade/remark: `"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]"` or `"Subject:!:Text"`                  |
| `-log-study`       | `""`                   | Log a focus session directly from CLI: `"Subject:Minutes[:Notes]"`                                           |
| `-log-attendance`  | `""`                   | Log an absence or tardiness from CLI: `"Subject:Kind[:Lessons[:Reason]]"` (`absent`/`excused`/`sick`/`late`) |
| `-backup`          | `false`                | Create a timestamped backup in `.ediary_backups/` and exit                                                   |
| `-restore`         | `""`                   | Restore diary from a `.db` or `.json` backup snapshot (requires safety backup first)                         |
| `-completion`      | `""`                   | Print shell completion script for `bash`, `zsh`, or `fish` and exit                                          |
| `-version`         | `false`                | Print application version (`ediary v4.1.0`) and exit                                                         |

## Project Structure

```text
ediary/
├── .github/workflows/
│   ├── ci.yml                   # Format check, go vet, staticcheck, govulncheck, -race tests, smoke
│   └── release.yml              # Tagged v* cross-compilation & GitHub Release publishing
├── cmd/
│   └── ediary/
│       ├── cli.go               # Testable CLI runner (read-only vs write separation, parsers, completions)
│       ├── main.go              # Thin entrypoint
│       └── main_test.go         # CLI integration, parser, and completion unit tests
└── internal/
    ├── clipboard/
    │   ├── clipboard.go         # Zero-CGO native OS clipboard writer
    │   └── clipboard_test.go
    ├── domain/
    │   ├── scales.go            # 5 grading scales, TierSpec, exact integer-hundredths helpers
    │   ├── models.go            # v4.1 schema (YearConfig, *Input structs, non-destructive Normalize)
    │   ├── stats.go             # Single-pass Dashboard, LiveLessonStatus, YearSummaries, SmartQueue
    │   ├── history.go           # Labeled Undo/Redo stack & semantic DiffDiaries
    │   └── stats_test.go        # Unit tests & performance benchmarks (2,000+ grades)
    ├── i18n/
    │   ├── i18n.go              # Sectioned Catalog types & formatting helpers
    │   ├── en.go                # English catalog (default)
    │   └── ru.go                # Russian catalog
    ├── notify/
    │   ├── notify.go            # Zero-dependency macOS / Linux / Windows desktop alerts
    │   └── notify_test.go
    ├── storage/
    │   ├── store.go             # Store interface, OpenReadOnly, ErrNotFound/ErrDatabaseCorrupted, Quarantine
    │   ├── sqlite_store.go      # Pure-Go SQLite v6 (WAL, query_only read-only, generic syncTableTx)
    │   ├── json_store.go        # Atomic JSON backend (read-write & read-only)
    │   ├── csv_import.go        # Portal CSV auto-detection & count-based deduplication
    │   ├── html_report.go       # Standalone zero-JS HTML report with inline SVG charts
    │   ├── report.go            # Export (ExportOptions) for JSON/MD/HTML/CSV/ICS/ZIP & CLI summary
    │   └── sqlite_store_test.go # SQLite v6 round-trip, WAL read-only, empty-backup & portal CSV tests
    └── tui/
        ├── app.go               # Root Bubble Tea v2 model with ModelOption & overlay delegation
        ├── overlay.go           # Unified overlay interface, renderOverlayFrame, Help & Backups overlays
        ├── forms.go             # Declarative field-ID forms (Grade, dedicated Remark, HW, Exam, Lesson, etc.)
        ├── calculator.go        # What-If & End-of-Period Scenarios overlay
        ├── views.go             # Scale- & year-aware Dashboard, Grades, HW, Exams, Stats, Schedule, Settings
        ├── bells.go             # Bell Schedule overlay (g in Schedule)
        ├── subtasks.go          # Homework Subtasks checklist overlay (s in HW)
        ├── years.go             # Academic Years & Period Mode overlay (Y)
        ├── startup.go           # 3-step Onboarding Wizard & Corrupted-DB Recovery screen
        ├── attendance.go        # Attendance & Absences tracker overlay (A)
        ├── calendar.go          # Clickable Monthly Calendar overlay (K)
        ├── overlays.go          # Remarks (!), Import Diff+Dedup Preview & Period Snapshots Archive
        ├── focus.go             # Drift-free Pomodoro timer, linked targets & adaptive heatmap
        ├── quickcmd.go          # One-line Command Palette Quick-Add parser
        ├── palette.go           # Multi-token fuzzy Command Palette (: / Ctrl+P)
        ├── history_view.go      # Undo History Log overlay with diff preview
        ├── chart.go             # Scale-aware dynamic Y-axis weekly average bar chart
        ├── cache.go             # Thread-safe memoization cache (incl. StudyMinutesByTarget)
        ├── theme.go             # ThemeRegistry (8 built-in + custom themes.json) & semantic TierStyles
        ├── app_test.go          # Bubble Tea v2 unit tests covering all overlays, forms, wizard & recovery
        └── golden_test.go       # Deterministic layout & mouse-coordinate golden tests (112/72/50)
```

## Development & Benchmarks

```bash
go mod tidy
gofmt -w .
go vet ./...
go test -v -race ./...
go test ./internal/tui -update   # refresh golden snapshots after intentional layout updates
go test -bench=. -benchmem ./internal/domain
make check
make lint
make context                     # bundle codebase into balanced ediary_part*.txt chunks
```

## License

MIT
