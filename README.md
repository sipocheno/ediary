# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary written in Go. Powered by [Bubble Tea v2](https://charm.land/bubbletea/v2), [Bubbles v2](https://charm.land/bubbles/v2), [Lip Gloss v2](https://charm.land/lipgloss/v2), pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), zero CGO), and the Go standard library (`archive/zip` for all-in-one bundle exports).

## What's New in v3.0.0

- **Standalone Remarks (`!`) with Resolution Tracking:** Remarks are now a dedicated domain entity (`domain.Remark`) stored in their own SQLite `remarks` table, physically isolated from numeric grades so they can never affect averages, charts, or drift. Press `M` (or click the `! N` header badge) to browse all remarks, press `Space` to mark them resolved (`[✓]`), or click/press `Enter` on `!` in Grades to read the full text.
- **Versioned SQLite Schema (`PRAGMA user_version = 3`):** Explicit `v1 → v2 → v3` migration pipeline (`schema_version: 3` in JSON) with automatic upgrade of pre-v3.0 legacy remarks (`grades.is_remark` / `value = 0`) and `diary_data.json`.
- **Switchable Weight Scale Profiles (`W`):** Cycle calculator and scenario weight presets between **School** (`0.5 / 1 / 1.5 / 2 / 3`), **University** (`1 / 2 / 3 / 4 / 5`), and **Flat** (`1`).
- **All-in-One `.zip` Bundle Export:** Export `diary.json`, `report.md`, `grades.csv`, and `schedule.ics` together in a single atomic `.zip` archive (`e` in TUI or `-export bundle.zip`).
- **Bi-Weekly Schedule, Import Diff Preview & Quarter Archives:** Full support for odd/even (numerator/denominator) weeks (`w` + `INTERVAL=2` in `.ics`), mandatory Diff Preview before applying JSON/CSV imports, and immutable Q1–Q4 Quarter Snapshots (`Z` / `-freeze-quarter`).
- **Command Palette, Smart Queue & Benchmarks:** Instant `:` / `Ctrl+P` command search, composite "Do Next" priority queue (`F`), clickable 12-week Pomodoro heatmap, native OS notifications, semantic Undo History Log (`U`), narrow-window compact mode (`<80` cols), and Go domain benchmarks.

## Features

### Academic Analytics & Grading

- **8 Interactive Views:** Daily Overview (responsive two-column dashboard), Grades, Homework, Tests & Exams, Statistics, Focus (Pomodoro), Weekly Schedule (Mon–Sat), and Settings.
- **Exact Quarter Calculator, What-If & End-of-Quarter Scenarios:** All averages, targets, and safety margins run on exact integer-hundredths arithmetic to eliminate floating-point drift. Inside the calculator (`c`), press `Tab` to switch between:
  - **What-If Simulator:** Preview hypothetical marks (`2`–`5`) with weights from the active profile (`w` cycles presets, `W` cycles School/University/Flat scales) and commit them directly to the diary (`A`).
  - **End-of-Quarter Scenarios:** Set the number of remaining graded works (`-` / `+`, `1`–`20`) and planned weight (`w`) to compute realistic combinations (e.g. `4×«5» + 2×«4»` vs. `5×«5» + 1×«3»`) that reach your `3 / 4 / 5` thresholds.
- **Dedicated Remarks (`!`):** Add a remark by typing `!` in the Grade modal (auto-skips Weight and Draft fields) or pressing `a` inside the Remarks window (`M`). Active remarks show as a red `! N` badge in the header and can be toggled resolved (`[✓]`) with `Space`.
- **Fractional Weights & Draft/Forecast Grades:** Log grades with any decimal weight from `0.1` to `10.0`. Mark tentative or forecasted grades as drafts (`[~]`) via `D` (or right-click in Grades) so they stay out of official statistics until you enable live forecast preview with `P` (or `-include-drafts`).
- **30-Day Drift & Grade Anomaly Detection:** Compares each subject's recent 30-day weighted average against prior performance and runs leave-one-out impact analysis to flag sharp outlier drops (`diff <= -1.25` or `impact <= -0.35`) alongside weight profile metrics.
- **Quarter Matrix (Q1–Q4 & Annual) & Quarter Snapshots Archive:** Toggle in Statistics (`v`) between targets + weekly bar chart and a full-year Q1–Q4 matrix. Open the Quarter Archive (`Z` or `-freeze-quarter`) to freeze closed quarters (`*`) so retroactive edits never alter historical results.

### Planning, Focus & Notifications

- **Smart Priority Queue ("Do Next"):** Ranks incomplete homework and unprepared upcoming exams using deadline urgency, priority flags (`!`), exam weight, and subject academic pressure (at-risk grade, below personal goal, near `5`, or negative 30-day drift). Press `F` from Overview, Homework, or Exams to jump straight into Pomodoro with that task linked.
- **Focus Timer (Pomodoro) & Clickable 12-Week Heatmap:** Built-in timer (`25/5`, `50/10`, `15/3` min presets) with live countdown in the header and terminal window title, linked task/exam time tracking (`f`), daily/weekly totals, consecutive-day streaks, and a 12-week GitHub-style activity grid (`0`, `1–24m`, `25–59m`, `1–2h`, `2h+`). Click any square to inspect exact date, total minutes, and logged sessions.
- **Native OS Desktop Notifications:** Zero-dependency `internal/notify` package dispatches alerts on Pomodoro phase completion via `osascript` (macOS, `Glass` sound), `notify-send` (Linux), or WinRT Toast via PowerShell (Windows). Toggle with `N` or disable per session via `-no-notify`.
- **Bi-Weekly Schedule (Numerator / Denominator):** Assign lessons to every week (`0`), odd/numerator weeks (`1`), or even/denominator weeks (`2`). Cycle views with `w` (or click the week badge), press `0` to jump to today with the current ISO week parity, and export bi-weekly rules (`RRULE:FREQ=WEEKLY;INTERVAL=2`) to `.ics`.
- **Personal Subject Goals, Notes & Batch Rename:** Attach teacher info, personal quarter goal (`3`–`5`), and notes (`n`). Rename a subject across grades, remarks, homework, exams, schedule, notes, and focus sessions in one undoable step (`R`), with prefix autocomplete (`→` / `Ctrl+E`) in modals.

### TUI Ergonomics, Data Integrity & Formats

- **Command Palette (`:` / `Ctrl+P`):** Multi-token fuzzy search to jump across tabs, execute commands, toggle hot filters, open the calculator for any subject, or jump directly to an active homework or exam.
- **Quick Hot Filters & Narrow-Window Compact Mode:** Filter in one keypress without modals using `o` (drafts / overdue HW / exams `<=7d` / risk-goal stats) and `!` (remarks in Grades / priority HW); clear everything with `Esc`. Terminals narrower than 80 columns automatically switch to compact tabs (`1:Ov`–`8:Se`), 2-row headers, and condensed tables with synchronized mouse hit-testing.
- **Undo History Log with Semantic Diff Preview (`U`):** Browse up to 50 labeled, timestamped snapshots with exact collection deltas (`grades`, `remarks`, `HW`, `exams`, `lessons`, `notes`, `focus`, `archives`, `settings`) and revert multiple steps at once (`Enter`) while preserving the full Redo stack (`Ctrl+R`).
- **Import Diff Preview & Multi-Format Export:**
  - Export atomically to `.json`, `.md` (with Q1–Q4 matrix, drift/anomalies, remarks table, linked focus breakdown, and explicit formulas), `.csv` (UTF-8 BOM, fractional weights, drafts & remarks), `.ics` (RFC 5545 recurring weekly/bi-weekly lessons, exams, homework + 1-day `VALARM` reminders), or `.zip` (complete 4-file bundle).
  - Importing `.json` or `.csv` (`i`) opens an **Import Diff Preview** showing added grades/remarks, new subjects, skipped invalid rows, and threshold conflicts before applying.
- **SQLite WAL Storage & Backup Manager:** Uses SQLite WAL mode (`diary.db`) with `VACUUM INTO` snapshots (`b`, 5-backup rotation) and an interactive restore manager (`B` / `-restore`). Full light/dark terminal background adaptation (`auto` / `light` / `dark`) and instant **English / Russian** switching (`L`).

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

On first launch, `ediary` initializes `diary.db` (schema v3) with starter data — fractional weights, a forecast draft grade, an active remark (`!`), bi-weekly lessons, >30-day history for drift analytics, homework, exams, subject goals, and 12 weeks of linked focus sessions.

## CLI Flags

| Flag              | Default                | Description                                                                                        |
| ----------------- | ---------------------- | -------------------------------------------------------------------------------------------------- |
| `-file`           | `diary.db`             | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite, `.json` for JSON)                             |
| `-lang`           | `""` (`en` for new DB) | Override UI and report language (`en` or `ru`)                                                     |
| `-summary`        | `false`                | Print academic, smart queue, drift & focus summary to stdout and exit                              |
| `-export`         | `""`                   | Headless export to `.json`, `.md`, `.csv`, `.ics`, or `.zip` (all-in-one bundle)                   |
| `-import-csv`     | `""`                   | Append grades and remarks (`!`) from a CSV file without launching the TUI                          |
| `-quarter`        | `0`                    | Quarter filter for `-export`, `-summary`, and `-quick-grade` (`0` = all / auto)                    |
| `-freeze-quarter` | `0`                    | Freeze a closed quarter (`1`–`4`) into an immutable archive snapshot and exit                      |
| `-include-drafts` | `false`                | Include draft/forecast grades in statistics, summary, export, and TUI                              |
| `-no-notify`      | `false`                | Disable OS desktop notifications for the Pomodoro timer in this session                            |
| `-quick-grade`    | `""`                   | Log a grade or remark from CLI: `"Subject:Value[:Weight[:Comment[:draft]]]"` or `"Subject:!:Text"` |
| `-log-study`      | `""`                   | Log a focus session directly from CLI: `"Subject:Minutes[:Notes]"`                                 |
| `-backup`         | `false`                | Create a timestamped backup in `.ediary_backups/` and exit                                         |
| `-restore`        | `""`                   | Restore diary from a `.db` or `.json` backup snapshot (saves a safety backup first)                |
| `-version`        | `false`                | Print application version (`ediary v3.0.0`) and exit                                               |

### Examples

```bash
# Launch with Russian UI, draft forecasts enabled, and OS notifications muted
./ediary -lang ru -include-drafts -no-notify

# Log official grades, draft forecasts, or teacher remarks (!) from CLI
./ediary -quick-grade "Mathematics:5:0.5:Homework check"
./ediary -quick-grade "Physics:5:1.5:Mock exam:draft"
./ediary -quick-grade "Physics:!:Forgot lab notebook"
./ediary -log-study "Physics:45:Conservation laws"

# Freeze Quarter 1 into an immutable archive snapshot
./ediary -freeze-quarter 1

# Import grades & remarks (!) from CSV (supports BOM, comma/semicolon, decimal comma)
./ediary -import-csv grades.csv

# Print a terminal summary with Smart Queue, bi-weekly schedule, drift alerts & remarks
./ediary -quarter 2 -include-drafts -summary

# Export a complete all-in-one ZIP bundle (JSON + Markdown + CSV + ICS)
./ediary -export ediary_v3_bundle.zip

# Export individual formats, back up, or restore
./ediary -export schedule.ics
./ediary -export analytics_report.md
./ediary -backup
./ediary -restore .ediary_backups/diary_2026-12-19_12-00-00.db
```

## Controls

### Global

| Key / Mouse                               | Action                                                                     |
| ----------------------------------------- | -------------------------------------------------------------------------- |
| `:` / `Ctrl+P`                            | Open Command Palette (tabs, actions, filters, subjects, HW, exams)         |
| `1`–`8` / `Tab` / `Shift+Tab` / Click tab | Switch tabs (auto-compacts below 80 columns)                               |
| `↑` `↓` / `j` `k` / Mouse wheel           | Navigate and scroll lists                                                  |
| `[` / `]` / Click quarter badge           | Cycle quarter filter (All, Q1–Q4)                                          |
| `M` / Click `! N` badge                   | Open Remarks (`!`) window                                                  |
| `Z`                                       | Open Quarter Snapshots Archive (freeze/unfreeze Q1–Q4)                     |
| `W`                                       | Cycle calculator weight scale (School / University / Flat)                 |
| `P` / Click `Drafts ON` badge             | Toggle draft/forecast grade inclusion in live stats                        |
| `/` / `Esc` / Click filter badge          | Search across subjects and text / clear all search & hot filters           |
| `a` / `r` / `d`                           | Add / edit / delete selected item                                          |
| `c`                                       | Open Quarter Calculator (What-If & End-of-Quarter Scenarios)               |
| `n` / `R`                                 | Edit subject note & goal / rename subject across all sections              |
| `u` / `Ctrl+R` / `U`                      | Undo / Redo / Open Undo History Log with semantic diff preview             |
| `N`                                       | Toggle OS Pomodoro notifications                                           |
| `L` / Click `EN`/`RU` badge               | Switch language (`EN` ↔ `RU`)                                              |
| `t`                                       | Cycle theme (`auto` / `light` / `dark`)                                    |
| `b` / `B`                                 | Create instant backup / open interactive backup manager                    |
| `e` / `i`                                 | Export (`.json`, `.md`, `.csv`, `.ics`, `.zip`) / Import with Diff Preview |
| `?` / `q`                                 | Toggle help overlay / Quit                                                 |

### Context-Specific

| Context                    | Key / Mouse                           | Action                                                                 |
| -------------------------- | ------------------------------------- | ---------------------------------------------------------------------- |
| **Overview**               | `F`                                   | Jump to Focus tab with the #1 Smart Queue task linked                  |
| **Grades**                 | `s` / `o` / `!`                       | Cycle sort / filter drafts only / filter remarks (`!`) only            |
| **Grades**                 | `D` / Right-click grade               | Toggle numeric grade between official and draft (`[~]`)                |
| **Grades**                 | Click / `Enter` on `!`                | Show remark text; click again or `Enter` to open Remarks window        |
| **Grades**                 | `Space` on `!`                        | Toggle remark resolved status (`[✓]`)                                  |
| **Remarks (`M`)**          | `Space` / `a` / `r` / `d`             | Toggle resolved (`[✓]`) / add new `!` / edit / delete                  |
| **Homework**               | `Space` / Click `[ ]` / `F`           | Toggle done / bind selected HW to Pomodoro                             |
| **Homework**               | `p` / Right-click / `o` / `!`         | Toggle priority (`!`) / filter overdue / filter priority only          |
| **Homework**               | `f` / `X`                             | Hide completed / clear all completed tasks                             |
| **Exams**                  | `Space` / Click `[ ]` / `F`           | Toggle prepared / bind selected exam to Pomodoro                       |
| **Exams**                  | `f` / `o`                             | Show or hide past exams / filter exams within 7 days                   |
| **Stats**                  | `v` / `Z` / `o`                       | Toggle Q1–Q4 Matrix / open Quarter Archive / filter risk & below-goal  |
| **Stats**                  | `Enter` / Double-click / Right-click  | Open calculator for selected subject                                   |
| **Stats**                  | `g` / `m`                             | Toggle chart scope (subject / all) and mode (cumulative / weekly)      |
| **Focus**                  | `Space` / `Enter`                     | Start or pause the Pomodoro timer                                      |
| **Focus**                  | `←` `→` / `f` / `p` / `g` / `s` / `x` | Pick subject / link HW or Exam / preset / heatmap scope / skip / reset |
| **Focus**                  | Click heatmap square                  | Inspect exact calendar date, total minutes, and logged sessions        |
| **Schedule**               | `←` `→` / Click day / `w` / `0`       | Switch weekday / cycle All-Odd-Even week / jump to today + ISO week    |
| **Calculator**             | `Tab` / `←` `→` / `w` / `W`           | Switch What-If ↔ Scenarios / subject / cycle preset / cycle scale      |
| **Calculator (What-If)**   | `2`–`5` / `A` / `Backspace` / `x`     | Add simulated grade / commit to diary / pop / reset                    |
| **Calculator (Scenarios)** | `-` / `+`                             | Adjust remaining graded works (`1`–`20`)                               |
| **Archive (`Z`)**          | `↑` `↓` / `Enter` / `d`               | Select quarter / freeze or update snapshot / unfreeze to live          |
| **Undo Log (`U`)**         | `↑` `↓` / `Enter` / `Ctrl+R`          | Inspect diff / revert multiple steps / redo                            |
| **Import Preview**         | `Enter` / `Esc`                       | Confirm and apply import (undoable) / cancel                           |
| **Modals**                 | `→` / `Ctrl+E` / `Ctrl+S`             | Autocomplete subject name / save form                                  |

## Project Structure

```text
ediary/
├── .github/workflows/
│   ├── ci.yml                   # Format check, go vet, -race tests, cross-OS build
│   └── release.yml              # Tagged v* cross-compilation & GitHub Release publishing
├── cmd/
│   └── ediary/
│       └── main.go              # CLI flags (-freeze-quarter, -no-notify, .zip, etc.)
└── internal/
    ├── domain/
    │   ├── models.go            # Schema v3 entities (Grade, Remark, WeightProfile, Snapshots)
    │   ├── stats.go             # Quarter math, scenarios, drift, anomalies, SmartQueue, heatmap
    │   ├── history.go           # Labeled Undo/Redo stack & monotonic-safe semantic DiffDiaries
    │   └── stats_test.go        # Unit tests & performance benchmarks (2,000+ grades)
    ├── i18n/
    │   └── i18n.go              # English (default) & Russian translation catalogs
    ├── notify/
    │   ├── notify.go            # Zero-dependency macOS / Linux / Windows desktop alerts
    │   └── notify_test.go       # Platform command & escaping tests
    ├── storage/
    │   ├── store.go             # Store interface, auto-migration, backup listing & restore
    │   ├── sqlite_store.go      # Pure-Go SQLite (WAL, PRAGMA user_version=3, VACUUM INTO)
    │   ├── json_store.go        # Atomic JSON backend and v3 schema-validated import
    │   ├── csv_import.go        # Flexible CSV parser & JSON/CSV Import Diff Preview builder
    │   ├── report.go            # JSON, Markdown, CSV, ICS (INTERVAL=2), ZIP bundle & summary
    │   └── sqlite_store_test.go # v2.9->v3 migration, ZIP export, diff preview & round-trip tests
    └── tui/
        ├── app.go               # Root Bubble Tea v2 model, isolated calcCursor, compact mode
        ├── views.go             # Dashboard (SmartQueue), Grades+Remarks, Stats/Matrix, Schedule
        ├── modals.go            # Input modals (smart remark skip, week parity) & backups/help
        ├── overlays.go          # Remarks viewer (!), Import Diff Preview & Quarter Archive
        ├── focus.go             # Pomodoro timer, linked tasks & clickable 12-week heatmap
        ├── palette.go           # Multi-token fuzzy Command Palette (: / Ctrl+P)
        ├── history_view.go      # Undo History Log modal with diff preview & multi-step revert
        ├── chart.go             # Multi-row weekly average bar chart (draft-aware)
        ├── theme.go             # Lip Gloss v2 adaptive, light, and dark palettes + heatmap scale
        └── app_test.go          # Bubble Tea v2 TUI tests (remarks, weights, diff import, compact)
```

## Development & Benchmarks

```bash
go mod tidy
gofmt -w .
go vet ./...
go test -v -race ./...
go test -bench=. -benchmem ./internal/domain
```

## License

MIT
