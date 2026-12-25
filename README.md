# ediary — Local-First Academic Diary & Study Planner

**ediary v6.1.0** is a free, local-first desktop app for students and parents. Grades, schedule, homework, and study progress stay privately on your computer — **no cloud accounts, no subscriptions, no ads**.

- **Zero-terminal desktop experience:** download, double-click, and start in under a minute.
- **Direct sync with Petersburg Education** (`dnevnik2.petersburgedu.ru`) and **My School / MES** (`school.mos.ru`, `myschool.mosreg.ru`, custom regional URLs): sign in via ESIA in a native window to automatically import grades, real periods (semesters/trimesters/quarters), final grades, schedule, bell times, homework, attendance, and remarks with full text.
- **Isolated multi-profile support:** keep local and synced student profiles in separate databases so grades never mix.
- **Simple Mode by default:** shows only **Overview** (with Period Rescue borderline radar & remarks), **Grades** (with inline What-If calculator, 1:1 average breakdown, `!` remarks, and period/year final grades), **Homework** (with personal notes & offline attachment cache), **Schedule**, and **Settings**.
- **Advanced Mode on demand:** unlocks Exam Prep with **10 EGE + 5 OGE built-in presets**, Focus/Pomodoro, SM-2 / FSRS-6 flashcards, Reading Pacer, 7-day Adaptive Planner, Weekly Review, Academic Wrapped, Analytics/GPA, Attendance & Remarks, and Undo History.
- **Desktop extras:** informative menu-bar / tray menu, contextual OS notifications, built-in GitHub auto-updater, encrypted cloud folder sync GUI, 1-click live ICS calendar subscription, anonymized API dump (`-provider-dump spb`), and LAN Wi-Fi QR access.
- **18 built-in themes + `auto`** (including `kanagawa-dragon` and `gruvbox-material`) and instant **EN / RU** language switching.

---

## One-Click Installation

Download the installer for your OS from [Releases](../../releases/latest):

| Platform | Asset |
| :--- | :--- |
| **macOS (Apple Silicon / Intel)** | `ediary-v6.1.0-darwin-arm64.dmg` / `ediary-v6.1.0-darwin-amd64.dmg` |
| **Windows (64-bit)** | `ediary-v6.1.0-windows-amd64-setup.exe` (NSIS installer) / `ediary-v6.1.0-windows-amd64-desktop.exe` |
| **Linux (64-bit)** | `ediary-v6.1.0-linux-amd64.deb` / `ediary-v6.1.0-linux-amd64-desktop.tar.gz` |

### First Launch Notes

- **macOS:** ad-hoc signed by default. If Gatekeeper prompts, open *System Settings → Privacy & Security → Open Anyway*. Or install cleanly via terminal:
  ```bash
  curl -fsSL https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.sh | bash
  ```
- **Windows:** if SmartScreen appears, click *More info → Run anyway*. Or via PowerShell:
  ```powershell
  irm https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.ps1 | iex
  ```

---

## School E-Diary Integrations

| Portal | Status | Details |
| :--- | :---: | :--- |
| **Petersburg Education** (`dnevnik2.petersburgedu.ru`) | **Active** | Native ESIA sign-in, auto-detected periods, official final grades, real API weights, HW, schedule, bells, attendance, remarks & PII-scrubbed dump |
| **My School / MES** (`school.mos.ru`, `myschool.mosreg.ru`) | **Active** | Moscow, Moscow Region & custom regional contours; native WebView + token/`cURL` sign-in |
| **Dnevnik.ru** | Coming soon | Placeholder in app; CSV import available now |
| **ElJur** | Coming soon | Placeholder in app; CSV import available now |
| **NetCity Education** | Coming soon | Placeholder in app; CSV import available now |

Tokens and cookies are stored in your OS keyring mirrored to an atomic `0600` `secrets.json` (resilient across macOS ad-hoc rebuilds) and are **never** written into `diary.db`. Attendance marks (`Н`, `Б`, `У`, `О`), final/attestation grades, and `!` remarks are strictly isolated from current weighted grade averages, frozen periods are protected, local homework completion/subtasks/notes/attachments are preserved, and every sync can be rolled back in one click.

---

## For Developers & Power Users

Two build targets from one codebase:
- **Desktop (`-tags desktop`):** Wails v3 (`v3.2.0`) native shell + embedded React 19 / Vite 8 / Tailwind CSS v4 / TypeScript Web UI (`internal/web/assets/`), built with **Bun**.
- **Headless CLI (`CGO_ENABLED=0`):** pure-Go binary with zero GUI/CGo dependencies (TUI Bubble Tea v2, CLI, `-web`, `-bot`, `-daemon`, `-mcp`, `-provider-auth`, `-provider-dump`).

```bash
make frontend-install   # install frontend dependencies (bun)
make frontend-check     # typecheck + oxlint + vitest + vite build
make build-cli          # pure-Go headless CLI (CGO_ENABLED=0)
make build-desktop      # native Wails v3 desktop app
make check              # full verification suite
```

Schema version: **`v18`** (clean init with auto-quarantine of incompatible older DBs; `final_grades`, `hw_attachments`, `period_ranges.name`, `remarks.topic`, `homeworks.notes`).
License: [MIT](LICENSE).
