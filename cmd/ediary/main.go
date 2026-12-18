package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

// parseQuickGrade parses "Subject:Value[:Weight[:Comment[:draft]]]" for one-line CLI logging.
func parseQuickGrade(spec string) (subject string, value int, weight float64, comment string, draft bool, err error) {
	parts := strings.SplitN(spec, ":", 5)
	if len(parts) < 2 {
		return "", 0, 0, "", false, fmt.Errorf("expected format \"Subject:Value[:Weight[:Comment[:draft]]]\"")
	}
	subject = strings.TrimSpace(parts[0])
	if subject == "" {
		return "", 0, 0, "", false, fmt.Errorf("subject name cannot be empty")
	}
	value, err = strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || value < 1 || value > 5 {
		return "", 0, 0, "", false, fmt.Errorf("grade value must be an integer from 1 to 5")
	}
	weight = 1.0
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		wStr := strings.ReplaceAll(strings.TrimSpace(parts[2]), ",", ".")
		weight, err = strconv.ParseFloat(wStr, 64)
		if err != nil || weight < domain.MinWeight || weight > domain.MaxWeight {
			return "", 0, 0, "", false, fmt.Errorf("weight must be between %.1f and %.1f", domain.MinWeight, domain.MaxWeight)
		}
		weight = domain.NormalizeWeight(weight)
	}
	if len(parts) >= 4 {
		comment = strings.TrimSpace(parts[3])
	}
	if len(parts) == 5 {
		flagStr := strings.ToLower(strings.TrimSpace(parts[4]))
		draft = flagStr == "draft" || flagStr == "true" || flagStr == "yes" || flagStr == "1" || flagStr == "да" || flagStr == "черновик"
	}
	return subject, value, weight, comment, draft, nil
}

// parseLogStudy parses "Subject:Minutes[:Notes]" for CLI focus logging.
func parseLogStudy(spec string) (subject string, minutes int, notes string, err error) {
	parts := strings.SplitN(spec, ":", 3)
	if len(parts) < 2 {
		return "", 0, "", fmt.Errorf("expected format \"Subject:Minutes[:Notes]\"")
	}
	subject = strings.TrimSpace(parts[0])
	if subject == "" {
		return "", 0, "", fmt.Errorf("subject name cannot be empty")
	}
	minutes, err = strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || minutes < 1 || minutes > 600 {
		return "", 0, "", fmt.Errorf("minutes must be an integer from 1 to 600")
	}
	if len(parts) == 3 {
		notes = strings.TrimSpace(parts[2])
	}
	return subject, minutes, notes, nil
}

func main() {
	dataPath := flag.String("file", storage.DefaultDBFile, "path to diary storage file (.db/.sqlite or .json)")
	langFlag := flag.String("lang", "", "UI/report language override: en (default) or ru")
	exportPath := flag.String("export", "", "export report/calendar without launching TUI (.json, .md, .csv, .ics)")
	importCSV := flag.String("import-csv", "", "append grades from a CSV file without launching TUI")
	quarter := flag.Int("quarter", 0, "quarter filter for CLI export/summary/quick-grade (0 = all / auto)")
	includeDrafts := flag.Bool("include-drafts", false, "include draft/forecast grades in statistics, summary, export, and TUI")
	quickGrade := flag.String("quick-grade", "", "log a grade from CLI without TUI: \"Subject:Value[:Weight[:Comment[:draft]]]\"")
	logStudy := flag.String("log-study", "", "log a focus session from CLI without TUI: \"Subject:Minutes[:Notes]\"")
	restorePath := flag.String("restore", "", "restore diary from a backup snapshot (.db or .json) and exit")
	showSummary := flag.Bool("summary", false, "print a concise summary to stdout and exit")
	runBackup := flag.Bool("backup", false, "create a timestamped backup of the storage file and exit")
	showVersion := flag.Bool("version", false, "print application version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("ediary v%s\n", tui.Version)
		return
	}

	initialLang := i18n.LangEN
	if strings.TrimSpace(*langFlag) != "" {
		initialLang = i18n.NormalizeLang(*langFlag)
	}

	store, err := storage.Open(*dataPath, initialLang)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open storage: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	diary, err := store.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load diary: %v\n", err)
		os.Exit(1)
	}

	effectiveLang := diary.Settings.Language
	if strings.TrimSpace(*langFlag) != "" {
		effectiveLang = i18n.NormalizeLang(*langFlag)
	}
	tr := i18n.Get(effectiveLang)

	if strings.TrimSpace(*restorePath) != "" {
		_, _ = store.Backup()
		restored, err := storage.LoadBackup(*restorePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Restore failed: %v\n", err)
			os.Exit(1)
		}
		if err := store.Save(restored); err != nil {
			fmt.Fprintf(os.Stderr, "Save after restore failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusRestored, *restorePath))
		return
	}

	if strings.TrimSpace(*importCSV) != "" {
		grades, skipped, err := storage.ImportGradesCSV(*importCSV)
		if err != nil {
			fmt.Fprintf(os.Stderr, "CSV import failed: %v\n", err)
			os.Exit(1)
		}
		for _, g := range grades {
			diary.AddGrade(g.Subject, g.Value, g.Weight, g.Quarter, g.Comment, g.Date, g.Draft)
		}
		if err := store.Save(diary); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to save imported grades: %v\n", err)
			os.Exit(1)
		}
		if skipped > 0 {
			fmt.Printf("%s\n", fmt.Sprintf(tr.StatusCSVImportSkip, len(grades), skipped))
		} else {
			fmt.Printf("%s\n", fmt.Sprintf(tr.StatusCSVImported, len(grades)))
		}
		return
	}

	if strings.TrimSpace(*quickGrade) != "" {
		subj, val, weight, comm, draft, err := parseQuickGrade(*quickGrade)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid -quick-grade: %v\n", err)
			os.Exit(1)
		}
		q := *quarter
		if q < 1 || q > 4 {
			q = domain.DefaultQuarter(time.Now())
		}
		diary.AddGrade(subj, val, weight, q, comm, time.Now(), draft)
		if err := store.Save(diary); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to save grade: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusGradeAdded, val, domain.FormatWeight(weight), subj))
		return
	}

	if strings.TrimSpace(*logStudy) != "" {
		subj, mins, notes, err := parseLogStudy(*logStudy)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid -log-study: %v\n", err)
			os.Exit(1)
		}
		diary.AddStudySession(subj, mins, notes, time.Now())
		if err := store.Save(diary); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to save study session: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusFocusLogged, mins, subj))
		return
	}

	if *runBackup {
		backupPath, err := store.Backup()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Backup failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusBackupOK, backupPath))
		return
	}

	if *exportPath != "" {
		out, err := storage.Export(diary, *quarter, *exportPath, *includeDrafts, tr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Export failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusExported, out))
		return
	}

	if *showSummary {
		fmt.Print(storage.FormatConsoleSummary(diary, *quarter, time.Now(), *includeDrafts, tr))
		return
	}

	if strings.TrimSpace(*langFlag) != "" && diary.Settings.Language != effectiveLang {
		diary.Settings.Language = effectiveLang
		_ = store.Save(diary)
	}

	model := tui.NewModel(diary, store)
	if *includeDrafts {
		model.SetIncludeDrafts(true)
	}
	p := tea.NewProgram(model)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "TUI runtime error: %v\n", err)
		os.Exit(1)
	}
}
