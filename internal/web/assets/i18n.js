"use strict";

(function () {
  const STRINGS = {
    en: {
      auth_title: "Connect to Local Diary",
      auth_hint:
        "Paste the Bearer token printed in your terminal when starting ediary -web or ediary -daemon.",
      auth_btn: "Connect",
      auth_err: "Invalid token or server unreachable",
      nav_overview: "Overview",
      nav_grades: "Grades",
      nav_hw: "Homework",
      nav_exams: "Exams & Prep",
      nav_stats: "Stats & GPA",
      nav_schedule: "Schedule",
      nav_attendance: "Attendance",
      nav_focus: "Focus",
      nav_planner: "Planner",
      nav_review: "SM-2 Review",
      btn_lock: "Lock",
      search_trigger: "Search / Quick-add...",
      drafts: "Drafts",
      live: "Live",
      reconnecting: "Reconnecting",
      theme_dark: "Dark",
      theme_light: "Light",
      all_periods: "All periods",
      period_q: "Quarter",
      period_t: "Trimester",
      period_s: "Semester",
      archive_banner:
        "Viewing archived academic year ({year}). Switch back to {op} to make edits.",
      archive_back: "Return to active year",
      kpi_avg: "Weighted Average",
      kpi_grades_sub: "{n} grades",
      kpi_credit_gpa: "Credit GPA",
      kpi_hw: "Active Homework",
      kpi_overdue: "{n} overdue",
      kpi_on_track: "All on track",
      kpi_focus: "Focus Today",
      kpi_streak: "Week {w} • Streak {d}d",
      kpi_review: "SM-2 Due Today",
      kpi_load: "Load: {lvl}",
      load_low: "Low",
      load_balanced: "Balanced",
      load_high: "High",
      load_burnout_risk: "Burnout risk",
      sec_weekly_review: "Weekly Review (Last 7 Days)",
      wr_grades: "Grades (7d)",
      wr_hw: "Homework",
      wr_focus: "Focus (7d)",
      wr_review: "SM-2 Reviewed",
      wr_priority: "Top priority next week",
      wr_balanced: "Everything looks balanced for next week!",
      sec_queue: "Do Next — Priority Queue",
      sec_today_sched: "Today's Schedule",
      sec_distribution: "Grade Distribution",
      sec_weekly_trend: "Weekly Average Trend",
      sec_risk: "Subjects to Watch",
      empty_queue: "All homework done and exams prepared!",
      empty_lessons: "No lessons scheduled for today.",
      empty_grades: "No grades recorded for this period yet.",
      empty_remarks: "No remarks recorded.",
      empty_hw: "No matching homework tasks.",
      empty_exams: "No upcoming tests or exams.",
      empty_tracks: "No exam prep tracks yet.",
      empty_stats: "No graded subjects yet.",
      empty_attendance: "Perfect attendance — no absences recorded.",
      empty_sessions: "No focus sessions logged yet.",
      empty_review: "All review cards are caught up for today!",
      empty_search: "No matching records found.",
      empty_day_plan: "No remaining study blocks planned for today.",
      btn_add_grade: "+ Grade",
      btn_add_remark: "+ Remark (!)",
      btn_add_hw: "+ Homework",
      btn_add_exam: "+ Exam",
      btn_add_track: "+ Prep Track",
      btn_add_lesson: "+ Lesson",
      btn_add_override: "+ Override",
      btn_add_att: "+ Record",
      btn_log_focus: "+ Log Session",
      btn_add_card: "+ Card",
      btn_freeze: "Freeze period",
      btn_unfreeze: "Unfreeze period",
      frozen_tag: "Frozen",
      btn_save: "Save",
      btn_cancel: "Cancel",
      btn_edit: "Edit",
      btn_delete: "Del",
      btn_done: "Done",
      btn_reopen: "Reopen",
      btn_to_sm2: "→ SM-2",
      btn_reveal: "Reveal Answer",
      btn_start: "Start",
      btn_resume: "Resume",
      btn_pause: "Pause",
      btn_reset: "Reset",
      btn_finish: "Finish & Log",
      col_date: "Date",
      col_period: "Per",
      col_subject: "Subject",
      col_grade: "Grade",
      col_weight: "Wt",
      col_category: "Category",
      col_comment: "Comment",
      col_status: "Status",
      col_due: "Due",
      col_task: "Task",
      col_type: "Type",
      col_title: "Title",
      col_room: "Room",
      col_avg: "Avg",
      col_final: "Final",
      col_drift: "30d",
      col_goal: "Goal",
      col_delta: "Delta",
      col_lessons: "Lessons",
      col_reason: "Reason",
      col_minutes: "Duration",
      col_notes: "Notes",
      col_impact: "+1×Top",
      col_solo: "Solo",
      filter_placeholder: "Filter by subject or text...",
      hide_done: "Hide completed",
      upcoming_only: "Upcoming only",
      all_tags: "All tags",
      tab_subjects: "Subjects",
      tab_matrix: "Period Matrix",
      tab_whatif: "What-If Calc",
      tab_gpa: "GPA Planner",
      tab_compare: "Compare",
      cmp_periods: "Periods",
      cmp_years: "Years",
      sec_categories: "Breakdown by Category",
      calc_select_subj: "Subject",
      calc_weight: "Weight",
      calc_category: "Rubric category",
      calc_remaining: "Remaining works",
      calc_add_mark: "Add mark:",
      calc_clear: "Clear",
      calc_current: "Current",
      calc_simulated: "Forecast",
      calc_uncat_warn:
        "{n} grade(s) excluded from syllabus rubric (category not in weights)",
      calc_reached: "Reached",
      calc_margin: "margin: {n}×",
      calc_unreachable: "unreachable",
      gpa_target: "Target Avg",
      gpa_use_credits: "Use Credits",
      gpa_already_met: "Target GPA is already reached!",
      gpa_fastest: "Fastest path ({n}× {mark} → {proj}):",
      gpa_unreachable: "Target unreachable within 15 marks (max {proj})",
      parity_all: "Every week",
      parity_odd: "Odd (Numerator)",
      parity_even: "Even (Denominator)",
      sec_overrides: "Schedule Overrides",
      sec_conflicts: "Schedule Conflicts",
      sec_holidays: "Holidays",
      att_absent: "Absent",
      att_excused: "Excused",
      att_sick: "Sick",
      att_late: "Late",
      att_warn: "High unexcused absences (≥{t} lessons): {list}",
      pomo_work: "Focus",
      pomo_break: "Break",
      pomo_general: "General Study",
      pomo_finished: "Pomodoro complete! Logged {m} min.",
      sec_day_plan: "Daily Study Auto-Plan",
      sec_heatmap: "Study Activity (12 weeks)",
      sec_sessions: "Recent Focus Sessions",
      mode_due: "Due Today",
      mode_all: "All Cards",
      mode_cram: "Cram Sprint",
      cram_badge: "Cram mode does NOT change your SM-2 schedule",
      cram_hard_only: "Hard only (L≥2)",
      cram_all_subj: "All subjects",
      cram_all_tracks: "All tracks",
      cram_again: "Again (re-queue)",
      cram_got_it: "Got it",
      cram_done: "Cram sprint complete! SM-2 schedule unchanged.",
      btn_import_cards: "Import",
      btn_export_tsv: "TSV",
      btn_export_md: "MD",
      btn_mock_timer: "Mock Timer",
      mock_timer_running: "Running",
      mock_timer_paused: "Paused",
      mock_add_mistake: "Add mistake",
      mock_finish_save: "Finish & Save",
      mock_create_cards: "Create SM-2 cards from mistakes",
      mock_log_focus: "Log duration to Focus journal",
      lbl_deck: "Deck / Section",
      modal_import_cards: "Import Flashcards (.tsv / .md)",
      modal_mock_save: "Save Mock Exam Run",
      rate_1: "1 · Again",
      rate_2: "2 · Hard",
      rate_3: "3 · Good",
      rate_4: "4 · Easy",
      next_review: "Next review",
      modal_add_grade: "Add Grade",
      modal_edit_grade: "Edit Grade",
      modal_add_remark: "Add Remark (!)",
      modal_edit_subject: "Subject Metadata & Rubric",
      modal_add_hw: "Add Homework",
      modal_edit_hw: "Edit Homework",
      modal_add_exam: "Add Test / Exam",
      modal_edit_exam: "Edit Test / Exam",
      modal_add_track: "Add Exam Prep Track",
      modal_edit_track: "Edit Exam Prep Track",
      modal_add_topic: "Add Syllabus Topic",
      modal_edit_topic: "Edit Syllabus Topic",
      modal_add_mock: "Log Mock Attempt",
      modal_edit_mock: "Edit Mock Attempt",
      modal_add_lesson: "Add Lesson",
      modal_edit_lesson: "Edit Lesson",
      modal_add_override: "Add Schedule Override",
      modal_add_att: "Log Attendance",
      modal_edit_att: "Edit Attendance",
      modal_log_focus: "Log Focus Session",
      modal_add_card: "New SM-2 Card",
      modal_edit_card: "Edit SM-2 Card",
      lbl_subject: "Subject",
      lbl_grade_val: "Grade (e.g. 5, 4.5, 4+, A-)",
      lbl_weight: "Weight (0.1–10)",
      lbl_period: "Period",
      lbl_date: "Date",
      lbl_category: "Category",
      lbl_comment: "Comment",
      lbl_draft: "Draft / forecast only",
      lbl_remark_text: "Remark text",
      lbl_teacher: "Teacher",
      lbl_credits: "Credits (0 or 0.5–30)",
      lbl_target_grade: "Personal goal grade",
      lbl_syllabus_mode: "Grading mode",
      lbl_cat_weights: "Category % (e.g. hw:20, test:50, exam:30)",
      lbl_drop_lowest: "Drop lowest N per period (0–10)",
      lbl_notes: "Notes",
      lbl_task: "Task description",
      lbl_due_date: "Due date",
      lbl_priority: "Important / priority",
      lbl_recurrence: "Recurrence",
      lbl_est_min: "Est. minutes",
      lbl_tags: "Tags (comma/space separated)",
      lbl_link: "Material URL",
      lbl_kind: "Type",
      lbl_title: "Title",
      lbl_room: "Room",
      lbl_exam_type: "Exam type (SAT / ЕГЭ / Final)",
      lbl_target_score: "Target score",
      lbl_max_score: "Max score",
      lbl_raw_score: "Raw score",
      lbl_scaled_score: "Scaled score",
      lbl_duration_min: "Duration (min)",
      lbl_day: "Weekday",
      lbl_start_time: "Start time (HH:MM)",
      lbl_parity: "Week parity",
      lbl_override_lesson: "Base lesson (blank = extra lesson)",
      lbl_canceled: "Cancel this lesson on date",
      lbl_lessons_cnt: "Lessons missed (1–10)",
      lbl_reason: "Reason",
      lbl_minutes: "Minutes (1–600)",
      lbl_prompt: "Question / Mistake",
      lbl_answer: "Answer / Explanation",
      cat_none: "None",
      cat_hw: "Homework",
      cat_classwork: "Classwork",
      cat_quiz: "Quiz / Lab",
      cat_test: "Test",
      cat_exam: "Exam",
      rec_none: "None",
      rec_weekly: "Weekly",
      rec_biweekly: "Biweekly",
      rec_weekdays: "Weekdays",
      days_short: ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat"],
      days_full: [
        "Monday",
        "Tuesday",
        "Wednesday",
        "Thursday",
        "Friday",
        "Saturday",
      ],
      cmd_placeholder:
        "Search diary or quick-add: add Math 5, hw Physics +2d ! ...",
      cmd_run: "Run (Enter)",
      cmd_empty_hint:
        "Type to search across grades, homework, exams, schedule, notes & SM-2 cards, or run a quick command (add / hw / exam / lesson / rem / att / study).",
      toast_saved: "Saved",
      toast_deleted: "Deleted",
      toast_card_created: "SM-2 card created",
      toast_frozen: "Period frozen",
      toast_unfrozen: "Period unfrozen",
      toast_synced: "Synced updates",
      toast_lang: "Language updated",
      in_class_pill: "In class: {s} (-{m}m)",
      break_pill: "Break: {m}m → {s}",
      upcoming_pill: "In {m}m: {s}",
      holiday_pill: "Holiday: {s}",
      subtask_placeholder: "New subtask...",
      topic_placeholder: "New syllabus topic...",
      btn_weekly_wizard: "4-Step Check-in",
      btn_wrapped: "Wrapped",
      wr_wiz_title: "Guided Weekly Review",
      wr_wiz_step1: "1. Summary",
      wr_wiz_step2: "2. HW Triage",
      wr_wiz_step3: "3. Risks & SM-2",
      wr_wiz_step4: "4. Plan & Save",
      wr_streak: "Streak: {n} wk",
      wr_closed: "Closed",
      wr_open: "Open",
      wr_win_note: "Win of the week (optional)",
      wr_focus_note: "Main focus next week (optional)",
      wr_save_review: "Save Weekly Review",
      wr_saved_ok: "Weekly review saved!",
      wrapped_title: "Academic Wrapped",
      wrapped_download: "Download HTML/SVG",
      wrapped_copy_md: "Copy Markdown",
      wrapped_frozen: "Frozen period — archived snapshot scale & thresholds.",
    },
    ru: {
      auth_title: "Подключение к локальному дневнику",
      auth_hint:
        "Вставьте Bearer-токен из терминала, выведенный при запуске ediary -web или ediary -daemon.",
      auth_btn: "Подключиться",
      auth_err: "Неверный токен или сервер недоступен",
      nav_overview: "Обзор",
      nav_grades: "Оценки",
      nav_hw: "Домашние задания",
      nav_exams: "Экзамены и ЕГЭ",
      nav_stats: "Статистика и GPA",
      nav_schedule: "Расписание",
      nav_attendance: "Посещаемость",
      nav_focus: "Фокус",
      nav_planner: "План",
      nav_review: "SM-2 Повтор",
      btn_lock: "Выход",
      search_trigger: "Поиск / Быстрый ввод...",
      drafts: "Черновики",
      live: "Онлайн",
      reconnecting: "Переподключение",
      theme_dark: "Тёмная",
      theme_light: "Светлая",
      all_periods: "Все периоды",
      period_q: "Четверть",
      period_t: "Триместр",
      period_s: "Семестр",
      archive_banner:
        "Открыт архивный учебный год ({year}). Вернитесь к {op} для внесения правок.",
      archive_back: "К рабочему году",
      kpi_avg: "Средний балл",
      kpi_grades_sub: "Оценок: {n}",
      kpi_credit_gpa: "GPA по кредитам",
      kpi_hw: "Активные ДЗ",
      kpi_overdue: "Просрочено: {n}",
      kpi_on_track: "Без просрочек",
      kpi_focus: "Фокус сегодня",
      kpi_streak: "Неделя {w} • Серия {d}д",
      kpi_review: "SM-2 на сегодня",
      kpi_load: "Нагрузка: {lvl}",
      load_low: "Низкая",
      load_balanced: "Сбаланс.",
      load_high: "Высокая",
      load_burnout_risk: "Риск выгорания",
      sec_weekly_review: "Итоги недели (последние 7 дней)",
      wr_grades: "Оценки (7д)",
      wr_hw: "Домашние задания",
      wr_focus: "Фокус (7д)",
      wr_review: "Повторено SM-2",
      wr_priority: "Приоритет на следующую неделю",
      wr_balanced: "На следующей неделе всё сбалансировано!",
      sec_queue: "Что делать сейчас — приоритеты",
      sec_today_sched: "Расписание на сегодня",
      sec_distribution: "Распределение оценок",
      sec_weekly_trend: "Динамика по неделям",
      sec_risk: "Предметы в зоне внимания",
      empty_queue: "Все ДЗ выполнены, подготовка к экзаменам закрыта!",
      empty_lessons: "На сегодня уроков не запланировано.",
      empty_grades: "За выбранный период оценок пока нет.",
      empty_remarks: "Замечаний нет.",
      empty_hw: "Подходящих домашних заданий нет.",
      empty_exams: "Предстоящих контрольных и экзаменов нет.",
      empty_tracks: "Треков подготовки пока нет.",
      empty_stats: "Предметов с оценками пока нет.",
      empty_attendance: "Отличная посещаемость — пропусков нет.",
      empty_sessions: "Сессий фокуса пока нет.",
      empty_review: "Все карточки на сегодня повторены!",
      empty_search: "Совпадений не найдено.",
      empty_day_plan: "На сегодня нет запланированных учебных блоков.",
      btn_add_grade: "+ Оценка",
      btn_add_remark: "+ Замечание (!)",
      btn_add_hw: "+ ДЗ",
      btn_add_exam: "+ Экзамен",
      btn_add_track: "+ Трек ЕГЭ",
      btn_add_lesson: "+ Урок",
      btn_add_override: "+ Замена",
      btn_add_att: "+ Пропуск",
      btn_log_focus: "+ Записать сессию",
      btn_add_card: "+ Карточка",
      btn_freeze: "Заморозить период",
      btn_unfreeze: "Разморозить период",
      frozen_tag: "Заморожен",
      btn_save: "Сохранить",
      btn_cancel: "Отмена",
      btn_edit: "Правка",
      btn_delete: "Уд.",
      btn_done: "Готово",
      btn_reopen: "Вернуть",
      btn_to_sm2: "→ SM-2",
      btn_reveal: "Показать ответ",
      btn_start: "Старт",
      btn_resume: "Продолжить",
      btn_pause: "Пауза",
      btn_reset: "Сброс",
      btn_finish: "Завершить и записать",
      col_date: "Дата",
      col_period: "Пер.",
      col_subject: "Предмет",
      col_grade: "Оценка",
      col_weight: "Вес",
      col_category: "Категория",
      col_comment: "Комментарий",
      col_status: "Статус",
      col_due: "Срок",
      col_task: "Задание",
      col_type: "Тип",
      col_title: "Название",
      col_room: "Каб.",
      col_avg: "Ср. балл",
      col_final: "Итог",
      col_drift: "30д",
      col_goal: "Цель",
      col_delta: "Дельта",
      col_lessons: "Уроков",
      col_reason: "Причина",
      col_minutes: "Время",
      col_notes: "Заметки",
      col_impact: "+1×Макс",
      col_solo: "Один предм.",
      filter_placeholder: "Фильтр по предмету или тексту...",
      hide_done: "Скрыть выполненные",
      upcoming_only: "Только предстоящие",
      all_tags: "Все теги",
      tab_subjects: "Предметы",
      tab_matrix: "Матрица периодов",
      tab_whatif: "Калькулятор",
      tab_gpa: "Планировщик GPA",
      tab_compare: "Сравнение",
      cmp_periods: "Периоды",
      cmp_years: "Годы",
      sec_categories: "Разбивка по категориям",
      calc_select_subj: "Предмет",
      calc_weight: "Вес",
      calc_category: "Категория рубрики",
      calc_remaining: "Осталось работ",
      calc_add_mark: "Добавить оценку:",
      calc_clear: "Сбросить",
      calc_current: "Текущий",
      calc_simulated: "Прогноз",
      calc_uncat_warn:
        "Оценок вне рубрики: {n} (категория не указана в долях предмета)",
      calc_reached: "Достигнут",
      calc_margin: "запас: {n}×",
      calc_unreachable: "недостижимо",
      gpa_target: "Целевой балл",
      gpa_use_credits: "Учитывать кредиты",
      gpa_already_met: "Целевой GPA уже достигнут!",
      gpa_fastest: "Быстрейший путь ({n}× {mark} → {proj}):",
      gpa_unreachable: "Недостижимо за 15 оценок (макс. {proj})",
      parity_all: "Обе недели",
      parity_odd: "Числитель (неч.)",
      parity_even: "Знаменатель (чет.)",
      sec_overrides: "Разовые замены",
      sec_conflicts: "Конфликты расписания",
      sec_holidays: "Каникулы",
      att_absent: "Пропуск (Н)",
      att_excused: "Уважит. (У)",
      att_sick: "Болезнь (Б)",
      att_late: "Опоздание (О)",
      att_warn: "Много пропусков без уваж. причины (≥{t} ур.): {list}",
      pomo_work: "Фокус",
      pomo_break: "Перерыв",
      pomo_general: "Общая учёба",
      pomo_finished: "Pomodoro завершён! Записано {m} мин.",
      sec_day_plan: "Автоплан учебного дня",
      sec_heatmap: "Активность фокуса (12 недель)",
      sec_sessions: "Последние сессии",
      mode_due: "На сегодня",
      mode_all: "Все карточки",
      rate_1: "1 · Снова",
      rate_2: "2 · Трудно",
      rate_3: "3 · Хорошо",
      rate_4: "4 · Легко",
      next_review: "Следующий повтор",
      modal_add_grade: "Новая оценка",
      modal_edit_grade: "Редактирование оценки",
      modal_add_remark: "Новое замечание (!)",
      modal_edit_subject: "Параметры предмета и рубрика",
      modal_add_hw: "Новое домашнее задание",
      modal_edit_hw: "Редактирование ДЗ",
      modal_add_exam: "Новая контрольная / экзамен",
      modal_edit_exam: "Редактирование экзамена",
      modal_add_track: "Новый трек подготовки",
      modal_edit_track: "Редактирование трека",
      modal_add_topic: "Новая тема подготовки",
      modal_edit_topic: "Редактирование темы",
      modal_add_mock: "Записать пробник",
      modal_edit_mock: "Редактирование пробника",
      modal_add_lesson: "Новый урок",
      modal_edit_lesson: "Редактирование урока",
      modal_add_override: "Разовая замена / отмена",
      modal_add_att: "Записать пропуск",
      modal_edit_att: "Редактирование пропуска",
      modal_log_focus: "Записать сессию фокуса",
      modal_add_card: "Новая карточка SM-2",
      modal_edit_card: "Редактирование карточки",
      lbl_subject: "Предмет",
      lbl_grade_val: "Оценка (напр. 5, 4.5, 4+, A-)",
      lbl_weight: "Вес (0.1–10)",
      lbl_period: "Период",
      lbl_date: "Дата",
      lbl_category: "Категория",
      lbl_comment: "Комментарий",
      lbl_draft: "Черновик / прогноз",
      lbl_remark_text: "Текст замечания",
      lbl_teacher: "Преподаватель",
      lbl_credits: "Кредиты (0 или 0.5–30)",
      lbl_target_grade: "Личная цель",
      lbl_syllabus_mode: "Режим расчёта",
      lbl_cat_weights: "Доли категорий % (напр. hw:20, test:50, exam:30)",
      lbl_drop_lowest: "Отбросить N худших за период (0–10)",
      lbl_notes: "Заметки",
      lbl_task: "Описание задания",
      lbl_due_date: "Дедлайн",
      lbl_priority: "Важное / приоритет",
      lbl_recurrence: "Повторение",
      lbl_est_min: "Оценка времени (мин)",
      lbl_tags: "Теги (через запятую или пробел)",
      lbl_link: "Ссылка на материал",
      lbl_kind: "Тип",
      lbl_title: "Название",
      lbl_room: "Кабинет",
      lbl_exam_type: "Формат (ЕГЭ / ОГЭ / Сессия)",
      lbl_target_score: "Целевой балл",
      lbl_max_score: "Максимум баллов",
      lbl_raw_score: "Первичный балл",
      lbl_scaled_score: "Тестовый балл",
      lbl_duration_min: "Длительность (мин)",
      lbl_day: "День недели",
      lbl_start_time: "Время начала (ЧЧ:ММ)",
      lbl_parity: "Чётность недели",
      lbl_override_lesson: "Базовый урок (пусто = доп. урок)",
      lbl_canceled: "Отменить урок на эту дату",
      lbl_lessons_cnt: "Количество уроков (1–10)",
      lbl_reason: "Причина",
      lbl_minutes: "Минуты (1–600)",
      lbl_prompt: "Вопрос / Ошибка",
      lbl_answer: "Ответ / Разбор",
      cat_none: "Нет",
      cat_hw: "Домашняя",
      cat_classwork: "На уроке",
      cat_quiz: "Самост. / Лаб.",
      cat_test: "Контрольная",
      cat_exam: "Экзамен",
      rec_none: "Нет",
      rec_weekly: "Еженедельно",
      rec_biweekly: "Раз в 2 недели",
      rec_weekdays: "По будням",
      days_short: ["Пн", "Вт", "Ср", "Чт", "Пт", "Сб"],
      days_full: [
        "Понедельник",
        "Вторник",
        "Среда",
        "Четверг",
        "Пятница",
        "Суббота",
      ],
      cmd_placeholder:
        "Поиск или команда: add Математика 5, hw Физика +2д ! ...",
      cmd_run: "Выполнить (Enter)",
      cmd_empty_hint:
        "Введите запрос для поиска по всему дневнику или быструю команду (add / hw / exam / lesson / rem / att / study).",
      toast_saved: "Сохранено",
      toast_deleted: "Удалено",
      toast_card_created: "Карточка SM-2 создана",
      toast_frozen: "Период заморожен",
      toast_unfrozen: "Период разморожен",
      toast_synced: "Данные обновлены",
      toast_lang: "Язык обновлён",
      in_class_pill: "Урок: {s} (-{m}м)",
      break_pill: "Перемена: {m}м → {s}",
      upcoming_pill: "Через {m}м: {s}",
      holiday_pill: "Каникулы: {s}",
      subtask_placeholder: "Новая подзадача...",
      topic_placeholder: "Новая тема...",
      mode_cram: "Спринт Cram",
      cram_badge: "Режим Cram НЕ меняет график SM-2",
      cram_hard_only: "Только сложные (L≥2)",
      cram_all_subj: "Все предметы",
      cram_all_tracks: "Все треки",
      cram_again: "Не помню (в хвост)",
      cram_got_it: "Помню",
      cram_done: "Спринт Cram завершён! График SM-2 не изменён.",
      btn_import_cards: "Импорт",
      btn_export_tsv: "TSV",
      btn_export_md: "MD",
      btn_mock_timer: "Таймер пробника",
      mock_timer_running: "Идёт",
      mock_timer_paused: "Пауза",
      mock_add_mistake: "Добавить ошибку",
      mock_finish_save: "Завершить и сохранить",
      mock_create_cards: "Создать карточки SM-2 из ошибок",
      mock_log_focus: "Записать время в журнал фокуса",
      lbl_deck: "Колода / раздел",
      modal_import_cards: "Импорт карточек (.tsv / .md)",
      modal_mock_save: "Сохранение пробника",
      btn_weekly_wizard: "Обзор недели",
      btn_wrapped: "Итоги / Wrapped",
      wr_wiz_title: "Управляемый еженедельный обзор",
      wr_wiz_step1: "1. Итоги",
      wr_wiz_step2: "2. Триаж ДЗ",
      wr_wiz_step3: "3. Риски и SM-2",
      wr_wiz_step4: "4. План и итог",
      wr_streak: "Серия: {n} нед.",
      wr_closed: "Закрыта",
      wr_open: "Открыта",
      wr_win_note: "Главный успех недели (необязательно)",
      wr_focus_note: "Главный фокус на след. неделю (необязательно)",
      wr_save_review: "Сохранить обзор недели",
      wr_saved_ok: "Еженедельный обзор сохранён!",
      wrapped_title: "Итоги периода / года",
      wrapped_download: "Скачать HTML/SVG",
      wrapped_copy_md: "Копировать MD",
      wrapped_frozen: "Замороженный период — архивная шкала и пороги снимка.",
    },
  };

  let currentLang = "en";

  function setLang(lang) {
    currentLang = lang === "ru" ? "ru" : "en";
    document.documentElement.lang = currentLang;
  }

  function getLang() {
    return currentLang;
  }

  function t(key, vars) {
    const dict = STRINGS[currentLang] || STRINGS.en;
    let s = dict[key];
    if (s === undefined) s = STRINGS.en[key] ?? key;
    if (typeof s !== "string" || !vars) return s;
    for (const [k, v] of Object.entries(vars)) {
      s = s.replaceAll(`{${k}}`, String(v));
    }
    return s;
  }

  function esc(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function localTodayISO(dateObj) {
    const d = dateObj || new Date();
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, "0");
    const day = String(d.getDate()).padStart(2, "0");
    return `${y}-${m}-${day}`;
  }

  function formatDuration(mins) {
    const m = Math.max(0, Math.round(mins || 0));
    const unitM = currentLang === "ru" ? "м" : "m";
    const unitH = currentLang === "ru" ? "ч" : "h";
    if (m < 60) return `${m}${unitM}`;
    const h = Math.floor(m / 60);
    const rem = m % 60;
    return rem ? `${h}${unitH} ${rem}${unitM}` : `${h}${unitH}`;
  }

  function formatSignedDuration(delta) {
    const d = Math.round(delta || 0);
    if (d === 0) return formatDuration(0);
    return (d > 0 ? "+" : "-") + formatDuration(Math.abs(d));
  }

  function formatGrade(v100, scale) {
    if (v100 == null) return "—";
    if (scale === "gpa4") {
      if (v100 >= 385) return "A";
      if (v100 >= 350) return "A-";
      if (v100 >= 315) return "B+";
      if (v100 >= 285) return "B";
      if (v100 >= 250) return "B-";
      if (v100 >= 215) return "C+";
      if (v100 >= 185) return "C";
      if (v100 >= 150) return "C-";
      if (v100 >= 115) return "D+";
      if (v100 >= 85) return "D";
      if (v100 >= 50) return "D-";
      return "F";
    }
    const v = v100 / 100;
    const text = Number.isInteger(v)
      ? String(v)
      : v.toFixed(2).replace(/\.?0+$/, "");
    return scale === "100" ? `${text}%` : text;
  }

  function formatAvg(avg, scale) {
    if (!avg || Number.isNaN(avg)) return "—";
    return scale === "100" ? `${avg.toFixed(1)}%` : avg.toFixed(2);
  }

  function tierClass(tier) {
    if (tier >= 3) return "badge-ok";
    if (tier === 2) return "badge-info";
    if (tier === 1) return "badge-warn";
    return "badge-err";
  }

  function tierColor(tier) {
    if (tier >= 3) return "var(--ok)";
    if (tier === 2) return "var(--info)";
    if (tier === 1) return "var(--warn)";
    return "var(--err)";
  }

  function categoryLabel(cat) {
    switch (cat) {
      case "hw":
        return t("cat_hw");
      case "classwork":
        return t("cat_classwork");
      case "quiz":
        return t("cat_quiz");
      case "test":
        return t("cat_test");
      case "exam":
        return t("cat_exam");
      default:
        return "—";
    }
  }

  function attendanceLabel(kind) {
    switch (kind) {
      case "excused":
        return t("att_excused");
      case "sick":
        return t("att_sick");
      case "late":
        return t("att_late");
      default:
        return t("att_absent");
    }
  }

  function attendanceBadgeClass(kind) {
    switch (kind) {
      case "excused":
        return "badge-ok";
      case "sick":
        return "badge-info";
      case "late":
        return "badge-warn";
      default:
        return "badge-err";
    }
  }

  function applyStaticI18n() {
    document.querySelectorAll("[data-i18n]").forEach((el) => {
      el.textContent = t(el.dataset.i18n);
    });
    const cmdIn = document.getElementById("cmd-input");
    if (cmdIn) cmdIn.placeholder = t("cmd_placeholder");
  }

  window.ED_I18N = {
    setLang,
    getLang,
    t,
    esc,
    localTodayISO,
    formatDuration,
    formatSignedDuration,
    formatGrade,
    formatAvg,
    tierClass,
    tierColor,
    categoryLabel,
    attendanceLabel,
    attendanceBadgeClass,
    applyStaticI18n,
  };
})();
