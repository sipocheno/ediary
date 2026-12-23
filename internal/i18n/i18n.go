package i18n

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

const (
	LangEN = "en"
	LangRU = "ru"
)

var (
	customMu       sync.RWMutex
	customCatalogs = make(map[string]Catalog)
)

// RegisterCatalog registers a custom user locale catalog under lang (e.g. "de", "es").
func RegisterCatalog(lang string, cat Catalog) {
	code := strings.ToLower(strings.TrimSpace(lang))
	if code == "" || code == LangEN || code == LangRU {
		return
	}
	cat.LangCode = code
	customMu.Lock()
	customCatalogs[code] = cat
	customMu.Unlock()
}

// RegisteredLangs returns built-in and custom registered language codes in stable order.
func RegisteredLangs() []string {
	out := []string{LangEN, LangRU}
	customMu.RLock()
	extra := make([]string, 0, len(customCatalogs))
	for k := range customCatalogs {
		extra = append(extra, k)
	}
	customMu.RUnlock()
	slices.Sort(extra)
	return append(out, extra...)
}

// NormalizeLang validates the language code against built-in and registered custom catalogs (default: en).
func NormalizeLang(lang string) string {
	code := strings.ToLower(strings.TrimSpace(lang))
	if code == LangRU {
		return LangRU
	}
	if code != "" && code != LangEN {
		customMu.RLock()
		_, ok := customCatalogs[code]
		customMu.RUnlock()
		if ok {
			return code
		}
	}
	return LangEN
}

// NextLang cycles through registered languages (en -> ru -> custom... -> en).
func NextLang(lang string) string {
	langs := RegisteredLangs()
	cur := NormalizeLang(lang)
	for i, code := range langs {
		if code == cur {
			return langs[(i+1)%len(langs)]
		}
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
	HolidayBadge       string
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
	TodayWord          string
	TomorrowWord       string
	TodayExcl          string
	DaysAgoFmt         string
	InDaysFmt          string
	DayForms           [3]string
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
	LblCopySubj          string
	LblCopyBells         string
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
	ModalHolidays        string
	ModalAddHoliday      string
	ModalEditPeriodRange string
	HolidaysHeader       string
	HolidaysEmpty        string
	PeriodRangesHeader   string
	LblHolidayName       string
	LblStartDate         string
	LblEndDate           string
	PhHolidayName        string
	StatusHolidayAdded   string
	StatusHolidayDeleted string
	StatusRangeSaved     string
	StatusRangeDeleted   string
	ErrDateRangeOrder    string
	FooterHolidays       string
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
	DroppedTag          string
	SyllabusPoints      string
	SyllabusCategories  string
	LblSyllabusMode     string
	LblCategoryWeights  string
	LblDropLowest       string
	PhSyllabusMode      string
	PhCategoryWeights   string
	PhDropLowest        string
	ErrCategoryWeights  string
	ErrDropLowest       string
	ErrFrozenPeriod     string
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
	HolidayDashFmt      string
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
	LblEstMin            string
	PhEstMin             string
	ErrEstMin            string
	LblTags              string
	PhTags               string
	LblLink              string
	PhLink               string
	StatusLinkOpened     string
	StatusLinkEmpty      string
	StatusLinkErr        string
	RecShortWeekly       string
	RecShortBiweekly     string
	RecShortWeekdays     string
	StatusSpawnedFmt     string
	QFilterTagFmt        string
	StatusNoTags         string
	StatusTagFilterOn    string
	StatusTagFilterOff   string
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
	HolidayTagFmt     string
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
	GridTitleFmt       string
	StatusGridOn       string
	StatusGridOff      string
	ModalOverride      string
	ModalOverrides     string
	OverridesHeader    string
	OverridesEmpty     string
	FooterOverrides    string
	LblOvDate          string
	LblOvCanceled      string
	LblOvNotes         string
	PhOvNotes          string
	OverrideTag        string
	CanceledTag        string
	StatusOvSaved      string
	StatusOvDeleted    string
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
	DueReviewsFmt      string
	StudyMetric        string
	StreakMetric       string
	FocusGoalDailyFmt  string
	FocusGoalWeeklyFmt string
	WorkloadFmt        string
	WorkloadLow        string
	WorkloadBalanced   string
	WorkloadHigh       string
	WorkloadBurnout    string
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
	Delta      string
}

type StatsStrings struct {
	NoGrades             string
	NoHW                 string
	NoExams              string
	NoStats              string
	NoLessons            string
	NoBackups            string
	ExamsUpNote          string
	ExamsAllNote         string
	SortLabels           [6]string
	StatusStatsSort      string
	SummaryFmt           string
	MatrixHeaderFmt      string
	MatrixAvgDetailFmt   string
	MatrixFooterFmt      string
	CompareTitleFmt      string
	CompareYearsTitleFmt string
	CompareEmpty         string
	CompareYearsEmpty    string
	StatusCompareOn      string
	SubjectNoteLine      string
	NoSubjectNote        string
	DriftAlertLineFmt    string
	AnomalyTagFmt        string
	WeightProfileFmt     string
	StatusMatrix         string
	StatusTargets        string
	QFilterOverdueHW     string
	QFilterPrioHW        string
	QFilterRiskStats     string
	QFilterExams7d       string
	QFilterDrafts        string
	StatusQFilterOn      string
	StatusQFilterOff     string
	StatusAllFiltersClr  string
	ChartTitleFmt        string
	ChartAllSubj         string
	ChartModeCum         string
	ChartModeWeek        string
	ChartEmpty           string
	ChartHint            string
	StatusChartAll       string
	StatusChartSubj      string
	StatusChartCum       string
	StatusChartWeek      string
}

type SubjectCardStrings struct {
	ModalFmt         string
	CreditsBadgeFmt  string
	SyllabusBadgeFmt string
	DropBadgeFmt     string
	NoGrades         string
	SecGrades        string
	SecRemarks       string
	SecAttendance    string
	SecHomework      string
	SecExams         string
	SecFocus         string
	AttSummaryFmt    string
	FocusTotalFmt    string
	EmptyNone        string
	Footer           string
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

type DayPlanStrings struct {
	Modal       string
	HeaderFmt   string
	Empty       string
	BlockFmt    string
	StatusStart string
	Footer      string
}

type WeeklyReviewStrings struct {
	Modal           string
	HeaderFmt       string
	GradesLineFmt   string
	DeltaFmt        string
	HWLineFmt       string
	FocusLineFmt    string
	ReviewLineFmt   string
	SecSubjects     string
	SecFocus        string
	SecPriority     string
	PriorityFmt     string
	NoGrades        string
	NoFocus         string
	NoPriority      string
	Footer          string
	StepFmt         string
	Step1Title      string
	Step2Title      string
	Step3Title      string
	Step4Title      string
	StreakFmt       string
	DoneBadge       string
	PendingBadge    string
	HealthFmt       string
	HealthDeltaFmt  string
	FocusGoalFmt    string
	FocusGoalOff    string
	AbsRemFmt       string
	TriageEmpty     string
	TriageRowFmt    string
	TriageHint      string
	RiskEmpty       string
	RiskExamsSec    string
	RiskAttSec      string
	RiskDueCardsFmt string
	PlanBudgetFmt   string
	PlanRestOn      string
	PlanRestOff     string
	WinNoteLbl      string
	FocusNoteLbl    string
	SavedStatus     string
	DashBanner      string
	WizFooter       string
	TriageFooter    string
	SaveFooter      string
}

type WrappedStrings struct {
	Modal          string
	SubtitleFmt    string
	FrozenBanner   string
	OverallFmt     string
	CreditGPAFmt   string
	FocusFmt       string
	StreakFmt      string
	HWFmt          string
	BestSubjFmt    string
	BreakthroughF  string
	PeakFmt        string
	MocksFmt       string
	ReviewFmt      string
	AttFmt         string
	SecSubjects    string
	NoData         string
	ExportedStatus string
	Footer         string
}

type ConfigEditorStrings struct {
	Modal       string
	HeaderFmt   string
	LblWebAddr  string
	PhWebAddr   string
	LblTimezone string
	PhTimezone  string
	LblPresets  string
	PhPresets   string
	LblRestDays string
	PhRestDays  string
	LblConfirm  string
	LblHook     string
	PhHook      string
	ErrWebAddr  string
	ErrTimezone string
	ErrPresets  string
	ErrRestDays string
	StatusSaved string
}

type ExamPrepStrings struct {
	Modal              string
	ModalAddTrack      string
	ModalEditTrack     string
	ModalAddTopic      string
	ModalEditTopic     string
	ModalAddMock       string
	ModalEditMock      string
	ModalMockRun       string
	ModalMockMistake   string
	Empty              string
	HeaderFmt          string
	TopicsSec          string
	MocksSec           string
	TopicTodo          string
	TopicProgress      string
	TopicMastered      string
	LblTrackTitle      string
	LblExamType        string
	LblTargetScore     string
	LblMaxScore        string
	LblTopicTitle      string
	LblRawScore        string
	LblScaledScore     string
	LblDuration        string
	LblMistakeTopic    string
	LblMistakeNote     string
	LblCreateCards     string
	LblLogFocus        string
	PhTrackTitle       string
	PhExamType         string
	PhScore            string
	PhTopicTitle       string
	PhMistakeNote      string
	TimerRunning       string
	TimerPaused        string
	TimerFooter        string
	MistakesCountFmt   string
	StatusAdded        string
	StatusTrackUpd     string
	StatusDeleted      string
	StatusTopicAdd     string
	StatusTopicUpd     string
	StatusTopicCyc     string
	StatusMockAdd      string
	StatusMockUpd      string
	StatusMockDel      string
	StatusMockRunSaved string
	StatusCardFromMock string
	ErrScore           string
	Footer             string
}

type ReviewStrings struct {
	Modal              string
	ModalAddCard       string
	ModalEditCard      string
	ModalExportCards   string
	ModalImportCards   string
	HeaderFmt          string
	BrowseCardFmt      string
	ModeDue            string
	ModeAll            string
	ModeCram           string
	CramBadge          string
	CramFilterAll      string
	CramFilterHard     string
	CramFilterSubjFmt  string
	CramFilterTrackFmt string
	CramDone           string
	CramRequeued       string
	LeechBadgeFmt      string
	Empty              string
	AllCaughtUp        string
	PromptLabel        string
	AnswerLabel        string
	RevealHint         string
	RateAgain          string
	RateHard           string
	RateGood           string
	RateEasy           string
	RateCramAgain      string
	RateCramGotIt      string
	LblPrompt          string
	LblAnswer          string
	LblDeck            string
	LblTags            string
	LblFilePath        string
	PhPrompt           string
	PhAnswer           string
	PhDeck             string
	PhTags             string
	PhFilePath         string
	ErrPromptEmpty     string
	StatusAdded        string
	StatusUpdated      string
	StatusFromEntry    string
	StatusDeleted      string
	StatusRatedFmt     string
	StatusExportedFmt  string
	StatusImportedFmt  string
	Footer             string
	FooterCram         string
}

type SearchStrings struct {
	Modal      string
	Ph         string
	Empty      string
	Prompt     string
	CountFmt   string
	CatLesson  string
	CatHoliday string
	Footer     string
}

type ConfirmStrings struct {
	ModalTitle     string
	PromptHint     string
	DeleteBulkFmt  string
	DeleteYearFmt  string
	ClearDoneHWFmt string
	RestoreBkFmt   string
	ImportJSONWarn string
	Footer         string
}

type CSVMapperStrings struct {
	Modal       string
	HeaderFmt   string
	RowSample   string
	ColSkip     string
	ColDate     string
	ColPeriod   string
	ColSubject  string
	ColGrade    string
	ColWeight   string
	ColCategory string
	ColComment  string
	ColDraft    string
	ErrNeedCols string
	Footer      string
}

type TGSettingsStrings struct {
	Modal             string
	HeaderFmt         string
	EnvOverrideWarn   string
	TokenLabel        string
	TokenNotSet       string
	TokenEnvTag       string
	TokenConfigTag    string
	ProxyLabel        string
	APIBaseLabel      string
	AllowedIDsLabel   string
	RemindersLabel    string
	BeforeLessonLabel string
	EditModalTitle    string
	LblToken          string
	PhToken           string
	LblProxy          string
	PhProxy           string
	LblAPIBase        string
	PhAPIBase         string
	LblAllowedIDs     string
	PhAllowedIDs      string
	LblRemEnabled     string
	LblMorningTime    string
	LblEveningTime    string
	LblBeforeLesson   string
	PhClock           string
	PhBeforeLesson    string
	StatusSaved       string
	StatusTokenClear  string
	StatusTesting     string
	StatusTestOKFmt   string
	StatusTestErrFmt  string
	ErrNoToken        string
	ErrProxyURL       string
	ErrAPIBaseURL     string
	ErrAllowedIDs     string
	ErrClockFormat    string
	ErrBeforeLesson   string
	Footer            string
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
	CatFmt            string
	UncatWarnFmt      string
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
	ScenMinAvgFmt     string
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
	Modal           string
	Ph              string
	Empty           string
	CountFmt        string
	CatNav          string
	CatAction       string
	CatFilter       string
	CatSubject      string
	CatHW           string
	CatExam         string
	CatQuick        string
	QuickHint       string
	HintGrade       string
	HintHW          string
	HintRem         string
	HintAtt         string
	HintStudy       string
	HintExam        string
	HintLesson      string
	ActSubjectCard  string
	ActGPAPlanner   string
	ActWeeklyReview string
	ActWrapped      string
	ActConfigEditor string
	ActDayPlan      string
	ActGlobalFind   string
	ActExamPrep     string
	ActReviewCards  string
	ActHolidays     string
	ActOverrides    string
	ActTGSettings   string
	ActCalc         string
	ActScenarios    string
	ActMatrix       string
	ActSnapshots    string
	ActYears        string
	ActBells        string
	ActCopyDay      string
	ActScale        string
	ActWeightProf   string
	ActRemarks      string
	ActAttendance   string
	ActCalendar     string
	ActYank         string
	ActWeekCycle    string
	ActDrafts       string
	ActNotify       string
	ActBackup       string
	ActBackups      string
	ActHistory      string
	ActExport       string
	ActImport       string
	ActFocusTop     string
	ActLang         string
	ActTheme        string
	ActClearFlt     string
	SubjOpenFmt     string
}

type HistoryStrings struct {
	Modal            string
	Empty            string
	HeaderFmt        string
	DefaultLbl       string
	RestoredFmt      string
	ExternalUndoWarn string
	DiffGrades       string
	DiffRemarks      string
	DiffAtt          string
	DiffHW           string
	DiffExams        string
	DiffLessons      string
	DiffOverrides    string
	DiffBells        string
	DiffSubjects     string
	DiffHolidays     string
	DiffPrep         string
	DiffReview       string
	DiffSess         string
	DiffSnaps        string
	DiffYears        string
	DiffSet          string
	DiffEdited       string
	DiffNoChg        string
}

type ImportStrings struct {
	ModalPreview       string
	FileFmt            string
	KindJSON           string
	KindCSV            string
	KindICS            string
	Portal             string
	EncodingFmt        string
	DupsFmt            string
	SkipOn             string
	SkipOff            string
	NewSubj            string
	Skipped            string
	Thresh             string
	Grades             string
	Remarks            string
	ICSLessonsFmt      string
	ICSBellsFmt        string
	ICSExamsFmt        string
	ICSHWFmt           string
	NoNew              string
	Confirm            string
	FooterPreview      string
	FooterCSV          string
	StatusBackupErr    string
	StatusImported     string
	StatusCSVFmt       string
	StatusCSVFrozenFmt string
	StatusCSVNoNew     string
	StatusICSFmt       string
	StatusICSNone      string
	PortalEdiary       string
	PortalDnevnikRu    string
	PortalMesh         string
	PortalEljur        string
	PortalNetCity      string
	PortalSheets       string
	PortalGeneric      string
}

type SettingsStrings struct {
	TitleFmt      string
	Owner         string
	Storage       string
	ConfigPath    string
	ConfigLoaded  string
	ConfigDefault string
	ConfigWarning string
	TimezoneLine  string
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
	TelegramLine  string
	ConfirmLine   string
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
	ModalEncBackup     string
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
	LblPassphrase      string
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
	PhPassphrase       string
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
	BackupEncOK      string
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
	NoStorage       string
	PassphraseEmpty string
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
	ObsidianTitleFmt   string
}

type BotStrings struct {
	CmdMenu   string
	CmdNow    string
	CmdToday  string
	CmdWeek   string
	CmdSearch string
	CmdCard   string
	CmdAdd    string
	CmdHW     string
	CmdExam   string
	CmdLesson string
	CmdRem    string
	CmdAtt    string
	CmdStudy  string
	CmdStats  string
	CmdCalc   string
	CmdFocus  string
	CmdReview string
	CmdExport string
	CmdMute   string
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

	BtnHome       string
	BtnBack       string
	BtnRefresh    string
	BtnCancel     string
	BtnPrev       string
	BtnNext       string
	BtnAddGrade   string
	BtnGrades     string
	BtnHWFmt      string
	BtnSchedule   string
	BtnStats      string
	BtnExams      string
	BtnRemAtt     string
	BtnNow        string
	BtnWeekReview string
	BtnCalc       string
	BtnFocus      string
	BtnReview     string
	BtnSettings   string

	HomeTitleFmt     string
	HomeAvgFmt       string
	NoLiveLesson     string
	NextExamFmt      string
	FocusTodayFmt    string
	ActiveRemarksFmt string
	NowTitle         string
	TodayTitleFmt    string
	WeekTitleFmt     string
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
	FrozenPeriodWarn  string
	ScaleMismatchErr  string

	SchedTitleFmt          string
	BtnWeekFmt             string
	BtnAddLesson           string
	BtnBells               string
	BtnOverrideToday       string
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
	OverrideCanceledOK     string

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
	BtnAddExam     string
	BtnPreparedFmt string
	ExamStepSubj   string
	ExamStepDate   string
	AskExamTitle   string
	ExamAddedOK    string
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
	BtnGradeToSM2       string
	CardCreatedOK       string
	CardUsage           string
	SearchUsage         string
	SearchTitleFmt      string
	SearchEmpty         string

	CalcTitleFmt       string
	CalcSimFmt         string
	CalcResetBtn       string
	FocusTitle         string
	FocusIdleFmt       string
	FocusRunFmt        string
	FocusPauseFmt      string
	BtnFocusStart      string
	BtnFocusPause      string
	BtnFocusReset      string
	BtnFocusFinish     string
	ReviewTitleFmt     string
	ReviewCramTitleFmt string
	ReviewCramDone     string
	ReviewCramRequeued string
	ReviewEmpty        string
	BtnReveal          string
	BtnCramAgain       string
	BtnCramGotIt       string
	ExportUsage        string
	ExportSentFmt      string
	MuteSetFmt         string
	MuteOff            string
	MuteUsage          string
	MutedUntilFmt      string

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
	BtnMute24h      string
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

// Catalog holds all localized UI, CLI, web, bot, and report strings grouped by domain section.
type Catalog struct {
	LangCode     string
	LangName     string
	Nav          NavStrings
	Periods      PeriodStrings
	Scales       ScaleStrings
	Grades       GradeStrings
	Attendance   AttendanceStrings
	Bells        BellStrings
	Homework     HomeworkStrings
	Calendar     CalendarStrings
	Schedule     ScheduleStrings
	Dash         DashStrings
	Cols         ColStrings
	Stats        StatsStrings
	SubjectCard  SubjectCardStrings
	Planner      PlannerStrings
	DayPlan      DayPlanStrings
	WeeklyReview WeeklyReviewStrings
	Wrapped      WrappedStrings
	ConfigEditor ConfigEditorStrings
	ExamPrep     ExamPrepStrings
	Review       ReviewStrings
	Search       SearchStrings
	Confirm      ConfirmStrings
	CSVMapper    CSVMapperStrings
	TGSettings   TGSettingsStrings
	Bulk         BulkStrings
	Calc         CalcStrings
	Focus        FocusStrings
	Palette      PaletteStrings
	History      HistoryStrings
	Import       ImportStrings
	Settings     SettingsStrings
	Startup      StartupStrings
	Forms        FormStrings
	Status       StatusStrings
	Errors       ErrorStrings
	Footers      FooterStrings
	Report       ReportStrings
	Bot          BotStrings
}

// Get returns the translation catalog for lang (checking custom registered catalogs, RU, and defaulting to EN).
func Get(lang string) Catalog {
	code := strings.ToLower(strings.TrimSpace(lang))
	if code == LangRU {
		return catalogRU
	}
	if code != "" && code != LangEN {
		customMu.RLock()
		cat, ok := customCatalogs[code]
		customMu.RUnlock()
		if ok {
			return cat
		}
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

func (c Catalog) FormatLessonShort(lessonNum int, subject string) string {
	if lessonNum > 0 {
		return fmt.Sprintf(c.Bells.LessonNumShortFmt, lessonNum, subject)
	}
	return subject
}

func (c Catalog) FormatInClassDash(lessonNum int, subject, endTime string, minutesLeft int) string {
	if lessonNum > 0 {
		return fmt.Sprintf(c.Bells.InClassDashNumFmt, lessonNum, subject, endTime, minutesLeft)
	}
	return fmt.Sprintf(c.Bells.InClassDashFmt, subject, endTime, minutesLeft)
}

func (c Catalog) FormatInClassHeader(lessonNum int, subject string, minutesLeft int) string {
	if lessonNum > 0 {
		return fmt.Sprintf(c.Bells.InClassHeaderNumFmt, lessonNum, subject, minutesLeft)
	}
	return fmt.Sprintf(c.Bells.InClassHeaderFmt, subject, minutesLeft)
}

func (c Catalog) FormatWorkloadLevel(level string) string {
	switch level {
	case "burnout_risk":
		return c.Dash.WorkloadBurnout
	case "high":
		return c.Dash.WorkloadHigh
	case "balanced":
		return c.Dash.WorkloadBalanced
	default:
		return c.Dash.WorkloadLow
	}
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

func (c Catalog) FormatSignedDuration(deltaMin int) string {
	if deltaMin == 0 {
		return "0" + c.Focus.MinShort
	}
	if deltaMin > 0 {
		return "+" + c.FormatDuration(deltaMin)
	}
	return "-" + c.FormatDuration(-deltaMin)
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

func (c Catalog) pluralDayWord(n int) string {
	if n < 0 {
		n = -n
	}
	mod100 := n % 100
	mod10 := n % 10
	switch {
	case mod100 >= 11 && mod100 <= 14:
		return c.Nav.DayForms[2]
	case mod10 == 1:
		return c.Nav.DayForms[0]
	case mod10 >= 2 && mod10 <= 4:
		return c.Nav.DayForms[1]
	default:
		return c.Nav.DayForms[2]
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
		return c.Nav.TodayWord
	case days == 1:
		return c.Nav.TomorrowWord
	default:
		return dueStr
	}
}

func (c Catalog) FormatCountdown(dateStr string, days int, ok bool) string {
	if !ok {
		return dateStr
	}
	if days < 0 {
		return fmt.Sprintf(c.Nav.DaysAgoFmt, -days, c.pluralDayWord(-days))
	}
	switch days {
	case 0:
		return c.Nav.TodayExcl
	case 1:
		return c.Nav.TomorrowWord
	default:
		return fmt.Sprintf(c.Nav.InDaysFmt, days, c.pluralDayWord(days))
	}
}
