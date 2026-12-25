package providers

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strings"
)

var (
	rePhone   = regexp.MustCompile(`\+?\d[\d\s\-()]{8,}\d`)
	reEmail   = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reAnonJWT = regexp.MustCompile(`eyJ[A-Za-z0-9_\-]{8,}\.eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]{8,}`)
)

var piiKeys = []string{
	"surname", "firstname", "middlename", "last_name", "first_name", "middle_name",
	"patronymic", "full_name", "display_name", "fio", "teacher", "student", "parent",
	"person", "child", "user", "username", "school", "institution", "organization",
	"short_name", "phone", "email", "address", "snils", "passport", "birth",
	"inn", "oms", "policy", "account", "esia", "jwt", "session", "auth",
	"token", "cookie", "authorization", "password", "secret", "login",
	"estimate_comment", "remark", "remark_text", "comment",
}

func isPIIKey(k string) bool {
	lk := strings.ToLower(k)
	for _, p := range piiKeys {
		if strings.Contains(lk, p) {
			return true
		}
	}
	return false
}

// ScrubJSONAnonymized recursively strips personal data (names, schools, phones, emails, tokens, comments)
// while preserving JSON structure, grade values, weights, period names, and estimate types.
func ScrubJSONAnonymized(raw jsontext.Value) any {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return map[string]string{"error": "invalid json"}
	}
	return scrubAny(v, "", false)
}

func scrubAny(v any, key string, inPII bool) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			lk := strings.ToLower(k)
			pii := isPIIKey(lk) || (inPII && (lk == "name" || lk == "title" || lk == "label"))
			if pii {
				switch val.(type) {
				case map[string]any, []any:
					out[k] = scrubAny(val, k, true)
				case nil:
					out[k] = nil
				default:
					out[k] = "[REDACTED]"
				}
				continue
			}
			out[k] = scrubAny(val, k, inPII)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = scrubAny(item, key, inPII)
		}
		return out
	case string:
		s := reAnonJWT.ReplaceAllString(x, "[TOKEN]")
		s = reEmail.ReplaceAllString(s, "[EMAIL]")
		s = rePhone.ReplaceAllString(s, "[PHONE]")
		if inPII {
			return "[REDACTED]"
		}
		return s
	default:
		return v
	}
}
