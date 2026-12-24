package service

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

const (
	obsidianManagedStart = "<!-- ediary:start -->"
	obsidianManagedEnd   = "<!-- ediary:end -->"
	obsidianExportFile   = "ediary.obsidian.md"
)

var (
	reObsidianHWDone = regexp.MustCompile(`(?i)^\s*-\s*\[x\].*?<!--\s*ediary:hw:(\d+)\s*-->`)
	reObsidianTag    = regexp.MustCompile(`#([\p{L}\p{N}_-]+)`)
)

// ObsidianSyncReport summarizes a bidirectional sync run between diary.db and an Obsidian vault.
type ObsidianSyncReport struct {
	CompletedHW int    `json:"completed_hw"`
	AddedCards  int    `json:"added_cards"`
	Skipped     int    `json:"skipped"`
	UpdatedFile string `json:"updated_file,omitempty"`
	DryRun      bool   `json:"dry_run,omitzero"`
}

func isWithinDir(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// SyncObsidianVault performs bidirectional sync between store and vaultPath:
//   - Obsidian -> DB: completes tasks marked `- [x] ... <!-- ediary:hw:ID -->` (ActiveYear scoped)
//     and imports `#ediary-card` lines into SM-2 v2 cards with deduplication.
//   - DB -> Obsidian: updates ediary.obsidian.md while preserving user text outside managed markers.
func SyncObsidianVault(store storage.Store, vaultPath string, dryRun bool, now time.Time) (ObsidianSyncReport, error) {
	vaultPath = storage.ExpandUserPath(vaultPath)
	info, err := os.Stat(vaultPath)
	if err != nil {
		return ObsidianSyncReport{}, fmt.Errorf("vault path: %w", err)
	}
	if !info.IsDir() {
		return ObsidianSyncReport{}, fmt.Errorf("vault path %q is not a directory", vaultPath)
	}
	realVault, err := filepath.EvalSymlinks(vaultPath)
	if err != nil {
		return ObsidianSyncReport{}, fmt.Errorf("resolve vault path: %w", err)
	}
	realVault = filepath.Clean(realVault)

	now = resolveNow(now)
	var completedIDs []int
	var cardLines []string

	err = filepath.WalkDir(realVault, func(path string, de fs.DirEntry, wErr error) error {
		if wErr != nil {
			return wErr
		}
		// Never follow symlinks inside an Obsidian vault to prevent path traversal outside vaultPath.
		if de.Type()&os.ModeSymlink != 0 {
			if de.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if de.IsDir() {
			if strings.HasPrefix(de.Name(), ".") && path != realVault {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(de.Name()), ".md") {
			return nil
		}
		resolvedFile, rErr := filepath.EvalSymlinks(path)
		if rErr != nil || !isWithinDir(realVault, filepath.Clean(resolvedFile)) {
			return nil
		}
		raw, rErr := os.ReadFile(resolvedFile)
		if rErr != nil {
			return rErr
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		// For the managed export file, still honor checked-off HW items inside the managed block,
		// but skip scanning the managed block for #ediary-card to avoid self-re-importing.
		isExportFile := filepath.Clean(resolvedFile) == filepath.Join(realVault, obsidianExportFile)
		inManaged := false
		for _, line := range strings.Split(text, "\n") {
			if isExportFile {
				if strings.Contains(line, obsidianManagedStart) {
					inManaged = true
					continue
				}
				if strings.Contains(line, obsidianManagedEnd) {
					inManaged = false
					continue
				}
			}
			if m := reObsidianHWDone.FindStringSubmatch(line); len(m) == 2 {
				if id, convErr := strconv.Atoi(m[1]); convErr == nil && id > 0 {
					completedIDs = append(completedIDs, id)
				}
			}
			if !inManaged && strings.Contains(line, "#ediary-card") {
				cardLines = append(cardLines, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		return ObsidianSyncReport{}, err
	}

	rep := ObsidianSyncReport{DryRun: dryRun}
	targetFile := filepath.Join(realVault, obsidianExportFile)
	if li, lErr := os.Lstat(targetFile); lErr == nil && li.Mode()&os.ModeSymlink != 0 {
		return rep, fmt.Errorf("refusing to overwrite symlink %s", targetFile)
	}
	if !isWithinDir(realVault, filepath.Clean(targetFile)) {
		return rep, fmt.Errorf("target file escapes vault directory: %s", targetFile)
	}

	// Helper to parse `#ediary-card` lines into ReviewCardInput items.
	parseObsidianCard := func(line string) (subj, prompt, answer string, ok bool) {
		clean := strings.TrimSpace(strings.ReplaceAll(line, "#ediary-card", ""))
		// Strip trailing HTML comments (e.g. <!-- ... -->).
		if ci := strings.Index(clean, "<!--"); ci >= 0 {
			if ce := strings.Index(clean[ci:], "-->"); ce >= 0 {
				clean = strings.TrimSpace(clean[:ci] + clean[ci+ce+3:])
			}
		}
		clean = strings.TrimLeft(clean, "-* ")
		// Extract optional subject tag (e.g. #Math or #Физика).
		if tags := reObsidianTag.FindAllStringSubmatch(clean, -1); len(tags) > 0 {
			for _, tg := range tags {
				name := strings.TrimSpace(tg[1])
				if name != "" && !strings.EqualFold(name, "ediary") && !strings.EqualFold(name, "study") {
					subj = name
					clean = strings.TrimSpace(strings.Replace(clean, "#"+name, "", 1))
					break
				}
			}
		}
		if subj == "" {
			subj = "General"
		}
		if idx := strings.Index(clean, "::"); idx > 0 {
			prompt = strings.TrimSpace(clean[:idx])
			answer = strings.TrimSpace(clean[idx+2:])
			return subj, prompt, answer, prompt != ""
		}
		if strings.HasPrefix(strings.ToLower(clean), "q:") {
			rest := strings.TrimSpace(clean[2:])
			if aIdx := strings.Index(strings.ToLower(rest), "a:"); aIdx > 0 {
				prompt = strings.TrimSpace(rest[:aIdx])
				answer = strings.TrimSpace(rest[aIdx+2:])
				return subj, prompt, answer, prompt != ""
			}
		}
		if domain.HasCloze(clean) {
			return subj, domain.NormalizeAnkiCloze(clean), "", true
		}
		return "", "", "", false
	}

	var curDiary *domain.Diary
	if dryRun {
		d, lErr := store.Load()
		if lErr != nil {
			return rep, lErr
		}
		curDiary = d.Clone()
		applyObsidianChanges(curDiary, completedIDs, cardLines, parseObsidianCard, &rep, now)
	} else {
		updated, uErr := store.UpdateWithMeta(domain.OriginSync, "Sync Obsidian vault", func(d *domain.Diary) error {
			applyObsidianChanges(d, completedIDs, cardLines, parseObsidianCard, &rep, now)
			return nil
		})
		if uErr != nil {
			return rep, uErr
		}
		curDiary = updated
	}

	// Render managed block while preserving any user text outside markers.
	tr := i18n.Get(curDiary.Settings.Language)
	exported, _, _, expErr := storage.ExportBytes(curDiary, "obsidian", storage.ExportOptions{Now: now}, tr)
	if expErr != nil {
		return rep, expErr
	}
	managedBlock := obsidianManagedStart + "\n" + strings.TrimSpace(string(exported)) + "\n" + obsidianManagedEnd + "\n"

	var finalContent string
	if existing, rErr := os.ReadFile(targetFile); rErr == nil {
		exStr := string(existing)
		si := strings.Index(exStr, obsidianManagedStart)
		ei := strings.Index(exStr, obsidianManagedEnd)
		if si >= 0 && ei > si {
			after := ei + len(obsidianManagedEnd)
			finalContent = exStr[:si] + strings.TrimSuffix(managedBlock, "\n") + exStr[after:]
		} else {
			finalContent = strings.TrimRight(exStr, "\n") + "\n\n" + managedBlock
		}
	} else {
		finalContent = managedBlock
	}

	rep.UpdatedFile = targetFile
	if !dryRun {
		perm := os.FileMode(0o644)
		if fi, sErr := os.Stat(targetFile); sErr == nil {
			perm = fi.Mode().Perm()
		}
		tmp := targetFile + ".tmp"
		if err := os.WriteFile(tmp, []byte(finalContent), perm); err != nil {
			return rep, err
		}
		_ = os.Chmod(tmp, perm)
		if err := os.Rename(tmp, targetFile); err != nil {
			_ = os.Remove(tmp)
			return rep, err
		}
	}
	return rep, nil
}

func applyObsidianChanges(
	d *domain.Diary,
	completedIDs []int,
	cardLines []string,
	parseCard func(string) (string, string, string, bool),
	rep *ObsidianSyncReport,
	now time.Time,
) {
	seenDone := make(map[int]bool)
	year := d.ActiveYear()
	for _, id := range completedIDs {
		if seenDone[id] {
			continue
		}
		seenDone[id] = true
		hw, ok := d.GetHomeworkByID(id)
		if !ok || hw.AcademicYear != year || hw.Done {
			rep.Skipped++
			continue
		}
		if okT, _, _ := d.ToggleHomeworkByID(id, now); okT {
			rep.CompletedHW++
		} else {
			rep.Skipped++
		}
	}

	for _, line := range cardLines {
		subj, prompt, answer, ok := parseCard(line)
		if !ok {
			rep.Skipped++
			continue
		}
		// Deduplicate by subject + normalized prompt.
		normP := strings.ToLower(strings.TrimSpace(prompt))
		dup := false
		for _, existing := range d.ReviewCards {
			if existing.AcademicYear == year &&
				strings.EqualFold(existing.Subject, subj) &&
				strings.ToLower(strings.TrimSpace(existing.Prompt)) == normP {
				dup = true
				break
			}
		}
		if dup {
			rep.Skipped++
			continue
		}
		d.AddReviewCard(domain.ReviewCardInput{
			Subject: subj,
			Prompt:  prompt,
			Answer:  answer,
		}, now)
		rep.AddedCards++
	}
}
