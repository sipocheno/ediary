# ediary

[![CI](https://github.com/sipocheno/ediary/actions/workflows/ci.yml/badge.svg)](https://github.com/sipocheno/ediary/actions/workflows/ci.yml)

A fast, keyboard- and mouse-driven terminal academic diary with a built-in local Telegram bot, written in pure Go. Powered by [Bubble Tea v2](https://charm.land/bubbletea/v2), [Bubbles v2](https://charm.land/bubbles/v2), [Lip Gloss v2](https://charm.land/lipgloss/v2), pure-Go SQLite ([`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), `CGO_ENABLED=0`), and the Go standard library (`net/http` for Telegram Bot API, `archive/zip` for 5-file bundle exports).

> Looking for a complete step-by-step Russian manual? See [`USER_GUIDE.md`](USER_GUIDE.md).

## What's New in v4.4.0

- **Local Personal Telegram Bot (`ediary -bot`):** Zero-dependency Telegram Bot API client (`net/http` + `encoding/json` + `context`) with long polling, exponential backoff, `429 Retry-After` handling, single-message inline menus, interactive wizards (grades adaptive to all 5 scales, schedule/lesson editor, homework & subtasks, exams, stats & subject cards, remarks/attendance), slash commands, and scheduled morning/evening/pre-lesson reminders.
- **One-Time Account Pairing & Privacy:** Cryptographically random 6-digit `/pair XXX-XXX` code (`crypto/rand`, 10-minute TTL, 5-attempt lockout, constant-time comparison). Tokens are read from `EDIARY_TG_TOKEN` or `~/.config/ediary/config.json` (with `0600` permission checks on Unix) and are **never** written into `diary.db`. Unauthorized Telegram users are silently ignored.
- **Bidirectional Live Sync (Telegram ↔ TUI ↔ CLI):** SQLite schema **`v10`** (`PRAGMA user_version = 10`) runs in WAL mode with `BEGIN IMMEDIATE` write transactions + busy retries and `PRAGMA data_version` polling. Changes made in Telegram or CLI appear automatically in an open TUI within 2 seconds (safely deferring reloads while a modal form is open), and TUI edits are immediately visible in Telegram.
- **Unified Quick-Command Engine (`internal/quickcmd`):** A single shared parser and executor for `add`, `hw`, `exam`, `lesson`, `rem`, `att`, and `study` powers the TUI Command Palette, CLI flags, and Telegram slash commands in both English and Russian.
- **Bell Lesson Numbers Everywhere:** `LiveLessonStatus` now resolves the active and upcoming lesson number from `BellSchedule` (`Lesson 1: Mathematics until 09:15 (25 min left)`), displayed on the Dashboard, header bar, terminal window title, CLI `-summary`, and Telegram `/now`.
- **Autostart Daemon Generators:** `-bot-service launchd` (macOS LaunchAgent `.plist`) and `-bot-service systemd` (Linux user `.service`) generate ready-to-use service files with resolved binary and database paths.

## Features

### Academic Analytics & Grading

- **5 Grading Scales (`S`):** `5` (`1–5`), `10` (`1–10`), `12` (`1–12`), `100` (`0–100%`), and `gpa4` (`4.0 GPA / ECTS`: `F/D/C/B/A`), evaluated in exact 64-bit integer hundredths across averages, goals, What-If simulations, Scenarios, dynamic Y-axis weekly charts, sparklines, distributions, drift/anomaly detection, CSV import, HTML/SVG/Markdown reports, and Telegram keyboards.
- **Per-Year Academic Configuration (`Y`):** Grading scale, period mode (**Quarters 4**, **Trimesters 3**, **Semesters 2**), rounding thresholds, custom period weights, and subject notes/goals/credits are isolated per academic year. Switching scales or modes is strictly non-destructive. Supports adding, renaming (`r`), deleting (`d`), and promoting the current operational year (`m`).
- **Period Snapshots Archive (`Z` / `-freeze-period`):** Freeze closed periods into immutable snapshots preserving their original scale and thresholds so retroactive edits never alter historical finals.
- **Credit-Weighted GPA & Global GPA Planner (`G`):** Assign ECTS/credits per subject (`n`), view Credit GPA with subject coverage across Dashboard, Stats, Annual Matrix, and reports, and simulate multi-subject GPA lift (`+1×Top`, solo marks needed, and greedy fastest path to target GPA).
- **Subject Card (`I` / `Enter` on grade):** Full single-subject drill-down with `←`/`→` switching across subjects, recent grades, remarks, attendance, active homework, upcoming exams, focus totals, and quick-add shortcuts (`a`, `H`, `M`, `n`, `c`, `F`, `y`).
- **Period Calculator & Scenarios Solver (`c`):** What-If simulator (`1`–`4` quick marks, weight presets `w`/`W`, safety margins, apply to diary `A`) and End-of-Period Scenarios (`Tab`, `-`/`+` remaining works).
- **30-Day Drift, Outlier Detection & Categories:** Detects 30-day average drops and high-impact outlier marks; breaks down grades by `hw`, `classwork`, `quiz`, `test`, and `exam` with configurable auto-weights; supports Draft/Forecast grades (`D`, `P`, `-include-drafts`).
- **Isolated Remarks (`M`) & Attendance (`A`):** Teacher remarks (`!`) and absences/tardiness (`absent`, `excused`, `sick`, `late`) are stored in dedicated SQLite tables scoped per year and never pollute grade averages.

### Planning, Schedule, Focus & Notifications

- **Bell Schedule (`g` in Schedule) & Live Lesson Timer:** Configure exact lesson start/end slots (`bell_schedule`) and fallback duration (`15–180` min) for exact `.ics` end times and a real-time class/break/upcoming countdown with lesson numbers.
- **Bi-Weekly Schedule, Free Windows & Conflict Detection:** Filter by week parity (`w`: All/Odd/Even), cycle individual lesson parity (`p`), copy an entire day (`C`), view free windows (`>= 25 min`), and catch overlapping schedule conflicts automatically.
- **Homework Subtasks (`s`) & Recurrence:** Interactive checklists (add `a`, edit `r`, reorder `K`/`J`, toggle `Space`, delete `d`, searchable) plus recurring tasks (`weekly`, `biweekly`, `weekdays`) that atomically spawn the next due date with reset subtasks (single-step Undo).
- **Monthly Calendar (`K`) & Overload Detection:** Interactive Monday–Sunday grid showing exams, homework, remarks, attendance, focus minutes, and overloaded days (`>= 2` exams or `>= 3` combined tasks).
- **Interactive Dashboard & Smart Priority Queue ("Do Next"):** Navigate and act on top-ranked homework/exams, at-risk subjects, and today's lessons directly from Overview (`↑`/`↓`, `Enter`, `Space`, `F`).
- **Persistent Drift-Free Pomodoro (`6. Focus`):** Persists running or paused timers inside SQLite (`active_timer_json`) across restarts, auto-logs blocks that finish while closed, links sessions to HW/Exams (`f`/`F`), tracks daily/weekly focus goals, renders a clickable 12-week heatmap (`g`), supports editing logged sessions (`r`), and fires zero-dependency OS notifications (`osascript` / `notify-send` / WinRT Toast, toggle `N`).

### TUI Ergonomics, Data Integrity & Formats

- **Multi-Select Bulk Actions (`v` / `V`):** Select rows in Grades, Homework, and Exams for bulk delete (`d`), bulk draft toggle (`D`), bulk period move (`>`), bulk complete (`Space`), or bulk prepared (`Space`).
- **Fuzzy Command Palette & Quick-Add (`:` / `Ctrl+P`):** Subsequence fuzzy search across tabs, commands, filters, subjects, homework, and exams, plus one-line commands:
  - `add "Computer Science" 5 x2 @test Unit test` (or `add Physics ! Forgot lab notebook`)
  - `hw Mathematics +3d ! @weekly Solve problems #12-18`
  - `exam Physics +5d @Exam room:212 Mechanics midterm`
  - `lesson wed 10:25 "Computer Science" odd 401`
  - `rem Physics Bring signed notebook`
  - `att Physics sick 2 Medical note`
  - `study Mathematics 45 Integrals`
- **Portal CSV (UTF-8 / CP1251) & iCalendar (`.ics`) Import with Diff Preview (`i`):** Auto-detects **Dnevnik.ru**, **MESH (МЭШ)**, **ElJur (ЭлЖур)**, **NetCity (Сетевой Город)**, **Google Sheets**, and **ediary** CSV/TSV files (including Windows-1251 encoding and Excel `sep=;` directives) with count-based deduplication; round-trips `.ics` schedules, inferred bell slots, exams, and homework with subtasks.
- **Multi-Format Atomic Export (`e` / `-export`):** Exports to `.json`, `.md`, `.html` (zero-JS standalone report with inline SVG charts), `.csv` (UTF-8 BOM), `.ics` (RFC 5545 folded to 75 octets), and `.zip` (complete 5-file archive). Native OS clipboard yank (`y`) with OSC 52 fallback.
- **8 Built-in Themes + Custom `themes.json` (`t`) & Bilingual EN/RU (`L`):** `auto`, `light` (Gruvbox Light), `dark`, `gruvbox-dark`, `catppuccin-latte`, `catppuccin-mocha`, `nord`, `tokyo-night`, plus custom hex palettes in `~/.config/ediary/themes.json`.
- **Onboarding Wizard, Corrupted-DB Recovery & Backups:** 3-step Demo vs. Clean setup wizard on first launch; interactive read-only backup validation and quarantine recovery if SQLite fails `PRAGMA quick_check(1)`; instant `VACUUM INTO` backups (`b`/`B`) and Undo History Log with diff preview (`U`).

## Requirements

- Go **1.27+** (pure Go build with `CGO_ENABLED=0`; no C compiler required)

## Installation

### Build from Source

```bash
git clone [https://github.com/sipocheno/ediary.git](https://github.com/sipocheno/ediary.git)
cd ediary
make build
# Binary is created at ./bin/ediary
```

Or install directly into `$GOPATH/bin`:

```bash
make install
```

### Prebuilt Release Binaries

Download static archives for `linux`, `darwin` (macOS), and `windows` (`amd64` / `arm64`) with SHA-256 checksums and SLSA provenance attestations from the GitHub Releases page.

## Quick Start

### 1. Launch Interactive TUI

```bash
./bin/ediary
```

On first launch, the 3-step onboarding wizard lets you load a localized demo diary or initialize a clean personal database with your preferred grading scale, period mode, weight profile, language, and owner name.

### 2. Run the Local Telegram Bot (`-bot`)

1. Create a bot via [@BotFather](https://t.me/BotFather) and copy the bot token.
2. Provide the token via environment variable (recommended) or `~/.config/ediary/config.json`:

```bash
export EDIARY_TG_TOKEN="123456789:YOUR_BOT_TOKEN"
./bin/ediary -file ~/diary.db -bot
```

3. On first start, `ediary` prints a one-time 6-digit pairing code valid for 10 minutes:

```text
ediary bot @your_ediary_bot is ready.
Send this command to the bot within 10 minutes to link your Telegram account:
  /pair 849-201
```

4. Send `/pair 849-201` to your bot in Telegram. Your account is linked in SQLite (`bot_users`), the code is burned immediately, and the interactive inline menu opens.
5. Keep `ediary` TUI open in another terminal against the same `diary.db` — edits synchronize automatically in both directions.

### 3. Optional Autostart Daemon (`launchd` / `systemd`)

**macOS (`launchd`):**

```bash
./bin/ediary -file ~/diary.db -bot-service launchd > ~/Library/LaunchAgents/com.ediary.bot.plist
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.ediary.bot.plist
```

**Linux (`systemd --user`):**

```bash
mkdir -p ~/.config/systemd/user
./bin/ediary -file ~/diary.db -bot-service systemd > ~/.config/systemd/user/ediary-bot.service
systemctl --user daemon-reload
systemctl --user enable --now ediary-bot.service
```

## Configuration

### User Config (`~/.config/ediary/config.json`)

All fields are optional and fall back to safe defaults:

```json
{
  "default_db": "diary.db",
  "pomodoro_presets": [
    { "work": 25, "break": 5 },
    { "work": 50, "break": 10 },
    { "work": 15, "break": 3 }
  ],
  "attendance_warn_threshold": 3,
  "category_weights": {
    "hw": 0.5,
    "classwork": 1.0,
    "quiz": 1.5,
    "test": 2.0,
    "exam": 3.0
  },
  "focus_goal_daily_min": 60,
  "focus_goal_weekly_min": 300,
  "telegram": {
    "token": "",
    "api_base_url": "[https://api.telegram.org](https://api.telegram.org)",
    "proxy_url": "",
    "allowed_user_ids": [],
    "poll_timeout_sec": 30,
    "reminders": {
      "enabled": true,
      "morning_time": "07:30",
      "evening_time": "19:30",
      "before_lesson_min": 0
    }
  }
}
```

**Token security rules:**

- Priority: `EDIARY_TG_TOKEN` environment variable > `telegram.token` in `config.json`.
- The token is **never** saved inside `diary.db` so backups and exports cannot leak credentials.
- If `telegram.token` is stored in `config.json` on Unix with permissions wider than `0600`, `ediary` warns on `stderr` to run `chmod 600 ~/.config/ediary/config.json`.
- `proxy_url` accepts `http://`, `https://`, or `socks5://` (falls back to standard `HTTP_PROXY`/`HTTPS_PROXY` environment variables when empty).

### Custom Themes (`~/.config/ediary/themes.json`)

Define additional color schemes (array of theme objects or `{"themes": [...]}`):

```json
[
  {
    "name": "solarized-light",
    "dark": false,
    "accent_bg": "#268BD2",
    "accent_fg": "#FDF6E3",
    "tab_active_bg": "#2AA198",
    "border": "#93A1A1",
    "green": "#859900",
    "blue": "#268BD2",
    "amber": "#B58900",
    "red": "#DC322F"
  }
]
```

## CLI Flags

| Flag               | Default            | Description                                                                                                  |
| ------------------ | ------------------ | ------------------------------------------------------------------------------------------------------------ |
| `-file`            | `diary.db`         | Storage path (`.db`/`.sqlite`/`.sqlite3` for SQLite v10, `.json` for JSON; supports `~/...`)                 |
| `-lang`            | `""` (`en` new DB) | Session UI/report language override (`en` or `ru`) without mutating stored preference                        |
| `-year`            | `""`               | Target academic year (e.g. `2026/2027`) without permanently altering stored active year                      |
| `-period`          | `0`                | Period filter for CLI export/summary/quick-grade/log-attendance (`0` = all / auto)                           |
| `-freeze-period`   | `0`                | Freeze a closed period (`1`–`N`) into an immutable archive snapshot and exit                                 |
| `-summary`         | `false`            | Print academic, live lesson, attendance, conflict/overload, smart queue & focus summary (read-only)          |
| `-format`          | `text`             | Output format for `-summary`: `text` or `json` (for tmux, SketchyBar, Waybar, Starship)                      |
| `-export`          | `""`               | Headless read-only export to `.json`, `.md`, `.html`, `.csv`, `.ics`, or `.zip` (5-file bundle)              |
| `-import-csv`      | `""`               | Append grades and remarks (`!`) from portal CSV/TSV (UTF-8 / Windows-1251) without launching TUI             |
| `-import-ics`      | `""`               | Import recurring lessons, bells, exams, and homework from an `.ics` file without launching TUI               |
| `-skip-duplicates` | `true`             | Skip duplicate rows against target-year records during `-import-csv`                                         |
| `-include-drafts`  | `false`            | Include draft/forecast grades in statistics, summary, export, and TUI                                        |
| `-no-notify`       | `false`            | Disable OS desktop notifications for the Pomodoro timer in this session                                      |
| `-quick-grade`     | `""`               | Log grade/remark: `"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]"` or `"Subject:!:Text"`                  |
| `-add-hw`          | `""`               | Add homework: `"Subject:[DueDate\|+Nd\|today\|tomorrow]:[! ][@weekly\|@biweekly\|@weekdays ]Task"`           |
| `-add-exam`        | `""`               | Add exam/test: `"Subject:[Date\|+Nd\|today\|tomorrow]:[Kind]:[room:Room ]Title"`                             |
| `-log-study`       | `""`               | Log a focus session: `"Subject:Minutes[:Notes]"`                                                             |
| `-log-attendance`  | `""`               | Log an absence/tardiness: `"Subject:Kind[:Lessons[:Reason]]"` (`absent`/`excused`/`sick`/`late`)             |
| `-backup`          | `false`            | Create a timestamped backup in `.ediary_backups/` and exit                                                   |
| `-restore`         | `""`               | Restore diary from a `.db` or `.json` backup snapshot (creates safety backup / quarantines corrupt DB first) |
| `-bot`             | `false`            | Run local personal Telegram bot daemon in foreground (strictly requires SQLite `.db`/`.sqlite`)              |
| `-bot-pair`        | `false`            | With `-bot`, force generating a new one-time `/pair` code even if an account is already linked               |
| `-bot-unpair`      | `false`            | Clear all paired Telegram accounts (`bot_users`) in SQLite database and exit                                 |
| `-bot-service`     | `""`               | Print autostart service config for `launchd` (macOS) or `systemd` (Linux) and exit                           |
| `-completion`      | `""`               | Print shell completion script for `bash`, `zsh`, or `fish` and exit                                          |
| `-version`         | `false`            | Print application version (`ediary v4.4.0`) and exit                                                         |

> Read-only commands (`-summary`, `-export`) and `-backup` never create or overwrite a missing database file.

## Keyboard Shortcuts Overview

Press `?` inside the TUI at any time for the scrollable shortcut sheet, or consult [`USER_GUIDE.md`](USER_GUIDE.md) for every context-specific keybinding.

| Key                         | Action                                                                   |
| --------------------------- | ------------------------------------------------------------------------ |
| `:` or `Ctrl+P`             | Fuzzy Command Palette & one-line Quick-Add                               |
| `1`–`8`, `Tab`, `←`/`→`     | Switch tabs (auto-compacts below 80 columns)                             |
| `[` / `]`                   | Cycle period filter (`All`, `1..N`)                                      |
| `I` / `G` / `c`             | Subject Card / Global GPA Planner / Period Calculator & Scenarios        |
| `Y` / `Z` / `S` / `W`       | Academic Years / Period Snapshots / Grading Scale / Weight Presets       |
| `K` / `A` / `M`             | Monthly Calendar / Attendance Tracker / Remarks (`!`) window             |
| `a` / `r` / `d`             | Add / Edit / Delete item                                                 |
| `v` / `V`                   | Multi-select rows / Select all (Grades, HW, Exams)                       |
| `u` / `Ctrl+R` / `U`        | Undo / Redo / Undo History Log with Diff Preview                         |
| `e` / `i` / `y`             | Export / Import (Diff Preview) / Copy (yank) to clipboard                |
| `t` / `L` / `N` / `b` / `B` | Cycle theme / Switch EN↔RU / Toggle OS alerts / Backup / Restore backups |

## Project Structure

```text
ediary/
├── .github/workflows/
│   ├── ci.yml                   # gofmt, go mod verify, vet, staticcheck, govulncheck, -race & CGO=0 tests, smoke
│   └── release.yml              # Tagged v* cross-compilation (6 targets), SHA-256 checksums, SLSA attestations
├── cmd/ediary/
│   ├── cli.go                   # Testable CLI runner, bot daemon launcher, service & completion generators
│   ├── main.go                  # Thin entrypoint
│   └── main_test.go             # CLI integration, bot flags, restore & completion tests
└── internal/
    ├── bot/
    │   ├── auth.go              # Allowed IDs + SQLite bot_users, one-time /pair (crypto/rand, TTL, lockout)
    │   ├── bot.go               # Long-polling loop, synced withDiary mutex, graceful shutdown
    │   ├── client.go            # Zero-dependency Telegram Bot API HTTP client (backoff, 429, HTML truncation)
    │   ├── commands.go          # Slash commands (/start, /menu, /now, /today, /add, /hw, /exam, /lesson, etc.)
    │   ├── handlers.go          # Inline callback router & multi-step text input FSM handlers
    │   ├── menu.go              # Single-message HTML screens & adaptive inline keyboards (<= 64B callback_data)
    │   ├── scheduler.go         # Idempotent morning/evening digests & pre-lesson alerts
    │   ├── session.go           # Per-chat TTL FSM state store (15 min auto-pruning)
    │   ├── types.go             # Telegram Bot API DTOs & APIError helpers
    │   └── bot_test.go          # End-to-end httptest.NewServer unit & integration tests
    ├── clipboard/               # Zero-CGO native OS clipboard (pbcopy, wl-copy, xclip, xsel, powershell, clip)
    ├── config/                  # ~/.config/ediary/config.json loader, validation, token priority & 0600 checks
    ├── domain/
    │   ├── history.go           # Labeled Undo/Redo stack & semantic DiffDiaries
    │   ├── models.go            # Schema v10 aggregate, YearConfig, BellSchedule, Subtasks, non-destructive Normalize
    │   ├── scales.go            # 5 grading scales, TierSpec, exact integer-hundredths math
    │   ├── stats.go             # Dashboard, LiveLessonStatus (with lesson numbers), CreditGPA, GlobalGPAPlan, SmartQueue
    │   └── stats_test.go        # Domain tests & 2,000-grade performance benchmarks
    ├── i18n/                    # Sectioned EN/RU catalogs + reflection completeness & fmt-verb parity test
    ├── notify/                  # Zero-dependency macOS / Linux / Windows desktop alerts
    ├── quickcmd/                # Unified quick-command & CLI parser/executor shared by TUI, CLI, and Bot
    ├── storage/
    │   ├── csv_import.go        # Portal CSV auto-detection, UTF-8/CP1251 decoding, count-based deduplication
    │   ├── html_report.go       # Standalone zero-JS HTML report with inline SVG charts
    │   ├── ics_import.go        # RFC 5545 .ics parser & bell schedule inference
    │   ├── json_store.go        # Atomic JSON backend (read-write & read-only)
    │   ├── report.go            # Atomic export (.json/.md/.html/.csv/.ics/.zip) & CLI text/JSON summary
    │   ├── sqlite_store.go      # Pure-Go SQLite v10 (WAL, BEGIN IMMEDIATE + retry, DataVersion, BotStore, syncTableTx)
    │   ├── store.go             # Store & BotStore interfaces, OpenReadOnly, Backup validation & Quarantine
    │   └── sqlite_store_test.go # Schema v10, concurrent two-store (-race), WAL read-only, CSV/ICS/ZIP tests
    └── tui/
        ├── app.go               # Root Bubble Tea v2 model, 2s live syncTickMsg, mouse hit-testing & overlay router
        ├── attendance.go        # Attendance & Absences overlay (A)
        ├── bells.go             # Bell Schedule editor overlay (g in Schedule)
        ├── cache.go             # Thread-safe memoization cache invalidated on stamp/external sync
        ├── calculator.go        # What-If & End-of-Period Scenarios overlay (c)
        ├── calendar.go          # Clickable Monthly Calendar overlay (K)
        ├── chart.go             # Scale-aware dynamic Y-axis weekly bar chart
        ├── focus.go             # Persistent drift-free Pomodoro timer, linked targets & 12-week heatmap
        ├── forms.go             # Declarative field-ID forms with cycling subject & filesystem Tab-completion
        ├── gpa_planner.go       # Global GPA Planner overlay (G)
        ├── history_view.go      # Undo History Log with diff preview (U)
        ├── overlay.go           # Unified overlay interface, Help & Backups manager
        ├── overlays.go          # Remarks (!), Import Diff Preview & Period Snapshots Archive
        ├── palette.go           # Subsequence fuzzy Command Palette + quickcmd integration (: / Ctrl+P)
        ├── startup.go           # 3-step Onboarding Wizard & Corrupted-DB Recovery screen
        ├── subject_card.go      # Full Subject Card overlay (I)
        ├── subtasks.go          # Homework Subtasks checklist overlay (s in HW)
        ├── theme.go             # ThemeRegistry (8 built-in + custom themes.json)
        ├── views.go             # All 8 main tab views (responsive wide/compact layouts)
        ├── years.go             # Academic Years & Period Mode overlay (Y)
        ├── app_test.go          # TUI interaction & external live-sync tests
        └── golden_test.go       # Deterministic layout & coordinate alignment golden tests (112×40 / 72×30 / 50×34)
```

## Development & Benchmarks

```bash
gofmt -w .
make check                       # fmt-check, go vet, go test -race, CLI smoke test
make lint                        # staticcheck + govulncheck
CGO_ENABLED=0 go test -count=1 ./...
go test ./internal/tui -update   # refresh golden snapshots after intentional layout changes
make bench                       # run 2,000-grade domain benchmarks
make build-all                   # cross-compile 6 release archives into dist/
make context                     # bundle codebase into balanced ediary_part*.txt chunks
```

## License

MIT — see [`LICENSE`](LICENSE).
