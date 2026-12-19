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

// Catalog holds all localized UI, CLI, and report strings for v4.0.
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
	PeriodLabelWord    string
	AcademicYearWord   string
	GeneratedLabel     string

	// Flexible academic periods & multi-year archive
	AllQuarters          string
	AllTrimesters        string
	AllSemesters         string
	QuarterFmt           string
	TrimesterFmt         string
	SemesterFmt          string
	QuarterShortFmt      string
	TrimesterShortFmt    string
	SemesterShortFmt     string
	PeriodModeQuarters   string
	PeriodModeTrimesters string
	PeriodModeSemesters  string
	ModalYears           string
	YearsHeaderFmt       string
	ModalAddYear         string
	LblNewYear           string
	PhNewYear            string
	ErrYearFormat        string
	YearRowMetaFmt       string
	StatusYearSwitched   string
	StatusYearAdded      string
	StatusPeriodModeSet  string
	FooterYears          string

	// Grading scales
	Scale5Label        string
	Scale10Label       string
	Scale12Label       string
	Scale100Label      string
	ScaleGPA4Label     string
	StatusScaleChanged string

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

	// Bell schedule & live lesson timer
	ModalBells             string
	ModalAddBell           string
	ModalEditBell          string
	BellsHeaderFmt         string
	BellsEmpty             string
	ColBellNum             string
	ColBellRange           string
	LblBellNum             string
	LblBellStart           string
	LblBellEnd             string
	PhBellNum              string
	PhBellEnd              string
	ErrBellNum             string
	ErrBellOrder           string
	StatusBellSaved        string
	StatusBellDeleted      string
	StatusBellsReset       string
	FooterBells            string
	LiveInClassHeaderFmt   string // subject, min left
	LiveBreakHeaderFmt     string // min left, next subject
	LiveUpcomingHeaderFmt  string // min left, next subject
	LiveInClassDashFmt     string // subject, end time, min left
	LiveInClassNextSuffix  string // next subject, start time
	LiveBreakDashFmt       string // min left, next subject, start time
	LiveUpcomingDashFmt    string // min left, next subject, start time
	LiveBadgeTitleClassFmt string // subject, min left
	LiveBadgeTitleBreakFmt string // min left

	// Homework subtasks & recurrence
	ModalSubtasks        string
	ModalAddSubtask      string
	SubtasksHeaderFmt    string
	SubtasksEmpty        string
	LblSubtaskTitle      string
	PhSubtaskTitle       string
	ErrSubtaskEmpty      string
	StatusSubtaskAdded   string
	StatusSubtaskToggled string
	StatusSubtaskDeleted string
	FooterSubtasks       string
	LblRecurrence        string
	PhRecurrence         string
	ErrRecurrence        string
	RecNone              string
	RecWeekly            string
	RecBiweekly          string
	RecWeekdays          string
	RecShortWeekly       string
	RecShortBiweekly     string
	RecShortWeekdays     string
	StatusHWSpawnedFmt   string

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
	WeekParityLabels [3]string
	WeekParityShort  [3]string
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

	// Import Diff Preview & CSV portals/deduplication
	ModalImportPreview    string
	ImportPreviewFileFmt  string
	ImportPreviewKindJSON string
	ImportPreviewKindCSV  string
	ImportPreviewPortal   string
	ImportPreviewDupsFmt  string
	ImportPreviewSkipOn   string
	ImportPreviewSkipOff  string
	ImportPreviewNewSubj  string
	ImportPreviewSkipped  string
	ImportPreviewThresh   string
	ImportPreviewGrades   string
	ImportPreviewRemarks  string
	ImportPreviewNoNew    string
	ImportPreviewConfirm  string
	FooterImportPreview   string
	FooterImportCSV       string
	StatusImportBackupErr string
	StatusCSVImportDups   string
	PortalEdiary          string
	PortalDnevnikRu       string
	PortalMesh            string
	PortalEljur           string
	PortalNetCity         string
	PortalGoogleSheets    string
	PortalGeneric         string

	// Period Snapshots (Archive)
	ModalSnapshots      string
	SnapshotsHeader     string
	SnapshotFrozenFmt   string
	SnapshotLiveFmt     string
	SnapshotEmptyPeriod string
	StatusPeriodFrozen  string
	StatusPeriodUnfroz  string
	StatusPeriodNoData  string
	FooterSnapshots     string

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
	ToTargetFmt      string // target mark label, count, incoming mark label
	GoalMetTag       string // target mark label
	GoalMissFmt      string // target mark label, count, incoming mark label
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
	ReasonNearTop    string
	ReasonDrift      string

	// Table headers
	ColDate       string
	ColPeriod     string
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

	// Empty states, filter notes, analytics & period matrix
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
	PalActYears      string
	PalActBells      string
	PalActScale      string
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
	DiffBells          string
	DiffNotes          string
	DiffSessions       string
	DiffSnapshots      string
	DiffYears          string
	DiffSettings       string
	DiffEdited         string
	DiffNoChange       string

	// Calculator, What-If simulator & end-of-period scenarios
	CalcTitleFmt       string
	CalcModeWhatIf     string
	CalcModeScenarios  string
	CalcTabHint        string
	CalcActualFmt      string
	CalcSimLabel       string
	CalcSimEmpty       string
	CalcSimHintFmt     string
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
	HeatmapTitleFmt    string
	HeatmapLess        string
	HeatmapMore        string
	HeatmapSummaryFmt  string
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
	SetActiveYear    string
	SetPeriodMode    string
	SetGradingScale  string
	SetTheme         string
	SetLanguage      string
	SetLessonDur     string
	SetNotify        string
	SetThreshFmt     string
	SetUndoRedo      string
	SetSubjects      string
	SetNotes         string
	SetSnapshots     string
	SetStudyTotals   string
	SettingsHint1    string
	SettingsHint2    string

	// Onboarding Wizard & DB Recovery
	WizTitle            string
	WizStep1Prompt      string
	WizOptDemo          string
	WizOptDemoDesc      string
	WizOptClean         string
	WizOptCleanDesc     string
	WizStep1Footer      string
	WizStep2Title       string
	WizLblPeriodMode    string
	WizLblGradingScale  string
	WizLblWeightProfile string
	WizLblLanguage      string
	WizStep2Footer      string
	WizStep3Title       string
	WizLblOwner         string
	WizSummaryFmt       string
	WizStep3Footer      string
	RecTitle            string
	RecErrorFmt         string
	RecBackupsHeader    string
	RecNoBackups        string
	RecStatusOK         string
	RecStatusBad        string
	RecRestoredNote     string
	RecFooter           string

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
	LblGradeValFmt    string // scale range hint
	LblWeight         string
	LblPeriodFmt      string // 1..max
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
	LblTargetGradeFmt string // minGoal..max
	LblNotes          string
	LblStudyMin       string
	LblOwner          string
	LblLessonDur      string
	LblThreshFmt      string // tier target label
	LblFilterQuery    string
	LblExportFile     string
	LblImportFile     string

	// Placeholders
	PhSubject        string
	PhGradeFmt       string
	PhWeight         string
	PhPeriodFmt      string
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
	PhTargetGradeFmt string
	PhNotes          string
	PhStudyMin       string
	PhOwner          string
	PhLessonDur      string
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
	ErrGradeRangeFmt string
	ErrRemarkText    string
	ErrTargetRange   string
	ErrWeightRange   string
	ErrPeriodRange   string
	ErrMinutesRange  string
	ErrLessonDur     string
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
	ReportScaleLabel    string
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

// PeriodLabel returns a localized period description matching the active period mode.
func (c Catalog) PeriodLabel(period int, mode string) string {
	switch mode {
	case "trimesters":
		if period <= 0 {
			return c.AllTrimesters
		}
		return fmt.Sprintf(c.TrimesterFmt, period)
	case "semesters":
		if period <= 0 {
			return c.AllSemesters
		}
		return fmt.Sprintf(c.SemesterFmt, period)
	default:
		if period <= 0 {
			return c.AllQuarters
		}
		return fmt.Sprintf(c.QuarterFmt, period)
	}
}

// PeriodShort returns a compact localized badge (e.g. Q1 / T1 / S1 or Ч1 / Т1 / С1).
func (c Catalog) PeriodShort(period int, mode string) string {
	switch mode {
	case "trimesters":
		return fmt.Sprintf(c.TrimesterShortFmt, period)
	case "semesters":
		return fmt.Sprintf(c.SemesterShortFmt, period)
	default:
		return fmt.Sprintf(c.QuarterShortFmt, period)
	}
}

// PeriodModeLabel returns the localized display name for an academic period mode.
func (c Catalog) PeriodModeLabel(mode string) string {
	switch mode {
	case "trimesters":
		return c.PeriodModeTrimesters
	case "semesters":
		return c.PeriodModeSemesters
	default:
		return c.PeriodModeQuarters
	}
}

// GradingScaleLabel returns the localized display name for a grading scale.
func (c Catalog) GradingScaleLabel(scale string) string {
	switch scale {
	case "10":
		return c.Scale10Label
	case "12":
		return c.Scale12Label
	case "100":
		return c.Scale100Label
	case "gpa4":
		return c.ScaleGPA4Label
	default:
		return c.Scale5Label
	}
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

// RecurrenceLabel returns the localized full name of a homework recurrence mode.
func (c Catalog) RecurrenceLabel(rec string) string {
	switch rec {
	case "weekly":
		return c.RecWeekly
	case "biweekly":
		return c.RecBiweekly
	case "weekdays":
		return c.RecWeekdays
	default:
		return c.RecNone
	}
}

// RecurrenceShort returns the compact homework table badge (e.g. "↻1w", "↻2w", "↻5d").
func (c Catalog) RecurrenceShort(rec string) string {
	switch rec {
	case "weekly":
		return c.RecShortWeekly
	case "biweekly":
		return c.RecShortBiweekly
	case "weekdays":
		return c.RecShortWeekdays
	default:
		return ""
	}
}

// PortalProfileLabel returns the localized name of an auto-detected CSV portal profile.
func (c Catalog) PortalProfileLabel(profile string) string {
	switch profile {
	case "ediary":
		return c.PortalEdiary
	case "dnevnik_ru":
		return c.PortalDnevnikRu
	case "mesh":
		return c.PortalMesh
	case "eljur":
		return c.PortalEljur
	case "netcity":
		return c.PortalNetCity
	case "google_sheets":
		return c.PortalGoogleSheets
	default:
		return c.PortalGeneric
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
	case "near_top":
		return c.ReasonNearTop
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
