package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"ediary/internal/i18n"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

func main() {
	dataPath := flag.String("file", storage.DefaultDBFile, "path to diary storage file (.db/.sqlite or .json)")
	langFlag := flag.String("lang", "", "UI/report language override: en (default) or ru")
	exportPath := flag.String("export", "", "export report without launching TUI (.json, .md, .csv)")
	quarter := flag.Int("quarter", 0, "quarter filter for CLI export/summary (0 = all)")
	showSummary := flag.Bool("summary", false, "print a concise summary to stdout and exit")
	runBackup := flag.Bool("backup", false, "create a timestamped backup of the storage file and exit")
	showVersion := flag.Bool("version", false, "print application version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("ediary v%s\n", tui.Version)
		return
	}

	// Default new diaries to English unless -lang ru is explicitly supplied.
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

	// Determine effective language for this run.
	effectiveLang := diary.Settings.Language
	if strings.TrimSpace(*langFlag) != "" {
		effectiveLang = i18n.NormalizeLang(*langFlag)
	}
	tr := i18n.Get(effectiveLang)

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
		out, err := storage.Export(diary, *quarter, *exportPath, tr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Export failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s\n", fmt.Sprintf(tr.StatusExported, out))
		return
	}

	if *showSummary {
		fmt.Print(storage.FormatConsoleSummary(diary, *quarter, time.Now(), tr))
		return
	}

	// Persist explicit CLI language override when launching the interactive TUI.
	if strings.TrimSpace(*langFlag) != "" && diary.Settings.Language != effectiveLang {
		diary.Settings.Language = effectiveLang
		_ = store.Save(diary)
	}

	p := tea.NewProgram(
		tui.NewModel(diary, store),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "TUI runtime error: %v\n", err)
		os.Exit(1)
	}
}
