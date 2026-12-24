package domain

import (
	"fmt"
	"testing"
	"time"
)

// BuildHeavySyntheticDiary generates a deterministic large diary for performance benchmarking
// (5 academic years, 5000+ grades, 1000+ HWs with subtasks, 500+ review cards, 1000+ sessions).
func BuildHeavySyntheticDiary(now time.Time) *Diary {
	if now.IsZero() {
		now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	}
	years := []string{"2022/2023", "2023/2024", "2024/2025", "2025/2026", "2026/2027"}
	subjects := []string{"Math", "Physics", "CS", "History", "Biology", "Chemistry", "English", "Literature", "Geography", "Economics"}
	cfg := DefaultSettings(now)
	cfg.OperationalYear = years[len(years)-1]
	d := NewEmptyDiary("Bench", cfg, DefaultYearConfig(years[len(years)-1]), now)

	for _, yr := range years {
		d.EnsureAcademicYear(yr, now)
	}
	// 5000 grades (1000 per year)
	for i := range 5000 {
		yr := years[i%len(years)]
		d.Grades = append(d.Grades, Grade{
			ID:           i + 1,
			AcademicYear: yr,
			Subject:      subjects[i%len(subjects)],
			Value100:     300 + (i%3)*100,
			Weight:       1.0,
			Period:       (i % 4) + 1,
			Date:         now.AddDate(0, 0, -(i % 120)),
		})
	}
	// 1000 homeworks with subtasks
	for i := range 1000 {
		yr := years[i%len(years)]
		d.Homeworks = append(d.Homeworks, Homework{
			ID:           i + 1,
			AcademicYear: yr,
			Subject:      subjects[i%len(subjects)],
			Task:         fmt.Sprintf("Assignment #%d", i+1),
			DueDate:      now.AddDate(0, 0, (i%45)-10).Format("2006-01-02"),
			Done:         i%3 == 0,
			EstMinutes:   30,
			Subtasks: []Subtask{
				{ID: 1, Title: "Part A", Done: i%2 == 0, DueDate: now.AddDate(0, 0, i%20).Format("2006-01-02"), EstMinutes: 15},
			},
			Created: now.AddDate(0, 0, -(i % 60)),
		})
	}
	// 500 review cards
	for i := range 500 {
		d.ReviewCards = append(d.ReviewCards, ReviewCard{
			ID:           i + 1,
			AcademicYear: cfg.OperationalYear,
			Subject:      subjects[i%len(subjects)],
			Prompt:       fmt.Sprintf("Question {{ans%d}}", i),
			Answer:       fmt.Sprintf("Answer %d", i),
			EaseFactor:   DefaultSM2Ease,
			NextReview:   now.AddDate(0, 0, (i%14)-3).Format("2006-01-02"),
			CreatedAt:    now,
		})
	}
	// 1000 focus sessions
	for i := range 1000 {
		d.StudySessions = append(d.StudySessions, StudySession{
			ID:           i + 1,
			AcademicYear: years[i%len(years)],
			Subject:      subjects[i%len(subjects)],
			Minutes:      25,
			CompletedAt:  now.AddDate(0, 0, -(i % 180)),
		})
	}
	d.Normalize(now)
	return d
}

func BenchmarkDiaryStatsHeavy(b *testing.B) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	d := BuildHeavySyntheticDiary(now)
	b.ResetTimer()
	for b.Loop() {
		_ = d.SubjectStats(0, "", false, now)
	}
}

func BenchmarkWeekStudyPlanHeavy(b *testing.B) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	d := BuildHeavySyntheticDiary(now)
	opts := DefaultWeekPlanOptions()
	b.ResetTimer()
	for b.Loop() {
		_ = d.ComputeWeekPlan(opts, 0, false, now)
	}
}

func BenchmarkWorkloadForecastHeavy(b *testing.B) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	d := BuildHeavySyntheticDiary(now)
	b.ResetTimer()
	for b.Loop() {
		_ = BuildWorkloadForecast(d, now, 60, now)
	}
}

func BenchmarkGlobalSearchHeavy(b *testing.B) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	d := BuildHeavySyntheticDiary(now)
	b.ResetTimer()
	for b.Loop() {
		_ = d.GlobalSearch("Assignment", now)
	}
}
