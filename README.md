# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary written in Go. Powered by [Bubble Tea v2](https://charm.land/bubbletea/v2), [Bubbles v2](https://charm.land/bubbles/v2), [Lip Gloss v2](https://charm.land/lipgloss/v2), pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), zero CGO), and the Go standard library (`archive/zip` for 5-file bundle exports).

## What's New in v4.0

- **Alternative Grading Scales (`S`):** Full support for 5 scales (`5`, `10`, `12`, `100%`, and `4.0 GPA / ECTS` with `F/D/C/B/A` input and display) using exact integer-hundredths math across averages, targets, What-If (`1`–`4`), Scenarios, dynamic Y-axis charts, sparklines, distributions, drift/anomaly detection, CSV import, and HTML/SVG/Markdown reports.
- **Flexible Academic Periods & Multi-Year Archive (`Y`):** Switch between **Quarters (4)**, **Trimesters (3)**, and **Semesters (2)**, and keep multiple academic years (e.g. `2025/2026`, `2026/2027`) isolated in a single SQLite v5 database with per-year frozen period snapshots (`Z`) and CLI `-year` / `-period` / `-freeze-period`.
- **Bell Schedule & Live Lesson Timer (`g` in Schedule):** Configure exact lesson start/end slots (`bell_schedule` table) and default lesson length (`15–180` min) for exact `.ics` export end times and a real-time class/break/upcoming countdown on the Dashboard, header badge, terminal title, and CLI `-summary`.
- **Homework Subtasks (`s` in HW) & Recurrence (`weekly` / `biweekly` / `weekdays`):** Break homework into interactive checklists with `[done/total]` progress badges and searchable titles, plus recurring assignments (`@weekly`, `@biweekly`, `@weekdays` in Quick-Add) that atomically spawn the next due date with reset subtasks (single-step Undo).
- **Portal CSV Auto-Detection & Count-Based Deduplication (`i` / `-import-csv`):** Automatically detects **Dnevnik.ru**, **MESH (МЭШ)**, **ElJur (ЭлЖур)**, **NetCity (Сетевой Город)**, **Google Sheets**, and **ediary** CSV/TSV layouts (with Roman/textual periods and decimal commas), counts duplicates against active-year records without dropping genuine same-day identical marks, and lets you toggle duplicate skipping (`Space` in preview or `-skip-duplicates`).
- **8 Built-in Themes + Custom `~/.config/ediary/themes.json` (`t`):** Choose from `auto`, `light` (Gruvbox Light), `dark`, `gruvbox-dark`, `catppuccin-latte`, `catppuccin-mocha`, `nord`, and `tokyo-night`, or drop validated hex palettes into `~/.config/ediary/themes.json`.
- **First-Launch Onboarding Wizard & Interactive Corrupted-DB Recovery:** First interactive launch walks you through Demo vs. Clean setup (period mode, grading scale, weight presets, language, owner name). If SQLite fails `PRAGMA quick_check(1)`, ediary opens an interactive recovery screen that validates `.ediary_backups/` snapshots, quarantines the corrupted file, and restores or starts fresh.

## Features

### Academic Analytics & Grading

- **8 Interactive Views + 9 Dedicated Overlays:** Daily Overview, Grades, Homework, Tests & Exams, Statistics, Focus (Pomodoro), Weekly Schedule (Mon–Sat), and Settings, plus Academic Years (`Y`), Bell Schedule (`g` in Schedule), Subtasks (`s` in HW), Monthly Calendar (`K`), Attendance (`A`), Remarks (`M`), Period Archive (`Z`), Undo History (`U`), and Command Palette (`:`).
- **Exact Period Calculator, What-If & End-of-Period Scenarios:** All averages, targets, and safety margins run on exact integer-hundredths arithmetic across all 5 grading scales. Inside the calculator (`c`), press `Tab` to switch between:
  - **What-If Simulator:** Preview hypothetical marks (`1`–`4` map to the active scale's 4 quick marks) with weights from the active profile (`w` cycles presets, `W` cycles School/University/Flat scales) and commit directly (`A`).
  - **End-of-Period Scenarios:** Set remaining graded works (`-` / `+`, `1`–`20`) and planned weight (`w`) to compute realistic combinations that reach each threshold tier.
- **Work Categories (`hw`, `classwork`, `quiz`, `test`, `exam`):** Auto-fills standard weights when left blank and breaks down performance by category in Stats, Markdown, and HTML.
- **Dedicated Remarks (`!`) & Attendance (`A`):** Stored in isolated SQLite tables (`remarks`, `attendance`) scoped per academic year so they never affect grade averages.
- **30-Day Drift, Grade Anomalies & Period Snapshots Archive (`Z`):** Scale-normalized drift and leave-one-out outlier detection plus immutable frozen snapshots per `(academic_year, period)`.

### Planning, Focus & Notifications

- **Live Lesson Timer & Bell Schedule (`g`):** Tracks current lesson remaining minutes, breaks, and upcoming first class with parity awareness.
- **Subtasks (`s`) & Recurring Homework:** Checklist progress badges (`[done/total]`), searchable subtask titles, and automatic next-occurrence spawning (`↻1w`, `↻2w`, `↻5d`).
- **Monthly Calendar (`K`) & Conflict / Overload Detection:** Navigate days (`←/→/↑/↓` or click) and months (`[` / `]`, mouse wheel); overlapping lessons and overloaded days surface automatically on Dashboard, Schedule, and `-summary`.
- **Smart Priority Queue ("Do Next") & Drift-Free Pomodoro:** Ranks incomplete homework and unprepared exams by urgency, priority, exam weight, and subject pressure; press `F` to bind to the deadline-tracked Pomodoro timer with OS notifications (`osascript` / `notify-send` / WinRT Toast) and clickable 12-week heatmap.

### TUI Ergonomics, Data Integrity & Formats

- **Command Palette & One-Line Quick-Add (`:` / `Ctrl+P`):**
  - `add Math 5 x2 @test Unit test` (or `add "Computer Science" A @exam draft`)
  - `hw Physics +3d ! @weekly Lab problems`
  - `rem Physics Forgot lab notebook`
  - `att Physics sick 2 Medical note`
  - `study Mathematics 45 Integrals`
- **Clipboard Yank (`y`):** Copies selected items, day schedules, or calendar day agendas via native OS clipboard utilities (`pbcopy`, `wl-copy`/`xclip`/`xsel`, `clip`) with automatic OSC 52 fallback.
- **SQLite WAL v5 Storage (`PRAGMA user_version = 5`):** Startup `PRAGMA quick_check(1)`, incremental per-table diff writes, `VACUUM INTO` snapshots (`b`, 5-backup rotation), mandatory on-disk safety backup before JSON replacement or `-restore`, and interactive corrupted-DB recovery.
- **Multi-Format Export:** Atomic export (with `~/` expansion) to `.json`, `.md`, `.html` (zero-JS standalone report with inline SVG charts), `.csv` (UTF-8 BOM), `.ics` (RFC 5545 with exact bell end times and bi-weekly `INTERVAL=2`), and `.zip` (5-file bundle).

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

On first interactive launch with a new storage file, `ediary` opens the 3-step **Onboarding Wizard** (Demo vs. Clean personal diary).

## CLI Flags

| Flag               | Default                | Description                                                                                                  |
| ------------------ | ---------------------- | ------------------------------------------------------------------------------------------------------------ |
| `-file`            | `diary.db`             | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite v5, `.json` for JSON; supports `~/...`)                  |
| `-lang`            | `""` (`en` for new DB) | Override UI and report language (`en` or `ru`)                                                               |
| `-year`            | `""`                   | Override active academic year (e.g. `2026/2027`)                                                             |
| `-period`          | `0`                    | Period filter for CLI export/summary/quick-grade/log-attendance (`0` = all / auto)                           |
| `-freeze-period`   | `0`                    | Freeze a closed period (`1`–`N`) into an immutable archive snapshot and exit                                 |
| `-summary`         | `false`                | Print academic, live lesson, attendance, conflict/overload, smart queue & focus summary to stdout and exit   |
| `-export`          | `""`                   | Headless export to `.json`, `.md`, `.html`, `.csv`, `.ics`, or `.zip` (5-file bundle)                        |
| `-import-csv`      | `""`                   | Append grades and remarks (`!`) from portal CSV/TSV without launching the TUI                                |
| `-skip-duplicates` | `true`                 | Skip duplicate rows against active-year records during `-import-csv`                                         |
| `-include-drafts`  | `false`                | Include draft/forecast grades in statistics, summary, export, and TUI                                        |
| `-no-notify`       | `false`                | Disable OS desktop notifications for the Pomodoro timer in this session                                      |
| `-quick-grade`     | `""`                   | Log grade/remark: `"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]"` or `"Subject:!:Text"`                  |
| `-log-study`       | `""`                   | Log a focus session directly from CLI: `"Subject:Minutes[:Notes]"`                                           |
| `-log-attendance`  | `""`                   | Log an absence or tardiness from CLI: `"Subject:Kind[:Lessons[:Reason]]"` (`absent`/`excused`/`sick`/`late`) |
| `-backup`          | `false`                | Create a timestamped backup in `.ediary_backups/` and exit                                                   |
| `-restore`         | `""`                   | Restore diary from a `.db` or `.json` backup snapshot (requires safety backup first)                         |
| `-completion`      | `""`                   | Print shell completion script for `bash`, `zsh`, or `fish` and exit                                          |
| `-version`         | `false`                | Print application version (`ediary v4.0.0`) and exit                                                         |

### Examples

```bash
# Launch with Russian UI, specific academic year, and draft forecasts enabled
./ediary -lang ru -year 2026/2027 -include-drafts

# Log grades (with @category auto-weight), remarks (!), attendance, or focus
./ediary -period 2 -quick-grade "Mathematics:5::@test Unit test 12:30"
./ediary -period 2 -quick-grade "Physics:!:Forgot lab notebook"
./ediary -period 2 -log-attendance "Physics:sick:2:Medical note"
./ediary -log-study "Physics:45:Conservation laws"

# Freeze Period 1 into an immutable archive snapshot
./ediary -year 2026/2027 -freeze-period 1

# Import grades & remarks (!) from MESH / Dnevnik.ru / ElJur / Google Sheets CSV with deduplication
./ediary -import-csv ~/mesh_export.csv -skip-duplicates

# Export a standalone HTML report with SVG charts or a complete 5-file ZIP bundle
./ediary -export ~/report.html
./ediary -export ediary_bundle.zip

# Enable zsh/bash/fish tab completion
source <(./ediary -completion zsh)
```

## Controls

### Global

| Key / Mouse                               | Action                                                                             |
| ----------------------------------------- | ---------------------------------------------------------------------------------- |
| `:` / `Ctrl+P`                            | Open Command Palette & one-line Quick-Add (`add`/`hw`/`rem`/`att`/`study`)         |
| `Y` / Click year badge                    | Open Academic Years & Period Mode manager (switch/add year, cycle period mode `p`) |
| `S`                                       | Cycle Grading Scale (`5` / `10` / `12` / `100%` / `4.0 GPA`)                       |
| `K`                                       | Open Monthly Calendar View (exams, HW, attendance, focus & overloaded days)        |
| `A` / Click `A N` badge                   | Open Attendance & Absences tracker (`Space`/click cycles `A`/`E`/`S`/`L`)          |
| `M` / Click `! N` badge                   | Open Remarks (`!`) window                                                          |
| `y`                                       | Copy selected item, day schedule, or calendar day agenda to clipboard              |
| `Z`                                       | Open Period Snapshots Archive (freeze/unfreeze periods)                            |
| `W`                                       | Cycle calculator weight scale (School / University / Flat)                         |
| `1`–`8` / `Tab` / `Shift+Tab` / Click tab | Switch tabs (auto-compacts below 80 columns, wraps below 56)                       |
| `↑` `↓` / `j` `k` / Mouse wheel           | Navigate and scroll lists                                                          |
| `[` / `]` / Click period badge            | Cycle period filter (All, 1..N)                                                    |
| `P` / Click `Drafts ON` badge             | Toggle draft/forecast grade inclusion in live stats                                |
| `/` / `Esc` / Click filter badge          | Search across subjects, text & subtasks / clear all search & hot filters           |
| `a` / `r` / `d`                           | Add / edit / delete selected item                                                  |
| `c`                                       | Open Period Calculator (What-If `1`–`4` & End-of-Period Scenarios)                 |
| `n` / `R`                                 | Edit subject note & goal / rename subject across active year & shared sections     |
| `u` / `Ctrl+R` / `U`                      | Undo / Redo / Open Undo History Log with semantic diff preview                     |
| `N` / `L` / `t`                           | Toggle OS Pomodoro alerts / switch `EN` ↔ `RU` / cycle 8 built-in + custom themes  |
| `b` / `B` / `e` / `i` / `?` / `q`         | Backup / restore / export / import with diff & dedup / help / quit                 |

### Context-Specific

| Context                  | Key / Mouse                               | Action                                                                   |
| ------------------------ | ----------------------------------------- | ------------------------------------------------------------------------ |
| **Homework**             | `s` / `Space` / `p` / `o` / `!` / `F`     | Open Subtasks checklist / toggle done (spawns recurring) / prio / filter |
| **Subtasks (`s`)**       | `Space` / `Enter` / Click / `a` / `d`     | Toggle subtask / add step / delete step                                  |
| **Schedule**             | `g` / `←` `→` / `w` / `0` / `y`           | Open Bell Schedule editor / weekday / bi-weekly parity / today / copy    |
| **Bells (`g`)**          | `a` / `r` / `Enter` / `d` / `R`           | Add / edit / delete bell slot / reset to standard 7-lesson schedule      |
| **Years (`Y`)**          | `↑` `↓` / `Enter` / `a` / `p`             | Select year / activate / add new academic year / cycle period mode       |
| **Calculator (What-If)** | `1`–`4` / `A` / `Backspace` / `x` / `Tab` | Add scale quick mark / commit to diary / pop / reset / switch Scenarios  |
| **Import Preview (CSV)** | `Space` / `Enter` / `Esc`                 | Toggle skip duplicates / apply import / cancel                           |

## Custom Themes (`~/.config/ediary/themes.json`)

Add custom palettes as a JSON array (any omitted or invalid hex color safely falls back to the base light/dark palette):

```json
[
  {
    "name": "solarized-dark",
    "dark": true,
    "accent_bg": "#268BD2",
    "accent_fg": "#FDF6E3",
    "tab_active_bg": "#2AA198",
    "header_fg": "#B58900",
    "green": "#859900",
    "blue": "#268BD2",
    "amber": "#B58900",
    "red": "#DC322F"
  }
]
```

## Project Structure

```text
ediary/
├── .github/workflows/
│   ├── ci.yml                   # Format check, go vet, staticcheck, govulncheck, -race tests, smoke
│   └── release.yml              # Tagged v* cross-compilation & GitHub Release publishing
├── cmd/
│   └── ediary/
│       ├── main.go              # CLI flags (-year, -period, -freeze-period, -skip-duplicates) + startup wizard/recovery
│       └── main_test.go         # Scale-aware CLI parser and shell completion unit tests
└── internal/
    ├── clipboard/
    │   ├── clipboard.go         # Zero-CGO native clipboard + OSC 52
    │   └── clipboard_test.go
    ├── domain/
    │   ├── scales.go            # 5 grading scales (5/10/12/100%/GPA4), exact integer tiers & formatting
    │   ├── models.go            # Clean v4.0 schema (AcademicYear, Period, BellSlot, Subtasks, Recurrence)
    │   ├── stats.go             # Scale-aware stats, LiveLessonStatus, YearSummaries, scenarios, SmartQueue
    │   ├── history.go           # Labeled Undo/Redo stack & semantic DiffDiaries (incl. Bells & Years)
    │   └── stats_test.go        # Unit tests & performance benchmarks (2,000+ grades)
    ├── i18n/
    │   ├── i18n.go              # Catalog schema & localized formatting helpers
    │   ├── en.go                # English catalog (default)
    │   └── ru.go                # Russian catalog
    ├── notify/
    │   ├── notify.go            # Zero-dependency macOS / Linux / Windows desktop alerts
    │   └── notify_test.go
    ├── storage/
    │   ├── store.go             # Store interface, ErrDatabaseCorrupted/ErrUnsupportedSchema, QuarantineCorrupted
    │   ├── sqlite_store.go      # Pure-Go SQLite v5 (WAL, quick_check, bell_schedule, academic_years, incremental Save)
    │   ├── json_store.go        # Atomic JSON backend and import
    │   ├── csv_import.go        # Portal CSV auto-detection (Dnevnik.ru/MESH/ElJur/NetCity/Sheets) & deduplication
    │   ├── html_report.go       # Standalone zero-JS HTML report with scale-aware inline SVG charts
    │   ├── report.go            # ExportAt (JSON, MD, HTML, CSV, ICS with bells, 5-file ZIP) & CLI summary
    │   └── sqlite_store_test.go # SQLite v5 round-trip, corruption/schema checks, portal CSV dedup & export tests
    └── tui/
        ├── app.go               # Root Bubble Tea v2 model, 30s live clock tick, overlay mouse hit-testing
        ├── views.go             # Scale- & period-aware Dashboard (live lesson banner), Grades, HW, Stats, Schedule
        ├── modals.go            # Scale- & period-aware input forms (Grades, HW+Recurrence, Bells, Subtasks, Years)
        ├── overlays.go          # Remarks (!), Import Diff+Dedup Preview & Period Snapshots Archive
        ├── bells.go             # Bell Schedule overlay (g in Schedule)
        ├── subtasks.go          # Homework Subtasks checklist overlay (s in HW)
        ├── years.go             # Academic Years & Period Mode overlay (Y)
        ├── startup.go           # 3-step First-Launch Onboarding Wizard & Corrupted-DB Recovery screen
        ├── attendance.go        # Attendance & Absences tracker overlay (A)
        ├── calendar.go          # Clickable Monthly Calendar overlay (K)
        ├── focus.go             # Drift-free Pomodoro timer, linked targets & adaptive heatmap
        ├── quickcmd.go          # One-line Command Palette Quick-Add parser (scales + @recurrence)
        ├── palette.go           # Multi-token fuzzy Command Palette (: / Ctrl+P)
        ├── history_view.go      # Undo History Log modal with diff preview
        ├── chart.go             # Scale-aware dynamic Y-axis weekly average bar chart
        ├── cache.go             # Thread-safe memoization cache (year/scale/period/bell-stamped)
        ├── theme.go             # 8 built-in Lip Gloss v2 themes + ~/.config/ediary/themes.json loader
        ├── app_test.go          # Bubble Tea v2 unit tests covering all v4.0 views, overlays, wizard & recovery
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
