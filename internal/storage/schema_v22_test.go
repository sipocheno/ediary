package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/domain"
)

func TestSchemaV21ToV22MigrationAndSyncUIDCollisionFreeMerge(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "v21_fixture.db")

	st, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("OpenSQLite seed: %v", err)
	}
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	if _, err := st.UpdateWithMeta(domain.OriginWeb, "seed", func(d *domain.Diary) error {
		d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now}, now)
		d.AddHomework(domain.HomeworkInput{Subject: "Math", Task: "HW1", DueDate: "2026-12-27"}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_ = st.Close()

	// Downgrade DB shape to v21 (no sync_uid columns, legacy sync_tombstones PK).
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, ddl := range []string{
		`DROP TABLE IF EXISTS sync_tombstones;`,
		`CREATE TABLE sync_tombstones (
			entity_type TEXT NOT NULL,
			entity_id   INTEGER NOT NULL,
			deleted_at  TEXT NOT NULL,
			PRIMARY KEY (entity_type, entity_id)
		);`,
		`INSERT INTO sync_tombstones(entity_type, entity_id, deleted_at) VALUES('grade', 99, '2026-12-26T12:00:00Z');`,
		`PRAGMA user_version = 21;`,
	} {
		if _, err := rawDB.Exec(ddl); err != nil {
			t.Fatalf("downgrade %s: %v", ddl, err)
		}
	}
	_ = rawDB.Close()

	// Read-only accepts v21.
	ro, err := OpenSQLiteReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly v21: %v", err)
	}
	roD, err := ro.Load()
	if err != nil || len(roD.Grades) != 1 || len(roD.Tombstones) != 1 {
		t.Fatalf("read-only v21 load unexpected: grades=%d tb=%d err=%v", len(roD.Grades), len(roD.Tombstones), err)
	}
	_ = ro.Close()

	// Writable migrates v21 -> v22 and preserves data.
	mig, err := OpenSQLite(dbPath, "ru")
	if err != nil {
		t.Fatalf("migrate v21->v22: %v", err)
	}
	defer mig.Close()
	if ver, _ := mig.schemaVersion(); ver != 22 {
		t.Fatalf("expected user_version=22, got %d", ver)
	}
	md, err := mig.Load()
	if err != nil {
		t.Fatalf("load migrated: %v", err)
	}
	if len(md.Grades) != 1 || md.Grades[0].SyncUID == "" {
		t.Fatalf("expected migrated grade to receive non-empty SyncUID, got %+v", md.Grades)
	}
	if len(md.Tombstones) != 1 || md.Tombstones[0].EntityID != 99 {
		t.Fatalf("expected legacy tombstone preserved, got %+v", md.Tombstones)
	}

	// Simulate two fresh devices both creating ID=1 offline with DIFFERENT content.
	cfg := domain.DefaultSettings(now)
	cfg.Language = "ru"
	devA := domain.NewEmptyDiary("A", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)
	devB := domain.NewEmptyDiary("B", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)
	devA.AddGrade(domain.GradeInput{Subject: "Алгебра", Value100: 500, Weight: 1, Period: 1, Date: now}, now)
	devB.AddGrade(domain.GradeInput{Subject: "Физика", Value100: 400, Weight: 1, Period: 1, Date: now}, now)
	devA.Normalize(now)
	devB.Normalize(now)
	if devA.Grades[0].ID != 1 || devB.Grades[0].ID != 1 {
		t.Fatalf("setup expected both ID=1")
	}
	if devA.Grades[0].SyncUID == devB.Grades[0].SyncUID {
		t.Fatalf("expected distinct SyncUIDs")
	}

	merged, rep := MergeDiariesLWW(devA, devB, now)
	if len(merged.Grades) != 2 || rep.Merged != 2 {
		t.Fatalf("expected BOTH ID=1 grades preserved without collision (plus merged Physics subject), got len=%d rep=%+v", len(merged.Grades), rep)
	}
	if merged.Grades[0].ID == merged.Grades[1].ID {
		t.Fatalf("expected merged grades to get distinct integer IDs, got %+v", merged.Grades)
	}

	// Deleting devA's grade #1 must NOT delete devB's unrelated grade (which also had ID=1!).
	devADel := devA.Clone()
	devADel.DeleteGradeByID(1, now.Add(time.Minute))
	if len(devADel.Tombstones) != 1 || devADel.Tombstones[0].EntityUID != devA.Grades[0].SyncUID {
		t.Fatalf("expected tombstone to capture EntityUID, got %+v", devADel.Tombstones)
	}
	mergedAfterDel, _ := MergeDiariesLWW(devADel, devB, now.Add(2*time.Minute))
	if len(mergedAfterDel.Grades) != 1 || mergedAfterDel.Grades[0].Subject != "Физика" {
		t.Fatalf("expected B's Physics grade to survive A's ID=1 tombstone, got %+v", mergedAfterDel.Grades)
	}
}

func TestMergeDiariesLWW_FKRemappingAndAuxiliaryTables(t *testing.T) {
	now := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	cfg := domain.DefaultSettings(now)
	cfg.Language = "ru"

	devA := domain.NewEmptyDiary("A", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)
	devB := domain.NewEmptyDiary("B", cfg, domain.DefaultYearConfig(cfg.OperationalYear), now)

	// Device A has grade #1 (Math), homework #1 (HW A).
	devA.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Weight: 1, Period: 1, Date: now}, now)
	devA.AddHomework(domain.HomeworkInput{Subject: "Math", Task: "HW A", DueDate: "2026-12-27"}, now)
	devA.Normalize(now)

	// Device B independently creates grade #1 (Physics), homework #1 (HW B),
	// a review card pointing to SourceGradeID=1, a study session pointing to TargetID=1 (hw),
	// and a subject with teacher metadata.
	devB.AddGrade(domain.GradeInput{Subject: "Physics", Value100: 400, Weight: 1, Period: 1, Date: now}, now)
	bHW := devB.AddHomework(domain.HomeworkInput{Subject: "Physics", Task: "HW B", DueDate: "2026-12-28"}, now)
	devB.AddReviewCard(domain.ReviewCardInput{Subject: "Physics", Prompt: "F=ma?", Answer: "Newton II", SourceGradeID: 1}, now)
	devB.AddStudySession(domain.StudySessionInput{Subject: "Physics", Minutes: 25, TargetKind: domain.TargetKindHW, TargetID: bHW, CompletedAt: now}, now)
	devB.UpsertSubjectMeta(domain.SubjectMetaInput{Name: "Physics", Teacher: "Иванов И.И."}, now.Add(time.Minute))
	devB.Normalize(now)

	merged, _ := MergeDiariesLWW(devA, devB, now)
	if len(merged.Grades) != 2 || len(merged.Homeworks) != 2 {
		t.Fatalf("expected 2 grades and 2 homeworks, got g=%d hw=%d", len(merged.Grades), len(merged.Homeworks))
	}

	var physGradeID, physHWID int
	for _, g := range merged.Grades {
		if g.Subject == "Physics" {
			physGradeID = g.ID
		}
	}
	for _, h := range merged.Homeworks {
		if h.Subject == "Physics" {
			physHWID = h.ID
		}
	}
	if len(merged.ReviewCards) != 1 || merged.ReviewCards[0].SourceGradeID != physGradeID {
		t.Fatalf("expected ReviewCard.SourceGradeID remapped to %d, got %+v", physGradeID, merged.ReviewCards)
	}
	if len(merged.StudySessions) != 1 || merged.StudySessions[0].TargetID != physHWID {
		t.Fatalf("expected StudySession.TargetID remapped to %d, got %+v", physHWID, merged.StudySessions)
	}
	foundTeacher := false
	for _, s := range merged.Subjects {
		if s.Name == "Physics" && s.Teacher == "Иванов И.И." {
			foundTeacher = true
		}
	}
	if !foundTeacher {
		t.Fatalf("expected merged Physics subject teacher metadata preserved, got %+v", merged.Subjects)
	}
}
