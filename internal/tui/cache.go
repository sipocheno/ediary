package tui

import (
	"sync"
	"time"

	"ediary/internal/domain"
)

// diaryStamp uniquely identifies the logical version of a Diary aggregate so
// cached analytics invalidate immediately on any mutation or replacement.
type diaryStamp struct {
	ptr        *domain.Diary
	rev        uint64
	updatedAt  int64
	grades     int
	remarks    int
	attendance int
	hws        int
	exams      int
	schedule   int
	notes      int
	sessions   int
	snapshots  int
	t3, t4, t5 float64
}

func makeDiaryStamp(d *domain.Diary, rev uint64) diaryStamp {
	if d == nil {
		return diaryStamp{rev: rev}
	}
	return diaryStamp{
		ptr:        d,
		rev:        rev,
		updatedAt:  d.UpdatedAt.UnixNano(),
		grades:     len(d.Grades),
		remarks:    len(d.Remarks),
		attendance: len(d.Attendance),
		hws:        len(d.Homeworks),
		exams:      len(d.Exams),
		schedule:   len(d.Schedule),
		notes:      len(d.Notes),
		sessions:   len(d.StudySessions),
		snapshots:  len(d.QuarterSnapshots),
		t3:         d.Settings.Threshold3,
		t4:         d.Settings.Threshold4,
		t5:         d.Settings.Threshold5,
	}
}

type dashCacheKey struct {
	quarter       int
	includeDrafts bool
	minuteKey     string
}

type statsCacheKey struct {
	quarter       int
	query         string
	includeDrafts bool
	minuteKey     string
}

type matrixCacheKey struct {
	query         string
	includeDrafts bool
}

type avgCacheKey struct {
	quarter       int
	includeDrafts bool
}

type categoryCacheKey struct {
	quarter       int
	subject       string
	includeDrafts bool
}

type weeklyCacheKey struct {
	quarter       int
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

// viewCache memoizes expensive domain aggregations across 1-second Pomodoro View() ticks.
// Held by pointer inside Model so value-receiver View() methods populate and share it safely.
type viewCache struct {
	mu    sync.Mutex
	rev   uint64
	stamp diaryStamp

	dashboards    map[dashCacheKey]domain.DashboardSummary
	stats         map[statsCacheKey][]domain.SubjectStat
	categories    map[categoryCacheKey][]domain.CategoryStat
	matrices      map[matrixCacheKey][]domain.AnnualSubjectRow
	queues        map[dashCacheKey][]domain.ActionItem
	studies       map[string]domain.StudySummary
	averages      map[avgCacheKey]float64
	weeklies      map[weeklyCacheKey][]domain.WeeklyPoint
	heatmaps      map[heatmapCacheKey]domain.StudyHeatmap
	calendars     map[calendarCacheKey]domain.MonthCalendarData
	attendance    map[int]domain.AttendanceSummary
	overloads     map[string][]domain.DayLoad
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
	c.dashboards = make(map[dashCacheKey]domain.DashboardSummary)
	c.stats = make(map[statsCacheKey][]domain.SubjectStat)
	c.categories = make(map[categoryCacheKey][]domain.CategoryStat)
	c.matrices = make(map[matrixCacheKey][]domain.AnnualSubjectRow)
	c.queues = make(map[dashCacheKey][]domain.ActionItem)
	c.studies = make(map[string]domain.StudySummary)
	c.averages = make(map[avgCacheKey]float64)
	c.weeklies = make(map[weeklyCacheKey][]domain.WeeklyPoint)
	c.heatmaps = make(map[heatmapCacheKey]domain.StudyHeatmap)
	c.calendars = make(map[calendarCacheKey]domain.MonthCalendarData)
	c.attendance = make(map[int]domain.AttendanceSummary)
	c.overloads = make(map[string][]domain.DayLoad)
	c.conflicts = nil
	c.conflictsInit = false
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
	return now.In(time.Local).Format("2006-01-02 15:04")
}

func (c *viewCache) Metrics() (hits, misses uint64) {
	if c == nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses
}

func (c *viewCache) Dashboard(d *domain.Diary, quarter int, now time.Time, includeDrafts bool) domain.DashboardSummary {
	if c == nil {
		return d.Dashboard(quarter, now, includeDrafts)
	}
	key := dashCacheKey{quarter: quarter, includeDrafts: includeDrafts, minuteKey: cacheMinuteKey(now)}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.dashboards[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.Dashboard(quarter, now, includeDrafts)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.dashboards[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) SubjectStats(d *domain.Diary, quarter int, query string, includeDrafts bool, now time.Time) []domain.SubjectStat {
	if c == nil {
		return d.SubjectStats(quarter, query, includeDrafts, now)
	}
	key := statsCacheKey{quarter: quarter, query: query, includeDrafts: includeDrafts, minuteKey: cacheMinuteKey(now)}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.stats[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.SubjectStats(quarter, query, includeDrafts, now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.stats[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) CategoryStats(d *domain.Diary, quarter int, subject string, includeDrafts bool) []domain.CategoryStat {
	if c == nil {
		return d.CategoryStats(quarter, subject, includeDrafts)
	}
	key := categoryCacheKey{quarter: quarter, subject: subject, includeDrafts: includeDrafts}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.categories[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.CategoryStats(quarter, subject, includeDrafts)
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

func (c *viewCache) SmartQueue(d *domain.Diary, quarter int, includeDrafts bool, now time.Time) []domain.ActionItem {
	if c == nil {
		return d.SmartQueue(quarter, includeDrafts, now)
	}
	key := dashCacheKey{quarter: quarter, includeDrafts: includeDrafts, minuteKey: cacheMinuteKey(now)}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.queues[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.SmartQueue(quarter, includeDrafts, now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.queues[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) StudyAnalytics(d *domain.Diary, now time.Time) domain.StudySummary {
	if c == nil {
		return d.StudyAnalytics(now)
	}
	key := cacheMinuteKey(now)
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.studies[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.StudyAnalytics(now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.studies[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) OverallAverage(d *domain.Diary, quarter int, includeDrafts bool) float64 {
	if c == nil {
		return d.OverallAverage(quarter, includeDrafts)
	}
	key := avgCacheKey{quarter: quarter, includeDrafts: includeDrafts}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.averages[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.OverallAverage(quarter, includeDrafts)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.averages[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) WeeklyAverages(d *domain.Diary, quarter int, subject string, maxWeeks int, includeDrafts bool) []domain.WeeklyPoint {
	if c == nil {
		return d.WeeklyAverages(quarter, subject, maxWeeks, includeDrafts)
	}
	key := weeklyCacheKey{quarter: quarter, subject: subject, maxWeeks: maxWeeks, includeDrafts: includeDrafts}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.weeklies[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.WeeklyAverages(quarter, subject, maxWeeks, includeDrafts)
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
	key := heatmapCacheKey{weeks: weeks, subject: subject, minuteKey: cacheMinuteKey(now)}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.heatmaps[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.StudyHeatmap(now, weeks, subject)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.heatmaps[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) MonthCalendar(d *domain.Diary, year int, month time.Month, now time.Time) domain.MonthCalendarData {
	if c == nil {
		return d.MonthCalendar(year, month, now)
	}
	key := calendarCacheKey{year: year, month: month, todayKey: now.In(time.Local).Format("2006-01-02")}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.calendars[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.MonthCalendar(year, month, now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.calendars[key] = v
	}
	c.mu.Unlock()
	return v
}

func (c *viewCache) AttendanceAnalytics(d *domain.Diary, quarter int) domain.AttendanceSummary {
	if c == nil {
		return d.AttendanceAnalytics(quarter)
	}
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.attendance[quarter]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.AttendanceAnalytics(quarter)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.attendance[quarter] = v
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

func (c *viewCache) OverloadedDays(d *domain.Diary, now time.Time) []domain.DayLoad {
	if c == nil {
		return d.OverloadedDays(now)
	}
	key := cacheMinuteKey(now)
	c.mu.Lock()
	c.ensureFreshLocked(d)
	if v, ok := c.overloads[key]; ok {
		c.hits++
		c.mu.Unlock()
		return v
	}
	c.misses++
	c.mu.Unlock()

	v := d.OverloadedDays(now)
	c.mu.Lock()
	if c.stamp == makeDiaryStamp(d, c.rev) {
		c.overloads[key] = v
	}
	c.mu.Unlock()
	return v
}
