package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
	"ediary/internal/notify"
	"ediary/internal/relay"
	"ediary/internal/service"
	"ediary/internal/storage"
	"ediary/internal/syncdiscover"
)

const (
	secretRelayURL     = "relay_url"
	secretRelayVaultID = "relay_vault_id"
	secretRelaySyncKey = "relay_sync_key"
	secretRelaySeq     = "relay_last_seq"
)

func (s *Server) registerV71Routes() {
	// LAN UDP peer discovery (_ediary-sync)
	s.mux.HandleFunc("GET /api/v1/sync/discover", s.requireAuth(s.handleSyncDiscover))

	// Content-addressed SHA-256 attachment blob sync
	s.mux.HandleFunc("GET /api/v1/sync/blobs/manifest", s.requireAuth(s.handleSyncBlobsManifest))
	s.mux.HandleFunc("GET /api/v1/sync/blobs/{sha256}", s.requireAuth(s.handleSyncBlobGet))
	s.mux.HandleFunc("PUT /api/v1/sync/blobs/{sha256}", s.requireAuth(s.handleSyncBlobPut))

	// Zero-knowledge E2EE Relay pairing & delta sync
	s.mux.HandleFunc("GET /api/v1/sync/relay/status", s.requireAuth(s.handleRelayStatus))
	s.mux.HandleFunc("POST /api/v1/sync/relay/pair/create", s.requireAuth(s.handleRelayPairCreate))
	s.mux.HandleFunc("POST /api/v1/sync/relay/pair/claim", s.requireAuth(s.handleRelayPairClaim))
	s.mux.HandleFunc("POST /api/v1/sync/relay/sync", s.requireAuth(s.handleRelaySync))
	s.mux.HandleFunc("DELETE /api/v1/sync/relay", s.requireAuth(s.handleRelayDisconnect))

	// Background sync-all trigger for Android WorkManager / quick refresh
	s.mux.HandleFunc("POST /api/v1/providers/sync-all", s.requireAuth(s.handleSyncAllProviders))

	// Native BiometricPrompt unlock trigger (Android)
	s.mux.HandleFunc("POST /api/v1/privacy/biometric", s.requireAuth(s.handleBiometricUnlock))

	// Grade change history feed & evening digest preview/send
	s.mux.HandleFunc("GET /api/v1/grades/changes", s.requireAuth(s.handleGetGradeChanges))
	s.mux.HandleFunc("GET /api/v1/notifications/digest", s.requireAuth(s.handleGetDigestPreview))
	s.mux.HandleFunc("POST /api/v1/notifications/digest/send", s.requireAuth(s.handleSendDigest))
}

func (s *Server) handleGetGradeChanges(w http.ResponseWriter, r *http.Request) {
	subject := strings.TrimSpace(r.URL.Query().Get("subject"))
	changes := service.ListGradeChanges(s.store.Path(), subject)
	writeJSON(w, http.StatusOK, map[string]any{"changes": changes})
}

func (s *Server) handleGetDigestPreview(w http.ResponseWriter, _ *http.Request) {
	d, _, _ := s.store.Reload()
	lang := "ru"
	if d != nil && d.Settings.Language != "" {
		lang = d.Settings.Language
	}
	cfg := s.currentConfig()
	now := s.now()
	inQuiet := cfg.Desktop.QuietHoursEnabled && service.IsInQuietHours(now, cfg.Desktop.QuietHoursStart, cfg.Desktop.QuietHoursEnd)
	writeJSON(w, http.StatusOK, map[string]any{
		"text":           service.BuildTomorrowDigest(d, now, lang),
		"in_quiet_hours": inQuiet,
		"quiet_start":    cfg.Desktop.QuietHoursStart,
		"quiet_end":      cfg.Desktop.QuietHoursEnd,
		"digest_time":    cfg.Desktop.EveningDigestTime,
	})
}

func (s *Server) handleSendDigest(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	now := s.now()
	if cfg.Desktop.QuietHoursEnabled && service.IsInQuietHours(now, cfg.Desktop.QuietHoursStart, cfg.Desktop.QuietHoursEnd) {
		writeJSON(w, http.StatusOK, map[string]any{"sent": false, "suppressed": "quiet_hours"})
		return
	}
	d, _, _ := s.store.Reload()
	lang := "ru"
	if d != nil && d.Settings.Language != "" {
		lang = d.Settings.Language
	}
	text := service.BuildTomorrowDigest(d, now, lang)
	if text != "" {
		_ = notify.Send("ediary", text)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": text != "", "text": text})
}

func (s *Server) handleBiometricUnlock(w http.ResponseWriter, r *http.Request) {
	if s.desktop.OnBiometricAuth == nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSONBody(r, &req)
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "Подтвердите вход в ediary"
	}
	if err := s.desktop.OnBiometricAuth(reason); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"available": true, "prompted": true})
}

func (s *Server) handleSyncDiscover(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2500*time.Millisecond)
	defer cancel()
	peers := syncdiscover.Discover(ctx, 2*time.Second)
	if peers == nil {
		peers = []syncdiscover.Peer{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"peers": peers})
}

type blobManifestItem struct {
	SHA256     string `json:"sha256"`
	HWID       int    `json:"hw_id"`
	Name       string `json:"name"`
	MimeType   string `json:"mime_type"`
	Size       int64  `json:"size_bytes"`
	SourceKind string `json:"source_kind,omitempty"`
}

type hwAttachmentStore interface {
	ListAttachments(hwID int) ([]storage.HWAttachment, error)
	SaveAttachment(hwID int, name, mimeType, sourceURL, sourceKind string, data []byte, maxFileBytes, maxCacheBytes int64) (storage.HWAttachment, error)
}

func (s *Server) attachmentStore() (hwAttachmentStore, bool) {
	if sq := s.sqliteStore(); sq != nil {
		return sq, true
	}
	return nil, false
}

func (s *Server) attachmentStoreForProfile(profileID string) (hwAttachmentStore, func(), bool) {
	if strings.TrimSpace(profileID) == "" {
		if sq := s.sqliteStore(); sq != nil {
			return sq, func() {}, true
		}
		return nil, func() {}, false
	}
	st, closeFn, err := s.openSyncProfileStore(profileID, "")
	if err != nil {
		return nil, func() {}, false
	}
	if sq, ok := st.(*storage.SQLiteStore); ok {
		return sq, closeFn, true
	}
	if sw, ok := st.(*storage.SwitchableStore); ok {
		if sq, ok2 := sw.Inner().(*storage.SQLiteStore); ok2 {
			return sq, closeFn, true
		}
	}
	closeFn()
	return nil, func() {}, false
}

func (s *Server) handleSyncBlobsManifest(w http.ResponseWriter, r *http.Request) {
	as, closeFn, ok := s.attachmentStoreForProfile(r.URL.Query().Get("profile_id"))
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"blobs": []blobManifestItem{}})
		return
	}
	defer closeFn()
	list, err := as.ListAttachments(0)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	seen := make(map[string]bool)
	out := make([]blobManifestItem, 0, len(list))
	for _, a := range list {
		data, err := os.ReadFile(a.LocalPath)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		h := hex.EncodeToString(sum[:])
		if seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, blobManifestItem{
			SHA256:     h,
			HWID:       a.HomeworkID,
			Name:       a.Name,
			MimeType:   a.MimeType,
			Size:       int64(len(data)),
			SourceKind: a.SourceKind,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"blobs": out})
}

func (s *Server) handleSyncBlobGet(w http.ResponseWriter, r *http.Request) {
	want := strings.ToLower(strings.TrimSpace(r.PathValue("sha256")))
	if len(want) != 64 {
		writeJSONError(w, http.StatusBadRequest, "invalid sha256")
		return
	}
	as, closeFn, ok := s.attachmentStoreForProfile(r.URL.Query().Get("profile_id"))
	if !ok {
		writeJSONError(w, http.StatusNotFound, "attachments unavailable")
		return
	}
	defer closeFn()
	list, err := as.ListAttachments(0)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, a := range list {
		data, err := os.ReadFile(a.LocalPath)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) == want {
			safeMime := "application/octet-stream"
			switch strings.ToLower(strings.TrimSpace(strings.Split(a.MimeType, ";")[0])) {
			case "image/png", "image/jpeg", "image/webp", "image/gif", "application/pdf", "text/plain":
				safeMime = strings.ToLower(strings.TrimSpace(strings.Split(a.MimeType, ";")[0]))
			}
			w.Header().Set("Content-Type", safeMime)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "sandbox")
			w.Header().Set("Content-Disposition", `attachment; filename="blob"`)
			w.Header().Set("X-Blob-Name", a.Name)
			w.Header().Set("X-Blob-HW-ID", strconv.Itoa(a.HomeworkID))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
	}
	writeJSONError(w, http.StatusNotFound, "blob not found")
}

func (s *Server) handleSyncBlobPut(w http.ResponseWriter, r *http.Request) {
	want := strings.ToLower(strings.TrimSpace(r.PathValue("sha256")))
	if len(want) != 64 {
		writeJSONError(w, http.StatusBadRequest, "invalid sha256")
		return
	}
	as, closeFn, ok := s.attachmentStoreForProfile(r.URL.Query().Get("profile_id"))
	if !ok {
		writeJSONError(w, http.StatusNotImplemented, "attachments unavailable")
		return
	}
	defer closeFn()
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, storage.DefaultAttachmentMaxFileBytes+1))
	if err != nil || int64(len(data)) > storage.DefaultAttachmentMaxFileBytes {
		writeJSONError(w, http.StatusBadRequest, "blob too large (max 15 MB)")
		return
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != want {
		writeJSONError(w, http.StatusBadRequest, "sha256 checksum mismatch")
		return
	}
	hwID, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("hw_id")))
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = "attachment.bin"
	}
	mimeType := strings.TrimSpace(r.Header.Get("Content-Type"))
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	sourceKind := strings.TrimSpace(r.URL.Query().Get("source_kind"))
	if sourceKind != "deferred-ocr" {
		sourceKind = "sync"
	}
	att, err := as.SaveAttachment(hwID, name, mimeType, "", sourceKind, data, 0, 0)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "sha256": want, "attachment": att})
}

func (s *Server) loadRelayCreds() (relayURL string, creds relay.VaultCredentials, lastSeq int64) {
	if s.secrets == nil {
		return "", relay.VaultCredentials{}, 0
	}
	relayURL, _, _ = s.secrets.GetSecret(secretRelayURL)
	vid, _, _ := s.secrets.GetSecret(secretRelayVaultID)
	key, _, _ := s.secrets.GetSecret(secretRelaySyncKey)
	seqStr, _, _ := s.secrets.GetSecret(secretRelaySeq)
	lastSeq, _ = strconv.ParseInt(strings.TrimSpace(seqStr), 10, 64)
	return strings.TrimSpace(relayURL), relay.VaultCredentials{
		VaultID:    strings.TrimSpace(vid),
		SyncKeyHex: strings.TrimSpace(key),
	}, lastSeq
}

func (s *Server) saveRelayCreds(relayURL string, creds relay.VaultCredentials, lastSeq int64) error {
	if s.secrets == nil {
		return fmt.Errorf("secrets store unavailable")
	}
	if _, err := s.secrets.SetSecret(secretRelayURL, strings.TrimSpace(relayURL)); err != nil {
		return err
	}
	if _, err := s.secrets.SetSecret(secretRelayVaultID, creds.VaultID); err != nil {
		return err
	}
	if _, err := s.secrets.SetSecret(secretRelaySyncKey, creds.SyncKeyHex); err != nil {
		return err
	}
	_, err := s.secrets.SetSecret(secretRelaySeq, strconv.FormatInt(lastSeq, 10))
	return err
}

func (s *Server) handleRelayStatus(w http.ResponseWriter, _ *http.Request) {
	relayURL, creds, lastSeq := s.loadRelayCreds()
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": relayURL != "" && creds.VaultID != "" && creds.SyncKeyHex != "",
		"relay_url":  relayURL,
		"vault_id":   creds.VaultID,
		"last_seq":   lastSeq,
	})
}

func isSafeSHA256Hex(h string) bool {
	if len(h) != 64 {
		return false
	}
	for i := 0; i < 64; i++ {
		c := h[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func validateRelayURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return "", errors.New("Неверный URL релея (ожидается https://...)")
	}
	if u.Scheme == "http" && !isPrivateOrLocalHost(u.Hostname()) {
		return "", errors.New("Релей через интернет должен использовать HTTPS")
	}
	return strings.TrimRight(strings.TrimSpace(raw), "/"), nil
}

func (s *Server) handleRelayPairCreate(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	var req struct {
		RelayURL string `json:"relay_url"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.RelayURL) == "" {
		writeJSONError(w, http.StatusBadRequest, "Укажите URL релея")
		return
	}
	reqURL, err := validateRelayURL(req.RelayURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	relayURL, creds, lastSeq := s.loadRelayCreds()
	createdNew := false
	if relayURL != reqURL || creds.VaultID == "" || creds.SyncKeyHex == "" {
		vid, key, err := relay.GenerateVaultCredentials()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		relayURL = reqURL
		creds = relay.VaultCredentials{VaultID: vid, SyncKeyHex: key}
		lastSeq = 0
		createdNew = true
	}
	client := relay.NewClient(relayURL)
	paired, err := client.CreatePairing(r.Context(), creds)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if createdNew {
		if err := s.saveRelayCreds(relayURL, creds, lastSeq); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"code":       paired.Code,
		"expires_at": paired.ExpiresAt,
		"vault_id":   creds.VaultID,
		"relay_url":  relayURL,
	})
}

func (s *Server) handleRelayPairClaim(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	var req struct {
		RelayURL string `json:"relay_url"`
		Code     string `json:"code"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.RelayURL) == "" || len(strings.TrimSpace(req.Code)) != 6 {
		writeJSONError(w, http.StatusBadRequest, "Укажите URL релея и 6-значный код")
		return
	}
	reqURL, err := validateRelayURL(req.RelayURL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	client := relay.NewClient(reqURL)
	creds, err := client.ClaimPairing(r.Context(), req.Code)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := s.saveRelayCreds(reqURL, creds, 0); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"vault_id":  creds.VaultID,
		"relay_url": reqURL,
	})
}

func (s *Server) handleRelaySync(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	relayURL, creds, lastSeq := s.loadRelayCreds()
	if relayURL == "" || creds.VaultID == "" || creds.SyncKeyHex == "" {
		writeJSONError(w, http.StatusBadRequest, "Сначала привяжите релей (6-значный код)")
		return
	}
	client := relay.NewClient(relayURL)
	deltas, newSeq, err := client.PullDeltas(r.Context(), creds, lastSeq)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}

	var totalRep storage.SyncReport
	if len(deltas) > 0 {
		_, err = s.store.UpdateWithMeta(domain.OriginSync, "E2EE Relay sync", func(local *domain.Diary) error {
			for _, raw := range deltas {
				var remote domain.Diary
				if uErr := json.Unmarshal(raw, &remote); uErr != nil {
					return fmt.Errorf("corrupt relay delta: %w", uErr)
				}
				m, rep := storage.MergeDiariesLWW(local, &remote, s.now())
				if m != nil {
					*local = *m
				}
				totalRep.Merged += rep.Merged
				totalRep.Updated += rep.Updated
				totalRep.Deleted += rep.Deleted
				totalRep.ConflictsResolved += rep.ConflictsResolved
			}
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	localDiary, _, err := s.store.Reload()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payload, err := json.Marshal(localDiary)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	pushedSeq, err := client.PushDelta(r.Context(), creds, payload)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if pushedSeq > newSeq {
		newSeq = pushedSeq
	}
	if err := s.saveRelayCreds(relayURL, creds, newSeq); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ForceReloadSSE()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"pulled":    len(deltas),
		"last_seq":  newSeq,
		"report":    totalRep,
		"vault_id":  creds.VaultID,
		"synced_at": s.now().Format(time.RFC3339),
	})
}

func (s *Server) handleRelayDisconnect(w http.ResponseWriter, _ *http.Request) {
	if s.secrets != nil {
		_ = s.secrets.DeleteSecret(secretRelayURL)
		_ = s.secrets.DeleteSecret(secretRelayVaultID)
		_ = s.secrets.DeleteSecret(secretRelaySyncKey)
		_ = s.secrets.DeleteSecret(secretRelaySeq)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) syncBlobsWithPeerForProfile(ctx context.Context, baseURL, tok, localProfileID, remoteProfileID, expectedFingerprint string) (pulled, pushed int) {
	as, closeFn, ok := s.attachmentStoreForProfile(localProfileID)
	if !ok {
		return 0, 0
	}
	defer closeFn()
	rq := ""
	if strings.TrimSpace(remoteProfileID) != "" {
		rq = "?profile_id=" + url.QueryEscape(strings.TrimSpace(remoteProfileID))
	}
	client, _ := newPeerHTTPClient(expectedFingerprint)
	doReq := func(method, urlStr string, body io.Reader, contentType string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, urlStr, body)
		if err != nil {
			return nil, err
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		return client.Do(req)
	}

	// Build local SHA-256 map.
	localList, _ := as.ListAttachments(0)
	localByHash := make(map[string]storage.HWAttachment, len(localList))
	for _, a := range localList {
		data, err := os.ReadFile(a.LocalPath)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		localByHash[hex.EncodeToString(sum[:])] = a
	}

	// Fetch remote manifest.
	resp, err := doReq(http.MethodGet, baseURL+"/api/v1/sync/blobs/manifest"+rq, nil, "")
	if err != nil {
		return 0, 0
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0
	}
	var mf struct {
		Blobs []blobManifestItem `json:"blobs"`
	}
	if err := json.Unmarshal(raw, &mf); err != nil {
		return 0, 0
	}
	remoteSet := make(map[string]bool, len(mf.Blobs))
	for _, b := range mf.Blobs {
		bh := strings.ToLower(strings.TrimSpace(b.SHA256))
		if !isSafeSHA256Hex(bh) {
			continue
		}
		remoteSet[bh] = true
		if _, have := localByHash[bh]; have {
			continue
		}
		gResp, gErr := doReq(http.MethodGet, baseURL+"/api/v1/sync/blobs/"+bh+rq, nil, "")
		if gErr != nil || gResp.StatusCode != http.StatusOK {
			if gResp != nil {
				_ = gResp.Body.Close()
			}
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(gResp.Body, storage.DefaultAttachmentMaxFileBytes+1))
		_ = gResp.Body.Close()
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != bh {
			continue
		}
		srcKind := "sync"
		if b.SourceKind == "deferred-ocr" {
			srcKind = "deferred-ocr"
		}
		if _, sErr := as.SaveAttachment(b.HWID, b.Name, b.MimeType, "", srcKind, data, 0, 0); sErr == nil {
			pulled++
		}
	}
	for h, a := range localByHash {
		if remoteSet[h] {
			continue
		}
		data, err := os.ReadFile(a.LocalPath)
		if err != nil {
			continue
		}
		pq := url.Values{}
		pq.Set("hw_id", strconv.Itoa(a.HomeworkID))
		pq.Set("name", a.Name)
		if a.SourceKind == "deferred-ocr" {
			pq.Set("source_kind", "deferred-ocr")
		}
		if strings.TrimSpace(remoteProfileID) != "" {
			pq.Set("profile_id", strings.TrimSpace(remoteProfileID))
		}
		putURL := fmt.Sprintf("%s/api/v1/sync/blobs/%s?%s", baseURL, h, pq.Encode())
		pResp, pErr := doReq(http.MethodPut, putURL, bytes.NewReader(data), a.MimeType)
		if pErr == nil {
			if pResp.StatusCode >= 200 && pResp.StatusCode < 300 {
				pushed++
			}
			_ = pResp.Body.Close()
		}
	}
	return pulled, pushed
}

func (s *Server) handleSyncAllProviders(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	ps := s.providerStore()
	if ps == nil || s.desktop.Scheduler == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "synced": 0, "new_grades": 0, "new_remarks": 0})
		return
	}
	accts, err := ps.ListProviderAccounts()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	synced := 0
	failed := 0
	newGrades := 0
	newRemarks := 0
	var errs []string
	for _, a := range accts {
		if !a.Enabled {
			continue
		}
		res, sErr := s.desktop.Scheduler.SyncNow(r.Context(), a.ID, false)
		if sErr == nil {
			synced++
			newGrades += len(res.NewGrades)
			newRemarks += res.AddedRemarks
		} else {
			failed++
			errs = append(errs, sErr.Error())
		}
	}
	if synced > 0 {
		s.ForceReloadSSE()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          failed == 0,
		"synced":      synced,
		"failed":      failed,
		"errors":      errs,
		"new_grades":  newGrades,
		"new_remarks": newRemarks,
	})
}
