package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

type globalSearchOverlay struct {
	input       textinput.Model
	cursor      int
	cachedDiary *domain.Diary
	cachedSeq   uint64
	cachedYear  string
	cachedDay   string
	cachedQuery string
	cachedHits  []domain.SearchHit
}

func (m *Model) openGlobalSearchOverlay() tea.Cmd {
	ti := textinput.New()
	ti.Placeholder = m.tr.Search.Ph
	ti.CharLimit = 100
	ti.SetWidth(max(20, m.boxWidth(88)-10))
	ti.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
	cmd := ti.Focus()
	m.openOverlay(&globalSearchOverlay{input: ti, cachedQuery: "\x00init"})
	return cmd
}

func (o *globalSearchOverlay) Resize(m *Model) {
	o.input.SetWidth(max(20, m.boxWidth(88)-10))
}

func (o *globalSearchOverlay) maxRows(m Model) int {
	return max(5, min(11, m.height-18))
}

func (o *globalSearchOverlay) hits(m Model, now time.Time) []domain.SearchHit {
	q := strings.TrimSpace(o.input.Value())
	seq := m.diary.MutationSeq()
	year := m.diary.ActiveYear()
	day := now.Format("2006-01-02")
	if q == o.cachedQuery && o.cachedDiary == m.diary && seq == o.cachedSeq && year == o.cachedYear && day == o.cachedDay {
		return o.cachedHits
	}
	o.cachedQuery = q
	o.cachedDiary = m.diary
	o.cachedSeq = seq
	o.cachedYear = year
	o.cachedDay = day
	if q == "" {
		o.cachedHits = nil
		return nil
	}
	o.cachedHits = m.diary.GlobalSearch(q, now)
	return o.cachedHits
}

func (o *globalSearchOverlay) headerBlock(m Model, count, innerW int) string {
	cntText := fmt.Sprintf(m.tr.Search.CountFmt, count)
	titleMax := max(12, innerW-lipgloss.Width(cntText)-3)

	var b strings.Builder
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Center,
		m.theme.SectionTitle.Render(truncate(m.tr.Search.Modal, titleMax)),
		"   ",
		m.theme.Muted.Render(cntText),
	))
	b.WriteString("\n\n")
	b.WriteString(o.input.View())
	return b.String()
}

func (o *globalSearchOverlay) firstRowY(m Model, count int) int {
	innerW := max(20, m.boxWidth(88)-6)
	return m.overlayBodyStartY(o.headerBlock(m, count, innerW))
}

func (o *globalSearchOverlay) hitBadge(m Model, kind domain.SearchHitKind) (string, lipgloss.Style) {
	switch kind {
	case domain.HitGrade:
		return "GRD", m.theme.TierStyle(3)
	case domain.HitRemark:
		return "REM", m.theme.Urgent
	case domain.HitAttendance:
		return "ATT", m.theme.Soon
	case domain.HitHomework:
		return m.tr.Palette.CatHW, m.theme.TierStyle(2)
	case domain.HitExam:
		return m.tr.Palette.CatExam, m.theme.Urgent
	case domain.HitSubject:
		return m.tr.Palette.CatSubject, m.theme.FilterBadge
	case domain.HitLesson:
		return m.tr.Search.CatLesson, m.theme.PeriodBadge
	case domain.HitHoliday:
		return m.tr.Search.CatHoliday, m.theme.StatusOK
	case domain.HitSession:
		return "FOC", m.theme.StatusOK
	case domain.HitPrepTrack:
		return "PRP", m.theme.SimBadge
	case domain.HitReviewCard:
		return "SM2", m.theme.PeriodBadge
	default:
		return "···", m.theme.Muted
	}
}

func (o *globalSearchOverlay) jumpToHit(m *Model, hit domain.SearchHit) tea.Cmd {
	m.closeOverlay()
	switch hit.Kind {
	case domain.HitGrade:
		m.switchTab(tabGrades)
		m.clearAllFilters()
		m.periodFilter = 0
		m.selectEntryByID(false, hit.ID)
	case domain.HitRemark:
		m.switchTab(tabGrades)
		m.clearAllFilters()
		m.periodFilter = 0
		return m.openRemarksOverlay(hit.ID)
	case domain.HitAttendance:
		m.clearAllFilters()
		m.periodFilter = 0
		return m.openAttendanceOverlay(hit.ID)
	case domain.HitHomework:
		m.switchTab(tabHomework)
		m.clearAllFilters()
		m.hideDoneHW = false
		m.selectHWByID(hit.ID)
	case domain.HitExam:
		m.switchTab(tabExams)
		m.clearAllFilters()
		m.hidePastExams = false
		m.selectExamByID(hit.ID)
	case domain.HitSubject:
		return m.openSubjectCardOverlay(hit.Subject)
	case domain.HitLesson:
		m.switchTab(tabSchedule)
		m.scheduleGrid = false
		m.scheduleWeek = domain.WeekAll
		if hit.Day >= 0 && hit.Day < domain.WeekdayCount {
			m.dayCursor = hit.Day
		}
		m.selectLessonByID(hit.ID)
	case domain.HitHoliday:
		return m.openHolidaysOverlay()
	case domain.HitSession:
		m.switchTab(tabFocus)
		m.clearAllFilters()
		m.selectSessionByID(hit.ID)
	case domain.HitPrepTrack:
		return m.openExamPrepOverlayFor(hit.ID)
	case domain.HitReviewCard:
		return m.openReviewOverlay()
	}
	return nil
}

func (o *globalSearchOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	hits := o.hits(*m, m.now())

	switch msg.String() {
	case "esc", "ctrl+f":
		m.closeOverlay()
		return nil

	case "up", "ctrl+p":
		if len(hits) > 0 {
			o.cursor = (o.cursor + len(hits) - 1) % len(hits)
		}
		return nil

	case "down", "ctrl+n":
		if len(hits) > 0 {
			o.cursor = (o.cursor + 1) % len(hits)
		}
		return nil

	case "enter":
		if len(hits) == 0 {
			m.closeOverlay()
			return nil
		}
		cur := max(0, min(len(hits)-1, o.cursor))
		return o.jumpToHit(m, hits[cur])
	}

	var cmd tea.Cmd
	o.input, cmd = o.input.Update(msg)
	o.cursor = 0
	return cmd
}

func (o *globalSearchOverlay) UpdateMsg(_ *Model, msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	o.input, cmd = o.input.Update(msg)
	return cmd
}

func (o *globalSearchOverlay) SyncTheme(m *Model) {
	o.input.SetStyles(textinput.DefaultStyles(m.theme.IsDark))
}

func (o *globalSearchOverlay) Footer(m Model) string { return m.tr.Search.Footer }

func (o *globalSearchOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	hits := o.hits(*m, m.now())
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.cursor > 0 {
			o.cursor--
		}
	case tea.MouseWheelDown:
		if o.cursor < len(hits)-1 {
			o.cursor++
		}
	}
	return nil
}

func (o *globalSearchOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	hits := o.hits(*m, m.now())
	start, end := visibleWindow(len(hits), o.cursor, o.maxRows(*m))
	relRow := msg.Y - o.firstRowY(*m, len(hits))
	if idx := start + relRow; relRow >= 0 && idx >= start && idx < end {
		alreadySel := o.cursor == idx
		o.cursor = idx
		if alreadySel {
			return o.jumpToHit(m, hits[idx])
		}
	}
	return nil
}

func (o *globalSearchOverlay) View(m Model) string {
	hits := o.hits(m, m.now())
	boxW := m.boxWidth(88)
	innerW := max(20, boxW-6)
	header := o.headerBlock(m, len(hits), innerW)

	if strings.TrimSpace(o.input.Value()) == "" {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Search.Prompt, innerW)))
	}
	if len(hits) == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Search.Empty, innerW)))
	}

	cur := max(0, min(len(hits)-1, o.cursor))
	start, end := visibleWindow(len(hits), cur, o.maxRows(m))

	dateW := 11
	if innerW < 56 {
		dateW = 0
	}
	remW := max(16, innerW-2-7-dateW)
	titleW := max(10, remW*58/100)
	detW := max(6, remW-titleW)

	var body strings.Builder
	for i := start; i < end; i++ {
		h := hits[i]
		sel := i == cur
		prefix := "  "
		if sel {
			prefix = "▸ "
		}
		badge, bStyle := o.hitBadge(m, h.Kind)
		dStyle := m.theme.Muted
		cols := []string{
			m.theme.Cell(2, sel, nil).Render(prefix),
			m.theme.Cell(7, sel, &bStyle).Render("[" + badge + "]"),
		}
		if dateW > 0 {
			cols = append(cols, m.theme.Cell(dateW, sel, &dStyle).Render(truncate(h.Date, dateW-1)))
		}
		cols = append(cols,
			m.theme.Cell(titleW, sel, nil).Render(truncate(h.Title, max(4, titleW-2))),
			m.theme.Cell(detW, sel, &dStyle).Render(truncate(h.Detail, max(4, detW-1))),
		)
		body.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cols...))
		body.WriteByte('\n')
	}
	if end < len(hits) || start > 0 {
		body.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Nav.ShowingRange, start+1, end, len(hits))))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
