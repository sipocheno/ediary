package web

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"ediary/internal/config"
	"ediary/internal/crash"
	"ediary/internal/domain"
	"ediary/internal/logging"
	"ediary/internal/notify"
	"ediary/internal/storage"
	"ediary/internal/webpush"
)

func (s *Server) registerV7Routes() {
	// Family Overview (read-only aggregate across isolated profile databases)
	s.mux.HandleFunc("GET /api/v1/family/overview", s.requireAuth(s.handleGetFamilyOverview))

	// University / BRS Mode
	s.mux.HandleFunc("GET /api/v1/university/overview", s.requireAuth(s.handleGetUniversityOverview))
	s.mux.HandleFunc("PUT /api/v1/university/subjects/{id}", s.requireAuth(s.handlePutUniversitySubject))
	s.mux.HandleFunc("POST /api/v1/university/subjects/{id}/checkpoints", s.requireAuth(s.handlePostUniversityCheckpoint))
	s.mux.HandleFunc("PUT /api/v1/university/subjects/{id}/checkpoints/{cid}", s.requireAuth(s.handlePutUniversityCheckpoint))
	s.mux.HandleFunc("DELETE /api/v1/university/subjects/{id}/checkpoints/{cid}", s.requireAuth(s.handleDeleteUniversityCheckpoint))
	s.mux.HandleFunc("POST /api/v1/profiles/{id}/academic-mode", s.requireAuth(s.handleSetProfileAcademicMode))

	// Native Web Push (RFC 8291 / VAPID)
	s.mux.HandleFunc("GET /api/v1/push/vapid", s.requireAuth(s.handleGetVAPIDPublicKey))
	s.mux.HandleFunc("GET /api/v1/push/subscriptions", s.requireAuth(s.handleListPushSubscriptions))
	s.mux.HandleFunc("POST /api/v1/push/subscribe", s.requireAuth(s.handleSubscribePush))
	s.mux.HandleFunc("DELETE /api/v1/push/subscribe", s.requireAuth(s.handleUnsubscribePush))
	s.mux.HandleFunc("POST /api/v1/push/test", s.requireAuth(s.handleTestPush))

	// Offline-first PWA Outbox batch sync (idempotent client_id handling)
	s.mux.HandleFunc("POST /api/v1/outbox/batch", s.requireAuth(s.handleOutboxBatch))

	// Crash reports & Safe Mode diagnostics
	s.mux.HandleFunc("GET /api/v1/diagnostics/crashes", s.requireAuth(s.handleDiagnosticsCrashes))

	// Direct PC <-> Android bidirectional LWW diary sync (zero external server needed)
	s.mux.HandleFunc("GET /api/v1/sync/profiles", s.requireAuth(s.handleSyncProfiles))
	s.mux.HandleFunc("POST /api/v1/sync/peer/profiles", s.requireAuth(s.handleSyncPeerProfiles))
	s.mux.HandleFunc("POST /api/v1/sync/merge", s.requireAuth(s.handleSyncMerge))
	s.mux.HandleFunc("POST /api/v1/sync/peer", s.requireAuth(s.handleSyncPeer))

	// Native browser opener for external links inside Wails v3 desktop WebView
	s.mux.HandleFunc("POST /api/v1/open-url", s.requireAuth(s.handleOpenURL))
}

func (s *Server) rejectIfOffline(w http.ResponseWriter) bool {
	if !s.IsOfflineMode() {
		return false
	}
	writeJSON(w, http.StatusConflict, map[string]any{
		"ok":      false,
		"offline": true,
		"error":   "Офлайн-режим включён — выключите его для синхронизации",
	})
	return true
}

func (s *Server) openSyncProfileStore(profileID, createName string) (storage.Store, func(), error) {
	id := strings.TrimSpace(profileID)
	cfg := s.currentConfig()
	list, activeID := s.listProfilesWithDefault(cfg)
	if id == "" || id == activeID {
		return s.store, func() {}, nil
	}
	for _, p := range list {
		if p.ID == id {
			curAbs, _ := filepath.Abs(s.store.Path())
			targetAbs, _ := filepath.Abs(p.DBPath)
			if p.DBPath == "" || p.DBPath == ":memory:" || curAbs == targetAbs {
				return s.store, func() {}, nil
			}
			st, err := storage.OpenSQLite(p.DBPath, "ru")
			if err != nil {
				return nil, func() {}, err
			}
			return st, func() { _ = st.Close() }, nil
		}
	}
	if strings.TrimSpace(createName) == "" {
		return nil, func() {}, fmt.Errorf("profile %q not found", id)
	}
	base := s.baseDBPath()
	if base == "" || base == ":memory:" {
		return s.store, func() {}, nil
	}
	cleanID := strings.NewReplacer("/", "-", "\\", "-", " ", "-", "..", "-").Replace(id)
	dbPath := filepath.Join(filepath.Dir(base), "profiles", cleanID+".db")
	st, err := storage.OpenSQLite(dbPath, "ru")
	if err != nil {
		return nil, func() {}, err
	}
	entry := config.ProfileEntry{
		ID:     cleanID,
		Name:   strings.TrimSpace(createName),
		Kind:   "synced",
		DBPath: dbPath,
	}
	s.updateConfig(func(c *config.Config) {
		for i := range c.Profiles {
			if c.Profiles[i].ID == cleanID {
				c.Profiles[i] = entry
				return
			}
		}
		c.Profiles = append(c.Profiles, entry)
	})
	return st, func() { _ = st.Close() }, nil
}

func (s *Server) handleSyncProfiles(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	list, activeID := s.listProfilesWithDefault(cfg)
	type syncProfileMeta struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Kind         string `json:"kind"`
		AcademicMode string `json:"academic_mode,omitempty"`
		Provider     string `json:"provider,omitempty"`
	}
	out := make([]syncProfileMeta, 0, len(list))
	for _, p := range list {
		out = append(out, syncProfileMeta{
			ID:           p.ID,
			Name:         p.Name,
			Kind:         p.Kind,
			AcademicMode: p.AcademicMode,
			Provider:     p.Provider,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active_profile_id": activeID,
		"profiles":          out,
	})
}

func parsePeerURLAndToken(raw string) (baseURL string, tok string, err error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", "", errors.New("Неверный адрес ПК (ожидается http://IP:PORT/#token=...)")
	}
	if parsed.Fragment != "" {
		if fq, qErr := url.ParseQuery(parsed.Fragment); qErr == nil {
			tok = fq.Get("token")
		}
		if tok == "" && strings.HasPrefix(parsed.Fragment, "token=") {
			tok = strings.TrimPrefix(parsed.Fragment, "token=")
		}
	}
	if tok == "" {
		tok = parsed.Query().Get("token")
	}
	return parsed.Scheme + "://" + parsed.Host, tok, nil
}

func isPrivateOrLocalHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".ts.net") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	// Allow Tailscale / CGNAT 100.64.0.0/10 range.
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return true
	}
	return false
}

func validatePeerSecurity(raw string, allowInsecureWAN bool) (baseURL string, tok string, err error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", "", errors.New("Неверный адрес ПК (ожидается http://IP:PORT/#token=...)")
	}
	if parsed.Scheme == "http" && !allowInsecureWAN && !isPrivateOrLocalHost(parsed.Hostname()) {
		return "", "", errors.New("Незашифрованный HTTP разрешён только в локальной сети (Wi-Fi/Tailscale). Для интернета используйте HTTPS.")
	}
	baseURL, tok, err = parsePeerURLAndToken(raw)
	return baseURL, tok, err
}

func newPeerHTTPClient(expectedFingerprint string) (*http.Client, func() string) {
	wantFP := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(expectedFingerprint), ":", ""))
	var observedFP string
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			VerifyConnection: func(cs tls.ConnectionState) error {
				if len(cs.PeerCertificates) > 0 {
					sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
					observedFP = hex.EncodeToString(sum[:])
					if wantFP != "" && observedFP != wantFP {
						return fmt.Errorf("TLS certificate fingerprint mismatch (got %s)", observedFP)
					}
				}
				return nil
			},
		},
	}
	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			// Never follow redirects across hosts while carrying Authorization: Bearer token.
			return http.ErrUseLastResponse
		},
	}
	return client, func() string { return observedFP }
}

func (s *Server) handleSyncPeerProfiles(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	var req struct {
		URL                 string `json:"url"`
		AllowInsecureWAN    bool   `json:"allow_insecure_wan"`
		ExpectedFingerprint string `json:"expected_fingerprint"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeJSONError(w, http.StatusBadRequest, "Укажите адрес синхронизации ПК")
		return
	}
	baseURL, tok, err := validatePeerSecurity(req.URL, req.AllowInsecureWAN)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, baseURL+"/api/v1/sync/profiles", nil)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if tok != "" {
		httpReq.Header.Set("Authorization", "Bearer "+tok)
	}
	client, getFP := newPeerHTTPClient(req.ExpectedFingerprint)
	resp, err := client.Do(httpReq)
	if err != nil {
		if obs := getFP(); obs != "" && strings.TrimSpace(req.ExpectedFingerprint) != "" &&
			!strings.EqualFold(obs, strings.ReplaceAll(strings.TrimSpace(req.ExpectedFingerprint), ":", "")) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":                   false,
				"code":                 "tls_fingerprint_mismatch",
				"observed_fingerprint": obs,
				"expected_fingerprint": strings.ToLower(strings.ReplaceAll(strings.TrimSpace(req.ExpectedFingerprint), ":", "")),
				"error":                "Сертификат сервера изменился! Возможна подмена сети (MITM) или перевыпуск сертификата.",
			})
			return
		}
		writeJSONError(w, http.StatusBadGateway, "Не удалось получить список профилей ПК")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		writeJSONError(w, http.StatusUnauthorized, "Неверный токен синхронизации")
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("ПК вернул ошибку (%d)", resp.StatusCode))
		return
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		writeJSONError(w, http.StatusBadGateway, "Неверный ответ от ПК при синхронизации")
		return
	}
	if fp := getFP(); fp != "" {
		parsed["tls_fingerprint"] = fp
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, parsed)
}

func (s *Server) handleSyncMerge(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var remote domain.Diary
	// Allow up to 32 MB for full multi-year diary LWW merges (default decodeJSONBody caps at 1 MB).
	if err := json.UnmarshalRead(io.LimitReader(r.Body, 32<<20), &remote); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid diary snapshot")
		return
	}
	profileID := strings.TrimSpace(r.URL.Query().Get("profile_id"))
	if profileID == "" {
		profileID = strings.TrimSpace(r.Header.Get("X-Ediary-Profile-ID"))
	}
	createName := ""
	if r.URL.Query().Get("create") == "1" {
		createName = strings.TrimSpace(r.URL.Query().Get("profile_name"))
		if createName == "" {
			createName = profileID
		}
	}
	targetStore, closeFn, err := s.openSyncProfileStore(profileID, createName)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	defer closeFn()
	var (
		mergedOut *domain.Diary
		rep       storage.SyncReport
	)
	_, err = targetStore.UpdateWithMeta(domain.OriginSync, "PC/Android LWW sync", func(local *domain.Diary) error {
		m, rpt := storage.MergeDiariesLWW(local, &remote, s.now())
		if m != nil {
			*local = *m
			mergedOut = m.Clone()
		}
		rep = rpt
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ForceReloadSSE()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"profile_id": profileID,
		"report":     rep,
		"diary":      mergedOut,
	})
}

func (s *Server) handleSyncPeer(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	var req struct {
		URL                 string `json:"url"`
		LocalProfileID      string `json:"local_profile_id"`
		RemoteProfileID     string `json:"remote_profile_id"`
		CreateRemote        bool   `json:"create_remote"`
		AllowInsecureWAN    bool   `json:"allow_insecure_wan"`
		ExpectedFingerprint string `json:"expected_fingerprint"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeJSONError(w, http.StatusBadRequest, "Укажите адрес синхронизации ПК")
		return
	}
	baseURL, tok, err := validatePeerSecurity(req.URL, req.AllowInsecureWAN)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	localStore, closeLocal, err := s.openSyncProfileStore(req.LocalProfileID, "")
	if err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	defer closeLocal()

	endpoint := baseURL + "/api/v1/sync/merge"
	q := url.Values{}
	if rid := strings.TrimSpace(req.RemoteProfileID); rid != "" {
		q.Set("profile_id", rid)
		if req.CreateRemote {
			q.Set("create", "1")
			for _, p := range s.currentConfig().Profiles {
				if p.ID == strings.TrimSpace(req.LocalProfileID) {
					q.Set("profile_name", p.Name)
					break
				}
			}
		}
	}
	if len(q) > 0 {
		endpoint += "?" + q.Encode()
	}

	localDiary, _, err := localStore.Reload()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payload, err := json.Marshal(localDiary)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if tok != "" {
		httpReq.Header.Set("Authorization", "Bearer "+tok)
	}
	client, getFP := newPeerHTTPClient(req.ExpectedFingerprint)
	resp, err := client.Do(httpReq)
	if err != nil {
		if obs := getFP(); obs != "" && strings.TrimSpace(req.ExpectedFingerprint) != "" &&
			!strings.EqualFold(obs, strings.ReplaceAll(strings.TrimSpace(req.ExpectedFingerprint), ":", "")) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":                   false,
				"code":                 "tls_fingerprint_mismatch",
				"observed_fingerprint": obs,
				"expected_fingerprint": strings.ToLower(strings.ReplaceAll(strings.TrimSpace(req.ExpectedFingerprint), ":", "")),
				"error":                "Сертификат сервера изменился! Возможна подмена сети (MITM) или перевыпуск сертификата.",
			})
			return
		}
		writeJSONError(w, http.StatusBadGateway, "Не удалось связаться с ПК — проверьте, что оба устройства в одной сети Wi-Fi и синхронизация включена.")
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		writeJSONError(w, http.StatusUnauthorized, "Неверный токен синхронизации — скопируйте адрес с ПК заново.")
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("ПК вернул ошибку (%d)", resp.StatusCode))
		return
	}
	var peerRes struct {
		OK     bool               `json:"ok"`
		Report storage.SyncReport `json:"report"`
		Diary  *domain.Diary      `json:"diary"`
	}
	if err := json.Unmarshal(body, &peerRes); err != nil || peerRes.Diary == nil {
		writeJSONError(w, http.StatusBadGateway, "Неверный ответ от ПК при синхронизации")
		return
	}
	var localRep storage.SyncReport
	_, err = localStore.UpdateWithMeta(domain.OriginSync, "PC/Android LWW sync", func(local *domain.Diary) error {
		m, rpt := storage.MergeDiariesLWW(local, peerRes.Diary, s.now())
		if m != nil {
			*local = *m
		}
		localRep = rpt
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ForceReloadSSE()
	// Sync missing attachment blobs (homework photos) bidirectionally via SHA-256 manifest.
	blobsPulled, blobsPushed := s.syncBlobsWithPeerForProfile(r.Context(), baseURL, tok, req.LocalProfileID, req.RemoteProfileID, req.ExpectedFingerprint)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"local_profile_id":  req.LocalProfileID,
		"remote_profile_id": req.RemoteProfileID,
		"tls_fingerprint":   getFP(),
		"remote":            peerRes.Report,
		"local":             localRep,
		"blobs_pulled":      blobsPulled,
		"blobs_pushed":      blobsPushed,
	})
}

func (s *Server) handleOpenURL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	u := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		writeJSONError(w, http.StatusBadRequest, "only http/https URLs are allowed")
		return
	}
	if err := notify.OpenURL(u); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ── Family Overview ──────────────────────────────────────────────────────────

type familyFeedItem struct {
	ProfileID   string `json:"profile_id"`
	ProfileName string `json:"profile_name"`
	Kind        string `json:"kind"` // "grade" | "remark"
	Subject     string `json:"subject"`
	Value       string `json:"value"`
	Detail      string `json:"detail,omitempty"`
	Date        string `json:"date"`
}

type familyEventItem struct {
	ProfileID   string `json:"profile_id"`
	ProfileName string `json:"profile_name"`
	Kind        string `json:"kind"` // "exam" | "homework"
	Subject     string `json:"subject"`
	Title       string `json:"title"`
	DueDate     string `json:"due_date"`
}

type familyProfileCard struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	AcademicMode  string  `json:"academic_mode"`
	OverallAvg    float64 `json:"overall_avg"`
	BorderlineCnt int     `json:"borderline_count"`
	RecentGrades  int     `json:"recent_grades_count"`
	RemarksCount  int     `json:"remarks_count"`
	MissedLessons int     `json:"missed_lessons"`
	UpcomingExams int     `json:"upcoming_exams"`
	OpenHomeworks int     `json:"open_homeworks"`
	Error         string  `json:"error,omitempty"`
}

func (s *Server) handleGetFamilyOverview(w http.ResponseWriter, r *http.Request) {
	cfg := s.currentConfig()
	profiles, _ := s.listProfilesWithDefault(cfg)
	now := s.now()
	cutoff14 := now.AddDate(0, 0, -14).Format("2006-01-02")
	cutoff30 := now.AddDate(0, 0, -30).Format("2006-01-02")
	today := now.Format("2006-01-02")
	next7 := now.AddDate(0, 0, 7).Format("2006-01-02")

	cards := make([]familyProfileCard, 0, len(profiles))
	feed := make([]familyFeedItem, 0, 32)
	events := make([]familyEventItem, 0, 24)

	for _, p := range profiles {
		card := familyProfileCard{
			ID:           p.ID,
			Name:         p.Name,
			AcademicMode: domain.NormalizeAcademicMode(p.AcademicMode),
		}
		if p.DBPath == "" || p.DBPath == ":memory:" {
			card.Error = "in-memory profile"
			cards = append(cards, card)
			continue
		}
		st, err := storage.OpenSQLiteReadOnly(p.DBPath)
		if err != nil {
			// If it's the currently open profile, fall back to reading from s.store.
			curAbs, _ := filepath.Abs(s.store.Path())
			pAbs, _ := filepath.Abs(p.DBPath)
			if curAbs != pAbs {
				card.Error = "unavailable"
				cards = append(cards, card)
				continue
			}
			d, loadErr := s.store.Load()
			if loadErr != nil {
				card.Error = "unavailable"
				cards = append(cards, card)
				continue
			}
			s.populateFamilyCard(d, p, &card, &feed, &events, cutoff14, cutoff30, today, next7, now)
			cards = append(cards, card)
			continue
		}
		d, loadErr := st.Load()
		_ = st.Close()
		if loadErr != nil {
			card.Error = "unavailable"
			cards = append(cards, card)
			continue
		}
		s.populateFamilyCard(d, p, &card, &feed, &events, cutoff14, cutoff30, today, next7, now)
		cards = append(cards, card)
	}

	slices.SortFunc(feed, func(a, b familyFeedItem) int {
		return strings.Compare(b.Date, a.Date)
	})
	if len(feed) > 40 {
		feed = feed[:40]
	}
	slices.SortFunc(events, func(a, b familyEventItem) int {
		return strings.Compare(a.DueDate, b.DueDate)
	})
	if len(events) > 30 {
		events = events[:30]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profiles": cards,
		"feed":     feed,
		"events":   events,
	})
}

func (s *Server) populateFamilyCard(
	d *domain.Diary,
	p config.ProfileEntry,
	card *familyProfileCard,
	feed *[]familyFeedItem,
	events *[]familyEventItem,
	cutoff14, cutoff30, today, next7 string,
	now time.Time,
) {
	if d.Settings.AcademicMode != "" {
		card.AcademicMode = domain.NormalizeAcademicMode(d.Settings.AcademicMode)
	}
	year := d.ActiveYear()
	period := domain.DefaultPeriod(now, d.EffectiveYearConfig(0).PeriodMode)
	stats := d.SubjectStats(period, "", false, now)
	var sum float64
	var cnt int
	for _, st := range stats {
		if st.Count > 0 {
			sum += st.Average
			cnt++
		}
	}
	if cnt > 0 {
		card.OverallAvg = sum / float64(cnt)
	}
	radar := d.ComputeBorderlineRadar(period, false)
	card.BorderlineCnt = len(radar)

	for _, g := range d.Grades {
		if g.AcademicYear != year || g.Draft {
			continue
		}
		ds := g.Date.Format("2006-01-02")
		if ds >= cutoff14 {
			card.RecentGrades++
			*feed = append(*feed, familyFeedItem{
				ProfileID:   p.ID,
				ProfileName: p.Name,
				Kind:        "grade",
				Subject:     g.Subject,
				Value:       domain.FormatGradeValue(g.Value100, d.EffectiveYearConfig(g.Period).GradingScale),
				Detail:      g.Comment,
				Date:        ds,
			})
		}
	}
	for _, rm := range d.Remarks {
		if rm.AcademicYear != year {
			continue
		}
		ds := rm.Date.Format("2006-01-02")
		if ds >= cutoff14 {
			card.RemarksCount++
			*feed = append(*feed, familyFeedItem{
				ProfileID:   p.ID,
				ProfileName: p.Name,
				Kind:        "remark",
				Subject:     rm.Subject,
				Value:       "!",
				Detail:      rm.Text,
				Date:        ds,
			})
		}
	}
	for _, att := range d.Attendance {
		if att.AcademicYear != year {
			continue
		}
		if att.Date.Format("2006-01-02") >= cutoff30 {
			card.MissedLessons += att.Lessons
		}
	}
	for _, ex := range d.Exams {
		if ex.AcademicYear != year {
			continue
		}
		if ex.Date >= today && ex.Date <= next7 {
			card.UpcomingExams++
			*events = append(*events, familyEventItem{
				ProfileID:   p.ID,
				ProfileName: p.Name,
				Kind:        "exam",
				Subject:     ex.Subject,
				Title:       ex.Title,
				DueDate:     ex.Date,
			})
		}
	}
	for _, hw := range d.Homeworks {
		if hw.AcademicYear != year || hw.Done {
			continue
		}
		card.OpenHomeworks++
		if hw.DueDate >= today && hw.DueDate <= next7 {
			*events = append(*events, familyEventItem{
				ProfileID:   p.ID,
				ProfileName: p.Name,
				Kind:        "homework",
				Subject:     hw.Subject,
				Title:       hw.Task,
				DueDate:     hw.DueDate,
			})
		}
	}
}

// ── University / BRS Mode ────────────────────────────────────────────────────

func (s *Server) handleGetUniversityOverview(w http.ResponseWriter, r *http.Request) {
	d, _, _, err := s.loadOperationalDiary(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := s.currentConfig()
	mode := domain.NormalizeAcademicMode(d.Settings.AcademicMode)
	for _, p := range cfg.Profiles {
		if p.ID == cfg.ActiveProfileID && p.AcademicMode != "" {
			mode = domain.NormalizeAcademicMode(p.AcademicMode)
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"academic_mode": mode,
		"academic_year": d.ActiveYear(),
		"subjects":      domain.ComputeUniversityOverview(d),
		"raw_subjects":  d.SubjectsForYear(d.ActiveYear()),
	})
}

func (s *Server) handleSetProfileAcademicMode(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		AcademicMode string `json:"academic_mode"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	mode := domain.NormalizeAcademicMode(req.AcademicMode)
	s.updateConfig(func(c *config.Config) {
		for i := range c.Profiles {
			if c.Profiles[i].ID == id {
				c.Profiles[i].AcademicMode = mode
			}
		}
	})
	if _, err := s.store.UpdateWithMeta(domain.OriginWeb, "Set academic mode: "+mode, func(d *domain.Diary) error {
		d.Settings.AcademicMode = mode
		if mode == domain.AcademicModeUniversity {
			for i := range d.Years {
				if d.Years[i].Year == d.ActiveYear() && d.Years[i].PeriodMode != domain.PeriodModeSemesters {
					d.Years[i].PeriodMode = domain.PeriodModeSemesters
				}
			}
		}
		return nil
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "academic_mode": mode})
}

func (s *Server) handlePutUniversitySubject(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid subject id")
		return
	}
	var req struct {
		AttestationType *string  `json:"attestation_type"`
		MaxPoints       *float64 `json:"max_points"`
		BRSPass         *float64 `json:"brs_pass"`
		BRSGood         *float64 `json:"brs_good"`
		BRSExcellent    *float64 `json:"brs_excellent"`
		RetakesCount    *int     `json:"retakes_count"`
		SessionDate     *string  `json:"session_date"`
		SessionRoom     *string  `json:"session_room"`
		Credits         *float64 `json:"credits"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	now := s.now()
	var updated domain.Subject
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Update university subject #%d", id), func(d *domain.Diary) error {
		for i := range d.Subjects {
			if d.Subjects[i].ID == id && d.Subjects[i].AcademicYear == d.ActiveYear() {
				if req.AttestationType != nil {
					d.Subjects[i].AttestationType = domain.NormalizeAttestationType(*req.AttestationType)
				}
				if req.MaxPoints != nil && *req.MaxPoints > 0 {
					d.Subjects[i].MaxPoints = *req.MaxPoints
				}
				if req.BRSPass != nil && *req.BRSPass >= 0 {
					d.Subjects[i].BRSPass = *req.BRSPass
				}
				if req.BRSGood != nil && *req.BRSGood >= 0 {
					d.Subjects[i].BRSGood = *req.BRSGood
				}
				if req.BRSExcellent != nil && *req.BRSExcellent >= 0 {
					d.Subjects[i].BRSExcellent = *req.BRSExcellent
				}
				if req.RetakesCount != nil && *req.RetakesCount >= 0 {
					d.Subjects[i].RetakesCount = *req.RetakesCount
				}
				if req.SessionDate != nil {
					d.Subjects[i].SessionDate = strings.TrimSpace(*req.SessionDate)
				}
				if req.SessionRoom != nil {
					d.Subjects[i].SessionRoom = strings.TrimSpace(*req.SessionRoom)
				}
				if req.Credits != nil && *req.Credits >= 0 {
					d.Subjects[i].Credits = *req.Credits
				}
				d.Subjects[i].UpdatedAt = now.UTC()
				updated = d.Subjects[i]
				found = true
				return nil
			}
		}
		return fmt.Errorf("subject not found")
	})
	if err != nil {
		code := http.StatusInternalServerError
		if !found {
			code = http.StatusNotFound
		}
		writeJSONError(w, code, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"subject": updated, "summary": domain.EvaluateBRS(updated)})
}

func (s *Server) handlePostUniversityCheckpoint(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid subject id")
		return
	}
	var req domain.CourseCheckpoint
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "title is required")
		return
	}
	now := s.now()
	var updated domain.Subject
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, "Add BRS checkpoint: "+strings.TrimSpace(req.Title), func(d *domain.Diary) error {
		for i := range d.Subjects {
			if d.Subjects[i].ID == id && d.Subjects[i].AcademicYear == d.ActiveYear() {
				nextID := 1
				for _, cp := range d.Subjects[i].Checkpoints {
					if cp.ID >= nextID {
						nextID = cp.ID + 1
					}
				}
				req.ID = nextID
				req.Title = strings.TrimSpace(req.Title)
				if req.Kind == "" {
					req.Kind = "module"
				}
				if req.MaxPoints <= 0 {
					req.MaxPoints = 20
				}
				req.UpdatedAt = now.UTC()
				d.Subjects[i].Checkpoints = append(d.Subjects[i].Checkpoints, req)
				d.Subjects[i].UpdatedAt = now.UTC()
				updated = d.Subjects[i]
				found = true
				return nil
			}
		}
		return fmt.Errorf("subject not found")
	})
	if err != nil {
		code := http.StatusInternalServerError
		if !found {
			code = http.StatusNotFound
		}
		writeJSONError(w, code, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusCreated, map[string]any{"subject": updated, "summary": domain.EvaluateBRS(updated)})
}

func (s *Server) handlePutUniversityCheckpoint(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	cid, err2 := strconv.Atoi(r.PathValue("cid"))
	if err != nil || err2 != nil || id <= 0 || cid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Title      *string  `json:"title"`
		Kind       *string  `json:"kind"`
		Points     *float64 `json:"points"`
		MaxPoints  *float64 `json:"max_points"`
		DueDate    *string  `json:"due_date"`
		Completed  *bool    `json:"completed"`
		IsRetake   *bool    `json:"is_retake"`
		RetakeDate *string  `json:"retake_date"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	now := s.now()
	var updated domain.Subject
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Update BRS checkpoint #%d", cid), func(d *domain.Diary) error {
		for i := range d.Subjects {
			if d.Subjects[i].ID == id && d.Subjects[i].AcademicYear == d.ActiveYear() {
				for j := range d.Subjects[i].Checkpoints {
					if d.Subjects[i].Checkpoints[j].ID == cid {
						cp := &d.Subjects[i].Checkpoints[j]
						if req.Title != nil && strings.TrimSpace(*req.Title) != "" {
							cp.Title = strings.TrimSpace(*req.Title)
						}
						if req.Kind != nil {
							cp.Kind = strings.TrimSpace(*req.Kind)
						}
						if req.Points != nil && *req.Points >= 0 {
							cp.Points = *req.Points
						}
						if req.MaxPoints != nil && *req.MaxPoints > 0 {
							cp.MaxPoints = *req.MaxPoints
						}
						if req.DueDate != nil {
							cp.DueDate = strings.TrimSpace(*req.DueDate)
						}
						if req.Completed != nil {
							cp.Completed = *req.Completed
						}
						if req.IsRetake != nil {
							cp.IsRetake = *req.IsRetake
						}
						if req.RetakeDate != nil {
							cp.RetakeDate = strings.TrimSpace(*req.RetakeDate)
						}
						cp.UpdatedAt = now.UTC()
						d.Subjects[i].UpdatedAt = now.UTC()
						updated = d.Subjects[i]
						found = true
						return nil
					}
				}
			}
		}
		return fmt.Errorf("checkpoint not found")
	})
	if err != nil {
		code := http.StatusInternalServerError
		if !found {
			code = http.StatusNotFound
		}
		writeJSONError(w, code, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"subject": updated, "summary": domain.EvaluateBRS(updated)})
}

func (s *Server) handleDeleteUniversityCheckpoint(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	cid, err2 := strconv.Atoi(r.PathValue("cid"))
	if err != nil || err2 != nil || id <= 0 || cid <= 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid id")
		return
	}
	now := s.now()
	var updated domain.Subject
	var found bool
	_, err = s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("Delete BRS checkpoint #%d", cid), func(d *domain.Diary) error {
		for i := range d.Subjects {
			if d.Subjects[i].ID == id && d.Subjects[i].AcademicYear == d.ActiveYear() {
				before := len(d.Subjects[i].Checkpoints)
				d.Subjects[i].Checkpoints = slices.DeleteFunc(d.Subjects[i].Checkpoints, func(cp domain.CourseCheckpoint) bool {
					return cp.ID == cid
				})
				if len(d.Subjects[i].Checkpoints) < before {
					d.Subjects[i].UpdatedAt = now.UTC()
					updated = d.Subjects[i]
					found = true
					return nil
				}
			}
		}
		return fmt.Errorf("checkpoint not found")
	})
	if err != nil {
		code := http.StatusInternalServerError
		if !found {
			code = http.StatusNotFound
		}
		writeJSONError(w, code, err.Error())
		return
	}
	s.notifyChange()
	writeJSON(w, http.StatusOK, map[string]any{"subject": updated, "summary": domain.EvaluateBRS(updated)})
}

// ── Native Web Push (RFC 8291 / VAPID) ───────────────────────────────────────

func (s *Server) ensureVAPIDKeys() (webpush.VAPIDKeys, error) {
	pub, _, _ := s.secrets.GetSecret("vapid_public")
	priv, _, _ := s.secrets.GetSecret("vapid_private")
	if strings.TrimSpace(pub) != "" && strings.TrimSpace(priv) != "" {
		return webpush.VAPIDKeys{PublicKey: pub, PrivateKey: priv}, nil
	}
	keys, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return webpush.VAPIDKeys{}, err
	}
	_, _ = s.secrets.SetSecret("vapid_public", keys.PublicKey)
	_, _ = s.secrets.SetSecret("vapid_private", keys.PrivateKey)
	return keys, nil
}

func (s *Server) handleGetVAPIDPublicKey(w http.ResponseWriter, _ *http.Request) {
	keys, err := s.ensureVAPIDKeys()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"public_key": keys.PublicKey})
}

func (s *Server) handleListPushSubscriptions(w http.ResponseWriter, _ *http.Request) {
	sq := s.sqliteStore()
	if sq == nil {
		writeJSON(w, http.StatusOK, map[string]any{"subscriptions": []webpush.Subscription{}})
		return
	}
	subs, err := sq.ListPushSubscriptions()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": subs})
}

func (s *Server) handleSubscribePush(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
		Label  string `json:"label"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	p256 := strings.TrimSpace(req.Keys.P256dh)
	if p256 == "" {
		p256 = strings.TrimSpace(req.P256dh)
	}
	auth := strings.TrimSpace(req.Keys.Auth)
	if auth == "" {
		auth = strings.TrimSpace(req.Auth)
	}
	if strings.TrimSpace(req.Endpoint) == "" || p256 == "" || auth == "" {
		writeJSONError(w, http.StatusBadRequest, "endpoint, p256dh, and auth are required")
		return
	}
	if err := webpush.ValidateEndpoint(req.Endpoint); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	sq := s.sqliteStore()
	if sq == nil {
		writeJSONError(w, http.StatusNotImplemented, "push subscriptions require SQLite")
		return
	}
	if err := sq.SavePushSubscription(webpush.Subscription{
		Endpoint: strings.TrimSpace(req.Endpoint),
		P256dh:   p256,
		Auth:     auth,
		Label:    strings.TrimSpace(req.Label),
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (s *Server) handleUnsubscribePush(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	_ = decodeJSONBody(r, &req)
	sq := s.sqliteStore()
	if sq == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if err := sq.DeletePushSubscription(strings.TrimSpace(req.Endpoint)); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTestPush(w http.ResponseWriter, r *http.Request) {
	sq := s.sqliteStore()
	if sq == nil {
		writeJSONError(w, http.StatusNotImplemented, "push subscriptions require SQLite")
		return
	}
	subs, err := sq.ListPushSubscriptions()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(subs) == 0 {
		writeJSONError(w, http.StatusNotFound, "no push subscriptions registered")
		return
	}
	keys, err := s.ensureVAPIDKeys()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sent, expired := 0, 0
	for _, sub := range subs {
		_, sErr := webpush.Send(r.Context(), nil, sub, keys, "mailto:ediary@localhost", webpush.Message{
			Title: "ediary",
			Body:  "Уведомления с телефона успешно подключены!",
			URL:   "/",
			Tag:   "ediary-test",
		})
		if errors.Is(sErr, webpush.ErrExpiredSubscription) {
			_ = sq.DeletePushSubscription(sub.Endpoint)
			expired++
			continue
		}
		if sErr == nil {
			sent++
		} else {
			logging.Logf("warn", "webpush", "test send failed: %v", sErr)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": sent, "expired_removed": expired})
}

// ── Offline-First PWA Outbox Batch Sync ──────────────────────────────────────

type outboxOp struct {
	ClientID string         `json:"client_id"`
	Kind     string         `json:"kind"` // "toggle_hw" | "create_hw" | "add_grade" | "update_hw_notes" | "add_subtask"
	Payload  map[string]any `json:"payload"`
	TS       string         `json:"ts,omitempty"`
}

type outboxResult struct {
	ClientID string `json:"client_id"`
	Status   string `json:"status"` // "applied" | "duplicate" | "conflict" | "error"
	LocalID  int    `json:"local_id,omitzero"`
	Error    string `json:"error,omitempty"`
}

func (s *Server) handleOutboxBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ops []outboxOp `json:"ops"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(req.Ops) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"results": []outboxResult{}})
		return
	}
	results := make([]outboxResult, 0, len(req.Ops))
	now := s.now()
	appliedAny := false
	sq := s.sqliteStore()
	seenMap := make(map[string]int)
	if sq != nil {
		_ = sq.EnsureOutboxTable()
		for _, op := range req.Ops {
			cid := strings.TrimSpace(op.ClientID)
			if cid != "" {
				if prevID, seen := sq.LookupOutboxClientID(cid); seen {
					seenMap[cid] = prevID
				}
			}
		}
	}
	type pendingSeen struct {
		cid     string
		localID int
	}
	var toRecord []pendingSeen

	_, err := s.store.UpdateWithMeta(domain.OriginWeb, fmt.Sprintf("PWA outbox sync (%d ops)", len(req.Ops)), func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		for _, op := range req.Ops {
			cid := strings.TrimSpace(op.ClientID)
			if cid == "" {
				buf := make([]byte, 6)
				_, _ = rand.Read(buf)
				cid = hex.EncodeToString(buf)
			} else if prevID, seen := seenMap[cid]; seen {
				results = append(results, outboxResult{ClientID: cid, Status: "duplicate", LocalID: prevID})
				continue
			}
			res := outboxResult{ClientID: cid, Status: "applied"}
			switch op.Kind {
			case "toggle_hw":
				id := intFromAny(op.Payload["id"])
				hw, ok := d.GetHomeworkByID(id)
				if !ok || hw.AcademicYear != d.ActiveYear() {
					res.Status = "conflict"
					res.Error = "homework not found"
				} else if wantDone, hasWant := op.Payload["done"].(bool); hasWant {
					if hw.Done != wantDone {
						d.ToggleHomeworkByID(id, now)
						appliedAny = true
					}
					res.LocalID = id
				} else {
					d.ToggleHomeworkByID(id, now)
					appliedAny = true
					res.LocalID = id
				}
			case "create_hw":
				sub := strings.TrimSpace(strFromAny(op.Payload["subject"]))
				task := strings.TrimSpace(strFromAny(op.Payload["task"]))
				due := strings.TrimSpace(strFromAny(op.Payload["due_date"]))
				if sub == "" || task == "" {
					res.Status = "error"
					res.Error = "subject and task required"
				} else {
					id := d.AddHomework(domain.HomeworkInput{
						Subject: sub,
						Task:    task,
						DueDate: due,
						Notes:   strings.TrimSpace(strFromAny(op.Payload["notes"])),
					}, now)
					res.LocalID = id
					appliedAny = true
				}
			case "update_hw_notes":
				id := intFromAny(op.Payload["id"])
				notes := strFromAny(op.Payload["notes"])
				updated := false
				for i := range d.Homeworks {
					if d.Homeworks[i].ID == id && d.Homeworks[i].AcademicYear == d.ActiveYear() {
						d.Homeworks[i].Notes = notes
						d.Homeworks[i].UpdatedAt = now.UTC()
						updated = true
						res.LocalID = id
						appliedAny = true
						break
					}
				}
				if !updated {
					res.Status = "conflict"
					res.Error = "homework not found"
				}
			case "add_subtask":
				id := intFromAny(op.Payload["hw_id"])
				title := strings.TrimSpace(strFromAny(op.Payload["title"]))
				if title == "" {
					res.Status = "error"
					res.Error = "title required"
				} else if _, ok := d.AddSubtaskWithMeta(id, title, "", intFromAny(op.Payload["est_minutes"]), now); !ok {
					res.Status = "conflict"
					res.Error = "homework not found"
				} else {
					res.LocalID = id
					appliedAny = true
				}
			case "add_grade":
				sub := strings.TrimSpace(strFromAny(op.Payload["subject"]))
				v100 := intFromAny(op.Payload["value_100"])
				wt := floatFromAny(op.Payload["weight"])
				if math.IsNaN(wt) || math.IsInf(wt, 0) || wt <= 0 {
					wt = 1
				}
				if sub == "" || v100 <= 0 {
					res.Status = "error"
					res.Error = "subject and value_100 required"
				} else {
					id := d.AddGrade(domain.GradeInput{
						Subject:  sub,
						Value100: v100,
						Weight:   wt,
						Period:   intFromAny(op.Payload["period"]),
						Comment:  strings.TrimSpace(strFromAny(op.Payload["comment"])),
						Date:     now,
					}, now)
					res.LocalID = id
					appliedAny = true
				}
			default:
				res.Status = "error"
				res.Error = "unsupported op kind: " + op.Kind
			}
			if res.Status == "applied" && strings.TrimSpace(op.ClientID) != "" {
				toRecord = append(toRecord, pendingSeen{cid: cid, localID: res.LocalID})
			}
			results = append(results, res)
		}
		return nil
	})
	if err == nil && sq != nil {
		for _, rec := range toRecord {
			sq.RecordOutboxClientID(rec.cid, rec.localID, now)
		}
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if appliedAny {
		s.notifyChange()
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleDiagnosticsCrashes(w http.ResponseWriter, _ *http.Request) {
	dir := crash.DefaultDir()
	name, content, _ := crash.ReadLatestReport(dir)
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":     dir,
		"reports": crash.ListReports(dir),
		"latest": map[string]string{
			"name":    name,
			"content": content,
		},
	})
}

func strFromAny(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intFromAny(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

func floatFromAny(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	default:
		return 0
	}
}
