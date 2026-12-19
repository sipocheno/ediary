package main

import (
	"errors"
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

// parseDraftFlag checks whether token is an explicit trailing draft flag.
// Numeric "1"/"0" are only matched when emptyComment is true (e.g. "Math:5:1::1")
// so comments containing colons like "Ratio 2:1" or "Time 12:30" remain intact.
func parseDraftFlag(token string, emptyComment bool) (draft bool, matched bool) {
	switch strings.ToLower(strings.TrimSpace(token)) {
	case "draft", "true", "yes", "да", "черновик":
		return true, true
	case "false", "no", "нет":
		return false, true
	case "1":
		if emptyComment {
			return true, true
		}
		return false, false
	case "0":
		if emptyComment {
			return false, true
		}
		return false, false
	default:
		return false, false
	}
}

// extractCommentCategory extracts an optional leading "@category" tag from comment text.
func extractCommentCategory(comment string) (cat, cleaned string) {
	comment = strings.TrimSpace(comment)
	if !strings.HasPrefix(comment, "@") {
		return domain.GradeCatNone, comment
	}
	spaceIdx := strings.IndexAny(comment, " \t")
	var tag, rest string
	if spaceIdx < 0 {
		tag = comment[1:]
	} else {
		tag = comment[1:spaceIdx]
		rest = strings.TrimSpace(comment[spaceIdx+1:])
	}
	norm := domain.NormalizeGradeCategory(tag)
	if norm == domain.GradeCatNone {
		return domain.GradeCatNone, comment
	}
	return norm, rest
}

// parseQuickGrade parses "Subject:Value[:Weight[:[@cat ]Comment[:draft]]]" or "Subject:!:Remark text"
// validated against gradingScale. Comments may safely contain colons (e.g. "Math:5:1:Time 12:30").
func parseQuickGrade(spec, gradingScale string) (subject string, value int, weight float64, category, comment string, draft, isRemark bool, err error) {
	parts := strings.SplitN(spec, ":", 4)
	if len(parts) < 2 {
		return "", 0, 0, "", "", false, false, fmt.Errorf("expected format \"Subject:Value[:Weight[:Comment[:draft]]]\" or \"Subject:!:Remark text\"")
	}
	subject = strings.TrimSpace(parts[0])
	if subject == "" {
		return "", 0, 0, "", "", false, false, fmt.Errorf("subject name cannot be empty")
	}

	valToken := strings.TrimSpace(parts[1])
	if valToken == "!" || strings.EqualFold(valToken, "remark") || strings.EqualFold(valToken, "замечание") {
		rest := strings.SplitN(spec, ":", 3)
		if len(rest) < 3 || strings.TrimSpace(rest[2]) == "" {
			return "", 0, 0, "", "", false, false, fmt.Errorf("remark requires text: \"Subject:!:Remark text\"")
		}
		return subject, 0, 1.0, domain.GradeCatNone, strings.TrimSpace(rest[2]), false, true, nil
	}

	var okVal bool
	value, okVal = domain.ParseGradeValue(valToken, gradingScale)
	if !okVal {
		scaleSpec := domain.GetScaleSpec(gradingScale)
		return "", 0, 0, "", "", false, false, fmt.Errorf("grade value %q is outside active scale %s (%d–%d) or '!' for remark",
			valToken, scaleSpec.ID, scaleSpec.Min, scaleSpec.Max)
	}

	weight = 1.0
	explicitWeight := false
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		wStr := strings.ReplaceAll(strings.TrimSpace(parts[2]), ",", ".")
		w, parseErr := strconv.ParseFloat(wStr, 64)
		if parseErr != nil || w < domain.MinWeight || w > domain.MaxWeight {
			return "", 0, 0, "", "", false, false, fmt.Errorf("weight must be between %.1f and %.1f", domain.MinWeight, domain.MaxWeight)
		}
		weight = domain.NormalizeWeight(w)
		explicitWeight = true
	}

	if len(parts) == 4 {
		rest := parts[3]
		if lastColon := strings.LastIndex(rest, ":"); lastColon >= 0 {
			prefix := strings.TrimSpace(rest[:lastColon])
			tail := rest[lastColon+1:]
			if flagVal, ok := parseDraftFlag(tail, prefix == ""); ok {
				comment = prefix
				draft = flagVal
			} else {
				comment = strings.TrimSpace(rest)
			}
		} else {
			comment = strings.TrimSpace(rest)
		}
	}

	category, comment = extractCommentCategory(comment)
	if !explicitWeight && category != domain.GradeCatNone {
		if defW := domain.DefaultWeightForCategory(category); defW > 0 {
			weight = defW
		}
	}

	return subject, value, weight, category, comment, draft, false, nil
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

// parseLogAttendance parses "Subject:Kind[:Lessons[:Reason]]" for CLI attendance logging.
func parseLogAttendance(spec string) (subject, kind string, lessons int, reason string, err error) {
	parts := strings.SplitN(spec, ":", 4)
	if len(parts) < 2 {
		return "", "", 0, "", fmt.Errorf("expected format \"Subject:Kind[:Lessons[:Reason]]\" (kind: absent/excused/sick/late)")
	}
	subject = strings.TrimSpace(parts[0])
	if subject == "" {
		return "", "", 0, "", fmt.Errorf("subject name cannot be empty")
	}
	var ok bool
	kind, ok = domain.ParseAttendanceKind(parts[1])
	if !ok {
		return "", "", 0, "", fmt.Errorf("unknown attendance kind %q (use absent, excused, sick, or late)", strings.TrimSpace(parts[1]))
	}
	lessons = 1
	if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
		n, parseErr := strconv.Atoi(strings.TrimSpace(parts[2]))
		if parseErr != nil || n < 1 || n > 10 {
			return "", "", 0, "", fmt.Errorf("lessons must be an integer from 1 to 10")
		}
		lessons = n
	}
	if len(parts) == 4 {
		reason = strings.TrimSpace(parts[3])
	}
	return subject, kind, lessons, reason, nil
}

// generateCompletion returns a ready-to-eval completion script for bash, zsh, or fish.
func generateCompletion(shell string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "bash":
		return `# bash completion for ediary
_ediary_completions() {
    local cur prev opts
    COMPREPLY=()
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    opts="-file -lang -year -period -freeze-period -export -import-csv -skip-duplicates -include-drafts -no-notify -quick-grade -log-study -log-attendance -backup -restore -summary -completion -version"

    case "${prev}" in
        -lang)
            COMPREPLY=( $(compgen -W "en ru" -- "${cur}") )
            return 0
            ;;
        -completion)
            COMPREPLY=( $(compgen -W "bash zsh fish" -- "${cur}") )
            return 0
            ;;
        -period|-freeze-period)
            COMPREPLY=( $(compgen -W "1 2 3 4" -- "${cur}") )
            return 0
            ;;
        -file|-export|-import-csv|-restore)
            COMPREPLY=( $(compgen -f -- "${cur}") )
            return 0
            ;;
    esac

    if [[ "${cur}" == -* ]]; then
        COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
    fi
}
complete -F _ediary_completions ediary
`, nil

	case "zsh":
		return `#compdef ediary
_ediary() {
    _arguments \
        '-file[path to diary storage file (.db/.sqlite or .json)]:file:_files' \
        '-lang[UI/report language override]:lang:(en ru)' \
        '-year[academic year override (e.g. 2026/2027)]:year:' \
        '-period[period filter (0 = all, 1-4)]:period:(0 1 2 3 4)' \
        '-freeze-period[freeze a closed academic period snapshot (1-4)]:period:(1 2 3 4)' \
        '-export[export report/bundle (.json, .md, .html, .csv, .ics, .zip)]:file:_files' \
        '-import-csv[append grades and remarks from portal CSV]:file:_files' \
        '-skip-duplicates[skip duplicate rows during -import-csv (default true)]' \
        '-include-drafts[include draft/forecast grades in stats and exports]' \
        '-no-notify[disable OS desktop notifications for Pomodoro]' \
        '-quick-grade[log grade or remark from CLI]:spec:' \
        '-log-study[log focus session from CLI]:spec:' \
        '-log-attendance[log absence or tardiness from CLI]:spec:' \
        '-backup[create a timestamped backup and exit]' \
        '-restore[restore diary from backup snapshot]:file:_files' \
        '-summary[print academic summary to stdout and exit]' \
        '-completion[generate shell completion script]:shell:(bash zsh fish)' \
        '-version[print application version and exit]'
}
compdef _ediary ediary
`, nil

	case "fish":
		return `# fish completion for ediary
complete -c ediary -o file -r -d 'Path to diary storage file (.db/.sqlite or .json)'
complete -c ediary -o lang -xa 'en ru' -d 'UI/report language override'
complete -c ediary -o year -x -d 'Academic year override (e.g. 2026/2027)'
complete -c ediary -o period -xa '0 1 2 3 4' -d 'Period filter (0 = all, 1-4)'
complete -c ediary -o freeze-period -xa '1 2 3 4' -d 'Freeze a closed academic period snapshot (1-4)'
complete -c ediary -o export -r -d 'Export report/bundle (.json, .md, .html, .csv, .ics, .zip)'
complete -c ediary -o import-csv -r -d 'Append grades and remarks from portal CSV'
complete -c ediary -o skip-duplicates -d 'Skip duplicate rows during -import-csv (default true)'
complete -c ediary -o include-drafts -d 'Include draft/forecast grades in stats and exports'
complete -c ediary -o no-notify -d 'Disable OS desktop notifications for Pomodoro'
complete -c ediary -o quick-grade -x -d 'Log grade or remark: Subject:Value[:Weight[:Comment[:draft]]]'
complete -c ediary -o log-study -x -d 'Log focus session: Subject:Minutes[:Notes]'
complete -c ediary -o log-attendance -x -d 'Log attendance: Subject:Kind[:Lessons[:Reason]]'
complete -c ediary -o backup -d 'Create a timestamped backup and exit'
complete -c ediary -o restore -r -d 'Restore diary from backup snapshot'
complete -c ediary -o summary -d 'Print academic summary to stdout and exit'
complete -c ediary -o completion -xa 'bash zsh fish' -d 'Generate shell completion script'
complete -c ediary -o version -d 'Print application version and exit'
`, nil

	default:
		return "", fmt.Errorf("unsupported shell %q (available: bash, zsh, fish)", shell)
	}
}

func runOnboardingWizard(path, initialLang string) (*domain.Diary, bool, error) {
	wiz := tui.NewOnboardingModel(path, initialLang)
	finalModel, err := tea.NewProgram(wiz).Run()
	if err != nil {
		return nil, false, err
	}
	out, ok := finalModel.(tui.OnboardingModel)
	if !ok {
		return nil, false, nil
	}
	d, done := out.Result()
	return d, done, nil
}

func runRecoveryFlow(path string, openErr error, initialLang string) (storage.Store, *domain.Diary, string, bool, error) {
	rec := tui.NewRecoveryModel(path, openErr, initialLang)
	finalModel, err := tea.NewProgram(rec).Run()
	if err != nil {
		return nil, nil, "", false, err
	}
	out, ok := finalModel.(tui.RecoveryModel)
	if !ok {
		return nil, nil, "", false, nil
	}
	action, restoredDiary, note := out.Result()

	switch action {
	case tui.RecoveryRestored:
		st, err := storage.Open(path, restoredDiary.Settings.Language)
		if err != nil {
			return nil, nil, "", false, err
		}
		d, err := st.Load()
		if err != nil {
			_ = st.Close()
			return nil, nil, "", false, err
		}
		return st, d, note, true, nil

	case tui.RecoveryStartFresh:
		d, done, err := runOnboardingWizard(path, initialLang)
		if err != nil || !done || d == nil {
			return nil, nil, "", false, err
		}
		st, err := storage.Open(path, d.Settings.Language)
		if err != nil {
			return nil, nil, "", false, err
		}
		if err := st.Save(d); err != nil {
			_ = st.Close()
			return nil, nil, "", false, err
		}
		return st, d, "", true, nil

	default:
		return nil, nil, "", false, nil
	}
}

func main() {
	dataPath := flag.String("file", storage.DefaultDBFile, "path to diary storage file (.db/.sqlite or .json)")
	langFlag := flag.String("lang", "", "UI/report language override: en (default) or ru")
	yearFlag := flag.String("year", "", "academic year override (e.g. 2026/2027)")
	exportPath := flag.String("export", "", "export report/bundle without launching TUI (.json, .md, .html, .csv, .ics, .zip)")
	importCSV := flag.String("import-csv", "", "append grades and remarks (!) from a CSV file without launching TUI")
	skipDuplicates := flag.Bool("skip-duplicates", true, "skip duplicate grades and remarks when running -import-csv")
	period := flag.Int("period", 0, "period filter for CLI export/summary/quick-grade/log-attendance (0 = all / auto)")
	freezePeriod := flag.Int("freeze-period", 0, "freeze a closed academic period snapshot (1–N) into archive and exit")
	includeDrafts := flag.Bool("include-drafts", false, "include draft/forecast grades in statistics, summary, export, and TUI")
	noNotify := flag.Bool("no-notify", false, "disable OS desktop notifications for Pomodoro timer in this session")
	quickGrade := flag.String("quick-grade", "", "log a grade or remark (!) from CLI: \"Subject:Value[:Weight[:[@cat ]Comment[:draft]]]\" or \"Subject:!:Text\"")
	logStudy := flag.String("log-study", "", "log a focus session from CLI without TUI: \"Subject:Minutes[:Notes]\"")
	logAttendance := flag.String("log-attendance", "", "log an absence or tardiness from CLI: \"Subject:Kind[:Lessons[:Reason]]\"")
	restorePath := flag.String("restore", "", "restore diary from a backup snapshot (.db or .json) and exit")
	showSummary := flag.Bool("summary", false, "print a concise summary to stdout and exit")
	runBackup := flag.Bool("backup", false, "create a timestamped backup of the storage file and exit")
	completionShell := flag.String("completion", "", "print shell completion script for bash, zsh, or fish and exit")
	showVersion := flag.Bool("version", false, "print application version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("ediary v%s\n", tui.Version)
		return
	}

	if strings.TrimSpace(*completionShell) != "" {
		script, err := generateCompletion(*completionShell)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Completion error: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(script)
		return
	}

	initialLang := i18n.LangEN
	if strings.TrimSpace(*langFlag) != "" {
		initialLang = i18n.NormalizeLang(*langFlag)
	}

	isHeadless := strings.TrimSpace(*restorePath) != "" ||
		*freezePeriod != 0 ||
		strings.TrimSpace(*importCSV) != "" ||
		strings.TrimSpace(*quickGrade) != "" ||
		strings.TrimSpace(*logStudy) != "" ||
		strings.TrimSpace(*logAttendance) != "" ||
		*runBackup ||
		strings.TrimSpace(*exportPath) != "" ||
		*showSummary

	var (
		store         storage.Store
		diary         *domain.Diary
		startupStatus string
		err           error
	)

	// Interactive first-launch onboarding wizard when the storage file does not exist yet.
	if !isHeadless && *dataPath != ":memory:" && !storage.FileExists(*dataPath) {
		var completed bool
		diary, completed, err = runOnboardingWizard(*dataPath, initialLang)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Setup wizard error: %v\n", err)
			os.Exit(1)
		}
		if !completed || diary == nil {
			return
		}
		store, err = storage.Open(*dataPath, diary.Settings.Language)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to initialize storage: %v\n", err)
			os.Exit(1)
		}
		if err := store.Save(diary); err != nil {
			_ = store.Close()
			fmt.Fprintf(os.Stderr, "Failed to save initial diary: %v\n", err)
			os.Exit(1)
		}
	} else {
		store, err = storage.Open(*dataPath, initialLang)
		if err != nil {
			if !isHeadless && errors.Is(err, storage.ErrDatabaseCorrupted) {
				var ok bool
				store, diary, startupStatus, ok, err = runRecoveryFlow(*dataPath, err, initialLang)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Recovery failed: %v\n", err)
					os.Exit(1)
				}
				if !ok {
					os.Exit(1)
				}
			} else {
				fmt.Fprintf(os.Stderr, "Failed to open storage: %v\n", err)
				os.Exit(1)
			}
		}
		if diary == nil {
			diary, err = store.Load()
			if err != nil {
				_ = store.Close()
				fmt.Fprintf(os.Stderr, "Failed to load diary: %v\n", err)
				os.Exit(1)
			}
		}
	}
	defer store.Close()

	if strings.TrimSpace(*yearFlag) != "" {
		diary.SetActiveYear(*yearFlag)
	}

	effectiveLang := diary.Settings.Language
	if strings.TrimSpace(*langFlag) != "" {
		effectiveLang = i18n.NormalizeLang(*langFlag)
	}
	tr := i18n.Get(effectiveLang)

	if strings.TrimSpace(*restorePath) != "" {
		if storage.FileExists(store.Path()) {
			if _, err := store.Backup(); err != nil {
				fmt.Fprintf(os.Stderr, "Restore aborted: safety backup failed: %v\n", err)
				os.Exit(1)
			}
		}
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

	if *freezePeriod != 0 {
		maxP := diary.Settings.PeriodCount()
		if *freezePeriod < 1 || *freezePeriod > maxP {
			fmt.Fprintf(os.Stderr, "Invalid -freeze-period: must be between 1 and %d for %s mode\n", maxP, diary.Settings.PeriodMode)
			os.Exit(1)
		}
		pLabel := tr.PeriodLabel(*freezePeriod, diary.Settings.PeriodMode)
		if _, ok := diary.FreezePeriod(*freezePeriod, time.Now()); !ok {
			fmt.Fprintf(os.Stderr, "%s\n", fmt.Sprintf(tr.StatusPeriodNoData, pLabel))
			os.Exit(1)
		}
		if err := store.Save(diary); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to save period snapshot: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusPeriodFrozen, pLabel))
		return
	}

	if strings.TrimSpace(*importCSV) != "" {
		res, err := storage.ImportGradesCSVDetailed(*importCSV, diary.Settings.GradingScale, diary.Settings.PeriodMode)
		if err != nil {
			fmt.Fprintf(os.Stderr, "CSV import failed: %v\n", err)
			os.Exit(1)
		}
		grades := res.Grades
		remarks := res.Remarks
		skippedDups := 0
		if *skipDuplicates {
			grades, remarks, skippedDups = storage.DeduplicateAgainstDiary(diary, grades, remarks)
		}
		for _, g := range grades {
			diary.AddGradeWithCategory(g.Subject, g.Value, g.Weight, g.Period, g.Category, g.Comment, g.Date, g.Draft)
		}
		for _, r := range remarks {
			id := diary.AddRemark(r.Subject, r.Period, r.Text, r.Date)
			if r.Resolved {
				diary.ToggleRemarkResolvedByID(id)
			}
		}
		if err := store.Save(diary); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to save imported entries: %v\n", err)
			os.Exit(1)
		}
		total := len(grades) + len(remarks)
		switch {
		case skippedDups > 0:
			fmt.Printf("%s\n", fmt.Sprintf(tr.StatusCSVImportDups, total, skippedDups, res.SkippedRows))
		case res.SkippedRows > 0:
			fmt.Printf("%s\n", fmt.Sprintf(tr.StatusCSVImportSkip, total, res.SkippedRows))
		default:
			fmt.Printf("%s\n", fmt.Sprintf(tr.StatusCSVImported, total))
		}
		return
	}

	if strings.TrimSpace(*quickGrade) != "" {
		subj, val, weight, cat, comm, draft, isRemark, err := parseQuickGrade(*quickGrade, diary.Settings.GradingScale)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid -quick-grade: %v\n", err)
			os.Exit(1)
		}
		p := *period
		maxP := diary.Settings.PeriodCount()
		if p < 1 || p > maxP {
			p = domain.DefaultPeriod(time.Now(), diary.Settings.PeriodMode)
		}
		if isRemark {
			diary.AddRemark(subj, p, comm, time.Now())
		} else {
			diary.AddGradeWithCategory(subj, val, weight, p, cat, comm, time.Now(), draft)
		}
		if err := store.Save(diary); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to save entry: %v\n", err)
			os.Exit(1)
		}
		if isRemark {
			fmt.Printf("%s\n", fmt.Sprintf(tr.StatusRemarkAdded, subj))
		} else {
			fmt.Printf("%s\n", fmt.Sprintf(tr.StatusGradeAdded, domain.FormatGradeValue(val, diary.Settings.GradingScale), domain.FormatWeight(weight), subj))
		}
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

	if strings.TrimSpace(*logAttendance) != "" {
		subj, kind, lessons, reason, err := parseLogAttendance(*logAttendance)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Invalid -log-attendance: %v\n", err)
			os.Exit(1)
		}
		p := *period
		maxP := diary.Settings.PeriodCount()
		if p < 1 || p > maxP {
			p = domain.DefaultPeriod(time.Now(), diary.Settings.PeriodMode)
		}
		diary.AddAttendance(subj, kind, lessons, p, reason, time.Now())
		if err := store.Save(diary); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to save attendance record: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusAttAdded, tr.FormatAttendanceKind(kind), lessons, subj))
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
		out, err := storage.Export(diary, *period, *exportPath, *includeDrafts, tr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Export failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusExported, out))
		return
	}

	if *showSummary {
		fmt.Print(storage.FormatConsoleSummary(diary, *period, time.Now(), *includeDrafts, tr))
		return
	}

	needSave := false
	if strings.TrimSpace(*langFlag) != "" && diary.Settings.Language != effectiveLang {
		diary.Settings.Language = effectiveLang
		needSave = true
	}
	if strings.TrimSpace(*yearFlag) != "" {
		needSave = true
	}
	if needSave {
		_ = store.Save(diary)
	}

	model := tui.NewModel(diary, store)
	if *includeDrafts {
		model.SetIncludeDrafts(true)
	}
	if *noNotify {
		model.SetNotifyFunc(nil)
	}
	if startupStatus != "" {
		model.SetInitialStatus(startupStatus)
	}
	p := tea.NewProgram(model)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "TUI runtime error: %v\n", err)
		os.Exit(1)
	}
}
