package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ediary/internal/domain"
)

func FuzzEncryptedSyncAndMerge(f *testing.F) {
	seeds := []struct {
		blob   []byte
		taskA  string
		taskB  string
		deltaA int
		deltaB int
		delB   bool
	}{
		{[]byte(""), "HW A", "HW B", 1, 2, false},
		{[]byte("corrupt-not-a-packet"), "Task", "Task2", 5, 1, true},
		{[]byte{0, 1, 2, 3, 4, 5}, "ДЗ кириллица", "HW", 0, 0, false},
	}
	for _, s := range seeds {
		f.Add(s.blob, s.taskA, s.taskB, s.deltaA, s.deltaB, s.delB)
	}
	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, blob []byte, taskA, taskB string, deltaA, deltaB int, delB bool) {
		// Corrupted/truncated packets must fail gracefully without panicking.
		_, _ = DecryptBytes(blob, "pw")

		// Clamp time offsets to avoid overflow.
		if deltaA < -1000 || deltaA > 1000 {
			deltaA = 0
		}
		if deltaB < -1000 || deltaB > 1000 {
			deltaB = 0
		}
		tA := base.Add(time.Duration(deltaA) * time.Minute)
		tB := base.Add(time.Duration(deltaB) * time.Minute)

		a := domain.NewEmptyDiary("A", domain.DefaultSettings(base), domain.DefaultYearConfig("2026/2027"), base)
		b := domain.NewEmptyDiary("B", domain.DefaultSettings(base), domain.DefaultYearConfig("2026/2027"), base)
		a.AddHomework(domain.HomeworkInput{Subject: "Math", Task: taskA, DueDate: "2026-12-25"}, tA)
		b.AddHomework(domain.HomeworkInput{Subject: "Math", Task: taskB, DueDate: "2026-12-25"}, tB)
		if delB {
			b.DeleteHomeworkByID(1, tB.Add(time.Second))
		}
		ab, _ := MergeDiariesLWW(a, b, base)
		ba, _ := MergeDiariesLWW(b, a, base)
		if len(ab.Homeworks) != len(ba.Homeworks) {
			t.Fatalf("non-commutative homework count: ab=%d ba=%d (delB=%v tA=%v tB=%v)", len(ab.Homeworks), len(ba.Homeworks), delB, tA, tB)
		}
	})
}

func FuzzCSVImport(f *testing.F) {
	seeds := []string{
		"Subject,Grade,Weight,Date,Comment\nMath,5,1,2026-12-01,Test\n",
		"Предмет;Оценка;Вес;Дата\nМатематика;4,5;2;01.12.2026\n",
		"sep=;\nMath;5;1;\"bad quote",
		"\xff\xfeinvalid-utf8\t5\t1",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, data []byte) {
		p := filepath.Join(t.TempDir(), "fuzz.csv")
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return
		}
		_, _ = ImportGradesCSVDetailed(p, domain.Scale5, domain.PeriodModeQuarters, 1, nil, now)
	})
}

func FuzzICSImport(f *testing.F) {
	seeds := []string{
		"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:Math\r\nDTSTART:20261224T090000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
		"BEGIN:VTIMEZONE\r\nTZID:Custom\r\nTZOFFSETTO:+0300\r\nEND:VTIMEZONE\r\n",
		"garbage\r\n folded line\r\nSUMMARY:a\\,b\\;c\\nd",
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p := filepath.Join(t.TempDir(), "fuzz.ics")
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return
		}
		_, _ = ImportICS(p)
	})
}
