# FUTURE.md — Дорожная карта ediary v7.2

Базовая версия кода: **v7.2.0** (`schema v22`). Реализованы все программные пункты **v7.1** и **v7.2** (парсинг порталов + фикстуры, история изменений оценок, баннер истёкшей сессии, расширенный ICS с `VALARM`, тихие часы и **автопланировщик вечернего дайджеста** на ПК/Android, защита `POST /api/v1/sync/peer` + **UI TOFU TLS fingerprint pinning**, глобальные UUID **`sync_uid`** в схеме **v22**, **двусторонняя синхронизация CalDAV**, **офлайн-OCR Tesseract4Android 4.9.0** на Android, focus-trap/ARIA-аудит диалогов, WCAG AA для всех 18 тем, Playwright E2E **12/12** и живая проверка APK на Android 17).

Ниже — оставшиеся внешние/полевые задачи для **ediary v7.2** и **v8.0**.

---

## v7.2 — Полевая проверка, надёжность и релизная инфраструктура

### 1. Продвижение порталов из Beta в Stable на реальных данных
- [ ] **Дневник.ру (`dnevnikru`), ЭлЖур (`eljur`), Сетевой Город (`netcity`):** собрать обезличенные дампы (`-provider-dump` / кнопка в настройках) от реальных пользователей каждого портала, сверить форматы весов, итоговых оценок, замечаний и ФИО учителей, и только после подтверждения снять флаг `Beta: true`.
- [ ] **Реальный silent-refresh токена на Android и ПК:** проверить автоматическое обновление истёкшего JWT через сохранённые cookie `esia.gosuslugi.ru` на реальном устройстве с `spb` и `mes` (без ручного повторного ввода пароля).

### 2. Android-релиз и проверка на живом устройстве
- [ ] **Постоянный keystore в GitHub Secrets:** один раз выполнить `./scripts/gen-android-keystore.sh` и сохранить `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD` в настройках репозитория, чтобы APK обновлялись **поверх** без удаления (подтверждено на телефоне: при несовпадении подписи Android возвращает `INSTALL_FAILED_UPDATE_INCOMPATIBLE`).
- [x] **Живая прогонка по USB (`adb`) на Android-телефоне (Nothing Phone A059, Android 17, `arm64-v8a`):** cold launch 1158 мс, `SyncWorker` активен в `JobScheduler`, 0 крашей/исключений, проверены онбординг, обзор, карточки оценок с `!`, нижняя навигация; фактический размер **`libwails.so` — 23.3 МБ** (APK `arm64-v8a` — 37 МБ с `libtesseract.so` 4.0 МБ и `libleptonica.so` 2.7 МБ). *(Ручная проверка камеры, QR-сканера и `BiometricPrompt` — по желанию пользователя).*
- [x] **Офлайн-распознавание текста прямо на Android:** подключён нативный движок **`tesseract4android:4.9.0`** (`AndroidOCR.kt` + JS-мост `ediaryAndroid.recognizeOCR`, RU/EN `tessdata_fast` в `<filesDir>/ocr-models/tessdata/`).
- [x] **Автоматический вечерний планировщик дайджеста на ПК/Android:** `service.DigestScheduler` автоматически отправляет `BuildTomorrowDigest` в `evening_digest_time` (1 раз в сутки, учитывая тихие часы) на ПК и Android.

### 3. Синхронизация и безопасность
- [x] **Глобальные UUID (`sync_uid`) для офлайн-создания записей:** миграция схемы **v22**, `sync_uid` во всех 13 синхронизируемых сущностях, `entity_uid`/`tombstone_key` в `sync_tombstones`, слияние без коллизий `ID=1` в `MergeDiariesLWW`.
- [x] **UI для TOFU fingerprint при HTTPS-синхронизации:** сохранение `tls_fingerprint` в `localStorage` по origin, отправка `expected_fingerprint`, код `tls_fingerprint_mismatch` (409) от сервера и баннер с подтверждением «Доверять новому сертификату».
- [ ] **Проверка PWA и Web Push на реальном HTTPS-стенде:** код `sw.js` (без кеширования `/api/*`) и Web Push проверены локально; осталось прогнать за `tailscale serve` / Caddy с настоящим TLS-сертификатом на iOS Safari и Android Chrome.
- [x] **Двусторонний CalDAV:** чистый Go-пакет `internal/caldav/` (`REPORT`/`PUT`/`DELETE`, Basic Auth через `internal/secrets`), API `/api/v1/caldav/*`, UI `CalDAVSyncPanel`, LWW + сохранение внешних UID и tombstones.

### 4. Качество и тестирование
- [x] **Полный прогон Playwright E2E (`make test-e2e`):** **12/12 passed** (включая сценарии №10 `390×844`, №11 «Вуз / БРС» и «Семья», и №12 панель CalDAV + закрытие диалогов по `Escape`).
- [x] **Клавиатурная навигация и screen-reader аудит (a11y):** добавлены focus-trap, перенос и возврат фокуса в `Modal.tsx`, `role="status"`/`role="alert"` + `aria-live="polite"` на `ToastStack`, `ariaLabel` на `ToggleSwitch`, `role="dialog"`/`aria-modal` на `CommandPalette` и `QuickCapture`. *(Финальный ручной прогон с VoiceOver/TalkBack — при релизном QA).*

---

## v8.0 — Платформы, подпись и пакетные менеджеры

### 5. Нативная сборка под iOS / iPadOS
- Вынести общий контракт `internal/mobile/` для Android и iOS (Wails v3), подключить Apple Vision OCR на iOS, Keychain, Share Sheet, `UNUserNotificationCenter` и фоновые задачи `BGAppRefreshTask`.
- Виджеты на рабочий стол iOS и Android («Следующий урок», «Ближайшее ДЗ», «Средний балл»).

### 6. Официальная подпись и дистрибуция
- **macOS:** сертификат Apple Developer ID + нотаризация (`notarytool` + `stapler`) для запуска без предупреждений Gatekeeper.
- **Windows:** подпись кода (Authenticode / EV-сертификат) для отсутствия SmartScreen.
- **Пакетные менеджеры:** после появления подписанных релизов опубликовать манифесты из `packaging/` в **Homebrew Cask tap**, **Winget**, **AUR (`ediary-bin`)** и **Flathub**.
- **Linux arm64:** добавить сборку `.AppImage` / `.deb` для ARM64 (Raspberry Pi, Asahi Linux, ARM-серверы).

### 7. ИИ-функции (строго локально / opt-in)
- Локальная LLM-обёртка (Ollama / llama.cpp или MCP): разбор сложных фото доски и рукописных записей, генерация карточек повторения (FSRS-6) из конспектов и объяснение формулы среднего балла — без отправки данных во внешние облака по умолчанию.
