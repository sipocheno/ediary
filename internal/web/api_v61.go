package web

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/providers"
	"ediary/internal/storage"
)

func (s *Server) registerV61Routes() {
	// Transparent weighted average breakdown & borderline radar
	s.mux.HandleFunc("GET /api/v1/grades/breakdown", s.requireAuth(s.handleGradeBreakdown))
	s.mux.HandleFunc("GET /api/v1/radar", s.requireAuth(s.handleBorderlineRadar))

	// Official final / attestation grades (strictly isolated from current weighted averages)
	s.mux.HandleFunc("GET /api/v1/final-grades", s.requireAuth(s.handleGetFinalGrades))
	s.mux.HandleFunc("POST /api/v1/final-grades", s.requireAuth(s.handlePostFinalGrade))
	s.mux.HandleFunc("DELETE /api/v1/final-grades/{id}", s.requireAuth(s.handleDeleteFinalGrade))

	// Period metadata (real names & mode: quarters / trimesters / semesters)
	s.mux.HandleFunc("GET /api/v1/periods", s.requireAuth(s.handleGetPeriods))

	// Built-in OGE / EGE exam presets
	s.mux.HandleFunc("GET /api/v1/exams/presets", s.requireAuth(s.handleGetExamPresets))
	s.mux.HandleFunc("POST /api/v1/exams/presets/{id}/apply", s.requireAuth(s.handleApplyExamPreset))

	// Homework personal notes, batch completion & offline attachment LRU cache
	s.mux.HandleFunc("POST /api/v1/homeworks/complete-batch", s.requireAuth(s.handleCompleteHWBatch))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/notes", s.requireAuth(s.handleUpdateHWNotes))
	s.mux.HandleFunc("GET /api/v1/homeworks/{id}/attachments", s.requireAuth(s.handleListHWAttachments))
	s.mux.HandleFunc("POST /api/v1/homeworks/{id}/attachments", s.requireAuth(s.handleUploadHWAttachment))
	s.mux.HandleFunc("GET /api/v1/attachments/{id}", s.requireAuth(s.handleDownloadAttachment))
	s.mux.HandleFunc("DELETE /api/v1/attachments/{id}", s.requireAuth(s.handleDeleteAttachment))

	// Provider anonymized PII-scrubbed dump & clear cookies ("Sign in to another account")
	s.mux.HandleFunc("POST /api/v1/providers/{id}/dump", s.requireAuth(s.handleProviderDump))
	s.mux.HandleFunc("POST /api/v1/providers/{id}/clear-cookies", s.requireAuth(s.handleProviderClearCookies))

	// Auto-updater status
	s.mux.HandleFunc("GET /api/v1/updates", s.requireAuth(s.handleCheckUpdates))

	// Encrypted cloud folder LWW sync GUI
	s.mux.HandleFunc("GET /api/v1/sync/cloud", s.requireAuth(s.handleGetCloudSyncStatus))
	s.mux.HandleFunc("POST /api/v1/sync/cloud", s.requireAuth(s.handleRunCloudSync))

	// Live ICS calendar subscription GUI
	s.mux.HandleFunc("GET /api/v1/calendar/status", s.requireAuth(s.handleCalendarStatus))
}

func (s *Server) handleGetPeriods(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	year := d.ActiveYear()
	yc := d.YearConfigFor(year)
	lang := d.Settings.Language
	pCount := yc.PeriodCount()
	periods := make([]map[string]any, 0, pCount)
	for p := 1; p <= pCount; p++ {
		start, end := "", ""
		for _, pr := range d.PeriodRanges {
			if pr.AcademicYear == year && pr.Period == p {
				start = pr.StartDate
				end = pr.EndDate
				break
			}
		}
		periods = append(periods, map[string]any{
			"index":      p,
			"name":       d.PeriodDisplayName(year, p, lang),
			"start_date": start,
			"end_date":   end,
			"frozen":     d.IsPeriodFrozenForYear(year, p),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"academic_year": year,
		"period_mode":   yc.PeriodMode,
		"period_count":  pCount,
		"periods":       periods,
	})
}

func (s *Server) handleGradeBreakdown(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	subject := strings.TrimSpace(r.URL.Query().Get("subject"))
	if subject == "" {
		writeJSONError(w, http.StatusBadRequest, "subject is required")
		return
	}
	br := d.ComputeSubjectBreakdown(subject, period, includeDrafts)
	year := d.ActiveYear()
	for _, fg := range d.FinalGradesForYear(year) {
		if strings.EqualFold(fg.Subject, subject) {
			br.FinalGrades = append(br.FinalGrades, fg)
		}
	}
	writeJSON(w, http.StatusOK, br)
}

func (s *Server) handleBorderlineRadar(w http.ResponseWriter, r *http.Request) {
	d, period, includeDrafts, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	year := d.ActiveYear()
	yc := d.EffectiveYearConfig(period)
	if period == 0 {
		period = domain.DefaultPeriod(s.now(), yc.PeriodMode)
	}
	items := d.ComputeBorderlineRadar(period, includeDrafts)
	writeJSON(w, http.StatusOK, map[string]any{
		"period":      period,
		"period_name": d.PeriodDisplayName(year, period, d.Settings.Language),
		"period_mode": yc.PeriodMode,
		"items":       items,
	})
}

func (s *Server) handleGetFinalGrades(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"final_grades": d.FinalGradesForYear(d.ActiveYear()),
		"period_mode":  d.ActiveYearConfig().PeriodMode,
		"period_count": d.ActiveYearConfig().PeriodCount(),
	})
}

func (s *Server) handlePostFinalGrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Subject  string `json:"subject"`
		Kind     string `json:"kind"` // period | year | exam | final
		Period   int    `json:"period"`
		Value100 int    `json:"value_100"`
		RawValue string `json:"raw_value"`
		Comment  string `json:"comment"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Subject) == "" {
		writeJSONError(w, http.StatusBadRequest, "subject is required")
		return
	}
	now := s.now()
	var (
		id      int
		yearErr error
	)
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Set final grade", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			yearErr = wErr
			return wErr
		}
		if req.Value100 == 0 && strings.TrimSpace(req.RawValue) != "" {
			scale := d.EffectiveYearConfig(req.Period).GradingScale
			if v, ok := domain.ParseGradeValue(req.RawValue, scale); ok {
				req.Value100 = v
			}
		}
		id = d.UpsertFinalGrade(domain.FinalGrade{
			Subject:  req.Subject,
			Kind:     req.Kind,
			Period:   req.Period,
			Value100: req.Value100,
			RawValue: req.RawValue,
			Source:   "manual",
			Comment:  req.Comment,
		}, now)
		return nil
	})
	if err != nil {
		code := http.StatusInternalServerError
		if yearErr != nil {
			code = http.StatusConflict
		}
		writeJSONError(w, code, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleDeleteFinalGrade(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	now := s.now()
	var (
		deleted bool
		yearErr error
	)
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, "Delete final grade", func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := checkWritableYear(r, d); wErr != nil {
			yearErr = wErr
			return wErr
		}
		deleted = d.DeleteFinalGradeByID(id, now)
		return nil
	})
	if err != nil {
		code := http.StatusInternalServerError
		if yearErr != nil {
			code = http.StatusConflict
		}
		writeJSONError(w, code, err.Error())
		return
	}
	if !deleted {
		writeJSONError(w, http.StatusNotFound, "final grade not found")
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetExamPresets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"presets": domain.BuiltinExamPresets(),
	})
}

func (s *Server) handleApplyExamPreset(w http.ResponseWriter, r *http.Request) {
	preset, ok := domain.FindExamPreset(r.PathValue("id"))
	if !ok {
		writeJSONError(w, http.StatusNotFound, "preset not found")
		return
	}
	now := s.now()
	var trackID int
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, "Create exam prep from preset: "+preset.Title, func(d *domain.Diary) error {
		trackID = d.AddExamPrepTrack(domain.ExamPrepTrackInput{
			Subject:     preset.Subject,
			Title:       preset.Title,
			ExamType:    preset.ExamType,
			TargetScore: preset.GoodThreshold,
			MaxScore:    preset.MaxSecondary,
		}, now)
		for _, topic := range preset.Topics {
			d.AddExamTopic(trackID, topic, now)
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "track_id": trackID, "preset": preset})
}

func (s *Server) handleCompleteHWBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int `json:"ids"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(req.IDs) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": 0})
		return
	}
	idSet := make(map[int]struct{}, len(req.IDs))
	for _, id := range req.IDs {
		if id > 0 {
			idSet[id] = struct{}{}
		}
	}
	now := s.now()
	updated := 0
	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Complete %d homeworks", len(idSet)), func(d *domain.Diary) error {
		year := d.ActiveYear()
		for i := range d.Homeworks {
			if d.Homeworks[i].AcademicYear != year || d.Homeworks[i].Done {
				continue
			}
			if _, ok := idSet[d.Homeworks[i].ID]; ok {
				d.Homeworks[i].Done = true
				d.Homeworks[i].UpdatedAt = now.UTC()
				updated++
			}
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if updated > 0 {
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": updated})
}

func (s *Server) handleUpdateHWNotes(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req struct {
		Notes string `json:"notes"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	now := s.now()
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, "Update homework notes", func(d *domain.Diary) error {
		for i := range d.Homeworks {
			if d.Homeworks[i].ID == id && d.Homeworks[i].AcademicYear == d.ActiveYear() {
				d.Homeworks[i].Notes = req.Notes
				d.Homeworks[i].UpdatedAt = now.UTC()
				return nil
			}
		}
		return fmt.Errorf("homework not found")
	})
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) sqliteStore() *storage.SQLiteStore {
	if sw, ok := s.store.(*storage.SwitchableStore); ok {
		if sq, ok := sw.Inner().(*storage.SQLiteStore); ok {
			return sq
		}
	}
	if sq, ok := s.store.(*storage.SQLiteStore); ok {
		return sq
	}
	return nil
}

func (s *Server) handleListHWAttachments(w http.ResponseWriter, r *http.Request) {
	sq := s.sqliteStore()
	if sq == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	items, err := sq.ListAttachments(id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleUploadHWAttachment(w http.ResponseWriter, r *http.Request) {
	sq := s.sqliteStore()
	if sq == nil {
		writeJSONError(w, http.StatusNotImplemented, "Вложения недоступны для этого хранилища")
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid homework id")
		return
	}
	var req struct {
		Name       string `json:"name"`
		MimeType   string `json:"mime_type"`
		DataB64    string `json:"data_b64"`
		SourceKind string `json:"source_kind"`
	}
	// Allow up to ~21 MiB JSON payload so 15 MiB base64-encoded files fit cleanly.
	defer r.Body.Close()
	if err := json.UnmarshalRead(io.LimitReader(r.Body, 22<<20), &req); err != nil || req.Name == "" || req.DataB64 == "" {
		writeJSONError(w, http.StatusBadRequest, "name and data_b64 are required")
		return
	}
	if d, err := s.store.Load(); err == nil && d != nil {
		found := false
		year := d.ActiveYear()
		for _, hw := range d.Homeworks {
			if hw.ID == id && hw.AcademicYear == year {
				found = true
				break
			}
		}
		if !found {
			writeJSONError(w, http.StatusNotFound, "homework not found")
			return
		}
	}
	raw, err := base64.StdEncoding.DecodeString(req.DataB64)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid base64 payload")
		return
	}
	srcKind := "user"
	if strings.TrimSpace(req.SourceKind) == "deferred-ocr" {
		srcKind = "deferred-ocr"
	}
	att, err := sq.SaveAttachment(id, req.Name, req.MimeType, "", srcKind, raw, storage.DefaultAttachmentMaxFileBytes, storage.DefaultAttachmentMaxCacheBytes)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, att)
}

func (s *Server) handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	sq := s.sqliteStore()
	if sq == nil {
		http.NotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid attachment id")
		return
	}
	att, data, err := sq.ReadAttachment(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	safeMime := "application/octet-stream"
	disp := "attachment"
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(att.MimeType, ";", 2)[0]))
	switch mt {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf":
		safeMime = mt
		disp = "inline"
	}
	w.Header().Set("Content-Type", safeMime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	safeName := strings.NewReplacer(`"`, "_", "\r", "", "\n", "").Replace(att.Name)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disp, safeName))
	_, _ = w.Write(data)
}

func (s *Server) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	sq := s.sqliteStore()
	if sq == nil {
		writeJSONError(w, http.StatusNotImplemented, "unavailable")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid attachment id")
		return
	}
	if err := sq.DeleteAttachment(id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleProviderDump(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	prov, err := s.registry.Get(id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	dumper, ok := prov.(providers.AnonymizedDumper)
	if !ok {
		writeJSONError(w, http.StatusNotImplemented, "Дамп недоступен для этого провайдера")
		return
	}
	tok, cookies, ua, _, _ := s.secrets.GetProviderToken(id)
	if tok == "" && cookies == "" {
		writeJSONError(w, http.StatusUnauthorized, "Сначала войдите в дневник")
		return
	}
	var profile providers.ExternalProfile
	if ps := s.providerStore(); ps != nil {
		if accts, _ := ps.ListProviderAccounts(); len(accts) > 0 {
			for _, a := range accts {
				if a.Provider == id {
					profile.ExternalID = a.ExternalAccountID
					break
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	dump, err := dumper.DumpAnonymized(ctx, profile, providers.FetchOptions{
		Session: providers.Session{Token: tok, Cookies: cookies, UserAgent: ua},
		Now:     s.now(),
	})
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dump)
}

func (s *Server) handleProviderClearCookies(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	_ = s.secrets.DeleteProviderToken(id)
	if s.desktop.OnClearAuthCookies != nil {
		_ = s.desktop.OnClearAuthCookies(id)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCheckUpdates(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1"
	if s.currentConfig().OfflineMode && !force {
		writeJSON(w, http.StatusOK, map[string]any{
			"available":       false,
			"offline":         true,
			"current_version": s.desktop.Version,
			"latest_version":  s.desktop.Version,
		})
		return
	}
	if s.desktop.OnCheckUpdates != nil {
		writeJSON(w, http.StatusOK, s.desktop.OnCheckUpdates(force))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available":       false,
		"current_version": s.desktop.Version,
		"latest_version":  s.desktop.Version,
	})
}

func (s *Server) handleGetCloudSyncStatus(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	_, src, _ := s.secrets.GetSecret("sync_pass")
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":            cfg.CloudSyncDir,
		"has_passphrase": src != "",
		"pass_source":    src,
	})
}

func (s *Server) handleRunCloudSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir        string `json:"dir"`
		Passphrase string `json:"passphrase"`
		DryRun     bool   `json:"dry_run"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	dir := strings.TrimSpace(req.Dir)
	if dir == "" {
		dir = s.currentConfig().CloudSyncDir
	}
	pass := strings.TrimSpace(req.Passphrase)
	if pass == "" {
		pass, _, _ = s.secrets.GetSecret("sync_pass")
	}
	if dir == "" || pass == "" {
		writeJSONError(w, http.StatusBadRequest, "Укажите папку синхронизации и пароль шифрования")
		return
	}
	rep, err := storage.SyncEncryptedDir(s.store, dir, pass, req.DryRun, s.now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Ошибка синхронизации: "+err.Error())
		return
	}
	if !req.DryRun {
		if strings.TrimSpace(req.Passphrase) != "" {
			_, _ = s.secrets.SetSecret("sync_pass", pass)
		}
		if strings.TrimSpace(req.Dir) != "" {
			s.updateConfig(func(c *config.Config) {
				c.CloudSyncDir = dir
			})
		}
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleCalendarStatus(w http.ResponseWriter, r *http.Request) {
	cfg := s.currentConfig()
	tok, _ := cfg.ResolveCalendarToken()
	url := ""
	if tok != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		url = fmt.Sprintf("%s://%s/api/v1/calendar.ics?token=%s", scheme, r.Host, tok)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": tok != "",
		"url":     url,
	})
}
