package i18n

import (
	"fmt"
	"strings"
)

const (
	LangEN = "en"
	LangRU = "ru"
)

// NormalizeLang validates the language code and defaults to English.
func NormalizeLang(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case LangRU:
		return LangRU
	default:
		return LangEN
	}
}

// NextLang toggles between English and Russian.
func NextLang(lang string) string {
	if NormalizeLang(lang) == LangEN {
		return LangRU
	}
	return LangEN
}

// HelpRow represents a single keybinding entry in the help modal.
type HelpRow struct {
	Key  string
	Desc string
}

// Catalog holds all localized UI, CLI, and report strings.
type Catalog struct {
	LangCode string
	LangName string

	// Header & navigation
	AppTitle       string
	AvgBadge       string
	FilterBadge    string
	AllQuarters    string
	QuarterFmt     string
	Tabs           [7]string
	Weekdays       [6]string
	ShortWeekdays  [6]string
	Sunday         string
	SortLabels     [4]string
	SortPrefix     string
	DayPrefix      string
	ShowingRange   string
	DefaultKind    string
	YesWord        string
	NoWord         string
	PeriodLabel    string
	GeneratedLabel string

	// Dashboard
	DashTitle        string
	DashAvg          string
	DashGrades       string
	DashActiveHW     string
	DashOverdue      string
	DashSchedule     string
	DashScheduleSun  string
	DashNoLessons    string
	DashUrgentHW     string
	DashNoUrgentHW   string
	DashExams        string
	DashNoExams      string
	DashFocus        string
	DashAllSafe      string
	DashDistribution string
	DashNoGradesYet  string
	RoomShort        string
	ToGrade4Fmt      string
	ToGrade5Fmt      string

	// Table headers
	ColDate       string
	ColQuarter    string
	ColSubject    string
	ColGrade      string
	ColComment    string
	ColStatus     string
	ColDue        string
	ColTask       string
	ColReady      string
	ColLeft       string
	ColType       string
	ColTitleNotes string
	ColAvg        string
	ColFinal      string
	ColToFmt      string
	ColTrend      string
	ColProgress   string
	ColNum        string
	ColTime       string
	ColRoom       string
	ColTeacher    string
	ColNotes      string

	// Empty states & filter notes
	NoGrades        string
	NoHW            string
	NoExams         string
	NoStats         string
	NoLessons       string
	HWAllNote       string
	HWHiddenNote    string
	ExamsUpNote     string
	ExamsAllNote    string
	StatsSummaryFmt string
	StatsHintNote   string
	SubjectNoteLine string
	NoSubjectNote   string

	// Calculator & What-If simulator
	CalcTitleFmt    string
	CalcActualFmt   string
	CalcSimLabel    string
	CalcSimEmpty    string
	CalcForecastFmt string
	CalcWeightFmt   string
	CalcGoalFmt     string
	CalcReached     string
	CalcReachedTag  string
	CalcMarginZero  string
	CalcMarginAllow string
	CalcUnreachable string
	CalcNeedFmt     string
	CalcNeedItemFmt string
	CalcOrWord      string

	// Weekly chart
	ChartTitleFmt string
	ChartAllSubj  string
	ChartModeCum  string
	ChartModeWeek string
	ChartEmpty    string
	ChartHint     string

	// Settings
	SettingsTitleFmt string
	SetOwner         string
	SetStorage       string
	SetTheme         string
	SetLanguage      string
	SetThresh3       string
	SetThresh4       string
	SetThresh5       string
	SetUndoRedo      string
	SetSubjects      string
	SetNotes         string
	SettingsHint1    string
	SettingsHint2    string

	// Modals
	ModalAddGrade    string
	ModalEditGrade   string
	ModalAddHW       string
	ModalEditHW      string
	ModalAddExam     string
	ModalEditExam    string
	ModalAddLesson   string
	ModalEditLesson  string
	ModalSubjectNote string
	ModalSettings    string
	ModalFilter      string
	ModalExport      string
	ModalImport      string
	HelpTitleFmt     string
	HelpRows         []HelpRow

	// Modal field labels
	LblSubject     string
	LblGradeVal    string
	LblWeight      string
	LblQuarter     string
	LblDate        string
	LblComment     string
	LblTask        string
	LblDueDate     string
	LblPriority    string
	LblExamTitle   string
	LblExamKind    string
	LblRoom        string
	LblExamNotes   string
	LblStartTime   string
	LblTeacher     string
	LblNotes       string
	LblOwner       string
	LblThresh3     string
	LblThresh4     string
	LblThresh5     string
	LblFilterQuery string
	LblExportFile  string
	LblImportFile  string

	// Placeholders
	PhSubject   string
	PhGrade     string
	PhWeight    string
	PhQuarter   string
	PhDate      string
	PhComment   string
	PhTask      string
	PhYesNo     string
	PhExamTitle string
	PhExamKind  string
	PhRoom      string
	PhExamNotes string
	PhStartTime string
	PhTeacher   string
	PhNotes     string
	PhOwner     string
	PhFilter    string
	PhExport    string
	PhImport    string

	// Status & error messages
	StatusLoaded        string
	StatusCanceled      string
	StatusFilterCleared string
	StatusFilterSet     string
	StatusPeriodSet     string
	StatusSortSet       string
	StatusThemeSet      string
	StatusLangSet       string
	StatusUndoOK        string
	StatusUndoEmpty     string
	StatusRedoOK        string
	StatusRedoEmpty     string
	StatusSaveErr       string
	StatusGradeAdded    string
	StatusGradeUpdated  string
	StatusGradeDeleted  string
	StatusHWAdded       string
	StatusHWUpdated     string
	StatusHWDeleted     string
	StatusHWToggled     string
	StatusHWPrioToggled string
	StatusHWHidden      string
	StatusHWShown       string
	StatusHWCleared     string
	StatusHWNoneClear   string
	StatusExamAdded     string
	StatusExamUpdated   string
	StatusExamDeleted   string
	StatusExamToggled   string
	StatusExamsUpOnly   string
	StatusExamsAll      string
	StatusLessonAdded   string
	StatusLessonUpdated string
	StatusLessonDeleted string
	StatusNoteSaved     string
	StatusNoteDeleted   string
	StatusSettingsSaved string
	StatusExported      string
	StatusExportErr     string
	StatusImported      string
	StatusImportErr     string
	StatusBackupOK      string
	StatusBackupErr     string
	StatusNoCalcData    string
	StatusTodayJump     string
	StatusChartAll      string
	StatusChartSubj     string
	StatusChartCum      string
	StatusChartWeek     string

	// Validation errors
	ErrSubjectEmpty  string
	ErrGradeRange    string
	ErrWeightRange   string
	ErrQuarterRange  string
	ErrDateFormat    string
	ErrTimeFormat    string
	ErrHWFields      string
	ErrExamFields    string
	ErrOwnerEmpty    string
	ErrThreshOrder   string
	ErrNoSubjectPick string

	// Footer hints
	FooterDefault   string
	FooterGrades    string
	FooterHW        string
	FooterExams     string
	FooterStats     string
	FooterSchedule  string
	FooterSettings  string
	FooterCalc      string
	FooterHelp      string
	FooterModal     string
	QuarterShortFmt string
	ColWeight       string

	// Subject rename & backup manager
	ModalRenameSubj     string
	LblNewSubject       string
	StatusSubjRenamed   string
	ErrSameSubject      string
	ModalBackups        string
	NoBackups           string
	StatusRestored      string
	StatusRestoreErr    string
	StatusSimApplied    string
	StatusSimEmptyApply string
	FooterBackups       string

	// Reports & CLI summary
	ReportTitleFmt   string
	ReportOverallAvg string
	ReportThresholds string
	ReportStatsSec   string
	ReportGradesSec  string
	ReportExamsSec   string
	ReportNotesSec   string
	ReportReached    string
	SummaryHeaderFmt string
	SummaryMetrics   string
	SummaryLessons   string
	SummaryHW        string
	SummaryExams     string
	SummaryStats     string
}

// Get returns the translation catalog for the given language code (defaults to English).
func Get(lang string) Catalog {
	if NormalizeLang(lang) == LangRU {
		return catalogRU
	}
	return catalogEN
}

// QuarterLabel returns a localized quarter filter description.
func (c Catalog) QuarterLabel(q int) string {
	if q <= 0 {
		return c.AllQuarters
	}
	return fmt.Sprintf(c.QuarterFmt, q)
}

// FormatDeadline formats a homework due date relative to today.
func (c Catalog) FormatDeadline(dueStr string, days int, ok bool) string {
	if !ok {
		return dueStr
	}
	switch {
	case days < 0:
		return dueStr + " (!)"
	case days == 0:
		if c.LangCode == LangRU {
			return "Сегодня"
		}
		return "Today"
	case days == 1:
		if c.LangCode == LangRU {
			return "Завтра"
		}
		return "Tomorrow"
	default:
		return dueStr
	}
}

// FormatCountdown formats an exam countdown relative to today.
func (c Catalog) FormatCountdown(dateStr string, days int, ok bool) string {
	if !ok {
		return dateStr
	}
	if c.LangCode == LangRU {
		if days < 0 {
			return fmt.Sprintf("Прошло %d %s", -days, pluralDaysRU(-days))
		}
		switch days {
		case 0:
			return "Сегодня!"
		case 1:
			return "Завтра"
		default:
			return fmt.Sprintf("Через %d %s", days, pluralDaysRU(days))
		}
	}

	if days < 0 {
		return fmt.Sprintf("%d %s ago", -days, pluralDaysEN(-days))
	}
	switch days {
	case 0:
		return "Today!"
	case 1:
		return "Tomorrow"
	default:
		return fmt.Sprintf("In %d %s", days, pluralDaysEN(days))
	}
}

func pluralDaysEN(n int) string {
	if n == 1 {
		return "day"
	}
	return "days"
}

func pluralDaysRU(n int) string {
	if n < 0 {
		n = -n
	}
	mod100 := n % 100
	mod10 := n % 10
	switch {
	case mod100 >= 11 && mod100 <= 14:
		return "дней"
	case mod10 == 1:
		return "день"
	case mod10 >= 2 && mod10 <= 4:
		return "дня"
	default:
		return "дней"
	}
}

var catalogEN = Catalog{
	LangCode:            LangEN,
	LangName:            "English (en)",
	QuarterShortFmt:     "Q%d",
	ColWeight:           "Weight",
	ModalRenameSubj:     "Rename Subject — %s",
	LblNewSubject:       "New subject name (updates grades, HW, exams, schedule, notes):",
	StatusSubjRenamed:   "Renamed «%s» → «%s» (%d records updated)",
	ErrSameSubject:      "Enter a different non-empty subject name",
	ModalBackups:        "BACKUPS — SELECT TO RESTORE",
	NoBackups:           "  No backups found in .ediary_backups/ yet. Press [b] to create one.",
	StatusRestored:      "Restored from backup: %s (u to undo)",
	StatusRestoreErr:    "Restore error: %v",
	StatusSimApplied:    "Added %d simulated grade(s) to «%s» (u to undo)",
	StatusSimEmptyApply: "Add simulated grades (2–5) before applying",
	FooterBackups:       "↑/↓: select backup • Enter: restore • b: create new backup • Esc: close",

	AppTitle:       "ELECTRONIC DIARY",
	AvgBadge:       "Avg: %.2f",
	FilterBadge:    "Filter: %s",
	AllQuarters:    "All quarters",
	QuarterFmt:     "Quarter %d",
	Tabs:           [7]string{"1. Overview", "2. Grades", "3. Homework", "4. Exams", "5. Stats", "6. Schedule", "7. Settings"},
	Weekdays:       [6]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	ShortWeekdays:  [6]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	Sunday:         "Sunday",
	SortLabels:     [4]string{"Date (newest)", "Subject (A→Z)", "Grade (5→1)", "Weight (×3→×1)"},
	SortPrefix:     "  Sort: %s (press s)",
	DayPrefix:      "  Day: ",
	ShowingRange:   "  Showing %d–%d of %d",
	DefaultKind:    "Test",
	YesWord:        "yes",
	NoWord:         "no",
	PeriodLabel:    "Period",
	GeneratedLabel: "Generated",

	DashTitle:        "DAILY OVERVIEW • %s • %s",
	DashAvg:          "Average (%s): ",
	DashGrades:       "Grades: %d",
	DashActiveHW:     "Active HW: %d",
	DashOverdue:      "Overdue: %d",
	DashSchedule:     "Today's schedule (%s)",
	DashScheduleSun:  "Today's schedule (Sunday)",
	DashNoLessons:    "  No lessons scheduled for today.",
	DashUrgentHW:     "Upcoming & important homework",
	DashNoUrgentHW:   "  ✓ No urgent or overdue homework.",
	DashExams:        "Upcoming tests & exams",
	DashNoExams:      "  ✓ No upcoming tests or exams.",
	DashFocus:        "Subjects to watch (at risk or close to next grade)",
	DashAllSafe:      "  ✓ All subjects are comfortably above thresholds.",
	DashDistribution: "Grade distribution",
	DashNoGradesYet:  "  No grades recorded for this period yet.",
	RoomShort:        "rm.",
	ToGrade4Fmt:      "to «4»: +%d×«5»",
	ToGrade5Fmt:      "to «5»: +%d×«5»",

	ColDate:       "Date",
	ColQuarter:    "Qtr",
	ColSubject:    "Subject",
	ColGrade:      "Grade",
	ColComment:    "Comment",
	ColStatus:     "Status",
	ColDue:        "Due",
	ColTask:       "Task",
	ColReady:      "Ready",
	ColLeft:       "Countdown",
	ColType:       "Type",
	ColTitleNotes: "Title / notes",
	ColAvg:        "Avg",
	ColFinal:      "Final",
	ColToFmt:      "To %.2f",
	ColTrend:      "Trend",
	ColProgress:   "Progress",
	ColNum:        "#",
	ColTime:       "Time",
	ColRoom:       "Room",
	ColTeacher:    "Teacher",
	ColNotes:      "Notes",

	NoGrades:        "\n  No grades found. Press [a] to add one or [Esc] to clear the filter.\n",
	NoHW:            "\n  No homework tasks. Press [a] to add one.\n",
	NoExams:         "\n  No tests or exams found. Press [a] to add one.\n",
	NoStats:         "  Not enough data to calculate statistics for this period.\n",
	NoLessons:       "\n  No lessons on this day. Press [a] to add one.\n",
	HWAllNote:       "  Showing all homework (f — hide completed, X — clear completed)",
	HWHiddenNote:    "  Completed homework hidden (f — show all)",
	ExamsUpNote:     "  Showing upcoming exams (f — show past, Space — toggle ready)",
	ExamsAllNote:    "  Showing all tests and exams (f — hide past)",
	StatsSummaryFmt: "Period: %s • Grades: %d • HW: %d/%d • Avg: %.2f • Thresholds: %.2f/%.2f/%.2f",
	StatsHintNote:   "  Enter/c: calculator • n: subject note • g: scope • m: mode",
	SubjectNoteLine: "  Note (%s): %s",
	NoSubjectNote:   "  No note for %s yet (press n to add teacher/notes).",

	CalcTitleFmt:    "QUARTER CALCULATOR & SIMULATOR: %s (%d/%d)",
	CalcActualFmt:   "Actual average: %s  (sum: %d, weight: %d, grades: %d)  trend: %s\n",
	CalcSimLabel:    "What-If simulation: ",
	CalcSimEmpty:    "empty (press 2/3/4/5 to try hypothetical grades)",
	CalcForecastFmt: "Simulated forecast: %s  (%s%.2f)  trend: %s\n",
	CalcWeightFmt:   "Weight of planned grades: %s  (press w to cycle)\n\n",
	CalcGoalFmt:     "Target «%d» (from %.2f): ",
	CalcReached:     "✓ Threshold reached",
	CalcReachedTag:  "✓ ok",
	CalcMarginZero:  "  (safety margin on «%d» ×%d: 0 — on the edge)",
	CalcMarginAllow: "  (margin: up to %d× «%d» ×%d allowed)",
	CalcUnreachable: "unreachable",
	CalcNeedFmt:     "need %s (weight ×%d)\n",
	CalcNeedItemFmt: "%d× «%d»",
	CalcOrWord:      "  or  ",

	ChartTitleFmt: "WEEKLY TREND • %s (%s)",
	ChartAllSubj:  "All subjects",
	ChartModeCum:  "cumulative",
	ChartModeWeek: "weekly",
	ChartEmpty:    "  Not enough grades in this period to plot a weekly chart.",
	ChartHint:     "  g: toggle scope (subject / all)  •  m: mode (cumulative / weekly)",

	SettingsTitleFmt: "DIARY SETTINGS • v%s",
	SetOwner:         "  Owner:                 %s\n",
	SetStorage:       "  Storage:               %s (%s)\n",
	SetTheme:         "  Theme:                 %s  (press t to switch)\n",
	SetLanguage:      "  Language:              %s  (press L to switch)\n",
	SetThresh3:       "  Threshold for «3»:     %.2f\n",
	SetThresh4:       "  Threshold for «4»:     %.2f\n",
	SetThresh5:       "  Threshold for «5»:     %.2f\n",
	SetUndoRedo:      "  Undo / Redo stack:     undo: %d  •  redo: %d\n",
	SetSubjects:      "  Unique subjects:       %d\n",
	SetNotes:         "  Subject notes saved:   %d\n\n",
	SettingsHint1:    "  Press [Enter] or [r] to edit owner and rounding thresholds; [b] to create a backup.",
	SettingsHint2:    "  CLI tip: ediary -file diary_data.json (default SQLite: diary.db) • -lang en|ru.",

	ModalAddGrade:    "New Grade",
	ModalEditGrade:   "Edit Grade",
	ModalAddHW:       "New Homework",
	ModalEditHW:      "Edit Homework",
	ModalAddExam:     "New Test / Exam",
	ModalEditExam:    "Edit Test / Exam",
	ModalAddLesson:   "New Lesson (%s)",
	ModalEditLesson:  "Edit Lesson (%s)",
	ModalSubjectNote: "Subject Note — %s",
	ModalSettings:    "Diary Settings & Thresholds",
	ModalFilter:      "Search & Filter",
	ModalExport:      "Export Report (.json / .md / .csv)",
	ModalImport:      "Import Diary from JSON",
	HelpTitleFmt:     "KEYBOARD & MOUSE SHORTCUTS — ediary v%s",
	HelpRows: []HelpRow{
		{"1–7 / Tab / click tab", "Switch tabs"},
		{"↑/↓, j/k or mouse wheel", "Navigate and scroll lists"},
		{"[  and  ]", "Switch quarter filter (All, Q1–Q4)"},
		{"/  and  Esc", "Search by subject/text and clear filter"},
		{"a / r / d", "Add / edit / delete selected item"},
		{"n  (Grades / Stats)", "Add or edit subject note (teacher, topics)"},
		{"c / Enter / RMB in Stats", "Quarter calculator & What-If simulator"},
		{"g  and  m  (in Stats)", "Weekly chart: subject/all & cumulative/weekly"},
		{"s  (in Grades)", "Cycle sort order (date, subject, grade, weight)"},
		{"Space / click [ ] / RMB (HW)", "Toggle done / priority (!); f hide, X clear done"},
		{"Space / f  (in Exams)", "Toggle prepared / hide or show past exams"},
		{"←/→, click day, 0 (Schedule)", "Switch weekday and jump to today"},
		{"u  and  Ctrl+R", "Undo and Redo changes"},
		{"t  /  L  /  b", "Switch theme / switch language (EN↔RU) / backup DB"},
		{"e  and  i", "Export (.json, .md, .csv) and import from JSON"},
		{"?  /  q", "Open help / quit application"}, {"R  (Grades / Stats / Exams)", "Rename subject across all sections"},
		{"B  /  b", "Open backup manager (restore) / create instant backup"},
	},

	LblSubject:     "Subject:",
	LblGradeVal:    "Grade (1–5):",
	LblWeight:      "Weight (1–3):",
	LblQuarter:     "Quarter (1–4):",
	LblDate:        "Date (YYYY-MM-DD):",
	LblComment:     "Comment:",
	LblTask:        "Task description:",
	LblDueDate:     "Due date (YYYY-MM-DD):",
	LblPriority:    "Important (yes/no):",
	LblExamTitle:   "Title / topic:",
	LblExamKind:    "Type (Test / Exam / Quiz / Olympiad):",
	LblRoom:        "Room:",
	LblExamNotes:   "Preparation notes:",
	LblStartTime:   "Start time (HH:MM):",
	LblTeacher:     "Teacher (optional):",
	LblNotes:       "Subject notes (leave both empty to delete):",
	LblOwner:       "Owner:",
	LblThresh3:     "Threshold for «3» (e.g. 2.50):",
	LblThresh4:     "Threshold for «4» (e.g. 3.50):",
	LblThresh5:     "Threshold for «5» (e.g. 4.50):",
	LblFilterQuery: "Search query (empty to reset):",
	LblExportFile:  "Output filename:",
	LblImportFile:  "JSON file path:",

	PhSubject:   "e.g. Mathematics",
	PhGrade:     "1 to 5",
	PhWeight:    "1 (regular), 2 (test), 3 (final)",
	PhQuarter:   "1, 2, 3, or 4",
	PhDate:      "YYYY-MM-DD",
	PhComment:   "Optional comment",
	PhTask:      "Assignment details",
	PhYesNo:     "yes / no",
	PhExamTitle: "Topic or exam name",
	PhExamKind:  "Test / Exam / Quiz",
	PhRoom:      "e.g. 304",
	PhExamNotes: "Topics to review (optional)",
	PhStartTime: "HH:MM (e.g. 08:30)",
	PhTeacher:   "Teacher name",
	PhNotes:     "Textbook, syllabus links, grading rules",
	PhOwner:     "Diary owner name",
	PhFilter:    "Subject or keyword (empty to clear)",
	PhExport:    "Filename (.json, .md, or .csv)",
	PhImport:    "Path to JSON file",

	StatusLoaded:        "ediary v%s • %s (%s)",
	StatusCanceled:      "Canceled",
	StatusFilterCleared: "Filter cleared",
	StatusFilterSet:     "Filter: «%s»",
	StatusPeriodSet:     "Period: %s",
	StatusSortSet:       "Sort: %s",
	StatusThemeSet:      "Theme changed to: %s",
	StatusLangSet:       "Language changed to: %s",
	StatusUndoOK:        "Change undone (Undo)",
	StatusUndoEmpty:     "Nothing to undo",
	StatusRedoOK:        "Change restored (Redo)",
	StatusRedoEmpty:     "Nothing to redo",
	StatusSaveErr:       "Save error: %v",
	StatusGradeAdded:    "Added grade %d (×%d) for «%s»",
	StatusGradeUpdated:  "Grade updated",
	StatusGradeDeleted:  "Grade deleted (u to undo)",
	StatusHWAdded:       "Added homework for «%s»",
	StatusHWUpdated:     "Homework updated",
	StatusHWDeleted:     "Homework deleted (u to undo)",
	StatusHWToggled:     "Homework status updated",
	StatusHWPrioToggled: "Homework priority updated",
	StatusHWHidden:      "Completed homework hidden",
	StatusHWShown:       "Showing all homework",
	StatusHWCleared:     "Removed %d completed tasks (u to undo)",
	StatusHWNoneClear:   "No completed homework to clear",
	StatusExamAdded:     "Added «%s» (%s)",
	StatusExamUpdated:   "Test/exam updated",
	StatusExamDeleted:   "Test/exam deleted (u to undo)",
	StatusExamToggled:   "Preparation status updated",
	StatusExamsUpOnly:   "Showing upcoming exams only",
	StatusExamsAll:      "Showing all exams (including past)",
	StatusLessonAdded:   "Added «%s» on %s",
	StatusLessonUpdated: "Lesson updated",
	StatusLessonDeleted: "Lesson deleted (u to undo)",
	StatusNoteSaved:     "Saved note for «%s»",
	StatusNoteDeleted:   "Deleted note for «%s»",
	StatusSettingsSaved: "Settings saved",
	StatusExported:      "Exported to %s",
	StatusExportErr:     "Export error: %v",
	StatusImported:      "Diary imported (u to undo)",
	StatusImportErr:     "Import error: %v",
	StatusBackupOK:      "Backup created: %s",
	StatusBackupErr:     "Backup error: %v",
	StatusNoCalcData:    "No grades available for calculator",
	StatusTodayJump:     "Jumped to today: %s",
	StatusChartAll:      "Chart: overall average across all subjects",
	StatusChartSubj:     "Chart: selected subject",
	StatusChartCum:      "Chart mode: cumulative average",
	StatusChartWeek:     "Chart mode: weekly average",

	ErrSubjectEmpty:  "Enter a subject name",
	ErrGradeRange:    "Grade must be an integer from 1 to 5",
	ErrWeightRange:   "Weight must be 1, 2, or 3",
	ErrQuarterRange:  "Quarter must be 1, 2, 3, or 4",
	ErrDateFormat:    "Invalid date format: use YYYY-MM-DD",
	ErrTimeFormat:    "Invalid time format: use HH:MM (e.g. 08:30)",
	ErrHWFields:      "Enter both subject and task description",
	ErrExamFields:    "Enter both subject and exam title",
	ErrOwnerEmpty:    "Owner name cannot be empty",
	ErrThreshOrder:   "Thresholds must satisfy: 1.0 < T3 < T4 < T5 <= 5.0",
	ErrNoSubjectPick: "Select a grade or subject first to edit its note",

	FooterDefault:  "1-7/Tab/Mouse: tabs • [/]: quarter • c: calc • /: search • L: EN/RU • t: theme • b: backup • ?: help • q: quit",
	FooterGrades:   "a/r/d: add/edit/del • n: subject note • s: sort • c: calc • u: undo • L: EN/RU • ?: help",
	FooterHW:       "Space/Click [ ]: done • p/RMB: priority (!) • f: hide done • X: clear done • a/r/d • ?: help",
	FooterExams:    "a/r/d: add/edit/del • Space/Click [ ]: ready • f: toggle past • u: undo • ?: help",
	FooterStats:    "Enter/2×Click/c: calc • n: subject note • g: subject/all • m: cum/week • ?: help",
	FooterSchedule: "←/→/Click: day • 0: today • a/r/d: add/edit/del • u: undo • ?: help",
	FooterSettings: "Enter/r: edit • L: EN/RU • t: theme • b: backup • e/i: export/import • ?: help",
	FooterCalc:     "←/→/Wheel: subject • 2-5: sim • w: weight • A: apply to diary • Backspace: pop • x: reset • Esc: close",

	FooterHelp:  "Press Esc, Enter, ?, or click anywhere to close help",
	FooterModal: "Tab/↑/↓: fields • →/Ctrl+E: autocomplete subject • Enter: next • Ctrl+S: save • Esc: cancel",

	ReportTitleFmt:   "# Academic Report — %s\n\n",
	ReportOverallAvg: "Overall average",
	ReportThresholds: "Rounding thresholds",
	ReportStatsSec:   "## Statistics & Targets\n\n",
	ReportGradesSec:  "\n## Grades\n\n",
	ReportExamsSec:   "\n## Upcoming Tests & Exams\n\n",
	ReportNotesSec:   "\n## Subject Notes\n\n",
	ReportReached:    "ok",
	SummaryHeaderFmt: "Electronic Diary — %s (%s)\n",
	SummaryMetrics:   "Overall avg: %.2f (grades: %d) | Active HW: %d (overdue: %d)\n\n",
	SummaryLessons:   "Today's lessons (%s):\n",
	SummaryHW:        "Upcoming / important homework:\n",
	SummaryExams:     "Upcoming tests & exams:\n",
	SummaryStats:     "Subject averages:\n",
}

var catalogRU = Catalog{
	LangCode:            LangRU,
	LangName:            "Русский (ru)",
	QuarterShortFmt:     "Ч%d",
	ColWeight:           "Вес",
	ModalRenameSubj:     "Переименовать предмет — %s",
	LblNewSubject:       "Новое название (обновит оценки, ДЗ, экзамены, расписание, заметки):",
	StatusSubjRenamed:   "Переименовано «%s» → «%s» (обновлено записей: %d)",
	ErrSameSubject:      "Введите новое непустое название предмета",
	ModalBackups:        "БЭКАПЫ — ВЫБЕРИТЕ ДЛЯ ВОССТАНОВЛЕНИЯ",
	NoBackups:           "  Бэкапов в .ediary_backups/ пока нет. Нажмите [b], чтобы создать.",
	StatusRestored:      "Восстановлено из бэкапа: %s (u — отменить)",
	StatusRestoreErr:    "Ошибка восстановления: %v",
	StatusSimApplied:    "Добавлено %d оценок из симуляции по «%s» (u — отменить)",
	StatusSimEmptyApply: "Сначала добавьте оценки в симуляцию (2–5)",
	FooterBackups:       "↑/↓: выбор бэкапа • Enter: восстановить • b: создать новый • Esc: закрыть",

	AppTitle:       "ЭЛЕКТРОННЫЙ ДНЕВНИК",
	AvgBadge:       "Ср. балл: %.2f",
	FilterBadge:    "Фильтр: %s",
	AllQuarters:    "Все четверти",
	QuarterFmt:     "%d четверть",
	Tabs:           [7]string{"1. Обзор", "2. Оценки", "3. ДЗ", "4. Экзамены", "5. Статистика", "6. Расписание", "7. Настройки"},
	Weekdays:       [6]string{"Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота"},
	ShortWeekdays:  [6]string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб"},
	Sunday:         "Воскресенье",
	SortLabels:     [4]string{"Дата (новые)", "Предмет (А→Я)", "Оценка (5→1)", "Вес (×3→×1)"},
	SortPrefix:     "  Сортировка: %s (клавиша s)",
	DayPrefix:      "  День: ",
	ShowingRange:   "  Показаны %d–%d из %d",
	DefaultKind:    "Контрольная",
	YesWord:        "да",
	NoWord:         "нет",
	PeriodLabel:    "Период",
	GeneratedLabel: "Сформировано",

	DashTitle:        "ОБЗОР ДНЯ • %s • %s",
	DashAvg:          "Средний балл (%s): ",
	DashGrades:       "Оценок: %d",
	DashActiveHW:     "ДЗ активно: %d",
	DashOverdue:      "Просрочено: %d",
	DashSchedule:     "Расписание на сегодня (%s)",
	DashScheduleSun:  "Расписание на сегодня (Воскресенье)",
	DashNoLessons:    "  На сегодня уроков не запланировано.",
	DashUrgentHW:     "Ближайшие и важные ДЗ",
	DashNoUrgentHW:   "  ✓ Срочных и просроченных заданий нет.",
	DashExams:        "Ближайшие контрольные и экзамены",
	DashNoExams:      "  ✓ Предстоящих контрольных и экзаменов нет.",
	DashFocus:        "Фокус по оценкам (риск или близко к росту)",
	DashAllSafe:      "  ✓ Все предметы уверенно выше порогов.",
	DashDistribution: "Распределение оценок",
	DashNoGradesYet:  "  За выбранный период оценок пока нет.",
	RoomShort:        "каб.",
	ToGrade4Fmt:      "до «4»: +%d×«5»",
	ToGrade5Fmt:      "до «5»: +%d×«5»",

	ColDate:       "Дата",
	ColQuarter:    "Четв",
	ColSubject:    "Предмет",
	ColGrade:      "Оценка",
	ColComment:    "Комментарий",
	ColStatus:     "Статус",
	ColDue:        "Срок",
	ColTask:       "Задание",
	ColReady:      "Готов",
	ColLeft:       "Осталось",
	ColType:       "Тип",
	ColTitleNotes: "Название / заметки",
	ColAvg:        "Ср.балл",
	ColFinal:      "Итог",
	ColToFmt:      "До %.2f",
	ColTrend:      "Динамика",
	ColProgress:   "Прогресс",
	ColNum:        "№",
	ColTime:       "Время",
	ColRoom:       "Кабинет",
	ColTeacher:    "Преподаватель",
	ColNotes:      "Заметки",

	NoGrades:        "\n  Оценок не найдено. Нажмите [a] для добавления или [Esc] для сброса фильтра.\n",
	NoHW:            "\n  Домашних заданий нет. Нажмите [a], чтобы добавить.\n",
	NoExams:         "\n  Контрольных и экзаменов не найдено. Нажмите [a], чтобы добавить.\n",
	NoStats:         "  Нет данных для расчета статистики за выбранный период.\n",
	NoLessons:       "\n  На этот день уроков нет. Нажмите [a], чтобы добавить.\n",
	HWAllNote:       "  Показаны все ДЗ (f — скрыть готовые, X — очистить готовые)",
	HWHiddenNote:    "  Выполненные ДЗ скрыты (f — показать все)",
	ExamsUpNote:     "  Показаны предстоящие работы (f — показать прошедшие, Space — готовность)",
	ExamsAllNote:    "  Показаны все контрольные и экзамены (f — скрыть прошедшие)",
	StatsSummaryFmt: "Период: %s • Оценок: %d • ДЗ: %d/%d • Ср. балл: %.2f • Пороги: %.2f/%.2f/%.2f",
	StatsHintNote:   "  Enter/c: калькулятор • n: заметка по предмету • g: охват • m: режим",
	SubjectNoteLine: "  Заметка (%s): %s",
	NoSubjectNote:   "  Для «%s» нет заметки (нажмите n, чтобы добавить преподавателя/темы).",

	CalcTitleFmt:    "КАЛЬКУЛЯТОР И СИМУЛЯТОР: %s (%d/%d)",
	CalcActualFmt:   "Фактический балл: %s  (сумма: %d, вес: %d, оценок: %d)  тренд: %s\n",
	CalcSimLabel:    "Симуляция «Что если»: ",
	CalcSimEmpty:    "пусто (нажмите 2/3/4/5, чтобы примерить оценки)",
	CalcForecastFmt: "Прогноз после симуляции: %s  (%s%.2f)  тренд: %s\n",
	CalcWeightFmt:   "Вес новых оценок: %s  (клавиша w для переключения)\n\n",
	CalcGoalFmt:     "Цель «%d» (от %.2f): ",
	CalcReached:     "✓ Порог достигнут",
	CalcReachedTag:  "✓ есть",
	CalcMarginZero:  "  (запас на «%d» ×%d: 0 — на границе)",
	CalcMarginAllow: "  (запас: до %d шт. «%d» ×%d)",
	CalcUnreachable: "недостижимо",
	CalcNeedFmt:     "нужно %s (вес ×%d)\n",
	CalcNeedItemFmt: "%d шт. «%d»",
	CalcOrWord:      "  или  ",

	ChartTitleFmt: "ДИНАМИКА ПО НЕДЕЛЯМ • %s (%s)",
	ChartAllSubj:  "Все предметы",
	ChartModeCum:  "накопительный",
	ChartModeWeek: "за неделю",
	ChartEmpty:    "  Недостаточно оценок за выбранный период для построения графика.",
	ChartHint:     "  g: переключить (предмет / все)  •  m: режим (накопительный / за неделю)",

	SettingsTitleFmt: "ПАРАМЕТРЫ ДНЕВНИКА • v%s",
	SetOwner:         "  Владелец:              %s\n",
	SetStorage:       "  Хранилище:             %s (%s)\n",
	SetTheme:         "  Тема оформления:       %s  (клавиша t для смены)\n",
	SetLanguage:      "  Язык интерфейса:       %s  (клавиша L для смены)\n",
	SetThresh3:       "  Порог четвертной «3»:  %.2f\n",
	SetThresh4:       "  Порог четвертной «4»:  %.2f\n",
	SetThresh5:       "  Порог четвертной «5»:  %.2f\n",
	SetUndoRedo:      "  Стек Undo / Redo:      отмен: %d  •  повторов: %d\n",
	SetSubjects:      "  Уникальных предметов:  %d\n",
	SetNotes:         "  Заметок по предметам:  %d\n\n",
	SettingsHint1:    "  Нажмите [Enter] или [r], чтобы изменить владельца и пороги; [b] — создать бэкап.",
	SettingsHint2:    "  CLI: ediary -file diary_data.json (по умолчанию SQLite: diary.db) • -lang en|ru.",

	ModalAddGrade:    "Новая оценка",
	ModalEditGrade:   "Редактирование оценки",
	ModalAddHW:       "Новое домашнее задание",
	ModalEditHW:      "Редактирование ДЗ",
	ModalAddExam:     "Новая контрольная / экзамен",
	ModalEditExam:    "Редактирование контрольной / экзамена",
	ModalAddLesson:   "Новый урок (%s)",
	ModalEditLesson:  "Редактирование урока (%s)",
	ModalSubjectNote: "Заметка по предмету — %s",
	ModalSettings:    "Настройки дневника и порогов",
	ModalFilter:      "Поиск и фильтрация",
	ModalExport:      "Экспорт отчета (.json / .md / .csv)",
	ModalImport:      "Импорт дневника из JSON",
	HelpTitleFmt:     "СПРАВКА ПО УПРАВЛЕНИЮ — ediary v%s",
	HelpRows: []HelpRow{
		{"1–7 / Tab / клик по вкладке", "Переключение вкладок"},
		{"↑/↓, j/k или колесо мыши", "Навигация и прокрутка списков"},
		{"[  и  ]", "Фильтр четверти (Все, 1–4 четв.)"},
		{"/  и  Esc", "Поиск по предмету/тексту и сброс фильтра"},
		{"a / r / d", "Добавить / редактировать / удалить запись"},
		{"n  (Оценки / Статистика)", "Добавить или изменить заметку по предмету"},
		{"c / Enter / ПКМ в Статистике", "Калькулятор четверти и симулятор «Что если»"},
		{"g  и  m  (в Статистике)", "График: предмет/общий и накопительный/за неделю"},
		{"s  (во вкладке Оценки)", "Сортировка (дата, предмет, балл, вес)"},
		{"Space / клик [ ] / ПКМ (в ДЗ)", "Выполнено / важно (!); f — скрыть, X — очистить готовые"},
		{"Space / f  (в Экзаменах)", "Отметить готовность / скрыть или показать прошедшие"},
		{"←/→, клик по дню, 0", "Выбор дня недели и возврат на сегодня в Расписании"},
		{"u  и  Ctrl+R", "Отмена (Undo) и возврат (Redo) изменений"},
		{"t  /  L  /  b", "Сменить тему / сменить язык (EN↔RU) / создать бэкап"},
		{"e  и  i", "Экспорт (.json, .md, .csv) и импорт из JSON"},
		{"?  /  q", "Открыть справку / выход из приложения"}, {"R  (Оценки / Статистика)", "Переименовать предмет во всех разделах сразу"},
		{"B  /  b", "Менеджер бэкапов (восстановление) / быстрый бэкап"},
	},

	LblSubject:     "Предмет:",
	LblGradeVal:    "Оценка (1–5):",
	LblWeight:      "Вес (1–3):",
	LblQuarter:     "Четверть (1–4):",
	LblDate:        "Дата (ГГГГ-ММ-ДД):",
	LblComment:     "Комментарий:",
	LblTask:        "Описание задания:",
	LblDueDate:     "Дедлайн (ГГГГ-ММ-ДД):",
	LblPriority:    "Важное (да/нет):",
	LblExamTitle:   "Название / тема:",
	LblExamKind:    "Тип (Контрольная / Экзамен / Зачет):",
	LblRoom:        "Кабинет:",
	LblExamNotes:   "Заметки к подготовке:",
	LblStartTime:   "Время начала (ЧЧ:ММ):",
	LblTeacher:     "Преподаватель (необязательно):",
	LblNotes:       "Заметки (оставьте оба поля пустыми для удаления):",
	LblOwner:       "Владелец:",
	LblThresh3:     "Порог на «3» (например, 2.50):",
	LblThresh4:     "Порог на «4» (например, 3.50):",
	LblThresh5:     "Порог на «5» (например, 4.50):",
	LblFilterQuery: "Запрос (пустая строка — сброс):",
	LblExportFile:  "Имя файла:",
	LblImportFile:  "Путь к JSON-файлу:",

	PhSubject:   "Например: Математика",
	PhGrade:     "От 1 до 5",
	PhWeight:    "1 (обычная), 2 (контрольная), 3 (итоговая)",
	PhQuarter:   "1, 2, 3 или 4",
	PhDate:      "ГГГГ-ММ-ДД",
	PhComment:   "Комментарий (необязательно)",
	PhTask:      "Описание задания",
	PhYesNo:     "да / нет",
	PhExamTitle: "Тема или название работы",
	PhExamKind:  "Контрольная / Экзамен / Зачет",
	PhRoom:      "Например: 304",
	PhExamNotes: "Темы для повторения (необязательно)",
	PhStartTime: "ЧЧ:ММ (например, 08:30)",
	PhTeacher:   "Имя преподавателя",
	PhNotes:     "Учебник, критерии оценок, полезные ссылки",
	PhOwner:     "Имя владельца дневника",
	PhFilter:    "Название предмета или слово (пусто — сброс)",
	PhExport:    "Имя файла (.json, .md или .csv)",
	PhImport:    "Путь к JSON-файлу",

	StatusLoaded:        "ediary v%s • %s (%s)",
	StatusCanceled:      "Отменено",
	StatusFilterCleared: "Фильтр сброшен",
	StatusFilterSet:     "Фильтр: «%s»",
	StatusPeriodSet:     "Период: %s",
	StatusSortSet:       "Сортировка: %s",
	StatusThemeSet:      "Тема изменена на: %s",
	StatusLangSet:       "Язык изменен на: %s",
	StatusUndoOK:        "Действие отменено (Undo)",
	StatusUndoEmpty:     "Нет действий для отмены",
	StatusRedoOK:        "Действие возвращено (Redo)",
	StatusRedoEmpty:     "Нет действий для повтора",
	StatusSaveErr:       "Ошибка сохранения: %v",
	StatusGradeAdded:    "Добавлена оценка %d (×%d) по предмету «%s»",
	StatusGradeUpdated:  "Оценка обновлена",
	StatusGradeDeleted:  "Оценка удалена (u — отменить)",
	StatusHWAdded:       "Добавлено ДЗ по предмету «%s»",
	StatusHWUpdated:     "Домашнее задание обновлено",
	StatusHWDeleted:     "ДЗ удалено (u — отменить)",
	StatusHWToggled:     "Статус задания обновлен",
	StatusHWPrioToggled: "Приоритет ДЗ изменен",
	StatusHWHidden:      "Выполненные ДЗ скрыты",
	StatusHWShown:       "Показаны все ДЗ",
	StatusHWCleared:     "Удалено выполненных ДЗ: %d (u — отменить)",
	StatusHWNoneClear:   "Нет выполненных ДЗ для очистки",
	StatusExamAdded:     "Добавлено событие «%s» (%s)",
	StatusExamUpdated:   "Контрольная/экзамен обновлены",
	StatusExamDeleted:   "Контрольная/экзамен удалены (u — отменить)",
	StatusExamToggled:   "Статус подготовки обновлен",
	StatusExamsUpOnly:   "Показаны только предстоящие работы",
	StatusExamsAll:      "Показаны все работы (включая прошедшие)",
	StatusLessonAdded:   "Урок «%s» добавлен в %s",
	StatusLessonUpdated: "Урок обновлен",
	StatusLessonDeleted: "Урок удален (u — отменить)",
	StatusNoteSaved:     "Заметка для «%s» сохранена",
	StatusNoteDeleted:   "Заметка для «%s» удалена",
	StatusSettingsSaved: "Настройки сохранены",
	StatusExported:      "Экспортировано в %s",
	StatusExportErr:     "Ошибка экспорта: %v",
	StatusImported:      "Дневник импортирован (u — отменить)",
	StatusImportErr:     "Ошибка импорта: %v",
	StatusBackupOK:      "Бэкап создан: %s",
	StatusBackupErr:     "Ошибка бэкапа: %v",
	StatusNoCalcData:    "Нет оценок для расчета целей",
	StatusTodayJump:     "Переход к текущему дню: %s",
	StatusChartAll:      "График: общий средний балл по всем предметам",
	StatusChartSubj:     "График: выбранный предмет",
	StatusChartCum:      "Режим графика: накопительный средний",
	StatusChartWeek:     "Режим графика: средний за каждую неделю",

	ErrSubjectEmpty:  "Введите название предмета",
	ErrGradeRange:    "Оценка должна быть от 1 до 5",
	ErrWeightRange:   "Вес должен быть 1, 2 или 3",
	ErrQuarterRange:  "Четверть должна быть от 1 до 4",
	ErrDateFormat:    "Формат даты: ГГГГ-ММ-ДД",
	ErrTimeFormat:    "Формат времени: ЧЧ:ММ (например, 08:30)",
	ErrHWFields:      "Заполните предмет и описание задания",
	ErrExamFields:    "Заполните предмет и название работы",
	ErrOwnerEmpty:    "Имя владельца не может быть пустым",
	ErrThreshOrder:   "Пороги должны удовлетворять условию: 1.0 < T3 < T4 < T5 <= 5.0",
	ErrNoSubjectPick: "Выберите оценку или предмет для редактирования заметки",

	FooterDefault:  "1-7/Tab/Мышь: вкладки • [/]: четверть • c: калькулятор • /: поиск • L: EN/RU • t: тема • b: бэкап • ?: справка • q: выход",
	FooterGrades:   "a/r/d: доб/прав/удал • n: заметка • s: сорт • c: калькулятор • u: undo • L: EN/RU • ?: справка",
	FooterHW:       "Space/Клик [ ]: выполнено • p/ПКМ: важно (!) • f: скрыть готовые • X: очистить • a/r/d • ?: справка",
	FooterExams:    "a/r/d: доб/прав/удал • Space/Клик [ ]: готовность • f: скрыть/показать прошедшие • u: undo • ?: справка",
	FooterStats:    "Enter/Клик×2/c: калькулятор • n: заметка • g: предмет/все • m: накопительный/неделя • ?: справка",
	FooterSchedule: "←/→/Клик: день • 0: сегодня • a/r/d: доб/прав/удал • u: undo • ?: справка",
	FooterSettings: "Enter/r: правка • L: EN/RU • t: тема • b: бэкап • e/i: экспорт/импорт • ?: справка",
	FooterCalc:     "←/→/Колесо: предмет • 2-5: симуляция • w: вес • A: сохранить в дневник • Backspace: назад • x: сброс • Esc: закрыть",
	FooterHelp:     "Нажмите Esc, Enter, ? или кликните мышью чтобы закрыть справку",
	FooterModal:    "Tab/↑/↓: поля • →/Ctrl+E: автодополнение предмета • Enter: далее • Ctrl+S: сохранить • Esc: отмена",

	ReportTitleFmt:   "# Отчет по успеваемости — %s\n\n",
	ReportOverallAvg: "Общий средний балл",
	ReportThresholds: "Пороги округления",
	ReportStatsSec:   "## Статистика и цели\n\n",
	ReportGradesSec:  "\n## Оценки\n\n",
	ReportExamsSec:   "\n## Предстоящие контрольные и экзамены\n\n",
	ReportNotesSec:   "\n## Заметки по предметам\n\n",
	ReportReached:    "есть",
	SummaryHeaderFmt: "Электронный дневник — %s (%s)\n",
	SummaryMetrics:   "Общий средний балл: %.2f (оценок: %d) | Активных ДЗ: %d (просрочено: %d)\n\n",
	SummaryLessons:   "Уроки сегодня (%s):\n",
	SummaryHW:        "Ближайшие / важные ДЗ:\n",
	SummaryExams:     "Ближайшие контрольные и экзамены:\n",
	SummaryStats:     "Средний балл по предметам:\n",
}
