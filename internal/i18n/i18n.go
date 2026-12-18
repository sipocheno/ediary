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
	AppTitle        string
	AvgBadge        string
	FilterBadge     string
	DraftsBadgeFmt  string
	AllQuarters     string
	QuarterFmt      string
	QuarterShortFmt string
	Tabs            [8]string
	Weekdays        [6]string
	ShortWeekdays   [6]string
	ShortMonths     [12]string
	Sunday          string
	SortLabels      [4]string
	SortPrefix      string
	DayPrefix       string
	ShowingRange    string
	DefaultKind     string
	YesWord         string
	NoWord          string
	PeriodLabel     string
	GeneratedLabel  string

	// Dashboard
	DashTitle        string
	DashAvg          string
	DashGrades       string
	DashActiveHW     string
	DashOverdue      string
	DashStudyMetric  string
	DashStreakMetric string
	DashSchedule     string
	DashScheduleSun  string
	DashNoLessons    string
	DashUrgentHW     string
	DashNoUrgentHW   string
	DashExams        string
	DashNoExams      string
	DashFocus        string
	DashAllSafe      string
	DashDriftSec     string
	DashNoDrift      string
	DashDistribution string
	DashNoGradesYet  string
	RoomShort        string
	ToGrade4Fmt      string
	ToGrade5Fmt      string
	GoalMetTag       string
	GoalMissFmt      string

	// Table headers
	ColDate       string
	ColQuarter    string
	ColSubject    string
	ColGrade      string
	ColWeight     string
	ColDraft      string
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
	ColYearAvg    string
	ColAnnual     string
	ColToFmt      string
	ColDrift      string
	ColTrend      string
	ColProgress   string
	ColNum        string
	ColTime       string
	ColRoom       string
	ColTeacher    string
	ColTarget     string
	ColNotes      string
	ColMinutes    string

	// Empty states, filter notes, analytics & quarter matrix
	NoGrades           string
	NoHW               string
	NoExams            string
	NoStats            string
	NoLessons          string
	NoBackups          string
	HWAllNote          string
	HWHiddenNote       string
	ExamsUpNote        string
	ExamsAllNote       string
	GradesDraftsHint   string
	StatsSummaryFmt    string
	MatrixHeaderFmt    string
	MatrixFooterFmt    string
	SubjectNoteLine    string
	NoSubjectNote      string
	DriftAlertLineFmt  string
	AnomalyTagFmt      string
	WeightProfileFmt   string
	StatusStatsMatrix  string
	StatusStatsTargets string
	StatusDraftToggled string
	StatusDraftsOn     string
	StatusDraftsOff    string

	// Calculator, What-If simulator & end-of-quarter scenarios
	CalcTitleFmt       string
	CalcModeWhatIf     string
	CalcModeScenarios  string
	CalcTabHint        string
	CalcActualFmt      string
	CalcSimLabel       string
	CalcSimEmpty       string
	CalcForecastFmt    string
	CalcWeightFmt      string
	CalcGoalFmt        string
	CalcReached        string
	CalcReachedTag     string
	CalcMarginZero     string
	CalcMarginAllow    string
	CalcUnreachable    string
	CalcNeedFmt        string
	CalcNeedItemFmt    string
	CalcOrWord         string
	ScenHeaderFmt      string
	ScenUnreachableFmt string
	ScenAlreadyNote    string
	ScenNoMixes        string

	// Weekly chart
	ChartTitleFmt string
	ChartAllSubj  string
	ChartModeCum  string
	ChartModeWeek string
	ChartEmpty    string
	ChartHint     string

	// Focus / Pomodoro & 12-week heatmap
	FocusTitle         string
	FocusPhaseWork     string
	FocusPhaseBreak    string
	FocusStateRunning  string
	FocusStatePaused   string
	FocusStateIdle     string
	FocusSubjectLabel  string
	FocusGeneralSubj   string
	FocusPresetLabel   string
	FocusTodayLabel    string
	FocusWeekLabel     string
	FocusStreakLabel   string
	FocusBySubjectSec  string
	FocusRecentSec     string
	FocusNoSessions    string
	FocusControlsNote  string
	FocusMinShort      string
	FocusHourShort     string
	HeatmapTitleFmt    string
	HeatmapLess        string
	HeatmapMore        string
	HeatmapSummaryFmt  string
	HeatmapScaleHint   string
	StatusFocusStarted string
	StatusFocusPaused  string
	StatusFocusReset   string
	StatusFocusSkipped string
	StatusFocusPreset  string
	StatusFocusLogged  string
	StatusFocusDeleted string
	StatusFocusDone    string
	StatusBreakDone    string
	StatusHeatmapAll   string
	StatusHeatmapSubj  string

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
	SetStudyTotals   string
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
	ModalRenameSubj  string
	ModalLogStudy    string
	ModalSettings    string
	ModalFilter      string
	ModalExport      string
	ModalImport      string
	ModalBackups     string
	HelpTitleFmt     string
	HelpRows         []HelpRow

	// Modal field labels
	LblSubject     string
	LblNewSubject  string
	LblGradeVal    string
	LblWeight      string
	LblQuarter     string
	LblDate        string
	LblComment     string
	LblDraft       string
	LblTask        string
	LblDueDate     string
	LblPriority    string
	LblExamTitle   string
	LblExamKind    string
	LblRoom        string
	LblExamNotes   string
	LblStartTime   string
	LblTeacher     string
	LblTargetGrade string
	LblNotes       string
	LblStudyMin    string
	LblOwner       string
	LblThresh3     string
	LblThresh4     string
	LblThresh5     string
	LblFilterQuery string
	LblExportFile  string
	LblImportFile  string

	// Placeholders
	PhSubject     string
	PhGrade       string
	PhWeight      string
	PhQuarter     string
	PhDate        string
	PhComment     string
	PhDraft       string
	PhTask        string
	PhYesNo       string
	PhExamTitle   string
	PhExamKind    string
	PhRoom        string
	PhExamNotes   string
	PhStartTime   string
	PhTeacher     string
	PhTargetGrade string
	PhNotes       string
	PhStudyMin    string
	PhOwner       string
	PhFilter      string
	PhExport      string
	PhImport      string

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
	StatusSubjRenamed   string
	StatusSettingsSaved string
	StatusExported      string
	StatusExportErr     string
	StatusImported      string
	StatusCSVImported   string
	StatusCSVImportSkip string
	StatusImportErr     string
	StatusBackupOK      string
	StatusBackupErr     string
	StatusRestored      string
	StatusRestoreErr    string
	StatusSimApplied    string
	StatusSimEmptyApply string
	StatusNoCalcData    string
	StatusTodayJump     string
	StatusChartAll      string
	StatusChartSubj     string
	StatusChartCum      string
	StatusChartWeek     string

	// Validation errors
	ErrSubjectEmpty  string
	ErrSameSubject   string
	ErrGradeRange    string
	ErrTargetRange   string
	ErrWeightRange   string
	ErrQuarterRange  string
	ErrMinutesRange  string
	ErrDateFormat    string
	ErrTimeFormat    string
	ErrHWFields      string
	ErrExamFields    string
	ErrOwnerEmpty    string
	ErrThreshOrder   string
	ErrNoSubjectPick string

	// Footer hints
	FooterDefault       string
	FooterGrades        string
	FooterHW            string
	FooterExams         string
	FooterStats         string
	FooterFocus         string
	FooterSchedule      string
	FooterSettings      string
	FooterCalc          string
	FooterCalcScenarios string
	FooterBackups       string
	FooterHelp          string
	FooterModal         string

	// Reports & CLI summary
	ReportTitleFmt      string
	ReportOverallAvg    string
	ReportThresholds    string
	ReportDraftsMode    string
	ReportDraftsIncl    string
	ReportDraftsExcl    string
	ReportStatsSec      string
	ReportAnnualSec     string
	ReportDriftSec      string
	ReportFormulaSec    string
	ReportFormulaIntro  string
	ReportFormulaAvg    string
	ReportFormulaRound  string
	ReportFormulaNeeded string
	ReportGradesSec     string
	ReportExamsSec      string
	ReportNotesSec      string
	ReportStudySec      string
	ReportReached       string
	SummaryHeaderFmt    string
	SummaryMetrics      string
	SummaryStudyLine    string
	SummaryLessons      string
	SummaryHW           string
	SummaryExams        string
	SummaryStats        string
	ICSExamPrefix       string
	ICSHWPrefix         string
	ICSReminderDesc     string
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

// FormatDuration formats minutes as "45m" or "2h 15m" (localized).
func (c Catalog) FormatDuration(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf("%d%s", minutes, c.FocusMinShort)
	}
	h, m := minutes/60, minutes%60
	if m == 0 {
		return fmt.Sprintf("%d%s", h, c.FocusHourShort)
	}
	return fmt.Sprintf("%d%s %d%s", h, c.FocusHourShort, m, c.FocusMinShort)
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
	LangCode: LangEN,
	LangName: "English (en)",

	AppTitle:        "ELECTRONIC DIARY",
	AvgBadge:        "Avg: %.2f",
	FilterBadge:     "Filter: %s",
	DraftsBadgeFmt:  "Drafts ON (%d)",
	AllQuarters:     "All quarters",
	QuarterFmt:      "Quarter %d",
	QuarterShortFmt: "Q%d",
	Tabs:            [8]string{"1. Overview", "2. Grades", "3. HW", "4. Exams", "5. Stats", "6. Focus", "7. Schedule", "8. Settings"},
	Weekdays:        [6]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	ShortWeekdays:   [6]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	ShortMonths:     [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	Sunday:          "Sunday",
	SortLabels:      [4]string{"Date (newest)", "Subject (A→Z)", "Grade (5→1)", "Weight (high→low)"},
	SortPrefix:      "  Sort: %s (s) • [~] = draft (D toggle, P preview: %s)",
	DayPrefix:       "  Day: ",
	ShowingRange:    "  Showing %d–%d of %d",
	DefaultKind:     "Test",
	YesWord:         "yes",
	NoWord:          "no",
	PeriodLabel:     "Period",
	GeneratedLabel:  "Generated",

	DashTitle:        "DAILY OVERVIEW • %s • %s",
	DashAvg:          "Average (%s): ",
	DashGrades:       "Grades: %d",
	DashActiveHW:     "Active HW: %d",
	DashOverdue:      "Overdue: %d",
	DashStudyMetric:  "Focus today: %s",
	DashStreakMetric: "Streak: %dd",
	DashSchedule:     "Today's schedule (%s)",
	DashScheduleSun:  "Today's schedule (Sunday)",
	DashNoLessons:    "  No lessons scheduled for today.",
	DashUrgentHW:     "Upcoming & important homework",
	DashNoUrgentHW:   "  ✓ No urgent or overdue homework.",
	DashExams:        "Upcoming tests & exams",
	DashNoExams:      "  ✓ No upcoming tests or exams.",
	DashFocus:        "Subjects to watch (at risk or below personal goal)",
	DashAllSafe:      "  ✓ All subjects are comfortably above thresholds and goals.",
	DashDriftSec:     "30-day drift & grade anomalies",
	DashNoDrift:      "  ✓ No negative 30-day drift or outlier drops detected.",
	DashDistribution: "Grade distribution",
	DashNoGradesYet:  "  No grades recorded for this period yet.",
	RoomShort:        "rm.",
	ToGrade4Fmt:      "to «4»: +%d×«5»",
	ToGrade5Fmt:      "to «5»: +%d×«5»",
	GoalMetTag:       "★ goal «%d»",
	GoalMissFmt:      "goal «%d»: +%d×«5»",

	ColDate:       "Date",
	ColQuarter:    "Qtr",
	ColSubject:    "Subject",
	ColGrade:      "Grade",
	ColWeight:     "Weight",
	ColDraft:      "Draft",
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
	ColYearAvg:    "Yr Avg",
	ColAnnual:     "Year",
	ColToFmt:      "To %.2f",
	ColDrift:      "30d",
	ColTrend:      "Trend",
	ColProgress:   "Progress",
	ColNum:        "#",
	ColTime:       "Time",
	ColRoom:       "Room",
	ColTeacher:    "Teacher",
	ColTarget:     "Goal",
	ColNotes:      "Notes",
	ColMinutes:    "Duration",

	NoGrades:           "\n  No grades found. Press [a] to add one or [Esc] to clear the filter.\n",
	NoHW:               "\n  No homework tasks. Press [a] to add one.\n",
	NoExams:            "\n  No tests or exams found. Press [a] to add one.\n",
	NoStats:            "  Not enough data to calculate statistics for this period.\n",
	NoLessons:          "\n  No lessons on this day. Press [a] to add one.\n",
	NoBackups:          "  No backups found in .ediary_backups/ yet. Press [b] to create one.",
	HWAllNote:          "  Showing all homework (f — hide completed, X — clear completed)",
	HWHiddenNote:       "  Completed homework hidden (f — show all)",
	ExamsUpNote:        "  Showing upcoming exams (f — show past, Space — toggle ready)",
	ExamsAllNote:       "  Showing all tests and exams (f — hide past)",
	GradesDraftsHint:   "excluded",
	StatsSummaryFmt:    "Period: %s • Grades: %d • Avg: %.2f • Thresholds: %.2f/%.2f/%.2f • [v] Matrix • [P] Drafts: %s",
	MatrixHeaderFmt:    "Quarter Matrix (Q1–Q4 & Annual) • Subjects: %d • Annual GPA: %.2f • [v] Chart • [P] Drafts: %s",
	MatrixFooterFmt:    "  Annual grade is calculated from existing quarter grades using your rounding thresholds • Enter/c: calculator",
	SubjectNoteLine:    "  Note (%s): %s",
	NoSubjectNote:      "  No note/goal for %s yet (press n to set teacher, goal, or notes).",
	DriftAlertLineFmt:  "  Analytics (%s): avg weight ×%.2f (heavy %d%%)",
	AnomalyTagFmt:      "outliers: %d (worst %d ×%s on %s, impact %.2f)",
	WeightProfileFmt:   "30d drift: %+.2f (recent %.2f vs prior %.2f)",
	StatusStatsMatrix:  "Stats view: Quarter Matrix (Q1–Q4 & Annual)",
	StatusStatsTargets: "Stats view: Targets & Weekly Chart",
	StatusDraftToggled: "Toggled grade draft status (u to undo)",
	StatusDraftsOn:     "Draft/forecast grades INCLUDED in live statistics",
	StatusDraftsOff:    "Draft/forecast grades EXCLUDED (official stats only)",

	CalcTitleFmt:       "QUARTER CALCULATOR & SCENARIOS: %s (%d/%d)",
	CalcModeWhatIf:     "WHAT-IF",
	CalcModeScenarios:  "SCENARIOS",
	CalcTabHint:        "Tab: switch What-If / Scenarios",
	CalcActualFmt:      "Actual average: %s  (sum: %.2f, weight: %.2f, grades: %d)  trend: %s\n",
	CalcSimLabel:       "What-If simulation: ",
	CalcSimEmpty:       "empty (press 2/3/4/5 to try hypothetical grades)",
	CalcForecastFmt:    "Simulated forecast: %s  (%s%.2f)  trend: %s\n",
	CalcWeightFmt:      "Weight of planned grades: %s  (press w to cycle 0.5 / 1 / 1.5 / 2 / 3)\n\n",
	CalcGoalFmt:        "Target «%d» (from %.2f): ",
	CalcReached:        "✓ Threshold reached",
	CalcReachedTag:     "✓ ok",
	CalcMarginZero:     "  (safety margin on «%d» ×%s: 0 — on the edge)",
	CalcMarginAllow:    "  (margin: up to %d× «%d» ×%s allowed)",
	CalcUnreachable:    "unreachable",
	CalcNeedFmt:        "need %s (weight ×%s)\n",
	CalcNeedItemFmt:    "%d× «%d»",
	CalcOrWord:         "  or  ",
	ScenHeaderFmt:      "Remaining graded works: %s  (press - / + to adjust, w for weight ×%s)\n\n",
	ScenUnreachableFmt: "unreachable in %d works (max possible: %.2f)\n",
	ScenAlreadyNote:    "already safe (e.g. %s → %.2f)\n",
	ScenNoMixes:        "no exact combinations",

	ChartTitleFmt: "WEEKLY TREND • %s (%s)",
	ChartAllSubj:  "All subjects",
	ChartModeCum:  "cumulative",
	ChartModeWeek: "weekly",
	ChartEmpty:    "  Not enough grades in this period to plot a weekly chart.",
	ChartHint:     "  g: toggle scope (subject / all)  •  m: mode (cumulative / weekly)",

	FocusTitle:         "FOCUS TIMER (POMODORO)",
	FocusPhaseWork:     "FOCUS",
	FocusPhaseBreak:    "BREAK",
	FocusStateRunning:  "RUNNING",
	FocusStatePaused:   "PAUSED",
	FocusStateIdle:     "READY",
	FocusSubjectLabel:  "Subject: ",
	FocusGeneralSubj:   "General Study",
	FocusPresetLabel:   "Preset: ",
	FocusTodayLabel:    "Today: %s",
	FocusWeekLabel:     "This week: %s",
	FocusStreakLabel:   "Streak: %d d",
	FocusBySubjectSec:  "Time by subject",
	FocusRecentSec:     "Recent focus sessions",
	FocusNoSessions:    "  No sessions recorded yet. Start the timer [Space] or log manually [a].",
	FocusControlsNote:  "  Space: start/pause • ←/→: subject • p: preset • g: heatmap scope • s: skip • x: reset • a: log",
	FocusMinShort:      "m",
	FocusHourShort:     "h",
	HeatmapTitleFmt:    "Activity (12w • %s)",
	HeatmapLess:        "Less",
	HeatmapMore:        "More",
	HeatmapSummaryFmt:  "Active: %dd • 12w: %s • Peak: %s",
	HeatmapScaleHint:   "0 / 1–24m / 25–59m / 1–2h / 2h+",
	StatusFocusStarted: "Focus timer started (%s)",
	StatusFocusPaused:  "Focus timer paused",
	StatusFocusReset:   "Focus timer reset",
	StatusFocusSkipped: "Switched timer phase to %s",
	StatusFocusPreset:  "Timer preset: %d/%d min",
	StatusFocusLogged:  "Logged %d min focus session for «%s»",
	StatusFocusDeleted: "Study session deleted (u to undo)",
	StatusFocusDone:    "Focus block finished! Logged %d min for «%s» — break time",
	StatusBreakDone:    "Break finished! Ready for the next focus block",
	StatusHeatmapAll:   "Heatmap: all subjects",
	StatusHeatmapSubj:  "Heatmap: %s",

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
	SetNotes:         "  Subject notes/goals:   %d\n",
	SetStudyTotals:   "  Total focus logged:    %s (%d sessions)\n\n",
	SettingsHint1:    "  Press [Enter] or [r] to edit owner/thresholds; [b] quick backup; [B] backup manager.",
	SettingsHint2:    "  Export [e] supports .json/.md/.csv/.ics; Import [i] supports .json (diary) and .csv (grades).",

	ModalAddGrade:    "New Grade",
	ModalEditGrade:   "Edit Grade",
	ModalAddHW:       "New Homework",
	ModalEditHW:      "Edit Homework",
	ModalAddExam:     "New Test / Exam",
	ModalEditExam:    "Edit Test / Exam",
	ModalAddLesson:   "New Lesson (%s)",
	ModalEditLesson:  "Edit Lesson (%s)",
	ModalSubjectNote: "Subject Note & Goal — %s",
	ModalRenameSubj:  "Rename Subject — %s",
	ModalLogStudy:    "Log Focus Session",
	ModalSettings:    "Diary Settings & Thresholds",
	ModalFilter:      "Search & Filter",
	ModalExport:      "Export (.json / .md / .csv / .ics)",
	ModalImport:      "Import Diary (.json) or Grades (.csv)",
	ModalBackups:     "BACKUPS — SELECT TO RESTORE",
	HelpTitleFmt:     "KEYBOARD & MOUSE SHORTCUTS — ediary v%s",
	HelpRows: []HelpRow{
		{"1–8 / Tab / click tab", "Switch tabs"},
		{"↑/↓, j/k or mouse wheel", "Navigate and scroll lists"},
		{"[  and  ]  (or click badge)", "Switch quarter filter (All, Q1–Q4)"},
		{"/  and  Esc", "Search by subject/text and clear filter"},
		{"a / r / d", "Add / edit / delete selected item"},
		{"D  /  P", "Mark grade as draft [~] / toggle draft preview in stats"},
		{"n  /  R", "Edit subject note & goal / rename subject everywhere"},
		{"c / Enter / RMB in Stats", "Calculator: What-If & End-of-Quarter Scenarios (Tab, +/-)"},
		{"v / g / m  (in Stats)", "Q1–Q4 Matrix toggle / chart scope / cumulative mode"},
		{"Space / p / g / s / x (Focus)", "Start-pause / preset / heatmap scope / skip / reset"},
		{"s  (in Grades)", "Cycle sort order (date, subject, grade, weight)"},
		{"Space / click [ ] / RMB (HW)", "Toggle done / priority (!); f hide, X clear done"},
		{"Space / f  (in Exams)", "Toggle prepared / hide or show past exams"},
		{"←/→, click day, 0 (Schedule)", "Switch weekday and jump to today"},
		{"u  and  Ctrl+R", "Undo and Redo changes"},
		{"t  /  L  (or click EN/RU)", "Switch theme / switch language (EN↔RU)"},
		{"b  /  B", "Create instant backup / open backup manager"},
		{"e  and  i", "Export (.json/.md/.csv/.ics) and import (.json/.csv)"},
		{"?  /  q", "Open help / quit application"},
	},

	LblSubject:     "Subject:",
	LblNewSubject:  "New subject name (updates grades, HW, exams, schedule, notes, focus):",
	LblGradeVal:    "Grade (1–5):",
	LblWeight:      "Weight (0.1–10.0, e.g. 0.5, 1, 1.5, 2, 3):",
	LblQuarter:     "Quarter (1–4):",
	LblDate:        "Date (YYYY-MM-DD):",
	LblComment:     "Comment:",
	LblDraft:       "Draft / forecast only (yes/no):",
	LblTask:        "Task description:",
	LblDueDate:     "Due date (YYYY-MM-DD):",
	LblPriority:    "Important (yes/no):",
	LblExamTitle:   "Title / topic:",
	LblExamKind:    "Type (Test / Exam / Quiz / Olympiad):",
	LblRoom:        "Room:",
	LblExamNotes:   "Preparation notes:",
	LblStartTime:   "Start time (HH:MM):",
	LblTeacher:     "Teacher (optional):",
	LblTargetGrade: "Personal quarter goal (3, 4, 5, or empty):",
	LblNotes:       "Subject notes (leave all empty to delete):",
	LblStudyMin:    "Duration in minutes (1–600):",
	LblOwner:       "Owner:",
	LblThresh3:     "Threshold for «3» (e.g. 2.50):",
	LblThresh4:     "Threshold for «4» (e.g. 3.50):",
	LblThresh5:     "Threshold for «5» (e.g. 4.50):",
	LblFilterQuery: "Search query (empty to reset):",
	LblExportFile:  "Output filename (.json, .md, .csv, or .ics):",
	LblImportFile:  "File path (.json replaces diary, .csv appends grades):",

	PhSubject:     "e.g. Mathematics",
	PhGrade:       "1 to 5",
	PhWeight:      "0.5, 1, 1.5, 2, or 3",
	PhQuarter:     "1, 2, 3, or 4",
	PhDate:        "YYYY-MM-DD",
	PhComment:     "Optional comment",
	PhDraft:       "no (official) / yes (draft)",
	PhTask:        "Assignment details",
	PhYesNo:       "yes / no",
	PhExamTitle:   "Topic or exam name",
	PhExamKind:    "Test / Exam / Quiz",
	PhRoom:        "e.g. 304",
	PhExamNotes:   "Topics to review (optional)",
	PhStartTime:   "HH:MM (e.g. 08:30)",
	PhTeacher:     "Teacher name",
	PhTargetGrade: "3, 4, 5, or blank",
	PhNotes:       "Textbook, syllabus links, grading rules",
	PhStudyMin:    "e.g. 25",
	PhOwner:       "Diary owner name",
	PhFilter:      "Subject or keyword (empty to clear)",
	PhExport:      "diary_export.json / report.md / calendar.ics",
	PhImport:      "Path to .json or .csv file",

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
	StatusGradeAdded:    "Added grade %d (×%s) for «%s»",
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
	StatusNoteSaved:     "Saved note & goal for «%s»",
	StatusNoteDeleted:   "Deleted note for «%s»",
	StatusSubjRenamed:   "Renamed «%s» → «%s» (%d records updated)",
	StatusSettingsSaved: "Settings saved",
	StatusExported:      "Exported to %s",
	StatusExportErr:     "Export error: %v",
	StatusImported:      "Diary imported from JSON (u to undo)",
	StatusCSVImported:   "Imported %d grade(s) from CSV (u to undo)",
	StatusCSVImportSkip: "Imported %d grade(s) from CSV, skipped %d row(s) (u to undo)",
	StatusImportErr:     "Import error: %v",
	StatusBackupOK:      "Backup created: %s",
	StatusBackupErr:     "Backup error: %v",
	StatusRestored:      "Restored from backup: %s (u to undo)",
	StatusRestoreErr:    "Restore error: %v",
	StatusSimApplied:    "Added %d simulated grade(s) to «%s» (u to undo)",
	StatusSimEmptyApply: "Add simulated grades (2–5) before applying",
	StatusNoCalcData:    "No grades available for calculator",
	StatusTodayJump:     "Jumped to today: %s",
	StatusChartAll:      "Chart: overall average across all subjects",
	StatusChartSubj:     "Chart: selected subject",
	StatusChartCum:      "Chart mode: cumulative average",
	StatusChartWeek:     "Chart mode: weekly average",

	ErrSubjectEmpty:  "Enter a subject name",
	ErrSameSubject:   "Enter a different non-empty subject name",
	ErrGradeRange:    "Grade must be an integer from 1 to 5",
	ErrTargetRange:   "Goal grade must be 3, 4, 5, or empty",
	ErrWeightRange:   "Weight must be between 0.1 and 10.0 (e.g. 0.5, 1, 1.5, 2, 3)",
	ErrQuarterRange:  "Quarter must be 1, 2, 3, or 4",
	ErrMinutesRange:  "Duration must be between 1 and 600 minutes",
	ErrDateFormat:    "Invalid date format: use YYYY-MM-DD",
	ErrTimeFormat:    "Invalid time format: use HH:MM (e.g. 08:30)",
	ErrHWFields:      "Enter both subject and task description",
	ErrExamFields:    "Enter both subject and exam title",
	ErrOwnerEmpty:    "Owner name cannot be empty",
	ErrThreshOrder:   "Thresholds must satisfy: 1.0 < T3 < T4 < T5 <= 5.0",
	ErrNoSubjectPick: "Select a grade or subject first",

	FooterDefault:       "1-8/Tab/Mouse: tabs • [/]: quarter • P: drafts • c: calc • /: search • L: EN/RU • t: theme • ?: help • q: quit",
	FooterGrades:        "a/r/d: add/edit/del • D: draft [~] • P: preview drafts • n: goal • R: rename • s: sort • i: CSV • ?: help",
	FooterHW:            "Space/Click [ ]: done • p/RMB: priority (!) • f: hide done • X: clear done • a/r/d • ?: help",
	FooterExams:         "a/r/d: add/edit/del • Space/Click [ ]: ready • f: toggle past • u: undo • ?: help",
	FooterStats:         "v: Q1-Q4 matrix • P: drafts • Enter/c: calc & scenarios • n: goal • g/m: chart • ?: help",
	FooterFocus:         "Space: start/pause • ←/→: subject • p: preset • g: heatmap scope • s: skip • x: reset • a: log • ?: help",
	FooterSchedule:      "←/→/Click: day • 0: today • a/r/d: add/edit/del • e: export .ics • u: undo • ?: help",
	FooterSettings:      "Enter/r: edit • L: EN/RU • t: theme • b/B: backup/restore • e/i: export/import • ?: help",
	FooterCalc:          "Tab: scenarios • ←/→: subject • 2-5: sim • w: weight • A: apply • Backspace: pop • x: reset • Esc: close",
	FooterCalcScenarios: "Tab: What-If • ←/→: subject • -/+: remaining works • w: weight (0.5..3) • Esc: close",
	FooterBackups:       "↑/↓: select backup • Enter: restore • b: create new backup • Esc: close",
	FooterHelp:          "Press Esc, Enter, ?, or click anywhere to close help",
	FooterModal:         "Tab/↑/↓: fields • →/Ctrl+E: autocomplete subject • Enter: next • Ctrl+S: save • Esc: cancel",

	ReportTitleFmt:      "# Academic Report — %s\n\n",
	ReportOverallAvg:    "Overall average",
	ReportThresholds:    "Rounding thresholds",
	ReportDraftsMode:    "Draft grades",
	ReportDraftsIncl:    "included (forecast mode)",
	ReportDraftsExcl:    "excluded (official grades only)",
	ReportStatsSec:      "## Statistics & Targets\n\n",
	ReportAnnualSec:     "\n## Quarter Matrix (Q1–Q4 & Annual)\n\n",
	ReportDriftSec:      "\n## 30-Day Drift & Anomaly Detection\n\n",
	ReportFormulaSec:    "\n## Calculation Formulas\n\n",
	ReportFormulaIntro:  "All averages and target counts are evaluated in exact integer hundredths to avoid floating-point rounding drift:\n\n",
	ReportFormulaAvg:    "- **Weighted average:** `avg = sum(grade_i * weight_i) / sum(weight_i)`\n",
	ReportFormulaRound:  "- **Quarter rounding:** `5` if `avg >= %.2f`, `4` if `avg >= %.2f`, `3` if `avg >= %.2f`, else `2`\n",
	ReportFormulaNeeded: "- **Minimum incoming grades `n` of mark `g` (weight `w`) to reach threshold `T`:** `n = ceil((T * W - S) / (w * (g - T)))`, where `S = sum(grade_i * weight_i)` and `W = sum(weight_i)`\n",
	ReportGradesSec:     "\n## Grades\n\n",
	ReportExamsSec:      "\n## Upcoming Tests & Exams\n\n",
	ReportNotesSec:      "\n## Subject Notes & Goals\n\n",
	ReportStudySec:      "\n## Focus Time Summary\n\n",
	ReportReached:       "ok",
	SummaryHeaderFmt:    "Electronic Diary — %s (%s)\n",
	SummaryMetrics:      "Overall avg: %.2f (grades: %d) | Active HW: %d (overdue: %d)\n",
	SummaryStudyLine:    "Focus today: %s | This week: %s | Streak: %d d\n\n",
	SummaryLessons:      "Today's lessons (%s):\n",
	SummaryHW:           "Upcoming / important homework:\n",
	SummaryExams:        "Upcoming tests & exams:\n",
	SummaryStats:        "Subject averages:\n",
	ICSExamPrefix:       "Exam",
	ICSHWPrefix:         "HW",
	ICSReminderDesc:     "Reminder from ediary",
}

var catalogRU = Catalog{
	LangCode: LangRU,
	LangName: "Русский (ru)",

	AppTitle:        "ЭЛЕКТРОННЫЙ ДНЕВНИК",
	AvgBadge:        "Ср. балл: %.2f",
	FilterBadge:     "Фильтр: %s",
	DraftsBadgeFmt:  "Черновики ВКЛ (%d)",
	AllQuarters:     "Все четверти",
	QuarterFmt:      "%d четверть",
	QuarterShortFmt: "Ч%d",
	Tabs:            [8]string{"1. Обзор", "2. Оценки", "3. ДЗ", "4. Экзамены", "5. Статистика", "6. Фокус", "7. Расписание", "8. Настройки"},
	Weekdays:        [6]string{"Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота"},
	ShortWeekdays:   [6]string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб"},
	ShortMonths:     [12]string{"Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл", "Авг", "Сен", "Окт", "Ноя", "Дек"},
	Sunday:          "Воскресенье",
	SortLabels:      [4]string{"Дата (новые)", "Предмет (А→Я)", "Оценка (5→1)", "Вес (убыв.)"},
	SortPrefix:      "  Сортировка: %s (s) • [~] = черновик (D статус, P учет: %s)",
	DayPrefix:       "  День: ",
	ShowingRange:    "  Показаны %d–%d из %d",
	DefaultKind:     "Контрольная",
	YesWord:         "да",
	NoWord:          "нет",
	PeriodLabel:     "Период",
	GeneratedLabel:  "Сформировано",

	DashTitle:        "ОБЗОР ДНЯ • %s • %s",
	DashAvg:          "Средний балл (%s): ",
	DashGrades:       "Оценок: %d",
	DashActiveHW:     "ДЗ активно: %d",
	DashOverdue:      "Просрочено: %d",
	DashStudyMetric:  "Фокус сегодня: %s",
	DashStreakMetric: "Серия: %dд",
	DashSchedule:     "Расписание на сегодня (%s)",
	DashScheduleSun:  "Расписание на сегодня (Воскресенье)",
	DashNoLessons:    "  На сегодня уроков не запланировано.",
	DashUrgentHW:     "Ближайшие и важные ДЗ",
	DashNoUrgentHW:   "  ✓ Срочных и просроченных заданий нет.",
	DashExams:        "Ближайшие контрольные и экзамены",
	DashNoExams:      "  ✓ Предстоящих контрольных и экзаменов нет.",
	DashFocus:        "Фокус по оценкам (риск или ниже личной цели)",
	DashAllSafe:      "  ✓ Все предметы уверенно выше порогов и целей.",
	DashDriftSec:     "Дрейф за 30 дней и аномальные оценки",
	DashNoDrift:      "  ✓ Просадок за 30 дней и резких выбросов не обнаружено.",
	DashDistribution: "Распределение оценок",
	DashNoGradesYet:  "  За выбранный период оценок пока нет.",
	RoomShort:        "каб.",
	ToGrade4Fmt:      "до «4»: +%d×«5»",
	ToGrade5Fmt:      "до «5»: +%d×«5»",
	GoalMetTag:       "★ цель «%d»",
	GoalMissFmt:      "цель «%d»: +%d×«5»",

	ColDate:       "Дата",
	ColQuarter:    "Четв",
	ColSubject:    "Предмет",
	ColGrade:      "Оценка",
	ColWeight:     "Вес",
	ColDraft:      "Черновик",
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
	ColYearAvg:    "Ср. год",
	ColAnnual:     "Год",
	ColToFmt:      "До %.2f",
	ColDrift:      "30д",
	ColTrend:      "Динамика",
	ColProgress:   "Прогресс",
	ColNum:        "№",
	ColTime:       "Время",
	ColRoom:       "Кабинет",
	ColTeacher:    "Преподаватель",
	ColTarget:     "Цель",
	ColNotes:      "Заметки",
	ColMinutes:    "Время",

	NoGrades:           "\n  Оценок не найдено. Нажмите [a] для добавления или [Esc] для сброса фильтра.\n",
	NoHW:               "\n  Домашних заданий нет. Нажмите [a], чтобы добавить.\n",
	NoExams:            "\n  Контрольных и экзаменов не найдено. Нажмите [a], чтобы добавить.\n",
	NoStats:            "  Нет данных для расчета статистики за выбранный период.\n",
	NoLessons:          "\n  На этот день уроков нет. Нажмите [a], чтобы добавить.\n",
	NoBackups:          "  Бэкапов в .ediary_backups/ пока нет. Нажмите [b], чтобы создать.",
	HWAllNote:          "  Показаны все ДЗ (f — скрыть готовые, X — очистить готовые)",
	HWHiddenNote:       "  Выполненные ДЗ скрыты (f — показать все)",
	ExamsUpNote:        "  Показаны предстоящие работы (f — показать прошедшие, Space — готовность)",
	ExamsAllNote:       "  Показаны все контрольные и экзамены (f — скрыть прошедшие)",
	GradesDraftsHint:   "не учтены",
	StatsSummaryFmt:    "Период: %s • Оценок: %d • Ср. балл: %.2f • Пороги: %.2f/%.2f/%.2f • [v] Матрица • [P] Черновики: %s",
	MatrixHeaderFmt:    "Матрица четвертей (Ч1–Ч4 и год) • Предметов: %d • Ср. год: %.2f • [v] График • [P] Черновики: %s",
	MatrixFooterFmt:    "  Годовая оценка рассчитывается по четвертным с учетом ваших порогов округления • Enter/c: калькулятор",
	SubjectNoteLine:    "  Заметка (%s): %s",
	NoSubjectNote:      "  Для «%s» нет заметки/цели (нажмите n, чтобы задать цель или преподавателя).",
	DriftAlertLineFmt:  "  Аналитика (%s): ср. вес ×%.2f (тяжелых %d%%)",
	AnomalyTagFmt:      "выбросов: %d (худший %d ×%s от %s, эффект %.2f)",
	WeightProfileFmt:   "дрейф 30д: %+.2f (недавние %.2f vs ранее %.2f)",
	StatusStatsMatrix:  "Статистика: матрица четвертей (Ч1–Ч4 и годовая)",
	StatusStatsTargets: "Статистика: цели и график по неделям",
	StatusDraftToggled: "Статус черновика оценки переключен (u — отменить)",
	StatusDraftsOn:     "Черновики/прогнозы ВКЛЮЧЕНЫ в расчет статистики",
	StatusDraftsOff:    "Черновики/прогнозы ИСКЛЮЧЕНЫ (только официальные оценки)",

	CalcTitleFmt:       "КАЛЬКУЛЯТОР И СЦЕНАРИИ: %s (%d/%d)",
	CalcModeWhatIf:     "ЧТО ЕСЛИ",
	CalcModeScenarios:  "СЦЕНАРИИ",
	CalcTabHint:        "Tab: Что если / Сценарии",
	CalcActualFmt:      "Фактический балл: %s  (сумма: %.2f, вес: %.2f, оценок: %d)  тренд: %s\n",
	CalcSimLabel:       "Симуляция «Что если»: ",
	CalcSimEmpty:       "пусто (нажмите 2/3/4/5, чтобы примерить оценки)",
	CalcForecastFmt:    "Прогноз после симуляции: %s  (%s%.2f)  тренд: %s\n",
	CalcWeightFmt:      "Вес планируемых оценок: %s  (клавиша w: 0.5 / 1 / 1.5 / 2 / 3)\n\n",
	CalcGoalFmt:        "Цель «%d» (от %.2f): ",
	CalcReached:        "✓ Порог достигнут",
	CalcReachedTag:     "✓ есть",
	CalcMarginZero:     "  (запас на «%d» ×%s: 0 — на границе)",
	CalcMarginAllow:    "  (запас: до %d шт. «%d» ×%s)",
	CalcUnreachable:    "недостижимо",
	CalcNeedFmt:        "нужно %s (вес ×%s)\n",
	CalcNeedItemFmt:    "%d шт. «%d»",
	CalcOrWord:         "  или  ",
	ScenHeaderFmt:      "Осталось оценок до конца четверти: %s  (- / + изменить, w — вес ×%s)\n\n",
	ScenUnreachableFmt: "недостижимо за %d раб. (максимум: %.2f)\n",
	ScenAlreadyNote:    "порог уже держится (напр., %s → %.2f)\n",
	ScenNoMixes:        "нет точных комбинаций",

	ChartTitleFmt: "ДИНАМИКА ПО НЕДЕЛЯМ • %s (%s)",
	ChartAllSubj:  "Все предметы",
	ChartModeCum:  "накопительный",
	ChartModeWeek: "за неделю",
	ChartEmpty:    "  Недостаточно оценок за выбранный период для построения графика.",
	ChartHint:     "  g: переключить (предмет / все)  •  m: режим (накопительный / за неделю)",

	FocusTitle:         "ТАЙМЕР ФОКУСА (POMODORO)",
	FocusPhaseWork:     "ФОКУС",
	FocusPhaseBreak:    "ПЕРЕРЫВ",
	FocusStateRunning:  "ИДЕТ",
	FocusStatePaused:   "ПАУЗА",
	FocusStateIdle:     "ГОТОВ",
	FocusSubjectLabel:  "Предмет: ",
	FocusGeneralSubj:   "Общая учеба",
	FocusPresetLabel:   "Режим: ",
	FocusTodayLabel:    "Сегодня: %s",
	FocusWeekLabel:     "За неделю: %s",
	FocusStreakLabel:   "Серия: %d дн.",
	FocusBySubjectSec:  "Время по предметам",
	FocusRecentSec:     "Последние сессии фокуса",
	FocusNoSessions:    "  Сессий пока нет. Запустите таймер [Space] или добавьте вручную [a].",
	FocusControlsNote:  "  Space: старт/пауза • ←/→: предмет • p: режим • g: карта (все/предмет) • s: пропуск • x: сброс • a: запись",
	FocusMinShort:      "м",
	FocusHourShort:     "ч",
	HeatmapTitleFmt:    "Активность (12 нед. • %s)",
	HeatmapLess:        "Меньше",
	HeatmapMore:        "Больше",
	HeatmapSummaryFmt:  "Активных: %dд • 12н: %s • Пик: %s",
	HeatmapScaleHint:   "0 / 1–24м / 25–59м / 1–2ч / 2ч+",
	StatusFocusStarted: "Таймер запущен (%s)",
	StatusFocusPaused:  "Таймер на паузе",
	StatusFocusReset:   "Таймер сброшен",
	StatusFocusSkipped: "Фаза переключена: %s",
	StatusFocusPreset:  "Режим таймера: %d/%d мин",
	StatusFocusLogged:  "Записано %d мин фокуса по предмету «%s»",
	StatusFocusDeleted: "Сессия фокуса удалена (u — отменить)",
	StatusFocusDone:    "Фокус завершен! Записано %d мин по «%s» — время перерыва",
	StatusBreakDone:    "Перерыв окончен! Готово к новому подходу",
	StatusHeatmapAll:   "Тепловая карта: все предметы",
	StatusHeatmapSubj:  "Тепловая карта: %s",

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
	SetNotes:         "  Заметок и целей:       %d\n",
	SetStudyTotals:   "  Всего времени фокуса:  %s (%d сессий)\n\n",
	SettingsHint1:    "  Нажмите [Enter] или [r] для правки; [b] быстрый бэкап; [B] менеджер бэкапов.",
	SettingsHint2:    "  Экспорт [e] — .json/.md/.csv/.ics; Импорт [i] — .json (дневник) и .csv (оценки).",

	ModalAddGrade:    "Новая оценка",
	ModalEditGrade:   "Редактирование оценки",
	ModalAddHW:       "Новое домашнее задание",
	ModalEditHW:      "Редактирование ДЗ",
	ModalAddExam:     "Новая контрольная / экзамен",
	ModalEditExam:    "Редактирование контрольной / экзамена",
	ModalAddLesson:   "Новый урок (%s)",
	ModalEditLesson:  "Редактирование урока (%s)",
	ModalSubjectNote: "Заметка и цель по предмету — %s",
	ModalRenameSubj:  "Переименовать предмет — %s",
	ModalLogStudy:    "Записать учебную сессию",
	ModalSettings:    "Настройки дневника и порогов",
	ModalFilter:      "Поиск и фильтрация",
	ModalExport:      "Экспорт (.json / .md / .csv / .ics)",
	ModalImport:      "Импорт дневника (.json) или оценок (.csv)",
	ModalBackups:     "БЭКАПЫ — ВЫБЕРИТЕ ДЛЯ ВОССТАНОВЛЕНИЯ",
	HelpTitleFmt:     "СПРАВКА ПО УПРАВЛЕНИЮ — ediary v%s",
	HelpRows: []HelpRow{
		{"1–8 / Tab / клик по вкладке", "Переключение вкладок"},
		{"↑/↓, j/k или колесо мыши", "Навигация и прокрутка списков"},
		{"[  и  ]  (или клик по бейджу)", "Фильтр четверти (Все, 1–4 четв.)"},
		{"/  и  Esc", "Поиск по предмету/тексту и сброс фильтра"},
		{"a / r / d", "Добавить / редактировать / удалить запись"},
		{"D  /  P", "Пометить черновиком [~] / вкл-выкл учет черновиков"},
		{"n  /  R", "Заметка и цель по предмету / переименовать везде"},
		{"c / Enter / ПКМ в Статистике", "Калькулятор: Что если и Сценарии до конца четверти (Tab, +/-)"},
		{"v / g / m  (в Статистике)", "Матрица Ч1–Ч4 / охват графика / накопительный режим"},
		{"Space / p / g / s / x (Фокус)", "Старт-пауза / режим / охват карты / пропуск / сброс"},
		{"s  (во вкладке Оценки)", "Сортировка (дата, предмет, балл, вес)"},
		{"Space / клик [ ] / ПКМ (в ДЗ)", "Выполнено / важно (!); f — скрыть, X — очистить"},
		{"Space / f  (в Экзаменах)", "Отметить готовность / скрыть или показать прошедшие"},
		{"←/→, клик по дню, 0", "Выбор дня недели и возврат на сегодня в Расписании"},
		{"u  и  Ctrl+R", "Отмена (Undo) и возврат (Redo) изменений"},
		{"t  /  L  (или клик EN/RU)", "Сменить тему / сменить язык (EN↔RU)"},
		{"b  /  B", "Быстрый бэкап / менеджер бэкапов (восстановление)"},
		{"e  и  i", "Экспорт (.json/.md/.csv/.ics) и импорт (.json/.csv)"},
		{"?  /  q", "Открыть справку / выход из приложения"},
	},

	LblSubject:     "Предмет:",
	LblNewSubject:  "Новое название (обновит оценки, ДЗ, экзамены, расписание, заметки, фокус):",
	LblGradeVal:    "Оценка (1–5):",
	LblWeight:      "Вес (0.1–10.0, напр. 0.5, 1, 1.5, 2, 3):",
	LblQuarter:     "Четверть (1–4):",
	LblDate:        "Дата (ГГГГ-ММ-ДД):",
	LblComment:     "Комментарий:",
	LblDraft:       "Черновик / прогноз (да/нет):",
	LblTask:        "Описание задания:",
	LblDueDate:     "Дедлайн (ГГГГ-ММ-ДД):",
	LblPriority:    "Важное (да/нет):",
	LblExamTitle:   "Название / тема:",
	LblExamKind:    "Тип (Контрольная / Экзамен / Зачет):",
	LblRoom:        "Кабинет:",
	LblExamNotes:   "Заметки к подготовке:",
	LblStartTime:   "Время начала (ЧЧ:ММ):",
	LblTeacher:     "Преподаватель (необязательно):",
	LblTargetGrade: "Личная цель в четверти (3, 4, 5 или пусто):",
	LblNotes:       "Заметки (оставьте все поля пустыми для удаления):",
	LblStudyMin:    "Длительность в минутах (1–600):",
	LblOwner:       "Владелец:",
	LblThresh3:     "Порог на «3» (например, 2.50):",
	LblThresh4:     "Порог на «4» (например, 3.50):",
	LblThresh5:     "Порог на «5» (например, 4.50):",
	LblFilterQuery: "Запрос (пустая строка — сброс):",
	LblExportFile:  "Имя файла (.json, .md, .csv или .ics):",
	LblImportFile:  "Путь к файлу (.json заменяет дневник, .csv добавляет оценки):",

	PhSubject:     "Например: Математика",
	PhGrade:       "От 1 до 5",
	PhWeight:      "0.5, 1, 1.5, 2 или 3",
	PhQuarter:     "1, 2, 3 или 4",
	PhDate:        "ГГГГ-ММ-ДД",
	PhComment:     "Комментарий (необязательно)",
	PhDraft:       "нет (в журнал) / да (черновик)",
	PhTask:        "Описание задания",
	PhYesNo:       "да / нет",
	PhExamTitle:   "Тема или название работы",
	PhExamKind:    "Контрольная / Экзамен / Зачет",
	PhRoom:        "Например: 304",
	PhExamNotes:   "Темы для повторения (необязательно)",
	PhStartTime:   "ЧЧ:ММ (например, 08:30)",
	PhTeacher:     "Имя преподавателя",
	PhTargetGrade: "3, 4, 5 или пусто",
	PhNotes:       "Учебник, критерии оценок, полезные ссылки",
	PhStudyMin:    "Например: 25",
	PhOwner:       "Имя владельца дневника",
	PhFilter:      "Название предмета или слово (пусто — сброс)",
	PhExport:      "diary_export.json / report.md / calendar.ics",
	PhImport:      "Путь к .json или .csv файлу",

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
	StatusGradeAdded:    "Добавлена оценка %d (×%s) по предмету «%s»",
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
	StatusNoteSaved:     "Заметка и цель для «%s» сохранены",
	StatusNoteDeleted:   "Заметка для «%s» удалена",
	StatusSubjRenamed:   "Переименовано «%s» → «%s» (обновлено записей: %d)",
	StatusSettingsSaved: "Настройки сохранены",
	StatusExported:      "Экспортировано в %s",
	StatusExportErr:     "Ошибка экспорта: %v",
	StatusImported:      "Дневник импортирован из JSON (u — отменить)",
	StatusCSVImported:   "Импортировано оценок из CSV: %d (u — отменить)",
	StatusCSVImportSkip: "Импортировано из CSV: %d, пропущено строк: %d (u — отменить)",
	StatusImportErr:     "Ошибка импорта: %v",
	StatusBackupOK:      "Бэкап создан: %s",
	StatusBackupErr:     "Ошибка бэкапа: %v",
	StatusRestored:      "Восстановлено из бэкапа: %s (u — отменить)",
	StatusRestoreErr:    "Ошибка восстановления: %v",
	StatusSimApplied:    "Добавлено %d оценок из симуляции по «%s» (u — отменить)",
	StatusSimEmptyApply: "Сначала добавьте оценки в симуляцию (2–5)",
	StatusNoCalcData:    "Нет оценок для расчета целей",
	StatusTodayJump:     "Переход к текущему дню: %s",
	StatusChartAll:      "График: общий средний балл по всем предметам",
	StatusChartSubj:     "График: выбранный предмет",
	StatusChartCum:      "Режим графика: накопительный средний",
	StatusChartWeek:     "Режим графика: средний за каждую неделю",

	ErrSubjectEmpty:  "Введите название предмета",
	ErrSameSubject:   "Введите новое непустое название предмета",
	ErrGradeRange:    "Оценка должна быть от 1 до 5",
	ErrTargetRange:   "Целевая оценка должна быть 3, 4, 5 или пустой",
	ErrWeightRange:   "Вес должен быть от 0.1 до 10.0 (например, 0.5, 1, 1.5, 2, 3)",
	ErrQuarterRange:  "Четверть должна быть от 1 до 4",
	ErrMinutesRange:  "Длительность должна быть от 1 до 600 минут",
	ErrDateFormat:    "Формат даты: ГГГГ-ММ-ДД",
	ErrTimeFormat:    "Формат времени: ЧЧ:ММ (например, 08:30)",
	ErrHWFields:      "Заполните предмет и описание задания",
	ErrExamFields:    "Заполните предмет и название работы",
	ErrOwnerEmpty:    "Имя владельца не может быть пустым",
	ErrThreshOrder:   "Пороги должны удовлетворять условию: 1.0 < T3 < T4 < T5 <= 5.0",
	ErrNoSubjectPick: "Сначала выберите оценку или предмет",

	FooterDefault:       "1-8/Tab/Мышь: вкладки • [/]: четверть • P: черновики • c: калькулятор • /: поиск • L: EN/RU • ?: справка • q: выход",
	FooterGrades:        "a/r/d: доб/прав/удал • D: черновик [~] • P: учет черновиков • n: цель • R: переим • s: сорт • i: CSV • ?: справка",
	FooterHW:            "Space/Клик [ ]: выполнено • p/ПКМ: важно (!) • f: скрыть готовые • X: очистить • a/r/d • ?: справка",
	FooterExams:         "a/r/d: доб/прав/удал • Space/Клик [ ]: готовность • f: скрыть/показать прошедшие • u: undo • ?: справка",
	FooterStats:         "v: матрица Ч1-Ч4 • P: черновики • Enter/c: калькулятор и сценарии • n: цель • g/m: график • ?: справка",
	FooterFocus:         "Space: старт/пауза • ←/→: предмет • p: режим • g: охват карты • s: пропуск • x: сброс • a: запись • ?: справка",
	FooterSchedule:      "←/→/Клик: день • 0: сегодня • a/r/d: доб/прав/удал • e: экспорт .ics • u: undo • ?: справка",
	FooterSettings:      "Enter/r: правка • L: EN/RU • t: тема • b/B: бэкап/восст • e/i: экспорт/импорт • ?: справка",
	FooterCalc:          "Tab: сценарии • ←/→: предмет • 2-5: симуляция • w: вес • A: применить • Backspace: назад • x: сброс • Esc: закрыть",
	FooterCalcScenarios: "Tab: Что если • ←/→: предмет • -/+: осталось работ • w: вес (0.5..3) • Esc: закрыть",
	FooterBackups:       "↑/↓: выбор бэкапа • Enter: восстановить • b: создать новый • Esc: закрыть",
	FooterHelp:          "Нажмите Esc, Enter, ? или кликните мышью чтобы закрыть справку",
	FooterModal:         "Tab/↑/↓: поля • →/Ctrl+E: автодополнение предмета • Enter: далее • Ctrl+S: сохранить • Esc: отмена",

	ReportTitleFmt:      "# Отчет по успеваемости — %s\n\n",
	ReportOverallAvg:    "Общий средний балл",
	ReportThresholds:    "Пороги округления",
	ReportDraftsMode:    "Черновики оценок",
	ReportDraftsIncl:    "включены (режим прогноза)",
	ReportDraftsExcl:    "исключены (только официальные оценки)",
	ReportStatsSec:      "## Статистика и цели\n\n",
	ReportAnnualSec:     "\n## Сводная матрица четвертей (Ч1–Ч4 и год)\n\n",
	ReportDriftSec:      "\n## Дрейф за 30 дней и аномальные оценки\n\n",
	ReportFormulaSec:    "\n## Формулы расчета\n\n",
	ReportFormulaIntro:  "Все средние баллы и добор оценок вычисляются в целых сотых долях без погрешностей float64:\n\n",
	ReportFormulaAvg:    "- **Взвешенный средний балл:** `avg = sum(оценка_i * вес_i) / sum(вес_i)`\n",
	ReportFormulaRound:  "- **Округление четверти:** `5` при `avg >= %.2f`, `4` при `avg >= %.2f`, `3` при `avg >= %.2f`, иначе `2`\n",
	ReportFormulaNeeded: "- **Минимум оценок `n` достоинством `g` (вес `w`) до порога `T`:** `n = ceil((T * W - S) / (w * (g - T)))`, где `S = sum(оценка_i * вес_i)`, `W = sum(вес_i)`\n",
	ReportGradesSec:     "\n## Оценки\n\n",
	ReportExamsSec:      "\n## Предстоящие контрольные и экзамены\n\n",
	ReportNotesSec:      "\n## Заметки и цели по предметам\n\n",
	ReportStudySec:      "\n## Статистика фокуса\n\n",
	ReportReached:       "есть",
	SummaryHeaderFmt:    "Электронный дневник — %s (%s)\n",
	SummaryMetrics:      "Общий средний балл: %.2f (оценок: %d) | Активных ДЗ: %d (просрочено: %d)\n",
	SummaryStudyLine:    "Фокус сегодня: %s | За неделю: %s | Серия: %d дн.\n\n",
	SummaryLessons:      "Уроки сегодня (%s):\n",
	SummaryHW:           "Ближайшие / важные ДЗ:\n",
	SummaryExams:        "Ближайшие контрольные и экзамены:\n",
	SummaryStats:        "Средний балл по предметам:\n",
	ICSExamPrefix:       "Экзамен",
	ICSHWPrefix:         "ДЗ",
	ICSReminderDesc:     "Напоминание из ediary",
}
