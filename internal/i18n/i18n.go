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

// PeriodTerms groups localized naming for one academic period mode.
type PeriodTerms struct {
	All       string
	FullFmt   string
	ShortFmt  string
	ModeLabel string
}

type NavStrings struct {
	AppTitle           string
	AvgBadge           string
	FilterBadge        string
	DraftsBadgeFmt     string
	RemarksBadgeFmt    string
	AttendanceBadgeFmt string
	ArchiveYearBadge   string
	Tabs               [8]string
	ShortTabs          [8]string
	Weekdays           [6]string
	ShortWeekdays      [6]string
	CalWeekdays        [7]string
	ShortMonths        [12]string
	FullMonths         [12]string
	SortLabels         [4]string
	SortPrefix         string
	DayPrefix          string
	ShowingRange       string
	DefaultKind        string
	YesWord            string
	NoWord             string
	PeriodWord         string
	YearWord           string
	GeneratedLabel     string
}

type PeriodStrings struct {
	Quarters             PeriodTerms
	Trimesters           PeriodTerms
	Semesters            PeriodTerms
	ModalYears           string
	YearsHeaderFmt       string
	ModalAddYear         string
	ModalRenameYear      string
	LblNewYear           string
	PhNewYear            string
	ErrYearFormat        string
	ErrYearRenameDup     string
	ErrYearDeleteLast    string
	YearRowMetaFmt       string
	PrimaryTag           string
	FrozenBadge          string
	StatusYearSwitched   string
	StatusYearAdded      string
	StatusYearRenamed    string
	StatusYearDeleted    string
	StatusPrimaryYearSet string
	StatusPeriodModeSet  string
	FooterYears          string
	ModalSnapshots       string
	SnapshotsHeader      string
	SnapshotFrozenFmt    string
	SnapshotLiveFmt      string
	SnapshotEmptyPeriod  string
	StatusPeriodFrozen   string
	StatusPeriodUnfroz   string
	StatusPeriodNoData   string
	FooterSnapshots      string
}

type ScaleStrings struct {
	Scale5             string
	Scale10            string
	Scale12            string
	Scale100           string
	ScaleGPA4          string
	StatusScaleChanged string
	WeightProfSchool   string
	WeightProfUni      string
	WeightProfFlat     string
	StatusWeightProf   string
}

type GradeStrings struct {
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
	RemarkWord          string
	ModalRemarks        string
	ModalAddRemark      string
	ModalEditRemark     string
	RemarksHeaderFmt    string
	RemarksEmpty        string
	RemarksDetailLabel  string
	RemarkPopupFmt      string
	RemarkResolvedTag   string
	StatusRemarkAdded   string
	StatusRemarkUpdated string
	StatusRemarkRes     string
	StatusRemarkDeleted string
	QFilterRemarks      string
	StatusSubjFilterOn  string
	StatusAdded         string
	StatusUpdated       string
	StatusDeleted       string
	StatusDraftToggled  string
	StatusDraftsOn      string
	StatusDraftsOff     string
}

type AttendanceStrings struct {
	Modal         string
	ModalAdd      string
	ModalEdit     string
	HeaderFmt     string
	Empty         string
	WarnFmt       string
	Absent        string
	Excused       string
	Sick          string
	Late          string
	ShortAbsent   string
	ShortExcused  string
	ShortSick     string
	ShortLate     string
	ColLessons    string
	ColReason     string
	LblKind       string
	LblLessons    string
	LblReason     string
	PhKind        string
	PhLessons     string
	PhReason      string
	StatusAdded   string
	StatusUpdated string
	StatusCycled  string
	StatusDeleted string
	ErrLessons    string
	ErrKind       string
	Footer        string
}

type BellStrings struct {
	Modal               string
	ModalAdd            string
	ModalEdit           string
	HeaderFmt           string
	Empty               string
	ColNum              string
	LblNum              string
	LblStart            string
	LblEnd              string
	PhNum               string
	PhEnd               string
	ErrNum              string
	ErrOrder            string
	StatusSaved         string
	StatusDeleted       string
	StatusReset         string
	Footer              string
	InClassHeaderFmt    string
	InClassHeaderNumFmt string
	BreakHeaderFmt      string
	UpcomingHeaderFmt   string
	InClassDashFmt      string
	InClassDashNumFmt   string
	InClassNextSuffix   string
	BreakDashFmt        string
	UpcomingDashFmt     string
	LessonNumShortFmt   string
	TitleBadgeClassFmt  string
	TitleBadgeBreakFmt  string
}

type HomeworkStrings struct {
	ModalSubtasks        string
	ModalAddSubtask      string
	ModalEditSubtask     string
	SubtasksHeaderFmt    string
	SubtasksEmpty        string
	LblSubtaskTitle      string
	PhSubtaskTitle       string
	ErrSubtaskEmpty      string
	StatusSubtaskAdded   string
	StatusSubtaskUpdated string
	StatusSubtaskMoved   string
	StatusSubtaskToggled string
	StatusSubtaskDeleted string
	FooterSubtasks       string
	LblRecurrence        string
	PhRecurrence         string
	ErrRecurrence        string
	RecShortWeekly       string
	RecShortBiweekly     string
	RecShortWeekdays     string
	StatusSpawnedFmt     string
	AllNote              string
	HiddenNote           string
	StatusAdded          string
	StatusUpdated        string
	StatusDeleted        string
	StatusToggled        string
	StatusPrioToggled    string
	StatusHidden         string
	StatusShown          string
	StatusCleared        string
	StatusNoneClear      string
}

type CalendarStrings struct {
	Modal             string
	HeaderFmt         string
	Legend            string
	DayHeaderFmt      string
	DayEmpty          string
	OverloadTag       string
	Footer            string
	DashConflictsSec  string
	DashOverloadsSec  string
	ConflictLineFmt   string
	OverloadLineFmt   string
	ConflictBannerFmt string
	SummaryConflicts  string
	SummaryOverloads  string
}

type ScheduleStrings struct {
	WeekParityLabels   [3]string
	WeekParityShort    [3]string
	WeekFilterFmt      string
	StatusWeekSet      string
	StatusParityCycled string
	ModalCopyDay       string
	LblTargetDay       string
	PhTargetDay        string
	ErrTargetDay       string
	StatusDayCopied    string
	StatusDayCopyNone  string
	GapsBannerFmt      string
	GapItemFmt         string
	LblWeekParity      string
	PhWeekParity       string
	ErrWeekParity      string
	StatusAdded        string
	StatusUpdated      string
	StatusDeleted      string
	StatusTodayJump    string
}

type DashStrings struct {
	Title              string
	ArchiveNote        string
	FrozenPeriodNote   string
	InteractiveHint    string
	Avg                string
	CreditGPAFmt       string
	Grades             string
	Remarks            string
	ActiveHW           string
	Overdue            string
	StudyMetric        string
	StreakMetric       string
	FocusGoalDailyFmt  string
	FocusGoalWeeklyFmt string
	Schedule           string
	ScheduleSun        string
	NoLessons          string
	QueueSec           string
	QueueEmpty         string
	Exams              string
	NoExams            string
	Focus              string
	AllSafe            string
	DriftSec           string
	NoDrift            string
	Distribution       string
	NoGradesYet        string
	RoomShort          string
	ToTargetFmt        string
	GoalMetTag         string
	GoalMissFmt        string
	QueueTagHW         string
	QueueTagExam       string
	QueueScoreFmt      string
	ReasonOverdue      string
	ReasonToday        string
	ReasonSoon         string
	ReasonPriority     string
	ReasonExam         string
	ReasonRisk         string
	ReasonGoal         string
	ReasonNearTop      string
	ReasonDrift        string
}

type ColStrings struct {
	Date       string
	Period     string
	Subject    string
	Grade      string
	Weight     string
	Draft      string
	Comment    string
	Status     string
	Due        string
	Task       string
	Ready      string
	Left       string
	Type       string
	TitleNotes string
	Avg        string
	Final      string
	YearAvg    string
	Annual     string
	ToFmt      string
	Drift      string
	Trend      string
	Progress   string
	Num        string
	Time       string
	Week       string
	Room       string
	Teacher    string
	Target     string
	Credits    string
	Notes      string
	Minutes    string
}

type StatsStrings struct {
	NoGrades            string
	NoHW                string
	NoExams             string
	NoStats             string
	NoLessons           string
	NoBackups           string
	ExamsUpNote         string
	ExamsAllNote        string
	SummaryFmt          string
	MatrixHeaderFmt     string
	MatrixFooterFmt     string
	SubjectNoteLine     string
	NoSubjectNote       string
	DriftAlertLineFmt   string
	AnomalyTagFmt       string
	WeightProfileFmt    string
	StatusMatrix        string
	StatusTargets       string
	QFilterOverdueHW    string
	QFilterPrioHW       string
	QFilterRiskStats    string
	QFilterExams7d      string
	QFilterDrafts       string
	StatusQFilterOn     string
	StatusQFilterOff    string
	StatusAllFiltersClr string
	ChartTitleFmt       string
	ChartAllSubj        string
	ChartModeCum        string
	ChartModeWeek       string
	ChartEmpty          string
	ChartHint           string
	StatusChartAll      string
	StatusChartSubj     string
	StatusChartCum      string
	StatusChartWeek     string
}

type SubjectCardStrings struct {
	ModalFmt        string
	CreditsBadgeFmt string
	NoGrades        string
	SecGrades       string
	SecRemarks      string
	SecAttendance   string
	SecHomework     string
	SecExams        string
	SecFocus        string
	AttSummaryFmt   string
	FocusTotalFmt   string
	EmptyNone       string
	Footer          string
}

type PlannerStrings struct {
	Modal          string
	ModeOverall    string
	ModeCredit     string
	HeaderFmt      string
	AlreadyMet     string
	GreedyPlanFmt  string
	UnreachableFmt string
	ColImpact      string
	ColSolo        string
	SoloNeedFmt    string
	NoCreditsNote  string
	NoData         string
	Footer         string
}

type BulkStrings struct {
	BannerFmt          string
	HintGrades         string
	HintHW             string
	HintExams          string
	ModalMovePeriod    string
	StatusDeleted      string
	StatusDraftToggled string
	StatusMovedPeriod  string
	StatusHWCompleted  string
	StatusExamsReady   string
	StatusSelectedAll  string
	StatusCleared      string
	StatusNoChange     string
}

type CalcStrings struct {
	TitleFmt          string
	ModeWhatIf        string
	ModeScenarios     string
	TabHint           string
	ActualFmt         string
	SimLabel          string
	SimEmpty          string
	SimHintFmt        string
	ForecastFmt       string
	WeightFmt         string
	GoalFmt           string
	Reached           string
	ReachedTag        string
	MarginZero        string
	MarginAllow       string
	Unreachable       string
	NeedFmt           string
	NeedItemFmt       string
	OrWord            string
	ScenHeaderFmt     string
	ScenUnreachFmt    string
	ScenAlreadyNote   string
	ScenNoMixes       string
	StatusApplied     string
	StatusEmpty       string
	StatusNoData      string
	StatusFrozenApply string
}

type FocusStrings struct {
	Title                 string
	PhaseWork             string
	PhaseBreak            string
	StateRunning          string
	StatePaused           string
	StateIdle             string
	SubjectLabel          string
	GeneralSubj           string
	TargetLabel           string
	TargetNone            string
	NotifyOn              string
	NotifyOff             string
	TodayLabel            string
	WeekLabel             string
	StreakLabel           string
	GoalDailyFmt          string
	GoalWeeklyFmt         string
	BySubjectSec          string
	RecentSec             string
	NoSessions            string
	ControlsNote          string
	MinShort              string
	HourShort             string
	HeatmapTitle          string
	HeatmapLess           string
	HeatmapMore           string
	HeatmapSum            string
	HeatmapScale          string
	HeatmapClick          string
	HeatmapEmpty          string
	HeatmapInfo           string
	NotifyWorkT           string
	NotifyWorkB           string
	NotifyBreakT          string
	NotifyBreakB          string
	StatusStart           string
	StatusPause           string
	StatusReset           string
	StatusSkip            string
	StatusPreset          string
	StatusLogged          string
	StatusUpdated         string
	StatusDeleted         string
	StatusDone            string
	StatusBrkDone         string
	StatusRestored        string
	StatusFinishedOffline string
	StatusTarget          string
	StatusJump            string
	StatusNoItem          string
	StatusNotifOn         string
	StatusNotifOf         string
	StatusHmAll           string
	StatusHmSubj          string
}

type PaletteStrings struct {
	Modal          string
	Ph             string
	Empty          string
	CountFmt       string
	CatNav         string
	CatAction      string
	CatFilter      string
	CatSubject     string
	CatHW          string
	CatExam        string
	CatQuick       string
	QuickHint      string
	HintGrade      string
	HintHW         string
	HintRem        string
	HintAtt        string
	HintStudy      string
	HintExam       string
	HintLesson     string
	ActSubjectCard string
	ActGPAPlanner  string
	ActCalc        string
	ActScenarios   string
	ActMatrix      string
	ActSnapshots   string
	ActYears       string
	ActBells       string
	ActCopyDay     string
	ActScale       string
	ActWeightProf  string
	ActRemarks     string
	ActAttendance  string
	ActCalendar    string
	ActYank        string
	ActWeekCycle   string
	ActDrafts      string
	ActNotify      string
	ActBackup      string
	ActBackups     string
	ActHistory     string
	ActExport      string
	ActImport      string
	ActFocusTop    string
	ActLang        string
	ActTheme       string
	ActClearFlt    string
	SubjOpenFmt    string
}

type HistoryStrings struct {
	Modal       string
	Empty       string
	HeaderFmt   string
	DefaultLbl  string
	RestoredFmt string
	DiffGrades  string
	DiffRemarks string
	DiffAtt     string
	DiffHW      string
	DiffExams   string
	DiffLessons string
	DiffBells   string
	DiffNotes   string
	DiffSess    string
	DiffSnaps   string
	DiffYears   string
	DiffSet     string
	DiffEdited  string
	DiffNoChg   string
}

type ImportStrings struct {
	ModalPreview    string
	FileFmt         string
	KindJSON        string
	KindCSV         string
	KindICS         string
	Portal          string
	EncodingFmt     string
	DupsFmt         string
	SkipOn          string
	SkipOff         string
	NewSubj         string
	Skipped         string
	Thresh          string
	Grades          string
	Remarks         string
	ICSLessonsFmt   string
	ICSBellsFmt     string
	ICSExamsFmt     string
	ICSHWFmt        string
	NoNew           string
	Confirm         string
	FooterPreview   string
	FooterCSV       string
	StatusBackupErr string
	StatusImported  string
	StatusCSVFmt    string
	StatusCSVNoNew  string
	StatusICSFmt    string
	StatusICSNone   string
	PortalEdiary    string
	PortalDnevnikRu string
	PortalMesh      string
	PortalEljur     string
	PortalNetCity   string
	PortalSheets    string
	PortalGeneric   string
}

type SettingsStrings struct {
	TitleFmt      string
	Owner         string
	Storage       string
	ConfigPath    string
	ConfigLoaded  string
	ConfigDefault string
	ConfigWarning string
	ActiveYear    string
	PeriodMode    string
	PeriodWeights string
	GradingScale  string
	Theme         string
	Language      string
	WeightProfile string
	LessonDur     string
	FocusGoals    string
	Notify        string
	ThreshFmt     string
	UndoRedo      string
	Subjects      string
	Notes         string
	Snapshots     string
	StudyTotals   string
	Hint1         string
	Hint2         string
	StatusSaved   string
}

type StartupStrings struct {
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
}

type FormStrings struct {
	ModalAddGrade      string
	ModalEditGrade     string
	ModalAddHW         string
	ModalEditHW        string
	ModalAddExam       string
	ModalEditExam      string
	ModalAddLesson     string
	ModalEditLesson    string
	ModalSubjectNote   string
	ModalRenameSubj    string
	ModalLogStudy      string
	ModalEditStudy     string
	ModalSettings      string
	ModalFilter        string
	ModalExport        string
	ModalImport        string
	ModalBackups       string
	HelpTitleFmt       string
	HelpRows           []HelpRow
	LblSubject         string
	LblNewSubject      string
	LblGradeValFmt     string
	LblWeight          string
	LblPeriodFmt       string
	LblDate            string
	LblComment         string
	LblRemarkText      string
	LblDraft           string
	LblRemarkResolved  string
	LblTask            string
	LblDueDate         string
	LblPriority        string
	LblExamTitle       string
	LblExamKind        string
	LblRoom            string
	LblExamNotes       string
	LblStartTime       string
	LblTeacher         string
	LblTargetGradeFmt  string
	LblCredits         string
	LblNotes           string
	LblStudyMin        string
	LblOwner           string
	LblLessonDur       string
	LblThreshFmt       string
	LblPeriodWeights   string
	LblFocusDailyGoal  string
	LblFocusWeeklyGoal string
	LblFilterQuery     string
	LblExportFile      string
	LblImportFile      string
	PhSubject          string
	PhGradeFmt         string
	PhWeight           string
	PhPeriodFmt        string
	PhDate             string
	PhComment          string
	PhRemarkText       string
	PhDraft            string
	PhRemarkResolved   string
	PhTask             string
	PhYesNo            string
	PhExamTitle        string
	PhExamKind         string
	PhRoom             string
	PhExamNotes        string
	PhStartTime        string
	PhTeacher          string
	PhTargetGradeFmt   string
	PhCredits          string
	PhNotes            string
	PhStudyMin         string
	PhOwner            string
	PhLessonDur        string
	PhPeriodWeights    string
	PhFocusDailyGoal   string
	PhFocusWeeklyGoal  string
	PhFilter           string
	PhExport           string
	PhImport           string
}

type StatusStrings struct {
	Loaded           string
	Canceled         string
	FilterCleared    string
	FilterSet        string
	PeriodSet        string
	SortSet          string
	ThemeSet         string
	LangSet          string
	UndoOK           string
	UndoEmpty        string
	RedoOK           string
	RedoEmpty        string
	SaveErr          string
	ExamAdded        string
	ExamUpdated      string
	ExamDeleted      string
	ExamToggled      string
	ExamsUpOnly      string
	ExamsAll         string
	NoteSaved        string
	NoteDeleted      string
	NoteUnchanged    string
	SubjRenamed      string
	SubjRenameNone   string
	Exported         string
	ExportErr        string
	ImportErr        string
	BackupOK         string
	BackupErr        string
	Restored         string
	RestoreErr       string
	RestoreBackupErr string
	Copied           string
	CopyEmpty        string
	SyncedExternal   string
}

type ErrorStrings struct {
	SubjectEmpty    string
	SameSubject     string
	GradeRangeFmt   string
	CategoryInvalid string
	RemarkText      string
	TargetRange     string
	CreditsRange    string
	WeightRange     string
	PeriodRange     string
	PeriodWeights   string
	MinutesRange    string
	LessonDur       string
	FocusGoalRange  string
	DateFormat      string
	TimeFormat      string
	HWFields        string
	ExamFields      string
	OwnerEmpty      string
	ThreshOrder     string
	NoSubjectPick   string
	RecordNotFound  string
}

type FooterStrings struct {
	Default       string
	Grades        string
	HW            string
	Exams         string
	Stats         string
	Focus         string
	Schedule      string
	Settings      string
	Calc          string
	CalcScenarios string
	Backups       string
	Palette       string
	History       string
	Remarks       string
	Help          string
	Modal         string
}

type ReportStrings struct {
	TitleFmt           string
	OverallAvg         string
	CreditGPALabel     string
	PeriodWeightsLabel string
	Thresholds         string
	ScaleLabel         string
	DraftsMode         string
	DraftsIncl         string
	DraftsExcl         string
	StatsSec           string
	CatSec             string
	ShareCol           string
	AnnualSec          string
	DriftSec           string
	FormulaSec         string
	FormulaIntro       string
	FormulaAvg         string
	FormulaRound       string
	FormulaNeeded      string
	GradesSec          string
	RemarksSec         string
	AttSec             string
	HWSec              string
	SubtasksCol        string
	ExamsSec           string
	NotesSec           string
	StudySec           string
	LinkedSec          string
	Reached            string
	SummaryHeaderFmt   string
	SummaryMetrics     string
	SummaryCreditGPA   string
	SummaryAttLine     string
	SummaryStudyLine   string
	SummaryQueue       string
	SummaryLessons     string
	SummaryStats       string
	ICSHWPrefix        string
	ICSReminderDesc    string
}

// BotStrings holds all localized texts, buttons, command descriptions, and reminders for the local Telegram bot.
type BotStrings struct {
	CmdMenu   string
	CmdNow    string
	CmdToday  string
	CmdAdd    string
	CmdHW     string
	CmdExam   string
	CmdLesson string
	CmdRem    string
	CmdAtt    string
	CmdStudy  string
	CmdStats  string
	CmdUnpair string
	CmdCancel string

	PairOK           string
	PairAlready      string
	PairInvalidFmt   string
	PairLocked       string
	PairExpired      string
	PairUsage        string
	UnpairPrompt     string
	UnpairDone       string
	UnpairStaticNote string
	BtnConfirmUnpair string

	BtnHome     string
	BtnBack     string
	BtnRefresh  string
	BtnCancel   string
	BtnPrev     string
	BtnNext     string
	BtnAddGrade string
	BtnGrades   string
	BtnHWFmt    string
	BtnSchedule string
	BtnStats    string
	BtnExams    string
	BtnRemAtt   string
	BtnNow      string
	BtnSettings string

	HomeTitleFmt     string
	HomeAvgFmt       string
	NoLiveLesson     string
	NextExamFmt      string
	FocusTodayFmt    string
	ActiveRemarksFmt string
	NowTitle         string
	TodayTitleFmt    string
	QueueHeader      string
	TodaySchedHeader string

	GradesTitleFmt    string
	GradesEmpty       string
	GradeStepSubj     string
	GradeStepValFmt   string
	GradeStepOptsFmt  string
	BtnOtherSubject   string
	BtnCustomValue    string
	BtnDraftFmt       string
	BtnPeriodFmt      string
	BtnComment        string
	BtnSaveGrade      string
	BtnUndoGrade      string
	BtnMoreGradeFmt   string
	AskSubjectName    string
	AskCustomGradeFmt string
	AskComment        string
	GradeSavedFmt     string
	GradeUndone       string
	GradeUndoMissing  string

	SchedTitleFmt          string
	BtnWeekFmt             string
	BtnAddLesson           string
	LessonCardTitle        string
	LessonDetailFmt        string
	BtnCycleParity         string
	BtnChangeTime          string
	BtnChangeRoom          string
	BtnChangeSubject       string
	BtnDelete              string
	BtnConfirmDelete       string
	ConfirmDeleteLessonFmt string
	LessonDeleted          string
	AddLessonStepDay       string
	AddLessonStepTime      string
	AddLessonStepSubj      string
	AddLessonStepRoom      string
	BtnManualTime          string
	BtnSkipRoom            string
	AskTime                string
	AskRoom                string
	LessonAddedFmt         string
	LessonUpdated          string

	HWTitleFmt       string
	HWEmpty          string
	BtnAddHW         string
	HWCardFmt        string
	BtnMarkDone      string
	BtnMarkUndone    string
	BtnTogglePrio    string
	BtnAddSubtask    string
	HWSubtasksHeader string
	HWStepSubj       string
	HWStepDueFmt     string
	BtnToday         string
	BtnTomorrow      string
	BtnPlus2d        string
	BtnPlus7d        string
	BtnManualDate    string
	AskHWDate        string
	AskHWTask        string
	AskSubtaskTitle  string
	HWStepOptsFmt    string
	BtnPriorityFmt   string
	BtnRecurrenceFmt string
	BtnSaveHW        string
	HWDeleted        string
	HWCompletedFmt   string
	HWSpawnedFmt     string
	RecNoneLabel     string

	ExamsTitleFmt  string
	ExamsEmpty     string
	BtnPreparedFmt string
	ExamToggled    string
	ExamDeleted    string

	StatsTitleFmt       string
	StatsEmpty          string
	SubjectCardTitleFmt string
	SubjectCardRecent   string
	SubjectCardNoGrades string
	SubjectCardGoalMet  string
	SubjectCardGoalNeed string
	SubjectCardCredits  string
	BtnDeleteGradeFmt   string

	RemAttTitleFmt    string
	BtnAddRemark      string
	BtnAddAttendance  string
	BtnResolveRemark  string
	RemEmpty          string
	AskRemarkText     string
	AttStepKindFmt    string
	AttStepLessonsFmt string
	AskAttReason      string
	BtnSkipReason     string
	AttAddedFmt       string

	SettingsTitle   string
	SettingsInfoFmt string
	BtnLangFmt      string
	BtnDraftsFmt    string
	BtnRemindersFmt string
	BtnUnpair       string
	RemindersOn     string
	RemindersOff    string

	ActionCanceled  string
	InvalidInputFmt string
	ErrNotFound     string
	ErrSaveFailed   string
	SessionExpired  string
	Refreshed       string
	UnknownCmd      string

	MorningTitleFmt     string
	EveningTitleFmt     string
	LessonAlertFmt      string
	TomorrowSchedHeader string
	TomorrowHWHeader    string
	OverdueHWHeader     string
	UpcomingExamsHeader string
	TomorrowExamsHeader string
	OpenMenuBtn         string
}

// Catalog holds all localized UI, CLI, bot, and report strings grouped by domain section.
type Catalog struct {
	LangCode    string
	LangName    string
	Nav         NavStrings
	Periods     PeriodStrings
	Scales      ScaleStrings
	Grades      GradeStrings
	Attendance  AttendanceStrings
	Bells       BellStrings
	Homework    HomeworkStrings
	Calendar    CalendarStrings
	Schedule    ScheduleStrings
	Dash        DashStrings
	Cols        ColStrings
	Stats       StatsStrings
	SubjectCard SubjectCardStrings
	Planner     PlannerStrings
	Bulk        BulkStrings
	Calc        CalcStrings
	Focus       FocusStrings
	Palette     PaletteStrings
	History     HistoryStrings
	Import      ImportStrings
	Settings    SettingsStrings
	Startup     StartupStrings
	Forms       FormStrings
	Status      StatusStrings
	Errors      ErrorStrings
	Footers     FooterStrings
	Report      ReportStrings
	Bot         BotStrings
}

// Get returns the translation catalog for the given language code (defaults to English).
func Get(lang string) Catalog {
	if NormalizeLang(lang) == LangRU {
		return catalogRU
	}
	return catalogEN
}

func (c Catalog) periodTerms(mode string) PeriodTerms {
	switch mode {
	case "trimesters":
		return c.Periods.Trimesters
	case "semesters":
		return c.Periods.Semesters
	default:
		return c.Periods.Quarters
	}
}

func (c Catalog) PeriodLabel(period int, mode string) string {
	t := c.periodTerms(mode)
	if period <= 0 {
		return t.All
	}
	return fmt.Sprintf(t.FullFmt, period)
}

func (c Catalog) PeriodShort(period int, mode string) string {
	return fmt.Sprintf(c.periodTerms(mode).ShortFmt, period)
}

func (c Catalog) PeriodModeLabel(mode string) string {
	return c.periodTerms(mode).ModeLabel
}

func (c Catalog) GradingScaleLabel(scale string) string {
	switch scale {
	case "10":
		return c.Scales.Scale10
	case "12":
		return c.Scales.Scale12
	case "100":
		return c.Scales.Scale100
	case "gpa4":
		return c.Scales.ScaleGPA4
	default:
		return c.Scales.Scale5
	}
}

func (c Catalog) WeightProfileLabel(profile string) string {
	switch profile {
	case "university":
		return c.Scales.WeightProfUni
	case "flat":
		return c.Scales.WeightProfFlat
	default:
		return c.Scales.WeightProfSchool
	}
}

func (c Catalog) RecurrenceShort(rec string) string {
	switch rec {
	case "weekly":
		return c.Homework.RecShortWeekly
	case "biweekly":
		return c.Homework.RecShortBiweekly
	case "weekdays":
		return c.Homework.RecShortWeekdays
	default:
		return ""
	}
}

func (c Catalog) PortalProfileLabel(profile string) string {
	switch profile {
	case "ediary":
		return c.Import.PortalEdiary
	case "dnevnik_ru":
		return c.Import.PortalDnevnikRu
	case "mesh":
		return c.Import.PortalMesh
	case "eljur":
		return c.Import.PortalEljur
	case "netcity":
		return c.Import.PortalNetCity
	case "google_sheets":
		return c.Import.PortalSheets
	default:
		return c.Import.PortalGeneric
	}
}

func (c Catalog) FormatStudySubject(subject string) string {
	if strings.TrimSpace(subject) == "" {
		return c.Focus.GeneralSubj
	}
	return subject
}

// FormatLessonShort prefixes subject with its bell lesson number when lessonNum > 0.
func (c Catalog) FormatLessonShort(lessonNum int, subject string) string {
	if lessonNum > 0 {
		return fmt.Sprintf(c.Bells.LessonNumShortFmt, lessonNum, subject)
	}
	return subject
}

// FormatInClassDash renders the active-lesson banner with or without the bell lesson number.
func (c Catalog) FormatInClassDash(lessonNum int, subject, endTime string, minutesLeft int) string {
	if lessonNum > 0 {
		return fmt.Sprintf(c.Bells.InClassDashNumFmt, lessonNum, subject, endTime, minutesLeft)
	}
	return fmt.Sprintf(c.Bells.InClassDashFmt, subject, endTime, minutesLeft)
}

// FormatInClassHeader renders the compact top-bar live lesson badge with or without the lesson number.
func (c Catalog) FormatInClassHeader(lessonNum int, subject string, minutesLeft int) string {
	if lessonNum > 0 {
		return fmt.Sprintf(c.Bells.InClassHeaderNumFmt, lessonNum, subject, minutesLeft)
	}
	return fmt.Sprintf(c.Bells.InClassHeaderFmt, subject, minutesLeft)
}

func (c Catalog) FormatGradeCategory(cat string) string {
	switch cat {
	case "hw":
		return c.Grades.CatHW
	case "classwork":
		return c.Grades.CatClasswork
	case "quiz":
		return c.Grades.CatQuiz
	case "test":
		return c.Grades.CatTest
	case "exam":
		return c.Grades.CatExam
	default:
		return "—"
	}
}

func (c Catalog) FormatGradeCategoryShort(cat string) string {
	switch cat {
	case "hw":
		return c.Grades.CatShortHW
	case "classwork":
		return c.Grades.CatShortClasswork
	case "quiz":
		return c.Grades.CatShortQuiz
	case "test":
		return c.Grades.CatShortTest
	case "exam":
		return c.Grades.CatShortExam
	default:
		return ""
	}
}

func (c Catalog) FormatAttendanceKind(kind string) string {
	switch kind {
	case "excused":
		return c.Attendance.Excused
	case "sick":
		return c.Attendance.Sick
	case "late":
		return c.Attendance.Late
	default:
		return c.Attendance.Absent
	}
}

func (c Catalog) FormatAttendanceShort(kind string) string {
	switch kind {
	case "excused":
		return c.Attendance.ShortExcused
	case "sick":
		return c.Attendance.ShortSick
	case "late":
		return c.Attendance.ShortLate
	default:
		return c.Attendance.ShortAbsent
	}
}

func (c Catalog) FormatDuration(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf("%d%s", minutes, c.Focus.MinShort)
	}
	h, m := minutes/60, minutes%60
	if m == 0 {
		return fmt.Sprintf("%d%s", h, c.Focus.HourShort)
	}
	return fmt.Sprintf("%d%s %d%s", h, c.Focus.HourShort, m, c.Focus.MinShort)
}

func (c Catalog) FormatQueueReason(tag string) string {
	switch tag {
	case "overdue":
		return c.Dash.ReasonOverdue
	case "due_today":
		return c.Dash.ReasonToday
	case "due_soon":
		return c.Dash.ReasonSoon
	case "priority":
		return c.Dash.ReasonPriority
	case "exam":
		return c.Dash.ReasonExam
	case "risk":
		return c.Dash.ReasonRisk
	case "goal":
		return c.Dash.ReasonGoal
	case "near_top":
		return c.Dash.ReasonNearTop
	case "drift":
		return c.Dash.ReasonDrift
	default:
		return tag
	}
}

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
