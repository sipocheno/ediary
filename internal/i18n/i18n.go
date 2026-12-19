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
	AppTitle           string
	AvgBadge           string
	FilterBadge        string
	DraftsBadgeFmt     string
	RemarksBadgeFmt    string
	AttendanceBadgeFmt string
	AllQuarters        string
	QuarterFmt         string
	QuarterShortFmt    string
	Tabs               [8]string
	ShortTabs          [8]string
	Weekdays           [6]string
	ShortWeekdays      [6]string
	CalWeekdays        [7]string
	ShortMonths        [12]string
	FullMonths         [12]string
	Sunday             string
	SortLabels         [4]string
	SortPrefix         string
	DayPrefix          string
	ShowingRange       string
	DefaultKind        string
	YesWord            string
	NoWord             string
	PeriodLabel        string
	GeneratedLabel     string

	// Weight profiles
	WeightProfSchool string
	WeightProfUni    string
	WeightProfFlat   string
	StatusWeightProf string
	SetWeightProfile string
	PalActWeightProf string

	// Grade work categories
	ColCategory         string
	LblCategory         string
	PhCategory          string
	CatHW               string
	CatClasswork        string
	CatQuiz             string
	CatTest             string
	CatExam             string
	CatShortHW          string
	CatShortClasswork   string
	CatShortQuiz        string
	CatShortTest        string
	CatShortExam        string
	CatBreakdownLineFmt string
	ReportCatSec        string
	ReportShareCol      string

	// Attendance & absences
	ModalAttendance     string
	ModalAddAtt         string
	ModalEditAtt        string
	AttendanceHeaderFmt string
	AttendanceEmpty     string
	AttendanceWarnFmt   string
	AttAbsent           string
	AttExcused          string
	AttSick             string
	AttLate             string
	AttShortAbsent      string
	AttShortExcused     string
	AttShortSick        string
	AttShortLate        string
	ColLessons          string
	ColReason           string
	LblAttKind          string
	LblAttLessons       string
	LblAttReason        string
	PhAttKind           string
	PhAttLessons        string
	PhAttReason         string
	StatusAttAdded      string
	StatusAttUpdated    string
	StatusAttCycled     string
	StatusAttDeleted    string
	ErrAttLessons       string
	ErrAttKind          string
	FooterAttendance    string
	DiffAttendance      string
	ReportAttSec        string
	SummaryAttLine      string

	// Monthly Calendar, schedule conflicts & overloaded days
	ModalCalendar             string
	CalendarHeaderFmt         string
	CalendarLegend            string
	CalendarDayHeaderFmt      string
	CalendarDayEmpty          string
	CalendarOverloadTag       string
	FooterCalendar            string
	DashConflictsSec          string
	DashOverloadsSec          string
	ConflictLineFmt           string
	OverloadLineFmt           string
	ScheduleConflictBannerFmt string
	SummaryConflicts          string
	SummaryOverloads          string

	// Clipboard / Yank
	StatusCopied    string
	StatusCopyErr   string
	StatusCopyEmpty string

	// Bi-weekly schedule (numerator / denominator)
	WeekParityLabels [3]string // 0=All, 1=Odd (Numerator), 2=Even (Denominator)
	WeekParityShort  [3]string // 0="All", 1="Odd", 2="Even"
	WeekFilterFmt    string
	StatusWeekSet    string
	LblWeekParity    string
	PhWeekParity     string
	ErrWeekParity    string

	// Remarks (!)
	RemarkWord           string
	ModalRemarks         string
	RemarksHeaderFmt     string
	RemarksEmpty         string
	RemarksDetailLabel   string
	RemarkPopupFmt       string
	RemarkResolvedTag    string
	StatusRemarkAdded    string
	StatusRemarkUpdated  string
	StatusRemarkResolved string
	StatusRemarkDeleted  string
	QFilterRemarks       string

	// Import Diff Preview
	ModalImportPreview    string
	ImportPreviewFileFmt  string
	ImportPreviewKindJSON string
	ImportPreviewKindCSV  string
	ImportPreviewNewSubj  string
	ImportPreviewSkipped  string
	ImportPreviewThresh   string
	ImportPreviewGrades   string
	ImportPreviewRemarks  string
	ImportPreviewNoNew    string
	ImportPreviewConfirm  string
	FooterImportPreview   string
	StatusImportBackupErr string

	// Quarter Snapshots (Archive)
	ModalSnapshots       string
	SnapshotsHeader      string
	SnapshotFrozenFmt    string
	SnapshotLiveFmt      string
	SnapshotEmptyQuarter string
	StatusQuarterFrozen  string
	StatusQuarterUnfroz  string
	StatusQuarterNoData  string
	FooterSnapshots      string

	// Dashboard & Smart Queue
	DashTitle        string
	DashAvg          string
	DashGrades       string
	DashRemarks      string
	DashActiveHW     string
	DashOverdue      string
	DashStudyMetric  string
	DashStreakMetric string
	DashSchedule     string
	DashScheduleSun  string
	DashNoLessons    string
	DashQueueSec     string
	DashQueueEmpty   string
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
	QueueTagHW       string
	QueueTagExam     string
	QueueScoreFmt    string
	ReasonOverdue    string
	ReasonToday      string
	ReasonSoon       string
	ReasonPriority   string
	ReasonExam       string
	ReasonRisk       string
	ReasonGoal       string
	ReasonNear5      string
	ReasonDrift      string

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
	ColWeek       string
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

	// Quick hot filters (no modal)
	QFilterOverdueHW    string
	QFilterPrioHW       string
	QFilterRiskStats    string
	QFilterExams7d      string
	QFilterDrafts       string
	StatusQFilterOn     string
	StatusQFilterOff    string
	StatusAllFiltersClr string

	// Command Palette (:) & Quick-Add
	ModalPalette     string
	PhPalette        string
	PaletteEmpty     string
	PaletteCountFmt  string
	PalCatNav        string
	PalCatAction     string
	PalCatFilter     string
	PalCatSubject    string
	PalCatHW         string
	PalCatExam       string
	PalCatQuick      string
	PalQuickHint     string
	QuickHintGrade   string
	QuickHintHW      string
	QuickHintRem     string
	QuickHintAtt     string
	QuickHintStudy   string
	PalActCalc       string
	PalActScenarios  string
	PalActMatrix     string
	PalActSnapshots  string
	PalActRemarks    string
	PalActAttendance string
	PalActCalendar   string
	PalActYank       string
	PalActWeekCycle  string
	PalActDrafts     string
	PalActNotify     string
	PalActBackup     string
	PalActBackups    string
	PalActHistory    string
	PalActExport     string
	PalActImport     string
	PalActFocusTop   string
	PalActLang       string
	PalActTheme      string
	PalActClearFlt   string
	PalSubjOpenFmt   string

	// Undo History Log & Diff Preview (U)
	ModalHistory       string
	HistoryEmpty       string
	HistoryHeaderFmt   string
	HistoryDefaultLbl  string
	HistoryRestoredFmt string
	DiffGrades         string
	DiffRemarks        string
	DiffHW             string
	DiffExams          string
	DiffLessons        string
	DiffNotes          string
	DiffSessions       string
	DiffSnapshots      string
	DiffSettings       string
	DiffEdited         string
	DiffNoChange       string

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

	// Focus / Pomodoro, linked targets, heatmap clicks & OS notifications
	FocusTitle         string
	FocusPhaseWork     string
	FocusPhaseBreak    string
	FocusStateRunning  string
	FocusStatePaused   string
	FocusStateIdle     string
	FocusSubjectLabel  string
	FocusGeneralSubj   string
	FocusTargetLabel   string
	FocusTargetNone    string
	FocusNotifyOn      string
	FocusNotifyOff     string
	FocusTodayLabel    string
	FocusWeekLabel     string
	FocusStreakLabel   string
	FocusBySubjectSec  string
	FocusRecentSec     string
	FocusNoSessions    string
	FocusControlsNote  string
	FocusMinShort      string
	FocusHourShort     string
	HeatmapTitleFmt    string // (%d weeks, %s scope)
	HeatmapLess        string
	HeatmapMore        string
	HeatmapSummaryFmt  string // (active days, weeks, total, peak)
	HeatmapScaleHint   string
	HeatmapClickHint   string
	HeatmapDayEmptyFmt string
	HeatmapDayInfoFmt  string
	NotifyWorkTitle    string
	NotifyWorkBodyFmt  string
	NotifyBreakTitle   string
	NotifyBreakBody    string
	StatusFocusStarted string
	StatusFocusPaused  string
	StatusFocusReset   string
	StatusFocusSkipped string
	StatusFocusPreset  string
	StatusFocusLogged  string
	StatusFocusDeleted string
	StatusFocusDone    string
	StatusBreakDone    string
	StatusFocusTarget  string
	StatusFocusJump    string
	StatusFocusNoItem  string
	StatusNotifyOn     string
	StatusNotifyOff    string
	StatusHeatmapAll   string
	StatusHeatmapSubj  string

	// Settings
	SettingsTitleFmt string
	SetOwner         string
	SetStorage       string
	SetTheme         string
	SetLanguage      string
	SetNotify        string
	SetThresh3       string
	SetThresh4       string
	SetThresh5       string
	SetUndoRedo      string
	SetSubjects      string
	SetNotes         string
	SetSnapshots     string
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
	LblSubject        string
	LblNewSubject     string
	LblGradeVal       string
	LblWeight         string
	LblQuarter        string
	LblDate           string
	LblComment        string
	LblDraft          string
	LblRemarkResolved string
	LblTask           string
	LblDueDate        string
	LblPriority       string
	LblExamTitle      string
	LblExamKind       string
	LblRoom           string
	LblExamNotes      string
	LblStartTime      string
	LblTeacher        string
	LblTargetGrade    string
	LblNotes          string
	LblStudyMin       string
	LblOwner          string
	LblThresh3        string
	LblThresh4        string
	LblThresh5        string
	LblFilterQuery    string
	LblExportFile     string
	LblImportFile     string

	// Placeholders
	PhSubject        string
	PhGrade          string
	PhWeight         string
	PhQuarter        string
	PhDate           string
	PhComment        string
	PhDraft          string
	PhRemarkResolved string
	PhTask           string
	PhYesNo          string
	PhExamTitle      string
	PhExamKind       string
	PhRoom           string
	PhExamNotes      string
	PhStartTime      string
	PhTeacher        string
	PhTargetGrade    string
	PhNotes          string
	PhStudyMin       string
	PhOwner          string
	PhFilter         string
	PhExport         string
	PhImport         string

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
	ErrRemarkText    string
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
	FooterPalette       string
	FooterHistory       string
	FooterRemarks       string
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
	ReportRemarksSec    string
	ReportExamsSec      string
	ReportNotesSec      string
	ReportStudySec      string
	ReportLinkedSec     string
	ReportReached       string
	SummaryHeaderFmt    string
	SummaryMetrics      string
	SummaryStudyLine    string
	SummaryQueue        string
	SummaryLessons      string
	SummaryStats        string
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

// WeightProfileLabel returns the localized display name for a weight preset profile.
func (c Catalog) WeightProfileLabel(profile string) string {
	switch profile {
	case "university":
		return c.WeightProfUni
	case "flat":
		return c.WeightProfFlat
	default:
		return c.WeightProfSchool
	}
}

// FormatGradeCategory returns the localized full name of a canonical grade category.
func (c Catalog) FormatGradeCategory(cat string) string {
	switch cat {
	case "hw":
		return c.CatHW
	case "classwork":
		return c.CatClasswork
	case "quiz":
		return c.CatQuiz
	case "test":
		return c.CatTest
	case "exam":
		return c.CatExam
	default:
		return "—"
	}
}

// FormatGradeCategoryShort returns the compact localized badge for a grade category.
func (c Catalog) FormatGradeCategoryShort(cat string) string {
	switch cat {
	case "hw":
		return c.CatShortHW
	case "classwork":
		return c.CatShortClasswork
	case "quiz":
		return c.CatShortQuiz
	case "test":
		return c.CatShortTest
	case "exam":
		return c.CatShortExam
	default:
		return ""
	}
}

// FormatAttendanceKind returns the localized full label of an attendance status.
func (c Catalog) FormatAttendanceKind(kind string) string {
	switch kind {
	case "excused":
		return c.AttExcused
	case "sick":
		return c.AttSick
	case "late":
		return c.AttLate
	default:
		return c.AttAbsent
	}
}

// FormatAttendanceShort returns the 1-letter localized code (A/E/S/L or Н/У/Б/О).
func (c Catalog) FormatAttendanceShort(kind string) string {
	switch kind {
	case "excused":
		return c.AttShortExcused
	case "sick":
		return c.AttShortSick
	case "late":
		return c.AttShortLate
	default:
		return c.AttShortAbsent
	}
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

// FormatQueueReason maps a machine reason code from SmartQueue to a localized short tag.
func (c Catalog) FormatQueueReason(tag string) string {
	switch tag {
	case "overdue":
		return c.ReasonOverdue
	case "due_today":
		return c.ReasonToday
	case "due_soon":
		return c.ReasonSoon
	case "priority":
		return c.ReasonPriority
	case "exam":
		return c.ReasonExam
	case "risk":
		return c.ReasonRisk
	case "goal":
		return c.ReasonGoal
	case "near_5":
		return c.ReasonNear5
	case "drift":
		return c.ReasonDrift
	default:
		return tag
	}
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

	AppTitle:           "ELECTRONIC DIARY",
	AvgBadge:           "Avg: %.2f",
	FilterBadge:        "Filter: %s",
	DraftsBadgeFmt:     "Drafts ON (%d)",
	RemarksBadgeFmt:    "! %d",
	AttendanceBadgeFmt: "A %d",
	AllQuarters:        "All quarters",
	QuarterFmt:         "Quarter %d",
	QuarterShortFmt:    "Q%d",
	Tabs:               [8]string{"1. Overview", "2. Grades", "3. HW", "4. Exams", "5. Stats", "6. Focus", "7. Schedule", "8. Settings"},
	ShortTabs:          [8]string{"1:Ov", "2:Gr", "3:HW", "4:Ex", "5:St", "6:Fo", "7:Sc", "8:Se"},
	Weekdays:           [6]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
	ShortWeekdays:      [6]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	CalWeekdays:        [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
	ShortMonths:        [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	FullMonths:         [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	Sunday:             "Sunday",
	SortLabels:         [4]string{"Date (newest)", "Subject (A→Z)", "Grade (5→1)", "Weight (high→low)"},
	SortPrefix:         "  Sort: %s (s) • [!] remark (M) • [~] draft (D) • P: %s • y: copy",
	DayPrefix:          "  Day: ",
	ShowingRange:       "  Showing %d–%d of %d",
	DefaultKind:        "Test",
	YesWord:            "yes",
	NoWord:             "no",
	PeriodLabel:        "Period",
	GeneratedLabel:     "Generated",

	WeightProfSchool: "School (0.5 / 1 / 1.5 / 2 / 3)",
	WeightProfUni:    "University (1 / 2 / 3 / 4 / 5)",
	WeightProfFlat:   "Flat (1)",
	StatusWeightProf: "Weight profile: %s",
	SetWeightProfile: "  Weight presets:        %s  (press W to cycle)\n",
	PalActWeightProf: "Cycle calculator weight scale (School / Uni / Flat)",

	ColCategory:         "Category",
	LblCategory:         "Work category (hw / classwork / quiz / test / exam, auto-sets weight):",
	PhCategory:          "hw, classwork, quiz, test, exam (or blank)",
	CatHW:               "Homework",
	CatClasswork:        "Classwork",
	CatQuiz:             "Quiz / Lab",
	CatTest:             "Unit Test",
	CatExam:             "Exam / Final",
	CatShortHW:          "HW",
	CatShortClasswork:   "CW",
	CatShortQuiz:        "Quiz",
	CatShortTest:        "Test",
	CatShortExam:        "Exam",
	CatBreakdownLineFmt: "  By category (%s): %s",
	ReportCatSec:        "\n## Breakdown by Work Category\n\n",
	ReportShareCol:      "Weight %",

	ModalAttendance:     "ATTENDANCE & ABSENCES",
	ModalAddAtt:         "New Attendance Record",
	ModalEditAtt:        "Edit Attendance Record",
	AttendanceHeaderFmt: "Period: %s • Missed: %d lessons (Unexcused: %d, Sick: %d, Excused: %d, Late: %d)",
	AttendanceEmpty:     "  ✓ Perfect attendance — no absences or tardiness recorded for this period.",
	AttendanceWarnFmt:   "  ⚠ High unexcused absences (>=3 lessons): %s",
	AttAbsent:           "Absent (unexcused)",
	AttExcused:          "Excused",
	AttSick:             "Sick leave",
	AttLate:             "Late",
	AttShortAbsent:      "A",
	AttShortExcused:     "E",
	AttShortSick:        "S",
	AttShortLate:        "L",
	ColLessons:          "Lessons",
	ColReason:           "Reason",
	LblAttKind:          "Status (absent / excused / sick / late):",
	LblAttLessons:       "Lessons missed (1–10):",
	LblAttReason:        "Reason / note (optional):",
	PhAttKind:           "absent (A), excused (E), sick (S), or late (L)",
	PhAttLessons:        "1",
	PhAttReason:         "e.g. Medical note, olympiad, traffic",
	StatusAttAdded:      "Logged %s (%d lesson(s)) for «%s»",
	StatusAttUpdated:    "Attendance record updated",
	StatusAttCycled:     "Attendance status cycled (u to undo)",
	StatusAttDeleted:    "Attendance record deleted (u to undo)",
	ErrAttLessons:       "Lessons must be an integer between 1 and 10",
	ErrAttKind:          "Status must be absent (A), excused (E), sick (S), or late (L)",
	FooterAttendance:    "↑/↓/Click: browse • Space: cycle status • a: add • r: edit • d: delete • y: copy • Esc: close",
	DiffAttendance:      "attendance",
	ReportAttSec:        "\n## Attendance & Absences\n\n",
	SummaryAttLine:      "Attendance: %d missed lessons (unexcused: %d, sick: %d, excused: %d, late: %d)\n",

	ModalCalendar:             "MONTHLY CALENDAR",
	CalendarHeaderFmt:         "%s %d  •  Exams: %d  •  Active HW: %d  •  Overloaded days: %d",
	CalendarLegend:            "Legend: E=exam  H=HW  A=attendance  •=focus  !=overloaded (>=2 exams or >=3 tasks)",
	CalendarDayHeaderFmt:      "Agenda for %s",
	CalendarDayEmpty:          "  No exams, deadlines, remarks, or focus sessions on this date.",
	CalendarOverloadTag:       "⚠ OVERLOADED DAY",
	FooterCalendar:            "←/→/↑/↓/Click: day • [/]: prev/next month • 0: today • y: copy agenda • Esc: close",
	DashConflictsSec:          "Schedule conflicts",
	DashOverloadsSec:          "Overloaded upcoming days",
	ConflictLineFmt:           "%s %s: %s overlaps with %s",
	OverloadLineFmt:           "%s: %d exam(s) + %d HW",
	ScheduleConflictBannerFmt: "  ⚠ %d schedule conflict(s) detected: %s",
	SummaryConflicts:          "Schedule conflicts:\n",
	SummaryOverloads:          "Overloaded days:\n",

	StatusCopied:    "Copied to clipboard: %s",
	StatusCopyErr:   "Clipboard error: %v",
	StatusCopyEmpty: "Nothing selected to copy",

	WeekParityLabels: [3]string{"Every week", "Odd (Numerator)", "Even (Denominator)"},
	WeekParityShort:  [3]string{"All", "Odd", "Even"},
	WeekFilterFmt:    "Week: %s (w)",
	StatusWeekSet:    "Schedule week filter: %s",
	LblWeekParity:    "Week parity (0 = every, 1 = odd/num, 2 = even/den):",
	PhWeekParity:     "0 (every), 1 (odd), or 2 (even)",
	ErrWeekParity:    "Week parity must be 0 (every), 1 (odd), or 2 (even)",

	RemarkWord:           "Remark",
	ModalRemarks:         "CURRENT REMARKS (!)",
	RemarksHeaderFmt:     "Period: %s • Active: %d / Total: %d (never affect grade average)",
	RemarksEmpty:         "  ✓ No remarks recorded for this period.",
	RemarksDetailLabel:   "Selected remark:",
	RemarkPopupFmt:       "[!] %s (%s): %s",
	RemarkResolvedTag:    "[resolved]",
	StatusRemarkAdded:    "Added remark (!) for «%s»",
	StatusRemarkUpdated:  "Remark updated",
	StatusRemarkResolved: "Remark status toggled (u to undo)",
	StatusRemarkDeleted:  "Remark deleted (u to undo)",
	QFilterRemarks:       "Grades: remarks !",

	ModalImportPreview:    "IMPORT DIFF PREVIEW",
	ImportPreviewFileFmt:  "File: %s  (%s)",
	ImportPreviewKindJSON: "JSON full diary replacement",
	ImportPreviewKindCSV:  "CSV grades & remarks append",
	ImportPreviewNewSubj:  "New subjects: %s",
	ImportPreviewSkipped:  "Skipped invalid rows: %d",
	ImportPreviewThresh:   "Thresholds change: %.2f/%.2f/%.2f → %.2f/%.2f/%.2f",
	ImportPreviewGrades:   "Grades to append: +%d",
	ImportPreviewRemarks:  "Remarks (!) to append: +%d",
	ImportPreviewNoNew:    "none",
	ImportPreviewConfirm:  "Press [Enter] to apply this import (undoable via u) or [Esc] to cancel.",
	FooterImportPreview:   "Enter: confirm & apply import • Esc: cancel",
	StatusImportBackupErr: "Import aborted: safety backup failed (%v)",

	ModalSnapshots:       "QUARTER SNAPSHOTS (ARCHIVE)",
	SnapshotsHeader:      "Freeze closed quarters so retroactive edits never change historical Q1–Q4 finals",
	SnapshotFrozenFmt:    "LOCKED • Avg %.2f • %d subj • frozen %s",
	SnapshotLiveFmt:      "LIVE   • Avg %.2f • %d subj (press Enter to freeze)",
	SnapshotEmptyQuarter: "EMPTY  • no grades in this quarter yet",
	StatusQuarterFrozen:  "Frozen snapshot for Quarter %d (u to undo)",
	StatusQuarterUnfroz:  "Unfroze Quarter %d back to live calculation (u to undo)",
	StatusQuarterNoData:  "Cannot freeze Quarter %d: no official grades found",
	FooterSnapshots:      "↑/↓: quarter • Enter: freeze / update snapshot • d: unfreeze • Esc: close",

	DashTitle:        "DAILY OVERVIEW • %s • %s",
	DashAvg:          "Average (%s): ",
	DashGrades:       "Grades: %d",
	DashRemarks:      "Remarks: %d",
	DashActiveHW:     "Active HW: %d",
	DashOverdue:      "Overdue: %d",
	DashStudyMetric:  "Focus today: %s",
	DashStreakMetric: "Streak: %dd",
	DashSchedule:     "Today's schedule (%s • %s)",
	DashScheduleSun:  "Today's schedule (Sunday)",
	DashNoLessons:    "  No lessons scheduled for today.",
	DashQueueSec:     "Do Next (smart priority queue • press F to focus #1)",
	DashQueueEmpty:   "  ✓ All homework done and upcoming exams prepared.",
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
	QueueTagHW:       "HW",
	QueueTagExam:     "EXAM",
	QueueScoreFmt:    "P%d",
	ReasonOverdue:    "overdue",
	ReasonToday:      "today",
	ReasonSoon:       "soon",
	ReasonPriority:   "important",
	ReasonExam:       "exam",
	ReasonRisk:       "at risk",
	ReasonGoal:       "below goal",
	ReasonNear5:      "near «5»",
	ReasonDrift:      "drift↓",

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
	ColWeek:       "Week",
	ColRoom:       "Room",
	ColTeacher:    "Teacher",
	ColTarget:     "Goal",
	ColNotes:      "Notes",
	ColMinutes:    "Duration",

	NoGrades:           "\n  No grades or remarks found. Press [a] to add or [Esc] to clear filters.\n",
	NoHW:               "\n  No homework tasks match. Press [a] to add one or [Esc] to clear filters.\n",
	NoExams:            "\n  No tests or exams match. Press [a] to add one or [Esc] to clear filters.\n",
	NoStats:            "  No subjects match current filters.\n",
	NoLessons:          "\n  No lessons on this day/week. Press [a] to add one or [w] to change week.\n",
	NoBackups:          "  No backups found in .ediary_backups/ yet. Press [b] to create one.",
	HWAllNote:          "  All HW (f: hide done • o: overdue • !: priority • X: clear done • F: focus • y: copy)",
	HWHiddenNote:       "  Done HW hidden (f: show all • o: overdue • !: priority • F: focus • y: copy)",
	ExamsUpNote:        "  Upcoming exams (f: show past • o: <=7d • Space: ready • F: focus • y: copy)",
	ExamsAllNote:       "  All exams (f: hide past • o: <=7d • Space: ready • F: focus • y: copy)",
	StatsSummaryFmt:    "Period: %s • Grades: %d • Avg: %.2f • [v] Matrix • [Z] Archive • [P] Drafts: %s",
	MatrixHeaderFmt:    "Quarter Matrix (Q1–Q4 & Annual) • Subjects: %d • Annual GPA: %.2f • [Z] Archive • [P] Drafts: %s",
	MatrixFooterFmt:    "  * = frozen quarter snapshot (press Z to freeze/unfreeze) • Enter/c: calculator",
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

	QFilterOverdueHW:    "HW: overdue",
	QFilterPrioHW:       "HW: priority !",
	QFilterRiskStats:    "Stats: risk/goal",
	QFilterExams7d:      "Exams: <=7d",
	QFilterDrafts:       "Grades: drafts",
	StatusQFilterOn:     "Quick filter ON: %s (Esc to clear)",
	StatusQFilterOff:    "Quick filter OFF: %s",
	StatusAllFiltersClr: "Cleared all search & quick filters",

	ModalPalette:     "COMMAND PALETTE & QUICK-ADD",
	PhPalette:        "Search or quick-add: add Math 5 x2 @test Quiz | hw Math +2d ! Task | att Physics sick 2",
	PaletteEmpty:     "  No matching commands or items.",
	PaletteCountFmt:  "%d / %d matches",
	PalCatNav:        "TAB",
	PalCatAction:     "CMD",
	PalCatFilter:     "FLT",
	PalCatSubject:    "SUBJ",
	PalCatHW:         "HW",
	PalCatExam:       "EXAM",
	PalCatQuick:      "RUN",
	PalQuickHint:     "Press Enter to execute immediately (undoable via u)",
	QuickHintGrade:   "Syntax: add <Subject> <1–5 | !> [xWeight] [@hw|classwork|quiz|test|exam] [draft] [comment]",
	QuickHintHW:      "Syntax: hw <Subject> [+Nd | today | tomorrow | YYYY-MM-DD] [!] <task description>",
	QuickHintRem:     "Syntax: rem <Subject> <remark text>",
	QuickHintAtt:     "Syntax: att <Subject> <absent|excused|sick|late> [1–10 lessons] [reason]",
	QuickHintStudy:   "Syntax: study <Subject> <1–600 minutes> [notes]",
	PalActCalc:       "Open Quarter Calculator (What-If)",
	PalActScenarios:  "Open End-of-Quarter Scenarios Solver",
	PalActMatrix:     "Toggle Q1–Q4 Annual Matrix view",
	PalActSnapshots:  "Open Quarter Snapshots Archive (freeze Q1–Q4)",
	PalActRemarks:    "Open Remarks Window (!)",
	PalActAttendance: "Open Attendance & Absences Tracker",
	PalActCalendar:   "Open Monthly Calendar View",
	PalActYank:       "Copy selected item / schedule to clipboard",
	PalActWeekCycle:  "Cycle Schedule Week (All / Odd / Even)",
	PalActDrafts:     "Toggle Draft/Forecast preview in stats",
	PalActNotify:     "Toggle OS Pomodoro notifications",
	PalActBackup:     "Create instant database backup",
	PalActBackups:    "Open Backup Manager (restore snapshot)",
	PalActHistory:    "Open Undo History Log (diff preview)",
	PalActExport:     "Export (.json / .md / .html / .csv / .ics / .zip)",
	PalActImport:     "Import diary (.json) or grades (.csv) with diff preview",
	PalActFocusTop:   "Focus top Smart Queue task in Pomodoro",
	PalActLang:       "Switch UI language (EN ↔ RU)",
	PalActTheme:      "Cycle color theme (auto / light / dark)",
	PalActClearFlt:   "Clear all search & quick filters",
	PalSubjOpenFmt:   "Open calculator for %s",

	ModalHistory:       "UNDO HISTORY LOG — DIFF PREVIEW",
	HistoryEmpty:       "  No recorded mutations yet. Edit, add, or delete an item to build undo history.",
	HistoryHeaderFmt:   "Undo stack: %d • Redo stack: %d • Select a point to inspect diff vs. current state",
	HistoryDefaultLbl:  "Diary update",
	HistoryRestoredFmt: "Reverted %d step(s) from Undo History (Ctrl+R to redo)",
	DiffGrades:         "grades",
	DiffRemarks:        "remarks",
	DiffHW:             "HW",
	DiffExams:          "exams",
	DiffLessons:        "lessons",
	DiffNotes:          "notes",
	DiffSessions:       "focus",
	DiffSnapshots:      "archives",
	DiffSettings:       "settings",
	DiffEdited:         "edited fields",
	DiffNoChange:       "snapshot",

	CalcTitleFmt:       "QUARTER CALCULATOR & SCENARIOS: %s (%d/%d)",
	CalcModeWhatIf:     "WHAT-IF",
	CalcModeScenarios:  "SCENARIOS",
	CalcTabHint:        "Tab: switch What-If / Scenarios",
	CalcActualFmt:      "Actual average: %s  (sum: %.2f, weight: %.2f, grades: %d)  trend: %s\n",
	CalcSimLabel:       "What-If simulation: ",
	CalcSimEmpty:       "empty (press 2/3/4/5 to try hypothetical grades)",
	CalcForecastFmt:    "Simulated forecast: %s  (%s%.2f)  trend: %s\n",
	CalcWeightFmt:      "Weight of planned grades: %s  (w: cycle presets • W: scale)\n\n",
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
	FocusTargetLabel:   "Task: ",
	FocusTargetNone:    "None (press f to link HW/Exam)",
	FocusNotifyOn:      "Alerts: ON",
	FocusNotifyOff:     "Alerts: OFF",
	FocusTodayLabel:    "Today: %s",
	FocusWeekLabel:     "This week: %s",
	FocusStreakLabel:   "Streak: %d d",
	FocusBySubjectSec:  "Time by subject",
	FocusRecentSec:     "Recent focus sessions",
	FocusNoSessions:    "  No sessions recorded yet. Start the timer [Space] or log manually [a].",
	FocusControlsNote:  "  Space: start/pause • ←/→: subject • f: link HW/Exam • p: preset • g: heatmap • N: OS alerts",
	FocusMinShort:      "m",
	FocusHourShort:     "h",
	HeatmapTitleFmt:    "Activity (%dw • %s)",
	HeatmapLess:        "Less",
	HeatmapMore:        "More",
	HeatmapSummaryFmt:  "Active: %dd • %dw: %s • Peak: %s",
	HeatmapScaleHint:   "0 / 1–24m / 25–59m / 1–2h / 2h+",
	HeatmapClickHint:   "Click any square to inspect day details",
	HeatmapDayEmptyFmt: "%s: 0m (no focus sessions)",
	HeatmapDayInfoFmt:  "%s: %s (%d sess.) — %s",
	NotifyWorkTitle:    "ediary — Focus block complete",
	NotifyWorkBodyFmt:  "Logged %d min for %s. Time for a %d min break.",
	NotifyBreakTitle:   "ediary — Break finished",
	NotifyBreakBody:    "Ready for the next Pomodoro focus block.",
	StatusFocusStarted: "Focus timer started (%s)",
	StatusFocusPaused:  "Focus timer paused",
	StatusFocusReset:   "Focus timer reset",
	StatusFocusSkipped: "Switched timer phase to %s",
	StatusFocusPreset:  "Timer preset: %d/%d min",
	StatusFocusLogged:  "Logged %d min focus session for «%s»",
	StatusFocusDeleted: "Study session deleted (u to undo)",
	StatusFocusDone:    "Focus block finished! Logged %d min for «%s» — break time",
	StatusBreakDone:    "Break finished! Ready for the next focus block",
	StatusFocusTarget:  "Focus linked to: %s",
	StatusFocusJump:    "Focused on [%s] %s — %s (Space to start)",
	StatusFocusNoItem:  "No active homework or exam to focus on",
	StatusNotifyOn:     "OS notifications enabled for Pomodoro",
	StatusNotifyOff:    "OS notifications disabled",
	StatusHeatmapAll:   "Heatmap: all subjects",
	StatusHeatmapSubj:  "Heatmap: %s",

	SettingsTitleFmt: "DIARY SETTINGS • v%s",
	SetOwner:         "  Owner:                 %s\n",
	SetStorage:       "  Storage:               %s (%s)\n",
	SetTheme:         "  Theme:                 %s  (press t to switch)\n",
	SetLanguage:      "  Language:              %s  (press L to switch)\n",
	SetNotify:        "  OS notifications:      %s  (press N to toggle)\n",
	SetThresh3:       "  Threshold for «3»:     %.2f\n",
	SetThresh4:       "  Threshold for «4»:     %.2f\n",
	SetThresh5:       "  Threshold for «5»:     %.2f\n",
	SetUndoRedo:      "  Undo / Redo stack:     undo: %d  •  redo: %d  (press U for log)\n",
	SetSubjects:      "  Unique subjects:       %d\n",
	SetNotes:         "  Subject notes/goals:   %d\n",
	SetSnapshots:     "  Frozen quarters:       %d / 4  (press Z to manage)\n",
	SetStudyTotals:   "  Total focus logged:    %s (%d sessions)\n\n",
	SettingsHint1:    "  Press [Enter] or [r] to edit owner/thresholds; [b] quick backup; [B] backup manager.",
	SettingsHint2:    "  Export [e] supports .json/.md/.html/.csv/.ics/.zip; [K] Calendar; [A] Attendance; [M] Remarks.",

	ModalAddGrade:    "New Grade or Remark (!)",
	ModalEditGrade:   "Edit Grade / Remark",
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
	ModalExport:      "Export (.json / .md / .html / .csv / .ics / .zip)",
	ModalImport:      "Import Diary (.json) or Grades (.csv)",
	ModalBackups:     "BACKUPS — SELECT TO RESTORE",
	HelpTitleFmt:     "KEYBOARD & MOUSE SHORTCUTS — ediary v%s",
	HelpRows: []HelpRow{
		{":  or  Ctrl+P", "Command Palette & Quick-Add (add / hw / rem / att / study)"},
		{"K  (globally)", "Open Monthly Calendar View (exams, HW, attendance, overloads)"},
		{"A  (or click A badge)", "Open Attendance & Absences tracker (Space cycles A/E/S/L)"},
		{"M  (or click ! badge)", "Open Remarks (!) window (Space resolves); click ! to read"},
		{"y  (globally / overlays)", "Copy selected item, day schedule, or agenda to clipboard"},
		{"Z  (in Stats / globally)", "Open Quarter Snapshots Archive (freeze/unfreeze Q1–Q4)"},
		{"w  (in Schedule)", "Cycle bi-weekly schedule (All / Odd Numerator / Even Denominator)"},
		{"W  (Settings / Calc)", "Cycle weight presets (School / University / Flat)"},
		{"1–8 / Tab / click tab", "Switch tabs (auto-compacts below 80 columns)"},
		{"↑/↓, j/k or mouse wheel", "Navigate and scroll lists"},
		{"[  and  ]  (or click badge)", "Switch quarter filter (All, Q1–Q4)"},
		{"/  and  Esc", "Search by subject/text and clear all filters"},
		{"o  /  !  (quick hot filters)", "Drafts / Remarks ! / Overdue HW / Priority / Risk / Exams <=7d"},
		{"a / r / d", "Add (type ! for remark) / edit / delete selected item"},
		{"D  /  P", "Mark grade as draft [~] / toggle draft preview in stats"},
		{"F  (Overview / HW / Exams)", "Bind top queue item or selected HW/Exam to Pomodoro"},
		{"c / Enter / RMB in Stats", "Calculator: What-If & End-of-Quarter Scenarios (Tab, +/-)"},
		{"v / g / m  (in Stats)", "Q1–Q4 Matrix toggle / chart scope / cumulative mode"},
		{"Space / f / p / g / N (Focus)", "Start-pause / link task / preset / heatmap / OS alerts"},
		{"u  /  Ctrl+R  /  U", "Undo / Redo / Open Undo History Log with diff preview"},
		{"e  and  i", "Export (.json/.md/.html/.csv/.ics/.zip) and Import with Diff"},
		{"t / L / b / B / ? / q", "Theme / EN↔RU / backup / backups / help / quit"},
	},

	LblSubject:        "Subject:",
	LblNewSubject:     "New subject name (updates grades, remarks, attendance, HW, exams, schedule, notes, focus):",
	LblGradeVal:       "Grade (1–5, or ! for remark):",
	LblWeight:         "Weight (0.1–10.0, leave blank to auto-fill from category):",
	LblQuarter:        "Quarter (1–4):",
	LblDate:           "Date (YYYY-MM-DD):",
	LblComment:        "Comment / Remark text:",
	LblDraft:          "Draft / forecast only (yes/no):",
	LblRemarkResolved: "Resolved (yes/no):",
	LblTask:           "Task description:",
	LblDueDate:        "Due date (YYYY-MM-DD):",
	LblPriority:       "Important (yes/no):",
	LblExamTitle:      "Title / topic:",
	LblExamKind:       "Type (Test / Exam / Quiz / Olympiad):",
	LblRoom:           "Room:",
	LblExamNotes:      "Preparation notes:",
	LblStartTime:      "Start time (HH:MM):",
	LblTeacher:        "Teacher (optional):",
	LblTargetGrade:    "Personal quarter goal (3, 4, 5, or empty):",
	LblNotes:          "Subject notes (leave all empty to delete):",
	LblStudyMin:       "Duration in minutes (1–600):",
	LblOwner:          "Owner:",
	LblThresh3:        "Threshold for «3» (e.g. 2.50):",
	LblThresh4:        "Threshold for «4» (e.g. 3.50):",
	LblThresh5:        "Threshold for «5» (e.g. 4.50):",
	LblFilterQuery:    "Search query (empty to reset):",
	LblExportFile:     "Output filename (.json, .md, .html, .csv, .ics, or .zip):",
	LblImportFile:     "File path (.json or .csv — shows diff preview first):",

	PhSubject:        "e.g. Mathematics",
	PhGrade:          "1–5 or !",
	PhWeight:         "0.5, 1, 1.5, 2, or 3 (blank = auto)",
	PhQuarter:        "1, 2, 3, or 4",
	PhDate:           "YYYY-MM-DD",
	PhComment:        "Comment or remark text",
	PhDraft:          "no (official) / yes (draft)",
	PhRemarkResolved: "no (active) / yes (resolved)",
	PhTask:           "Assignment details",
	PhYesNo:          "yes / no",
	PhExamTitle:      "Topic or exam name",
	PhExamKind:       "Test / Exam / Quiz",
	PhRoom:           "e.g. 304",
	PhExamNotes:      "Topics to review (optional)",
	PhStartTime:      "HH:MM (e.g. 08:30)",
	PhTeacher:        "Teacher name",
	PhTargetGrade:    "3, 4, 5, or blank",
	PhNotes:          "Textbook, syllabus links, grading rules",
	PhStudyMin:       "e.g. 25",
	PhOwner:          "Diary owner name",
	PhFilter:         "Subject or keyword (empty to clear)",
	PhExport:         "~/report.html / report.md / bundle.zip",
	PhImport:         "Path to .json or .csv file (supports ~/...)",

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
	StatusCSVImported:   "Imported %d grade(s)/remark(s) from CSV (u to undo)",
	StatusCSVImportSkip: "Imported %d entry(s) from CSV, skipped %d row(s) (u to undo)",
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
	ErrGradeRange:    "Grade must be 1–5 or ! (remark)",
	ErrRemarkText:    "Enter remark text in the comment field",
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

	FooterDefault:       ":/Ctrl+P: palette • K: calendar • A: attendance • M: remarks • F: focus #1 • y: copy • ?: help",
	FooterGrades:        "a/r/d: edit • M: remarks • A: attendance • !: filter • D: draft • y: copy • :: palette",
	FooterHW:            "Space: done • o: overdue • !: priority • F: focus • y: copy • f: hide done • K: calendar",
	FooterExams:         "a/r/d: edit • o: <=7d • F: focus • Space: ready • y: copy • K: calendar • :: palette",
	FooterStats:         "v: Q1-Q4 matrix • Z: freeze • o: risk • P: drafts • Enter/c: calc • g/m: chart • y: copy",
	FooterFocus:         "Space: start/pause • ←/→: subject • f: link task • p: preset • g: heatmap • Click cell • N: alerts",
	FooterSchedule:      "←/→/Click: day • w: week (All/Odd/Even) • 0: today • y: copy day • a/r/d • e: .ics • K: calendar",
	FooterSettings:      "Enter/r: edit • W: weights • N: alerts • K: calendar • A: attendance • Z: archive • L: EN/RU",
	FooterCalc:          "Tab: scenarios • ←/→: subject • 2-5: sim • w: weight • W: scale • A: apply • Backspace: pop • Esc: close",
	FooterCalcScenarios: "Tab: What-If • ←/→: subject • -/+: remaining works • w: weight • W: scale • Esc: close",
	FooterBackups:       "↑/↓: select backup • Enter: restore • b: create new backup • Esc: close",
	FooterPalette:       "Type to search or quick-add (add/hw/rem/att/study) • ↑/↓/Click: select • Enter: run • Esc: close",
	FooterHistory:       "↑/↓/Click: inspect diff • Enter: revert to selected state • Ctrl+R: redo • Esc: close",
	FooterRemarks:       "↑/↓/Click: browse • Space: resolve [✓] • a: add (!) • r: edit • d: delete • y: copy • Esc: close",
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
	ReportFormulaAvg:    "- **Weighted average:** `avg = sum(grade_i * weight_i) / sum(weight_i)` (remarks `!` and attendance are stored separately and never affect averages)\n",
	ReportFormulaRound:  "- **Quarter rounding:** `5` if `avg >= %.2f`, `4` if `avg >= %.2f`, `3` if `avg >= %.2f`, else `2`\n",
	ReportFormulaNeeded: "- **Minimum incoming grades `n` of mark `g` (weight `w`) to reach threshold `T`:** `n = ceil((T * W - S) / (w * (g - T)))`, where `S = sum(grade_i * weight_i)` and `W = sum(weight_i)`\n",
	ReportGradesSec:     "\n## Grades\n\n",
	ReportRemarksSec:    "\n## Remarks (!)\n\n",
	ReportExamsSec:      "\n## Upcoming Tests & Exams\n\n",
	ReportNotesSec:      "\n## Subject Notes & Goals\n\n",
	ReportStudySec:      "\n## Focus Time Summary\n\n",
	ReportLinkedSec:     "\n### Focus Time by Linked Task / Exam\n\n",
	ReportReached:       "ok",
	SummaryHeaderFmt:    "Electronic Diary — %s (%s)\n",
	SummaryMetrics:      "Overall avg: %.2f (grades: %d, active remarks: %d) | Active HW: %d (overdue: %d)\n",
	SummaryStudyLine:    "Focus today: %s | This week: %s | Streak: %d d\n\n",
	SummaryQueue:        "Do Next (smart priority queue):\n",
	SummaryLessons:      "Today's lessons (%s • %s):\n",
	SummaryStats:        "Subject averages:\n",
	ICSHWPrefix:         "HW",
	ICSReminderDesc:     "Reminder from ediary",
}

var catalogRU = Catalog{
	LangCode: LangRU,
	LangName: "Русский (ru)",

	AppTitle:           "ЭЛЕКТРОННЫЙ ДНЕВНИК",
	AvgBadge:           "Ср. балл: %.2f",
	FilterBadge:        "Фильтр: %s",
	DraftsBadgeFmt:     "Черновики ВКЛ (%d)",
	RemarksBadgeFmt:    "! %d",
	AttendanceBadgeFmt: "Н %d",
	AllQuarters:        "Все четверти",
	QuarterFmt:         "%d четверть",
	QuarterShortFmt:    "Ч%d",
	Tabs:               [8]string{"1. Обзор", "2. Оценки", "3. ДЗ", "4. Экзамены", "5. Статистика", "6. Фокус", "7. Расписание", "8. Настройки"},
	ShortTabs:          [8]string{"1:Об", "2:Оц", "3:ДЗ", "4:Эк", "5:Ст", "6:Фк", "7:Рс", "8:Нс"},
	Weekdays:           [6]string{"Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота"},
	ShortWeekdays:      [6]string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб"},
	CalWeekdays:        [7]string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"},
	ShortMonths:        [12]string{"Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл", "Авг", "Сен", "Окт", "Ноя", "Дек"},
	FullMonths:         [12]string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"},
	Sunday:             "Воскресенье",
	SortLabels:         [4]string{"Дата (новые)", "Предмет (А→Я)", "Оценка (5→1)", "Вес (убыв.)"},
	SortPrefix:         "  Сортировка: %s (s) • [!] замечание (M) • [~] черновик (D) • P: %s • y: копия",
	DayPrefix:          "  День: ",
	ShowingRange:       "  Показаны %d–%d из %d",
	DefaultKind:        "Контрольная",
	YesWord:            "да",
	NoWord:             "нет",
	PeriodLabel:        "Период",
	GeneratedLabel:     "Сформировано",

	WeightProfSchool: "Школьная (0.5 / 1 / 1.5 / 2 / 3)",
	WeightProfUni:    "Вузовская (1 / 2 / 3 / 4 / 5)",
	WeightProfFlat:   "Равная (1)",
	StatusWeightProf: "Шкала весов: %s",
	SetWeightProfile: "  Шкала весов:           %s  (клавиша W для смены)\n",
	PalActWeightProf: "Сменить шкалу весов (Школьная / Вуз / Равная)",

	ColCategory:         "Категория",
	LblCategory:         "Категория работы (дз / урок / сам / кр / экз, подставит вес):",
	PhCategory:          "дз, урок, сам, кр, экз (или пусто)",
	CatHW:               "Домашняя",
	CatClasswork:        "Работа на уроке",
	CatQuiz:             "Самостоятельная / Лаб.",
	CatTest:             "Контрольная",
	CatExam:             "Экзамен / Зачет",
	CatShortHW:          "ДЗ",
	CatShortClasswork:   "Ур",
	CatShortQuiz:        "Сам",
	CatShortTest:        "КР",
	CatShortExam:        "Экз",
	CatBreakdownLineFmt: "  По категориям (%s): %s",
	ReportCatSec:        "\n## Разбивка по категориям работ\n\n",
	ReportShareCol:      "Доля веса",

	ModalAttendance:     "ПОСЕЩАЕМОСТЬ И ПРОПУСКИ",
	ModalAddAtt:         "Новая запись о пропуске",
	ModalEditAtt:        "Редактирование пропуска",
	AttendanceHeaderFmt: "Период: %s • Пропущено: %d ур. (Неув: %d, Болезнь: %d, Уваж: %d, Опозданий: %d)",
	AttendanceEmpty:     "  ✓ Отличная посещаемость — пропусков и опозданий за период нет.",
	AttendanceWarnFmt:   "  ⚠ Много пропусков без уваж. причины (>=3 ур.): %s",
	AttAbsent:           "Пропуск (Н)",
	AttExcused:          "Уважительная (У)",
	AttSick:             "Болезнь (Б)",
	AttLate:             "Опоздание (О)",
	AttShortAbsent:      "Н",
	AttShortExcused:     "У",
	AttShortSick:        "Б",
	AttShortLate:        "О",
	ColLessons:          "Уроков",
	ColReason:           "Причина",
	LblAttKind:          "Статус (н / у / б / о — absent / excused / sick / late):",
	LblAttLessons:       "Количество уроков (1–10):",
	LblAttReason:        "Причина / комментарий (необязательно):",
	PhAttKind:           "н (пропуск), у (уваж.), б (болезнь), о (опоздание)",
	PhAttLessons:        "1",
	PhAttReason:         "Например: справка, олимпиада, транспорт",
	StatusAttAdded:      "Записано: %s (%d ур.) по предмету «%s»",
	StatusAttUpdated:    "Запись о посещаемости обновлена",
	StatusAttCycled:     "Статус пропуска изменен (u — отменить)",
	StatusAttDeleted:    "Запись о посещаемости удалена (u — отменить)",
	ErrAttLessons:       "Количество уроков должно быть от 1 до 10",
	ErrAttKind:          "Статус: н (absent), у (excused), б (sick) или о (late)",
	FooterAttendance:    "↑/↓/Клик: выбор • Space: сменить статус • a: добавить • r: правка • d: удалить • y: копия • Esc: закрыть",
	DiffAttendance:      "посещаемость",
	ReportAttSec:        "\n## Посещаемость и пропуски\n\n",
	SummaryAttLine:      "Посещаемость: пропущено %d ур. (неув: %d, болезнь: %d, уваж: %d, опозданий: %d)\n",

	ModalCalendar:             "МЕСЯЧНЫЙ КАЛЕНДАРЬ",
	CalendarHeaderFmt:         "%s %d  •  Экзаменов: %d  •  Активных ДЗ: %d  •  Перегруженных дней: %d",
	CalendarLegend:            "Легенда: E=экзамен  H=ДЗ  A=пропуск  •=фокус  !=перегрузка (>=2 экз. или >=3 задач)",
	CalendarDayHeaderFmt:      "События на %s",
	CalendarDayEmpty:          "  На эту дату экзаменов, дедлайнов, замечаний и сессий нет.",
	CalendarOverloadTag:       "⚠ ПЕРЕГРУЖЕННЫЙ ДЕНЬ",
	FooterCalendar:            "←/→/↑/↓/Клик: день • [/]: пред/след месяц • 0: сегодня • y: копировать день • Esc: закрыть",
	DashConflictsSec:          "Конфликты расписания",
	DashOverloadsSec:          "Перегруженные дни",
	ConflictLineFmt:           "%s %s: %s пересекается с %s",
	OverloadLineFmt:           "%s: %d экз. + %d ДЗ",
	ScheduleConflictBannerFmt: "  ⚠ Обнаружено конфликтов расписания (%d): %s",
	SummaryConflicts:          "Конфликты расписания:\n",
	SummaryOverloads:          "Перегруженные дни:\n",

	StatusCopied:    "Скопировано в буфер: %s",
	StatusCopyErr:   "Ошибка буфера обмена: %v",
	StatusCopyEmpty: "Нечего копировать на текущем экране",

	WeekParityLabels: [3]string{"Обе недели", "Числитель (неч.)", "Знаменатель (чет.)"},
	WeekParityShort:  [3]string{"Все", "Числ", "Знам"},
	WeekFilterFmt:    "Неделя: %s (w)",
	StatusWeekSet:    "Неделя расписания: %s",
	LblWeekParity:    "Неделя (0 = обе, 1 = числитель/неч., 2 = знаменатель/чет.):",
	PhWeekParity:     "0 (обе), 1 (числитель) или 2 (знаменатель)",
	ErrWeekParity:    "Укажите неделю: 0 (обе), 1 (числитель) или 2 (знаменатель)",

	RemarkWord:           "Замечание",
	ModalRemarks:         "ТЕКУЩИЕ ЗАМЕЧАНИЯ (!)",
	RemarksHeaderFmt:     "Период: %s • Активных: %d / Всего: %d (на средний балл не влияют)",
	RemarksEmpty:         "  ✓ За выбранный период замечаний нет.",
	RemarksDetailLabel:   "Текст выбранного замечания:",
	RemarkPopupFmt:       "[!] %s (%s): %s",
	RemarkResolvedTag:    "[закрыто]",
	StatusRemarkAdded:    "Добавлено замечание (!) по предмету «%s»",
	StatusRemarkUpdated:  "Замечание обновлено",
	StatusRemarkResolved: "Статус замечания изменен (u — отменить)",
	StatusRemarkDeleted:  "Замечание удалено (u — отменить)",
	QFilterRemarks:       "Оценки: замечания !",

	ModalImportPreview:    "ПРЕДПРОСМОТР DIFF ПЕРЕД ИМПОРТОМ",
	ImportPreviewFileFmt:  "Файл: %s  (%s)",
	ImportPreviewKindJSON: "JSON — полная замена дневника",
	ImportPreviewKindCSV:  "CSV — добавление оценок и замечаний",
	ImportPreviewNewSubj:  "Новые предметы: %s",
	ImportPreviewSkipped:  "Пропущено некорректных строк: %d",
	ImportPreviewThresh:   "Изменение порогов: %.2f/%.2f/%.2f → %.2f/%.2f/%.2f",
	ImportPreviewGrades:   "Оценок к добавлению: +%d",
	ImportPreviewRemarks:  "Замечаний (!) к добавлению: +%d",
	ImportPreviewNoNew:    "нет",
	ImportPreviewConfirm:  "Нажмите [Enter] для применения (откат по u) или [Esc] для отмены.",
	FooterImportPreview:   "Enter: применить импорт • Esc: отмена",
	StatusImportBackupErr: "Импорт отменен: не удалось создать страховочный бэкап (%v)",

	ModalSnapshots:       "АРХИВ ЧЕТВЕРТЕЙ (СНИМКИ Ч1–Ч4)",
	SnapshotsHeader:      "Заморозка закрытых четвертей: правки задним числом не сломают итоги Ч1–Ч4",
	SnapshotFrozenFmt:    "АРХИВ • Ср. %.2f • %d предм. • снимок %s",
	SnapshotLiveFmt:      "ЖИВОЙ • Ср. %.2f • %d предм. (Enter — заморозить)",
	SnapshotEmptyQuarter: "ПУСТО • оценок за эту четверть пока нет",
	StatusQuarterFrozen:  "Четверть %d заморожена в архив (u — отменить)",
	StatusQuarterUnfroz:  "Четверть %d разморожена обратно в живой расчет (u — отменить)",
	StatusQuarterNoData:  "Нельзя заморозить четверть %d: нет официальных оценок",
	FooterSnapshots:      "↑/↓: четверть • Enter: заморозить / обновить снимок • d: разморозить • Esc: закрыть",

	DashTitle:        "ОБЗОР ДНЯ • %s • %s",
	DashAvg:          "Средний балл (%s): ",
	DashGrades:       "Оценок: %d",
	DashRemarks:      "Замечаний: %d",
	DashActiveHW:     "ДЗ активно: %d",
	DashOverdue:      "Просрочено: %d",
	DashStudyMetric:  "Фокус сегодня: %s",
	DashStreakMetric: "Серия: %dд",
	DashSchedule:     "Расписание на сегодня (%s • %s)",
	DashScheduleSun:  "Расписание на сегодня (Воскресенье)",
	DashNoLessons:    "  На сегодня уроков не запланировано.",
	DashQueueSec:     "Что делать сейчас (умная очередь • F — в фокус #1)",
	DashQueueEmpty:   "  ✓ Все ДЗ выполнены, подготовка к экзаменам закрыта.",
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
	QueueTagHW:       "ДЗ",
	QueueTagExam:     "ЭКЗ",
	QueueScoreFmt:    "P%d",
	ReasonOverdue:    "просроч.",
	ReasonToday:      "сегодня",
	ReasonSoon:       "скоро",
	ReasonPriority:   "важно",
	ReasonExam:       "экзамен",
	ReasonRisk:       "риск",
	ReasonGoal:       "до цели",
	ReasonNear5:      "до «5»",
	ReasonDrift:      "дрейф↓",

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
	ColWeek:       "Нед.",
	ColRoom:       "Кабинет",
	ColTeacher:    "Преподаватель",
	ColTarget:     "Цель",
	ColNotes:      "Заметки",
	ColMinutes:    "Время",

	NoGrades:           "\n  Оценок и замечаний не найдено. Нажмите [a] для добавления или [Esc] для сброса.\n",
	NoHW:               "\n  Подходящих ДЗ нет. Нажмите [a] для добавления или [Esc] для сброса фильтров.\n",
	NoExams:            "\n  Подходящих работ нет. Нажмите [a] для добавления или [Esc] для сброса фильтров.\n",
	NoStats:            "  Нет предметов под текущие фильтры.\n",
	NoLessons:          "\n  На этот день/неделю уроков нет. Нажмите [a] (добавить) или [w] (неделя).\n",
	NoBackups:          "  Бэкапов в .ediary_backups/ пока нет. Нажмите [b], чтобы создать.",
	HWAllNote:          "  Все ДЗ (f: скрыть готовые • o: долги • !: важные • X: очистить • F: фокус • y: копия)",
	HWHiddenNote:       "  Готовые ДЗ скрыты (f: все • o: долги • !: важные • F: фокус • y: копия)",
	ExamsUpNote:        "  Предстоящие работы (f: прошедшие • o: <=7д • Space: готов • F: фокус • y: копия)",
	ExamsAllNote:       "  Все работы (f: скрыть прошедшие • o: <=7д • Space: готов • F: фокус • y: копия)",
	StatsSummaryFmt:    "Период: %s • Оценок: %d • Ср. балл: %.2f • [v] Матрица • [Z] Архив • [P] Черновики: %s",
	MatrixHeaderFmt:    "Матрица четвертей (Ч1–Ч4 и год) • Предметов: %d • Ср. год: %.2f • [Z] Архив • [P] Черновики: %s",
	MatrixFooterFmt:    "  * = замороженный архив четверти (Z — заморозить/разморозить) • Enter/c: калькулятор",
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

	QFilterOverdueHW:    "ДЗ: долги",
	QFilterPrioHW:       "ДЗ: важные !",
	QFilterRiskStats:    "Стат: риск/цель",
	QFilterExams7d:      "Экз: <=7д",
	QFilterDrafts:       "Оценки: черновики",
	StatusQFilterOn:     "Быстрый фильтр ВКЛ: %s (Esc — сбросить)",
	StatusQFilterOff:    "Быстрый фильтр ВЫКЛ: %s",
	StatusAllFiltersClr: "Сброшены поиск и все быстрые фильтры",

	ModalPalette:     "КОМАНДНАЯ ПАЛИТРА И БЫСТРЫЙ ВВОД",
	PhPalette:        "Поиск или ввод: add Физика 5 x2 @кр Тест | hw Математика +2d ! Номера | att Физика б 2",
	PaletteEmpty:     "  Подходящих команд или записей не найдено.",
	PaletteCountFmt:  "%d / %d найдено",
	PalCatNav:        "ВКЛ",
	PalCatAction:     "КОМ",
	PalCatFilter:     "ФЛТ",
	PalCatSubject:    "ПРД",
	PalCatHW:         "ДЗ",
	PalCatExam:       "ЭКЗ",
	PalCatQuick:      "ВВОД",
	PalQuickHint:     "Нажмите Enter для мгновенного добавления (откат по u)",
	QuickHintGrade:   "Формат: add <Предмет> <1–5 | !> [xВес] [@дз|урок|сам|кр|экз] [черновик] [комментарий]",
	QuickHintHW:      "Формат: hw <Предмет> [+Nд | сегодня | завтра | ГГГГ-ММ-ДД] [!] <текст задания>",
	QuickHintRem:     "Формат: rem <Предмет> <текст замечания>",
	QuickHintAtt:     "Формат: att <Предмет> <н|у|б|о> [1–10 уроков] [причина]",
	QuickHintStudy:   "Формат: study <Предмет> <1–600 минут> [заметка]",
	PalActCalc:       "Открыть калькулятор четверти (Что если)",
	PalActScenarios:  "Открыть сценарии до конца четверти",
	PalActMatrix:     "Переключить матрицу Ч1–Ч4 / график",
	PalActSnapshots:  "Открыть архив четвертей (заморозка Ч1–Ч4)",
	PalActRemarks:    "Открыть окно всех замечаний (!)",
	PalActAttendance: "Открыть учет посещаемости и пропусков",
	PalActCalendar:   "Открыть месячный календарь событий",
	PalActYank:       "Скопировать выбранную запись / расписание в буфер",
	PalActWeekCycle:  "Сменить неделю расписания (Обе / Числ / Знам)",
	PalActDrafts:     "Вкл/выкл учет черновиков оценок",
	PalActNotify:     "Вкл/выкл уведомления ОС для Pomodoro",
	PalActBackup:     "Создать быстрый бэкап базы",
	PalActBackups:    "Открыть менеджер бэкапов (восстановление)",
	PalActHistory:    "Открыть журнал Undo (предпросмотр diff)",
	PalActExport:     "Экспорт (.json / .md / .html / .csv / .ics / .zip)",
	PalActImport:     "Импорт дневника (.json) или оценок (.csv) с предпросмотром diff",
	PalActFocusTop:   "Отправить задачу №1 умной очереди в Pomodoro",
	PalActLang:       "Переключить язык интерфейса (EN ↔ RU)",
	PalActTheme:      "Сменить цветовую тему (auto / light / dark)",
	PalActClearFlt:   "Сбросить поиск и все быстрые фильтры",
	PalSubjOpenFmt:   "Открыть калькулятор по предмету %s",

	ModalHistory:       "ЖУРНАЛ UNDO — ПРЕДПРОСМОТР DIFF",
	HistoryEmpty:       "  Изменений пока нет. Добавьте, отредактируйте или удалите запись для истории.",
	HistoryHeaderFmt:   "В стеке Undo: %d • Redo: %d • Выберите шаг для просмотра diff с текущим состоянием",
	HistoryDefaultLbl:  "Изменение дневника",
	HistoryRestoredFmt: "Откат на %d шаг(ов) из журнала Undo (Ctrl+R — вернуть)",
	DiffGrades:         "оценки",
	DiffRemarks:        "замечания",
	DiffHW:             "ДЗ",
	DiffExams:          "экз.",
	DiffLessons:        "уроки",
	DiffNotes:          "заметки",
	DiffSessions:       "фокус",
	DiffSnapshots:      "архивы",
	DiffSettings:       "настройки",
	DiffEdited:         "правки полей",
	DiffNoChange:       "снимок",

	CalcTitleFmt:       "КАЛЬКУЛЯТОР И СЦЕНАРИИ: %s (%d/%d)",
	CalcModeWhatIf:     "ЧТО ЕСЛИ",
	CalcModeScenarios:  "СЦЕНАРИИ",
	CalcTabHint:        "Tab: Что если / Сценарии",
	CalcActualFmt:      "Фактический балл: %s  (сумма: %.2f, вес: %.2f, оценок: %d)  тренд: %s\n",
	CalcSimLabel:       "Симуляция «Что если»: ",
	CalcSimEmpty:       "пусто (нажмите 2/3/4/5, чтобы примерить оценки)",
	CalcForecastFmt:    "Прогноз после симуляции: %s  (%s%.2f)  тренд: %s\n",
	CalcWeightFmt:      "Вес планируемых оценок: %s  (w: пресет • W: шкала весов)\n\n",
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
	FocusTargetLabel:   "Задача: ",
	FocusTargetNone:    "Нет (f — привязать ДЗ/экзамен)",
	FocusNotifyOn:      "Уведомл.: ВКЛ",
	FocusNotifyOff:     "Уведомл.: ВЫКЛ",
	FocusTodayLabel:    "Сегодня: %s",
	FocusWeekLabel:     "За неделю: %s",
	FocusStreakLabel:   "Серия: %d дн.",
	FocusBySubjectSec:  "Время по предметам",
	FocusRecentSec:     "Последние сессии фокуса",
	FocusNoSessions:    "  Сессий пока нет. Запустите таймер [Space] или добавьте вручную [a].",
	FocusControlsNote:  "  Space: старт/пауза • ←/→: предмет • f: ДЗ/экз • p: режим • g: карта • N: уведомл. ОС",
	FocusMinShort:      "м",
	FocusHourShort:     "ч",
	HeatmapTitleFmt:    "Активность (%d нед. • %s)",
	HeatmapLess:        "Меньше",
	HeatmapMore:        "Больше",
	HeatmapSummaryFmt:  "Активных: %dд • %dн: %s • Пик: %s",
	HeatmapScaleHint:   "0 / 1–24м / 25–59м / 1–2ч / 2ч+",
	HeatmapClickHint:   "Клик по квадрату — детали за день",
	HeatmapDayEmptyFmt: "%s: 0м (сессий не было)",
	HeatmapDayInfoFmt:  "%s: %s (%d сес.) — %s",
	NotifyWorkTitle:    "ediary — Блок фокуса завершен",
	NotifyWorkBodyFmt:  "Записано %d мин по «%s». Пора на перерыв %d мин.",
	NotifyBreakTitle:   "ediary — Перерыв окончен",
	NotifyBreakBody:    "Можно запускать следующий блок Pomodoro.",
	StatusFocusStarted: "Таймер запущен (%s)",
	StatusFocusPaused:  "Таймер на паузе",
	StatusFocusReset:   "Таймер сброшен",
	StatusFocusSkipped: "Фаза переключена: %s",
	StatusFocusPreset:  "Режим таймера: %d/%d мин",
	StatusFocusLogged:  "Записано %d мин фокуса по предмету «%s»",
	StatusFocusDeleted: "Сессия фокуса удалена (u — отменить)",
	StatusFocusDone:    "Фокус завершен! Записано %d мин по «%s» — время перерыва",
	StatusBreakDone:    "Перерыв окончен! Готово к новому подходу",
	StatusFocusTarget:  "Привязка фокуса: %s",
	StatusFocusJump:    "Фокус на [%s] %s — %s (Space — старт)",
	StatusFocusNoItem:  "Нет активного ДЗ или экзамена для фокуса",
	StatusNotifyOn:     "Уведомления ОС для Pomodoro включены",
	StatusNotifyOff:    "Уведомления ОС отключены",
	StatusHeatmapAll:   "Тепловая карта: все предметы",
	StatusHeatmapSubj:  "Тепловая карта: %s",

	SettingsTitleFmt: "ПАРАМЕТРЫ ДНЕВНИКА • v%s",
	SetOwner:         "  Владелец:              %s\n",
	SetStorage:       "  Хранилище:             %s (%s)\n",
	SetTheme:         "  Тема оформления:       %s  (клавиша t для смены)\n",
	SetLanguage:      "  Язык интерфейса:       %s  (клавиша L для смены)\n",
	SetNotify:        "  Уведомления ОС:        %s  (клавиша N для переключения)\n",
	SetThresh3:       "  Порог четвертной «3»:  %.2f\n",
	SetThresh4:       "  Порог четвертной «4»:  %.2f\n",
	SetThresh5:       "  Порог четвертной «5»:  %.2f\n",
	SetUndoRedo:      "  Стек Undo / Redo:      отмен: %d  •  повторов: %d  (U — журнал)\n",
	SetSubjects:      "  Уникальных предметов:  %d\n",
	SetNotes:         "  Заметок и целей:       %d\n",
	SetSnapshots:     "  Архивов четвертей:     %d / 4  (Z — управление)\n",
	SetStudyTotals:   "  Всего времени фокуса:  %s (%d сессий)\n\n",
	SettingsHint1:    "  Нажмите [Enter] или [r] для правки; [b] быстрый бэкап; [B] менеджер бэкапов.",
	SettingsHint2:    "  Экспорт [e] — .json/.md/.html/.csv/.ics/.zip; [K] Календарь; [A] Пропуски; [M] Замечания.",

	ModalAddGrade:    "Новая оценка или замечание (!)",
	ModalEditGrade:   "Редактирование оценки / замечания",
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
	ModalExport:      "Экспорт (.json / .md / .html / .csv / .ics / .zip)",
	ModalImport:      "Импорт дневника (.json) или оценок (.csv)",
	ModalBackups:     "БЭКАПЫ — ВЫБЕРИТЕ ДЛЯ ВОССТАНОВЛЕНИЯ",
	HelpTitleFmt:     "СПРАВКА ПО УПРАВЛЕНИЮ — ediary v%s",
	HelpRows: []HelpRow{
		{":  или  Ctrl+P", "Палитра команд и быстрый ввод (add / hw / rem / att / study)"},
		{"K  (глобально)", "Месячный календарь (экзамены, ДЗ, пропуски, перегрузки)"},
		{"A  (или клик по бейджу Н)", "Посещаемость и пропуски (Space меняет Н/У/Б/О)"},
		{"M  (или клик по бейджу !)", "Окно замечаний (!) (Space — закрыть); клик по ! — текст"},
		{"y  (глобально / в окнах)", "Копировать выбранную запись, день или расписание в буфер"},
		{"Z  (в Статистике / глобально)", "Архив четвертей (заморозка / разморозка Ч1–Ч4)"},
		{"w  (в Расписании)", "Сменить неделю (Обе / Числитель / Знаменатель)"},
		{"W  (Настройки / Калькулятор)", "Сменить шкалу весов (Школьная / Вуз / Равная)"},
		{"1–8 / Tab / клик по вкладке", "Переключение вкладок (компактный режим < 80 кол.)"},
		{"↑/↓, j/k или колесо мыши", "Навигация и прокрутка списков"},
		{"[  и  ]  (или клик по бейджу)", "Фильтр четверти (Все, 1–4 четв.)"},
		{"/  и  Esc", "Поиск по предмету/тексту и сброс всех фильтров"},
		{"o  /  !  (быстрые фильтры)", "Черновики / Замечания ! / Долги ДЗ / Важные / Риск / <=7д"},
		{"a / r / d", "Добавить (! для замечания) / редактировать / удалить"},
		{"D  /  P", "Пометить черновиком [~] / вкл-выкл учет черновиков"},
		{"F  (Обзор / ДЗ / Экзамены)", "Отправить задачу №1 или выбранное ДЗ/экзамен в Pomodoro"},
		{"c / Enter / ПКМ в Статистике", "Калькулятор: Что если и Сценарии до конца четверти (Tab, +/-)"},
		{"v / g / m  (в Статистике)", "Матрица Ч1–Ч4 / охват графика / накопительный режим"},
		{"Space / f / p / g / N (Фокус)", "Старт-пауза / задача / режим / карта / уведомл. ОС"},
		{"u  /  Ctrl+R  /  U", "Undo / Redo / Журнал Undo с предпросмотром diff"},
		{"e  и  i", "Экспорт (.json/.md/.html/.csv/.ics/.zip) и Импорт с diff"},
		{"t / L / b / B / ? / q", "Тема / EN↔RU / бэкап / бэкапы / справка / выход"},
	},

	LblSubject:        "Предмет:",
	LblNewSubject:     "Новое название (обновит оценки, замечания, пропуски, ДЗ, экзамены, расписание, заметки, фокус):",
	LblGradeVal:       "Оценка (1–5 или ! для замечания):",
	LblWeight:         "Вес (0.1–10.0, если пусто — подставится по категории):",
	LblQuarter:        "Четверть (1–4):",
	LblDate:           "Дата (ГГГГ-ММ-ДД):",
	LblComment:        "Комментарий / текст замечания:",
	LblDraft:          "Черновик / прогноз (да/нет):",
	LblRemarkResolved: "Закрыто / исправлено (да/нет):",
	LblTask:           "Описание задания:",
	LblDueDate:        "Дедлайн (ГГГГ-ММ-ДД):",
	LblPriority:       "Важное (да/нет):",
	LblExamTitle:      "Название / тема:",
	LblExamKind:       "Тип (Контрольная / Экзамен / Зачет):",
	LblRoom:           "Кабинет:",
	LblExamNotes:      "Заметки к подготовке:",
	LblStartTime:      "Время начала (ЧЧ:ММ):",
	LblTeacher:        "Преподаватель (необязательно):",
	LblTargetGrade:    "Личная цель в четверти (3, 4, 5 или пусто):",
	LblNotes:          "Заметки (оставьте все поля пустыми для удаления):",
	LblStudyMin:       "Длительность в минутах (1–600):",
	LblOwner:          "Владелец:",
	LblThresh3:        "Порог на «3» (например, 2.50):",
	LblThresh4:        "Порог на «4» (например, 3.50):",
	LblThresh5:        "Порог на «5» (например, 4.50):",
	LblFilterQuery:    "Запрос (пустая строка — сброс):",
	LblExportFile:     "Имя файла (.json, .md, .html, .csv, .ics или .zip):",
	LblImportFile:     "Путь к файлу (.json или .csv — сначала покажет diff):",

	PhSubject:        "Например: Математика",
	PhGrade:          "1–5 или !",
	PhWeight:         "0.5, 1, 1.5, 2 или 3 (пусто = авто)",
	PhQuarter:        "1, 2, 3 или 4",
	PhDate:           "ГГГГ-ММ-ДД",
	PhComment:        "Комментарий или текст замечания",
	PhDraft:          "нет (в журнал) / да (черновик)",
	PhRemarkResolved: "нет (активно) / да (закрыто)",
	PhTask:           "Описание задания",
	PhYesNo:          "да / нет",
	PhExamTitle:      "Тема или название работы",
	PhExamKind:       "Контрольная / Экзамен / Зачет",
	PhRoom:           "Например: 304",
	PhExamNotes:      "Темы для повторения (необязательно)",
	PhStartTime:      "ЧЧ:ММ (например, 08:30)",
	PhTeacher:        "Имя преподавателя",
	PhTargetGrade:    "3, 4, 5 или пусто",
	PhNotes:          "Учебник, критерии оценок, полезные ссылки",
	PhStudyMin:       "Например: 25",
	PhOwner:          "Имя владельца дневника",
	PhFilter:         "Название предмета или слово (пусто — сброс)",
	PhExport:         "~/report.html / report.md / bundle.zip",
	PhImport:         "Путь к .json или .csv файлу (поддерживает ~/...)",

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
	StatusGradeUpdated:  "Запись обновлена",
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
	StatusCSVImported:   "Импортировано оценок/замечаний из CSV: %d (u — отменить)",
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
	ErrGradeRange:    "Оценка должна быть от 1 до 5 или ! (замечание)",
	ErrRemarkText:    "Введите текст замечания в поле комментария",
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

	FooterDefault:       ":/Ctrl+P: палитра • K: календарь • A: пропуски • M: замечания • F: фокус #1 • y: копия • ?: справка",
	FooterGrades:        "a/r/d: правка • M: замечания • A: пропуски • !: фильтр • D: черновик • y: копия • :: палитра",
	FooterHW:            "Space: готово • o: долги • !: важные • F: фокус • y: копия • f: скрыть • K: календарь",
	FooterExams:         "a/r/d: правка • o: <=7д • F: фокус • Space: готов • y: копия • K: календарь • :: палитра",
	FooterStats:         "v: матрица Ч1-Ч4 • Z: архив • o: риск • P: черновики • Enter/c: калькулятор • g/m: график • y: копия",
	FooterFocus:         "Space: старт/пауза • ←/→: предмет • f: задача • p: режим • g: карта • Клик: день • N: уведомл.",
	FooterSchedule:      "←/→/Клик: день • w: неделя (Обе/Числ/Знам) • 0: сегодня • y: копия дня • a/r/d • e: .ics • K: календарь",
	FooterSettings:      "Enter/r: правка • W: веса • N: уведомл. • K: календарь • A: пропуски • Z: архив • L: EN/RU",
	FooterCalc:          "Tab: сценарии • ←/→: предмет • 2-5: симуляция • w: вес • W: шкала • A: применить • Esc: закрыть",
	FooterCalcScenarios: "Tab: Что если • ←/→: предмет • -/+: осталось работ • w: вес • W: шкала • Esc: закрыть",
	FooterBackups:       "↑/↓: выбор бэкапа • Enter: восстановить • b: создать новый • Esc: закрыть",
	FooterPalette:       "Поиск или ввод (add/hw/rem/att/study) • ↑/↓/Клик: выбор • Enter: выполнить • Esc: закрыть",
	FooterHistory:       "↑/↓/Клик: просмотр diff • Enter: откатить к выбранному шагу • Ctrl+R: redo • Esc: закрыть",
	FooterRemarks:       "↑/↓/Клик: выбор • Space: закрыть [✓] • a: добавить (!) • r: правка • d: удалить • y: копия • Esc: закрыть",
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
	ReportFormulaAvg:    "- **Взвешенный средний балл:** `avg = sum(оценка_i * вес_i) / sum(вес_i)` (замечания `!` и пропуски хранятся отдельно и на балл не влияют)\n",
	ReportFormulaRound:  "- **Округление четверти:** `5` при `avg >= %.2f`, `4` при `avg >= %.2f`, `3` при `avg >= %.2f`, иначе `2`\n",
	ReportFormulaNeeded: "- **Минимум оценок `n` достоинством `g` (вес `w`) до порога `T`:** `n = ceil((T * W - S) / (w * (g - T)))`, где `S = sum(оценка_i * вес_i)`, `W = sum(вес_i)`\n",
	ReportGradesSec:     "\n## Оценки\n\n",
	ReportRemarksSec:    "\n## Замечания (!)\n\n",
	ReportExamsSec:      "\n## Предстоящие контрольные и экзамены\n\n",
	ReportNotesSec:      "\n## Заметки и цели по предметам\n\n",
	ReportStudySec:      "\n## Статистика фокуса\n\n",
	ReportLinkedSec:     "\n### Время фокуса по привязанным ДЗ и экзаменам\n\n",
	ReportReached:       "есть",
	SummaryHeaderFmt:    "Электронный дневник — %s (%s)\n",
	SummaryMetrics:      "Общий средний балл: %.2f (оценок: %d, активных замечаний: %d) | Активных ДЗ: %d (просрочено: %d)\n",
	SummaryStudyLine:    "Фокус сегодня: %s | За неделю: %s | Серия: %d дн.\n\n",
	SummaryQueue:        "Что делать сейчас (умная очередь):\n",
	SummaryLessons:      "Уроки сегодня (%s • %s):\n",
	SummaryStats:        "Средний балл по предметам:\n",
	ICSHWPrefix:         "ДЗ",
	ICSReminderDesc:     "Напоминание из ediary",
}
