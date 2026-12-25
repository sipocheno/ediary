package providers

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var (
	reHeaderFlag = regexp.MustCompile(`(?i)(?:-H|--header)\s+(?:'([^']*)'|"([^"]*)")`)
	reCookieFlag = regexp.MustCompile(`(?i)(?:-b|--cookie)\s+(?:'([^']*)'|"([^"]*)")`)
	reUAFlag     = regexp.MustCompile(`(?i)(?:-A|--user-agent)\s+(?:'([^']*)'|"([^"]*)")`)
	reJWT        = regexp.MustCompile(`[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)
)

func firstCapture(m []string) string {
	if len(m) >= 2 && m[1] != "" {
		return m[1]
	}
	if len(m) >= 3 {
		return m[2]
	}
	return ""
}

// ParseAuthInput extracts X-JWT-Token, cookies, and User-Agent from a raw JWT token,
// Cookie header, or "Copy as cURL" command copied from browser DevTools.
func ParseAuthInput(raw string) (Session, error) {
	input := strings.TrimSpace(raw)
	if input == "" {
		return Session{}, fmt.Errorf("%w: empty input", ErrInvalidAuthInput)
	}
	// Collapse backslash line continuations from multi-line cURL snippets.
	normalized := strings.ReplaceAll(input, "\\\r\n", " ")
	normalized = strings.ReplaceAll(normalized, "\\\n", " ")
	normalized = strings.TrimSpace(normalized)

	var sess Session
	cookieMap := map[string]string{}

	mergeCookies := func(cookieHeader string) {
		for _, part := range strings.Split(cookieHeader, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			k, v, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			if k == "" {
				continue
			}
			cookieMap[k] = v
			if strings.EqualFold(k, "X-JWT-Token") && v != "" {
				sess.Token = v
			}
		}
	}

	// Parse cURL flags if present.
	if strings.Contains(strings.ToLower(normalized), "curl ") ||
		strings.Contains(normalized, "-H ") || strings.Contains(normalized, "--header") ||
		strings.Contains(normalized, "-b ") || strings.Contains(normalized, "--cookie") {
		for _, m := range reHeaderFlag.FindAllStringSubmatch(normalized, -1) {
			hdr := firstCapture(m)
			if hdr == "" {
				continue
			}
			name, val, ok := strings.Cut(hdr, ":")
			if !ok {
				continue
			}
			name = strings.TrimSpace(name)
			val = strings.TrimSpace(val)
			switch strings.ToLower(name) {
			case "x-jwt-token":
				if val != "" {
					sess.Token = val
				}
			case "authorization":
				low := strings.ToLower(val)
				if strings.HasPrefix(low, "bearer ") {
					sess.Token = strings.TrimSpace(val[7:])
				}
			case "cookie":
				mergeCookies(val)
			case "user-agent":
				sess.UserAgent = val
			}
		}
		for _, m := range reCookieFlag.FindAllStringSubmatch(normalized, -1) {
			if v := firstCapture(m); v != "" {
				mergeCookies(v)
			}
		}
		for _, m := range reUAFlag.FindAllStringSubmatch(normalized, -1) {
			if v := firstCapture(m); v != "" && sess.UserAgent == "" {
				sess.UserAgent = strings.TrimSpace(v)
			}
		}
	}

	// Handle direct Cookie header paste ("X-JWT-Token=...; foo=bar")
	lowNorm := strings.ToLower(normalized)
	if sess.Token == "" && strings.Contains(normalized, "=") &&
		!strings.HasPrefix(lowNorm, "curl ") &&
		!strings.HasPrefix(lowNorm, "authorization:") &&
		!strings.HasPrefix(lowNorm, "bearer ") {
		if strings.HasPrefix(lowNorm, "cookie:") {
			normalized = strings.TrimSpace(normalized[len("cookie:"):])
		}
		mergeCookies(normalized)
	}

	// Handle raw JWT paste or fallback JWT regex extraction.
	if sess.Token == "" {
		trimmed := strings.TrimPrefix(normalized, "Bearer ")
		trimmed = strings.TrimPrefix(trimmed, "bearer ")
		trimmed = strings.Trim(strings.TrimSpace(trimmed), `"'`)
		if m := reJWT.FindString(trimmed); m != "" {
			sess.Token = m
		}
	}

	if sess.Token == "" {
		return Session{}, fmt.Errorf("%w: expected X-JWT-Token or Copy as cURL from dnevnik2.petersburgedu.ru", ErrInvalidAuthInput)
	}

	if len(cookieMap) > 0 {
		// Ensure X-JWT-Token is present in cookie string (case-insensitive check).
		hasJWT := false
		for k := range cookieMap {
			if strings.EqualFold(k, "X-JWT-Token") {
				hasJWT = true
				break
			}
		}
		if !hasJWT {
			cookieMap["X-JWT-Token"] = sess.Token
		}
		parts := make([]string, 0, len(cookieMap))
		for k, v := range cookieMap {
			parts = append(parts, k+"="+v)
		}
		sess.Cookies = strings.Join(parts, "; ")
	}
	sess.ExpiresAt = ExtractJWTExpiry(sess.Token)
	return sess, nil
}

// ParseCookiesHeader parses a Cookie header string into []*http.Cookie.
func ParseCookiesHeader(header string) []*http.Cookie {
	if strings.TrimSpace(header) == "" {
		return nil
	}
	req := http.Request{Header: http.Header{"Cookie": []string{header}}}
	return req.Cookies()
}

// FormatCookies serializes []*http.Cookie into a single Cookie header string.
func FormatCookies(cookies []*http.Cookie) string {
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if c == nil || strings.TrimSpace(c.Name) == "" {
			continue
		}
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}
