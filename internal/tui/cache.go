package tui

import (
	"sync"
	"time"

	"ediary/internal/domain"
)

// diaryStamp includes domain.Diary.MutationSeq() and ViewYear() so in-place mutations
// within the same OS clock tick or fixed-clock tests always invalidate the cache (Bug #29 fix).
type diaryStamp struct {
	ptr                *domain.Diary
	rev                uint64
	mutationSeq        uint64
	updatedAt          int64
	activeYear         string
	operationalYear    string
	yearCfg            domain.YearConfig
	lessonDurMin       int
	focusDailyGoal     int
	focusWeeklyGoal    int
	useTimeCalibration bool
	reviewAlgo         string
	fsrsRet            float64
	restMask           uint8
	language           string
	grades             int
	remarks            int
	attendance         int
	hws                int
	exams              int
	schedule           int
	overrides          int
	bells              int
	subjects           int
	holidays           int
	prepTracks         int
	reviewCards        int
	hardCards          int
	sessions           int
	snapshots          int
	weeklyReviews      int
	readingItems       int
	pinnedTimeboxes    int
	years              int
}

func makeDiaryStamp(d *domain.Diary, rev uint64) diaryStamp {
	if d == nil {
		return diaryStamp{rev: rev}
	}
	var restMask uint8
	for _, wd := range d.Settings.RestWeekdays {
		if wd >= 0 && wd < 7 {
			restMask |= 1 << uint(wd)
		}
	}
	return diaryStamp{
		ptr:                d,
		rev:                rev,
		mutationSeq:        d.MutationSeq(),
		updatedAt:          d.UpdatedAt.UnixNano(),
		activeYear:         d.ActiveYear(),
		operationalYear:    d.OperationalYear(),
		yearCfg:            d.ActiveYearConfig(),
		lessonDurMin:       d.Settings.LessonDurationMin,
		focusDailyGoal:     d.Settings.FocusDailyGoalMin,
		focusWeeklyGoal:    d.Settings.FocusWeeklyGoalMin,
		useTimeCalibration: d.Settings.UseTimeCalibration,
		reviewAlgo:         d.Settings.ReviewAlgorithm,
		fsrsRet:            d.Settings.FSRSDesiredRetention,
		restMask:           restMask,
		language:           d.Settings.Language,
		grades:             len(d.Grades),
		remarks:            len(d.Remarks),
		attendance:         len(d.Attendance),
		hws:                len(d.Homeworks),
		exams:              len(d.Exams),
		schedule:           len(d.Schedule),
		overrides:          len(d.ScheduleOverrides),
		bells:              len(d.BellSchedule),
		subjects:           len(d.Subjects),
		holidays:           len(d.Holidays),
		prepTracks:         len(d.ExamPrepTracks),
		reviewCards:        len(d.ReviewCards),
		hardCards:          d.HardReviewCount(),
		sessions:           len(d.StudySessions),
		snapshots:          len(d.PeriodSnapshots),
		weeklyReviews:      len(d.WeeklyReviews),
		readingItems:       len(d.ReadingItems),
		pinnedTimeboxes:    len(d.PinnedTimeboxes),
		years:              len(d.Years),
	}
}

type dashCacheKey struct {
	period        int
	includeDrafts bool
	attWarn       int
	minuteKey     string
}

type queueCacheKey struct {
	period        int
	includeDrafts bool
	minuteKey     string
}

type attCacheKey struct {
	period  int
	attWarn int
}

type statsCacheKey struct {
	period        int
	query         string
	includeDrafts bool
	minuteKey     string
}

type matrixCacheKey struct {
	query         string
	includeDrafts bool
}

type avgCacheKey struct {
	period        int
	includeDrafts bool
}

type categoryCacheKey struct {
	period        int
	subject       string
	includeDrafts bool
}

type weeklyCacheKey struct {
	period        int
	subject       string
	maxWeeks      int
	includeDrafts bool
}

type heatmapCacheKey struct {
	weeks     int
	subject   string
	minuteKey string
}

type calendarCacheKey struct {
	year     int
	month    time.Month
	todayKey string
}

type viewCache struct {
	mu               sync.Mutex
	rev              uint64
	stamp            diaryStamp
	lastMinuteKey    string
	lastTodayKey     string
	studyTargets     map[domain.StudyTargetKey]int
	studyTargetsInit bool

	dashboards    map[dashCacheKey]domain.DashboardSummary
	stats         map[statsCacheKey][]domain.SubjectStat
	categories    map[categoryCacheKey][]domain.CategoryStat
	matrices      map[matrixCacheKey][]domain.AnnualSubjectRow
	queues        map[queueCacheKey][]domain.ActionItem
	studies       map[string]domain.StudySummary
	averages      map[avgCacheKey]float64
	weeklies      map[weeklyCacheKey][]domain.WeeklyPoint
	heatmaps      map[heatmapCacheKey]domain.StudyHeatmap
	calendars     map[calendarCacheKey]domain.MonthCalendarData
	attendance    map[attCacheKey]domain.AttendanceSummary
	liveLessons   map[string]domain.LiveLessonInfo
	yearSummaries map[bool][]domain.YearSummary
	conflicts     []domain.ScheduleConflict
	conflictsInit bool

	hits   uint64
	misses uint64
}

func newViewCache() *viewCache {
	c := &viewCache{}
	c.resetMapsLocked()
	return c
}

func (c *viewCache) resetMapsLocked() {
	c.lastMinuteKey = ""
	c.lastTodayKey = ""
	c.dashboards = make(map[dashCacheKey]domain.DashboardSummary)
	c.stats = make(map[statsCacheKey][]domain.SubjectStat)
	c.categories = make(map[categoryCacheKey][]domain.CategoryStat)
	c.matrices = make(map[matrixCacheKey][]domain.AnnualSubjectRow)
	c.queues = make(map[queueCacheKey][]domain.ActionItem)
	c.studies = make(map[string]domain.StudySummary)
	c.averages = make(map[avgCacheKey]float64)
	c.weeklies = make(map[weeklyCacheKey][]domain.WeeklyPoint)
	c.heatmaps = make(map[heatmapCacheKey]domain.StudyHeatmap)
	c.calendars = make(map[calendarCacheKey]domain.MonthCalendarData)
	c.attendance = make(map[attCacheKey]domain.AttendanceSummary)
	c.liveLessons = make(map[string]domain.LiveLessonInfo)
	c.yearSummaries = make(map[bool][]domain.YearSummary)
	c.conflicts = nil
	c.conflictsInit = false
	c.studyTargets = nil
	c.studyTargetsInit = false
}

func (c *viewCache) pruneMinuteMapsLocked(minuteKey string) {
	if c.lastMinuteKey != "" && c.lastMinuteKey != minuteKey {
		clear(c.dashboards)
		clear(c.stats)
		clear(c.queues)
		clear(c.studies)
		clear(c.heatmaps)
		clear(c.liveLessons)
	}
	c.lastMinuteKey = minuteKey
}

func (c *viewCache) pruneCalendarMapLocked(todayKey string) {
	if c.lastTodayKey != "" && c.lastTodayKey != todayKey {
		clear(c.calendars)
	}
	c.lastTodayKey = todayKey
}

func (c *viewCache) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.rev++
	c.stamp = diaryStamp{}
	c.resetMapsLocked()
	c.mu.Unlock()
}

func (c *viewCache) ensureFreshLocked(d *domain.Diary) {
	st := makeDiaryStamp(d, c.rev)
	if c.stamp != st {
		c.stamp = st
		c.resetMapsLocked()
	}
}

func cacheMinuteKey(now time.Time) string {
	return now.Format("2006-01-02 15:04")
}

func (c *viewCache) Metrics() (hits, misses uint64) {
	if c == nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses
}

func (c *viewCache) Dashboard(d *domain.Diary, period int, now time.Time, includeDrafts bool, attWarn int) domain.DashboardSummary {
	if c == nil {
		return d.DashboardWithWarnThreshold(period, now, includeDrafts, attWarn)
	}
	minKey := cacheMinuteKey(now)
	key := dashCacheKey{period: period, includeDrafts: includeDrafts, attWarn: attWarn, minuteKey: minKey}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	c.pruneMinuteMapsLocked(minKey)
	if v, ok := c.dashboards[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.DashboardWithWarnThreshold(period, now, includeDrafts, attWarn)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) && c.lastMinuteKey == minKey {
		c.dashboards[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) SubjectStats(d *domain.Diary, period int, query string, includeDrafts bool, now time.Time) []domain.SubjectStat {
	if c == nil {
		return d.SubjectStats(period, query, includeDrafts, now)
	}
	minKey := cacheMinuteKey(now)
	key := statsCacheKey{period: period, query: query, includeDrafts: includeDrafts, minuteKey: minKey}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	c.pruneMinuteMapsLocked(minKey)
	if v, ok := c.stats[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.SubjectStats(period, query, includeDrafts, now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) && c.lastMinuteKey == minKey {
		c.stats[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) CategoryStats(d *domain.Diary, period int, subject string, includeDrafts bool) []domain.CategoryStat {
	if c == nil {
		return d.CategoryStats(period, subject, includeDrafts)
	}
	key := categoryCacheKey{period: period, subject: subject, includeDrafts: includeDrafts}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.categories[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.CategoryStats(period, subject, includeDrafts)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.categories[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) AnnualMatrix(d *domain.Diary, query string, includeDrafts bool) []domain.AnnualSubjectRow {
	if c == nil {
		return d.AnnualMatrix(query, includeDrafts)
	}
	key := matrixCacheKey{query: query, includeDrafts: includeDrafts}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.matrices[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.AnnualMatrix(query, includeDrafts)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.matrices[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) SmartQueue(d *domain.Diary, period int, includeDrafts bool, now time.Time) []domain.ActionItem {
	if c == nil {
		return d.SmartQueue(period, includeDrafts, now)
	}
	minKey := cacheMinuteKey(now)
	key := queueCacheKey{period: period, includeDrafts: includeDrafts, minuteKey: minKey}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	c.pruneMinuteMapsLocked(minKey)
	if v, ok := c.queues[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.SmartQueue(period, includeDrafts, now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) && c.lastMinuteKey == minKey {
		c.queues[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) StudyAnalytics(d *domain.Diary, now time.Time) domain.StudySummary {
	if c == nil {
		return d.StudyAnalytics(now)
	}
	minKey := cacheMinuteKey(now)
	c.mu.Lock()
	c.ensureFreshLocked(d)
	c.pruneMinuteMapsLocked(minKey)
	if v, ok := c.studies[minKey]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.StudyAnalytics(now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) && c.lastMinuteKey == minKey {
		c.studies[minKey] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) OverallAverage(d *domain.Diary, period int, includeDrafts bool) float64 {
	if c == nil {
		return d.OverallAverage(period, includeDrafts)
	}
	key := avgCacheKey{period: period, includeDrafts: includeDrafts}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.averages[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.OverallAverage(period, includeDrafts)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.averages[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) WeeklyAverages(d *domain.Diary, period int, subject string, maxWeeks int, includeDrafts bool) []domain.WeeklyPoint {
	if c == nil {
		return d.WeeklyAverages(period, subject, maxWeeks, includeDrafts)
	}
	key := weeklyCacheKey{period: period, subject: subject, maxWeeks: maxWeeks, includeDrafts: includeDrafts}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.weeklies[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.WeeklyAverages(period, subject, maxWeeks, includeDrafts)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.weeklies[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) StudyHeatmap(d *domain.Diary, now time.Time, weeks int, subject string) domain.StudyHeatmap {
	if c == nil {
		return d.StudyHeatmap(now, weeks, subject)
	}
	minKey := cacheMinuteKey(now)
	key := heatmapCacheKey{weeks: weeks, subject: subject, minuteKey: minKey}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	c.pruneMinuteMapsLocked(minKey)
	if v, ok := c.heatmaps[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.StudyHeatmap(now, weeks, subject)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) && c.lastMinuteKey == minKey {
		c.heatmaps[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) MonthCalendar(d *domain.Diary, year int, month time.Month, now time.Time) domain.MonthCalendarData {
	if c == nil {
		return d.MonthCalendar(year, month, now)
	}
	todayKey := now.Format("2006-01-02")
	key := calendarCacheKey{year: year, month: month, todayKey: todayKey}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	c.pruneCalendarMapLocked(todayKey)
	if v, ok := c.calendars[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.MonthCalendar(year, month, now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) && c.lastTodayKey == todayKey {
		c.calendars[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) AttendanceAnalytics(d *domain.Diary, period, attWarn int) domain.AttendanceSummary {
	if c == nil {
		return d.AttendanceAnalyticsWithThreshold(period, attWarn)
	}
	key := attCacheKey{period: period, attWarn: attWarn}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.attendance[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.AttendanceAnalyticsWithThreshold(period, attWarn)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.attendance[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) ScheduleConflicts(d *domain.Diary) []domain.ScheduleConflict {
	if c == nil {
		return d.ScheduleConflicts()
	}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if c.conflictsInit {
		c.hits++
		v := c.conflicts
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.ScheduleConflicts()
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.conflicts = v
		c.conflictsInit = true
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) LiveLessonStatus(d *domain.Diary, now time.Time) domain.LiveLessonInfo {
	if c == nil {
		return d.LiveLessonStatus(now)
	}
	minKey := cacheMinuteKey(now)
	c.mu.Lock()
	c.ensureFreshLocked(d)
	c.pruneMinuteMapsLocked(minKey)
	if v, ok := c.liveLessons[minKey]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.LiveLessonStatus(now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) && c.lastMinuteKey == minKey {
		c.liveLessons[minKey] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) YearSummaries(d *domain.Diary, includeDrafts bool) []domain.YearSummary {
	if c == nil {
		return d.YearSummaries(includeDrafts)
	}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.yearSummaries[includeDrafts]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.YearSummaries(includeDrafts)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.yearSummaries[includeDrafts] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) StudyMinutesByTarget(d *domain.Diary) map[domain.StudyTargetKey]int {
	if c == nil {
		return d.StudyMinutesByTarget()
	}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if c.studyTargetsInit {
		c.hits++
		v := c.studyTargets
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.StudyMinutesByTarget()
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.studyTargets = v
		c.studyTargetsInit = true
	}
	c.mu.Unlock()
	return v
}
