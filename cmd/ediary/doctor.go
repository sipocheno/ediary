package main

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"ediary/internal/bot"
	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/storage"
	"ediary/internal/tui"
)

type doctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // "ok" | "warn" | "fail"
	Message string `json:"message"`
}

type doctorReport struct {
	Version       string        `json:"version"`
	SchemaVersion int           `json:"schema_version"`
	OK            bool          `json:"ok"`
	Checks        []doctorCheck `json:"checks"`
}

func runDoctor(dbPath, cfgPath, format string, netCheck bool, stdout, stderr io.Writer) int {
	rep := doctorReport{
		Version:       tui.Version,
		SchemaVersion: domain.CurrentSchemaVersion,
		OK:            true,
	}
	add := func(name, status, msg string) {
		if status == "fail" {
			rep.OK = false
		}
		rep.Checks = append(rep.Checks, doctorCheck{Name: name, Status: status, Message: msg})
	}

	// 1. config.json permissions & strict JSON v2 validity
	if cfgPath == "" {
		cfgPath = config.FilePath()
	}
	cfgPath = storage.ExpandUserPath(cfgPath)
	appCfg := config.LoadFrom(cfgPath)
	if info, err := os.Stat(cfgPath); err == nil {
		if runtime.GOOS != "windows" {
			if perm := info.Mode().Perm(); perm&0o077 != 0 {
				add("config_perm", "warn", fmt.Sprintf("%s has mode %04o (recommend 0600)", cfgPath, perm))
			} else {
				add("config_perm", "ok", fmt.Sprintf("%s mode %04o", cfgPath, perm))
			}
		}
		if raw, rErr := os.ReadFile(cfgPath); rErr == nil {
			var strictCfg config.Config
			if jErr := json.Unmarshal(raw, &strictCfg, json.RejectUnknownMembers(true)); jErr != nil {
				add("config_json", "warn", fmt.Sprintf("strict JSON v2 check: %v", jErr))
			} else {
				add("config_json", "ok", "valid JSON v2 config")
			}
		}
	} else {
		add("config_json", "ok", fmt.Sprintf("no config file at %s (using safe defaults)", cfgPath))
	}

	// 2. Custom themes.json check
	themesPath := filepath.Join(filepath.Dir(cfgPath), "themes.json")
	if raw, err := os.ReadFile(themesPath); err == nil {
		var parsed any
		if jErr := json.Unmarshal(raw, &parsed); jErr != nil {
			add("themes_json", "warn", fmt.Sprintf("%s invalid JSON: %v", themesPath, jErr))
		} else {
			add("themes_json", "ok", fmt.Sprintf("%s loaded cleanly", themesPath))
		}
	} else {
		add("themes_json", "ok", "no custom themes.json (using built-in palettes)")
	}

	// 3. SQLite database integrity, user_version, -wal / -shm sidecars (strictly read-only!)
	if dbPath == "" {
		dbPath = appCfg.DefaultDB
	}
	dbPath = storage.ExpandUserPath(dbPath)
	if !storage.FileExists(dbPath) {
		add("database", "fail", fmt.Sprintf("database not found: %s (not created in -doctor mode)", dbPath))
	} else if storage.IsJSONPath(dbPath) {
		if st, err := storage.OpenReadOnly(dbPath); err != nil {
			add("database", "fail", fmt.Sprintf("JSON store read failed: %v", err))
		} else {
			_ = st.Close()
			add("database", "ok", fmt.Sprintf("JSON store readable: %s", dbPath))
		}
	} else {
		params := url.Values{}
		params.Set("mode", "ro")
		params.Add("_pragma", "query_only(1)")
		absPath, absErr := filepath.Abs(dbPath)
		if absErr != nil {
			absPath = dbPath
		}
		slashed := filepath.ToSlash(absPath)
		if len(slashed) >= 2 && slashed[1] == ':' && !strings.HasPrefix(slashed, "/") {
			slashed = "/" + slashed
		}
		uri := (&url.URL{Scheme: "file", Path: slashed, RawQuery: params.Encode()}).String()
		if db, err := sql.Open("sqlite", uri); err != nil {
			add("database", "fail", fmt.Sprintf("open ro failed: %v", err))
		} else {
			var integrity string
			if err := db.QueryRow(`PRAGMA integrity_check(1);`).Scan(&integrity); err != nil {
				add("sqlite_integrity", "fail", err.Error())
			} else if !strings.EqualFold(integrity, "ok") {
				add("sqlite_integrity", "fail", integrity)
			} else {
				add("sqlite_integrity", "ok", "PRAGMA integrity_check = ok")
			}
			var ver int
			if err := db.QueryRow(`PRAGMA user_version;`).Scan(&ver); err != nil {
				add("sqlite_schema", "fail", err.Error())
			} else if ver == domain.CurrentSchemaVersion {
				add("sqlite_schema", "ok", fmt.Sprintf("user_version = %d", ver))
			} else if ver == 14 || ver == 13 {
				add("sqlite_schema", "warn", fmt.Sprintf("user_version = %d (compatible; will auto-migrate to %d on write)", ver, domain.CurrentSchemaVersion))
			} else {
				add("sqlite_schema", "fail", fmt.Sprintf("unsupported user_version = %d (expected %d)", ver, domain.CurrentSchemaVersion))
			}
			_ = db.Close()
		}

		for _, suf := range []string{"-wal", "-shm"} {
			if info, err := os.Stat(dbPath + suf); err == nil {
				status := "ok"
				if suf == "-wal" && info.Size() > 1<<20 {
					status = "warn"
				}
				add("sidecar"+suf, status, fmt.Sprintf("%s size=%d bytes", dbPath+suf, info.Size()))
			}
		}

		// Stale ActiveTimer check via read-only store
		if st, err := storage.OpenReadOnly(dbPath); err == nil {
			if d, lErr := st.Load(); lErr == nil && d.ActiveTimer != nil && d.ActiveTimer.Running && !d.ActiveTimer.Deadline.IsZero() {
				if time.Since(d.ActiveTimer.Deadline) > 2*time.Hour {
					add("active_timer", "warn", fmt.Sprintf("stale running timer expired %s ago", time.Since(d.ActiveTimer.Deadline).Round(time.Minute)))
				} else {
					add("active_timer", "ok", "active timer is healthy")
				}
			} else {
				add("active_timer", "ok", "no stale active timer")
			}
			_ = st.Close()
		}
	}

	// 4. Telegram bot proxy & token diagnostics
	tok := strings.TrimSpace(os.Getenv("EDIARY_TG_TOKEN"))
	if tok == "" {
		tok = strings.TrimSpace(appCfg.Telegram.Token)
	}
	if appCfg.Telegram.ProxyURL != "" {
		u, err := url.Parse(appCfg.Telegram.ProxyURL)
		if err != nil {
			add("telegram_proxy", "fail", fmt.Sprintf("invalid proxy_url: %v", err))
		} else {
			switch strings.ToLower(u.Scheme) {
			case "http", "https", "socks5", "socks5h":
				add("telegram_proxy", "ok", fmt.Sprintf("proxy scheme %s supported", u.Scheme))
			default:
				add("telegram_proxy", "fail", fmt.Sprintf("unsupported proxy scheme %q", u.Scheme))
			}
		}
	}
	if tok == "" {
		add("telegram_token", "ok", "not configured (bot disabled)")
	} else {
		add("telegram_token", "ok", "token configured")
		if netCheck {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			client, cErr := bot.NewClient(appCfg.Telegram.APIBaseURL, tok, appCfg.Telegram.ProxyURL, 5)
			if cErr != nil {
				add("telegram_getme", "fail", cErr.Error())
			} else if me, gErr := client.GetMe(ctx); gErr != nil {
				add("telegram_getme", "fail", gErr.Error())
			} else {
				add("telegram_getme", "ok", fmt.Sprintf("connected as @%s", me.Username))
			}
		}
	}

	// 5. Web listen address security check
	webAddr := strings.TrimSpace(appCfg.Web.Addr)
	if webAddr == "" {
		webAddr = config.DefaultWebAddr
	}
	if host, _, ok := strings.Cut(webAddr, ":"); ok && host != "" && host != "127.0.0.1" && host != "localhost" && host != "::1" && host != "[::1]" {
		add("web_bind", "warn", fmt.Sprintf("web.addr=%s is non-loopback; use HTTPS reverse proxy or firewall", webAddr))
	} else {
		add("web_bind", "ok", fmt.Sprintf("web.addr=%s (loopback)", webAddr))
	}

	// 6. System clipboard & notifier utilities
	clipTool := detectBinary("pbcopy", "wl-copy", "xclip", "xsel", "powershell")
	if clipTool != "" {
		add("clipboard", "ok", clipTool)
	} else {
		add("clipboard", "warn", "no system clipboard helper found (pbcopy/wl-copy/xclip/xsel)")
	}
	notifTool := detectBinary("osascript", "notify-send", "powershell")
	if notifTool != "" {
		add("notifications", "ok", notifTool)
	} else {
		add("notifications", "warn", "no OS notification utility found (osascript/notify-send)")
	}

	if strings.EqualFold(strings.TrimSpace(format), "json") {
		raw, _ := json.Marshal(rep, jsontext.WithIndent("  "))
		fmt.Fprintln(stdout, string(raw))
	} else {
		fmt.Fprintf(stdout, "ediary v%s doctor (schema v%d)\n", rep.Version, rep.SchemaVersion)
		for _, c := range rep.Checks {
			icon := "✓"
			switch c.Status {
			case "warn":
				icon = "!"
			case "fail":
				icon = "✗"
			}
			fmt.Fprintf(stdout, "  %s %-18s %s\n", icon, c.Name, c.Message)
		}
	}
	if !rep.OK {
		return 1
	}
	return 0
}

func detectBinary(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}
