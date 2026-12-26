package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"ediary/internal/config"
	"ediary/internal/storage"
)

// DigestScheduler automatically sends the evening tomorrow-digest notification
// once per calendar day at cfg.Desktop.EveningDigestTime while respecting quiet hours.
type DigestScheduler struct {
	store  storage.Store
	getCfg func() config.Config
	nowFn  func() time.Time
	sendFn func(title, body string) error

	mu          sync.Mutex
	lastSentDay string
}

// NewDigestScheduler creates an evening digest scheduler.
func NewDigestScheduler(
	store storage.Store,
	getCfg func() config.Config,
	nowFn func() time.Time,
	sendFn func(title, body string) error,
) *DigestScheduler {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &DigestScheduler{
		store:  store,
		getCfg: getCfg,
		nowFn:  nowFn,
		sendFn: sendFn,
	}
}

func parseHHMM(hhmm string) (h, m int, ok bool) {
	if _, err := fmt.Sscanf(strings.TrimSpace(hhmm), "%d:%d", &h, &m); err != nil {
		return 0, 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// CheckNow evaluates whether the evening digest should fire right now and sends it at most once per day.
// Returns (sent, message).
func (ds *DigestScheduler) CheckNow() (bool, string) {
	if ds == nil || ds.store == nil || ds.getCfg == nil || ds.sendFn == nil {
		return false, ""
	}
	cfg := ds.getCfg()
	if !cfg.Desktop.EveningDigestEnabled || !cfg.Desktop.Notifications {
		return false, ""
	}
	now := ds.nowFn()
	if cfg.Desktop.QuietHoursEnabled && IsInQuietHours(now, cfg.Desktop.QuietHoursStart, cfg.Desktop.QuietHoursEnd) {
		return false, ""
	}
	targetH, targetM, ok := parseHHMM(cfg.Desktop.EveningDigestTime)
	if !ok {
		targetH, targetM = 19, 30
	}
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	todayTarget := time.Date(now.Year(), now.Month(), now.Day(), targetH, targetM, 0, 0, loc)
	yestTarget := todayTarget.AddDate(0, 0, -1)
	var fireDay string
	switch {
	case !now.Before(todayTarget) && now.Sub(todayTarget) < 3*time.Hour:
		fireDay = now.Format("2006-01-02")
	case !now.Before(yestTarget) && now.Sub(yestTarget) < 3*time.Hour:
		fireDay = yestTarget.Format("2006-01-02")
	default:
		return false, ""
	}
	ds.mu.Lock()
	if ds.lastSentDay == fireDay {
		ds.mu.Unlock()
		return false, ""
	}
	ds.mu.Unlock()

	d, err := ds.store.Load()
	if err != nil || d == nil {
		return false, ""
	}
	lang := d.Settings.Language
	if lang == "" {
		lang = "ru"
	}
	body := BuildTomorrowDigest(d, now, lang)
	if body == "" {
		return false, ""
	}
	if err := ds.sendFn("ediary", body); err != nil {
		return false, ""
	}
	ds.mu.Lock()
	ds.lastSentDay = fireDay
	ds.mu.Unlock()
	return true, body
}

// Start runs the evening digest loop until ctx is canceled.
func (ds *DigestScheduler) Start(ctx context.Context) {
	if ds == nil {
		return
	}
	ds.CheckNow()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ds.CheckNow()
		}
	}
}
