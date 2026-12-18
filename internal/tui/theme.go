package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"ediary/internal/domain"
	"ediary/internal/i18n"
)

// ThemeOrder defines the cycling sequence for the theme toggle hotkey.
var ThemeOrder = []string{"auto", "light", "dark"}

// Theme bundles all Lip Gloss styles for a single color scheme.
type Theme struct {
	Name   string
	SelBg  lipgloss.TerminalColor
	SelFg  lipgloss.TerminalColor
	Border lipgloss.TerminalColor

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
	SimBadge     lipgloss.Style
	ContainerPad lipgloss.Style
}

// NewTheme builds a Theme for "auto", "light", or "dark".
func NewTheme(name string) Theme {
	var (
		cAccentBg, cAccentFg lipgloss.TerminalColor
		cTabActiveBg         lipgloss.TerminalColor
		cTabInactBg          lipgloss.TerminalColor
		cTabInactFg          lipgloss.TerminalColor
		cHeaderFg, cBorder   lipgloss.TerminalColor
		cSelBg, cSelFg       lipgloss.TerminalColor
		cText, cMuted        lipgloss.TerminalColor
		cBadgeFg             lipgloss.TerminalColor
		cQBg, cQFg           lipgloss.TerminalColor
		cFBg, cFFg           lipgloss.TerminalColor
		cGreen, cBlue        lipgloss.TerminalColor
		cAmber, cRed         lipgloss.TerminalColor
		cSimBg, cSimFg       lipgloss.TerminalColor
	)

	switch name {
	case "light":
		// Warm high-contrast light palette inspired by Gruvbox Light.
		cAccentBg, cAccentFg = lipgloss.Color("#AF3A03"), lipgloss.Color("#FBF1C7")
		cTabActiveBg = lipgloss.Color("#427B58")
		cTabInactBg, cTabInactFg = lipgloss.Color("#EBDBB2"), lipgloss.Color("#504945")
		cHeaderFg, cBorder = lipgloss.Color("#076678"), lipgloss.Color("#BDAE93")
		cSelBg, cSelFg = lipgloss.Color("#D5C4A1"), lipgloss.Color("#282828")
		cText, cMuted = lipgloss.Color("#3C3836"), lipgloss.Color("#7C6F64")
		cBadgeFg = lipgloss.Color("#B57614")
		cQBg, cQFg = lipgloss.Color("#D5C4A1"), lipgloss.Color("#076678")
		cFBg, cFFg = lipgloss.Color("#DCE8D5"), lipgloss.Color("#427B58")
		cGreen, cBlue = lipgloss.Color("#79740E"), lipgloss.Color("#076678")
		cAmber, cRed = lipgloss.Color("#B57614"), lipgloss.Color("#9D0006")
		cSimBg, cSimFg = lipgloss.Color("#F2E5BC"), lipgloss.Color("#8F3F71")

	case "dark":
		cAccentBg, cAccentFg = lipgloss.Color("#6D28D9"), lipgloss.Color("#FFFFFF")
		cTabActiveBg = lipgloss.Color("#4F46E5")
		cTabInactBg, cTabInactFg = lipgloss.Color("#27272A"), lipgloss.Color("#A1A1AA")
		cHeaderFg, cBorder = lipgloss.Color("#C4B5FD"), lipgloss.Color("#3F3F46")
		cSelBg, cSelFg = lipgloss.Color("#312E81"), lipgloss.Color("#FFFFFF")
		cText, cMuted = lipgloss.Color("#E4E4E7"), lipgloss.Color("#71717A")
		cBadgeFg = lipgloss.Color("#FDE68A")
		cQBg, cQFg = lipgloss.Color("#1E3A8A"), lipgloss.Color("#93C5FD")
		cFBg, cFFg = lipgloss.Color("#064E3B"), lipgloss.Color("#6EE7B7")
		cGreen, cBlue = lipgloss.Color("#34D399"), lipgloss.Color("#38BDF8")
		cAmber, cRed = lipgloss.Color("#FBBF24"), lipgloss.Color("#F87171")
		cSimBg, cSimFg = lipgloss.Color("#4C1D95"), lipgloss.Color("#DDD6FE")

	default:
		name = "auto"
		cAccentBg = lipgloss.AdaptiveColor{Light: "#5B21B6", Dark: "#6D28D9"}
		cAccentFg = lipgloss.Color("#FFFFFF")
		cTabActiveBg = lipgloss.AdaptiveColor{Light: "#4338CA", Dark: "#4F46E5"}
		cTabInactBg = lipgloss.AdaptiveColor{Light: "#E5E7EB", Dark: "#27272A"}
		cTabInactFg = lipgloss.AdaptiveColor{Light: "#4B5563", Dark: "#A1A1AA"}
		cHeaderFg = lipgloss.AdaptiveColor{Light: "#4338CA", Dark: "#C4B5FD"}
		cBorder = lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#3F3F46"}
		cSelBg = lipgloss.AdaptiveColor{Light: "#E0E7FF", Dark: "#312E81"}
		cSelFg = lipgloss.AdaptiveColor{Light: "#111827", Dark: "#FFFFFF"}
		cText = lipgloss.AdaptiveColor{Light: "#1F2937", Dark: "#E4E4E7"}
		cMuted = lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#71717A"}
		cBadgeFg = lipgloss.AdaptiveColor{Light: "#92400E", Dark: "#FDE68A"}
		cQBg = lipgloss.AdaptiveColor{Light: "#DBEAFE", Dark: "#1E3A8A"}
		cQFg = lipgloss.AdaptiveColor{Light: "#1E40AF", Dark: "#93C5FD"}
		cFBg = lipgloss.AdaptiveColor{Light: "#D1FAE5", Dark: "#064E3B"}
		cFFg = lipgloss.AdaptiveColor{Light: "#065F46", Dark: "#6EE7B7"}
		cGreen = lipgloss.AdaptiveColor{Light: "#059669", Dark: "#34D399"}
		cBlue = lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"}
		cAmber = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}
		cRed = lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"}
		cSimBg = lipgloss.AdaptiveColor{Light: "#EDE9FE", Dark: "#4C1D95"}
		cSimFg = lipgloss.AdaptiveColor{Light: "#5B21B6", Dark: "#DDD6FE"}
	}

	return Theme{
		Name:         name,
		SelBg:        cSelBg,
		SelFg:        cSelFg,
		Border:       cBorder,
		AppTitle:     lipgloss.NewStyle().Bold(true).Foreground(cAccentFg).Background(cAccentBg).Padding(0, 2),
		Badge:        lipgloss.NewStyle().Bold(true).Foreground(cBadgeFg).Padding(0, 1),
		QuarterBadge: lipgloss.NewStyle().Bold(true).Foreground(cQFg).Background(cQBg).Padding(0, 1),
		FilterBadge:  lipgloss.NewStyle().Bold(true).Foreground(cFFg).Background(cFBg).Padding(0, 1),
		TabActive:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(cTabActiveBg).Padding(0, 1),
		TabInactive:  lipgloss.NewStyle().Foreground(cTabInactFg).Background(cTabInactBg).Padding(0, 1),
		TableHeader:  lipgloss.NewStyle().Bold(true).Foreground(cHeaderFg).BorderBottom(true).BorderStyle(lipgloss.NormalBorder()).BorderForeground(cBorder),
		RowSelected:  lipgloss.NewStyle().Bold(true).Background(cSelBg).Foreground(cSelFg),
		RowNormal:    lipgloss.NewStyle().Foreground(cText),
		Muted:        lipgloss.NewStyle().Foreground(cMuted),
		Modal:        lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cHeaderFg).Padding(1, 2),
		Box:          lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cBorder).Padding(1, 2),
		SectionTitle: lipgloss.NewStyle().Bold(true).Foreground(cHeaderFg),
		StatusOK:     lipgloss.NewStyle().Bold(true).Foreground(cGreen),
		StatusErr:    lipgloss.NewStyle().Bold(true).Foreground(cRed),
		Urgent:       lipgloss.NewStyle().Bold(true).Foreground(cRed),
		Soon:         lipgloss.NewStyle().Bold(true).Foreground(cAmber),
		Help:         lipgloss.NewStyle().Foreground(cMuted).MarginTop(1),
		Grade5:       lipgloss.NewStyle().Bold(true).Foreground(cGreen),
		Grade4:       lipgloss.NewStyle().Bold(true).Foreground(cBlue),
		Grade3:       lipgloss.NewStyle().Bold(true).Foreground(cAmber),
		Grade2:       lipgloss.NewStyle().Bold(true).Foreground(cRed),
		SimBadge:     lipgloss.NewStyle().Bold(true).Foreground(cSimFg).Background(cSimBg).Padding(0, 1),
		ContainerPad: lipgloss.NewStyle().Padding(1, 2),
	}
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

// GradeStyle maps a mark value (1..5) to its semantic color style.
func (t Theme) GradeStyle(val int) lipgloss.Style {
	switch {
	case val >= 5:
		return t.Grade5
	case val == 4:
		return t.Grade4
	case val == 3:
		return t.Grade3
	default:
		return t.Grade2
	}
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

// Sparkline renders a compact Unicode bar chart for a sequence of marks (1..5).
func Sparkline(values []int) string {
	if len(values) == 0 {
		return "—"
	}
	var b strings.Builder
	for _, v := range values {
		switch {
		case v >= 5:
			b.WriteRune('█')
		case v == 4:
			b.WriteRune('▆')
		case v == 3:
			b.WriteRune('▄')
		case v == 2:
			b.WriteRune('▂')
		default:
			b.WriteRune('▁')
		}
	}
	return b.String()
}
