# ediary — Локальный учебный дневник для школы, вуза и семьи

**ediary v7.0.1** — бесплатное локальное приложение для школьников, студентов и родителей. Все оценки, расписание, домашние задания, фото доски и учебный прогресс хранятся прямо на вашем компьютере — **без облаков, подписок и рекламы**.

- **Сайт и скачивание:** https://sipocheno.github.io/ediary/
- **Полная документация (RU / EN):** https://sipocheno.github.io/ediary/#/docs/getting-started
- **Безопасность и модель угроз:** [SECURITY.md](SECURITY.md)

## Что нового в v7.0.1

- **Спокойный редизайн без ИИ-штампов:** строгая иерархия поверхностей с тонкими границами `1px`, табличные цифры, бумажная светлая и графитовая тёмная темы, единая визуальная система в приложении, на сайте и в документации.
- **Школа, Вуз и Семья:**
  - **Школа:** синхронизация с **«Петербургским образованием»** (`dnevnik2.petersburgedu.ru`) и **«Моей школой» / МЭШ** (`school.mos.ru`, `myschool.mosreg.ru`, свой URL), плюс бета-интеграции с **Дневник.ру**, **ЭлЖур** и **Сетевым Городом**.
  - **Вуз / БРС:** 100-балльная балльно-рейтинговая система (настраиваемые пороги 60/75/90), экзамен / зачёт / дифзачёт, контрольные точки (модули, лабораторные, коллоквиумы), даты сессии и пересдачи.
  - **Семья:** единый read-only экран с лентой оценок и замечаний (`!`), ближайшими контрольными/ДЗ и предметами риска по всем изолированным профилям (`profiles/*.db`).
- **Улучшенное распознавание фото доски (OCR) и разбор подзадач:** двухпроходная предобработка с автоинверсией тёмных досок (Apple Vision Rev.3 / WinRT / Tesseract `--oem 1 --psm 6`), склейка разорванных строк и расширенный парсер действий.
- **Печать ведомости оценок:** выбор периода (конкретная четверть/семестр либо за всё время со всеми итоговыми оценками и общим средним баллом) — **без замечаний**.
- **Офлайн-PWA с очередью записи (Outbox) и Web Push (VAPID):** отмечайте ДЗ, добавляйте заметки и сжимаемые фото доски без связи в школе — очередь синхронизируется автоматически. Уведомления на телефоне включаются одной кнопкой без `@BotFather`.
- **Шифрование `secrets.json` и Safe Mode:** при включённом PIN секреты шифруются на диске (**Argon2id + AES-256-GCM**); при сбоях пишутся санитизированные crash-логи в `crashes/` с автоматическим запуском **Safe Mode**.
- **Единая система тем:** 18 тем + `auto` в одном файле `internal/themes/themes.json` для Web UI и TUI.
- **Полная документация на сайте:** переработана и перенесена из `USER_GUIDE.md` в раздел документации сайта (`site/`).

## Установка

Скачайте установщик для вашей системы на [сайте](https://sipocheno.github.io/ediary/) или в [GitHub Releases](../../releases/latest):

| Система | Файл |
| :--- | :--- |
| **macOS (Apple Silicon / Intel)** | `ediary-v7.0.1-darwin-arm64.dmg` / `ediary-v7.0.1-darwin-amd64.dmg` |
| **Windows (64-bit)** | `ediary-v7.0.1-windows-amd64-setup.exe` / `ediary-v7.0.1-windows-amd64-desktop.exe` |
| **Linux (64-bit)** | `ediary-v7.0.1-linux-amd64.AppImage` / `ediary-v7.0.1-linux-amd64.deb` / `ediary-v7.0.1-linux-amd64-desktop.tar.gz` |
| **Android (8.0+ / API 26+)** | `ediary-v7.0.1-android-arm64.apk` / `ediary-v7.0.1-android-universal.apk` |

Либо используйте быстрые скрипты установки (на macOS скрипт автоматически снимает карантин Gatekeeper):

```bash
# macOS / Linux
curl -fsSL https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.sh | bash

# Windows (PowerShell)
irm https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.ps1 | iex
```

*(Готовые шаблоны манифестов лежат в `packaging/`, но в Homebrew, Winget, AUR и Flathub пакеты пока не опубликованы — установка идёт напрямую из GitHub Releases.)*

## Для разработчиков

```bash
make frontend-check   # проверка и сборка Web UI (bun)
make site-check       # проверка и сборка сайта и документации (site/)
make build-cli        # чистый headless CLI (CGO_ENABLED=0)
make build-desktop    # нативное десктоп-приложение (Wails v3)
make check            # полная проверка проекта
```

Схема БД: **`v21`** (безопасные миграции **`v18 → v19 → v20 → v21`**). Лицензия: [MIT](LICENSE).

## Документация

- [Онлайн-документация (RU / EN)](https://sipocheno.github.io/ediary/#/docs/getting-started)
- [English README (README.md)](README.md)
- [Политика безопасности и дисклеймер (SECURITY.md)](SECURITY.md)
- [Архитектура проекта (GEMINI.md)](GEMINI.md)
