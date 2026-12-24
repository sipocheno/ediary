package domain

import (
	"testing"
	"time"
)

func TestTimeCalibrationAndWeekPlanner(t *testing.T) {
	now := time.Date(2026, 10, 12, 10, 0, 0, 0, time.UTC) // Monday
	cfg := DefaultSettings(now)
	cfg.UseTimeCalibration = true
	d := NewEmptyDiary("Cal", cfg, DefaultYearConfig("2026/2027"), now)

	// Two completed Math HWs where actual Pomodoro time is 2x estimate.
	for i := range 2 {
		id := d.AddHomework(HomeworkInput{Subject: "Math", Task: "HW", DueDate: "2026-10-10", EstMinutes: 30}, now)
		d.ToggleHomeworkByID(id, now)
		d.AddStudySession(StudySessionInput{
			Subject:     "Math",
			Minutes:     60,
			TargetKind:  TargetKindHW,
			TargetID:    id,
			CompletedAt: now.AddDate(0, 0, -i-1),
		}, now)
	}
	// Future session must be ignored.
	futID := d.AddHomework(HomeworkInput{Subject: "Math", Task: "Fut", DueDate: "2026-10-10", EstMinutes: 30}, now)
	d.ToggleHomeworkByID(futID, now)
	d.AddStudySession(StudySessionInput{
		Subject:     "Math",
		Minutes:     300,
		TargetKind:  TargetKindHW,
		TargetID:    futID,
		CompletedAt: now.AddDate(0, 0, 5),
	}, now)

	cal := d.ComputeTimeCalibration(now)
	if !cal.HasData || cal.Samples != 2 || cal.OverallRatio != 2.0 || cal.Recommendation != "underestimate" {
		t.Fatalf("unexpected calibration: %+v", cal)
	}

	// Active HW with 30m estimate should be calibrated to 60m in WeekStudyPlan.
	d.AddHomework(HomeworkInput{Subject: "Math", Task: "Active Cal", DueDate: "2026-10-15", EstMinutes: 30}, now)
	plan := d.ComputeWeekPlan(DefaultWeekPlanOptions(), 0, false, now)
	foundCal := false
	for _, day := range plan.Days {
		for _, b := range day.Blocks {
			if b.Title == "Active Cal" && b.Calibrated && b.Minutes == 60 {
				foundCal = true
			}
		}
	}
	if !foundCal {
		t.Fatalf("expected calibrated 60m block for Active Cal in plan: %+v", plan.Days)
	}
}

func TestWorkloadForecastAndMilestoneSubtasks(t *testing.T) {
	now := time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC)
	d := NewEmptyDiary("FC", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	hwID := d.AddHomework(HomeworkInput{Subject: "Physics", Task: "Big Lab", DueDate: "2026-10-25", EstMinutes: 120}, now)
	d.AddSubtaskWithMeta(hwID, "Data table", "2026-10-15", 30, now)
	d.AddSubtaskWithMeta(hwID, "Report draft", "2026-10-20", 45, now)
	d.AddExam(ExamInput{Subject: "Physics", Title: "Midterm", Date: "2026-10-15", Kind: "Test"}, now)
	d.AddHoliday(HolidayInput{Name: "Break", StartDate: "2026-10-22", EndDate: "2026-10-23"}, now)

	hw, _ := d.GetHomeworkByID(hwID)
	ms, ok := hw.NearestMilestone()
	if !ok || ms.DueDate != "2026-10-15" || ms.Title != "Data table" {
		t.Fatalf("unexpected nearest milestone: %+v ok=%v", ms, ok)
	}

	fc30 := BuildWorkloadForecast(d, now, 30, now)
	if len(fc30.Days) != 30 {
		t.Fatalf("expected 30 days, got %d", len(fc30.Days))
	}
	if fc30.Days[3].Date != "2026-10-15" || fc30.Days[3].Minutes < 90 {
		t.Fatalf("expected milestone + exam on 2026-10-15, got %+v", fc30.Days[3])
	}
	if !fc30.Days[10].IsHoliday {
		t.Fatalf("expected 2026-10-22 to be holiday")
	}

	fc60 := BuildWorkloadForecast(d, now, 60, now)
	if len(fc60.Days) != 60 {
		t.Fatalf("expected 60 days, got %d", len(fc60.Days))
	}

	// WeekStudyPlan splits milestone subtasks into standalone blocks.
	plan := d.ComputeWeekPlan(DefaultWeekPlanOptions(), 0, false, now)
	seenMS := 0
	for _, dy := range plan.Days {
		for _, b := range dy.Blocks {
			if b.TargetID == hwID && b.SubtaskID > 0 {
				seenMS++
			}
		}
	}
	for _, b := range plan.Unscheduled {
		if b.TargetID == hwID && b.SubtaskID > 0 {
			seenMS++
		}
	}
	if seenMS != 2 {
		t.Fatalf("expected 2 milestone blocks in WeekStudyPlan, got %d", seenMS)
	}
}

func TestLWWTombstonesAndUpdatedAtStamps(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	d := NewEmptyDiary("LWW", DefaultSettings(now), DefaultYearConfig("2026/2027"), now)

	gID := d.AddGrade(GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1}, now)
	if g, ok := d.GetGradeByID(gID); !ok || g.UpdatedAt.IsZero() {
		t.Fatalf("expected UpdatedAt on AddGrade: %+v", g)
	}
	t2 := now.Add(time.Minute)
	d.ToggleGradeDraftByID(gID, t2)
	if g, _ := d.GetGradeByID(gID); !g.UpdatedAt.Equal(t2) {
		t.Fatalf("expected UpdatedAt updated on ToggleGradeDraftByID: %v vs %v", g.UpdatedAt, t2)
	}

	rID := d.AddRemark(RemarkInput{Subject: "Math", Period: 1, Text: "No HW"}, now)
	if r, ok := d.GetRemarkByID(rID); !ok || r.UpdatedAt.IsZero() {
		t.Fatalf("expected UpdatedAt on AddRemark")
	}
	d.DeleteRemarkByID(rID, t2)

	aID := d.AddAttendance(AttendanceInput{Subject: "Math", Period: 1, Kind: AttendLate, Lessons: 1}, now)
	if a, ok := d.GetAttendanceByID(aID); !ok || a.UpdatedAt.IsZero() {
		t.Fatalf("expected UpdatedAt on AddAttendance")
	}
	d.DeleteAttendanceByID(aID, t2)

	lID := d.AddLesson(LessonInput{Day: 0, StartTime: "09:00", Subject: "Math"}, now)
	if l, ok := d.GetLessonByID(lID); !ok || l.UpdatedAt.IsZero() {
		t.Fatalf("expected UpdatedAt on AddLesson")
	}
	d.DeleteLessonByID(lID, t2)

	hwID := d.AddHomework(HomeworkInput{Subject: "Math", Task: "Done HW", DueDate: "2026-12-21"}, now)
	d.ToggleHomeworkByID(hwID, t2)
	if hw, _ := d.GetHomeworkByID(hwID); !hw.UpdatedAt.Equal(t2) {
		t.Fatalf("expected UpdatedAt on ToggleHomeworkByID")
	}
	d.ClearDoneHomeworks(t2.Add(time.Minute))

	exID := d.AddExam(ExamInput{Subject: "Math", Title: "Quiz", Date: "2026-12-25"}, now)
	d.DeleteExamByID(exID, t2)

	rcID := d.AddReviewCard(ReviewCardInput{Subject: "Math", Prompt: "2+2?", Answer: "4"}, now)
	d.DeleteReviewCardByID(rcID, t2)

	ssID := d.AddStudySession(StudySessionInput{Subject: "Math", Minutes: 25}, now)
	d.DeleteStudySessionByID(ssID, t2)

	wr := d.UpsertWeeklyReviewForWeek(WeeklyReviewInput{WeekStart: "2026-12-14", HealthScore: 80}, now)
	if wr.UpdatedAt.IsZero() {
		t.Fatalf("expected UpdatedAt on UpsertWeeklyReviewForWeek")
	}

	want := map[string]int{
		"remark":        rID,
		"attendance":    aID,
		"lesson":        lID,
		"homework":      hwID,
		"exam":          exID,
		"review_card":   rcID,
		"study_session": ssID,
	}
	got := make(map[string]int, len(d.Tombstones))
	for _, tb := range d.Tombstones {
		got[tb.EntityType] = tb.EntityID
	}
	for k, id := range want {
		if got[k] != id {
			t.Fatalf("missing tombstone %s:%d in %+v", k, id, d.Tombstones)
		}
	}
}
