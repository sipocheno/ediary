package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

func newTestCLIApp(out, errBuf *bytes.Buffer, now time.Time) *cliApp {
	app := newCLIApp(out, errBuf)
	app.cfg = config.Default()
	app.cfgStatus = config.LoadStatus{}
	app.now = func() time.Time { return now }
	app.getenv = func(string) string { return "" }
	return app
}

func TestCLIReadOnlyErrorsOnMissingAndYearHasNoSideEffect(t *testing.T) {
	dir := t.TempDir()
	missingDB := filepath.Join(dir, "missing.db")
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	var out, errBuf bytes.Buffer
	app := newTestCLIApp(&out, &errBuf, fixedNow)

	if code := app.run([]string{"-file", missingDB, "-summary"}); code == 0 {
		t.Fatalf("expected non-zero exit code for -summary on missing file")
	}
	if storage.FileExists(missingDB) {
		t.Fatalf("-summary must never create a missing database file")
	}

	errBuf.Reset()
	if code := app.run([]string{"-file", missingDB, "-backup"}); code == 0 || storage.FileExists(missingDB) {
		t.Fatalf("-backup on missing file should fail without creating DB")
	}

	dbPath := filepath.Join(dir, "diary.db")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-quick-grade", "Math:5:2:@test Unit test"}); code != 0 {
		t.Fatalf("quick-grade failed: %s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-period", "4", "-quick-grade", "History:4:1:Old mark"}); code != 0 {
		t.Fatalf("quick-grade in archive year failed: %s", errBuf.String())
	}

	ro, err := storage.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenReadOnly failed: %v", err)
	}
	loaded, err := ro.Load()
	_ = ro.Close()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.ActiveYear() != "2026/2027" {
		t.Fatalf("-year flag mutated stored ActiveYear: got %q want 2026/2027", loaded.ActiveYear())
	}

	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-period", "9", "-summary"}); code == 0 {
		t.Fatalf("expected invalid -period 9 to fail in -summary")
	}
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-period", "9", "-quick-grade", "Math:5"}); code == 0 {
		t.Fatalf("expected invalid -period 9 to fail in -quick-grade")
	}

	csvPath := filepath.Join(dir, "export.csv")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-export", csvPath, "-summary"}); code != 0 {
		t.Fatalf("combined -export -summary failed: %s", errBuf.String())
	}
	if !storage.FileExists(csvPath) || !strings.Contains(out.String(), "History") {
		t.Fatalf("combined -export -summary missed output: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-import-csv", csvPath, "-skip-duplicates"}); code != 0 {
		t.Fatalf("-import-csv failed: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "Imported 0") || !strings.Contains(out.String(), "duplicates") {
		t.Fatalf("expected 0 imported and duplicates skipped, got: %s", out.String())
	}
}

func TestCLIAddHWAddExamSummaryJSONImportICSAndConfigGoals(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cfg_default.db")
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	var out, errBuf bytes.Buffer
	app := newTestCLIApp(&out, &errBuf, fixedNow)
	app.cfg.DefaultDB = dbPath
	app.cfg.FocusGoalDailyMin = 90
	app.cfg.FocusGoalWeeklyMin = 450
	app.cfgStatus.Warning = "invalid config test warning"

	code := app.run([]string{
		"-add-hw", "Mathematics:+3d:! @weekly Solve problems: ch. 4",
		"-add-exam", "Physics:2026-12-25:Exam:room:212 Mechanics: final",
		"-summary", "-format", "json",
	})
	if code != 0 {
		t.Fatalf("CLI -add-hw/-add-exam/-summary -format json failed: %s", errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "invalid config test warning") {
		t.Fatalf("expected config warning on stderr, got: %q", errBuf.String())
	}

	lines := strings.Split(out.String(), "\n")
	jsonStart := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "{") {
			jsonStart = i
			break
		}
	}
	if jsonStart < 0 {
		t.Fatalf("expected JSON summary in stdout, got:\n%s", out.String())
	}
	var sum storage.ConsoleSummaryJSON
	if err := json.Unmarshal([]byte(strings.Join(lines[jsonStart:], "\n")), &sum); err != nil {
		t.Fatalf("failed to parse JSON summary: %v", err)
	}
	if sum.FocusDailyGoalMin != 90 || sum.FocusWeeklyGoalMin != 450 {
		t.Fatalf("new CLI DB did not apply config focus goals: daily=%d weekly=%d", sum.FocusDailyGoalMin, sum.FocusWeeklyGoalMin)
	}

	icsPath := filepath.Join(dir, "cal.ics")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-export", icsPath}); code != 0 {
		t.Fatalf("export ICS failed: %s", errBuf.String())
	}

	db2 := filepath.Join(dir, "imported_ics.db")
	st2, err := storage.OpenSQLite(db2, "en")
	if err != nil {
		t.Fatalf("open db2: %v", err)
	}
	emptyD := domain.NewEmptyDiary("Clean", domain.DefaultSettings(fixedNow), domain.DefaultYearConfig("2026/2027"), fixedNow)
	emptyD.BellSchedule = nil
	if err := st2.Save(emptyD); err != nil {
		_ = st2.Close()
		t.Fatalf("save empty db2: %v", err)
	}
	_ = st2.Close()

	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", db2, "-import-ics", icsPath}); code != 0 {
		t.Fatalf("-import-ics failed: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "Imported from ICS:") {
		t.Fatalf("unexpected -import-ics output: %s", out.String())
	}

	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-summary", "-format", "yaml"}); code == 0 {
		t.Fatalf("expected invalid -format yaml to fail")
	}
}

func TestCLIBotFlagsValidationUnpairAndServiceGeneration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "bot.db")
	pctDBPath := filepath.Join(dir, "my%20bot.db")
	jsonPath := filepath.Join(dir, "diary.json")
	fixedNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

	var out, errBuf bytes.Buffer
	app := newTestCLIApp(&out, &errBuf, fixedNow)

	// 1. -bot must reject JSON storage.
	if code := app.run([]string{"-file", jsonPath, "-bot"}); code == 0 || !strings.Contains(errBuf.String(), "SQLite") {
		t.Fatalf("expected -bot on .json to fail with SQLite message, code=%d stderr=%q", code, errBuf.String())
	}

	// 2. -bot without token must fail cleanly.
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-bot"}); code == 0 || !strings.Contains(errBuf.String(), "token is missing") {
		t.Fatalf("expected -bot without token to fail, code=%d stderr=%q", code, errBuf.String())
	}

	// 3. -bot-service launchd and systemd include EDIARY_TG_TOKEN hints, and systemd escapes '%' -> '%%'.
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-bot-service", "launchd"}); code != 0 ||
		!strings.Contains(out.String(), "com.ediary.bot") ||
		!strings.Contains(out.String(), "launchctl bootstrap") ||
		!strings.Contains(out.String(), config.EnvTelegramToken) ||
		!strings.Contains(out.String(), "chmod 600") {
		t.Fatalf("launchd service generation failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", pctDBPath, "-bot-service", "systemd"}); code != 0 ||
		!strings.Contains(out.String(), "[Service]") ||
		!strings.Contains(out.String(), "Restart=on-failure") ||
		!strings.Contains(out.String(), config.EnvTelegramToken) ||
		!strings.Contains(out.String(), "my%%20bot.db") {
		t.Fatalf("systemd service generation failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	errBuf.Reset()
	if code := app.run([]string{"-file", jsonPath, "-bot-service", "launchd"}); code == 0 {
		t.Fatalf("expected -bot-service on .json to fail")
	}

	// 4. -bot-unpair clears paired users in SQLite.
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	_ = st.UpsertBotUser(storage.BotUser{UserID: 42, ChatID: 42, FirstName: "Alex", PairedAt: fixedNow})
	_ = st.Close()

	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-bot-unpair"}); code != 0 {
		t.Fatalf("-bot-unpair failed: %s", errBuf.String())
	}
	st2, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("reopen SQLite: %v", err)
	}
	users, err := st2.ListBotUsers()
	_ = st2.Close()
	if err != nil || len(users) != 0 {
		t.Fatalf("expected 0 paired users after -bot-unpair, got %+v err=%v", users, err)
	}
}

func TestCLIRestoreCorruptedAndMissingDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	fixedNow := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	var out, errBuf bytes.Buffer
	app := newTestCLIApp(&out, &errBuf, fixedNow)

	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	d := domain.NewEmptyDiary("BackupOwner", domain.DefaultSettings(fixedNow), domain.DefaultYearConfig("2026/2027"), fixedNow)
	d.AddGrade(domain.GradeInput{Subject: "Biology", Value: 5, Weight: 1, Period: 2, Date: fixedNow}, fixedNow)
	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("Save: %v", err)
	}
	bkPath, err := st.Backup()
	_ = st.Close()
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	if err := os.WriteFile(dbPath, []byte("CORRUPTED_HEADER_BYTES"), 0600); err != nil {
		t.Fatalf("corrupt db: %v", err)
	}
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", dbPath, "-restore", bkPath}); code != 0 {
		t.Fatalf("-restore on corrupted DB failed: %s", errBuf.String())
	}

	ro, err := storage.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenReadOnly after restore: %v", err)
	}
	restored, err := ro.Load()
	_ = ro.Close()
	if err != nil || restored.Owner != "BackupOwner" || len(restored.Grades) != 1 {
		t.Fatalf("unexpected restored diary: owner=%q grades=%d err=%v", restored.Owner, len(restored.Grades), err)
	}

	freshPath := filepath.Join(dir, "fresh.db")
	out.Reset()
	errBuf.Reset()
	if code := app.run([]string{"-file", freshPath, "-restore", bkPath}); code != 0 {
		t.Fatalf("-restore to missing path failed: %s", errBuf.String())
	}
	bks, _ := storage.ListBackups(freshPath)
	if len(bks) != 0 {
		t.Fatalf("expected 0 safety backups when restoring into missing file, got %d", len(bks))
	}
}

func TestCLISessionOverridesPassedCleanlyToInteractiveTUI(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "diary.db")
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.Local)

	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	d := domain.NewEmptyDiary("Alex", domain.DefaultSettings(now), domain.DefaultYearConfig("2026/2027"), now)
	d.AddAcademicYear("2025/2026", false, now)
	if err := st.Save(d); err != nil {
		_ = st.Close()
		t.Fatalf("Save: %v", err)
	}
	_ = st.Close()

	var out, errBuf bytes.Buffer
	app := newTestCLIApp(&out, &errBuf, now)
	launched := false
	app.launchTUI = func(loaded *domain.Diary, store storage.Store, reg *tui.ThemeRegistry, opts []tui.ModelOption) error {
		launched = true
		if loaded.Settings.ActiveYear != "2026/2027" || loaded.Settings.Language != "en" {
			t.Fatalf("expected untouched stored preferences before TUI opts, got year=%q lang=%q",
				loaded.Settings.ActiveYear, loaded.Settings.Language)
		}
		allOpts := append([]tui.ModelOption{tui.WithThemeRegistry(reg), tui.WithNowFunc(func() time.Time { return now })}, opts...)
		model := tui.NewModel(loaded, store, allOpts...)
		if !strings.Contains(model.View().Content, "2025/2026") || !strings.Contains(model.View().Content, "RU") {
			t.Fatalf("expected session -year/-lang overrides active inside TUI view")
		}
		return nil
	}

	if code := app.run([]string{"-file", dbPath, "-year", "2025/2026", "-lang", "ru"}); code != 0 || !launched {
		t.Fatalf("interactive CLI launch failed: code=%d launched=%v stderr=%s", code, launched, errBuf.String())
	}
}

func TestShellCompletionsIncludeAllFlags(t *testing.T) {
	for _, sh := range []string{"bash", "zsh", "fish"} {
		out, err := generateCompletion(sh)
		if err != nil {
			t.Fatalf("generateCompletion(%q) failed: %v", sh, err)
		}
		for _, flagName := range []string{
			"ediary", "period", "freeze-period", "year", "skip-duplicates",
			"add-hw", "add-exam", "import-ics", "format", "log-attendance",
			"bot", "bot-pair", "bot-unpair", "bot-service", "completion",
		} {
			if !strings.Contains(out, flagName) {
				t.Fatalf("completion script for %q missing %q", sh, flagName)
			}
		}
	}
	if _, err := generateCompletion("tcsh"); err == nil {
		t.Fatalf("expected error for unsupported shell")
	}
}
