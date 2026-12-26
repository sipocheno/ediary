package storage

import (
	"testing"
	"time"

	"ediary/internal/domain"
)

func TestMergeDiariesLWW_ThreeDevicesAndTombstones(t *testing.T) {
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	makeBase := func() *domain.Diary {
		d := domain.NewEmptyDiary("Alice", domain.DefaultSettings(t0), domain.DefaultYearConfig("2026/2027"), t0)
		d.Grades = []domain.Grade{
			{ID: 1, SyncUID: "uid-g1", AcademicYear: "2026/2027", Subject: "Math", Value100: 400, Weight: 1, Period: 1, Date: t0, UpdatedAt: t0},
			{ID: 2, SyncUID: "uid-g2", AcademicYear: "2026/2027", Subject: "Physics", Value100: 300, Weight: 1, Period: 1, Date: t0, UpdatedAt: t0},
		}
		d.Homeworks = []domain.Homework{
			{ID: 10, SyncUID: "uid-hw10", AcademicYear: "2026/2027", Subject: "Math", Task: "Old task", DueDate: "2026-12-22", UpdatedAt: t0},
		}
		return d
	}

	devA := makeBase()
	devB := makeBase()
	devC := makeBase()

	// Device A edits grade #1 at t0 + 10m
	devA.Grades[0].Value100 = 500
	devA.Grades[0].UpdatedAt = t0.Add(10 * time.Minute)

	// Device B deletes grade #2 via tombstone at t0 + 5m, adds grade #3
	devB.RecordTombstone("grade", 2, t0.Add(5*time.Minute))
	devB.Grades = devB.Grades[:1]
	devB.Grades = append(devB.Grades, domain.Grade{
		ID: 3, SyncUID: "uid-g3", AcademicYear: "2026/2027", Subject: "History", Value100: 500, Weight: 1, Period: 1, Date: t0, UpdatedAt: t0.Add(7 * time.Minute),
	})

	// Device C has clock skew (+30m) and edits homework #10
	devC.Homeworks[0].Task = "Updated from C"
	devC.Homeworks[0].Done = true
	devC.Homeworks[0].UpdatedAt = t0.Add(30 * time.Minute)

	// Merge A <- B <- C
	m1, _ := MergeDiariesLWW(devA, devB, t0.Add(time.Hour))
	mABC, _ := MergeDiariesLWW(m1, devC, t0.Add(time.Hour))

	// Merge in reverse order C <- B <- A to verify commutativity.
	m2, _ := MergeDiariesLWW(devC, devB, t0.Add(time.Hour))
	mCBA, _ := MergeDiariesLWW(m2, devA, t0.Add(time.Hour))

	// Check both convergences match!
	for name, m := range map[string]*domain.Diary{"ABC": mABC, "CBA": mCBA} {
		var found1, found2, found3 bool
		for _, g := range m.Grades {
			switch g.ID {
			case 1:
				found1 = true
				if g.Value100 != 500 {
					t.Fatalf("%s: grade #1 expected 500 (A's newer edit), got %d", name, g.Value100)
				}
			case 2:
				found2 = true
			case 3:
				found3 = true
			}
		}
		if !found1 || found2 || !found3 {
			t.Fatalf("%s: unexpected grades presence: g1=%v g2(deleted)=%v g3=%v", name, found1, found2, found3)
		}
		if len(m.Homeworks) != 1 || m.Homeworks[0].Task != "Updated from C" || !m.Homeworks[0].Done {
			t.Fatalf("%s: expected homework #10 update from C to win, got %+v", name, m.Homeworks)
		}
	}

	// Idempotency: merging a diary with itself yields zero conflicts/updates/deletes.
	idem, rep := MergeDiariesLWW(mABC, mABC, t0.Add(time.Hour))
	if rep.Merged != 0 || rep.Updated != 0 || rep.Deleted != 0 || rep.ConflictsResolved != 0 {
		t.Fatalf("expected idempotent self-merge, got %+v", rep)
	}
	if len(idem.Grades) != len(mABC.Grades) {
		t.Fatalf("idempotent merge altered grade count")
	}
}

func FuzzMergeDiariesLWW_IdempotentAndTombstoneSafe(f *testing.F) {
	f.Add(int64(10), int64(20), int64(15), 500, 400, true)
	f.Add(int64(30), int64(10), int64(5), 300, 500, false)
	f.Add(int64(0), int64(0), int64(100), 400, 200, true)

	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, offA, offB, offDel int64, valA, valB int, doDel bool) {
		clamp := func(v int64) int64 {
			if v < -10000 {
				return -10000
			}
			if v > 10000 {
				return 10000
			}
			return v
		}
		tA := base.Add(time.Duration(clamp(offA)) * time.Second)
		tB := base.Add(time.Duration(clamp(offB)) * time.Second)
		tDel := base.Add(time.Duration(clamp(offDel)) * time.Second)

		if valA <= 0 {
			valA = 100
		}
		if valB <= 0 {
			valB = 100
		}

		dA := domain.NewEmptyDiary("A", domain.DefaultSettings(base), domain.DefaultYearConfig("2026/2027"), base)
		dB := domain.NewEmptyDiary("B", domain.DefaultSettings(base), domain.DefaultYearConfig("2026/2027"), base)
		dA.Grades = []domain.Grade{{ID: 1, SyncUID: "fuzz-g1", AcademicYear: "2026/2027", Subject: "Math", Value100: valA, Weight: 1, Period: 1, Date: base, UpdatedAt: tA}}
		dB.Grades = []domain.Grade{{ID: 1, SyncUID: "fuzz-g1", AcademicYear: "2026/2027", Subject: "Math", Value100: valB, Weight: 1, Period: 1, Date: base, UpdatedAt: tB}}
		if doDel {
			dB.RecordTombstone("grade", 1, tDel)
		}

		merged, _ := MergeDiariesLWW(dA, dB, base.Add(time.Hour))
		// Verify tombstone dominance when strictly newer than both record updates.
		newest := tA
		if tB.After(newest) {
			newest = tB
		}
		if doDel && tDel.After(newest) && len(merged.Grades) != 0 {
			t.Fatalf("tombstone at %v > newest %v must delete record, got %+v", tDel, newest, merged.Grades)
		}

		// Verify strict idempotency on repeated merge.
		merged2, rep := MergeDiariesLWW(merged, merged, base.Add(time.Hour))
		if rep.Updated != 0 || rep.Merged != 0 || rep.Deleted != 0 || len(merged2.Grades) != len(merged.Grades) {
			t.Fatalf("merge is not idempotent: rep=%+v", rep)
		}
	})
}
