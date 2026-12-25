package service

import (
	"path/filepath"
	"testing"
	"time"

	"ediary/internal/domain"
	"ediary/internal/providers"
	"ediary/internal/storage"
)

func TestApplySyncBundleNonDestructiveAndFrozenProtection(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sync.db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	// Initialize diary and freeze period 1.
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.Local)
	d, err := st.Load()
	if err != nil {
		t.Fatalf("load diary: %v", err)
	}
	if err := st.Save(d); err != nil {
		t.Fatalf("save diary: %v", err)
	}

	acct, err := st.UpsertProviderAccount(storage.ProviderAccount{
		Provider:          "spb",
		ExternalAccountID: "edu-1",
		DisplayName:       "Анна Соколова",
		School:            "Школа №42",
		ClassName:         "10А",
		Enabled:           true,
		PollIntervalMin:   30,
		Status:            "connected",
	})
	if err != nil {
		t.Fatalf("upsert account: %v", err)
	}

	// First sync creates periods, holiday gap, subjects, grades, HW, attendance, remarks, schedule.
	bundle1 := providers.SyncBundle{
		Provider:     "spb",
		Profile:      providers.ExternalProfile{ExternalID: "edu-1", FullName: "Анна Соколова"},
		AcademicYear: "2026/2027",
		PeriodMode:   "quarters",
		DateFrom:     "2026-09-01",
		DateTo:       "2026-12-31",
		Periods: []providers.ExternalPeriod{
			{Index: 1, StartDate: "2026-09-01", EndDate: "2026-10-25"},
			{Index: 2, StartDate: "2026-11-05", EndDate: "2026-12-28"},
		},
		Subjects: []providers.ExternalSubject{
			{ExternalID: "sub-math", Name: "Алгебра", Teacher: "Иванова И.И."},
		},
		Grades: []providers.ExternalGrade{
			{ExternalID: "g1", SubjectID: "sub-math", SubjectName: "Алгебра", Value100: 500, RawValue: "5", Weight: 2.0, Category: domain.GradeCatTest, Date: "2026-09-15", PeriodIndex: 1},
			{ExternalID: "g2", SubjectID: "sub-math", SubjectName: "Алгебра", Value100: 400, RawValue: "4", Weight: 1.0, Category: domain.GradeCatClasswork, Date: "2026-11-06", PeriodIndex: 2},
		},
		Homeworks: []providers.ExternalHomework{
			{ExternalID: "hw1", SubjectID: "sub-math", SubjectName: "Алгебра", Task: "Стр. 10 №1-5", DueDate: "2026-11-12"},
		},
		Attendance: []providers.ExternalAttendance{
			{ExternalID: "att1", SubjectID: "sub-math", SubjectName: "Алгебра", Kind: domain.AttendAbsent, RawCode: "Н", Date: "2026-11-06", Lessons: 1, PeriodIndex: 2},
		},
		Remarks: []providers.ExternalRemark{
			{ExternalID: "rem1", SubjectID: "sub-math", SubjectName: "Алгебра", Text: "Забыла тетрадь", Date: "2026-11-06", PeriodIndex: 2},
		},
		Lessons: []providers.ExternalLesson{
			{ExternalID: "l1", Date: "2026-11-09", LessonNumber: 1, StartTime: "08:30", EndTime: "09:15", SubjectID: "sub-math", SubjectName: "Алгебра", Room: "201"},
			{ExternalID: "l2", Date: "2026-11-16", LessonNumber: 1, StartTime: "08:30", EndTime: "09:15", SubjectID: "sub-math", SubjectName: "Алгебра", Room: "305"},
		},
	}

	res1, err := ApplySyncBundle(st, acct.ID, bundle1, SyncOptions{Now: now, AllowDeleteMissing: true})
	if err != nil {
		t.Fatalf("sync1 failed: %v", err)
	}
	if res1.AddedGrades != 2 || res1.AddedHomeworks != 1 || res1.AddedAttendance != 1 || res1.AddedRemarks != 1 || res1.AddedHolidays != 1 {
		t.Fatalf("unexpected res1: %+v", res1)
	}

	// User modifies HW locally (marks Done, adds tag, subtask, EstMinutes), and freezes Period 1.
	_, err = st.Update(func(d *domain.Diary) error {
		if d.Owner != "Анна Соколова" {
			t.Fatalf("expected owner auto-filled, got %q", d.Owner)
		}
		if len(d.Homeworks) != 1 {
			t.Fatalf("expected 1 homework, got %d", len(d.Homeworks))
		}
		hwID := d.Homeworks[0].ID
		d.Homeworks[0].Done = true
		d.Homeworks[0].Tags = []string{"важно"}
		d.Homeworks[0].EstMinutes = 40
		d.AddSubtask(hwID, "Черновик", now)
		if _, ok := d.FreezePeriodForYear("2026/2027", 1, now); !ok {
			t.Fatalf("failed to freeze period 1")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("user local edit failed: %v", err)
	}

	// Second sync:
	// - renames subject "Алгебра" -> "Алгебра и начала анализа" (same sub-math ID -> must NOT duplicate)
	// - tries to change g1 in FROZEN period 1 (must be skipped!)
	// - edits g2 in period 2 from 4 -> 5 (retroactive teacher edit!)
	// - updates hw1 text (must preserve Done, Tags, EstMinutes, Subtasks!)
	bundle2 := bundle1
	bundle2.Subjects = []providers.ExternalSubject{
		{ExternalID: "sub-math", Name: "Алгебра и начала анализа", Teacher: "Иванова И.И."},
	}
	bundle2.Grades = []providers.ExternalGrade{
		{ExternalID: "g1", SubjectID: "sub-math", SubjectName: "Алгебра и начала анализа", Value100: 200, RawValue: "2", Weight: 2.0, Category: domain.GradeCatTest, Date: "2026-09-15", PeriodIndex: 1},
		{ExternalID: "g2", SubjectID: "sub-math", SubjectName: "Алгебра и начала анализа", Value100: 500, RawValue: "5", Weight: 1.0, Category: domain.GradeCatClasswork, Date: "2026-11-06", PeriodIndex: 2},
	}
	bundle2.Homeworks = []providers.ExternalHomework{
		{ExternalID: "hw1", SubjectID: "sub-math", SubjectName: "Алгебра и начала анализа", Task: "Стр. 10 №1-8 (обновлено)", DueDate: "2026-11-12", Link: "https://example.org/hw"},
	}

	res2, err := ApplySyncBundle(st, acct.ID, bundle2, SyncOptions{Now: now.Add(time.Hour), AllowDeleteMissing: true})
	if err != nil {
		t.Fatalf("sync2 failed: %v", err)
	}
	if res2.SkippedFrozen != 1 {
		t.Fatalf("expected 1 skipped frozen grade, got %+v", res2)
	}
	if res2.UpdatedGrades != 1 || res2.UpdatedHomeworks != 1 {
		t.Fatalf("expected 1 updated grade and 1 updated HW, got %+v", res2)
	}

	after, err := st.Load()
	if err != nil {
		t.Fatalf("reload diary: %v", err)
	}
	if len(after.Subjects) != 1 || after.Subjects[0].Name != "Алгебра и начала анализа" {
		t.Fatalf("expected 1 renamed subject without duplicates, got %+v", after.Subjects)
	}
	// Verify frozen g1 kept 500 (not 200) and g2 updated to 500
	for _, gr := range after.Grades {
		if gr.Period == 1 && gr.Value100 != 500 {
			t.Fatalf("frozen period grade was mutated! got %+v", gr)
		}
		if gr.Period == 2 && gr.Value100 != 500 {
			t.Fatalf("period 2 grade should update to 500, got %+v", gr)
		}
	}
	// Verify local HW user state preserved!
	hw := after.Homeworks[0]
	if !hw.Done || hw.EstMinutes != 40 || len(hw.Tags) != 1 || hw.Tags[0] != "важно" || len(hw.Subtasks) != 1 {
		t.Fatalf("local HW state was overwritten: %+v", hw)
	}
	if hw.Task != "Стр. 10 №1-8 (обновлено)" || hw.Link != "https://example.org/hw" {
		t.Fatalf("expected HW text/link updated, got %+v", hw)
	}

	// Verify Undo rolls back the sync in 1 click!
	if _, err := st.RestoreUndo(storage.RestoreUndoOptions{ExpectedOrigin: domain.OriginSync}); err != nil {
		t.Fatalf("rollback [SYNC] undo failed: %v", err)
	}
	reverted, _ := st.Load()
	if reverted.Homeworks[0].Task != "Стр. 10 №1-5" {
		t.Fatalf("expected HW text reverted after undo, got %q", reverted.Homeworks[0].Task)
	}
}
