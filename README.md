# ediary v5.0.0

**ediary** is a fast, local-first academic diary and study planner written in **pure Go** (`CGO_ENABLED=0`). It combines a full-featured Bubble Tea v2 terminal UI, a scriptable headless CLI, a local Telegram Bot v2, and an embedded localhost Web Dashboard & JSON REST API — all backed by a single SQLite WAL database (`schema v12`) or human-readable JSON file.

> No cloud accounts, no telemetry, no CGO toolchain required. Your grades, schedule, tasks, and focus logs stay on your machine.

---

## Key Features

### Academic Tracking & Exact Grading Math

- **Exact 64-bit Hundredths Arithmetic:** Grades are stored in integer hundredths (`Value100`) to eliminate floating-point rounding drift.
- **Fractional & `+/-` Marks:** Full support for `4.5`, `4+`, `5-`, `A-`, `B+`, `87.5%`, and integer marks across **5 grading scales**: `5-point (1–5)`, `10-point (1–10)`, `12-point (1–12)`, `100-point (0–100%)`, and `4.0 GPA / ECTS (F–A+)`.
- **Syllabus Category Rubrics & Drop Lowest N:** Configure per-subject grading modes (`points` or `categories`, e.g., `hw:20, quiz:30, test:50`) and automatically drop the lowest `N` marks (`0–10`) with `[drop]` indicators in the journal.
- **Period Snapshots & Annual Matrix:** Freeze closed quarters/trimesters/semesters (`Z`) so retroactive edits never alter archived finals. Inspect both **Finals Average** and **Weighted Year Average**, plus **Period Delta Comparisons (`x`)**.
- **Analytics & Forecasting:**
  - **What-If Calculator & Scenarios Solver (`c`):** Simulate hypothetical grades, compute safety margins, or find exact mark combinations across remaining works.
  - **Global GPA Planner (`G`):** Ranks subjects by single-grade GPA lift (overall or credit/ECTS-weighted) and computes the shortest path to a target GPA.
  - **30-Day Drift & Outlier Detection:** Flags negative 30-day trends and high-impact outlier grades automatically.
- **Remarks (`!`) & Attendance (`A`):** Track teacher remarks and absences/tardiness separately without affecting grade averages.

### Planning, Schedule & Study Tools

- **Academic Calendar (`Y` → `h`):** Define exact period date ranges and school **Holidays** — holidays automatically silence live class indicators and Telegram alerts while protecting study streaks.
- **Schedule & Weekly Grid (`7`):** Bi-weekly parity (`All / Odd / Even`), customizable **Bell Schedule (`g`)**, **Weekly Matrix Grid (`v`)**, free window ("gap") detection, conflict alerts, and **Single-Date Lesson Overrides / Substitutions (`o`)**.
- **Homework & Subtasks (`3`):** Priority flags, recurring tasks (`weekly`, `biweekly`, `weekdays`), estimated duration (`~30m`), `#tags`, material links (`O` to open in OS), and reorderable checklists (`s`).
- **Exam Prep Tracker (`4` → `P`):** Dedicated preparation tracker for SAT / ЕГЭ / ОГЭ / university finals with syllabus topic mastery (`[ ]` → `[~]` → `[✓]`) and mock test score sparklines.
- **Error Journal & SM-2 Spaced Repetition (`E`):** Flashcard-style mistake review scheduled with the SM-2 algorithm (`Again / Hard / Good / Easy`).
- **Pomodoro Focus & Daily Auto-Planner (`6`, `1` → `D`):** Persistent Pomodoro timer synchronized across TUI, Telegram, and Web; 12-week GitHub-style activity heatmap; workload/burnout monitor; and automatic post-class study block scheduling.

### Multi-Interface & Live Sync

- **Interactive TUI:** 8 tabs, full mouse support, Vim navigation (`gg`, `G`, `Ctrl+D`, `Ctrl+U`), multi-select bulk actions (`v` / `V`), **Global Full-Text Search (`Ctrl+F`)**, fuzzy **Command Palette & Quick-Add (`:` / `Ctrl+P`)**, 8 built-in themes + `~/.config/ediary/themes.json`, EN/RU localization, and **Persistent Cross-Process Undo (`U`)** tagged by origin (`[TUI]`, `[TG]`, `[CLI]`, `[WEB]`).
- **Local Telegram Bot v2 (`-bot`):** Configure your `@BotFather` token directly inside TUI (`8. Settings` → `T`) with automatic `chmod 0600` saving to `config.json` and live `getMe` verification. Includes inline menus, slash quick-add, `/calc`, `/focus`, `/review`, `/export` (uploads files via `sendDocument`), `/mute`, scheduled digests, and instant runtime revocation via `-bot-unpair`.
- **Local Web UI & JSON REST API (`-web` / `-daemon`):** Embedded single-page dashboard on `127.0.0.1:8765`, Bearer-authenticated `/api/v1/*` endpoints, and live SSE (`/api/v1/events`).
- **Import, Export & Encrypted Backups:** JSON, Markdown, **Obsidian Markdown (`.obsidian.md`)**, standalone HTML (zero-JS SVG charts), CSV (UTF-8 / Windows-1251 for Dnevnik.ru, MESH, ElJur, NetCity, Google Sheets + interactive **CSV Column Mapper**), RFC 5545 iCalendar (`.ics` with Windows TZID mapping), 5-file ZIP bundle, and **AES-256-GCM encrypted backups (`.ediary.enc`)**.

---

## Installation

### Requirements

- Go **1.24+** (no C compiler needed; builds cleanly with `CGO_ENABLED=0`).

### Build from Source

```bash
git clone <your-repo-url> ediary
cd ediary

# Build pure-Go binary
make build

# Or install into $GOPATH/bin
make install
```

Cross-compile binaries for macOS (Apple Silicon / Intel), Linux (amd64 / arm64), and Windows:

```bash
make dist
```

---

## Quick Start

```bash
# 1. Launch interactive TUI (starts a 3-step setup wizard if diary.db does not exist)
./ediary

# 2. Configure Telegram bot inside TUI:
#    Press 8 (Settings) -> T (Telegram Bot Settings) -> Enter (add token) -> c (test getMe)

# 3. Start local services
./ediary -bot      # Telegram bot + daily reminders
./ediary -web      # Local Web Dashboard & REST API (127.0.0.1:8765)
./ediary -daemon   # Run Telegram bot + Web UI concurrently in one process
```

---

## CLI Reference

| Flag                      | Description                                                                                 |
| :------------------------ | :------------------------------------------------------------------------------------------ |
| `-db <path>`              | Path to SQLite (`.db`) or JSON (`.json`) diary file (default: `diary.db` or `config.json`)  |
| `-lang <en\|ru>`          | Session language override (does not overwrite saved DB setting unless toggled in TUI)       |
| `-year <YYYY/YYYY>`       | Academic year scope for this session                                                        |
| `-period <0..N>`          | Period filter (`0` = all periods, `1..N` = specific period)                                 |
| `-drafts`                 | Include draft/forecast grades in stats, summary, and export                                 |
| `-summary`                | Print daily summary to stdout (strictly read-only; never creates a DB)                      |
| `-format <text\|json>`    | Output format for `-summary` (`json` is ideal for tmux / SketchyBar / Waybar)               |
| `-export <file>`          | Export `.json`, `.md`, `.obsidian.md`, `.html`, `.csv`, `.ics`, or `.zip`                   |
| `-import <file>`          | Import `.json` diary, portal `.csv` (UTF-8/CP1251), or `.ics` calendar                      |
| `-quick-grade <spec>`     | Add grade/remark: `"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]"` or `"Subject:!:Text"` |
| `-add-hw <spec>`          | Add homework: `"Subject:[DueDate\|+Nd\|today\|tomorrow]:[! ][@weekly ][~30m ][#tag ]Task"`  |
| `-add-exam <spec>`        | Add exam: `"Subject:[Date\|+Nd\|today\|tomorrow]:[Kind]:[room:Room ]Title"`                 |
| `-log-study <spec>`       | Log focus minutes: `"Subject:Minutes[:Notes]"`                                              |
| `-log-attendance <spec>`  | Log absence/lateness: `"Subject:absent\|excused\|sick\|late[:Lessons[:Reason]]"`            |
| `-backup`                 | Create a consistent timestamped backup in `.ediary_backups/`                                |
| `-encrypt` + `-pass <pw>` | Encrypt backup with AES-256-GCM (`.ediary.enc`); also reads `EDIARY_BACKUP_PASS`            |
| `-restore <file>`         | Restore from `.db`, `.json`, or `.ediary.enc` backup (creates safety backup first)          |
| `-bot` / `-bot-pair`      | Start Telegram bot (`-bot-pair` forces a fresh 6-digit pairing code)                        |
| `-bot-unpair`             | Immediately revoke all paired Telegram accounts in SQLite                                   |
| `-web` / `-web-addr`      | Start local Web UI & REST API (default `127.0.0.1:8765`)                                    |
| `-daemon`                 | Run both Telegram Bot and local Web UI concurrently                                         |
| `-version`                | Print version and exit                                                                      |

### CLI Examples

```bash
./ediary -summary -format json
./ediary -quick-grade "Mathematics:4.5:2:@test Calculus midterm"
./ediary -quick-grade "Physics:!:Forgot lab notebook"
./ediary -add-hw "Computer Science:+3d:! @weekly ~45m #algo Solve DP sheet"
./ediary -export ~/Obsidian/School/study.obsidian.md
./ediary -backup -encrypt -pass "strong-passphrase"
```

---

## Configuration & Environment Variables

User settings live in **`~/.config/ediary/config.json`** (written atomically with `0600` permissions on Unix). Secrets such as Telegram or Web tokens are **never** stored inside `diary.db`.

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
  "rest_weekdays": [6],
  "confirm_destructive": true,
  "on_event_hook": "",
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
  },
  "web": {
    "addr": "127.0.0.1:8765",
    "token": ""
  }
}
```

### Environment Overrides

- `EDIARY_TG_TOKEN` — overrides `telegram.token` from `config.json`.
- `EDIARY_WEB_TOKEN` — overrides `web.token` from `config.json` (if unset, a random 32-byte Bearer token is generated per run).
- `EDIARY_BACKUP_PASS` — passphrase for `-backup -encrypt` and `-restore` of `.ediary.enc` files.

### Event Hooks (`on_event_hook`)

When configured, `ediary` invokes the command on grade additions and completed Pomodoro blocks with safe environment variables: `EDIARY_EVENT`, `EDIARY_SUBJECT`, and `EDIARY_DETAIL`.

---

## Essential TUI Keybindings

| Shortcut                    | Action                                                                                   |
| :-------------------------- | :--------------------------------------------------------------------------------------- |
| `1`–`8`, `Tab`, `Shift+Tab` | Switch tabs (Overview, Grades, HW, Exams, Stats, Focus, Schedule, Settings)              |
| `Ctrl+F`                    | Global Full-Text Search across all collections                                           |
| `:` or `Ctrl+P`             | Fuzzy Command Palette & Quick-Add (`add`, `hw`, `exam`, `lesson`, `rem`, `att`, `study`) |
| `a` / `r` / `d`             | Add / Edit / Delete item in the active view                                              |
| `v` / `V`                   | Multi-select rows / Select all (Grades, HW, Exams)                                       |
| `c` / `G` / `I`             | What-If & Scenarios Calculator / Global GPA Planner / Subject Card                       |
| `E` / `D` / `P`             | SM-2 Review (`E`) / Daily Auto-Planner (`1`→`D`) / Exam Prep Tracker (`4`→`P`)           |
| `K` / `A` / `M`             | Monthly Calendar / Attendance Tracker / Remarks (`!`) window                             |
| `Y` / `Z` / `S` / `W`       | Academic Years & Holidays / Period Snapshots / Grading Scale / Weight Profile            |
| `8` → `T`                   | Telegram Bot Settings (save token to `config.json` & test `getMe`)                       |
| `u` / `Ctrl+R` / `U`        | Undo / Redo / Persistent Undo History Log (`[TUI]`/`[TG]`/`[CLI]`/`[WEB]`)               |
| `e` / `i` / `b` / `B`       | Export / Import / Instant Backup / Backup Manager                                        |
| `t` / `L` / `y` / `?` / `q` | Cycle Theme / Toggle EN↔RU / Copy to Clipboard / Help / Quit                             |

---

## Development & Architecture

```text
cmd/ediary/           # Entry point, CLI flags, TUI / Bot / Web / Daemon launcher
internal/domain/      # Pure domain models, exact Value100 math, SM-2, planner, analytics
internal/storage/     # SQLite v12 WAL store, JSON store, AES-256-GCM backups, CSV/ICS/HTML/Obsidian
internal/bot/         # Zero-dependency Telegram Bot API client, auth, FSM, reminders
internal/web/         # Embedded SPA dashboard, authenticated /api/v1 REST API, SSE stream
internal/tui/         # Bubble Tea v2 views, forms, overlays, themes, viewCache
internal/quickcmd/    # Unified parser for TUI palette, CLI flags, and Telegram slash commands
internal/config/      # Atomic 0600 config.json loader/saver
internal/i18n/        # EN/RU catalogs + custom locale registry
internal/clipboard/   # Native OS clipboard (pbcopy, wl-copy -> xclip/xsel, PowerShell)
internal/notify/      # Native OS notifications, event hooks, URL opener
```

Run the full verification suite:

```bash
make check        # gofmt check + go vet + go test -race + pure-Go build
make bench        # Domain performance benchmarks
make context      # Pack full source tree into ediary_context.txt
```

See **[USER_GUIDE.md](USER_GUIDE.md)** for a comprehensive Russian-language user manual covering every screen, workflow, and configuration option.
