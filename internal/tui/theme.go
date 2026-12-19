package tui

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

// BuiltinThemes lists the 8 built-in color palettes in cycling order.
var BuiltinThemes = []string{
	"auto",
	"light",
	"dark",
	"gruvbox-dark",
	"catppuccin-latte",
	"catppuccin-mocha",
	"nord",
	"tokyo-night",
}

// CustomTheme describes a user-supplied theme loaded from ~/.config/ediary/themes.json.
type CustomTheme struct {
	Name        string    `json:"name"`
	Dark        bool      `json:"dark"`
	AccentBg    string    `json:"accent_bg,omitempty"`
	AccentFg    string    `json:"accent_fg,omitempty"`
	TabActiveBg string    `json:"tab_active_bg,omitempty"`
	TabInactBg  string    `json:"tab_inactive_bg,omitempty"`
	TabInactFg  string    `json:"tab_inactive_fg,omitempty"`
	HeaderFg    string    `json:"header_fg,omitempty"`
	Border      string    `json:"border,omitempty"`
	SelBg       string    `json:"sel_bg,omitempty"`
	SelFg       string    `json:"sel_fg,omitempty"`
	Text        string    `json:"text,omitempty"`
	Muted       string    `json:"muted,omitempty"`
	BadgeFg     string    `json:"badge_fg,omitempty"`
	PeriodBg    string    `json:"period_bg,omitempty"`
	PeriodFg    string    `json:"period_fg,omitempty"`
	FilterBg    string    `json:"filter_bg,omitempty"`
	FilterFg    string    `json:"filter_fg,omitempty"`
	Green       string    `json:"green,omitempty"`
	Blue        string    `json:"blue,omitempty"`
	Amber       string    `json:"amber,omitempty"`
	Red         string    `json:"red,omitempty"`
	SimBg       string    `json:"sim_bg,omitempty"`
	SimFg       string    `json:"sim_fg,omitempty"`
	Heat        [5]string `json:"heat,omitempty"`
}

type themePalette struct {
	isDark               bool
	cAccentBg, cAccentFg color.Color
	cTabActiveBg         color.Color
	cTabInactBg          color.Color
	cTabInactFg          color.Color
	cHeaderFg, cBorder   color.Color
	cSelBg, cSelFg       color.Color
	cText, cMuted        color.Color
	cBadgeFg             color.Color
	cQBg, cQFg           color.Color
	cFBg, cFFg           color.Color
	cGreen, cBlue        color.Color
	cAmber, cRed         color.Color
	cSimBg, cSimFg       color.Color
	cHeat                [5]color.Color
}

var (
	customThemesMu     sync.RWMutex
	customThemesLoaded bool
	customThemesList   []CustomTheme
)

func isValidHexColor(s string) bool {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return false
	}
	hex := s[1:]
	if len(hex) != 3 && len(hex) != 6 {
		return false
	}
	for i := range len(hex) {
		c := hex[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func customThemesFilePath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "ediary", "themes.json")
}

// ParseCustomThemesJSON parses custom theme definitions from JSON, skipping invalid entries.
func ParseCustomThemesJSON(raw []byte) []CustomTheme {
	var parsed []CustomTheme
	if err := json.Unmarshal(raw, &parsed); err != nil {
		// Also accept {"themes": [...]} wrapper.
		var wrapped struct {
			Themes []CustomTheme `json:"themes"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 != nil {
			return nil
		}
		parsed = wrapped.Themes
	}

	seen := make(map[string]struct{}, len(BuiltinThemes))
	for _, b := range BuiltinThemes {
		seen[b] = struct{}{}
	}
	valid := make([]CustomTheme, 0, len(parsed))
	for _, ct := range parsed {
		name := strings.TrimSpace(ct.Name)
		if name == "" {
			continue
		}
		if _, dup := seen[strings.ToLower(name)]; dup {
			continue
		}
		ct.Name = name
		seen[strings.ToLower(name)] = struct{}{}
		valid = append(valid, ct)
	}
	return valid
}

// SetCustomThemes overrides loaded custom themes (passing nil disables ~/.config/ediary/themes.json for tests).
func SetCustomThemes(themes []CustomTheme) {
	customThemesMu.Lock()
	customThemesLoaded = true
	customThemesList = slices.Clone(themes)
	customThemesMu.Unlock()
}

func ensureCustomThemesLoaded() []CustomTheme {
	customThemesMu.RLock()
	if customThemesLoaded {
		out := customThemesList
		customThemesMu.RUnlock()
		return out
	}
	customThemesMu.RUnlock()

	var loaded []CustomTheme
	if p := customThemesFilePath(); p != "" {
		if raw, err := os.ReadFile(p); err == nil {
			loaded = ParseCustomThemesJSON(raw)
		}
	}

	customThemesMu.Lock()
	if !customThemesLoaded {
		customThemesList = loaded
		customThemesLoaded = true
	}
	out := customThemesList
	customThemesMu.Unlock()
	return out
}

// AllThemeNames returns the 8 built-in themes followed by any valid custom themes from themes.json.
func AllThemeNames() []string {
	custom := ensureCustomThemesLoaded()
	out := make([]string, 0, len(BuiltinThemes)+len(custom))
	out = append(out, BuiltinThemes...)
	for _, ct := range custom {
		out = append(out, ct.Name)
	}
	return out
}

// Theme bundles all Lip Gloss v2 styles for a single color scheme.
type Theme struct {
	Name   string
	IsDark bool
	SelBg  color.Color
	SelFg  color.Color
	Border color.Color

	AppTitle     lipgloss.Style
	Badge        lipgloss.Style
	QuarterBadge lipgloss.Style
	FilterBadge  lipgloss.Style
	TabActive    lipgloss.Style
	TabInactive  lipgloss.Style
	TableHeader  lipgloss.Style
	RowSelected  lipgloss.Style
	RowNormal    lipgloss.Style
	Muted        lipgloss.Style
	Modal        lipgloss.Style
	Box          lipgloss.Style
	SectionTitle lipgloss.Style
	StatusOK     lipgloss.Style
	StatusErr    lipgloss.Style
	Urgent       lipgloss.Style
	Soon         lipgloss.Style
	Help         lipgloss.Style
	Grade5       lipgloss.Style
	Grade4       lipgloss.Style
	Grade3       lipgloss.Style
	Grade2       lipgloss.Style
	HeatLevels   [5]lipgloss.Style
	SimBadge     lipgloss.Style
	ContainerPad lipgloss.Style
}

func builtinPalette(name string, terminalDark bool) (string, themePalette, bool) {
	switch name {
	case "light":
		// Warm high-contrast Gruvbox Light palette.
		return "light", themePalette{
			isDark:       false,
			cAccentBg:    lipgloss.Color("#AF3A03"),
			cAccentFg:    lipgloss.Color("#FBF1C7"),
			cTabActiveBg: lipgloss.Color("#427B58"),
			cTabInactBg:  lipgloss.Color("#EBDBB2"),
			cTabInactFg:  lipgloss.Color("#504945"),
			cHeaderFg:    lipgloss.Color("#076678"),
			cBorder:      lipgloss.Color("#BDAE93"),
			cSelBg:       lipgloss.Color("#D5C4A1"),
			cSelFg:       lipgloss.Color("#282828"),
			cText:        lipgloss.Color("#3C3836"),
			cMuted:       lipgloss.Color("#7C6F64"),
			cBadgeFg:     lipgloss.Color("#B57614"),
			cQBg:         lipgloss.Color("#D5C4A1"),
			cQFg:         lipgloss.Color("#076678"),
			cFBg:         lipgloss.Color("#DCE8D5"),
			cFFg:         lipgloss.Color("#427B58"),
			cGreen:       lipgloss.Color("#79740E"),
			cBlue:        lipgloss.Color("#076678"),
			cAmber:       lipgloss.Color("#B57614"),
			cRed:         lipgloss.Color("#9D0006"),
			cSimBg:       lipgloss.Color("#F2E5BC"),
			cSimFg:       lipgloss.Color("#8F3F71"),
			cHeat: [5]color.Color{
				lipgloss.Color("#DDD5C0"),
				lipgloss.Color("#A9D18E"),
				lipgloss.Color("#68B25B"),
				lipgloss.Color("#3D8B40"),
				lipgloss.Color("#1E5631"),
			},
		}, true

	case "dark":
		return "dark", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#6D28D9"),
			cAccentFg:    lipgloss.Color("#FFFFFF"),
			cTabActiveBg: lipgloss.Color("#4F46E5"),
			cTabInactBg:  lipgloss.Color("#27272A"),
			cTabInactFg:  lipgloss.Color("#A1A1AA"),
			cHeaderFg:    lipgloss.Color("#C4B5FD"),
			cBorder:      lipgloss.Color("#3F3F46"),
			cSelBg:       lipgloss.Color("#312E81"),
			cSelFg:       lipgloss.Color("#FFFFFF"),
			cText:        lipgloss.Color("#E4E4E7"),
			cMuted:       lipgloss.Color("#71717A"),
			cBadgeFg:     lipgloss.Color("#FDE68A"),
			cQBg:         lipgloss.Color("#1E3A8A"),
			cQFg:         lipgloss.Color("#93C5FD"),
			cFBg:         lipgloss.Color("#064E3B"),
			cFFg:         lipgloss.Color("#6EE7B7"),
			cGreen:       lipgloss.Color("#34D399"),
			cBlue:        lipgloss.Color("#38BDF8"),
			cAmber:       lipgloss.Color("#FBBF24"),
			cRed:         lipgloss.Color("#F87171"),
			cSimBg:       lipgloss.Color("#4C1D95"),
			cSimFg:       lipgloss.Color("#DDD6FE"),
			cHeat: [5]color.Color{
				lipgloss.Color("#27272A"),
				lipgloss.Color("#0E4429"),
				lipgloss.Color("#006D32"),
				lipgloss.Color("#26A641"),
				lipgloss.Color("#39D353"),
			},
		}, true

	case "gruvbox-dark":
		return "gruvbox-dark", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#D65D0E"),
			cAccentFg:    lipgloss.Color("#FBF1C7"),
			cTabActiveBg: lipgloss.Color("#689D6A"),
			cTabInactBg:  lipgloss.Color("#3C3836"),
			cTabInactFg:  lipgloss.Color("#BDAE93"),
			cHeaderFg:    lipgloss.Color("#FABD2F"),
			cBorder:      lipgloss.Color("#504945"),
			cSelBg:       lipgloss.Color("#504945"),
			cSelFg:       lipgloss.Color("#FBF1C7"),
			cText:        lipgloss.Color("#EBDBB2"),
			cMuted:       lipgloss.Color("#928374"),
			cBadgeFg:     lipgloss.Color("#FABD2F"),
			cQBg:         lipgloss.Color("#458588"),
			cQFg:         lipgloss.Color("#FBF1C7"),
			cFBg:         lipgloss.Color("#3C3836"),
			cFFg:         lipgloss.Color("#B8BB26"),
			cGreen:       lipgloss.Color("#B8BB26"),
			cBlue:        lipgloss.Color("#83A598"),
			cAmber:       lipgloss.Color("#FABD2F"),
			cRed:         lipgloss.Color("#FB4934"),
			cSimBg:       lipgloss.Color("#B16286"),
			cSimFg:       lipgloss.Color("#FBF1C7"),
			cHeat: [5]color.Color{
				lipgloss.Color("#3C3836"),
				lipgloss.Color("#4E5E24"),
				lipgloss.Color("#79740E"),
				lipgloss.Color("#98971A"),
				lipgloss.Color("#B8BB26"),
			},
		}, true

	case "catppuccin-latte":
		return "catppuccin-latte", themePalette{
			isDark:       false,
			cAccentBg:    lipgloss.Color("#8839EF"),
			cAccentFg:    lipgloss.Color("#EFF1F5"),
			cTabActiveBg: lipgloss.Color("#1E66F5"),
			cTabInactBg:  lipgloss.Color("#DCE0E8"),
			cTabInactFg:  lipgloss.Color("#5C5F77"),
			cHeaderFg:    lipgloss.Color("#7287FD"),
			cBorder:      lipgloss.Color("#BCC0CC"),
			cSelBg:       lipgloss.Color("#CCD0DA"),
			cSelFg:       lipgloss.Color("#4C4F69"),
			cText:        lipgloss.Color("#4C4F69"),
			cMuted:       lipgloss.Color("#6C6F85"),
			cBadgeFg:     lipgloss.Color("#DF8E1D"),
			cQBg:         lipgloss.Color("#DCE0E8"),
			cQFg:         lipgloss.Color("#1E66F5"),
			cFBg:         lipgloss.Color("#D5EFE0"),
			cFFg:         lipgloss.Color("#40A02B"),
			cGreen:       lipgloss.Color("#40A02B"),
			cBlue:        lipgloss.Color("#1E66F5"),
			cAmber:       lipgloss.Color("#DF8E1D"),
			cRed:         lipgloss.Color("#D20F39"),
			cSimBg:       lipgloss.Color("#E6DCF8"),
			cSimFg:       lipgloss.Color("#8839EF"),
			cHeat: [5]color.Color{
				lipgloss.Color("#DCE0E8"),
				lipgloss.Color("#A6D189"),
				lipgloss.Color("#72C267"),
				lipgloss.Color("#40A02B"),
				lipgloss.Color("#266D1A"),
			},
		}, true

	case "catppuccin-mocha":
		return "catppuccin-mocha", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#CBA6F7"),
			cAccentFg:    lipgloss.Color("#1E1E2E"),
			cTabActiveBg: lipgloss.Color("#89B4FA"),
			cTabInactBg:  lipgloss.Color("#313244"),
			cTabInactFg:  lipgloss.Color("#A6ADC8"),
			cHeaderFg:    lipgloss.Color("#CBA6F7"),
			cBorder:      lipgloss.Color("#45475A"),
			cSelBg:       lipgloss.Color("#45475A"),
			cSelFg:       lipgloss.Color("#CDD6F4"),
			cText:        lipgloss.Color("#CDD6F4"),
			cMuted:       lipgloss.Color("#7F849C"),
			cBadgeFg:     lipgloss.Color("#F9E2AF"),
			cQBg:         lipgloss.Color("#313244"),
			cQFg:         lipgloss.Color("#89B4FA"),
			cFBg:         lipgloss.Color("#1E3A2F"),
			cFFg:         lipgloss.Color("#A6E3A1"),
			cGreen:       lipgloss.Color("#A6E3A1"),
			cBlue:        lipgloss.Color("#89B4FA"),
			cAmber:       lipgloss.Color("#F9E2AF"),
			cRed:         lipgloss.Color("#F38BA8"),
			cSimBg:       lipgloss.Color("#45335E"),
			cSimFg:       lipgloss.Color("#CBA6F7"),
			cHeat: [5]color.Color{
				lipgloss.Color("#313244"),
				lipgloss.Color("#2B4C3B"),
				lipgloss.Color("#407958"),
				lipgloss.Color("#6BB082"),
				lipgloss.Color("#A6E3A1"),
			},
		}, true

	case "nord":
		return "nord", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#5E81AC"),
			cAccentFg:    lipgloss.Color("#ECEFF4"),
			cTabActiveBg: lipgloss.Color("#81A1C1"),
			cTabInactBg:  lipgloss.Color("#3B4252"),
			cTabInactFg:  lipgloss.Color("#D8DEE9"),
			cHeaderFg:    lipgloss.Color("#88C0D0"),
			cBorder:      lipgloss.Color("#4C566A"),
			cSelBg:       lipgloss.Color("#434C5E"),
			cSelFg:       lipgloss.Color("#ECEFF4"),
			cText:        lipgloss.Color("#E5E9F0"),
			cMuted:       lipgloss.Color("#81A1C1"),
			cBadgeFg:     lipgloss.Color("#EBCB8B"),
			cQBg:         lipgloss.Color("#3B4252"),
			cQFg:         lipgloss.Color("#88C0D0"),
			cFBg:         lipgloss.Color("#2E4440"),
			cFFg:         lipgloss.Color("#A3BE8C"),
			cGreen:       lipgloss.Color("#A3BE8C"),
			cBlue:        lipgloss.Color("#88C0D0"),
			cAmber:       lipgloss.Color("#EBCB8B"),
			cRed:         lipgloss.Color("#BF616A"),
			cSimBg:       lipgloss.Color("#4C3F56"),
			cSimFg:       lipgloss.Color("#B48EAD"),
			cHeat: [5]color.Color{
				lipgloss.Color("#3B4252"),
				lipgloss.Color("#425849"),
				lipgloss.Color("#5E7D5E"),
				lipgloss.Color("#819E74"),
				lipgloss.Color("#A3BE8C"),
			},
		}, true

	case "tokyo-night":
		return "tokyo-night", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#7AA2F7"),
			cAccentFg:    lipgloss.Color("#1A1B26"),
			cTabActiveBg: lipgloss.Color("#BB9AF7"),
			cTabInactBg:  lipgloss.Color("#24283B"),
			cTabInactFg:  lipgloss.Color("#9AA5CE"),
			cHeaderFg:    lipgloss.Color("#7DCFFF"),
			cBorder:      lipgloss.Color("#414868"),
			cSelBg:       lipgloss.Color("#33467C"),
			cSelFg:       lipgloss.Color("#C0CAF5"),
			cText:        lipgloss.Color("#C0CAF5"),
			cMuted:       lipgloss.Color("#565F89"),
			cBadgeFg:     lipgloss.Color("#E0AF68"),
			cQBg:         lipgloss.Color("#24283B"),
			cQFg:         lipgloss.Color("#7AA2F7"),
			cFBg:         lipgloss.Color("#1F3A36"),
			cFFg:         lipgloss.Color("#9ECE6A"),
			cGreen:       lipgloss.Color("#9ECE6A"),
			cBlue:        lipgloss.Color("#7AA2F7"),
			cAmber:       lipgloss.Color("#E0AF68"),
			cRed:         lipgloss.Color("#F7768E"),
			cSimBg:       lipgloss.Color("#3B2C5C"),
			cSimFg:       lipgloss.Color("#BB9AF7"),
			cHeat: [5]color.Color{
				lipgloss.Color("#24283B"),
				lipgloss.Color("#264431"),
				lipgloss.Color("#426E3E"),
				lipgloss.Color("#6E9E53"),
				lipgloss.Color("#9ECE6A"),
			},
		}, true

	case "auto":
		ld := lipgloss.LightDark(terminalDark)
		return "auto", themePalette{
			isDark:       terminalDark,
			cAccentBg:    ld(lipgloss.Color("#5B21B6"), lipgloss.Color("#6D28D9")),
			cAccentFg:    lipgloss.Color("#FFFFFF"),
			cTabActiveBg: ld(lipgloss.Color("#4338CA"), lipgloss.Color("#4F46E5")),
			cTabInactBg:  ld(lipgloss.Color("#E5E7EB"), lipgloss.Color("#27272A")),
			cTabInactFg:  ld(lipgloss.Color("#4B5563"), lipgloss.Color("#A1A1AA")),
			cHeaderFg:    ld(lipgloss.Color("#4338CA"), lipgloss.Color("#C4B5FD")),
			cBorder:      ld(lipgloss.Color("#D1D5DB"), lipgloss.Color("#3F3F46")),
			cSelBg:       ld(lipgloss.Color("#E0E7FF"), lipgloss.Color("#312E81")),
			cSelFg:       ld(lipgloss.Color("#111827"), lipgloss.Color("#FFFFFF")),
			cText:        ld(lipgloss.Color("#1F2937"), lipgloss.Color("#E4E4E7")),
			cMuted:       ld(lipgloss.Color("#6B7280"), lipgloss.Color("#71717A")),
			cBadgeFg:     ld(lipgloss.Color("#92400E"), lipgloss.Color("#FDE68A")),
			cQBg:         ld(lipgloss.Color("#DBEAFE"), lipgloss.Color("#1E3A8A")),
			cQFg:         ld(lipgloss.Color("#1E40AF"), lipgloss.Color("#93C5FD")),
			cFBg:         ld(lipgloss.Color("#D1FAE5"), lipgloss.Color("#064E3B")),
			cFFg:         ld(lipgloss.Color("#065F46"), lipgloss.Color("#6EE7B7")),
			cGreen:       ld(lipgloss.Color("#059669"), lipgloss.Color("#34D399")),
			cBlue:        ld(lipgloss.Color("#0284C7"), lipgloss.Color("#38BDF8")),
			cAmber:       ld(lipgloss.Color("#D97706"), lipgloss.Color("#FBBF24")),
			cRed:         ld(lipgloss.Color("#DC2626"), lipgloss.Color("#F87171")),
			cSimBg:       ld(lipgloss.Color("#EDE9FE"), lipgloss.Color("#4C1D95")),
			cSimFg:       ld(lipgloss.Color("#5B21B6"), lipgloss.Color("#DDD6FE")),
			cHeat: [5]color.Color{
				ld(lipgloss.Color("#E5E7EB"), lipgloss.Color("#27272A")),
				ld(lipgloss.Color("#9BE9A8"), lipgloss.Color("#0E4429")),
				ld(lipgloss.Color("#40C463"), lipgloss.Color("#006D32")),
				ld(lipgloss.Color("#30A14E"), lipgloss.Color("#26A641")),
				ld(lipgloss.Color("#216E39"), lipgloss.Color("#39D353")),
			},
		}, true
	}
	return "", themePalette{}, false
}

func applyCustomOverrides(base themePalette, ct CustomTheme) themePalette {
	setColor := func(dst *color.Color, raw string) {
		if isValidHexColor(raw) {
			*dst = lipgloss.Color(strings.TrimSpace(raw))
		}
	}
	base.isDark = ct.Dark
	setColor(&base.cAccentBg, ct.AccentBg)
	setColor(&base.cAccentFg, ct.AccentFg)
	setColor(&base.cTabActiveBg, ct.TabActiveBg)
	setColor(&base.cTabInactBg, ct.TabInactBg)
	setColor(&base.cTabInactFg, ct.TabInactFg)
	setColor(&base.cHeaderFg, ct.HeaderFg)
	setColor(&base.cBorder, ct.Border)
	setColor(&base.cSelBg, ct.SelBg)
	setColor(&base.cSelFg, ct.SelFg)
	setColor(&base.cText, ct.Text)
	setColor(&base.cMuted, ct.Muted)
	setColor(&base.cBadgeFg, ct.BadgeFg)
	setColor(&base.cQBg, ct.PeriodBg)
	setColor(&base.cQFg, ct.PeriodFg)
	setColor(&base.cFBg, ct.FilterBg)
	setColor(&base.cFFg, ct.FilterFg)
	setColor(&base.cGreen, ct.Green)
	setColor(&base.cBlue, ct.Blue)
	setColor(&base.cAmber, ct.Amber)
	setColor(&base.cRed, ct.Red)
	setColor(&base.cSimBg, ct.SimBg)
	setColor(&base.cSimFg, ct.SimFg)
	for i := range 5 {
		setColor(&base.cHeat[i], ct.Heat[i])
	}
	return base
}

// NewTheme builds a Theme for any of the 8 built-in palettes or a custom theme from themes.json.
func NewTheme(name string, terminalDark bool) Theme {
	resolvedName, pal, ok := builtinPalette(strings.TrimSpace(name), terminalDark)
	if !ok {
		for _, ct := range ensureCustomThemesLoaded() {
			if strings.EqualFold(ct.Name, strings.TrimSpace(name)) {
				baseKind := "light"
				if ct.Dark {
					baseKind = "dark"
				}
				_, basePal, _ := builtinPalette(baseKind, ct.Dark)
				resolvedName = ct.Name
				pal = applyCustomOverrides(basePal, ct)
				ok = true
				break
			}
		}
	}
	if !ok {
		resolvedName, pal, _ = builtinPalette("auto", terminalDark)
	}

	var heatStyles [5]lipgloss.Style
	for i := range heatStyles {
		heatStyles[i] = lipgloss.NewStyle().Foreground(pal.cHeat[i])
	}

	return Theme{
		Name:         resolvedName,
		IsDark:       pal.isDark,
		SelBg:        pal.cSelBg,
		SelFg:        pal.cSelFg,
		Border:       pal.cBorder,
		AppTitle:     lipgloss.NewStyle().Bold(true).Foreground(pal.cAccentFg).Background(pal.cAccentBg).Padding(0, 2),
		Badge:        lipgloss.NewStyle().Bold(true).Foreground(pal.cBadgeFg).Padding(0, 1),
		QuarterBadge: lipgloss.NewStyle().Bold(true).Foreground(pal.cQFg).Background(pal.cQBg).Padding(0, 1),
		FilterBadge:  lipgloss.NewStyle().Bold(true).Foreground(pal.cFFg).Background(pal.cFBg).Padding(0, 1),
		TabActive:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(pal.cTabActiveBg).Padding(0, 1),
		TabInactive:  lipgloss.NewStyle().Foreground(pal.cTabInactFg).Background(pal.cTabInactBg).Padding(0, 1),
		TableHeader:  lipgloss.NewStyle().Bold(true).Foreground(pal.cHeaderFg).BorderBottom(true).BorderStyle(lipgloss.NormalBorder()).BorderForeground(pal.cBorder),
		RowSelected:  lipgloss.NewStyle().Bold(true).Background(pal.cSelBg).Foreground(pal.cSelFg),
		RowNormal:    lipgloss.NewStyle().Foreground(pal.cText),
		Muted:        lipgloss.NewStyle().Foreground(pal.cMuted),
		Modal:        lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(pal.cHeaderFg).Padding(1, 2),
		Box:          lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(pal.cBorder).Padding(1, 2),
		SectionTitle: lipgloss.NewStyle().Bold(true).Foreground(pal.cHeaderFg),
		StatusOK:     lipgloss.NewStyle().Bold(true).Foreground(pal.cGreen),
		StatusErr:    lipgloss.NewStyle().Bold(true).Foreground(pal.cRed),
		Urgent:       lipgloss.NewStyle().Bold(true).Foreground(pal.cRed),
		Soon:         lipgloss.NewStyle().Bold(true).Foreground(pal.cAmber),
		Help:         lipgloss.NewStyle().Foreground(pal.cMuted).MarginTop(1),
		Grade5:       lipgloss.NewStyle().Bold(true).Foreground(pal.cGreen),
		Grade4:       lipgloss.NewStyle().Bold(true).Foreground(pal.cBlue),
		Grade3:       lipgloss.NewStyle().Bold(true).Foreground(pal.cAmber),
		Grade2:       lipgloss.NewStyle().Bold(true).Foreground(pal.cRed),
		HeatLevels:   heatStyles,
		SimBadge:     lipgloss.NewStyle().Bold(true).Foreground(pal.cSimFg).Background(pal.cSimBg).Padding(0, 1),
		ContainerPad: lipgloss.NewStyle().Padding(1, 2),
	}
}

// HeatmapStyle returns the color style for a study heatmap intensity level (0..4).
func (t Theme) HeatmapStyle(level int) lipgloss.Style {
	return t.HeatLevels[max(0, min(4, level))]
}

// Cell builds a table cell style while preserving a continuous selection background across ANSI resets.
func (t Theme) Cell(width int, selected bool, accent *lipgloss.Style) lipgloss.Style {
	var st lipgloss.Style
	switch {
	case accent != nil:
		st = *accent
	case selected:
		st = t.RowSelected
	default:
		st = t.RowNormal
	}
	st = st.Width(width)
	if selected {
		st = st.Background(t.SelBg).Bold(true)
	}
	return st
}

// TierStyle maps semantic tier (0=fail, 1=pass, 2=good, 3=excellent) to its color style.
func (t Theme) TierStyle(tier int) lipgloss.Style {
	switch {
	case tier >= 3:
		return t.Grade5
	case tier == 2:
		return t.Grade4
	case tier == 1:
		return t.Grade3
	default:
		return t.Grade2
	}
}

// GradeStyle maps a discrete mark value on cfg.GradingScale to its semantic color style.
func (t Theme) GradeStyle(val int, cfg domain.Settings) lipgloss.Style {
	return t.TierStyle(domain.ScaleTierForValue(val, cfg))
}

// DeadlineStyle returns a localized due-date label and urgency style for a homework item.
func (t Theme) DeadlineStyle(dueStr string, done bool, now time.Time, tr i18n.Catalog) (string, lipgloss.Style) {
	if done {
		return dueStr, t.Muted
	}
	days, ok := domain.DaysUntilDue(dueStr, now)
	label := tr.FormatDeadline(dueStr, days, ok)
	if !ok {
		return label, t.RowNormal
	}
	switch {
	case days <= 0:
		return label, t.Urgent
	case days == 1:
		return label, t.Soon
	default:
		return label, t.RowNormal
	}
}

// ExamCountdownStyle returns a localized countdown string and urgency style for an exam.
func (t Theme) ExamCountdownStyle(dateStr string, prepared bool, now time.Time, tr i18n.Catalog) (string, lipgloss.Style) {
	days, ok := domain.DaysUntilDue(dateStr, now)
	label := tr.FormatCountdown(dateStr, days, ok)
	if !ok {
		return label, t.RowNormal
	}
	if days < 0 {
		return label, t.Muted
	}
	if prepared {
		return label, t.StatusOK
	}
	switch {
	case days <= 2:
		return label, t.Urgent
	case days <= 7:
		return label, t.Soon
	default:
		return label, t.Grade4
	}
}

// Sparkline renders a compact Unicode bar chart normalized for any grading scale.
func Sparkline(values []int, scale string) string {
	if len(values) == 0 {
		return "—"
	}
	bars := [5]rune{'▁', '▂', '▄', '▆', '█'}
	var b strings.Builder
	for _, v := range values {
		b.WriteRune(bars[domain.ScaleSparkLevel(v, scale)])
	}
	return b.String()
}
