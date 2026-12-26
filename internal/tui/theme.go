package tui

import (
	"encoding/json/v2"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/themes"
)

// BuiltinThemes lists "auto" plus all 18 declarative palettes shared with Web UI.
var BuiltinThemes = themes.IDs()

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
	cPeriodBg, cPeriodFg color.Color
	cFilterBg, cFilterFg color.Color
	cGreen, cBlue        color.Color
	cAmber, cRed         color.Color
	cSimBg, cSimFg       color.Color
	cHeat                [5]color.Color
}

// ThemeRegistry holds built-in and custom themes without package-global mutable state.
type ThemeRegistry struct {
	custom []CustomTheme
}

func NewThemeRegistry() *ThemeRegistry {
	p := customThemesFilePath()
	if p == "" {
		return &ThemeRegistry{}
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return &ThemeRegistry{}
	}
	return &ThemeRegistry{custom: ParseCustomThemesJSON(raw)}
}

func NewEmptyThemeRegistry() *ThemeRegistry {
	return &ThemeRegistry{}
}

func NewThemeRegistryWith(custom []CustomTheme) *ThemeRegistry {
	return &ThemeRegistry{custom: slices.Clone(custom)}
}

func (r *ThemeRegistry) Names() []string {
	out := make([]string, 0, len(BuiltinThemes)+4)
	out = append(out, BuiltinThemes...)
	if r != nil {
		for _, ct := range r.custom {
			out = append(out, ct.Name)
		}
	}
	return out
}

func (r *ThemeRegistry) findCustom(name string) (CustomTheme, bool) {
	if r == nil {
		return CustomTheme{}, false
	}
	trimmed := strings.TrimSpace(name)
	for _, ct := range r.custom {
		if strings.EqualFold(ct.Name, trimmed) {
			return ct, true
		}
	}
	return CustomTheme{}, false
}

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

func ParseCustomThemesJSON(raw []byte) []CustomTheme {
	var parsed []CustomTheme
	if err := json.Unmarshal(raw, &parsed); err != nil {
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
	return slices.Clone(valid)
}

// Theme bundles all Lip Gloss v2 styles for a single color scheme.
type Theme struct {
	Name   string
	IsDark bool
	SelBg  color.Color

	AppTitle     lipgloss.Style
	Badge        lipgloss.Style
	PeriodBadge  lipgloss.Style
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
	TierStyles   [4]lipgloss.Style // 0=fail, 1=pass, 2=good, 3=excellent
	HeatLevels   [5]lipgloss.Style
	SimBadge     lipgloss.Style
	ContainerPad lipgloss.Style
}

func builtinPalette(name string, terminalDark bool) (string, themePalette, bool) {
	switch name {
	case "light":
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
			cPeriodBg:    lipgloss.Color("#D5C4A1"),
			cPeriodFg:    lipgloss.Color("#076678"),
			cFilterBg:    lipgloss.Color("#DCE8D5"),
			cFilterFg:    lipgloss.Color("#427B58"),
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
			cAccentBg:    lipgloss.Color("#6AB596"),
			cAccentFg:    lipgloss.Color("#13201B"),
			cTabActiveBg: lipgloss.Color("#4B846D"),
			cTabInactBg:  lipgloss.Color("#262C2A"),
			cTabInactFg:  lipgloss.Color("#96A39C"),
			cHeaderFg:    lipgloss.Color("#8FC6AE"),
			cBorder:      lipgloss.Color("#3F4844"),
			cSelBg:       lipgloss.Color("#2D423A"),
			cSelFg:       lipgloss.Color("#D9DFD9"),
			cText:        lipgloss.Color("#D9DFD9"),
			cMuted:       lipgloss.Color("#88968F"),
			cBadgeFg:     lipgloss.Color("#D9A86C"),
			cPeriodBg:    lipgloss.Color("#253730"),
			cPeriodFg:    lipgloss.Color("#96CBB4"),
			cFilterBg:    lipgloss.Color("#2A4138"),
			cFilterFg:    lipgloss.Color("#B4DDCF"),
			cGreen:       lipgloss.Color("#7EC48F"),
			cBlue:        lipgloss.Color("#79B0B4"),
			cAmber:       lipgloss.Color("#D9A86C"),
			cRed:         lipgloss.Color("#D97C82"),
			cSimBg:       lipgloss.Color("#323F3B"),
			cSimFg:       lipgloss.Color("#A8D2C0"),
			cHeat: [5]color.Color{
				lipgloss.Color("#2E3533"),
				lipgloss.Color("#2E4D40"),
				lipgloss.Color("#3E6E5B"),
				lipgloss.Color("#529278"),
				lipgloss.Color("#6AB596"),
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
			cPeriodBg:    lipgloss.Color("#458588"),
			cPeriodFg:    lipgloss.Color("#FBF1C7"),
			cFilterBg:    lipgloss.Color("#3C3836"),
			cFilterFg:    lipgloss.Color("#B8BB26"),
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

	case "gruvbox-light":
		return "gruvbox-light", themePalette{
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
			cMuted:       lipgloss.Color("#665C54"),
			cBadgeFg:     lipgloss.Color("#9C5D00"),
			cPeriodBg:    lipgloss.Color("#D5C4A1"),
			cPeriodFg:    lipgloss.Color("#076678"),
			cFilterBg:    lipgloss.Color("#DCE8D5"),
			cFilterFg:    lipgloss.Color("#427B58"),
			cGreen:       lipgloss.Color("#427B58"),
			cBlue:        lipgloss.Color("#076678"),
			cAmber:       lipgloss.Color("#9C5D00"),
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

	case "catppuccin-latte":
		return "catppuccin-latte", themePalette{
			isDark:       false,
			cAccentBg:    lipgloss.Color("#8839EF"),
			cAccentFg:    lipgloss.Color("#EFF1F5"),
			cTabActiveBg: lipgloss.Color("#1E66F5"),
			cTabInactBg:  lipgloss.Color("#DCE0E8"),
			cTabInactFg:  lipgloss.Color("#5C5F77"),
			cHeaderFg:    lipgloss.Color("#4B5FD6"),
			cBorder:      lipgloss.Color("#BCC0CC"),
			cSelBg:       lipgloss.Color("#CCD0DA"),
			cSelFg:       lipgloss.Color("#4C4F69"),
			cText:        lipgloss.Color("#4C4F69"),
			cMuted:       lipgloss.Color("#6C6F85"),
			cBadgeFg:     lipgloss.Color("#9C5D00"),
			cPeriodBg:    lipgloss.Color("#DCE0E8"),
			cPeriodFg:    lipgloss.Color("#1E66F5"),
			cFilterBg:    lipgloss.Color("#D5EFE0"),
			cFilterFg:    lipgloss.Color("#40A02B"),
			cGreen:       lipgloss.Color("#40A02B"),
			cBlue:        lipgloss.Color("#1E66F5"),
			cAmber:       lipgloss.Color("#9C5D00"),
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
			cPeriodBg:    lipgloss.Color("#313244"),
			cPeriodFg:    lipgloss.Color("#89B4FA"),
			cFilterBg:    lipgloss.Color("#1E3A2F"),
			cFilterFg:    lipgloss.Color("#A6E3A1"),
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
			cPeriodBg:    lipgloss.Color("#3B4252"),
			cPeriodFg:    lipgloss.Color("#88C0D0"),
			cFilterBg:    lipgloss.Color("#2E4440"),
			cFilterFg:    lipgloss.Color("#A3BE8C"),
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
			cPeriodBg:    lipgloss.Color("#24283B"),
			cPeriodFg:    lipgloss.Color("#7AA2F7"),
			cFilterBg:    lipgloss.Color("#1F3A36"),
			cFilterFg:    lipgloss.Color("#9ECE6A"),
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

	case "dracula":
		return "dracula", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#BD93F9"),
			cAccentFg:    lipgloss.Color("#282A36"),
			cTabActiveBg: lipgloss.Color("#FF79C6"),
			cTabInactBg:  lipgloss.Color("#383A4D"),
			cTabInactFg:  lipgloss.Color("#E2E4F0"),
			cHeaderFg:    lipgloss.Color("#8BE9FD"),
			cBorder:      lipgloss.Color("#6272A4"),
			cSelBg:       lipgloss.Color("#44475A"),
			cSelFg:       lipgloss.Color("#F8F8F2"),
			cText:        lipgloss.Color("#F8F8F2"),
			cMuted:       lipgloss.Color("#929CC0"),
			cBadgeFg:     lipgloss.Color("#F1FA8C"),
			cPeriodBg:    lipgloss.Color("#44475A"),
			cPeriodFg:    lipgloss.Color("#8BE9FD"),
			cFilterBg:    lipgloss.Color("#23533A"),
			cFilterFg:    lipgloss.Color("#50FA7B"),
			cGreen:       lipgloss.Color("#50FA7B"),
			cBlue:        lipgloss.Color("#8BE9FD"),
			cAmber:       lipgloss.Color("#F1FA8C"),
			cRed:         lipgloss.Color("#FF6E6E"),
			cSimBg:       lipgloss.Color("#4D3566"),
			cSimFg:       lipgloss.Color("#FF79C6"),
			cHeat: [5]color.Color{
				lipgloss.Color("#383A4D"),
				lipgloss.Color("#23533A"),
				lipgloss.Color("#2F7D4F"),
				lipgloss.Color("#3FBE68"),
				lipgloss.Color("#50FA7B"),
			},
		}, true

	case "solarized-dark":
		return "solarized-dark", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#2AA198"),
			cAccentFg:    lipgloss.Color("#002B36"),
			cTabActiveBg: lipgloss.Color("#268BD2"),
			cTabInactBg:  lipgloss.Color("#073642"),
			cTabInactFg:  lipgloss.Color("#93A1A1"),
			cHeaderFg:    lipgloss.Color("#2AA198"),
			cBorder:      lipgloss.Color("#586E75"),
			cSelBg:       lipgloss.Color("#073642"),
			cSelFg:       lipgloss.Color("#EEE8D5"),
			cText:        lipgloss.Color("#EEE8D5"),
			cMuted:       lipgloss.Color("#6C848A"),
			cBadgeFg:     lipgloss.Color("#B58900"),
			cPeriodBg:    lipgloss.Color("#073642"),
			cPeriodFg:    lipgloss.Color("#268BD2"),
			cFilterBg:    lipgloss.Color("#1E4D3A"),
			cFilterFg:    lipgloss.Color("#859900"),
			cGreen:       lipgloss.Color("#859900"),
			cBlue:        lipgloss.Color("#268BD2"),
			cAmber:       lipgloss.Color("#B58900"),
			cRed:         lipgloss.Color("#E05D5A"),
			cSimBg:       lipgloss.Color("#382B47"),
			cSimFg:       lipgloss.Color("#D33682"),
			cHeat: [5]color.Color{
				lipgloss.Color("#073642"),
				lipgloss.Color("#1E4D3A"),
				lipgloss.Color("#356E28"),
				lipgloss.Color("#5D8414"),
				lipgloss.Color("#859900"),
			},
		}, true

	case "solarized-light":
		return "solarized-light", themePalette{
			isDark:       false,
			cAccentBg:    lipgloss.Color("#1D7AB8"),
			cAccentFg:    lipgloss.Color("#FDF6E3"),
			cTabActiveBg: lipgloss.Color("#2AA198"),
			cTabInactBg:  lipgloss.Color("#EEE8D5"),
			cTabInactFg:  lipgloss.Color("#586E75"),
			cHeaderFg:    lipgloss.Color("#1D7AB8"),
			cBorder:      lipgloss.Color("#C2B9A1"),
			cSelBg:       lipgloss.Color("#EEE8D5"),
			cSelFg:       lipgloss.Color("#073642"),
			cText:        lipgloss.Color("#073642"),
			cMuted:       lipgloss.Color("#657B83"),
			cBadgeFg:     lipgloss.Color("#8F6B00"),
			cPeriodBg:    lipgloss.Color("#EEE8D5"),
			cPeriodFg:    lipgloss.Color("#1D7AB8"),
			cFilterBg:    lipgloss.Color("#E0EAD2"),
			cFilterFg:    lipgloss.Color("#5E6E00"),
			cGreen:       lipgloss.Color("#5E6E00"),
			cBlue:        lipgloss.Color("#1D7AB8"),
			cAmber:       lipgloss.Color("#8F6B00"),
			cRed:         lipgloss.Color("#C22824"),
			cSimBg:       lipgloss.Color("#EFE1E7"),
			cSimFg:       lipgloss.Color("#A82464"),
			cHeat: [5]color.Color{
				lipgloss.Color("#DFD8C2"),
				lipgloss.Color("#B5D28E"),
				lipgloss.Color("#81B353"),
				lipgloss.Color("#578D28"),
				lipgloss.Color("#356013"),
			},
		}, true

	case "rose-pine":
		return "rose-pine", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#C4A7E7"),
			cAccentFg:    lipgloss.Color("#191724"),
			cTabActiveBg: lipgloss.Color("#EBBCBA"),
			cTabInactBg:  lipgloss.Color("#26233A"),
			cTabInactFg:  lipgloss.Color("#C4C0DF"),
			cHeaderFg:    lipgloss.Color("#C4A7E7"),
			cBorder:      lipgloss.Color("#403D52"),
			cSelBg:       lipgloss.Color("#26233A"),
			cSelFg:       lipgloss.Color("#E0DEF4"),
			cText:        lipgloss.Color("#E0DEF4"),
			cMuted:       lipgloss.Color("#908CAA"),
			cBadgeFg:     lipgloss.Color("#F6C177"),
			cPeriodBg:    lipgloss.Color("#26233A"),
			cPeriodFg:    lipgloss.Color("#9CCFD8"),
			cFilterBg:    lipgloss.Color("#233942"),
			cFilterFg:    lipgloss.Color("#9CCFD8"),
			cGreen:       lipgloss.Color("#9CCFD8"),
			cBlue:        lipgloss.Color("#EBBCBA"),
			cAmber:       lipgloss.Color("#F6C177"),
			cRed:         lipgloss.Color("#EB6F92"),
			cSimBg:       lipgloss.Color("#3B2E4D"),
			cSimFg:       lipgloss.Color("#C4A7E7"),
			cHeat: [5]color.Color{
				lipgloss.Color("#26233A"),
				lipgloss.Color("#31515E"),
				lipgloss.Color("#4B7D8B"),
				lipgloss.Color("#71A8B5"),
				lipgloss.Color("#9CCFD8"),
			},
		}, true

	case "rose-pine-dawn":
		return "rose-pine-dawn", themePalette{
			isDark:       false,
			cAccentBg:    lipgloss.Color("#907AA9"),
			cAccentFg:    lipgloss.Color("#FAF4ED"),
			cTabActiveBg: lipgloss.Color("#286983"),
			cTabInactBg:  lipgloss.Color("#EFE5DC"),
			cTabInactFg:  lipgloss.Color("#575279"),
			cHeaderFg:    lipgloss.Color("#286983"),
			cBorder:      lipgloss.Color("#CECACD"),
			cSelBg:       lipgloss.Color("#DFD6CC"),
			cSelFg:       lipgloss.Color("#575279"),
			cText:        lipgloss.Color("#575279"),
			cMuted:       lipgloss.Color("#797593"),
			cBadgeFg:     lipgloss.Color("#B46E18"),
			cPeriodBg:    lipgloss.Color("#EFE5DC"),
			cPeriodFg:    lipgloss.Color("#286983"),
			cFilterBg:    lipgloss.Color("#DCEAEF"),
			cFilterFg:    lipgloss.Color("#286983"),
			cGreen:       lipgloss.Color("#286983"),
			cBlue:        lipgloss.Color("#56949F"),
			cAmber:       lipgloss.Color("#B46E18"),
			cRed:         lipgloss.Color("#B4637A"),
			cSimBg:       lipgloss.Color("#EAE2F1"),
			cSimFg:       lipgloss.Color("#907AA9"),
			cHeat: [5]color.Color{
				lipgloss.Color("#E6DBD0"),
				lipgloss.Color("#B9D4D9"),
				lipgloss.Color("#7EAEB8"),
				lipgloss.Color("#4C8696"),
				lipgloss.Color("#286983"),
			},
		}, true

	case "everforest-dark":
		return "everforest-dark", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#A7C080"),
			cAccentFg:    lipgloss.Color("#232A2E"),
			cTabActiveBg: lipgloss.Color("#7FBBB3"),
			cTabInactBg:  lipgloss.Color("#343F44"),
			cTabInactFg:  lipgloss.Color("#C0B49A"),
			cHeaderFg:    lipgloss.Color("#A7C080"),
			cBorder:      lipgloss.Color("#475258"),
			cSelBg:       lipgloss.Color("#3D484D"),
			cSelFg:       lipgloss.Color("#D3C6AA"),
			cText:        lipgloss.Color("#D3C6AA"),
			cMuted:       lipgloss.Color("#859289"),
			cBadgeFg:     lipgloss.Color("#DBBC7F"),
			cPeriodBg:    lipgloss.Color("#343F44"),
			cPeriodFg:    lipgloss.Color("#7FBBB3"),
			cFilterBg:    lipgloss.Color("#3B533B"),
			cFilterFg:    lipgloss.Color("#A7C080"),
			cGreen:       lipgloss.Color("#A7C080"),
			cBlue:        lipgloss.Color("#7FBBB3"),
			cAmber:       lipgloss.Color("#DBBC7F"),
			cRed:         lipgloss.Color("#E67E80"),
			cSimBg:       lipgloss.Color("#473A4A"),
			cSimFg:       lipgloss.Color("#D699B6"),
			cHeat: [5]color.Color{
				lipgloss.Color("#3D484D"),
				lipgloss.Color("#3B533B"),
				lipgloss.Color("#54764E"),
				lipgloss.Color("#7D9D67"),
				lipgloss.Color("#A7C080"),
			},
		}, true

	case "kanagawa":
		return "kanagawa", themePalette{
			isDark:       true,
			cAccentBg:    lipgloss.Color("#7E9CD8"),
			cAccentFg:    lipgloss.Color("#16161D"),
			cTabActiveBg: lipgloss.Color("#957FB8"),
			cTabInactBg:  lipgloss.Color("#2A2A37"),
			cTabInactFg:  lipgloss.Color("#C8C093"),
			cHeaderFg:    lipgloss.Color("#7FB4CA"),
			cBorder:      lipgloss.Color("#54546D"),
			cSelBg:       lipgloss.Color("#2D4F67"),
			cSelFg:       lipgloss.Color("#DCD7BA"),
			cText:        lipgloss.Color("#DCD7BA"),
			cMuted:       lipgloss.Color("#8A8775"),
			cBadgeFg:     lipgloss.Color("#E6C384"),
			cPeriodBg:    lipgloss.Color("#2A2A37"),
			cPeriodFg:    lipgloss.Color("#7E9CD8"),
			cFilterBg:    lipgloss.Color("#344A31"),
			cFilterFg:    lipgloss.Color("#98BB6C"),
			cGreen:       lipgloss.Color("#98BB6C"),
			cBlue:        lipgloss.Color("#7FB4CA"),
			cAmber:       lipgloss.Color("#E6C384"),
			cRed:         lipgloss.Color("#E46876"),
			cSimBg:       lipgloss.Color("#3A314C"),
			cSimFg:       lipgloss.Color("#957FB8"),
			cHeat: [5]color.Color{
				lipgloss.Color("#2A2A37"),
				lipgloss.Color("#344A31"),
				lipgloss.Color("#4E6E3F"),
				lipgloss.Color("#719453"),
				lipgloss.Color("#98BB6C"),
			},
		}, true

	case "auto":
		ld := lipgloss.LightDark(terminalDark)
		return "auto", themePalette{
			isDark:       terminalDark,
			cAccentBg:    ld(lipgloss.Color("#2D6A54"), lipgloss.Color("#58A88A")),
			cAccentFg:    ld(lipgloss.Color("#F7FBF9"), lipgloss.Color("#0E1714")),
			cTabActiveBg: ld(lipgloss.Color("#2D6A54"), lipgloss.Color("#58A88A")),
			cTabInactBg:  ld(lipgloss.Color("#F0EFEA"), lipgloss.Color("#232326")),
			cTabInactFg:  ld(lipgloss.Color("#61625C"), lipgloss.Color("#91919A")),
			cHeaderFg:    ld(lipgloss.Color("#2D6A54"), lipgloss.Color("#58A88A")),
			cBorder:      ld(lipgloss.Color("#DCD9D0"), lipgloss.Color("#2E2E32")),
			cSelBg:       ld(lipgloss.Color("#E2EEE9"), lipgloss.Color("#1B2E27")),
			cSelFg:       ld(lipgloss.Color("#1B1C1A"), lipgloss.Color("#ECECED")),
			cText:        ld(lipgloss.Color("#1B1C1A"), lipgloss.Color("#ECECED")),
			cMuted:       ld(lipgloss.Color("#61625C"), lipgloss.Color("#91919A")),
			cBadgeFg:     ld(lipgloss.Color("#945F18"), lipgloss.Color("#D9A259")),
			cPeriodBg:    ld(lipgloss.Color("#E2EEE9"), lipgloss.Color("#1B2E27")),
			cPeriodFg:    ld(lipgloss.Color("#2D6A54"), lipgloss.Color("#6EC287")),
			cFilterBg:    ld(lipgloss.Color("#DEEFE5"), lipgloss.Color("#192D20")),
			cFilterFg:    ld(lipgloss.Color("#256D45"), lipgloss.Color("#6EC287")),
			cGreen:       ld(lipgloss.Color("#256D45"), lipgloss.Color("#6EC287")),
			cBlue:        ld(lipgloss.Color("#1E4FD6"), lipgloss.Color("#7AA2F7")),
			cAmber:       ld(lipgloss.Color("#945F18"), lipgloss.Color("#D9A259")),
			cRed:         ld(lipgloss.Color("#A63A3E"), lipgloss.Color("#DE7377")),
			cSimBg:       ld(lipgloss.Color("#F0EFEA"), lipgloss.Color("#232326")),
			cSimFg:       ld(lipgloss.Color("#2D6A54"), lipgloss.Color("#58A88A")),
			cHeat: [5]color.Color{
				ld(lipgloss.Color("#F0EFEA"), lipgloss.Color("#232326")),
				ld(lipgloss.Color("#C7E2D4"), lipgloss.Color("#1B3829")),
				ld(lipgloss.Color("#7AB898"), lipgloss.Color("#2A5E42")),
				ld(lipgloss.Color("#3D8A62"), lipgloss.Color("#3F8F63")),
				ld(lipgloss.Color("#256D45"), lipgloss.Color("#6EC287")),
			},
		}, true
	}
	// Resolve any unified theme from internal/themes/themes.json (including alabaster, obsidian, gruvbox-material, everforest, etc.)
	alias := name
	if alias == "everforest-dark" {
		alias = "everforest"
	} else if alias == "catppuccin" {
		alias = "catppuccin-mocha"
	}
	if def, ok := themes.Lookup(alias); ok {
		v := func(key, fallback string) color.Color {
			if s := def.Vars[key]; s != "" {
				return lipgloss.Color(s)
			}
			return lipgloss.Color(fallback)
		}
		return def.ID, themePalette{
			isDark:       def.IsDark,
			cAccentBg:    v("--accent", "#58A88A"),
			cAccentFg:    v("--accent-text", "#141415"),
			cTabActiveBg: v("--accent", "#58A88A"),
			cTabInactBg:  v("--surface-2", "#232326"),
			cTabInactFg:  v("--muted", "#91919A"),
			cHeaderFg:    v("--accent", "#58A88A"),
			cBorder:      v("--border", "#2E2E32"),
			cSelBg:       v("--accent-soft", "#1B2E27"),
			cSelFg:       v("--text", "#ECECED"),
			cText:        v("--text", "#ECECED"),
			cMuted:       v("--muted", "#91919A"),
			cBadgeFg:     v("--warn", "#D9A259"),
			cPeriodBg:    v("--accent-soft", "#1B2E27"),
			cPeriodFg:    v("--accent", "#58A88A"),
			cFilterBg:    v("--ok-soft", "#192D20"),
			cFilterFg:    v("--ok", "#6EC287"),
			cGreen:       v("--ok", "#6EC287"),
			cBlue:        v("--accent", "#58A88A"),
			cAmber:       v("--warn", "#D9A259"),
			cRed:         v("--danger", "#DE7377"),
			cSimBg:       v("--surface-2", "#232326"),
			cSimFg:       v("--accent", "#58A88A"),
			cHeat: [5]color.Color{
				v("--surface-2", "#232326"),
				v("--accent-soft", "#1B2E27"),
				v("--ok-soft", "#192D20"),
				v("--ok", "#6EC287"),
				v("--accent", "#58A88A"),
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
	setColor(&base.cPeriodBg, ct.PeriodBg)
	setColor(&base.cPeriodFg, ct.PeriodFg)
	setColor(&base.cFilterBg, ct.FilterBg)
	setColor(&base.cFilterFg, ct.FilterFg)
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

func NewTheme(name string, terminalDark bool, reg *ThemeRegistry) Theme {
	resolvedName, pal, ok := builtinPalette(strings.ToLower(strings.TrimSpace(name)), terminalDark)
	if !ok {
		if ct, found := reg.findCustom(name); found {
			baseKind := "light"
			if ct.Dark {
				baseKind = "dark"
			}
			_, basePal, _ := builtinPalette(baseKind, ct.Dark)
			resolvedName = ct.Name
			pal = applyCustomOverrides(basePal, ct)
			ok = true
		}
	}
	if !ok {
		resolvedName, pal, _ = builtinPalette("auto", terminalDark)
	}

	var heatStyles [5]lipgloss.Style
	for i := range heatStyles {
		heatStyles[i] = lipgloss.NewStyle().Foreground(pal.cHeat[i])
	}

	tabActiveFg := pal.cAccentFg
	if resolvedName == "nord" {
		tabActiveFg = lipgloss.Color("#2E3440")
	}

	return Theme{
		Name:         resolvedName,
		IsDark:       pal.isDark,
		SelBg:        pal.cSelBg,
		AppTitle:     lipgloss.NewStyle().Bold(true).Foreground(pal.cAccentFg).Background(pal.cAccentBg).Padding(0, 2),
		Badge:        lipgloss.NewStyle().Bold(true).Foreground(pal.cBadgeFg).Padding(0, 1),
		PeriodBadge:  lipgloss.NewStyle().Bold(true).Foreground(pal.cPeriodFg).Background(pal.cPeriodBg).Padding(0, 1),
		FilterBadge:  lipgloss.NewStyle().Bold(true).Foreground(pal.cFilterFg).Background(pal.cFilterBg).Padding(0, 1),
		TabActive:    lipgloss.NewStyle().Bold(true).Foreground(tabActiveFg).Background(pal.cTabActiveBg).Padding(0, 1),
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
		TierStyles: [4]lipgloss.Style{
			lipgloss.NewStyle().Bold(true).Foreground(pal.cRed),
			lipgloss.NewStyle().Bold(true).Foreground(pal.cAmber),
			lipgloss.NewStyle().Bold(true).Foreground(pal.cBlue),
			lipgloss.NewStyle().Bold(true).Foreground(pal.cGreen),
		},
		HeatLevels:   heatStyles,
		SimBadge:     lipgloss.NewStyle().Bold(true).Foreground(pal.cSimFg).Background(pal.cSimBg).Padding(0, 1),
		ContainerPad: lipgloss.NewStyle().Padding(1, 2),
	}
}

func (t Theme) HeatmapStyle(level int) lipgloss.Style {
	return t.HeatLevels[max(0, min(4, level))]
}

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
		if accent != nil && accent.GetForeground() == t.Muted.GetForeground() {
			st = st.Foreground(t.RowSelected.GetForeground())
		}
		st = st.Background(t.SelBg).Bold(true)
	}
	return st
}

func (t Theme) TierStyle(tier int) lipgloss.Style {
	return t.TierStyles[max(0, min(3, tier))]
}

func (t Theme) GradeStyle(val100 int, yc domain.YearConfig) lipgloss.Style {
	return t.TierStyle(domain.ScaleTierForValue(val100, yc))
}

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
		return label, t.TierStyle(2)
	}
}

// Sparkline renders a compact Unicode bar chart normalized for any grading scale from Value100 marks.
func Sparkline(values100 []int, scale string) string {
	if len(values100) == 0 {
		return "—"
	}
	bars := [5]rune{'▁', '▂', '▄', '▆', '█'}
	var b strings.Builder
	for _, v := range values100 {
		b.WriteRune(bars[domain.ScaleSparkLevel(v, scale)])
	}
	return b.String()
}
