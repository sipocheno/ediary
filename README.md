# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary written in Go. Powered by [Bubble Tea v2](https://charm.land/bubbletea/v2), [Bubbles v2](https://charm.land/bubbles/v2), [Lip Gloss v2](https://charm.land/lipgloss/v2), and pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), zero CGO).

## Features

- **8 Interactive Views:** Daily Overview (responsive two-column dashboard), Grades, Homework, Tests & Exams, Statistics, Focus (Pomodoro), Weekly Schedule (Mon–Sat), and Settings.
- **Exact Quarter Calculator, What-If & End-of-Quarter Scenarios:** All averages, targets, and safety margins run on exact integer-hundredths arithmetic to eliminate floating-point rounding drift. Inside the calculator (`c`), switch with `Tab` between:
  - **What-If Simulator:** Preview hypothetical marks (`2`–`5`) with weights `0.5 / 1 / 1.5 / 2 / 3` (`w`) and commit them directly to the diary (`A`).
  - **End-of-Quarter Scenarios:** Set the number of remaining graded works (`-` / `+`, `1`–`20`) and planned weight (`w`) to compute realistic combinations (e.g. `4×«5» + 2×«4»` vs. `5×«5» + 1×«3»`) that reach your `3 / 4 / 5` thresholds.
- **30-Day Drift & Grade Anomaly Detection:** Compares each subject's recent 30-day weighted average against prior performance and runs leave-one-out impact analysis to flag sharp outlier drops (`diff <= -1.25` or `impact <= -0.35`) alongside weight profile metrics (average weight and heavy-weight share). Surfaced on the Dashboard, Statistics (`30d` column + analytics bar), CLI `-summary`, and Markdown reports.
- **Fractional Weights & Draft/Forecast Grades:** Log grades with any decimal weight from `0.1` to `10.0` (e.g. `0.5` for homework, `1.5` for quizzes, `2` for tests). Mark tentative or forecasted grades as drafts (`[~]`) via `D` (or right-click in Grades) so they stay out of official statistics until you enable live forecast preview with `P` (or `-include-drafts`).
- **Quarter Matrix (Q1–Q4 & Annual) & Weekly Chart:** Toggle in Statistics (`v`) between the targets + weekly progression bar chart and a full-year Q1–Q4 matrix showing per-quarter averages, rounded grades, annual GPA, and personal goal status.
- **Focus Timer (Pomodoro) & 12-Week Activity Heatmap:** Built-in countdown timer (`25/5`, `50/10`, `15/3` min presets) with a live countdown in the header badge and terminal window title, automatic session logging, daily/weekly totals, consecutive-day streaks, and a GitHub-style 12-week study heatmap with 5 intensity levels (`0`, `1–24m`, `25–59m`, `1–2h`, `2h+`; press `g` to toggle all subjects vs. selected subject).
- **Personal Subject Goals & Notes:** Attach a teacher name, personal quarter target grade (`3`–`5`), and study notes to any subject (`n`). Goals are tracked on the Daily Overview, Statistics, and Quarter Matrix views.
- **Exams & Deadlines Tracking:** Countdown timers for upcoming tests and exams, priority flags (`!`), overdue highlighting, and quick completion toggles.
- **Multi-Format Export & CSV/JSON Import:**
  - Export atomically to `.json`, `.md` (Markdown with annual matrix, 30-day drift/anomalies, and explicit calculation formulas), `.csv` (UTF-8 with BOM, fractional weights, and draft flag), or RFC 5545 `.ics` (recurring weekly lessons via `RRULE:FREQ=WEEKLY`, upcoming exams, and active homework deadlines with 1-day `VALARM` reminders for Apple Calendar and Google Calendar).
  - Import full diaries from `.json` or append grades from `.csv` (`i` in TUI or `-import-csv` in CLI) with automatic comma/semicolon detection, decimal comma support (`0,5`), UTF-8 BOM handling, EN/RU headers, draft column parsing, and Undo support.
- **SQLite & JSON Storage + Backup Manager:** Uses SQLite in WAL mode by default (`diary.db`) with automatic non-destructive schema migration (`grades.draft`, `REAL` weights, `subject_notes.target_grade`) and first-run migration from `diary_data.json`. Create consistent snapshots via `VACUUM INTO` (`b`) with automatic 5-backup rotation, and browse/restore snapshots from `.ediary_backups/` directly inside the TUI (`B`) or CLI (`-restore`).
- **Batch Subject Rename & Autocomplete:** Rename a subject across all sections at once (`R`) — grades, homework, exams, schedule, notes, and focus sessions — with full Undo/Redo support. Prefix autocomplete (`→` / `Ctrl+E`) prevents duplicate subject names in input modals.
- **Full Mouse, Keyboard & Theme Adaptation:** Click header badges (quarter, `EN`/`RU`, `Drafts ON`, live focus timer, active filter), tabs, weekdays, checkboxes, and rows; scroll lists with the mouse wheel; automatic light/dark terminal background detection (`auto` / `light` / `dark`) and instant **English / Russian** switching (`L`).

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

On first launch, `ediary` creates `diary.db` pre-populated with sample data (grades with fractional weights, a forecast draft grade, >30-day history for drift analytics, homework, exams, weekly schedule, subject goals, and 12 weeks of focus sessions) so you can explore all 8 tabs right away.

## CLI Flags

| Flag              | Default                | Description                                                                         |
| ----------------- | ---------------------- | ----------------------------------------------------------------------------------- |
| `-file`           | `diary.db`             | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite, `.json` for JSON)              |
| `-lang`           | `""` (`en` for new DB) | Override UI and report language (`en` or `ru`)                                      |
| `-summary`        | `false`                | Print a concise academic, drift & focus summary to stdout without launching the TUI |
| `-export`         | `""`                   | Headless export to `.json`, `.md`, `.csv`, or `.ics`                                |
| `-import-csv`     | `""`                   | Append grades from a CSV file without launching the TUI                             |
| `-quarter`        | `0`                    | Quarter filter for `-export`, `-summary`, and `-quick-grade` (`0` = all / auto)     |
| `-include-drafts` | `false`                | Include draft/forecast grades in statistics, summary, export, and TUI               |
| `-quick-grade`    | `""`                   | Log a grade directly from CLI: `"Subject:Value[:Weight[:Comment[:draft]]]"`         |
| `-log-study`      | `""`                   | Log a focus session directly from CLI: `"Subject:Minutes[:Notes]"`                  |
| `-backup`         | `false`                | Create a timestamped backup in `.ediary_backups/` and exit                          |
| `-restore`        | `""`                   | Restore diary from a `.db` or `.json` backup snapshot (saves a safety backup first) |
| `-version`        | `false`                | Print application version and exit                                                  |

### Examples

```bash
# Launch with Russian UI and draft forecast preview enabled
./ediary -lang ru -include-drafts

# Use JSON file storage instead of SQLite
./ediary -file diary_data.json

# Log official or draft grades with fractional weights without opening the TUI
./ediary -quick-grade "Mathematics:5:0.5:Homework check"
./ediary -quick-grade "Physics:5:1.5:Mock exam:draft"
./ediary -log-study "Physics:45:Conservation laws"

# Import grades (including fractional weights and draft flags) from CSV
./ediary -import-csv grades.csv

# Print a terminal summary including 30-day drift alerts and draft forecasts
./ediary -quarter 2 -include-drafts -summary

# Export schedule, exams, and homework deadlines to Apple/Google Calendar
./ediary -export schedule.ics

# Export a Markdown report (Q1–Q4 matrix, drift/anomalies, formulas), back up, or restore
./ediary -export analytics_report.md
./ediary -backup
./ediary -restore .ediary_backups/diary_2026-12-18_21-00-00.db
```

## Controls

### Global

| Key / Mouse                               | Action                                                                            |
| ----------------------------------------- | --------------------------------------------------------------------------------- |
| `1`–`8` / `Tab` / `Shift+Tab` / Click tab | Switch tabs                                                                       |
| `↑` `↓` / `j` `k` / Mouse wheel           | Navigate and scroll lists                                                         |
| `[` / `]` / Click quarter badge           | Cycle quarter filter (All, Q1–Q4)                                                 |
| `P` / Click `Drafts ON` badge             | Toggle draft/forecast grade inclusion in live stats                               |
| `/` / `Esc` / Click filter badge          | Search across subjects and descriptions / clear filter                            |
| `a` / `r` / `d`                           | Add / edit / delete selected item                                                 |
| `c`                                       | Open Quarter Calculator (What-If & End-of-Quarter Scenarios)                      |
| `n` / `R`                                 | Edit subject note & goal / rename subject across all sections                     |
| `u` / `Ctrl+R`                            | Undo / Redo (up to 50 steps)                                                      |
| `L` / Click `EN`/`RU` badge               | Switch language (`EN` ↔ `RU`)                                                     |
| `t`                                       | Cycle theme (`auto` / `light` / `dark`)                                           |
| `b` / `B`                                 | Create instant backup / open interactive backup manager                           |
| `e` / `i`                                 | Export (`.json`, `.md`, `.csv`, `.ics`) / Import (`.json` diary or `.csv` grades) |
| `?` / `q`                                 | Toggle help overlay / Quit                                                        |

### Context-Specific

| Context                    | Key / Mouse                          | Action                                                                  |
| -------------------------- | ------------------------------------ | ----------------------------------------------------------------------- |
| **Grades**                 | `s`                                  | Cycle sort order (date, subject, grade, weight)                         |
| **Grades**                 | `D` / Right-click                    | Toggle selected grade between official and draft (`[~]`)                |
| **Homework**               | `Space` / Click `[ ]`                | Toggle completed                                                        |
| **Homework**               | `p` / Right-click                    | Toggle priority (`!`)                                                   |
| **Homework**               | `f` / `X`                            | Hide completed / clear all completed tasks                              |
| **Exams**                  | `Space` / Click `[ ]` / `f`          | Toggle prepared / hide or show past exams                               |
| **Stats**                  | `v`                                  | Toggle between Q1–Q4 Annual Matrix and Targets + Weekly Chart           |
| **Stats**                  | `Enter` / Double-click / Right-click | Open calculator for selected subject                                    |
| **Stats**                  | `g` / `m`                            | Toggle chart scope (subject / all) and mode (cumulative / weekly)       |
| **Focus**                  | `Space` / `Enter`                    | Start or pause the Pomodoro timer                                       |
| **Focus**                  | `←` `→` / `p` / `g` / `s` / `x`      | Pick subject / cycle preset / toggle heatmap scope / skip phase / reset |
| **Focus**                  | `a` / `d` / Click header timer       | Log manual session / delete selected session / jump to Focus tab        |
| **Schedule**               | `←` `→` / Click day / `0`            | Switch weekday / jump to today                                          |
| **Calculator**             | `Tab` / `←` `→` / `w`                | Switch What-If ↔ Scenarios / change subject / cycle weight (`0.5`–`3`)  |
| **Calculator (What-If)**   | `2`–`5` / `A` / `Backspace` / `x`    | Add simulated grade / commit to diary / pop / reset                     |
| **Calculator (Scenarios)** | `-` / `+`                            | Adjust remaining graded works (`1`–`20`)                                |
| **Backups**                | `↑` `↓` / `Enter` / `b`              | Select snapshot / restore (undoable) / create new backup                |
| **Modals**                 | `→` / `Ctrl+E` / `Ctrl+S`            | Autocomplete subject name / save form                                   |

## Project Structure

```text
ediary/
├── .github/workflows/
│   ├── ci.yml                   # Format check, go vet, -race tests, cross-OS build
│   └── release.yml              # Tagged v* cross-compilation & GitHub Release publishing
├── cmd/
│   └── ediary/
│       └── main.go              # CLI flags (-include-drafts, -quick-grade, etc.) & entry point
└── internal/
    ├── domain/
    │   ├── models.go            # Entities, fractional weight helpers, draft grade support
    │   ├── stats.go             # Quarter math, scenario solver, 30d drift, anomalies, heatmap
    │   ├── history.go           # Snapshot-based Undo/Redo stack
    │   └── stats_test.go        # Unit tests for fractional math, scenarios, drift & heatmap
    ├── i18n/
    │   └── i18n.go              # English (default) & Russian translation catalogs
    ├── storage/
    │   ├── store.go             # Store interface, auto-migration, backup listing & restore
    │   ├── sqlite_store.go      # Pure-Go SQLite backend (WAL, schema migration, VACUUM INTO)
    │   ├── json_store.go        # Atomic JSON backend and schema-validated import
    │   ├── csv_import.go        # Flexible CSV grade importer (BOM, ,/;, decimals, drafts)
    │   ├── report.go            # JSON, Markdown (with formulas & drift), CSV, ICS & CLI summary
    │   └── sqlite_store_test.go # Persistence, pre-v2.6 migration, CSV, MD & ICS tests
    └── tui/
        ├── app.go               # Root Bubble Tea v2 model, draft preview, calculator & mouse
        ├── views.go             # Dashboard (drift alerts), Grades, Stats/Matrix, Scenarios
        ├── focus.go             # Pomodoro timer, 12-week activity heatmap, and Focus tab
        ├── modals.go            # Input modals (fractional weights, draft), backups, help
        ├── chart.go             # Multi-row weekly average bar chart (draft-aware)
        ├── theme.go             # Lip Gloss v2 adaptive, light, and dark palettes + heatmap scale
        └── app_test.go          # Bubble Tea v2 TUI, drafts, scenarios, matrix & Pomodoro tests
```

## Development

```bash
go mod tidy
gofmt -w .
go vet ./...
go test -v -race ./...
```

## License

MIT
