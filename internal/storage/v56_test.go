package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

func TestEncryptedSyncLWWTombstonesAndGFS(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	syncDir := filepath.Join(dir, "sync")
	dbA := filepath.Join(dir, "a.db")
	dbB := filepath.Join(dir, "b.db")

	stA, err := OpenSQLite(dbA, "en")
	if err != nil {
		t.Fatalf("OpenSQLite A: %v", err)
	}
	defer stA.Close()
	stB, err := OpenSQLite(dbB, "en")
	if err != nil {
		t.Fatalf("OpenSQLite B: %v", err)
	}
	defer stB.Close()

	// Seed device A with HW #1 and HW #2 plus remark, attendance, and lesson, then sync to packet.
	if _, err := stA.UpdateWithMeta(domain.OriginTUI, "seed A", func(d *domain.Diary) error {
		d.AddHomework(domain.HomeworkInput{Subject: "Math", Task: "Old task", DueDate: "2026-12-22"}, now)
		d.AddHomework(domain.HomeworkInput{Subject: "Physics", Task: "Delete me", DueDate: "2026-12-23"}, now)
		d.AddRemark(domain.RemarkInput{Subject: "Math", Period: 1, Text: "Initial remark"}, now)
		d.AddAttendance(domain.AttendanceInput{Subject: "Math", Period: 1, Kind: domain.AttendLate, Lessons: 1}, now)
		d.AddLesson(domain.LessonInput{Day: 0, StartTime: "09:00", Subject: "Math"}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed A: %v", err)
	}

	if rep, err := SyncEncryptedDir(stA, syncDir, "secret123", false, now); err != nil || !rep.CreatedPacket {
		t.Fatalf("initial sync A: %+v err=%v", rep, err)
	}

	// Device B merges from A, updates HW #1 newer, deletes HW #2 and remark #1 (tombstones), updates attendance & lesson.
	if _, err := SyncEncryptedDir(stB, syncDir, "secret123", false, now.Add(time.Minute)); err != nil {
		t.Fatalf("initial sync B: %v", err)
	}
	later := now.Add(5 * time.Minute)
	if _, err := stB.UpdateWithMeta(domain.OriginTUI, "edit B", func(d *domain.Diary) error {
		d.Homeworks[0].Task = "Updated on B"
		d.Homeworks[0].UpdatedAt = later
		d.DeleteHomeworkByID(2, later)
		d.DeleteRemarkByID(1, later)
		d.CycleAttendanceKindByID(1, later)
		d.UpdateLessonByID(1, domain.LessonInput{Day: 0, StartTime: "09:00", Subject: "Math", Room: "305"}, later)
		return nil
	}); err != nil {
		t.Fatalf("edit B: %v", err)
	}
	if _, err := SyncEncryptedDir(stB, syncDir, "secret123", false, later); err != nil {
		t.Fatalf("push B: %v", err)
	}

	// Device A pulls B -> HW #1 updated, HW #2 and remark #1 deleted via tombstone, attendance & lesson updated!
	repA, err := SyncEncryptedDir(stA, syncDir, "secret123", false, later.Add(time.Minute))
	if err != nil {
		t.Fatalf("pull A: %v", err)
	}
	if repA.Updated == 0 || repA.Deleted == 0 {
		t.Fatalf("expected updated & deleted in merge report, got %+v", repA)
	}
	gotA, _ := stA.Load()
	if len(gotA.Homeworks) != 1 || gotA.Homeworks[0].Task != "Updated on B" {
		t.Fatalf("unexpected merged homeworks on A: %+v", gotA.Homeworks)
	}
	if len(gotA.Remarks) != 0 {
		t.Fatalf("expected remark deleted via tombstone on A, got %+v", gotA.Remarks)
	}
	if len(gotA.Attendance) != 1 || gotA.Attendance[0].Kind == domain.AttendLate {
		t.Fatalf("expected attendance updated on A, got %+v", gotA.Attendance)
	}
	if len(gotA.Schedule) != 1 || gotA.Schedule[0].Room != "305" {
		t.Fatalf("expected lesson room 305 on A, got %+v", gotA.Schedule)
	}

	// Test GFS rotation over 60 synthetic daily backups.
	bkDir := filepath.Join(dir, "gfs")
	_ = os.MkdirAll(bkDir, 0o755)
	for i := range 60 {
		ts := now.AddDate(0, 0, -i)
		p := filepath.Join(bkDir, fmt.Sprintf("diary_%s_12-00-00.db", ts.Format("2006-01-02")))
		_ = os.WriteFile(p, []byte("x"), 0o600)
		_ = os.Chtimes(p, ts, ts)
	}
	PruneBackupsGFS(bkDir, "diary_", ".db", 5, 7, 4)
	entries, _ := os.ReadDir(bkDir)
	if len(entries) < 7 || len(entries) > 12 {
		t.Fatalf("expected GFS to keep ~7-11 distinct daily/weekly snapshots, got %d", len(entries))
	}

	// Test status-bar compact format.
	bar := FormatConsoleSummaryBar(gotA, 0, now, false, 3, i18n.Get("ru"))
	if !strings.Contains(bar, "ДЗ: 1") {
		t.Fatalf("unexpected bar output: %q", bar)
	}
}

func buildHeavyDiaryForBench(now time.Time) *domain.Diary {
	years := []string{"2022/2023", "2023/2024", "2024/2025", "2025/2026", "2026/2027"}
	subjects := []string{"Math", "Physics", "CS", "History", "Biology", "Chemistry", "English", "Literature", "Geography", "Economics"}
	cfg := domain.DefaultSettings(now)
	cfg.OperationalYear = years[len(years)-1]
	d := domain.NewEmptyDiary("Bench", cfg, domain.DefaultYearConfig(years[len(years)-1]), now)
	for _, yr := range years {
		d.EnsureAcademicYear(yr, now)
	}
	for i := range 5000 {
		d.Grades = append(d.Grades, domain.Grade{
			ID: i + 1, AcademicYear: years[i%len(years)], Subject: subjects[i%len(subjects)],
			Value100: 300 + (i%3)*100, Weight: 1.0, Period: (i % 4) + 1, Date: now.AddDate(0, 0, -(i % 120)),
		})
	}
	for i := range 1000 {
		d.Homeworks = append(d.Homeworks, domain.Homework{
			ID: i + 1, AcademicYear: years[i%len(years)], Subject: subjects[i%len(subjects)],
			Task: fmt.Sprintf("Assignment #%d", i+1), DueDate: now.AddDate(0, 0, (i%45)-10).Format("2006-01-02"),
			Done: i%3 == 0, EstMinutes: 30, Created: now.AddDate(0, 0, -(i % 60)),
			Subtasks: []domain.Subtask{{ID: 1, Title: "Part A", Done: i%2 == 0, DueDate: now.AddDate(0, 0, i%20).Format("2006-01-02"), EstMinutes: 15}},
		})
	}
	for i := range 500 {
		d.ReviewCards = append(d.ReviewCards, domain.ReviewCard{
			ID: i + 1, AcademicYear: cfg.OperationalYear, Subject: subjects[i%len(subjects)],
			Prompt: fmt.Sprintf("Q {{a%d}}", i), Answer: fmt.Sprintf("A %d", i),
			EaseFactor: domain.DefaultSM2Ease, NextReview: now.AddDate(0, 0, (i%14)-3).Format("2006-01-02"), CreatedAt: now,
		})
	}
	for i := range 1000 {
		d.StudySessions = append(d.StudySessions, domain.StudySession{
			ID: i + 1, AcademicYear: years[i%len(years)], Subject: subjects[i%len(subjects)],
			Minutes: 25, CompletedAt: now.AddDate(0, 0, -(i % 180)),
		})
	}
	d.Normalize(now)
	return d
}

func BenchmarkSQLiteLoadHeavy(b *testing.B) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	dbPath := filepath.Join(b.TempDir(), "heavy.db")
	st, err := OpenSQLite(dbPath, "en")
	if err != nil {
		b.Fatalf("OpenSQLite: %v", err)
	}
	defer st.Close()
	if err := st.Save(buildHeavyDiaryForBench(now)); err != nil {
		b.Fatalf("Save heavy: %v", err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := st.Load(); err != nil {
			b.Fatalf("Load: %v", err)
		}
	}
}
