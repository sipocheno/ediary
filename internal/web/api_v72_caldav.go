package web

import (
	"context"
	"net/http"
	"strings"
	"time"

	"ediary/internal/caldav"
	"ediary/internal/config"
	"ediary/internal/domain"
)

const secretCalDAVPassword = "caldav_password"

func (s *Server) registerV72Routes() {
	s.mux.HandleFunc("GET /api/v1/caldav/config", s.requireAuth(s.handleGetCalDAVConfig))
	s.mux.HandleFunc("PUT /api/v1/caldav/config", s.requireAuth(s.handlePutCalDAVConfig))
	s.mux.HandleFunc("POST /api/v1/caldav/sync", s.requireAuth(s.handleSyncCalDAV))
}

func (s *Server) handleGetCalDAVConfig(w http.ResponseWriter, _ *http.Request) {
	cfg := s.currentConfig()
	hasPass := false
	if s.secrets != nil {
		if p, _, err := s.secrets.GetSecret(secretCalDAVPassword); err == nil && p != "" {
			hasPass = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":      cfg.CalDAV.Enabled,
		"url":          cfg.CalDAV.URL,
		"username":     cfg.CalDAV.Username,
		"has_password": hasPass,
		"last_sync_at": cfg.CalDAV.LastSyncAt,
		"last_error":   cfg.CalDAV.LastError,
	})
}

func (s *Server) handlePutCalDAVConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled       *bool   `json:"enabled"`
		URL           *string `json:"url"`
		Username      *string `json:"username"`
		Password      *string `json:"password"`
		ClearPassword bool    `json:"clear_password"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.URL != nil && strings.TrimSpace(*req.URL) != "" {
		if _, err := caldav.New(caldav.Config{URL: *req.URL}); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.updateConfig(func(c *config.Config) {
		if req.Enabled != nil {
			c.CalDAV.Enabled = *req.Enabled
		}
		if req.URL != nil {
			c.CalDAV.URL = strings.TrimSpace(*req.URL)
		}
		if req.Username != nil {
			c.CalDAV.Username = strings.TrimSpace(*req.Username)
		}
	})
	if s.secrets != nil {
		if req.ClearPassword {
			if err := s.secrets.DeleteSecret(secretCalDAVPassword); err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
		} else if req.Password != nil && *req.Password != "" {
			if _, err := s.secrets.SetSecret(secretCalDAVPassword, *req.Password); err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	s.handleGetCalDAVConfig(w, r)
}

func (s *Server) handleSyncCalDAV(w http.ResponseWriter, r *http.Request) {
	if s.rejectIfOffline(w) {
		return
	}
	cfg := s.currentConfig()
	if strings.TrimSpace(cfg.CalDAV.URL) == "" {
		writeJSONError(w, http.StatusBadRequest, "Укажите URL календаря CalDAV")
		return
	}
	password := ""
	if s.secrets != nil {
		password, _, _ = s.secrets.GetSecret(secretCalDAVPassword)
	}
	client, err := caldav.New(caldav.Config{
		URL:      cfg.CalDAV.URL,
		Username: cfg.CalDAV.Username,
		Password: password,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	now := s.now()

	// Snapshot diary under read lock and perform ALL CalDAV HTTP I/O outside SQLite BEGIN IMMEDIATE.
	cur, err := s.store.Load()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	working := cur.Clone()
	rep, err := caldav.SyncDiary(ctx, client, working, now)
	if err != nil {
		s.updateConfig(func(c *config.Config) {
			c.CalDAV.LastError = err.Error()
		})
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if rep.Pulled > 0 || rep.Updated > 0 {
		_, err = s.store.UpdateWithMeta(domain.OriginSync, "CalDAV two-way sync", func(d *domain.Diary) error {
			d.Exams = working.Exams
			d.Activities = working.Activities
			d.Normalize(now)
			return nil
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	s.updateConfig(func(c *config.Config) {
		c.CalDAV.LastSyncAt = now.UTC().Format(time.RFC3339)
		c.CalDAV.LastError = ""
	})
	s.ForceReloadSSE()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"report": rep,
	})
}
