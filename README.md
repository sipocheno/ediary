# ediary — Local-First Academic Diary & Study Planner

**ediary v6.3.0** is a free, local-first desktop app for students and parents. Grades, schedule, homework, and study progress stay privately on your computer — **no cloud accounts, no subscriptions, no ads**.

🌐 **Interactive website & 1-click download:** https://sipocheno.github.io/ediary/

- **Zero-terminal desktop experience:** download, double-click, and start in under a minute.
- **5 school e-diary portals:** production sync for **Petersburg Education** (`dnevnik2.petersburgedu.ru`) and **My School / MES** (`school.mos.ru`, `myschool.mosreg.ru`, custom regional URLs), plus **Beta** integrations for **Dnevnik.ru**, **ElJur**, and **NetCity Education**.
- **Isolated multi-profile support:** local and synced student profiles live in separate SQLite databases so grades never mix.
- **Remarks (`!`) & final grades strictly isolated:** remarks never affect averages, GPA, or What-If calculations; shown in the Grades table (styled cleanly inline like grade pills) and in the dedicated **Remarks** sidebar view without duplicating under Grades or in Attendance.
- **Simple Mode by default:** **Overview** (Period Rescue radar & remarks), **Grades** (What-If calculator, 1:1 average breakdown, `!` remarks, period/year finals, printable PDF report), **Homework** (personal notes, **`Cmd/Ctrl+V` screenshot paste**, **drag-and-drop offline files**, **local offline OCR** via Apple Vision / Windows WinRT / Tesseract, **smart wall-of-text subtask splitter & exam detector**), **Schedule** (school lessons + personal extracurricular activities, A4 print & PNG lockscreen wallpaper), **Remarks**, and **Settings**.
- **Advanced Mode on demand:** **Certificate & Medal Calculator (grades 9 & 11)**, **10 EGE + 5 OGE built-in presets**, Focus/Pomodoro, SM-2 / FSRS-6 flashcards, Reading Pacer, 7-day Adaptive Planner (respects extracurricular activities), Weekly Review, Academic Wrapped, Analytics/GPA, Attendance, and Undo History.
- **Desktop polish & daily ergonomics:** full native macOS menu bar, crisp monochrome template menu-bar tray icon (color ICO/PNG on Windows/Linux) with live lesson & activity status, **global Quick Capture hotkey (`Cmd/Ctrl+Shift+E`, with macOS Accessibility check)**, **Privacy Mode blur (`Cmd/Ctrl+Shift+P` across UI, OS notifications & tray + optional hashed local PIN with recovery code & `ediary -reset-pin`)**, **one-click "Move to a new computer" bundle export/restore (`.ediary-bundle.zip` / AES-256-GCM `.enc`)**, **rotating redacted diagnostic logs**, **1-click updater with SHA-256 verification**, prefilled "Report an issue" link, **offline-first mobile PWA (IndexedDB snapshot)**, encrypted cloud folder LWW sync, and live ICS calendar feed.
- **18 built-in themes + `auto`** (layered neutral palettes, WCAG AA contrast) and instant **EN / RU** switching.

---

## One-Click Installation

Download the installer for your OS from the [interactive website](https://sipocheno.github.io/ediary/) or [Releases](../../releases/latest):

| Platform | Asset |
| :--- | :--- |
| **macOS (Apple Silicon / Intel)** | `ediary-v6.3.0-darwin-arm64.dmg` / `ediary-v6.3.0-darwin-amd64.dmg` |
| **Windows (64-bit)** | `ediary-v6.3.0-windows-amd64-setup.exe` (NSIS installer) / `ediary-v6.3.0-windows-amd64-desktop.exe` |
| **Linux (64-bit)** | `ediary-v6.3.0-linux-amd64.AppImage` / `ediary-v6.3.0-linux-amd64.deb` / `ediary-v6.3.0-linux-amd64-desktop.tar.gz` |

---

## School E-Diary Integrations

| Portal | Status | Details |
| :--- | :---: | :--- |
| **Petersburg Education** (`dnevnik2.petersburgedu.ru`) | **Active** | ESIA sign-in, auto-detected periods, official final grades, real API weights, HW, schedule, bells, attendance, remarks `!` (including lesson-attached) & anonymized dump |
| **My School / MES** (`school.mos.ru`, `myschool.mosreg.ru`) | **Active** | Moscow, Moscow Region & custom regional contours; remarks `!`, attendance, final grades & anonymized dump |
| **Dnevnik.ru** (`dnevnik.ru`) | **Beta** | API v2: grades, HW, attendance, remarks `!`, WebView / token sign-in & anonymized dump |
| **ElJur** (`eljur.ru`) | **Beta** | API v3: diary, weighted grades, HW, schedule, attendance & remarks `!` |
| **NetCity Education** (`sgo.egov66.ru`) | **Beta** | webapi: grades, HW, schedule, attendance & remarks `!` |

Tokens and cookies are stored in your OS keyring mirrored to an atomic `0600` `secrets.json` and are **never** written into `diary.db`. Attendance marks (`Н`, `Б`, `У`, `О`), final/attestation grades, and `!` remarks are strictly isolated from weighted averages, frozen periods are protected, local edits and extracurricular activities are preserved, and every sync can be rolled back in one click.

---

## For Developers & Power Users

Two build targets from one codebase:
- **Desktop (`-tags desktop`):** Wails v3 (`v3.2.0`) native shell + embedded React 19 / Vite 8 / Tailwind CSS v4 / TypeScript Web UI (`internal/web/assets/`), built with **Bun**.
- **Headless CLI (`CGO_ENABLED=0`):** pure-Go binary with zero GUI/CGo dependencies (TUI Bubble Tea v2, CLI, `-web`, `-bot`, `-daemon`, `-mcp`, `-reset-pin`, `-provider-auth`, `-provider-dump`).

```bash
make icons              # regenerate app icons, tray template, DMG bg & NSIS art
make frontend-install   # install frontend dependencies (bun)
make frontend-check     # typecheck + oxlint + vitest + vite build
make site-check         # typecheck & build GitHub Pages landing (site/)
make build-cli          # pure-Go headless CLI (CGO_ENABLED=0)
make build-desktop      # native Wails v3 desktop app
make test-e2e           # run Playwright E2E suite against live backend
make check              # full verification suite
```

Schema version: **`v20`** (safe forward migration **`v18 → v19 → v20`** preserving all user data; older `< v18` or corrupted DBs are safely quarantined). License: [MIT](LICENSE).

---

## Documentation

- [Русская версия (README.ru.md)](README.ru.md)
- [User Guide (USER_GUIDE.md, RU)](USER_GUIDE.md)
- [Architecture & Contributor Guide (GEMINI.md)](GEMINI.md)
- [Interactive Landing Page (GitHub Pages)](https://sipocheno.github.io/ediary/)
