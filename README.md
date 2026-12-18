# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary written in Go. Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), and pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), no CGO required).

## Features

- **7 Interactive Views:** Daily Overview (dashboard), Grades, Homework, Tests & Exams, Statistics, Weekly Schedule (Mon–Sat), and Settings.
- **Exact Quarter Calculator & What-If Simulator:** Computes how many `5`s, `4`s, or `3`s (with weight `×1`–`×3`) are needed to reach customizable rounding thresholds (`2.50 / 3.50 / 4.50` by default) and calculates your safety margin using exact integer-hundredths math. Try hypothetical grades live and watch the forecast and sparkline update in real time.
- **Weekly Progression Chart:** Multi-row bar chart tracking average score dynamics by calendar week (toggle between selected subject / overall average and cumulative / weekly mode).
- **Exams & Deadlines Tracking:** Countdown timers for upcoming tests and exams, priority flags (`!`), overdue highlighting, and quick completion toggles.
- **Subject Notes:** Attach teacher names and study notes to any subject.
- **SQLite & JSON Storage:** Uses SQLite in WAL mode by default (`diary.db`), with automatic migration from `diary_data.json` on first run and optional JSON backend (`-file diary_data.json`).
- **Rotating Backups:** Consistent SQLite snapshots via `VACUUM INTO` (or atomic JSON copies) stored in `.ediary_backups/` with automatic 5-backup rotation.
- **Multi-Format Export & Import:** Atomically export reports to `.json`, `.md` (Markdown), or `.csv` (UTF-8 with BOM for Excel/Numbers); import from raw or exported JSON files.
- **Full Mouse & Keyboard Support:** Click tabs, weekdays, checkboxes, and rows; scroll lists with the mouse wheel; autocomplete existing subject names in modals.
- **Undo / Redo & Customization:** 50-step Undo/Redo history, instant **English / Russian** UI switching (`L`), and `auto` / `light` / `dark` color themes (`t`).

## Requirements

- Go 1.22+ (no C compiler / CGO required)

## Installation

```bash
git clone https://github.com/sipocheno/ediary.git
cd ediary
go build -ldflags="-s -w" -o ediary ./cmd/ediary
```

Run the interactive TUI:

```bash
./ediary
```

On first launch, `ediary` creates `diary.db` pre-populated with sample data so you can explore all tabs right away.

## CLI Flags

| Flag       | Default    | Description                                                               |
| ---------- | ---------- | ------------------------------------------------------------------------- |
| `-file`    | `diary.db` | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite, `.json` for JSON)    |
| `-lang`    | `en`       | Override UI and report language (`en` or `ru`)                            |
| `-summary` | `false`    | Print a concise academic summary to stdout without launching the TUI      |
| `-export`  | `""`       | Headless export to `.json`, `.md`, or `.csv`                              |
| `-quarter` | `0`        | Quarter filter for `-export` and `-summary` (`0` = all quarters, `1`–`4`) |
| `-backup`  | `false`    | Create a timestamped backup in `.ediary_backups/` and exit                |
| `-version` | `false`    | Print application version and exit                                        |

### Examples

```bash
# Launch with Russian UI
./ediary -lang ru

# Use JSON file storage instead of SQLite
./ediary -file diary_data.json

# Print a quick terminal summary for Quarter 2
./ediary -quarter 2 -summary

# Export a Quarter 2 Markdown report and create a database backup
./ediary -quarter 2 -export report_q2.md
./ediary -backup
```

## Controls

### Global

| Key / Mouse                               | Action                                                 |
| ----------------------------------------- | ------------------------------------------------------ |
| `1`–`7` / `Tab` / `Shift+Tab` / Click tab | Switch tabs                                            |
| `↑` `↓` / `j` `k` / Mouse wheel           | Navigate and scroll lists                              |
| `[` / `]`                                 | Cycle quarter filter (All, Q1–Q4)                      |
| `/` / `Esc`                               | Search across subjects and descriptions / clear filter |
| `a` / `r` / `d`                           | Add / edit / delete selected item                      |
| `c`                                       | Open Quarter Calculator & What-If Simulator            |
| `n`                                       | Add or edit teacher/notes for the selected subject     |
| `u` / `Ctrl+R`                            | Undo / Redo (up to 50 steps)                           |
| `L`                                       | Switch language (`EN` ↔ `RU`)                          |
| `t`                                       | Cycle theme (`auto` / `light` / `dark`)                |
| `b`                                       | Create a rotating backup                               |
| `e` / `i`                                 | Export (`.json`, `.md`, `.csv`) / Import from JSON     |
| `?` / `q`                                 | Toggle help overlay / Quit                             |

### Context-Specific

| Context        | Key / Mouse                          | Action                                                            |
| -------------- | ------------------------------------ | ----------------------------------------------------------------- |
| **Grades**     | `s`                                  | Cycle sort order (date, subject, grade, weight)                   |
| **Homework**   | `Space` / Click `[ ]`                | Toggle completed                                                  |
| **Homework**   | `p` / Right-click                    | Toggle priority (`!`)                                             |
| **Homework**   | `f` / `X`                            | Hide completed / clear all completed tasks                        |
| **Exams**      | `Space` / Click `[ ]` / `f`          | Toggle prepared / hide or show past exams                         |
| **Stats**      | `Enter` / Double-click / Right-click | Open calculator for selected subject                              |
| **Stats**      | `g` / `m`                            | Toggle chart scope (subject / all) and mode (cumulative / weekly) |
| **Schedule**   | `←` `→` / Click day / `0`            | Switch weekday / jump to today                                    |
| **Calculator** | `2`–`5` / `w` / `Backspace` / `x`    | Add simulated grade / cycle weight (`×1`–`×3`) / pop / reset      |
| **Modals**     | `→` / `Ctrl+E` / `Ctrl+S`            | Autocomplete subject name / save form                             |

## Project Structure

```text
ediary/
├── cmd/
│   └── ediary/
│       └── main.go              # CLI flags and application entry point
└── internal/
    ├── domain/
    │   ├── models.go            # Core entities, filtering, sorting, settings
    │   ├── stats.go             # Quarter math, What-If simulator, weekly aggregation
    │   ├── history.go           # Snapshot-based Undo/Redo stack
    │   └── stats_test.go        # Unit tests for domain logic
    ├── i18n/
    │   └── i18n.go              # English & Russian translation catalogs
    ├── storage/
    │   ├── store.go             # Store interface, auto-migration, backup rotation
    │   ├── sqlite_store.go      # Pure-Go SQLite backend (WAL + VACUUM INTO)
    │   ├── json_store.go        # Atomic JSON backend and schema-validated import
    │   ├── report.go            # JSON, Markdown, CSV export and CLI summary
    │   └── sqlite_store_test.go # Persistence and backup integration tests
    └── tui/
        ├── app.go               # Root Bubble Tea model, navigation, mouse handling
        ├── views.go             # Tab views and calculator rendering
        ├── modals.go            # Input modals, validation, autocomplete, help
        ├── chart.go             # Multi-row weekly average bar chart
        └── theme.go             # Adaptive, light, and dark Lip Gloss palettes
```

## Development

```bash
go mod tidy
go vet ./...
go test -v ./...
```

## License

MIT
