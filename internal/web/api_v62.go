package web

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/logging"
	"ediary/internal/secrets"
	"ediary/internal/storage"
	"ediary/internal/updater"
)

func (s *Server) registerV62Routes() {
	// Extracurricular schedule ("My Activities")
	s.mux.HandleFunc("GET /api/v1/activities", s.requireAuth(s.handleGetActivities))
	s.mux.HandleFunc("POST /api/v1/activities", s.requireAuth(s.handlePostActivity))
	s.mux.HandleFunc("PUT /api/v1/activities/{id}", s.requireAuth(s.handlePutActivity))
	s.mux.HandleFunc("DELETE /api/v1/activities/{id}", s.requireAuth(s.handleDeleteActivity))

	// Russian 9th / 11th grade certificate (attestat) & medal calculator
	s.mux.HandleFunc("GET /api/v1/attestat", s.requireAuth(s.handleGetAttestat))
	s.mux.HandleFunc("POST /api/v1/attestat/simulate", s.requireAuth(s.handleSimulateAttestat))

	// 1-click updater download / progress / install
	s.mux.HandleFunc("GET /api/v1/updates/progress", s.requireAuth(s.handleUpdateProgress))
	s.mux.HandleFunc("POST /api/v1/updates/download", s.requireAuth(s.handleUpdateDownload))
	s.mux.HandleFunc("POST /api/v1/updates/install", s.requireAuth(s.handleUpdateInstall))

	// Privacy mode & optional local hashed PIN lock + recovery code reset
	s.mux.HandleFunc("GET /api/v1/privacy/status", s.requireAuth(s.handlePrivacyStatus))
	s.mux.HandleFunc("POST /api/v1/privacy/toggle", s.requireAuth(s.handlePrivacyToggle))
	s.mux.HandleFunc("POST /api/v1/privacy/pin", s.requireAuth(s.handlePrivacySetPIN))
	s.mux.HandleFunc("POST /api/v1/privacy/verify", s.requireAuth(s.handlePrivacyVerifyPIN))
	s.mux.HandleFunc("POST /api/v1/privacy/recover", s.requireAuth(s.handlePrivacyRecoverPIN))

	// Quick capture mini-window helper & macOS Accessibility trust check
	s.mux.HandleFunc("GET /api/v1/quick-capture/status", s.requireAuth(s.handleQuickCaptureStatus))
	s.mux.HandleFunc("POST /api/v1/desktop/quick-capture", s.requireAuth(s.handleOpenQuickCapture))
	s.mux.HandleFunc("GET /api/v1/desktop/accessibility", s.requireAuth(s.handleAccessibilityStatus))
	s.mux.HandleFunc("POST /api/v1/desktop/accessibility/open", s.requireAuth(s.handleAccessibilityOpen))

	// Diagnostic rotating logs & bug report helper
	s.mux.HandleFunc("GET /api/v1/diagnostics/log", s.requireAuth(s.handleDiagnosticsLog))
	s.mux.HandleFunc("GET /api/v1/diagnostics/log/download", s.requireAuth(s.handleDiagnosticsLogDownload))
	s.mux.HandleFunc("GET /api/v1/app/report-issue-url", s.requireAuth(s.handleReportIssueURL))

	// One-click "Move to a new computer" portable archive (.ediary-bundle.zip / .enc)
	s.mux.HandleFunc("POST /api/v1/bundle/export", s.requireAuth(s.handleBundleExport))
	s.mux.HandleFunc("POST /api/v1/bundle/preview", s.requireAuth(s.handleBundlePreview))
	s.mux.HandleFunc("POST /api/v1/bundle/restore", s.requireAuth(s.handleBundleRestore))
}

func (s *Server) handleGetActivities(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"activities": d.ActivitiesForYear(d.ActiveYear()),
	})
}

func (s *Server) handlePostActivity(w http.ResponseWriter, r *http.Request) {
	var req domain.ActivityInput
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "title is required")
		return
	}
	now := s.now()
	var created domain.Activity
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Add activity: "+strings.TrimSpace(req.Title), func(d *domain.Diary) error {
		id := d.AddActivity(req, now)
		if id <= 0 {
			return fmt.Errorf("invalid activity")
		}
		created, _ = d.GetActivityByID(id)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, map[string]any{"activity": created})
}

func (s *Server) handlePutActivity(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid activity id")
		return
	}
	var req domain.ActivityInput
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	now := s.now()
	var updated domain.Activity
	var notFound bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Update activity #%d", id), func(d *domain.Diary) error {
		if !d.UpdateActivityByID(id, req, now) {
			notFound = true
			return fmt.Errorf("activity not found")
		}
		updated, _ = d.GetActivityByID(id)
		return nil
	})
	if err != nil {
		code := http.StatusInternalServerError
		if notFound {
			code = http.StatusNotFound
		}
		writeJSONError(w, code, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"activity": updated})
}

func (s *Server) handleDeleteActivity(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid activity id")
		return
	}
	now := s.now()
	var deleted bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Delete activity #%d", id), func(d *domain.Diary) error {
		deleted = d.DeleteActivityByID(id, now)
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !deleted {
		writeJSONError(w, http.StatusNotFound, "activity not found")
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetAttestat(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	grade := 11
	if r.URL.Query().Get("grade") == "9" {
		grade = 9
	}
	writeJSON(w, http.StatusOK, domain.ComputeAttestat(d, grade, nil))
}

func (s *Server) handleSimulateAttestat(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		GradeLevel int            `json:"grade_level"`
		Overrides  map[string]int `json:"overrides"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	writeJSON(w, http.StatusOK, domain.ComputeAttestat(d, req.GradeLevel, req.Overrides))
}

func (s *Server) handleUpdateProgress(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.GetUpdateProgress != nil {
		writeJSON(w, http.StatusOK, s.desktop.GetUpdateProgress())
		return
	}
	writeJSON(w, http.StatusOK, updater.DownloadProgress{State: "idle"})
}

func (s *Server) handleUpdateDownload(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.OnDownloadUpdate == nil {
		writeJSONError(w, http.StatusNotImplemented, "Автоматическая загрузка доступна только в десктопном приложении")
		return
	}
	prog, err := s.desktop.OnDownloadUpdate(true)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"progress": prog, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"progress": prog})
}

func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if s.desktop.OnInstallUpdate == nil {
		writeJSONError(w, http.StatusNotImplemented, "Автоустановка доступна только в десктопном приложении")
		return
	}
	var req struct {
		FilePath string `json:"file_path"`
	}
	_ = decodeJSONBody(r, &req)
	if err := s.desktop.OnInstallUpdate(req.FilePath); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePrivacyStatus(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	enc := false
	if ds, ok := s.secrets.(*secrets.DefaultStore); ok {
		enc = ds.IsEncryptedOnDisk()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"privacy_mode":      cfg.PrivacyMode,
		"has_pin":           cfg.PinHash != "",
		"has_recovery":      cfg.PinRecoveryHash != "",
		"secrets_encrypted": enc,
	})
}

func (s *Server) handlePrivacyToggle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	_ = decodeJSONBody(r, &req)
	cfg := s.updateConfig(func(c *config.Config) {
		if req.Enabled != nil {
			c.PrivacyMode = *req.Enabled
		} else {
			c.PrivacyMode = !c.PrivacyMode
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"privacy_mode": cfg.PrivacyMode,
		"has_pin":      cfg.PinHash != "",
		"has_recovery": cfg.PinRecoveryHash != "",
	})
}

func (s *Server) handlePrivacySetPIN(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPIN string `json:"current_pin"`
		NewPIN     string `json:"new_pin"` // empty removes PIN
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	curCfg := s.currentConfig()
	if curCfg.PinHash != "" && !config.VerifyPIN(req.CurrentPIN, curCfg.PinHash) {
		writeJSONError(w, http.StatusForbidden, "Неверный текущий PIN-код")
		return
	}
	newHash := ""
	recoveryCode := ""
	recoveryHash := ""
	if strings.TrimSpace(req.NewPIN) != "" {
		h, err := config.HashPIN(req.NewPIN)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		rc, rh, err := config.GenerateRecoveryCode()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		newHash = h
		recoveryCode = rc
		recoveryHash = rh
	}
	if ds, ok := s.secrets.(*secrets.DefaultStore); ok {
		if strings.TrimSpace(req.NewPIN) == "" {
			if err := ds.ChangePIN(req.CurrentPIN, ""); err != nil {
				writeJSONError(w, http.StatusForbidden, "Не удалось расшифровать хранилище секретов: "+err.Error())
				return
			}
		} else if curCfg.PinHash == "" {
			if err := ds.EnableEncryption(req.NewPIN); err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
		} else {
			if err := ds.ChangePIN(req.CurrentPIN, req.NewPIN); err != nil {
				writeJSONError(w, http.StatusForbidden, err.Error())
				return
			}
		}
	}
	s.updateConfig(func(c *config.Config) {
		c.PinHash = newHash
		c.PinRecoveryHash = recoveryHash
	})
	logging.Logf("info", "privacy", "local PIN updated (enabled=%v)", newHash != "")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"has_pin":           newHash != "",
		"has_recovery":      recoveryHash != "",
		"recovery_code":     recoveryCode,
		"secrets_encrypted": newHash != "",
	})
}

func (s *Server) handlePrivacyVerifyPIN(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PIN string `json:"pin"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	curCfg := s.currentConfig()
	if curCfg.PinHash == "" {
		writeJSON(w, http.StatusOK, map[string]any{"valid": true})
		return
	}
	if !config.VerifyPIN(req.PIN, curCfg.PinHash) {
		writeJSONError(w, http.StatusForbidden, "Неверный PIN-код")
		return
	}
	if ds, ok := s.secrets.(*secrets.DefaultStore); ok && ds.IsEncryptedOnDisk() {
		_ = ds.UnlockWithPIN(req.PIN)
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true})
}

func (s *Server) handlePrivacyRecoverPIN(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RecoveryCode string `json:"recovery_code"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	curCfg := s.currentConfig()
	if curCfg.PinRecoveryHash == "" {
		writeJSONError(w, http.StatusBadRequest, "Код восстановления не настроен. Используйте ediary -reset-pin")
		return
	}
	if !config.VerifyRecoveryCode(req.RecoveryCode, curCfg.PinRecoveryHash) {
		writeJSONError(w, http.StatusForbidden, "Неверный код восстановления")
		return
	}
	if ds, ok := s.secrets.(*secrets.DefaultStore); ok && ds.IsEncryptedOnDisk() {
		_ = ds.WipeEncrypted()
	}
	s.updateConfig(func(c *config.Config) {
		c.PinHash = ""
		c.PinRecoveryHash = ""
	})
	logging.Logf("info", "privacy", "local PIN cleared via recovery code")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "has_pin": false, "secrets_wiped": true})
}

func (s *Server) handleAccessibilityStatus(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.GetAccessibilityStatus == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"supported": runtime.GOOS == "darwin",
			"trusted":   true,
			"os":        runtime.GOOS,
		})
		return
	}
	supported, trusted := s.desktop.GetAccessibilityStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"supported": supported,
		"trusted":   trusted,
		"os":        runtime.GOOS,
	})
}

func (s *Server) handleAccessibilityOpen(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.OpenAccessibilitySettings == nil {
		writeJSONError(w, http.StatusNotImplemented, "desktop only")
		return
	}
	if err := s.desktop.OpenAccessibilitySettings(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDiagnosticsLog(w http.ResponseWriter, _ *http.Request) {
	lg := logging.Default()
	if lg == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"content": fmt.Sprintf("ediary v%s (%s/%s) — log not initialized\n", s.desktop.Version, runtime.GOOS, runtime.GOARCH),
			"dir":     logging.DefaultDir(),
		})
		return
	}
	content, err := lg.ReadRecent(256 << 10)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"content": content,
		"dir":     lg.Dir(),
	})
}

func (s *Server) handleDiagnosticsLogDownload(w http.ResponseWriter, _ *http.Request) {
	lg := logging.Default()
	content := ""
	if lg != nil {
		content, _ = lg.ReadRecent(logging.MaxFileSize * logging.MaxFiles)
	}
	if content == "" {
		content = fmt.Sprintf("%s [INFO] [app] ediary v%s (%s/%s) — no events recorded yet\n",
			time.Now().Format(time.RFC3339), s.desktop.Version, runtime.GOOS, runtime.GOARCH)
	}
	filename := fmt.Sprintf("ediary-diagnostic-%s.log", time.Now().Format("2006-01-02"))
	// Ensure path safety (fixed generated name).
	filename = filepath.Base(filename)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write([]byte(content))
}

func (s *Server) handleQuickCaptureStatus(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	live := d.LiveLessonStatus(s.now())
	writeJSON(w, http.StatusOK, map[string]any{
		"live_lesson": live,
	})
}

func (s *Server) handleOpenQuickCapture(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.OnOpenQuickCapture == nil {
		writeJSONError(w, http.StatusNotImplemented, "desktop only")
		return
	}
	if err := s.desktop.OnOpenQuickCapture(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// sanitizeBundleConfig strips tokens, cookies, passwords, and PIN hashes from config.json before export.
func sanitizeBundleConfig(raw []byte) ([]byte, error) {
	var cfg config.Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return raw, err
	}
	cfg.Telegram.Token = ""
	cfg.Web.Token = ""
	cfg.Web.CalendarToken = ""
	cfg.PinHash = ""
	cfg.PinRecoveryHash = ""
	for k, p := range cfg.Providers {
		p.Token = ""
		p.Cookies = ""
		cfg.Providers[k] = p
	}
	return json.Marshal(cfg, jsontext.WithIndent("  "))
}

func (s *Server) bundleBaseDBPath() string {
	if strings.TrimSpace(s.desktop.BaseDBPath) != "" {
		return s.desktop.BaseDBPath
	}
	return s.store.Path()
}

func (s *Server) checkpointCurrentStore() {
	type checkpointer interface {
		CheckpointWAL(mode string) error
	}
	if sw, ok := s.store.(*storage.SwitchableStore); ok {
		if cp, ok := sw.Inner().(checkpointer); ok {
			_ = cp.CheckpointWAL("TRUNCATE")
		}
		return
	}
	if cp, ok := s.store.(checkpointer); ok {
		_ = cp.CheckpointWAL("TRUNCATE")
	}
}

func (s *Server) handleBundleExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	_ = decodeJSONBody(r, &req)
	s.checkpointCurrentStore()

	data, filename, manifest, err := storage.ExportBundle(storage.ExportBundleOptions{
		AppVersion:     s.desktop.Version,
		BaseDBPath:     s.bundleBaseDBPath(),
		ConfigPath:     s.desktop.ConfigPath,
		Passphrase:     req.Passphrase,
		Now:            s.now(),
		SanitizeConfig: sanitizeBundleConfig,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	logging.Logf("info", "bundle", "exported portable bundle %s (%d profiles, encrypted=%v)", filename, manifest.ProfilesCount, manifest.Encrypted)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(filename)))
	w.Header().Set("X-Ediary-Profiles-Count", strconv.Itoa(manifest.ProfilesCount))
	_, _ = w.Write(data)
}

func (s *Server) handleBundlePreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DataB64    string `json:"data_b64"`
		Passphrase string `json:"passphrase"`
	}
	if err := decodeJSONBodyLimit(r, &req, 64<<20); err != nil || strings.TrimSpace(req.DataB64) == "" {
		writeJSONError(w, http.StatusBadRequest, "data_b64 is required")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.DataB64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid base64 archive")
		return
	}
	manifest, err := storage.PreviewBundle(raw, req.Passphrase)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"manifest": manifest})
}

func (s *Server) handleBundleRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DataB64    string `json:"data_b64"`
		Passphrase string `json:"passphrase"`
	}
	if err := decodeJSONBodyLimit(r, &req, 64<<20); err != nil || strings.TrimSpace(req.DataB64) == "" {
		writeJSONError(w, http.StatusBadRequest, "data_b64 is required")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.DataB64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid base64 archive")
		return
	}
	s.checkpointCurrentStore()
	manifest, safetyDir, err := storage.RestoreBundle(storage.RestoreBundleOptions{
		Data:       raw,
		Passphrase: req.Passphrase,
		BaseDBPath: s.bundleBaseDBPath(),
		ConfigPath: s.desktop.ConfigPath,
		Now:        s.now(),
	})
	if err != nil {
		logging.Logf("error", "bundle", "restore failed: %v", err)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Reload config and diary store in place so the user sees restored data immediately.
	targetDB := s.bundleBaseDBPath()
	if s.desktop.ConfigPath != "" {
		if _, err := os.Stat(s.desktop.ConfigPath); err == nil {
			reloaded := config.LoadFrom(s.desktop.ConfigPath)
			s.SyncConfig(reloaded)
			targetDB = reloaded.ResolveActiveDBPath(targetDB, reloaded.ActiveProfileID == "")
		}
	}
	if sw, ok := s.store.(*storage.SwitchableStore); ok {
		if next, oErr := storage.OpenSQLite(targetDB, "ru"); oErr == nil {
			_ = sw.Switch(next)
		}
	} else {
		_, _, _ = s.store.Reload()
	}
	s.notifyChange()
	logging.Logf("info", "bundle", "restored %d profiles (safety backup: %s)", manifest.ProfilesCount, filepath.Base(safetyDir))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"manifest":   manifest,
		"safety_dir": filepath.Base(safetyDir),
	})
}

func (s *Server) handleReportIssueURL(w http.ResponseWriter, _ *http.Request) {
	u := BuildIssueURL(s.desktop.Version)
	writeJSON(w, http.StatusOK, map[string]string{
		"url":     u,
		"version": s.desktop.Version,
		"os":      runtime.GOOS,
		"arch":    runtime.GOARCH,
	})
}

// BuildIssueURL constructs a prefilled GitHub Issue link with diagnostics metadata.
func BuildIssueURL(version string) string {
	body := fmt.Sprintf(
		"### Описание проблемы / Description\n\n\n### Среда / Environment\n- ediary: `v%s` (schema v%d)\n- OS: `%s/%s`\n\n### Обезличенный дамп (по желанию)\nПриложите файл из *Настройки → Подключение дневника → Скачать обезличенный дамп* (в нём удалены ФИО, школа, телефоны и токены).\n",
		version, domain.CurrentSchemaVersion, runtime.GOOS, runtime.GOARCH,
	)
	q := url.Values{
		"title": {"[Bug] "},
		"body":  {body},
	}
	return "https://github.com/" + updater.DefaultRepo + "/issues/new?" + q.Encode()
}
