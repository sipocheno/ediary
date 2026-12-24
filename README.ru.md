<div align="center">

# ediary

**Быстрый локальный электронный дневник и адаптивный планировщик учёбы на чистом Go.**

[English](README.md) · **Русский** · [Полное руководство](USER_GUIDE.md)

[![Go Version](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white)](go.mod)
[![CGO](https://img.shields.io/badge/CGO-disabled-16a34a)](Makefile)
[![Schema](https://img.shields.io/badge/SQLite-schema%20v15-003B57?logo=sqlite&logoColor=white)](internal/storage/)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

*Один бинарник. Пять синхронизированных интерфейсов: TUI (Bubble Tea v2), локальный Web/PWA-дашборд, Telegram-бот, CLI и локальный MCP-сервер.*

</div>

---

Без облачных аккаунтов, телеметрии, шага сборки JS и компилятора C (`CGO_ENABLED=0`). Все оценки, расписание, задания, карточки SM-2/FSRS-6, прогресс чтения и сессии фокуса хранятся на вашем устройстве в одной базе SQLite (`diary.db`, режим WAL, `schema v16`) или в JSON-файле.

## Возможности

### Точные оценки и аналитика
- **Целочисленная арифметика в сотых долях:** оценки хранятся и агрегируются в `Value100` без ошибок округления с плавающей точкой.
- **5 шкал и гибкий ввод:** `5-балльная (1–5)`, `10-балльная (1–10)`, `12-балльная (1–12)`, `100-балльная (0–100%)` и `4.0 GPA / ECTS (F–A+)` с поддержкой дробных и `+/-` оценок (`4.5`, `4+`, `A-`, `87.5%`).
- **Рубрики категорий и заморозка периодов:** веса по категориям (`points` / `categories`), **Drop Lowest N**, **годовая матрица**, кредитный GPA, сравнение периодов и снимки закрытых периодов (`Z`).
- **Индекс успеваемости и прогноз:** композитная оценка **Academic Health (0–100, A–D)** по пяти факторам (оценки, ДЗ, фокус, посещаемость, SM-2), прогноз траектории по каждому предмету (с защитой замороженных периодов) и инсайты продуктивности (**Study Insights**).
- **Калькулятор What-If и планировщик GPA:** симуляция гипотетических оценок, расчёт запаса прочности, подбор комбинаций на оставшиеся работы и рейтинг предметов по вкладу одной оценки в GPA.
- **Замечания и посещаемость:** учитываются отдельно от среднего балла с настраиваемым порогом предупреждений.

### Адаптивное планирование и учёба
- **Адаптивный план на 7 дней (`WeekStudyPlan`):** автоматически раскладывает активные ДЗ, подготовку к ближайшим экзаменам (`ExamPrepTrack`) и сгруппированный блок повторения **SM-2** по реальным свободным окнам после уроков — с учётом чётности недель, расписания звонков, замен, каникул и выходных `rest_weekdays`. Работает в **Web (`Planner` / `g p`)**, **TUI (`D` → `w`)** и **Telegram (`/plan`)** с запуском фокуса в один клик и экспортом в Markdown.
- **Управляемый еженедельный обзор и Academic Wrapped:** 4-шаговый мастер разбора недели (`W` в TUI, `g w` в Web UI, `/weekly` в Telegram + напоминание в выходной вечером) с триажем просроченных ДЗ (`Готово`, `На след. урок`, `Завтра`, `+3д`, `Удалить`), зонами риска, предпросмотром плана и серией обзоров. **Итоги периода / года (Wrapped)** (`w` на вкладке Статистики, окно в Web UI, `/wrapped [период]`, CLI `-wrapped <file.html|file.md>`, `-export *.wrapped.html`) формируют стиль учёбы и автономную zero-JS HTML/SVG-карточку (для замороженного периода — строго по шкале его архивного снимка).
- **Расписание и учебный календарь:** чётность недель (`Все / Нечётная / Чётная`), настраиваемые звонки, недельная сетка, поиск конфликтов, разовые отмены/замены, даты периодов и каникулы.
- **ДЗ и трекер экзаменов:** приоритеты, повторение (`weekly`, `biweekly`, `weekdays`), оценка времени, `#теги`, ссылки, подзадачи, матрица освоения тем для ЕГЭ/ОГЭ/SAT/сессии и спарклайн пробников.
- **Синхронизированный Pomodoro и SM-2:** общий таймер между TUI, Web UI и Telegram; 12-недельная тепловая карта активности; цели дня/недели (`0` — выключено); журнал ошибок с интервальным повторением (`Again / Hard / Good / Easy`).

### Пять синхронизированных интерфейсов
- **TUI на Bubble Tea v2 (`./ediary`):** 8 вкладок, поддержка мыши, навигация в стиле Vim, массовое выделение, глобальный поиск (`Ctrl+F`), командная палитра и пакетный ввод (`:` / `Ctrl+P` / `Ctrl+V`), **16 встроенных тем** + `~/.config/ediary/themes.json`, EN/RU, межпроцессная история отмен (`U`), мастер первого запуска и экран восстановления БД.
- **Web/PWA UI и REST API без сборки (`./ediary -web` / `-web-qr`):** встроенный SPA на чистых HTML/CSS/JS с `manifest.json` и `sw.js` (кэширует только оболочку, без `/api/*`), мобильная вёрстка, ASCII/Unicode QR-код для входа с телефона по LAN, защищённые Bearer/cookie/CSRF эндпоинты `/api/v1/*`, живые обновления через SSE, **15 встроенных тем** + кастомные `themes.json`, **План и карта нагрузки 30/60 дн.**, пакетный ввод и история Undo.
- **Telegram-бот (`./ediary -bot`):** inline-меню, пошаговые мастера, слэш-команды (`/plan`, `/plan forecast`, `/weekly`, `/wrapped`, `/goal`, `/health`, `/undo`, `/today`, `/focus`, `/calc`, `/stats`, `/review`, `/export`), встроенный RFC 1928/1929 SOCKS5-прокси (`socks5://` и `socks5h://` с опциональной авторизацией), надёжные напоминания и привязка/отзыв аккаунтов.
- **CLI, синк и демон (`-daemon`, `-service`, `-doctor`):** вывод для виджетов (`-summary -format json|bar`), read-only диагностика `-doctor`, установщик системного демона `-service install|status|uninstall`, двусторонний `-sync-obsidian <vault>`, зашифрованный LWW-синк `-sync <dir>` (`ediary-sync.enc` + tombstones), `-wrapped`, `-import-cards`/`-export-cards`, GFS-ротация бэкапов (5 последних + 7 дневных + 4 недельных) и AES-256-GCM бэкапы (`.ediary.enc`).
- **Локальный stdio MCP-сервер (`./ediary -mcp`):** JSON-RPC 2.0 на `encoding/json/v2`, read-only по умолчанию (`-mcp-write` включает мутации `[MCP]` в `undo_log`), `-mcp-config`, строгая чистота `stdout`, включая `get_workload_forecast` и `quick_command_batch`.

---

## Быстрый старт

```bash
# Требуется Go 1.27.5+ (компилятор C не нужен)
make build

# 1. Запуск TUI (если diary.db нет — откроется мастер настройки)
./ediary

# 2. Или запуск локальных сервисов
./ediary -web      # Web-дашборд и REST API (127.0.0.1:8765)
./ediary -bot      # Telegram-бот + ежедневные напоминания
./ediary -daemon   # Web UI и Telegram-бот в одном процессе
```

Команды проверки и сборки:

```bash
make fmt           # Форматирование Go-кода (gofmt -s -w .)
make check         # check-fmt + vet + check-js + test-race + build
make bench         # Бенчмарки домена и хранилища
./ediary -version  # Версия приложения и схемы БД
```

---

## Основные флаги CLI

| Флаг | Назначение |
| :--- | :--- |
| `-db <path>` | Путь к файлу SQLite (`.db`) или JSON (`.json`) |
| `-lang <en\|ru>` | Временный язык сессии |
| `-year <YYYY/YYYY>` | Выбор учебного года |
| `-period <0..N>` | Фильтр периода (`0` = весь год, `1..N` = конкретный период) |
| `-drafts` | Учитывать черновые/прогнозные оценки |
| `-summary [-format text\|json]` | Сводка строго только для чтения (никогда не создаёт БД) |
| `-export <file>` | Экспорт в `.json`, `.md`, `.obsidian.md`, `.html`, `.csv`, `.ics`, `.zip`, `.wrapped.html`, `.wrapped.md` |
| `-wrapped <file>` | Экспорт автономной карточки Academic Wrapped (`.html` / `.md`, read-only) |
| `-import-cards <file>` / `-export-cards <file>` | Импорт/экспорт карточек SM-2 (Anki `.tsv` или `.md`) |
| `-sync-obsidian <vault>` | Двусторонний синк с Obsidian (`<!-- ediary:hw:ID -->`, `#ediary-card`) |
| `-sync <dir>` | Безоблачный шифрованный LWW-синк (`ediary-sync.enc` + tombstones) |
| `-doctor` (`-doctor-net`) | Read-only диагностика (SQLite, права `0600`, темы, прокси, буфер, таймер) |
| `-service install\|status\|uninstall` | Системный демон macOS LaunchAgent / Linux systemd (`-service-mode daemon\|web\|bot`) |
| `-web-qr` | Вывод компактного Unicode QR-кода для входа в Web UI с телефона |
| `-mcp` / `-mcp-write` / `-mcp-config` | Локальный stdio MCP-сервер (read-only по умолчанию; `encoding/json/v2`) |
| `-dry-run` | Предпросмотр без записи (`-sync`, `-sync-obsidian`, `-service`) |
| `-import <file>` | Импорт из `.json`, `.csv` (UTF-8/CP1251) или `.ics` |
| `-quick-grade <spec>` | `"Предмет:Оценка[:Вес[:[@кат ]Коммент[:draft]]]"` или `"Предмет:!:Текст"` |
| `-add-hw <spec>` | `"Предмет:[Дата\|+Nd\|today\|tomorrow]:[! ][@weekly ][~30m ][#тег ]Задание"` |
| `-add-exam <spec>` | `"Предмет:[Дата\|+Nd\|today\|tomorrow]:[Тип]:[room:Ауд ]Название"` |
| `-log-study <spec>` | `"Предмет:Минуты[:Заметка]"` |
| `-log-attendance <spec>` | `"Предмет:absent\|excused\|sick\|late[:Уроков[:Причина]]"` |
| `-backup [-encrypt -pass <pw>]` | Бэкап с меткой времени (или AES-256-GCM `.ediary.enc`) |
| `-restore <file>` | Восстановление из `.db`, `.json` или `.ediary.enc` |
| `-bot` / `-bot-pair` / `-bot-unpair` | Запуск бота, новый код привязки или отзыв привязанных чатов |
| `-web [-web-addr <host:port>]` | Локальный Web UI и REST API (по умолчанию `127.0.0.1:8765`) |
| `-daemon` | Одновременный запуск Telegram-бота и Web UI |
| `-version` | Показать версию и схему |

```bash
./ediary -summary -format json
./ediary -quick-grade "Математика:4.5:2:@test Коллоквиум"
./ediary -add-hw "Информатика:+3d:! @weekly ~45m #algo Задачи на ДП"
./ediary -export ~/Obsidian/study.obsidian.md
./ediary -backup -encrypt -pass "strong-passphrase"
```

---

## Конфигурация

Настройки хранятся в **`~/.config/ediary/config.json`** (атомарная запись, права `0600`). Секретные токены **никогда** не сохраняются внутри `diary.db`.

Переменные окружения:
- `EDIARY_TG_TOKEN` — переопределяет `telegram.token`
- `EDIARY_WEB_TOKEN` — переопределяет `web.token` (иначе при каждом запуске создаётся случайный токен)
- `EDIARY_BACKUP_PASS` — пароль для шифрования и восстановления `.ediary.enc`

---

## Цветовые темы

- **TUI (16 встроенных + свои в `themes.json`):** `auto`, `light`, `dark`, `gruvbox-dark`, `gruvbox-light`, `catppuccin-latte`, `catppuccin-mocha`, `nord`, `tokyo-night`, `dracula`, `solarized-dark`, `solarized-light`, `rose-pine`, `rose-pine-dawn`, `everforest-dark`, `kanagawa`. Переключение — клавиша `t`.
- **Web UI (15 встроенных):** те же палитры (кроме `auto`) в выпадающем списке внизу боковой панели, сохраняются в `localStorage`.

---

## Горячие клавиши

| TUI | Web UI | Действие |
| :--- | :--- | :--- |
| `1`–`8`, `Tab` | `g d / g g / g h / g e / g s / g t / g f / g r / g a` | Переключение разделов |
| `D` → `w` | `g p` | План на день / **Адаптивный план на 7 дней** |
| `Ctrl+F` | `Cmd/Ctrl+K` | Глобальный поиск и быстрый ввод |
| `:` / `Ctrl+P` | `Cmd/Ctrl+K` | Командная палитра |
| `u` / `Ctrl+R` / `U` | `u` / кнопка Undo | Отмена / повтор / история изменений |
| `c` / `G` / `I` | Вкладки статистики | Калькулятор What-If / планировщик GPA / карточка предмета |
| `E` / `K` / `A` / `M` | Разделы меню | Повтор SM-2 / календарь / посещаемость / замечания |
| `t` / `L` / `?` | Боковая панель / `?` | Смена темы / язык EN↔RU / справка |

---

## Архитектура

```text
cmd/ediary/            # Точка входа CLI, флаги, онбординг и восстановление БД
internal/domain/       # Агрегат Diary (schema v16), математика Value100, SM-2 v2 + FSRS-6 (fsrs.go), Reading Pacer (reading.go), PinnedTimebox, TimeCalibration, Forecast, WeeklyReview, Wrapped, WeekStudyPlan
internal/service/      # Общие клиент-независимые операции (оценки, таймер, undo, planner)
internal/storage/      # SQLite WAL, JSON, AES-256-GCM бэкапы, CSV/ICS/HTML/Obsidian/ZIP
internal/tui/          # TUI на Bubble Tea v2, оверлеи, 16+ тем, viewCache
internal/web/          # Встроенный HTTP-сервер, REST API /api/v1/*, SSE
internal/web/assets/   # Vanilla HTML/CSS/JS SPA без сборки (15 тем, вкладка Planner)
internal/bot/           # Telegram-бот без сторонних библиотек, привязка, мастера, /plan /goal /health /undo
internal/mcp/          # Локальный MCP-сервер поверх stdio (JSON-RPC 2.0, read-only по умолчанию, -mcp-write)
internal/quickcmd/     # Единый парсер команд быстрого ввода (CLI, TUI, Web, Bot, MCP)
internal/config/       # Загрузка и сохранение config.json (0600)
internal/i18n/         # Словари локализации EN/RU
internal/clipboard/    # Системный буфер обмена
internal/notify/       # OS-уведомления, хуки событий, открытие ссылок
```

Подробное руководство по всем экранам, формулам и сценариям работы — в **[USER_GUIDE.md](USER_GUIDE.md)**.

## Локальный MCP-сервер (`-mcp`)

Подключайте локальный дневник к Claude Desktop, Cursor, Gemini CLI и любым MCP-клиентам поверх `stdio` (JSON-RPC 2.0) без облака и сторонних библиотек:

```bash
# Сгенерировать готовый JSON-сниппет mcpServers
./ediary -mcp-config

# Строго read-only режим (по умолчанию, не создаёт отсутствующую БД)
./ediary -mcp -db /path/to/diary.db

# Явное разрешение инструментов записи (метки [MCP] в undo_log)
./ediary -mcp -mcp-write -db /path/to/diary.db
```

- **12 read-only инструментов:** `get_summary`, `get_health_and_insights`, `list_grades`, `list_homeworks`, `list_exams`, `get_schedule`, `get_week_plan`, `calc_what_if`, `list_review_cards` (с `retrievability`, `stability`, `difficulty`, `algorithm`), `search_diary`, `get_workload_forecast`, `list_reading`.
- **9 инструментов записи (только с `-mcp-write`):** `add_grade`, `add_homework`, `toggle_homework`, `add_review_card`, `log_study_session`, `quick_command`, `quick_command_batch`, `log_reading_progress`, `undo_last`.
- **7 инструментов записи (`-mcp-write`):** `add_grade`, `add_homework`, `toggle_homework`, `add_review_card`, `log_study_session`, `quick_command`, `undo_last`.
- **5 ресурсов:** `ediary://summary`, `ediary://schedule/today`, `ediary://plan/week`, `ediary://review/due`, `ediary://exams/tracks`.
- **3 промпта:** `weekly_study_coach`, `exam_prep_audit`, `flashcards_from_notes`.

## Лицензия

MIT — см. [LICENSE](LICENSE).
