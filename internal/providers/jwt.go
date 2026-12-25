package providers

import (
	"encoding/base64"
	"encoding/json/v2"
	"strings"
	"time"
)

// ExtractJWTExpiry decodes the unverified JWT payload to inspect its `exp` claim
// for proactive session expiry detection. Returns zero time if not a valid JWT or missing exp.
func ExtractJWTExpiry(token string) time.Time {
	tok := strings.TrimSpace(token)
	tok = strings.TrimPrefix(tok, "Bearer ")
	tok = strings.TrimPrefix(tok, "bearer ")
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		// Fallback for padded tokens.
		payload, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return time.Time{}
		}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp <= 0 {
		return time.Time{}
	}
	return time.Unix(claims.Exp, 0).UTC()
}

// IsJWTExpired reports whether token has a decodable `exp` claim that expires within skew of now.
// Tokens without a decodable `exp` claim return false (let the server decide).
func IsJWTExpired(token string, now time.Time, skew time.Duration) bool {
	exp := ExtractJWTExpiry(token)
	if exp.IsZero() {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	return !now.Add(skew).Before(exp)
}
