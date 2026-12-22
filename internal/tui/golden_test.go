package tui

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
)

func assertViewFitsViewport(t *testing.T, label, rendered string, maxWidth int) {
	t.Helper()
	if strings.TrimSpace(rendered) == "" {
		t.Fatalf("%s: rendered view is empty", label)
	}
	for idx, line := range strings.Split(rendered, "\n") {
		if w := lipgloss.Width(line); w > maxWidth+2 {
			t.Errorf("%s line %d exceeds viewport width %d (got %d): %q", label, idx+1, maxWidth, w, line)
		}
	}
}

func TestGoldenViewportFitsAcrossAllTabsAndOverlays(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 25, 0, 0, time.Local)
	d := domain.NewDemoDiary("en", now)

	viewports := []struct {
		name string
		w, h int
	}{
		{"compact_72x28", 72, 28},
		{"wide_118x38", 118, 38},
		{"fullscreen_160x48", 160, 48},
	}

	for _, vp := range viewports {
		t.Run(vp.name, func(t *testing.T) {
			m := NewModel(
				d.Clone(), nil,
				WithThemeRegistry(NewEmptyThemeRegistry()),
				WithNowFunc(func() time.Time { return now }),
			)
			m.width = vp.w
			m.height = vp.h

			// Render all 8 primary tabs.
			for tabIdx := range tabCount {
				m.switchTab(activeTab(tabIdx))
				v := m.View()
				assertViewFitsViewport(t, vp.name+"_"+m.tr.Nav.ShortTabs[tabIdx], v.Content, vp.w)
			}

			// Render Schedule Weekly Grid & Stats Matrix / Compare.
			m.switchTab(tabSchedule)
			m.scheduleGrid = true
			assertViewFitsViewport(t, vp.name+"_sched_grid", m.View().Content, vp.w)
			m.scheduleGrid = false

			m.switchTab(tabStats)
			m.statsMatrix = true
			assertViewFitsViewport(t, vp.name+"_stats_matrix", m.View().Content, vp.w)
			m.statsCompare = true
			assertViewFitsViewport(t, vp.name+"_stats_compare", m.View().Content, vp.w)
			m.statsMatrix = false
			m.statsCompare = false

			// Render key overlays.
			overlays := []struct {
				name string
				open func(*Model)
			}{
				{"help", func(m *Model) { m.openOverlay(&helpOverlay{}) }},
				{"tg_settings", func(m *Model) { m.openTGSettingsOverlay() }},
				{"global_search", func(m *Model) { m.openGlobalSearchOverlay() }},
				{"exam_prep", func(m *Model) { m.openExamPrepOverlay() }},
				{"review", func(m *Model) { m.openReviewOverlay() }},
				{"day_plan", func(m *Model) { m.openDayPlanOverlay() }},
				{"holidays", func(m *Model) { m.openHolidaysOverlay() }},
				{"subject_card", func(m *Model) { m.openSubjectCardOverlay("Mathematics") }},
				{"gpa_planner", func(m *Model) { m.openGPAPlannerOverlay() }},
				{"calendar", func(m *Model) { m.openCalendarOverlay() }},
				{"palette", func(m *Model) { m.openPaletteOverlay() }},
				{"health", func(m *Model) { m.openHealthOverlay() }},
				{"overrides", func(m *Model) { m.openOverridesOverlay() }},
			}
			for _, ov := range overlays {
				ov.open(&m)
				assertViewFitsViewport(t, vp.name+"_ov_"+ov.name, m.View().Content, vp.w)
				m.closeOverlay()
			}
		})
	}
}
