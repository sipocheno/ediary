<div align="center">

# ediary

**Fast, local-first academic diary & adaptive study planner in pure Go.**

**English** · [Русский](README.ru.md) · [User Guide (RU)](USER_GUIDE.md)

[![Go Version](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white)](go.mod)
[![CGO](https://img.shields.io/badge/CGO-disabled-16a34a)](Makefile)
[![Schema](https://img.shields.io/badge/SQLite-schema%20v15-003B57?logo=sqlite&logoColor=white)](internal/storage/)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

*One binary. Five synchronized interfaces: Bubble Tea v2 TUI, localhost Web/PWA Dashboard, Telegram Bot, scriptable CLI, and local stdio MCP Server.*

</div>

---

No cloud accounts, no telemetry, no Node build step, and no C compiler required (`CGO_ENABLED=0`). Your grades, schedule, tasks, flashcards, reading progress, and focus sessions stay on your machine inside a single SQLite WAL database (`diary.db`, `schema v16`) or JSON file.

## Highlights

### Exact Academics & Analytics
- **Exact hundredths arithmetic:** Grades are stored and aggregated as integer hundredths (`Value100`) to prevent floating-point drift.
- **5 grading scales & flexible input:** `5-point (1–5)`, `10-point (1–10)`, `12-point (1–12)`, `100-point (0–100%)`, and `4.0 GPA / ECTS (F–A+)` with fractional and `+/-` marks (`4.5`, `4+`, `A-`, `87.5%`).
- **Syllabus rubrics & period freezing:** Per-subject category weights (`points` or `categories`), **Drop Lowest N**, **Annual Matrix**, credit/ECTS-weighted GPA, period delta comparisons, and frozen period snapshots (`Z`).
- **Academic Health & Forecast:** Composite **0–100 (A–D)** score combining GPA, homework timeliness, focus habits, attendance, and SM-2 reviews — plus per-subject damped linear regression forecasts (frozen-period safe) and peak productivity **Study Insights**.
- **What-If Calculator & GPA Planner:** Simulate hypothetical marks, compute safety margins, solve target combinations across remaining works, and rank subjects by single-grade GPA lift.
- **Remarks & Attendance:** Tracked separately from grade averages with configurable unexcused absence warnings.

### Adaptive Planning & Study Tools
- **7-Day Adaptive Study Planner (`WeekStudyPlan`):** Automatically schedules active homework, upcoming exam prep (`ExamPrepTrack`), and grouped **SM-2** reviews into real free post-class windows across the week — respecting bi-weekly parity, bell schedules, lesson overrides, holidays, and protected `rest_weekdays`. Available across **Web (`Planner` tab / `g p`)**, **TUI (`D` → `w`)**, and **Telegram (`/plan`)** with one-click Focus launch and Markdown export.
- **Guided Weekly Review & Academic Wrapped:** 4-step weekly check-in (`W` in TUI, `g w` / modal in Web, `/weekly` in Telegram with Sunday evening reminder) featuring 7-day metrics, homework triage (`Done`, `Next lesson`, `Tomorrow`, `+3d`, `Delete`), risk zones & SM-2 backlog, and next-week plan saving with review streak tracking. **Academic Wrapped** (`w` on Stats tab, Web modal, `/wrapped [period]`, CLI `-wrapped <file.html|file.md>`, `-export *.wrapped.html`) generates a deterministic study archetype and standalone zero-JS HTML/SVG recap card (using archived snapshot scale & thresholds for frozen periods).
- **Schedule & Academic Calendar:** Bi-weekly parity (`All / Odd / Even`), custom bell schedule, weekly grid, conflict detection, single-date overrides/substitutions, period date ranges, and holidays.
- **Homework & Exam Prep Tracks:** Priority flags, recurrence (`weekly`, `biweekly`, `weekdays`), duration estimates, `#tags`, links, reorderable subtasks, SAT/ЕГЭ/ОГЭ/finals topic mastery checklists, and mock score sparklines.
- **Synchronized Pomodoro & SM-2:** Persistent timer synced across TUI, Web UI, and Telegram; 12-week study heatmap; daily/weekly goals (`0 = disabled`); and spaced repetition mistake journal (`Again / Hard / Good / Easy`).

### Five Synchronized Interfaces
- **Bubble Tea v2 TUI (`./ediary`):** 8 tabs, full mouse support, Vim navigation, bulk selection, global search (`Ctrl+F`), fuzzy command palette & batch quick-add (`:` / `Ctrl+P` / `Ctrl+V`), **16 built-in themes** + `~/.config/ediary/themes.json`, EN/RU localization, persistent cross-process undo (`U`), and interactive first-run **Onboarding** & **Recovery** flows.
- **Zero-Build Web/PWA UI & REST API (`./ediary -web` / `-web-qr`):** Embedded vanilla HTML/CSS/JS dashboard with PWA manifest/service worker (static shell only — API never cached), mobile-responsive layout, terminal Unicode QR code for LAN phone login, Bearer/cookie/CSRF-protected `/api/v1/*` endpoints, live SSE updates, **15 built-in themes** + custom `themes.json` (`GET /api/v1/themes`), **Planner & 30/60d Workload Heatmap**, Batch Quick-Add, and Undo history.
- **Telegram Bot (`./ediary -bot`):** Inline menus, wizards, slash commands (`/plan`, `/plan forecast`, `/weekly`, `/wrapped`, `/goal`, `/health`, `/undo`, `/today`, `/focus`, `/calc`, `/stats`, `/review`, `/export`), zero-dependency RFC 1928/1929 SOCKS5 proxy (`socks5://` and `socks5h://` with optional user/pass auth), tracked reminder scheduler, and runtime pairing/unpairing.
- **Headless CLI, Sync & Daemon (`-daemon`, `-service`, `-doctor`):** Read-only status outputs (`-summary -format json|bar` for tmux/SketchyBar/Waybar), `-doctor` diagnostics, `-service install|status|uninstall` (macOS LaunchAgent / Linux systemd user unit), `-sync-obsidian <vault>`, encrypted LWW folder sync (`-sync <dir>` with `ediary-sync.enc` & tombstones), `-wrapped`, `-import-cards`/`-export-cards`, GFS backup rotation (5 newest + 7 daily + 4 weekly), and AES-256-GCM backups (`.ediary.enc`).
- **Local stdio MCP Server (`./ediary -mcp`):** JSON-RPC 2.0 server using `encoding/json/v2`, read-only by default (`-mcp-write` enables `[MCP]` undo-logged mutations), `-mcp-config` snippet helper, strict `stdout` hygiene, including `get_workload_forecast` and `quick_command_batch`.

---

## Quick Start

```bash
# Requires Go 1.27.5+ (no C compiler needed)
make build

# 1. Launch interactive TUI (opens setup wizard if diary.db doesn't exist)
./ediary

# 2. Or start local services
./ediary -web      # Local Web Dashboard & REST API (127.0.0.1:8765)
./ediary -bot      # Telegram bot + daily reminders
./ediary -daemon   # Run Web UI and Telegram bot together
```

Cross-platform builds and checks:

```bash
make fmt           # Format Go code (gofmt -s -w .)
make check         # check-fmt + vet + check-js + test-race + build
make bench         # Domain & storage benchmarks
./ediary -version  # Print version and schema
```

---

## CLI Cheat Sheet

| Flag | Description |
| :--- | :--- |
| `-db <path>` | Path to SQLite (`.db`) or JSON (`.json`) diary file |
| `-lang <en\|ru>` | Session language override |
| `-year <YYYY/YYYY>` | Academic year scope |
| `-period <0..N>` | Period filter (`0` = full year, `1..N` = specific period) |
| `-drafts` | Include draft/forecast grades in stats, summary, and exports |
| `-summary [-format text\|json]` | Strictly read-only summary (never creates a DB) |
| `-export <file>` | Export `.json`, `.md`, `.obsidian.md`, `.html`, `.csv`, `.ics`, `.zip`, `.wrapped.html`, or `.wrapped.md` |
| `-wrapped <file>` | Export standalone Academic Wrapped HTML/SVG or Markdown (read-only) |
| `-import-cards <file>` / `-export-cards <file>` | Import/export SM-2 flashcards (Anki `.tsv` or `.md`) |
| `-sync-obsidian <vault>` | Bidirectional sync with an Obsidian vault (`<!-- ediary:hw:ID -->`, `#ediary-card`) |
| `-sync <dir>` | Serverless AES-256-GCM LWW folder sync (`ediary-sync.enc` + tombstones) |
| `-doctor` (`-doctor-net`) | Read-only diagnostics (SQLite integrity, config `0600`, themes, proxy, timer, clipboard) |
| `-service install\|status\|uninstall` | Manage macOS LaunchAgent / Linux systemd user daemon (`-service-mode daemon\|web\|bot`) |
| `-web-qr` | Print compact terminal Unicode QR code URL for opening Web UI from a phone |
| `-mcp` / `-mcp-write` / `-mcp-config` | Local stdio MCP server (read-only by default; JSON-RPC 2.0 on `encoding/json/v2`) |
| `-dry-run` | Preview changes without modifying DB/files (`-sync`, `-sync-obsidian`, `-service`) |
| `-import <file>` | Import `.json`, portal `.csv` (UTF-8/CP1251), or `.ics` |
| `-quick-grade <spec>` | `"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]"` or `"Subject:!:Text"` |
| `-add-hw <spec>` | `"Subject:[DueDate\|+Nd\|today\|tomorrow]:[! ][@weekly ][~30m ][#tag ]Task"` |
| `-add-exam <spec>` | `"Subject:[Date\|+Nd\|today\|tomorrow]:[Kind]:[room:Room ]Title"` |
| `-log-study <spec>` | `"Subject:Minutes[:Notes]"` |
| `-log-attendance <spec>` | `"Subject:absent\|excused\|sick\|late[:Lessons[:Reason]]"` |
| `-backup [-encrypt -pass <pw>]` | Timestamped backup (or AES-256-GCM `.ediary.enc`) |
| `-restore <file>` | Restore from `.db`, `.json`, or `.ediary.enc` |
| `-bot` / `-bot-pair` / `-bot-unpair` | Run Telegram bot, force fresh pairing code, or revoke paired chats |
| `-web [-web-addr <host:port>]` | Run local Web UI & REST API (default `127.0.0.1:8765`) |
| `-daemon` | Run both Telegram Bot and Web UI in one process |
| `-version` | Print version and schema version |

```bash
./ediary -summary -format json
./ediary -quick-grade "Mathematics:4.5:2:@test Calculus midterm"
./ediary -add-hw "Computer Science:+3d:! @weekly ~45m #algo DP problem set"
./ediary -export ~/Obsidian/study.obsidian.md
./ediary -backup -encrypt -pass "strong-passphrase"
```

---

## Configuration

Settings live in **`~/.config/ediary/config.json`** (atomic write, `0600` permissions). Secrets are **never** stored inside `diary.db`.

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
    "api_base_url": "https://api.telegram.org",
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

Environment overrides:
- `EDIARY_TG_TOKEN` — overrides `telegram.token`
- `EDIARY_WEB_TOKEN` — overrides `web.token` (otherwise a random 32-byte token is generated per run)
- `EDIARY_BACKUP_PASS` — passphrase for encrypted `.ediary.enc` backups

---

## Themes

- **TUI (16 built-in + custom `themes.json`):** `auto`, `light`, `dark`, `gruvbox-dark`, `gruvbox-light`, `catppuccin-latte`, `catppuccin-mocha`, `nord`, `tokyo-night`, `dracula`, `solarized-dark`, `solarized-light`, `rose-pine`, `rose-pine-dawn`, `everforest-dark`, `kanagawa`. Press `t` to cycle.
- **Web UI (15 built-in):** Same palettes (except `auto`) selectable from the sidebar dropdown and persisted in `localStorage`.

---

## Key Shortcuts

| TUI | Web UI | Action |
| :--- | :--- | :--- |
| `1`–`8`, `Tab` | `g d / g g / g h / g e / g s / g t / g f / g r / g a` | Switch views |
| `D` → `w` | `g p` | Day / **7-Day Adaptive Planner** |
| `Ctrl+F` | `Cmd/Ctrl+K` | Global search / quick-add palette |
| `:` / `Ctrl+P` | `Cmd/Ctrl+K` | Command palette |
| `u` / `Ctrl+R` / `U` | `u` / Undo button | Undo / redo / persistent history |
| `c` / `G` / `I` | Stats tabs | What-If calc / GPA planner / subject card |
| `E` / `K` / `A` / `M` | Nav tabs | SM-2 review / calendar / attendance / remarks |
| `t` / `L` / `?` | Sidebar controls / `?` | Cycle theme / toggle EN↔RU / help |

---

## Architecture

```text
cmd/ediary/            # CLI entry point, flags, onboarding & recovery startup
internal/domain/       # Core Diary aggregate (schema v16), Value100 math, SM-2 v2 + FSRS-6 (fsrs.go), Reading Pacer (reading.go), PinnedTimebox, TimeCalibration, Forecast, WeeklyReview, Wrapped, WeekStudyPlan
internal/service/      # Shared client-agnostic operations (grades, timer, undo, planner)
internal/storage/      # SQLite WAL store, JSON store, AES-256-GCM backups, CSV/ICS/HTML/Obsidian/ZIP
internal/tui/          # Bubble Tea v2 TUI, overlays, 16+ themes, viewCache
internal/web/          # Embedded localhost HTTP server, /api/v1/* REST API, SSE live updates
internal/web/assets/   # Zero-build vanilla HTML/CSS/JS SPA (15 themes, Planner view)
internal/bot/           # Zero-dependency Telegram Bot client, pairing, wizards, /plan /goal /health /undo
internal/mcp/          # Zero-dependency local stdio MCP server (JSON-RPC 2.0, read-only default, -mcp-write)
internal/quickcmd/     # Unified quick-add parser shared across CLI, TUI, Web, Bot, and MCP
internal/config/       # Atomic 0600 config.json loader/saver
internal/i18n/         # EN/RU localization catalogs
internal/clipboard/    # Cross-platform clipboard helpers
internal/notify/       # OS notifications, event hooks, URL opener
```

See **[README.ru.md](README.ru.md)** for the Russian overview and **[USER_GUIDE.md](USER_GUIDE.md)** for the full manual.

## Local MCP Server (`-mcp`)

Connect any MCP-compatible AI assistant or IDE (Claude Desktop, Cursor, Gemini CLI) directly to your local diary over `stdio` JSON-RPC 2.0:

```bash
# Print ready-to-paste mcpServers JSON configuration
./ediary -mcp-config

# Start strictly read-only MCP server (default; never creates a missing DB)
./ediary -mcp -db /path/to/diary.db

# Explicitly enable mutating tools (writes [MCP] entries to undo_log)
./ediary -mcp -mcp-write -db /path/to/diary.db
```

- **12 read-only tools:** `get_summary`, `get_health_and_insights`, `list_grades`, `list_homeworks`, `list_exams`, `get_schedule`, `get_week_plan`, `calc_what_if`, `list_review_cards` (with `retrievability`, `stability`, `difficulty`, `algorithm`), `search_diary`, `get_workload_forecast`, `list_reading`.
- **9 write tools (only with `-mcp-write`):** `add_grade`, `add_homework`, `toggle_homework`, `add_review_card`, `log_study_session`, `quick_command`, `quick_command_batch`, `log_reading_progress`, `undo_last`.
- **7 write tools (`-mcp-write` only):** `add_grade`, `add_homework`, `toggle_homework`, `add_review_card`, `log_study_session`, `quick_command`, `undo_last`.
- **5 resources:** `ediary://summary`, `ediary://schedule/today`, `ediary://plan/week`, `ediary://review/due`, `ediary://exams/tracks`.
- **3 prompts:** `weekly_study_coach`, `exam_prep_audit`, `flashcards_from_notes`.

## License

MIT — see [LICENSE](LICENSE).
