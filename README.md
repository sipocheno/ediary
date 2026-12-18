# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary written in Go. Powered by [Bubble Tea v2](https://charm.land/bubbletea/v2), [Bubbles v2](https://charm.land/bubbles/v2), [Lip Gloss v2](https://charm.land/lipgloss/v2), and pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), zero CGO).

## Features

- **8 Interactive Views:** Daily Overview (responsive two-column dashboard), Grades, Homework, Tests & Exams, Statistics, Focus (Pomodoro), Weekly Schedule (Mon–Sat), and Settings.
- **Focus Timer (Pomodoro) & Study Analytics:** Built-in countdown timer with `25/5`, `50/10`, and `15/3` min presets, live countdown in the header badge and terminal window title, automatic session logging to SQLite/JSON upon completion, manual session logging (`a`), daily/weekly totals, consecutive-day study streaks, and per-subject time breakdowns.
- **Exact Quarter Calculator & What-If Simulator:** Computes how many `5`s, `4`s, or `3`s (with weight `×1`–`×3`) are needed to reach customizable rounding thresholds (`2.50 / 3.50 / 4.50` by default) and calculates your safety margin using exact integer-hundredths arithmetic. Preview hypothetical grades live and commit them directly to the diary with `A`.
- **Personal Subject Goals & Notes:** Attach a teacher name, personal quarter target grade (`3`–`5`), and study notes to any subject (`n`). Goals are tracked on both the Daily Overview and Statistics views.
- **Weekly Progression Chart:** Multi-row bar chart tracking average score dynamics by calendar week (toggle between selected subject / overall average and cumulative / weekly mode).
- **Exams & Deadlines Tracking:** Countdown timers for upcoming tests and exams, priority flags (`!`), overdue highlighting, and quick completion toggles.
- **iCalendar (`.ics`) & Multi-Format Export:** Atomically export reports to `.json`, `.md` (Markdown), `.csv` (UTF-8 with BOM for Excel/Numbers), or RFC 5545 `.ics` (recurring weekly lessons via `RRULE:FREQ=WEEKLY`, upcoming exams, and active homework deadlines with 1-day `VALARM` reminders for Apple Calendar and Google Calendar).
- **SQLite & JSON Storage + Backup Manager:** Uses SQLite in WAL mode by default (`diary.db`) with automatic schema migration and first-run migration from `diary_data.json`. Create consistent snapshots via `VACUUM INTO` (`b`) with automatic 5-backup rotation, and browse/restore snapshots from `.ediary_backups/` directly inside the TUI (`B`) or CLI (`-restore`).
- **Batch Subject Rename & Autocomplete:** Rename a subject across all sections at once (`R`) — grades, homework, exams, schedule, notes, and focus sessions — with full Undo/Redo support. Prefix autocomplete (`→` / `Ctrl+E`) prevents duplicate subject names in input modals.
- **Full Mouse, Keyboard & Theme Adaptation:** Click header badges (quarter, `EN`/`RU`, live focus timer, active filter), tabs, weekdays, checkboxes, and rows; scroll lists with the mouse wheel; automatic light/dark terminal background detection (`auto` / `light` / `dark`) and instant **English / Russian** switching (`L`).

## Requirements

- Go 1.24+ (pure Go, no C compiler / CGO required)

## Installation

```bash
git clone [https://github.com/](https://github.com/)sipocheno/ediary.git
cd ediary
go build -ldflags="-s -w" -o ediary ./cmd/ediary
```

Run the interactive TUI:

```bash
./ediary
```

On first launch, `ediary` creates `diary.db` pre-populated with sample data (grades, homework, exams, weekly schedule, subject goals, and focus sessions) so you can explore all 8 tabs right away.

## CLI Flags

| Flag           | Default                | Description                                                                         |
| -------------- | ---------------------- | ----------------------------------------------------------------------------------- |
| `-file`        | `diary.db`             | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite, `.json` for JSON)              |
| `-lang`        | `""` (`en` for new DB) | Override UI and report language (`en` or `ru`)                                      |
| `-summary`     | `false`                | Print a concise academic & focus summary to stdout without launching the TUI        |
| `-export`      | `""`                   | Headless export to `.json`, `.md`, `.csv`, or `.ics`                                |
| `-quarter`     | `0`                    | Quarter filter for `-export`, `-summary`, and `-quick-grade` (`0` = all / auto)     |
| `-quick-grade` | `""`                   | Log a grade directly from CLI: `"Subject:Value[:Weight[:Comment]]"`                 |
| `-log-study`   | `""`                   | Log a focus session directly from CLI: `"Subject:Minutes[:Notes]"`                  |
| `-backup`      | `false`                | Create a timestamped backup in `.ediary_backups/` and exit                          |
| `-restore`     | `""`                   | Restore diary from a `.db` or `.json` backup snapshot (saves a safety backup first) |
| `-version`     | `false`                | Print application version and exit                                                  |

### Examples

```bash
# Launch with Russian UI
./ediary -lang ru

# Use JSON file storage instead of SQLite
./ediary -file diary_data.json

# Log a grade or study session without opening the TUI
./ediary -quick-grade "Mathematics:5:2:Unit test"
./ediary -log-study "Physics:45:Conservation laws"

# Print a quick terminal summary for Quarter 2
./ediary -quarter 2 -summary

# Export schedule, exams, and homework deadlines to Apple/Google Calendar
./ediary -export schedule.ics

# Export a Markdown report, back up the database, or restore a snapshot
./ediary -quarter 2 -export report_q2.md
./ediary -backup
./ediary -restore .ediary_backups/diary_2026-12-18_21-00-00.db
```

## Controls

### Global

| Key / Mouse                               | Action                                                        |
| ----------------------------------------- | ------------------------------------------------------------- |
| `1`–`8` / `Tab` / `Shift+Tab` / Click tab | Switch tabs                                                   |
| `↑` `↓` / `j` `k` / Mouse wheel           | Navigate and scroll lists                                     |
| `[` / `]` / Click quarter badge           | Cycle quarter filter (All, Q1–Q4)                             |
| `/` / `Esc` / Click filter badge          | Search across subjects and descriptions / clear filter        |
| `a` / `r` / `d`                           | Add / edit / delete selected item                             |
| `c`                                       | Open Quarter Calculator & What-If Simulator                   |
| `n` / `R`                                 | Edit subject note & goal / rename subject across all sections |
| `u` / `Ctrl+R`                            | Undo / Redo (up to 50 steps)                                  |
| `L` / Click `EN`/`RU` badge               | Switch language (`EN` ↔ `RU`)                                 |
| `t`                                       | Cycle theme (`auto` / `light` / `dark`)                       |
| `b` / `B`                                 | Create instant backup / open interactive backup manager       |
| `e` / `i`                                 | Export (`.json`, `.md`, `.csv`, `.ics`) / Import from JSON    |
| `?` / `q`                                 | Toggle help overlay / Quit                                    |

### Context-Specific

| Context        | Key / Mouse                             | Action                                                                     |
| -------------- | --------------------------------------- | -------------------------------------------------------------------------- |
| **Grades**     | `s`                                     | Cycle sort order (date, subject, grade, weight)                            |
| **Homework**   | `Space` / Click `[ ]`                   | Toggle completed                                                           |
| **Homework**   | `p` / Right-click                       | Toggle priority (`!`)                                                      |
| **Homework**   | `f` / `X`                               | Hide completed / clear all completed tasks                                 |
| **Exams**      | `Space` / Click `[ ]` / `f`             | Toggle prepared / hide or show past exams                                  |
| **Stats**      | `Enter` / Double-click / Right-click    | Open calculator for selected subject                                       |
| **Stats**      | `g` / `m`                               | Toggle chart scope (subject / all) and mode (cumulative / weekly)          |
| **Focus**      | `Space` / `Enter`                       | Start or pause the Pomodoro timer                                          |
| **Focus**      | `←` `→` / `p` / `s` / `x`               | Pick subject / cycle preset (`25/5`, `50/10`, `15/3`) / skip phase / reset |
| **Focus**      | `a` / `d` / Click header timer          | Log manual session / delete selected session / jump to Focus tab           |
| **Schedule**   | `←` `→` / Click day / `0`               | Switch weekday / jump to today                                             |
| **Calculator** | `2`–`5` / `w` / `A` / `Backspace` / `x` | Add simulated grade / weight (`×1`–`×3`) / apply to diary / pop / reset    |
| **Backups**    | `↑` `↓` / `Enter` / `b`                 | Select snapshot / restore (undoable) / create new backup                   |
| **Modals**     | `→` / `Ctrl+E` / `Ctrl+S`               | Autocomplete subject name / save form                                      |

## Project Structure

```text
ediary/
├── .github/workflows/
│   ├── ci.yml                   # Format check, go vet, -race tests, cross-OS build
│   └── release.yml              # Tagged v* cross-compilation & GitHub Release publishing
├── cmd/
│   └── ediary/
│       └── main.go              # CLI flags and application entry point
└── internal/
    ├── domain/
    │   ├── models.go            # Entities (grades, HW, exams, schedule, notes, study sessions)
    │   ├── stats.go             # Quarter math, What-If simulator, weekly & study analytics
    │   ├── history.go           # Snapshot-based Undo/Redo stack
    │   └── stats_test.go        # Unit tests for domain & analytics logic
    ├── i18n/
    │   └── i18n.go              # English (default) & Russian translation catalogs
    ├── storage/
    │   ├── store.go             # Store interface, auto-migration, backup listing & restore
    │   ├── sqlite_store.go      # Pure-Go SQLite backend (WAL, schema migration, VACUUM INTO)
    │   ├── json_store.go        # Atomic JSON backend and schema-validated import
    │   ├── report.go            # JSON, Markdown, CSV, iCalendar (.ics) export & CLI summary
    │   └── sqlite_store_test.go # Persistence, backup/restore, and ICS export tests
    └── tui/
        ├── app.go               # Root Bubble Tea v2 model, navigation, mouse & header clicks
        ├── views.go             # Dashboard, Grades, HW, Exams, Stats, Schedule, Settings views
        ├── focus.go             # Pomodoro timer state, tick loop, and Focus tab rendering
        ├── modals.go            # Input modals, validation auto-focus, autocomplete, backups, help
        ├── chart.go             # Multi-row weekly average bar chart
        ├── theme.go             # Lip Gloss v2 adaptive, light, and dark palettes
        └── app_test.go          # Bubble Tea v2 TUI, mouse, Pomodoro, and restore tests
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
