package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/providers"
	"ediary/internal/secrets"
	"ediary/internal/service"
	"ediary/internal/storage"
)

func (s *Server) registerV6Routes() {
	s.mux.HandleFunc("GET /api/v1/app/info", s.requireAuth(s.handleGetAppInfo))
	s.mux.HandleFunc("POST /api/v1/onboarding/complete", s.requireAuth(s.handleOnboardingComplete))

	s.mux.HandleFunc("GET /api/v1/profiles", s.requireAuth(s.handleGetProfiles))
	s.mux.HandleFunc("POST /api/v1/profiles", s.requireAuth(s.handleCreateProfile))
	s.mux.HandleFunc("POST /api/v1/profiles/switch", s.requireAuth(s.handleSwitchProfile))

	s.mux.HandleFunc("GET /api/v1/config", s.requireAuth(s.handleGetAppConfig))
	s.mux.HandleFunc("PATCH /api/v1/config", s.requireAuth(s.handlePatchAppConfig))

	s.mux.HandleFunc("GET /api/v1/providers", s.requireAuth(s.handleGetProviders))
	s.mux.HandleFunc("POST /api/v1/providers/{id}/auth", s.requireAuth(s.handleProviderAuth))
	s.mux.HandleFunc("POST /api/v1/providers/{id}/connect", s.requireAuth(s.handleProviderConnect))
	s.mux.HandleFunc("POST /api/v1/providers/accounts", s.requireAuth(s.handleCreateProviderAccount))
	s.mux.HandleFunc("PATCH /api/v1/providers/accounts/{id}", s.requireAuth(s.handlePatchProviderAccount))
	s.mux.HandleFunc("DELETE /api/v1/providers/accounts/{id}", s.requireAuth(s.handleDeleteProviderAccount))
	s.mux.HandleFunc("POST /api/v1/providers/accounts/{id}/sync", s.requireAuth(s.handleSyncProviderAccount))
	s.mux.HandleFunc("GET /api/v1/providers/accounts/{id}/history", s.requireAuth(s.handleProviderSyncHistory))
	s.mux.HandleFunc("POST /api/v1/providers/accounts/{id}/rollback", s.requireAuth(s.handleProviderRollback))

	s.mux.HandleFunc("POST /api/v1/import/csv", s.requireAuth(s.handleImportCSV))
	s.mux.HandleFunc("POST /api/v1/backup", s.requireAuth(s.handleCreateBackup))

	s.mux.HandleFunc("GET /api/v1/desktop/lan", s.requireAuth(s.handleGetLANStatus))
	s.mux.HandleFunc("POST /api/v1/desktop/lan", s.requireAuth(s.handleSetLAN))
	s.mux.HandleFunc("POST /api/v1/desktop/autostart", s.requireAuth(s.handleSetAutostart))
	s.mux.HandleFunc("POST /api/v1/desktop/install-cli", s.requireAuth(s.handleInstallCLI))
	s.mux.HandleFunc("GET /api/v1/desktop/doctor", s.requireAuth(s.handleDoctor))
	s.mux.HandleFunc("GET /api/v1/desktop/mcp-config", s.requireAuth(s.handleMCPConfig))

	s.mux.HandleFunc("GET /api/v1/telegram/status", s.requireAuth(s.handleTelegramStatus))
	s.mux.HandleFunc("POST /api/v1/telegram/configure", s.requireAuth(s.handleTelegramConfigure))
}

func (s *Server) currentConfig() config.Config {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg
}

// IsOfflineMode reports whether network features and auto-refresh are paused by the user.
func (s *Server) IsOfflineMode() bool {
	return s.currentConfig().OfflineMode
}

// SyncConfig updates the server's in-memory configuration after an external change
// (for example, when the desktop shell switches to an isolated synced profile).
func (s *Server) SyncConfig(cfg config.Config) {
	cfg.Normalize()
	s.cfgMu.Lock()
	s.cfg = cfg
	s.cfgMu.Unlock()
}

func (s *Server) updateConfig(fn func(*config.Config)) config.Config {
	s.cfgMu.Lock()
	cfg := s.cfg
	fn(&cfg)
	cfg.Normalize()
	s.cfg = cfg
	path := s.desktop.ConfigPath
	cb := s.desktop.OnConfigChanged
	s.cfgMu.Unlock()

	if strings.TrimSpace(path) != "" {
		_ = config.SaveTo(path, cfg)
	} else {
		_, _ = config.Save(cfg)
	}
	if cb != nil {
		cb(cfg)
	}
	return cfg
}

func (s *Server) providerStore() storage.ProviderStore {
	if ps, ok := s.store.(storage.ProviderStore); ok {
		return ps
	}
	return nil
}

func (s *Server) handleGetAppInfo(w http.ResponseWriter, r *http.Request) {
	cfg := s.currentConfig()
	d, _, _ := s.store.Reload()
	lang := "ru"
	owner := ""
	hasData := false
	if d != nil {
		if d.Settings.Language != "" {
			lang = d.Settings.Language
		}
		owner = d.Owner
		hasData = len(d.Grades) > 0 || len(d.Homeworks) > 0 || len(d.Schedule) > 0 || len(d.Subjects) > 0
	}
	var accounts []storage.ProviderAccount
	if ps := s.providerStore(); ps != nil {
		accounts, _ = ps.ListProviderAccounts()
	}
	autostart := cfg.Desktop.LaunchAtLogin
	if s.desktop.IsAutostartEnabled != nil {
		autostart = s.desktop.IsAutostartEnabled()
	}
	lanEnabled := cfg.Desktop.LanAccess
	lanURL := ""
	lanQR := ""
	if s.desktop.GetLANStatus != nil {
		lanEnabled, lanURL, lanQR = s.desktop.GetLANStatus()
	} else if !IsLoopbackListenAddr(s.addr) {
		lanEnabled = true
		if _, port, err := splitHostPortSafe(s.addr); err == nil {
			if ip := DetectLANIP(); ip != "" {
				lanURL = fmt.Sprintf("http://%s:%s/#token=%s", ip, port, s.token)
				lanQR, _ = EncodeQRDataURL(lanURL, 240)
			}
		}
	}
	hasSyncedProfile := false
	for _, p := range cfg.Profiles {
		if p.Kind == "synced" {
			hasSyncedProfile = true
			break
		}
	}
	onboardingNeeded := !cfg.OnboardingDone && !hasData && len(accounts) == 0 && !hasSyncedProfile
	profiles, activeID := s.listProfilesWithDefault(cfg)
	academicMode := domain.AcademicModeSchool
	if d != nil && d.Settings.AcademicMode != "" {
		academicMode = domain.NormalizeAcademicMode(d.Settings.AcademicMode)
	}
	for _, p := range profiles {
		if p.ID == activeID && p.AcademicMode != "" {
			academicMode = domain.NormalizeAcademicMode(p.AcademicMode)
			break
		}
	}
	secretsEnc := false
	if ds, ok := s.secrets.(*secrets.DefaultStore); ok {
		secretsEnc = ds.IsEncryptedOnDisk()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":           s.desktop.Version,
		"schema_version":    domain.CurrentSchemaVersion,
		"desktop_mode":      s.desktop.DesktopMode,
		"onboarding_needed": onboardingNeeded,
		"owner":             owner,
		"language":          lang,
		"theme":             cfg.Theme,
		"ui_mode":           cfg.UIMode,
		"academic_mode":     academicMode,
		"enabled_modules":   cfg.EnabledModules,
		"check_updates":     cfg.CheckUpdates,
		"offline_mode":      cfg.OfflineMode,
		"privacy_mode":      cfg.PrivacyMode,
		"has_pin":           cfg.PinHash != "",
		"has_recovery":      cfg.PinRecoveryHash != "",
		"secrets_encrypted": secretsEnc,
		"active_profile_id": activeID,
		"profiles":          profiles,
		"desktop": map[string]any{
			"launch_at_login":      autostart,
			"minimize_to_tray":     cfg.Desktop.MinimizeToTray,
			"notifications":        cfg.Desktop.Notifications,
			"lan_access":           lanEnabled,
			"lan_url":              lanURL,
			"lan_qr":               lanQR,
			"quick_capture_hotkey": cfg.Desktop.QuickCaptureHotkey,
		},
		"providers_count": len(accounts),
	})
}

func (s *Server) baseDBPath() string {
	if strings.TrimSpace(s.desktop.BaseDBPath) != "" {
		return s.desktop.BaseDBPath
	}
	return s.store.Path()
}

func (s *Server) listProfilesWithDefault(cfg config.Config) ([]config.ProfileEntry, string) {
	base := s.baseDBPath()
	list := make([]config.ProfileEntry, 0, len(cfg.Profiles)+1)
	hasLocal := false
	for _, p := range cfg.Profiles {
		if p.ID == "local" {
			hasLocal = true
		}
		list = append(list, p)
	}
	if !hasLocal && base != "" && base != ":memory:" {
		list = append([]config.ProfileEntry{{
			ID:     "local",
			Name:   "Локальный",
			Kind:   "local",
			DBPath: base,
		}}, list...)
	}
	activeID := cfg.ActiveProfileID
	if activeID == "" {
		activeID = "local"
	}
	return list, activeID
}

// ForceReloadSSE resets SSE revision tracking after a profile switch and pushes a reload event.
func (s *Server) ForceReloadSSE() {
	if s.broker != nil {
		s.broker.forceReload()
	}
}

// BroadcastAction pushes a native menu / hotkey UI action to all connected web/desktop clients.
func (s *Server) BroadcastAction(payload map[string]any) {
	if s.broker != nil {
		s.broker.broadcastAction(payload)
	}
}

func (s *Server) ensureAndSwitchProfile(id, name, kind, provider string) (config.ProfileEntry, error) {
	base := s.baseDBPath()
	if base == "" || base == ":memory:" {
		return config.ProfileEntry{}, fmt.Errorf("profile switching unavailable for in-memory database")
	}
	cleanID := strings.NewReplacer("/", "-", "\\", "-", " ", "-", "..", "-").Replace(strings.TrimSpace(id))
	if cleanID == "" {
		return config.ProfileEntry{}, fmt.Errorf("profile id is required")
	}
	dbPath := base
	if cleanID != "local" {
		dbPath = filepath.Join(filepath.Dir(base), "profiles", cleanID+".db")
	}
	entry := config.ProfileEntry{
		ID:       cleanID,
		Name:     strings.TrimSpace(name),
		Kind:     kind,
		Provider: provider,
		DBPath:   dbPath,
	}
	if entry.Name == "" {
		if cleanID == "local" {
			entry.Name = "Локальный"
		} else {
			entry.Name = cleanID
		}
	}
	if entry.Kind != "synced" {
		entry.Kind = "local"
	}

	s.updateConfig(func(c *config.Config) {
		hasLocal := false
		found := false
		for i := range c.Profiles {
			if c.Profiles[i].ID == "local" {
				hasLocal = true
			}
			if c.Profiles[i].ID == entry.ID {
				c.Profiles[i] = entry
				found = true
			}
		}
		if !hasLocal {
			c.Profiles = append([]config.ProfileEntry{{
				ID:     "local",
				Name:   "Локальный",
				Kind:   "local",
				DBPath: base,
			}}, c.Profiles...)
		}
		if !found {
			c.Profiles = append(c.Profiles, entry)
		}
		c.ActiveProfileID = entry.ID
	})

	if sw, ok := s.store.(*storage.SwitchableStore); ok {
		curPath, _ := filepath.Abs(sw.Path())
		nextPath, _ := filepath.Abs(entry.DBPath)
		if curPath != nextPath {
			nextStore, err := storage.OpenSQLite(entry.DBPath, "ru")
			if err != nil {
				return entry, err
			}
			if err := sw.Switch(nextStore); err != nil {
				return entry, err
			}
		}
		s.ForceReloadSSE()
		return entry, nil
	}
	if s.desktop.OnSwitchProfile != nil {
		if err := s.desktop.OnSwitchProfile(entry.ID); err != nil {
			return entry, err
		}
		s.ForceReloadSSE()
	}
	return entry, nil
}

func (s *Server) handleGetProfiles(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	list, activeID := s.listProfilesWithDefault(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"active_profile_id": activeID,
		"profiles":          list,
	})
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string `json:"name"`
		AcademicMode string `json:"academic_mode"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeJSONError(w, http.StatusBadRequest, "Укажите название профиля")
		return
	}
	mode := domain.NormalizeAcademicMode(req.AcademicMode)
	id := fmt.Sprintf("local-%d", time.Now().UnixNano())
	entry, err := s.ensureAndSwitchProfile(id, req.Name, "local", "")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	entry.AcademicMode = mode
	s.updateConfig(func(c *config.Config) {
		for i := range c.Profiles {
			if c.Profiles[i].ID == entry.ID {
				c.Profiles[i].AcademicMode = mode
			}
		}
	})
	if mode == domain.AcademicModeUniversity {
		_, _ = s.store.UpdateWithMeta(domain.OriginWeb, "Set university mode on profile create", func(d *domain.Diary) error {
			d.Settings.AcademicMode = mode
			for i := range d.Years {
				if d.Years[i].Year == d.ActiveYear() {
					d.Years[i].PeriodMode = domain.PeriodModeSemesters
				}
			}
			return nil
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "profile": entry})
}

func (s *Server) handleSwitchProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeJSONError(w, http.StatusBadRequest, "profile id is required")
		return
	}
	cfg := s.currentConfig()
	list, _ := s.listProfilesWithDefault(cfg)
	var target *config.ProfileEntry
	for i := range list {
		if list[i].ID == req.ID {
			target = &list[i]
			break
		}
	}
	if target == nil {
		writeJSONError(w, http.StatusNotFound, "Профиль не найден")
		return
	}
	entry, err := s.ensureAndSwitchProfile(target.ID, target.Name, target.Kind, target.Provider)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "profile": entry})
}

func (s *Server) handleOnboardingComplete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode     string `json:"mode"` // manual | demo
		Owner    string `json:"owner"`
		Language string `json:"language"`
		Theme    string `json:"theme"`
	}
	_ = decodeJSONBody(r, &req)
	now := s.now()
	lang := req.Language
	if lang == "" {
		lang = "ru"
	}
	_, err := s.store.Update(func(d *domain.Diary) error {
		d.Settings.Language = lang
		if req.Mode == "demo" {
			demo := domain.NewDemoDiary(lang, now)
			*d = *demo
			return nil
		}
		if strings.TrimSpace(req.Owner) != "" {
			d.Owner = strings.TrimSpace(req.Owner)
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.updateConfig(func(cfg *config.Config) {
		cfg.OnboardingDone = true
		if req.Theme != "" {
			cfg.Theme = req.Theme
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetAppConfig(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	// Strip secrets before sending config to UI!
	safe := cfg
	safe.Telegram.Token = ""
	safe.Web.Token = ""
	safe.Web.CalendarToken = ""
	safe.Providers = nil
	d, _, _ := s.store.Reload()
	lang := "ru"
	owner := ""
	if d != nil {
		lang = d.Settings.Language
		owner = d.Owner
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ui_mode":         safe.UIMode,
		"enabled_modules": safe.EnabledModules,
		"onboarding_done": safe.OnboardingDone,
		"theme":           safe.Theme,
		"timezone":        safe.Timezone,
		"language":        lang,
		"owner":           owner,
		"period_mode": func() string {
			if d != nil {
				return d.ActiveYearConfig().PeriodMode
			}
			return domain.PeriodModeQuarters
		}(),
		"desktop":                   safe.Desktop,
		"focus_goal_daily_min":      safe.FocusGoalDailyMin,
		"focus_goal_weekly_min":     safe.FocusGoalWeeklyMin,
		"attendance_warn_threshold": safe.AttendanceWarnThreshold,
		"auto_backup_daily":         safe.AutoBackupDaily,
		"check_updates":             safe.CheckUpdates,
		"offline_mode":              safe.OfflineMode,
		"confirm_destructive":       safe.ConfirmDestructive,
	})
}

func (s *Server) handlePatchAppConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UIMode               *string         `json:"ui_mode"`
		EnabledModules       map[string]bool `json:"enabled_modules"`
		Theme                *string         `json:"theme"`
		Language             *string         `json:"language"`
		Owner                *string         `json:"owner"`
		PeriodMode           *string         `json:"period_mode"`
		OnboardingDone       *bool           `json:"onboarding_done"`
		AutoBackupDaily      *bool           `json:"auto_backup_daily"`
		CheckUpdates         *bool           `json:"check_updates"`
		OfflineMode          *bool           `json:"offline_mode"`
		PrivacyMode          *bool           `json:"privacy_mode"`
		MinimizeToTray       *bool           `json:"minimize_to_tray"`
		Notifications        *bool           `json:"notifications"`
		QuietHoursEnabled    *bool           `json:"quiet_hours_enabled"`
		QuietHoursStart      *string         `json:"quiet_hours_start"`
		QuietHoursEnd        *string         `json:"quiet_hours_end"`
		EveningDigestEnabled *bool           `json:"evening_digest_enabled"`
		EveningDigestTime    *string         `json:"evening_digest_time"`
		QuickCaptureHotkey   *string         `json:"quick_capture_hotkey"`
		FocusGoalDailyMin    *int            `json:"focus_goal_daily_min"`
		FocusGoalWeekMin     *int            `json:"focus_goal_weekly_min"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Неверный формат запроса")
		return
	}
	var hotkeyErr error
	cfg := s.updateConfig(func(c *config.Config) {
		if req.UIMode != nil {
			c.UIMode = *req.UIMode
		}
		if req.EnabledModules != nil {
			if c.EnabledModules == nil {
				c.EnabledModules = map[string]bool{}
			}
			for k, v := range req.EnabledModules {
				c.EnabledModules[strings.ToLower(strings.TrimSpace(k))] = v
			}
		}
		if req.Theme != nil && strings.TrimSpace(*req.Theme) != "" {
			c.Theme = strings.TrimSpace(*req.Theme)
		}
		if req.OnboardingDone != nil {
			c.OnboardingDone = *req.OnboardingDone
		}
		if req.AutoBackupDaily != nil {
			c.AutoBackupDaily = *req.AutoBackupDaily
		}
		if req.CheckUpdates != nil {
			c.CheckUpdates = *req.CheckUpdates
		}
		if req.OfflineMode != nil {
			c.OfflineMode = *req.OfflineMode
		}
		if req.PrivacyMode != nil {
			c.PrivacyMode = *req.PrivacyMode
		}
		if req.MinimizeToTray != nil {
			c.Desktop.MinimizeToTray = *req.MinimizeToTray
		}
		if req.Notifications != nil {
			c.Desktop.Notifications = *req.Notifications
		}
		if req.QuietHoursEnabled != nil {
			c.Desktop.QuietHoursEnabled = *req.QuietHoursEnabled
		}
		if req.QuietHoursStart != nil {
			c.Desktop.QuietHoursStart = strings.TrimSpace(*req.QuietHoursStart)
		}
		if req.QuietHoursEnd != nil {
			c.Desktop.QuietHoursEnd = strings.TrimSpace(*req.QuietHoursEnd)
		}
		if req.EveningDigestEnabled != nil {
			c.Desktop.EveningDigestEnabled = *req.EveningDigestEnabled
		}
		if req.EveningDigestTime != nil {
			c.Desktop.EveningDigestTime = strings.TrimSpace(*req.EveningDigestTime)
		}
		if req.QuickCaptureHotkey != nil {
			hk := strings.TrimSpace(*req.QuickCaptureHotkey)
			if s.desktop.OnSetQuickCaptureHotkey != nil {
				if err := s.desktop.OnSetQuickCaptureHotkey(hk); err != nil {
					hotkeyErr = err
					return
				}
			}
			c.Desktop.QuickCaptureHotkey = hk
		}
		if req.FocusGoalDailyMin != nil {
			c.FocusGoalDailyMin = *req.FocusGoalDailyMin
		}
		if req.FocusGoalWeekMin != nil {
			c.FocusGoalWeeklyMin = *req.FocusGoalWeekMin
		}
	})
	if hotkeyErr != nil {
		writeJSONError(w, http.StatusBadRequest, hotkeyErr.Error())
		return
	}
	if req.Language != nil || req.Owner != nil || req.PeriodMode != nil || req.FocusGoalDailyMin != nil || req.FocusGoalWeekMin != nil {
		now := s.now()
		_, _ = s.store.Update(func(d *domain.Diary) error {
			if req.Language != nil && strings.TrimSpace(*req.Language) != "" {
				d.Settings.Language = strings.ToLower(strings.TrimSpace(*req.Language))
			}
			if req.Owner != nil && strings.TrimSpace(*req.Owner) != "" {
				d.Owner = strings.TrimSpace(*req.Owner)
			}
			if req.PeriodMode != nil && strings.TrimSpace(*req.PeriodMode) != "" {
				mode := domain.NormalizePeriodMode(*req.PeriodMode)
				year := d.ActiveYear()
				d.UpdateActiveYearConfig(func(yc *domain.YearConfig) {
					yc.PeriodMode = mode
				}, now)
				// Re-bucket non-frozen grades in active year onto the newly selected period mode.
				maxP := d.YearConfigFor(year).PeriodCount()
				for i := range d.Grades {
					if d.Grades[i].AcademicYear != year || d.IsPeriodFrozenForYear(year, d.Grades[i].Period) {
						continue
					}
					re := domain.DefaultPeriod(d.Grades[i].Date, mode)
					if re >= 1 && re <= maxP {
						d.Grades[i].Period = re
					}
				}
			}
			if req.FocusGoalDailyMin != nil {
				d.Settings.FocusDailyGoalMin = *req.FocusGoalDailyMin
			}
			if req.FocusGoalWeekMin != nil {
				d.Settings.FocusWeeklyGoalMin = *req.FocusGoalWeekMin
			}
			return nil
		})
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"ui_mode":         cfg.UIMode,
		"theme":           cfg.Theme,
		"offline_mode":    cfg.OfflineMode,
		"enabled_modules": cfg.EnabledModules,
		"desktop":         cfg.Desktop,
	})
}

func (s *Server) handleGetProviders(w http.ResponseWriter, _ *http.Request) {
	descs := s.registry.Descriptors()
	var accounts []storage.ProviderAccount
	if ps := s.providerStore(); ps != nil {
		accounts, _ = ps.ListProviderAccounts()
	}
	now := s.now()
	type accountView struct {
		storage.ProviderAccount
		TokenExpiresAt    string `json:"token_expires_at,omitempty"`
		TokenExpiringSoon bool   `json:"token_expiring_soon,omitzero"`
		SessionExpired    bool   `json:"session_expired,omitzero"`
	}
	views := make([]accountView, 0, len(accounts))
	for _, a := range accounts {
		v := accountView{ProviderAccount: a, SessionExpired: a.Status == "expired"}
		if s.secrets != nil {
			if tok, _, _, _, err := s.secrets.GetProviderToken(a.Provider); err == nil && tok != "" {
				exp := providers.ExtractJWTExpiry(tok)
				if !exp.IsZero() {
					v.TokenExpiresAt = exp.Format(time.RFC3339)
					if !now.Before(exp) {
						v.SessionExpired = true
					} else if exp.Sub(now) <= 24*time.Hour {
						v.TokenExpiringSoon = true
					}
				}
			}
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers":    descs,
		"accounts":     views,
		"desktop_mode": s.desktop.DesktopMode,
	})
}

func (s *Server) handleProviderAuth(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	prov, err := s.registry.Get(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	if prov.Descriptor().Status == providers.StatusComingSoon {
		writeJSONError(w, http.StatusNotImplemented, "Этот портал пока в разработке — доступен импорт оценок из CSV")
		return
	}
	var req struct {
		Input       string `json:"input"`
		BaseURL     string `json:"base_url"`
		AutoConnect bool   `json:"auto_connect"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Неверный формат запроса")
		return
	}
	var mesReqProv *providers.MESProvider
	if _, ok := prov.(*providers.MESProvider); ok && strings.TrimSpace(req.BaseURL) != "" {
		validatedURL, vErr := providers.ValidateMESBaseURL(req.BaseURL)
		if vErr != nil {
			writeJSONError(w, http.StatusBadRequest, vErr.Error())
			return
		}
		mesReqProv = providers.NewMESProvider(validatedURL)
		prov = mesReqProv
	}
	sess, err := providers.ParseAuthInput(req.Input)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Не удалось найти токен сессии. Скопируйте X-JWT-Token или команду Copy as cURL.")
		return
	}
	if providers.IsJWTExpired(sess.Token, s.now(), 30*time.Second) {
		writeJSONError(w, http.StatusUnauthorized, "Срок действия токена истёк — войдите в дневник заново")
		return
	}

	profiles, err := prov.ListProfiles(r.Context(), sess, func(updated providers.Session) {
		sess = updated
	})
	if err != nil {
		status := http.StatusBadGateway
		msg := "Не удалось подключиться к порталу. Проверьте интернет и попробуйте снова."
		if errors.Is(err, providers.ErrSessionExpired) {
			status = http.StatusUnauthorized
			msg = "Сессия истекла — войдите заново"
		}
		writeJSONError(w, status, msg)
		return
	}
	if mesReqProv != nil {
		if orig, gErr := s.registry.Get(id); gErr == nil {
			if origMP, ok := orig.(*providers.MESProvider); ok {
				origMP.SetBaseURL(req.BaseURL)
			}
		}
	}

	backend, err := s.secrets.SetProviderToken(id, sess.Token, sess.Cookies, sess.UserAgent)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Не удалось сохранить сессию")
		return
	}
	connected := false
	if req.AutoConnect && len(profiles) == 1 {
		if ps := s.providerStore(); ps != nil {
			p := profiles[0]
			acct, uErr := ps.UpsertProviderAccount(storage.ProviderAccount{
				Provider:          id,
				ExternalAccountID: p.ExternalID,
				DisplayName:       p.FullName,
				School:            p.School,
				ClassName:         p.ClassName,
				Enabled:           true,
				PollIntervalMin:   30,
				PauseNight:        true,
				PauseHolidays:     true,
				Status:            "connected",
			})
			if uErr == nil {
				connected = true
				s.ForceReloadSSE()
				if s.desktop.Scheduler != nil {
					acctID := acct.ID
					go func() {
						_, _ = s.desktop.Scheduler.SyncNow(context.Background(), acctID, false)
						s.ForceReloadSSE()
					}()
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"secret_backend": backend,
		"profiles":       profiles,
		"connected":      connected,
	})
}

func (s *Server) handleProviderConnect(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	prov, err := s.registry.Get(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	if prov.Descriptor().Status == providers.StatusComingSoon {
		writeJSONError(w, http.StatusNotImplemented, "Этот портал пока в разработке")
		return
	}
	if s.desktop.OnOpenNativeAuth == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"desktop_only": true,
			"message":      "В веб-режиме используйте альтернативный вход по токену или cURL",
		})
		return
	}
	var req struct {
		BaseURL string `json:"base_url"`
	}
	_ = decodeJSONBody(r, &req)
	if mp, ok := prov.(*providers.MESProvider); ok && strings.TrimSpace(req.BaseURL) != "" {
		validatedURL, vErr := providers.ValidateMESBaseURL(req.BaseURL)
		if vErr != nil {
			writeJSONError(w, http.StatusBadRequest, vErr.Error())
			return
		}
		mp.SetBaseURL(validatedURL)
	}
	if err := s.desktop.OnOpenNativeAuth(id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "opened": true})
}

func (s *Server) handleCreateProviderAccount(w http.ResponseWriter, r *http.Request) {
	ps := s.providerStore()
	if ps == nil {
		writeJSONError(w, http.StatusNotImplemented, "Хранилище подключений недоступно")
		return
	}
	var req struct {
		Provider          string `json:"provider"`
		ExternalAccountID string `json:"external_account_id"`
		DisplayName       string `json:"display_name"`
		School            string `json:"school"`
		ClassName         string `json:"class_name"`
		PollIntervalMin   int    `json:"poll_interval_min"`
		SyncNow           *bool  `json:"sync_now"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Неверный формат запроса")
		return
	}
	if _, err := s.registry.Get(strings.ToLower(strings.TrimSpace(req.Provider))); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Неизвестный провайдер")
		return
	}
	if req.PollIntervalMin <= 0 {
		req.PollIntervalMin = 30
	}
	// Automatically switch to an isolated synced profile DB so local/demo grades never mix with portal grades.
	if req.ExternalAccountID != "" && s.baseDBPath() != "" && s.baseDBPath() != ":memory:" {
		if _, isSwitchable := s.store.(*storage.SwitchableStore); isSwitchable {
			profID := fmt.Sprintf("%s-%s", strings.ToLower(strings.TrimSpace(req.Provider)), strings.TrimSpace(req.ExternalAccountID))
			profName := strings.TrimSpace(req.DisplayName)
			if profName == "" {
				profName = strings.ToUpper(req.Provider)
			}
			if _, err := s.ensureAndSwitchProfile(profID, profName, "synced", req.Provider); err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			ps = s.providerStore()
		}
	}
	acct, err := ps.UpsertProviderAccount(storage.ProviderAccount{
		Provider:          req.Provider,
		ExternalAccountID: req.ExternalAccountID,
		DisplayName:       req.DisplayName,
		School:            req.School,
		ClassName:         req.ClassName,
		Enabled:           true,
		PollIntervalMin:   req.PollIntervalMin,
		PauseNight:        true,
		PauseHolidays:     true,
		Status:            "connected",
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.updateConfig(func(c *config.Config) {
		c.OnboardingDone = true
	})

	var syncRes *service.SyncResult
	doSync := req.SyncNow == nil || *req.SyncNow
	if doSync {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		var sr service.SyncResult
		var sErr error
		if s.scheduler != nil {
			sr, sErr = s.scheduler.SyncNow(ctx, acct.ID, false)
		} else {
			sr, sErr = service.SyncAccount(ctx, ps, s.secrets, s.registry, acct.ID, service.SyncOptions{
				Now:                s.now(),
				AllowDeleteMissing: true,
			})
		}
		if sErr == nil {
			syncRes = &sr
		} else {
			sr.Error = sErr.Error()
			syncRes = &sr
		}
		if fresh, ok, _ := ps.GetProviderAccount(acct.ID); ok {
			acct = fresh
		}
	}
	s.ForceReloadSSE()
	writeJSON(w, http.StatusOK, map[string]any{
		"account": acct,
		"sync":    syncRes,
	})
}

func (s *Server) handlePatchProviderAccount(w http.ResponseWriter, r *http.Request) {
	ps := s.providerStore()
	if ps == nil {
		writeJSONError(w, http.StatusNotImplemented, "Хранилище подключений недоступно")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid account id")
		return
	}
	acct, found, err := ps.GetProviderAccount(id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeJSONError(w, http.StatusNotFound, "Аккаунт не найден")
		return
	}
	var req struct {
		Enabled         *bool `json:"enabled"`
		PollIntervalMin *int  `json:"poll_interval_min"`
		PauseNight      *bool `json:"pause_night"`
		PauseHolidays   *bool `json:"pause_holidays"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Неверный формат запроса")
		return
	}
	if req.Enabled != nil {
		acct.Enabled = *req.Enabled
	}
	if req.PollIntervalMin != nil && *req.PollIntervalMin >= 5 && *req.PollIntervalMin <= 1440 {
		acct.PollIntervalMin = *req.PollIntervalMin
	}
	if req.PauseNight != nil {
		acct.PauseNight = *req.PauseNight
	}
	if req.PauseHolidays != nil {
		acct.PauseHolidays = *req.PauseHolidays
	}
	updated, err := ps.UpsertProviderAccount(acct)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteProviderAccount(w http.ResponseWriter, r *http.Request) {
	ps := s.providerStore()
	if ps == nil {
		writeJSONError(w, http.StatusNotImplemented, "Хранилище подключений недоступно")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid account id")
		return
	}
	acct, found, _ := ps.GetProviderAccount(id)
	if err := ps.DeleteProviderAccount(id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if found {
		remaining := false
		if accts, lErr := ps.ListProviderAccounts(); lErr == nil {
			for _, a := range accts {
				if a.Provider == acct.Provider {
					remaining = true
					break
				}
			}
		}
		if !remaining {
			_ = s.secrets.DeleteProviderToken(acct.Provider)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSyncProviderAccount(w http.ResponseWriter, r *http.Request) {
	if s.IsOfflineMode() {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":      false,
			"offline": true,
			"error":   "Офлайн-режим включён — выключите его для синхронизации",
		})
		return
	}
	ps := s.providerStore()
	if ps == nil {
		writeJSONError(w, http.StatusNotImplemented, "Хранилище подключений недоступно")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid account id")
		return
	}
	dryRun := r.URL.Query().Get("dry_run") == "1" || strings.EqualFold(r.URL.Query().Get("dry_run"), "true")
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	var (
		res  service.SyncResult
		sErr error
	)
	if s.scheduler != nil {
		res, sErr = s.scheduler.SyncNow(ctx, id, dryRun)
	} else {
		res, sErr = service.SyncAccount(ctx, ps, s.secrets, s.registry, id, service.SyncOptions{
			DryRun:             dryRun,
			Now:                s.now(),
			AllowDeleteMissing: true,
		})
	}
	if sErr != nil {
		code := http.StatusBadGateway
		msg := "Не удалось обновить данные. Проверьте интернет и попробуйте снова."
		if errors.Is(sErr, providers.ErrSessionExpired) {
			code = http.StatusUnauthorized
			msg = "Сессия истекла — нажмите, чтобы войти заново"
		} else if errors.Is(sErr, providers.ErrRateLimited) {
			code = http.StatusTooManyRequests
			msg = "Портал временно ограничил запросы — попробуйте через пару минут"
		} else if strings.Contains(sErr.Error(), "already in progress") {
			code = http.StatusConflict
			msg = "Синхронизация уже выполняется"
		}
		writeJSONError(w, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleProviderSyncHistory(w http.ResponseWriter, _ *http.Request) {
	us, ok := s.store.(storage.UndoStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	entries, err := us.ListUndoMeta(30)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	syncEntries := make([]domain.UndoMeta, 0)
	for _, e := range entries {
		if e.Origin == domain.OriginSync {
			syncEntries = append(syncEntries, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": syncEntries})
}

func (s *Server) handleProviderRollback(w http.ResponseWriter, r *http.Request) {
	us, ok := s.store.(storage.UndoStore)
	if !ok {
		writeJSONError(w, http.StatusNotImplemented, "Откат недоступен")
		return
	}
	var req struct {
		UndoID int64 `json:"undo_id"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Неверный формат запроса")
		return
	}
	res, err := us.RestoreUndo(storage.RestoreUndoOptions{
		TargetID:       req.UndoID,
		ExpectedOrigin: domain.OriginSync,
	})
	if err != nil {
		writeJSONError(w, http.StatusConflict, "Не удалось откатить синхронизацию — проверьте историю изменений")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "meta": res.Meta, "popped": res.Popped})
}

func (s *Server) handleImportCSV(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
		Period  int    `json:"period"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Content) == "" {
		writeJSONError(w, http.StatusBadRequest, "Вставьте содержимое CSV-файла")
		return
	}
	tmpDir := os.TempDir()
	tmpPath := filepath.Join(tmpDir, fmt.Sprintf("ediary-import-%d.csv", time.Now().UnixNano()))
	if err := os.WriteFile(tmpPath, []byte(req.Content), 0o600); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = os.Remove(tmpPath) }()

	cfg := s.currentConfig()
	now := s.now()
	var res service.ImportApplyResult
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Import CSV", func(d *domain.Diary) error {
		prev, pErr := storage.PreviewImport(d, tmpPath, req.Period, cfg.DefaultWeightForCategory, now)
		if pErr != nil {
			return pErr
		}
		var aErr error
		res, aErr = service.ApplyImport(d, prev, now)
		return aErr
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Не удалось разобрать CSV: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, _ *http.Request) {
	path, err := s.store.Backup()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Не удалось создать резервную копию")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path})
}

func (s *Server) handleGetLANStatus(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	enabled := cfg.Desktop.LanAccess
	lanURL := ""
	qr := ""
	if s.desktop.GetLANStatus != nil {
		enabled, lanURL, qr = s.desktop.GetLANStatus()
	} else if !IsLoopbackListenAddr(s.addr) {
		enabled = true
		if _, port, err := splitHostPortSafe(s.addr); err == nil {
			if ip := DetectLANIP(); ip != "" {
				lanURL = fmt.Sprintf("http://%s:%s/#token=%s", ip, port, s.token)
				qr, _ = EncodeQRDataURL(lanURL, 260)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": enabled,
		"url":     lanURL,
		"qr":      qr,
	})
}

func (s *Server) handleSetLAN(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	lanURL := ""
	qr := ""
	if s.desktop.OnToggleLAN != nil {
		u, err := s.desktop.OnToggleLAN(req.Enabled)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		lanURL = u
		if lanURL != "" {
			qr, _ = EncodeQRDataURL(lanURL, 260)
		}
	}
	s.updateConfig(func(c *config.Config) {
		c.Desktop.LanAccess = req.Enabled
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"enabled": req.Enabled,
		"url":     lanURL,
		"qr":      qr,
	})
}

func (s *Server) handleSetAutostart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.desktop.OnSetAutostart == nil {
		writeJSONError(w, http.StatusNotImplemented, "Автозапуск недоступен в этом режиме")
		return
	}
	if err := s.desktop.OnSetAutostart(req.Enabled); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Не удалось обновить автозапуск")
		return
	}
	s.updateConfig(func(c *config.Config) {
		c.Desktop.LaunchAtLogin = req.Enabled
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": req.Enabled})
}

func (s *Server) handleInstallCLI(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.OnInstallCLI == nil {
		writeJSONError(w, http.StatusNotImplemented, "Доступно только в десктопном приложении")
		return
	}
	target, err := s.desktop.OnInstallCLI()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": target})
}

func (s *Server) handleDoctor(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.GetDoctorReport != nil {
		rep, err := s.desktop.GetDoctorReport()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rep)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"version":        s.desktop.Version,
		"schema_version": domain.CurrentSchemaVersion,
		"storage_path":   s.store.Path(),
		"storage_kind":   s.store.Kind(),
	})
}

func (s *Server) handleMCPConfig(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.GetMCPConfig != nil {
		snippet, err := s.desktop.GetMCPConfig()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": snippet})
		return
	}
	bin, _ := os.Executable()
	db, _ := filepath.Abs(s.store.Path())
	snippet := fmt.Sprintf("{\n  \"mcpServers\": {\n    \"ediary\": {\n      \"command\": %q,\n      \"args\": [\"-mcp\", \"-db\", %q]\n    }\n  }\n}", bin, db)
	writeJSON(w, http.StatusOK, map[string]any{"config": snippet})
}

func (s *Server) handleTelegramStatus(w http.ResponseWriter, _ *http.Request) {
	if s.desktop.OnTelegramAction != nil {
		rep, err := s.desktop.OnTelegramAction("status", nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rep)
		return
	}
	cfg := s.currentConfig()
	tok, src, _ := s.secrets.GetSecret("telegram_token")
	if tok == "" {
		tok = cfg.Telegram.Token
	}
	var users []storage.BotUser
	var pairCode string
	if bs, ok := s.store.(storage.BotStore); ok {
		users, _ = bs.ListBotUsers()
		pairCode, _ = bs.GetBotState("pair_code")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":    tok != "",
		"token_masked":  config.MaskToken(tok),
		"secret_source": src,
		"users":         users,
		"pair_code":     pairCode,
		"reminders":     cfg.Telegram.Reminders,
		"running":       false,
	})
}

func (s *Server) handleTelegramConfigure(w http.ResponseWriter, r *http.Request) {
	var payload map[string]any
	if err := decodeJSONBody(r, &payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return
	}
	action, _ := payload["action"].(string)
	if action == "" {
		action = "save"
	}
	if s.desktop.OnTelegramAction != nil {
		rep, err := s.desktop.OnTelegramAction(action, payload)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rep)
		return
	}
	switch action {
	case "save":
		tok, _ := payload["token"].(string)
		tok = strings.TrimSpace(tok)
		if tok != "" {
			if _, err := s.secrets.SetSecret("telegram_token", tok); err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			s.updateConfig(func(c *config.Config) {
				c.Telegram.Token = ""
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "clear_users":
		if bs, ok := s.store.(storage.BotStore); ok {
			_ = bs.ClearBotUsers()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSONError(w, http.StatusBadRequest, "unsupported telegram action")
	}
}

func splitHostPortSafe(addr string) (string, string, error) {
	addr = strings.TrimSpace(addr)
	idx := strings.LastIndexByte(addr, ':')
	if idx < 0 || idx+1 >= len(addr) {
		return "", "", fmt.Errorf("missing port")
	}
	return addr[:idx], addr[idx+1:], nil
}
