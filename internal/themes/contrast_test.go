package themes

import (
	_ "embed"
	"encoding/json/v2"
	"math"
	"strconv"
	"strings"
	"testing"
)

//go:embed themes.json
var themesJSON []byte

type themeSpec struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	IsDark bool              `json:"isDark"`
	Vars   map[string]string `json:"vars"`
}

func parseHexRGB(hex string) (r, g, b float64, ok bool) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	rv, err1 := strconv.ParseUint(s[0:2], 16, 8)
	gv, err2 := strconv.ParseUint(s[2:4], 16, 8)
	bv, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return float64(rv) / 255, float64(gv) / 255, float64(bv) / 255, true
}

func relativeLuminance(hex string) (float64, bool) {
	r, g, b, ok := parseHexRGB(hex)
	if !ok {
		return 0, false
	}
	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b), true
}

func contrastRatio(fgHex, bgHex string) (float64, bool) {
	l1, ok1 := relativeLuminance(fgHex)
	l2, ok2 := relativeLuminance(bgHex)
	if !ok1 || !ok2 {
		return 0, false
	}
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05), true
}

func TestAllThemesWCAGContrast(t *testing.T) {
	var list []themeSpec
	if err := json.Unmarshal(themesJSON, &list); err != nil {
		t.Fatalf("unmarshal themes.json: %v", err)
	}
	if len(list) != 18 {
		t.Fatalf("expected 18 built-in themes, got %d", len(list))
	}
	pairs := [][2]string{
		{"--text", "--bg"},
		{"--text", "--surface"},
		{"--text", "--surface-2"},
		{"--text", "--sidebar-bg"},
		{"--muted", "--bg"},
		{"--muted", "--surface"},
		{"--accent-text", "--accent"},
		{"--ok", "--ok-soft"},
		{"--warn", "--warn-soft"},
		{"--danger", "--danger-soft"},
	}
	for _, th := range list {
		for _, pair := range pairs {
			fg := th.Vars[pair[0]]
			bg := th.Vars[pair[1]]
			ratio, ok := contrastRatio(fg, bg)
			if !ok {
				t.Errorf("theme %s: invalid hex color for %s=%q or %s=%q", th.ID, pair[0], fg, pair[1], bg)
				continue
			}
			if ratio < 4.5 {
				t.Errorf("theme %s (%s): WCAG AA fail for %s (%s) on %s (%s): ratio=%.2f < 4.50",
					th.ID, th.Name, pair[0], fg, pair[1], bg, ratio)
			}
		}
	}
}
