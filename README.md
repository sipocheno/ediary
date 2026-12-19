# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary written in Go. Powered by [Bubble Tea v2](https://charm.land/bubbletea/v2), [Bubbles v2](https://charm.land/bubbles/v2), [Lip Gloss v2](https://charm.land/lipgloss/v2), pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), zero CGO), and the Go standard library (`archive/zip` for all-in-one bundle exports).

## What's New in v3.1

- **Attendance & Absences Tracker (`A`):** Dedicated `domain.Attendance` entity (`absent`/`A`, `excused`/`E`, `sick`/`S`, `late`/`L`) stored in its own SQLite `attendance` table (`PRAGMA user_version = 4`), completely isolated from grade averages. Press `A` (or click the `A N` / `Н N` header badge) to browse, cycle statuses (`Space` or click), spot high-absence warnings (`>=3` unexcused lessons), or log via CLI (`-log-attendance`).
- **Grade Work Categories & Breakdown:** Tag grades as `hw` (`×0.5`), `classwork` (`×1.0`), `quiz` (`×1.5`), `test` (`×2.0`), or `exam` (`×3.0`) with automatic weight pre-fill in modals, CLI (`@test`), CSV import/export, and per-category averages in Stats, Markdown, and HTML.
- **Standalone HTML Report with Inline SVG Charts (`.html`):** Zero-JS, print-to-PDF ready report embedding SVG charts for subject averages (with threshold lines), grade distribution, and the 12-week Pomodoro heatmap — also bundled inside `.zip` exports.
- **Monthly Calendar View (`K`) & Conflict / Overload Detector:** Interactive Monday–Sunday monthly grid highlighting exams (`E`), homework (`H`), attendance (`A`), focus activity (`•`), and overloaded days (`!`, `>=2` exams or `>=3` deadlines), plus automatic detection of overlapping lessons (parity-aware) on Dashboard, Schedule, and `-summary`.
- **One-Line Palette Quick-Add (`:`), Clipboard Yank (`y`) & Reliability:** Add grades, homework, remarks, attendance, or focus sessions directly from the Command Palette (`add`, `hw`, `rem`, `att`, `study`) with live preview and syntax hints; yank selected items or daily agendas to clipboard (`y`, native OS utility + OSC 52 fallback); `PRAGMA quick_check` on SQLite open; incremental per-table SQLite saves; deadline-based drift-free Pomodoro timer; `~/` path expansion; and `-completion bash|zsh|fish`.

## Features

### Academic Analytics & Grading

- **8 Interactive Views + 6 Dedicated Overlays:** Daily Overview (responsive two-column dashboard), Grades, Homework, Tests & Exams, Statistics, Focus (Pomodoro), Weekly Schedule (Mon–Sat), and Settings, plus Monthly Calendar (`K`), Attendance (`A`), Remarks (`M`), Quarter Archive (`Z`), Undo History (`U`), and Command Palette (`:`).
- **Exact Quarter Calculator, What-If & End-of-Quarter Scenarios:** All averages, targets, and safety margins run on exact integer-hundredths arithmetic to eliminate floating-point drift. Inside the calculator (`c`), press `Tab` to switch between:
  - **What-If Simulator:** Preview hypothetical marks (`2`–`5`) with weights from the active profile (`w` cycles presets, `W` cycles School/University/Flat scales) and commit them directly to the diary (`A`).
  - **End-of-Quarter Scenarios:** Set the number of remaining graded works (`-` / `+`, `1`–`20`) and planned weight (`w`) to compute realistic combinations (e.g. `4×«5» + 2×«4»` vs. `5×«5» + 1×«3»`) that reach your `3 / 4 / 5` thresholds.
- **Work Categories (`hw`, `classwork`, `quiz`, `test`, `exam`):** Auto-fills standard weights when left blank and breaks down each subject's performance by category so you see whether points are lost on routine work or major tests.
- **Dedicated Remarks (`!`) & Attendance (`A`):** Stored in isolated SQLite tables (`remarks`, `attendance`) so they never affect grade averages. Remarks support resolution tracking (`Space` -> `[✓]`) and inline editing; attendance supports `absent` / `excused` / `sick` / `late` cycling and `>=3` unexcused lesson alerts.
- **Fractional Weights & Draft/Forecast Grades:** Log grades with any decimal weight from `0.1` to `10.0`. Mark tentative or forecasted grades as drafts (`[~]`) via `D` (or right-click in Grades) so they stay out of official statistics until you enable live forecast preview with `P` (or `-include-drafts`).
- **30-Day Drift & Grade Anomaly Detection:** Compares each subject's recent 30-day weighted average against prior performance and runs leave-one-out impact analysis to flag sharp outlier drops (`diff <= -1.25` or `impact <= -0.35`) alongside weight profile metrics.
- **Quarter Matrix (Q1–Q4 & Annual) & Quarter Snapshots Archive:** Toggle in Statistics (`v`) between targets + weekly bar chart and a full-year Q1–Q4 matrix. Open the Quarter Archive (`Z` or `-freeze-quarter`) to freeze closed quarters (`*`) so retroactive edits never alter historical results.

### Planning, Focus & Notifications

- **Monthly Calendar (`K`) & Conflict / Overload Detection:** Navigate days (`←/→/↑/↓` or click) and months (`[` / `]`, mouse wheel) to inspect exams, deadlines, remarks, attendance, and focus totals per date. Schedule overlaps and overloaded exam/homework days surface automatically on the Dashboard, Schedule tab, and CLI `-summary`.
- **Smart Priority Queue ("Do Next"):** Ranks incomplete homework and unprepared upcoming exams using deadline urgency, priority flags (`!`), exam weight, and subject academic pressure (at-risk grade, below personal goal, near `5`, or negative 30-day drift). Press `F` from Overview, Homework, or Exams to jump straight into Pomodoro with that task linked.
- **Drift-Free Focus Timer (Pomodoro) & Clickable Activity Heatmap:** Built-in deadline-tracked timer (`25/5`, `50/10`, `15/3` min presets — immune to laptop sleep drift) with live countdown in the header and window title, auto-synced task/exam time tracking (`f`), daily/weekly totals, consecutive-day streaks, and a clickable GitHub-style activity grid (`0`, `1–24m`, `25–59m`, `1–2h`, `2h+`).
- **Native OS Desktop Notifications:** Zero-dependency `internal/notify` package dispatches alerts on Pomodoro phase completion via `osascript` (macOS, `Glass` sound), `notify-send` (Linux), or WinRT Toast via PowerShell (Windows). Toggle with `N` or disable per session via `-no-notify`.
- **Bi-Weekly Schedule (Numerator / Denominator):** Assign lessons to every week (`0`), odd/numerator weeks (`1`), or even/denominator weeks (`2`). Cycle views with `w` (or click the week badge), press `0` to jump to today with the current ISO week parity, and export bi-weekly rules (`RRULE:FREQ=WEEKLY;INTERVAL=2`) to `.ics`.
- **Personal Subject Goals, Notes & Batch Rename:** Attach teacher info, personal quarter goal (`3`–`5`), and notes (`n`). Rename a subject across grades, remarks, attendance, homework, exams, schedule, notes, and focus sessions in one undoable step (`R`), with prefix autocomplete (`→` / `Ctrl+E`) in modals.

### TUI Ergonomics, Data Integrity & Formats

- **Command Palette & One-Line Quick-Add (`:` / `Ctrl+P`):** Multi-token fuzzy search across tabs, commands, filters, subjects, homework, and exams, plus instant one-line entry with live preview and syntax hints:
  - `add Math 5 x2 @test Unit test` (or `add "Computer Science" 5 @exam draft`)
  - `hw Physics +3d ! Lab problems`
  - `rem Physics Forgot lab notebook`
  - `att Physics sick 2 Medical note`
  - `study Mathematics 45 Integrals`
- **Clipboard Yank (`y`):** Copy the selected grade, remark, homework, exam, subject stat, full day schedule, attendance entry, or calendar day agenda directly to the clipboard via native OS utilities (`pbcopy`, `wl-copy`/`xclip`/`xsel`, `clip`) with automatic OSC 52 terminal fallback.
- **Quick Hot Filters & Narrow-Window Compact Mode:** Filter in one keypress without modals using `o` (drafts / overdue HW / exams `<=7d` / risk-goal stats) and `!` (remarks in Grades / priority HW); clear everything with `Esc`. Terminals narrower than 80 columns automatically switch to compact wrapped headers, compact tabs, and condensed tables with synchronized mouse hit-testing even below 56 columns.
- **Undo History Log with Semantic Diff Preview (`U`):** Browse up to 50 labeled, timestamped snapshots with exact collection deltas (`grades`, `remarks`, `attendance`, `HW`, `exams`, `lessons`, `notes`, `focus`, `archives`, `settings`) and revert multiple steps at once (`Enter` or double-click) while preserving the full Redo stack (`Ctrl+R`).
- **Import Diff Preview & Multi-Format Export:**
  - Export atomically (with `~/` path expansion) to `.json`, `.md`, `.html` (zero-JS standalone report with inline SVG charts and print-to-PDF styling), `.csv` (UTF-8 BOM, fractional weights, categories, drafts & remarks), `.ics` (RFC 5545 recurring weekly/bi-weekly lessons, exams, homework + 1-day `VALARM`), or `.zip` (complete 5-file bundle).
  - Importing `.json` or `.csv` (`i`) opens an **Import Diff Preview** showing added entries, new subjects, skipped rows, and threshold conflicts, and creates a mandatory on-disk safety backup before JSON replacement.
- **SQLite WAL Storage, `PRAGMA quick_check` & Incremental Saves:** Uses SQLite WAL mode (`diary.db`, schema v4) with startup integrity verification (`PRAGMA quick_check`), incremental per-table diff writes, `VACUUM INTO` snapshots (`b`, 5-backup rotation), and an interactive restore manager (`B` / `-restore`). Full light/dark terminal background adaptation (`auto` / `light` / `dark`) and instant **English / Russian** switching (`L`).

## Requirements

- Go 1.24+ (pure Go, no C compiler / CGO required)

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

On first launch, `ediary` initializes `diary.db` (schema v4) with starter data — categorized grades, fractional weights, a forecast draft grade, an active remark (`!`), sample attendance records, bi-weekly lessons, >30-day history for drift analytics, homework, exams, subject goals, and 12 weeks of linked focus sessions.

## CLI Flags

| Flag              | Default                | Description                                                                                                  |
| ----------------- | ---------------------- | ------------------------------------------------------------------------------------------------------------ |
| `-file`           | `diary.db`             | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite, `.json` for JSON; supports `~/...`)                     |
| `-lang`           | `""` (`en` for new DB) | Override UI and report language (`en` or `ru`)                                                               |
| `-summary`        | `false`                | Print academic, attendance, conflict/overload, smart queue & focus summary to stdout and exit                |
| `-export`         | `""`                   | Headless export to `.json`, `.md`, `.html`, `.csv`, `.ics`, or `.zip` (5-file bundle)                        |
| `-import-csv`     | `""`                   | Append grades (with optional categories) and remarks (`!`) from a CSV file without launching the TUI         |
| `-quarter`        | `0`                    | Quarter filter for CLI export/summary/quick-grade/log-attendance (`0` = all / auto)                          |
| `-freeze-quarter` | `0`                    | Freeze a closed quarter (`1`–`4`) into an immutable archive snapshot and exit                                |
| `-include-drafts` | `false`                | Include draft/forecast grades in statistics, summary, export, and TUI                                        |
| `-no-notify`      | `false`                | Disable OS desktop notifications for the Pomodoro timer in this session                                      |
| `-quick-grade`    | `""`                   | Log grade/remark: `"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]"` or `"Subject:!:Text"`                  |
| `-log-study`      | `""`                   | Log a focus session directly from CLI: `"Subject:Minutes[:Notes]"`                                           |
| `-log-attendance` | `""`                   | Log an absence or tardiness from CLI: `"Subject:Kind[:Lessons[:Reason]]"` (`absent`/`excused`/`sick`/`late`) |
| `-backup`         | `false`                | Create a timestamped backup in `.ediary_backups/` and exit                                                   |
| `-restore`        | `""`                   | Restore diary from a `.db` or `.json` backup snapshot (saves a safety backup first)                          |
| `-completion`     | `""`                   | Print shell completion script for `bash`, `zsh`, or `fish` and exit                                          |
| `-version`        | `false`                | Print application version (`ediary v3.1.1`) and exit                                                         |

### Examples

```bash
# Launch with Russian UI, draft forecasts enabled, and OS notifications muted
./ediary -lang ru -include-drafts -no-notify

# Log official grades (with @category auto-weight), drafts, remarks (!), attendance, or focus
./ediary -quick-grade "Mathematics:5::@test Unit test 12:30"
./ediary -quick-grade "Physics:5:1.5:@exam Mock exam:draft"
./ediary -quick-grade "Physics:!:Forgot lab notebook"
./ediary -log-attendance "Physics:sick:2:Medical note"
./ediary -log-study "Physics:45:Conservation laws"

# Freeze Quarter 1 into an immutable archive snapshot
./ediary -freeze-quarter 1

# Import grades & remarks (!) from CSV (supports BOM, comma/semicolon, decimal comma, categories)
./ediary -import-csv ~/grades.csv

# Print a terminal summary with attendance, schedule conflicts, overloaded days & Smart Queue
./ediary -quarter 2 -include-drafts -summary

# Export a standalone HTML report with SVG charts or a complete 5-file ZIP bundle
./ediary -export ~/report.html
./ediary -export ediary_bundle.zip

# Enable zsh/bash/fish tab completion
source <(./ediary -completion zsh)

# Back up or restore
./ediary -backup
./ediary -restore .ediary_backups/diary_2026-12-19_12-00-00.db
```

## Controls

### Global

| Key / Mouse                               | Action                                                                         |
| ----------------------------------------- | ------------------------------------------------------------------------------ |
| `:` / `Ctrl+P`                            | Open Command Palette & one-line Quick-Add (`add`/`hw`/`rem`/`att`/`study`)     |
| `K`                                       | Open Monthly Calendar View (exams, HW, attendance, focus & overloaded days)    |
| `A` / Click `A N` badge                   | Open Attendance & Absences tracker (`Space`/click cycles `A`/`E`/`S`/`L`)      |
| `M` / Click `! N` badge                   | Open Remarks (`!`) window                                                      |
| `y`                                       | Copy selected item, day schedule, or calendar day agenda to clipboard          |
| `Z`                                       | Open Quarter Snapshots Archive (freeze/unfreeze Q1–Q4)                         |
| `W`                                       | Cycle calculator weight scale (School / University / Flat)                     |
| `1`–`8` / `Tab` / `Shift+Tab` / Click tab | Switch tabs (auto-compacts below 80 columns, wraps below 56)                   |
| `↑` `↓` / `j` `k` / Mouse wheel           | Navigate and scroll lists                                                      |
| `[` / `]` / Click quarter badge           | Cycle quarter filter (All, Q1–Q4)                                              |
| `P` / Click `Drafts ON` badge             | Toggle draft/forecast grade inclusion in live stats                            |
| `/` / `Esc` / Click filter badge          | Search across subjects and text / clear all search & hot filters               |
| `a` / `r` / `d`                           | Add / edit / delete selected item                                              |
| `c`                                       | Open Quarter Calculator (What-If & End-of-Quarter Scenarios)                   |
| `n` / `R`                                 | Edit subject note & goal / rename subject across all sections                  |
| `u` / `Ctrl+R` / `U`                      | Undo / Redo / Open Undo History Log with semantic diff preview                 |
| `N`                                       | Toggle OS Pomodoro notifications                                               |
| `L` / Click `EN`/`RU` badge               | Switch language (`EN` ↔ `RU`)                                                  |
| `t`                                       | Cycle theme (`auto` / `light` / `dark`)                                        |
| `b` / `B`                                 | Create instant backup / open interactive backup manager                        |
| `e` / `i`                                 | Export (`.json`/`.md`/`.html`/`.csv`/`.ics`/`.zip`) / Import with Diff Preview |
| `?` / `q`                                 | Toggle help overlay / Quit                                                     |

### Context-Specific

| Context                    | Key / Mouse                                   | Action                                                                 |
| -------------------------- | --------------------------------------------- | ---------------------------------------------------------------------- |
| **Overview**               | `F` / `y`                                     | Focus #1 Smart Queue task / copy overview summary & today's lessons    |
| **Grades**                 | `s` / `o` / `!`                               | Cycle sort / filter drafts only / filter remarks (`!`) only            |
| **Grades**                 | `D` / Right-click grade                       | Toggle numeric grade between official and draft (`[~]`)                |
| **Grades**                 | Click / `Enter` on `!`                        | Show remark text; click again or `Enter` to open Remarks window        |
| **Grades**                 | `Space` on `!`                                | Toggle remark resolved status (`[✓]`)                                  |
| **Remarks (`M`)**          | `Space` / Click / `a` / `r` / `d` / `y`       | Toggle resolved (`[✓]`) / add `!` / edit / delete / copy               |
| **Attendance (`A`)**       | `Space` / Click / `a` / `r` / `d` / `y`       | Cycle `A`/`E`/`S`/`L` / add / edit / delete / copy                     |
| **Calendar (`K`)**         | `←` `→` `↑` `↓` / Click / `[` `]` / `0` / `y` | Select day / switch month / jump to today / copy day agenda            |
| **Homework**               | `Space` / Click `[ ]` / `F` / `y`             | Toggle done / bind selected HW to Pomodoro / copy                      |
| **Homework**               | `p` / Right-click / `o` / `!`                 | Toggle priority (`!`) / filter overdue / filter priority only          |
| **Homework**               | `f` / `X`                                     | Hide completed / clear all completed tasks                             |
| **Exams**                  | `Space` / Click `[ ]` / `F` / `y`             | Toggle prepared / bind selected exam to Pomodoro / copy                |
| **Exams**                  | `f` / `o`                                     | Show or hide past exams / filter exams within 7 days                   |
| **Stats**                  | `v` / `Z` / `o`                               | Toggle Q1–Q4 Matrix / open Quarter Archive / filter risk & below-goal  |
| **Stats**                  | `Enter` / Double-click / Right-click          | Open calculator for selected subject                                   |
| **Stats**                  | `g` / `m`                                     | Toggle chart scope (subject / all) and mode (cumulative / weekly)      |
| **Focus**                  | `Space` / `Enter`                             | Start or pause the Pomodoro timer                                      |
| **Focus**                  | `←` `→` / `f` / `p` / `g` / `s` / `x`         | Pick subject / link HW or Exam / preset / heatmap scope / skip / reset |
| **Focus**                  | Click heatmap square                          | Inspect exact calendar date, total minutes, and logged sessions        |
| **Schedule**               | `←` `→` / Click day / `w` / `0` / `y`         | Switch weekday / cycle All-Odd-Even week / today + ISO week / copy day |
| **Calculator**             | `Tab` / `←` `→` / `w` / `W`                   | Switch What-If ↔ Scenarios / subject / cycle preset / cycle scale      |
| **Calculator (What-If)**   | `2`–`5` / `A` / `Backspace` / `x`             | Add simulated grade / commit to diary / pop / reset                    |
| **Calculator (Scenarios)** | `-` / `+`                                     | Adjust remaining graded works (`1`–`20`)                               |
| **Archive (`Z`)**          | `↑` `↓` / Click / `Enter` / `d`               | Select quarter / freeze or update snapshot / unfreeze to live          |
| **Undo Log (`U`)**         | `↑` `↓` / Click / `Enter` / `Ctrl+R`          | Inspect diff / revert multiple steps / redo                            |
| **Import Preview**         | `Enter` / `Esc`                               | Confirm and apply import (auto-backup + undoable) / cancel             |
| **Modals**                 | `→` / `Ctrl+E` / `Ctrl+S`                     | Autocomplete subject name / save form                                  |

## Project Structure

```text
ediary/
├── .github/workflows/
│   ├── ci.yml                   # Format check, go vet, staticcheck, govulncheck, -race tests, smoke
│   └── release.yml              # Tagged v* cross-compilation & GitHub Release publishing
├── cmd/
│   └── ediary/
│       ├── main.go              # CLI flags (-log-attendance, -completion, -freeze-quarter, .html/.zip)
│       └── main_test.go         # CLI parser and shell completion unit tests
└── internal/
    ├── clipboard/
    │   ├── clipboard.go         # Zero-CGO native clipboard (pbcopy/wl-copy/xclip/xsel/clip) + OSC 52
    │   └── clipboard_test.go    # Platform command selection & OSC 52 tests
    ├── domain/
    │   ├── models.go            # Schema v4 entities (Grade+Category, Remark, Attendance, Snapshots)
    │   ├── stats.go             # Quarter math, categories, attendance, calendar, conflicts, SmartQueue
    │   ├── history.go           # Labeled Undo/Redo stack & monotonic-safe semantic DiffDiaries
    │   └── stats_test.go        # Unit tests & performance benchmarks (2,000+ grades)
    ├── i18n/
    │   └── i18n.go              # English (default) & Russian translation catalogs
    ├── notify/
    │   ├── notify.go            # Zero-dependency macOS / Linux / Windows desktop alerts
    │   └── notify_test.go       # Platform command & escaping tests
    ├── storage/
    │   ├── store.go             # Store interface, ExpandUserPath (~), auto-migration, backup manager
    │   ├── sqlite_store.go      # Pure-Go SQLite (WAL, quick_check, user_version=4, incremental Save)
    │   ├── json_store.go        # Atomic JSON backend and v4 schema-validated import
    │   ├── csv_import.go        # Flexible CSV parser (with categories) & JSON/CSV Diff Preview
    │   ├── html_report.go       # Standalone zero-JS HTML report with inline SVG charts & print CSS
    │   ├── report.go            # ExportAt (JSON, MD, HTML, CSV, ICS, 5-file ZIP) & CLI summary
    │   └── sqlite_store_test.go # v2.9->v4 migration, incremental Save, HTML/SVG & ZIP tests
    └── tui/
        ├── app.go               # Root Bubble Tea v2 model, OSC 52 yank, overlay mouse hit-testing
        ├── cache.go             # Thread-safe memoization cache for views & calendar across 1s ticks
        ├── views.go             # Dashboard (conflicts/overloads), Grades+Categories, Stats, Schedule
        ├── modals.go            # Input forms (Category->Weight auto-fill, Attendance) & backups/help
        ├── overlays.go          # Remarks viewer (!), Import Diff Preview (safe backup) & Archive
        ├── attendance.go        # Attendance & Absences tracker overlay (A)
        ├── calendar.go          # Clickable Monthly Calendar overlay (K) with daily agenda
        ├── focus.go             # Drift-free Pomodoro timer, synced task links & adaptive heatmap
        ├── quickcmd.go          # One-line Command Palette Quick-Add parser with syntax hints
        ├── palette.go           # Multi-token fuzzy Command Palette (: / Ctrl+P)
        ├── history_view.go      # Undo History Log modal with diff preview & multi-step revert
        ├── chart.go             # Multi-row weekly average bar chart (draft-aware)
        ├── theme.go             # Lip Gloss v2 adaptive, light, and dark palettes + heatmap scale
        ├── app_test.go          # Bubble Tea v2 TUI unit tests covering all overlays & edge cases
        └── golden_test.go       # Deterministic layout & mouse-coordinate golden tests (112/72/50)
```

## Development & Benchmarks

```bash
go mod tidy
gofmt -w .
go vet ./...
go test -v -race ./...
go test ./internal/tui -update   # refresh golden snapshots if layout changed intentionally
go test -bench=. -benchmem ./internal/domain
make check
make lint
```

## License

MIT
