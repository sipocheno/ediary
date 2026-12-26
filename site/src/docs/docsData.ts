export type Lang = "ru" | "en";

export interface DocBlock {
  type: "p" | "h2" | "ul" | "ol" | "code" | "note" | "warn" | "table";
  id?: string;
  text?: string;
  items?: string[];
  lang?: string;
  code?: string;
  headers?: string[];
  rows?: string[][];
}

export interface DocPage {
  slug: string;
  category: string;
  title: Record<Lang, string>;
  summary: Record<Lang, string>;
  blocks: Record<Lang, DocBlock[]>;
}

export const DOC_CATEGORIES: Array<{ id: string; label: Record<Lang, string> }> = [
  { id: "start", label: { ru: "Начало работы", en: "Getting Started" } },
  { id: "modes", label: { ru: "Порталы, Семья и Вуз", en: "Portals, Family & University" } },
  { id: "daily", label: { ru: "Ежедневная учёба", en: "Daily Workflows" } },
  { id: "advanced", label: { ru: "Расширенный режим", en: "Advanced Mode" } },
  { id: "sync", label: { ru: "Телефон и синхронизация", en: "Phone & Sync" } },
  { id: "security", label: { ru: "Безопасность и переезд", en: "Security & Recovery" } },
  { id: "dev", label: { ru: "Для продвинутых", en: "CLI, TUI & Developers" } },
];

export const DOC_PAGES: DocPage[] = [
  {
    slug: "getting-started",
    category: "start",
    title: { ru: "Установка и первый запуск", en: "Installation & First Launch" },
    summary: {
      ru: "Как скачать, установить и открыть ediary на macOS, Windows и Linux — через установщики или пакетные менеджеры.",
      en: "Install ediary on macOS, Windows, and Linux via native installers or package managers.",
    },
    blocks: {
      ru: [
        {
          type: "p",
          text: "ediary работает прямо на вашем компьютере без облачных аккаунтов, рекламы и подписок. Все учебные данные хранятся локально в базе SQLite.",
        },
        { type: "h2", id: "installers", text: "Готовые установщики" },
        {
          type: "ul",
          items: [
            "macOS (Apple Silicon / Intel): скачайте .dmg, откройте и перетащите ediary.app в папку «Программы» (Applications).",
            "Windows (x64): запустите ediary-v7.0.0-windows-amd64-setup.exe (или портативный -desktop.exe).",
            "Linux (x64): используйте портативный .AppImage, пакет .deb (sudo dpkg -i ...) либо архив .tar.gz.",
            "Android (8.0+ / API 26+): скачайте ediary-v7.0.0-android-arm64.apk (или universal.apk) и установите напрямую на телефон.",
          ],
        },
        { type: "h2", id: "pkg-managers", text: "Пакетные менеджеры" },
        {
          type: "p",
          text: "Предпочитаете автоматические обновления через менеджер пакетов? Выберите команду для вашей системы:",
        },
        { type: "code", lang: "bash", code: "brew install --cask sipocheno/tap/ediary" },
        { type: "code", lang: "powershell", code: "winget install sipocheno.ediary" },
        { type: "code", lang: "bash", code: "yay -S ediary-bin   # Arch Linux (AUR)" },
        { type: "code", lang: "bash", code: "flatpak install flathub io.github.sipocheno.ediary" },
        { type: "h2", id: "scripts", text: "Быстрые скрипты (без карантина macOS)" },
        {
          type: "code",
          lang: "bash",
          code: "curl -fsSL https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.sh | bash",
        },
        {
          type: "code",
          lang: "powershell",
          code: "irm https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.ps1 | iex",
        },
        {
          type: "warn",
          text: "Если macOS показывает предупреждение о непроверенном разработчике (ad-hoc подпись), перейдите в «Системные настройки → Конфиденциальность и безопасность → Открыть всё равно» либо выполните скрипт установки выше. На Windows в окне SmartScreen нажмите «Подробнее → Выполнить в любом случае».",
        },
        { type: "h2", id: "onboarding", text: "Первый запуск" },
        {
          type: "ol",
          items: [
            "Откройте ediary двойным кликом — откроется нативное окно приложения без терминала.",
            "Выберите формат обучения: «Школа» или «Вуз / БРС».",
            "Подключите электронный дневник, импортируйте CSV, начните вести чистый дневник вручную или откройте демо-режим.",
          ],
        },
      ],
      en: [
        {
          type: "p",
          text: "ediary runs entirely on your computer with zero cloud accounts, ads, or subscriptions. All academic records stay locally in SQLite.",
        },
        { type: "h2", id: "installers", text: "Native Installers" },
        {
          type: "ul",
          items: [
            "macOS (Apple Silicon / Intel): open the .dmg and drag ediary.app into Applications.",
            "Windows (x64): run ediary-v7.0.0-windows-amd64-setup.exe (or portable -desktop.exe).",
            "Linux (x64): launch the portable .AppImage, install .deb (sudo dpkg -i ...), or unpack .tar.gz.",
          ],
        },
        { type: "h2", id: "pkg-managers", text: "Package Managers" },
        { type: "code", lang: "bash", code: "brew install --cask sipocheno/tap/ediary" },
        { type: "code", lang: "powershell", code: "winget install sipocheno.ediary" },
        { type: "code", lang: "bash", code: "yay -S ediary-bin   # Arch Linux (AUR)" },
        { type: "code", lang: "bash", code: "flatpak install flathub io.github.sipocheno.ediary" },
        { type: "h2", id: "scripts", text: "Quick Install Scripts" },
        {
          type: "code",
          lang: "bash",
          code: "curl -fsSL https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.sh | bash",
        },
        {
          type: "code",
          lang: "powershell",
          code: "irm https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.ps1 | iex",
        },
        {
          type: "warn",
          text: "On macOS, ad-hoc signed builds may trigger Gatekeeper: open System Settings → Privacy & Security → Open Anyway, or use install.sh to strip quarantine automatically. On Windows, click More info → Run anyway.",
        },
      ],
    },
  },
  {
    slug: "portals",
    category: "modes",
    title: { ru: "Подключение школьных порталов", en: "School Portal Integrations" },
    summary: {
      ru: "Поддерживаемые порталы, вход через встроенный браузер или cURL, и как работает безопасная неразрушающая синхронизация.",
      en: "Supported portals, native WebView login or cURL fallback, and non-destructive merge rules.",
    },
    blocks: {
      ru: [
        {
          type: "table",
          headers: ["Портал", "Адрес", "Статус"],
          rows: [
            ["Петербургское образование", "dnevnik2.petersburgedu.ru", "Стабильно"],
            ["Моя школа / МЭШ", "school.mos.ru, myschool.mosreg.ru, свой URL", "Стабильно"],
            ["Дневник.ру", "dnevnik.ru", "Бета"],
            ["ЭлЖур", "eljur.ru", "Бета"],
            ["Сетевой Город. Образование", "sgo.egov66.ru", "Бета"],
          ],
        },
        { type: "h2", id: "login", text: "Способы входа" },
        {
          type: "p",
          text: "В настольной версии откройте «Настройки → Школьный дневник» и нажмите «Подключить». Встроенное окно браузера сохраняет сессию ЕСИА (Госуслуги) между перезапусками — вводить пароль каждый день не придётся.",
        },
        {
          type: "note",
          text: "В веб-версии или если окно входа не открылось, нажмите «Альтернативный вход (токен или cURL)» и вставьте X-JWT-Token или команду Copy as cURL из инструментов разработчика браузера.",
        },
        { type: "h2", id: "merge-rules", text: "Что никогда не перезаписывается при обновлении" },
        {
          type: "ul",
          items: [
            "Галочки выполнения ДЗ, ваши подзадачи, теги и личные заметки.",
            "Прикреплённые фото и файлы (хранятся офлайн до 15 МБ на файл).",
            "Прогнозные оценки («Что если»), цели по предметам и замороженные периоды.",
            "Записи «Моих занятий», карточки SM-2/FSRS-6 и треки подготовки к экзаменам.",
            "Каждая синхронизация пишется одним шагом [SYNC] в историю изменений и откатывается одним кликом.",
          ],
        },
      ],
      en: [
        {
          type: "table",
          headers: ["Portal", "URL", "Status"],
          rows: [
            ["Petersburg Education", "dnevnik2.petersburgedu.ru", "Stable"],
            ["My School / MES", "school.mos.ru, myschool.mosreg.ru, custom", "Stable"],
            ["Dnevnik.ru", "dnevnik.ru", "Beta"],
            ["ElJur", "eljur.ru", "Beta"],
            ["NetCity Education", "sgo.egov66.ru", "Beta"],
          ],
        },
        { type: "h2", id: "login", text: "Sign-in Methods" },
        {
          type: "p",
          text: "Open Settings → School Portal and click Connect. The native system WebView keeps your ESIA/portal cookies persistently across restarts. Headless/browser users can use the Token / cURL fallback.",
        },
        {
          type: "note",
          text: "Portal sync is strictly non-destructive: completion checkboxes, subtasks, personal notes, attachments, draft marks, activities, flashcards, and frozen periods are never overwritten. Every sync is recorded as one undoable [SYNC] entry.",
        },
      ],
    },
  },
  {
    slug: "family-and-university",
    category: "modes",
    title: { ru: "Профили, режим «Семья» и «Вуз / БРС»", en: "Profiles, Family & University Modes" },
    summary: {
      ru: "Изолированные базы профилей для родителей с несколькими детьми и полноценная 100-балльная БРС для студентов.",
      en: "Isolated multi-child profiles with Family Overview and full 100-point BRS mode for university students.",
    },
    blocks: {
      ru: [
        { type: "h2", id: "profiles", text: "Изолированные профили" },
        {
          type: "p",
          text: "Каждый профиль хранится в собственном файле SQLite внутри папки profiles/. Оценки, расписание и домашние задания разных учеников никогда не смешиваются.",
        },
        { type: "h2", id: "family", text: "Сводный экран «Семья»" },
        {
          type: "p",
          text: "Как только создано 2 или более профиля, в боковом меню автоматически появляется раздел «Семья». В режиме чтения он объединяет:",
        },
        {
          type: "ul",
          items: [
            "Карточки успеваемости по каждому ребёнку (средний балл, предметы на грани, ближайшие экзамены и пропуски за 30 дней).",
            "Единую хронологическую ленту новых оценок и замечаний (!) за последние 14 дней с тегом профиля.",
            "Общий список ближайших контрольных и ДЗ на 7 дней.",
            "Мгновенный переход внутрь нужного профиля по клику на любую запись.",
          ],
        },
        { type: "h2", id: "university", text: "Режим «Вуз / Студент» (БРС)" },
        {
          type: "p",
          text: "В «Настройки → Основное → Формат обучения» можно переключить профиль в режим «Вуз / БРС». В этом режиме автоматически включается семестровая структура и скрываются школьные разделы (аттестат, ЕГЭ/ОГЭ, замечания).",
        },
        {
          type: "ul",
          items: [
            "100-балльная балльно-рейтинговая система (БРС) с настраиваемыми порогами перевода (по умолчанию 60 / 75 / 90).",
            "Типы аттестации по каждой дисциплине: экзамен, зачёт (зачёт / незачёт) и дифференцированный зачёт.",
            "Контрольные точки: модули, лабораторные, коллоквиумы, тесты — с наглядным прогресс-баром допуска к сессии.",
            "Учёт пересдач, дат экзаменов и аудиторий сессии.",
          ],
        },
      ],
      en: [
        { type: "h2", id: "profiles", text: "Isolated Profiles" },
        {
          type: "p",
          text: "Each student profile lives in its own SQLite database inside profiles/, guaranteeing zero cross-contamination.",
        },
        { type: "h2", id: "family", text: "Family Overview" },
        {
          type: "p",
          text: "When 2+ profiles exist, the Family tab automatically appears in the sidebar with per-student summary cards, a unified 14-day feed of grades and remarks, upcoming exams/homework for the next 7 days, and 1-click profile switching.",
        },
        { type: "h2", id: "university", text: "University / BRS Mode" },
        {
          type: "p",
          text: "Switch any profile to University in Settings → General to enable semester structure, 100-point BRS tracking (customizable 60/75/90 cutoffs), exam/credit/diff-credit types, control points (modules, labs, colloquiums), session dates/rooms, and retake counters — while automatically hiding school-only modules.",
        },
      ],
    },
  },
  {
    slug: "grades-and-print",
    category: "daily",
    title: { ru: "Оценки, замечания и печать ведомости", en: "Grades, Remarks & Print Reports" },
    summary: {
      ru: "Взвешенные оценки, калькулятор «Что если», изоляция замечаний (!) и печать ведомости за период или за весь год.",
      en: "Weighted grading, live What-If calculator, isolated remarks (!), and clean printable grade sheets.",
    },
    blocks: {
      ru: [
        { type: "h2", id: "whatif", text: "Калькулятор «Что если»" },
        {
          type: "p",
          text: "Напротив любого предмета в разделе «Оценки» нажмите иконку калькулятора и добавляйте предполагаемые оценки — средний балл пересчитается мгновенно с точностью до сотых (Value100, без ошибок округления с плавающей точкой).",
        },
        { type: "h2", id: "remarks", text: "Замечания (!)" },
        {
          type: "p",
          text: "Замечания отображаются в таблице оценок аккуратным бейджем «!» (клик открывает текст, дату и тему урока) и в отдельной вкладке «Замечания». Они никогда не влияют на средний балл, GPA и калькулятор «Что если».",
        },
        { type: "h2", id: "print", text: "Печать ведомости оценок (PDF / A4)" },
        {
          type: "p",
          text: "Нажмите кнопку принтера в разделе «Оценки», чтобы открыть окно выбора периода:",
        },
        {
          type: "ul",
          items: [
            "За всё время: выводит оценки, средний балл, итоговые оценки за каждую четверть / триместр / семестр и годовую оценку.",
            "За конкретный период: выводит оценки и средний балл выбранной четверти/полугодия, итог за этот период и годовую оценку.",
            "Замечания в печатную ведомость не включаются — документ остаётся аккуратным и официальным.",
          ],
        },
      ],
      en: [
        { type: "h2", id: "whatif", text: "What-If Calculator" },
        {
          type: "p",
          text: "Click the calculator icon next to any subject to simulate upcoming marks with exact hundredths math (zero floating-point drift).",
        },
        { type: "h2", id: "remarks", text: "Remarks (!)" },
        {
          type: "p",
          text: "Remarks appear as compact '!' badges in the grade table and in the dedicated Remarks view. They never affect averages, GPA, or What-If projections.",
        },
        { type: "h2", id: "print", text: "Printable Grade Sheets" },
        {
          type: "p",
          text: "Click the printer icon in Grades to print either a single quarter/semester or all periods (showing every quarter/semester final grade, year grade, and weighted average). Remarks are never included in printed grade sheets.",
        },
      ],
    },
  },
  {
    slug: "homework-and-ocr",
    category: "daily",
    title: { ru: "ДЗ, фото доски (OCR) и разбор подзадач", en: "Homework, Chalkboard OCR & Smart Subtasks" },
    summary: {
      ru: "Вставка скриншотов по Cmd/Ctrl+V, улучшенное офлайн-распознавание текста с тёмных досок и умное разделение заданий на чеклист.",
      en: "Clipboard image paste, improved dark-chalkboard offline OCR, and smart checklist splitting.",
    },
    blocks: {
      ru: [
        { type: "h2", id: "attachments", text: "Вложения и Drag-and-Drop" },
        {
          type: "p",
          text: "Вставляйте скриншоты прямо из буфера обмена (Cmd/Ctrl+V) или перетаскивайте файлы на карточку задания. Лимит — 15 МБ на файл, все вложения хранятся офлайн и не удаляются при синхронизации с порталом.",
        },
        { type: "h2", id: "ocr", text: "Распознавание фото доски (100% офлайн)" },
        {
          type: "p",
          text: "ediary автоматически готовит фото к распознаванию: переводит в градации серого, растягивает контраст, повышает резкость, увеличивает мелкие снимки и инвертирует тёмные школьные доски (белый мел на зелёном или чёрном фоне).",
        },
        {
          type: "ul",
          items: [
            "macOS: встроенный Apple Vision (Revision 3) с явным приоритетом ru-RU / en-US и двухпроходным сравнением через CoreImage.",
            "Windows: Windows.Media.Ocr (WinRT) с автоматическим fallback на Tesseract.",
            "Linux / CLI: Tesseract OCR (--oem 1 --psm 6) с предобработкой и автоинверсией тёмных досок.",
          ],
        },
        {
          type: "note",
          text: "Распознанный текст и исходные изображения никогда не покидают ваш компьютер и не записываются в диагностические логи.",
        },
        { type: "h2", id: "subtasks", text: "Умное разделение на подзадачи и контрольные" },
        {
          type: "p",
          text: "Парсер автоматически убирает заголовки («Д/з:», «HW:»), склеивает разорванные переносами строки после OCR и аккуратно разбивает длинные задания по нумерации, точкам с запятой, ссылкам и глаголам действий (прочитать, ответить, выучить, начертить, заполнить и др.).",
        },
        {
          type: "p",
          text: "При обнаружении контрольной, самостоятельной, диктанта, сочинения или лабораторной (с фильтром ложных срабатываний вроде «работа над ошибками» или «подписать тетрадь для к/р») появляется подсказка для добавления в экзамены в 1 клик.",
        },
        { type: "h2", id: "activities", text: "Внешкольные занятия («Мои занятия»)" },
        {
          type: "p",
          text: "Добавляйте репетиторов, кружки, тренировки и курсы в разделе «Расписание». Они не конфликтуют с синхронизацией школы, попадают в печать A4, PNG-обои на телефон, ICS-календарь и учитываются в плане на 7 дней.",
        },
      ],
      en: [
        { type: "h2", id: "attachments", text: "Attachments & Paste" },
        {
          type: "p",
          text: "Paste screenshots directly with Cmd/Ctrl+V or drag-and-drop files onto homework cards (up to 15 MB per file, stored offline).",
        },
        { type: "h2", id: "ocr", text: "Offline Chalkboard OCR" },
        {
          type: "p",
          text: "Photos are automatically preprocessed: grayscale contrast stretching, sharpening, 2x upscaling for small captures, and dark-board inversion for white chalk on green/black boards. macOS uses Apple Vision Revision 3 (explicit ru-RU/en-US + CoreImage dual-pass); Windows uses WinRT OCR; Linux/CLI uses Tesseract with --oem 1 --psm 6.",
        },
        { type: "h2", id: "subtasks", text: "Smart Subtask Splitter & Test Detector" },
        {
          type: "p",
          text: "Automatically strips headers (HW:/ДЗ:), rejoins soft-wrapped OCR lines, preserves URLs/abbreviations/parenthetical notes, and splits compound homework into actionable checklist items with time estimates.",
        },
      ],
    },
  },
  {
    slug: "advanced-mode",
    category: "advanced",
    title: { ru: "Расширенный режим и все инструменты", en: "Advanced Mode & Power Tools" },
    summary: {
      ru: "Аттестат и медаль, ЕГЭ/ОГЭ, Pomodoro, SM-2/FSRS-6, Reading Pacer, план на 7 дней, рубрики, Drop Lowest N и заморозка периодов.",
      en: "Certificate & medal calc, 15 exam presets, Pomodoro, SM-2/FSRS-6, Reading Pacer, rubrics, Drop Lowest N, and period freezing.",
    },
    blocks: {
      ru: [
        {
          type: "p",
          text: "Включается переключателем «Настройки → Основное → Расширенный режим». Каждый модуль можно включать и выключать отдельно.",
        },
        {
          type: "ul",
          items: [
            "Аналитика: сводка по предметам, распределение весов, динамика по неделям и предметы в зоне риска.",
            "Аттестат и медаль (9 и 11 класс): расчёт итоговых оценок по правилам округления РФ и проверка условий на Золотую и Серебряную медали.",
            "Экзамены (10 пресетов ЕГЭ + 5 пресетов ОГЭ): готовые списки тем, чеклисты и учёт пробников.",
            "Фокус / Pomodoro: настраиваемые пресеты (25/5, 50/10, 15/3 и свои), дневные и недельные цели (0 = выключено), серии и дни отдыха.",
            "Карточки повторения (SM-2 / FSRS-6): два алгоритма на выбор, импорт и экспорт в Anki TSV и Markdown.",
            "Reading Pacer: трекер книг и учебников по страницам/главам с расчётом темпа чтения в день.",
            "План на 7 дней: адаптивное распределение ДЗ, экзаменов и карточек с учётом ваших «Моих занятий».",
            "Итоги недели (Weekly Review): изменение средних баллов, выполненные ДЗ, фокус, просроченные карточки, разбор хвостов и приоритет на следующую неделю.",
            "Посещаемость: отдельный учёт пропусков (Н, Б, У, О), не влияющий на оценки.",
          ],
        },
        { type: "h2", id: "rubrics", text: "Весовые рубрики и отбрасывание худших оценок (Drop Lowest N)" },
        {
          type: "p",
          text: "Для любого предмета можно переключить режим расчёта с обычных весов на категорийные рубрики (например: ДЗ 20%, Тесты 50%, Экзамен 30%) и задать Drop Lowest N — автоматическое исключение N самых низких оценок в периоде.",
        },
        { type: "h2", id: "freeze", text: "Заморозка периодов" },
        {
          type: "p",
          text: "Заморозка завершённой четверти/семестра сохраняет снимок средних баллов и полностью защищает период от случайных правок и перезаписи при синхронизации с порталами.",
        },
      ],
      en: [
        {
          type: "p",
          text: "Toggle Advanced Mode in Settings → General. Every module can also be enabled or disabled individually.",
        },
        {
          type: "ul",
          items: [
            "Analytics, Certificate & Medal calculator (9th/11th grade), 15 EGE/OGE presets.",
            "Pomodoro/Focus with custom presets, daily/weekly goals (0 = disabled), streaks, and rest weekdays.",
            "SM-2 & FSRS-6 spaced repetition cards with Anki TSV / Markdown import & export.",
            "Reading Pacer, 7-day Adaptive Planner, Weekly Review, Attendance, and Undo History.",
            "Syllabus Rubrics (percentage category weights) & Drop Lowest N per subject.",
            "Period Freezing to lock completed terms against edits and portal sync changes.",
          ],
        },
      ],
    },
  },
  {
    slug: "phone-and-sync",
    category: "sync",
    title: { ru: "Телефон, офлайн-очередь, Web Push и синхронизация", en: "Phone PWA, Offline Outbox, Web Push & Sync" },
    summary: {
      ru: "Офлайн-работа в школе с очередью записи, уведомления без Telegram, облачная папка, Obsidian, ICS-календарь и Telegram-бот.",
      en: "Offline-first PWA write queue, native VAPID Web Push, encrypted cloud folder sync, Obsidian, live ICS calendar, and Telegram bot.",
    },
    blocks: {
      ru: [
        { type: "h2", id: "pwa", text: "Офлайн-PWA с очередью записи (Outbox)" },
        {
          type: "ol",
          items: [
            "Откройте «Настройки → Телефон» и включите «Доступ по локальной сети».",
            "Отсканируйте QR-код камерой телефона в домашней сети Wi-Fi и нажмите «На экран Домой».",
            "В школе без связи с домашним ПК вы можете отмечать ДЗ выполненными, добавлять задания, заметки и сжимаемые фото доски — все изменения попадают в очередь Outbox в IndexedDB.",
            "При возвращении в домашний Wi-Fi (или через Tailscale) изменения автоматически отправляются на компьютер, а статус меняется с «Офлайн · N изм. ждут отправки» на «Синхронизировано».",
          ],
        },
        { type: "h2", id: "webpush", text: "Простые уведомления на телефоне (Web Push)" },
        {
          type: "p",
          text: "В «Настройки → Телефон» нажмите «Включить пуши» — уведомления о новых оценках, замечаниях и дедлайнах приходят напрямую в установленную PWA по стандарту RFC 8291 / VAPID без регистрации бота в Telegram.",
        },
        {
          type: "note",
          text: "На iPhone/iPad (iOS 16.4+) сначала добавьте ediary через «Поделиться» → «На экран Домой», затем откройте иконку с главного экрана и включите уведомления.",
        },
        { type: "h2", id: "cloud", text: "Шифрованная синхронизация через облачную папку" },
        {
          type: "p",
          text: "Укажите папку iCloud Drive, Яндекс Диска, Google Диска, OneDrive или Syncthing в «Настройки → Данные и копии». ediary сохраняет и объединяет шифрованный пакет ediary-sync.enc (AES-256-GCM + PBKDF2-SHA256) по правилам Last-Write-Wins с учётом удалений (tombstones).",
        },
        { type: "h2", id: "obsidian", text: "Синхронизация с Obsidian" },
        {
          type: "p",
          text: "Двусторонняя синхронизация заметок и ДЗ с вашим хранилищем Obsidian доступна через CLI:",
        },
        { type: "code", lang: "bash", code: "ediary -sync-obsidian ~/Documents/ObsidianVault --dry-run" },
        { type: "h2", id: "ics", text: "Живой ICS-календарь" },
        {
          type: "p",
          text: "Выпустите изолированную read-only ссылку в «Настройки → Данные и копии» и добавьте её в Apple Calendar, Google Calendar или Outlook. В календарь попадают школьные уроки, «Мои занятия», экзамены и сроки ДЗ.",
        },
        { type: "h2", id: "telegram", text: "Telegram-бот (опционально)" },
        {
          type: "p",
          text: "Для расширенных пользователей доступен бот в «Настройки → Telegram-бот»: создайте бота в @BotFather, вставьте токен и отправьте боту код привязки. Поддерживаются SOCKS5-прокси, ежедневные дайджесты и мгновенные уведомления.",
        },
      ],
      en: [
        { type: "h2", id: "pwa", text: "Offline-First PWA Outbox" },
        {
          type: "p",
          text: "Enable LAN Access in Settings → Phone, scan the QR code, and install ediary to your Home Screen. Offline actions (toggling HW, creating tasks, notes, compressed board photos) queue in IndexedDB Outbox and sync automatically when back online. Service Worker never caches /api/* responses.",
        },
        { type: "h2", id: "webpush", text: "Native Web Push (VAPID)" },
        {
          type: "p",
          text: "Enable push alerts directly inside Settings → Phone with one click (RFC 8291 aes128gcm). On iOS Safari, add the app to your Home Screen first. Telegram bot remains available as an optional power-user channel.",
        },
        { type: "h2", id: "cloud", text: "Encrypted Cloud Folder Sync & Obsidian" },
        {
          type: "p",
          text: "Sync across computers using any cloud folder (iCloud Drive, OneDrive, Yandex Disk, Syncthing) via encrypted ediary-sync.enc LWW packets, or run ediary -sync-obsidian <vault> for bidirectional Markdown note sync. Live read-only ICS calendar subscriptions are available under Settings → Data.",
        },
      ],
    },
  },
  {
    slug: "security-and-recovery",
    category: "security",
    title: { ru: "Приватность, PIN, шифрование и Safe Mode", en: "Privacy, PIN Encryption & Safe Mode" },
    summary: {
      ru: "Как защищены ваши токены и оценки, что делает Privacy Mode, переезд на новый компьютер и восстановление после сбоев.",
      en: "How tokens are encrypted at rest with Argon2id, Privacy Mode scope, migration bundles, and Safe Mode crash recovery.",
    },
    blocks: {
      ru: [
        { type: "h2", id: "privacy", text: "Режим приватности (Cmd/Ctrl+Shift+P)" },
        {
          type: "p",
          text: "Размывает оценки, средние баллы и замечания в окне, скрывает цифры в системных уведомлениях ОС и убирает лишние детали из меню-бара/трея, оставляя расписание уроков.",
        },
        { type: "h2", id: "pin-secrets", text: "Локальный PIN и шифрование secrets.json" },
        {
          type: "p",
          text: "При включении локального PIN-кода файл secrets.json на диске автоматически шифруется алгоритмом AES-256-GCM с ключом, производным от PIN через Argon2id. Открытых токенов порталов и бота на диске не остаётся.",
        },
        {
          type: "warn",
          text: "Если PIN не задан, токены хранятся в системном keyring ОС и зеркалируются в файл secrets.json (права 0600). При сбросе забытого PIN через код восстановления или команду ediary -reset-pin зашифрованный secrets.json очищается (придётся войти в порталы заново), но учебная база diary.db остаётся полностью нетронутой.",
        },
        { type: "h2", id: "safemode", text: "Защита от циклов сбоев (Safe Mode)" },
        {
          type: "p",
          text: "При неожиданной панике ediary записывает санитизированный отчёт (все токены и ФИО заменяются на [REDACTED]) в папку crashes/. Если приложение упало дважды подряд на старте, оно автоматически запускается в Safe Mode — там можно скопировать crash-лог, отключить тяжёлые функции или восстановить резервную копию.",
        },
        { type: "h2", id: "bundle", text: "Переезд на другой компьютер" },
        {
          type: "p",
          text: "В «Настройки → Данные и копии» нажмите «Сохранить всё в один файл» — создаётся архив .ediary-bundle.zip (или шифрованный .enc) со всеми профилями, вложениями и настройками (без токенов и паролей). На новом ПК выберите «Восстановить из файла».",
        },
      ],
      en: [
        { type: "h2", id: "privacy", text: "Privacy Mode & PIN Encryption" },
        {
          type: "p",
          text: "Privacy Mode (Cmd/Ctrl+Shift+P) blurs grades in the UI, masks numbers in OS notifications, and hides sensitive details from the tray menu. Enabling a local PIN encrypts secrets.json on disk using Argon2id + AES-256-GCM. Resetting a forgotten PIN via recovery code or ediary -reset-pin safely wipes encrypted tokens while leaving diary.db untouched.",
        },
        { type: "h2", id: "safemode", text: "Crash Recovery & Safe Mode" },
        {
          type: "p",
          text: "Unexpected panics write secret-redacted reports into crashes/. Two consecutive startup crashes trigger Safe Mode automatically, allowing you to copy logs, disable plugins/OCR/sync, or restore a backup.",
        },
      ],
    },
  },
  {
    slug: "cli-and-dev",
    category: "dev",
    title: { ru: "TUI, CLI, MCP и хуки событий", en: "TUI, CLI, MCP & Event Hooks" },
    summary: {
      ru: "Полная чисто-Go сборка без GUI для терминала, серверов, Docker, MCP-клиентов и автоматизации через хуки.",
      en: "Pure-Go headless CLI/TUI/MCP build, flag reference, and event hook automation.",
    },
    blocks: {
      ru: [
        { type: "h2", id: "flags", text: "Основные команды CLI" },
        {
          type: "code",
          lang: "bash",
          code: `ediary -tui                    # Терминальный интерфейс (Bubble Tea v2)
ediary -summary                # Краткая сводка оценок и ДЗ
ediary -week                   # Итоги недели
ediary -backup -encrypt        # Зашифрованная резервная копия
ediary -restore <файл>         # Восстановление из копии
ediary -sync <папка>           # Шифрованная LWW-синхронизация
ediary -sync-obsidian <vault>  # Синхронизация с Obsidian
ediary -web -web-addr 0.0.0.0:8765 -web-qr
ediary -mcp                    # Локальный MCP-сервер (только чтение)
ediary -doctor                 # Диагностика БД, конфига и прокси
ediary -reset-pin              # Сброс локального PIN (diary.db не трогает)
ediary -provider-auth spb      # Вход по токену / cURL без GUI`,
        },
        { type: "h2", id: "hooks", text: "Хуки событий (on_event_hook)" },
        {
          type: "p",
          text: "В config.json можно указать команду в поле on_event_hook — она будет запускаться при ключевых событиях (новая оценка, завершённый Pomodoro, синхронизация), позволяя интегрировать ediary со своими скриптами или Waybar/SketchyBar.",
        },
        { type: "h2", id: "relay", text: "Self-hosted E2EE-релей (ПК ↔ Android)" },
        {
          type: "p",
          text: "Чтобы синхронизировать оценки, ДЗ и вложения между компьютером и Android-приложением даже при выключенном ПК, поднимите собственный «слепой» zero-knowledge релей ediary-relay (хранит только шифрованные AES-256-GCM фреймы, ключ никогда не попадает на сервер):",
        },
        {
          type: "code",
          lang: "bash",
          code: `docker build -t ediary-relay -f cmd/ediary-relay/Dockerfile .
docker run -d -p 8790:8790 -v ediary_relay_data:/data ediary-relay`,
        },
        { type: "h2", id: "themes", text: "Единая система тем (Web UI и TUI)" },
        {
          type: "p",
          text: "Все 18 встроенных тем и режим auto описаны в едином файле internal/themes/themes.json, поэтому названия и палитры полностью совпадают между десктопным окном, мобильной PWA и терминальным TUI.",
        },
      ],
      en: [
        { type: "h2", id: "flags", text: "CLI Reference" },
        {
          type: "code",
          lang: "bash",
          code: `ediary -tui                    # Interactive TUI (Bubble Tea v2)
ediary -summary                # Compact grades & homework summary
ediary -backup -encrypt        # AES-256-GCM backup snapshot
ediary -sync <dir>             # Encrypted LWW folder sync
ediary -sync-obsidian <vault>  # Obsidian vault sync
ediary -mcp                    # Read-only stdio MCP server (-mcp-write to opt in)
ediary -doctor                 # Read-only diagnostics
ediary -reset-pin              # Clear forgotten PIN (keeps diary.db intact)`,
        },
        { type: "h2", id: "hooks", text: "Event Hooks & Unified Themes" },
        {
          type: "p",
          text: "Set on_event_hook in config.json to run custom scripts on grade/focus/sync events. All 18 built-in palettes + auto are shared declaratively from internal/themes/themes.json across both Web UI and TUI.",
        },
      ],
    },
  },
];
