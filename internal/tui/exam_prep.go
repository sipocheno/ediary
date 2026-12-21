package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/quickcmd"
)

type examPrepOverlay struct {
	trackIdx    int
	topicCursor int
}

func (m *Model) openExamPrepOverlay() tea.Cmd {
	return m.openExamPrepOverlayFor(0)
}

func (m *Model) openExamPrepOverlayFor(trackID int) tea.Cmd {
	ov := &examPrepOverlay{}
	if trackID > 0 {
		for i, tr := range m.diary.FilterExamPrepTracks("") {
			if tr.ID == trackID {
				ov.trackIdx = i
				break
			}
		}
	}
	m.openOverlay(ov)
	return nil
}

func (m *Model) openAddExamPrepTrackForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	subjIn := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	if cur := m.currentSelectedSubject(); cur != "" {
		subjIn.SetValue(cur)
	}
	titleIn := newTextInput(m.tr.ExamPrep.PhTrackTitle, 60, w, dark)
	typeIn := newTextInput(m.tr.ExamPrep.PhExamType, 20, w, dark)
	typeIn.SetValue("ЕГЭ")
	if m.tr.LangCode == "en" {
		typeIn.SetValue("Exam")
	}
	targetIn := newTextInput(m.tr.ExamPrep.PhScore, 4, w, dark)
	targetIn.SetValue("90")
	maxIn := newTextInput("100", 4, w, dark)
	maxIn.SetValue("100")
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)

	form := &formOverlay{
		title: m.tr.ExamPrep.ModalAddTrack,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subjIn, isSubject: true},
			{id: "title", label: m.tr.ExamPrep.LblTrackTitle, input: titleIn},
			{id: "type", label: m.tr.ExamPrep.LblExamType, input: typeIn},
			{id: "target", label: m.tr.ExamPrep.LblTargetScore, input: targetIn},
			{id: "max", label: m.tr.ExamPrep.LblMaxScore, input: maxIn},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
		},
		onCancel: func(m *Model) { m.openExamPrepOverlay() },
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			subj := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if subj == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			maxSc := 100
			if rawM := strings.TrimSpace(f.value("max")); rawM != "" {
				v, err := strconv.Atoi(rawM)
				if err != nil || v <= 0 || v > 10000 {
					m.setStatus(m.tr.ExamPrep.ErrScore, true)
					return f.focusByID("max")
				}
				maxSc = v
			}
			targetSc := maxSc
			if rawT := strings.TrimSpace(f.value("target")); rawT != "" {
				v, err := strconv.Atoi(rawT)
				if err != nil || v < 0 || v > maxSc {
					m.setStatus(m.tr.ExamPrep.ErrScore, true)
					return f.focusByID("target")
				}
				targetSc = v
			}
			dateStr := strings.TrimSpace(f.value("date"))
			if dateStr != "" {
				if _, err := time.Parse("2006-01-02", dateStr); err != nil {
					m.setStatus(m.tr.Errors.DateFormat, true)
					return f.focusByID("date")
				}
			}
			title := strings.TrimSpace(f.value("title"))
			if title == "" {
				title = subj
			}
			var newID int
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				newID = d.AddExamPrepTrack(domain.ExamPrepTrackInput{
					Subject:     subj,
					Title:       title,
					ExamType:    strings.TrimSpace(f.value("type")),
					TargetScore: targetSc,
					MaxScore:    maxSc,
					ExamDate:    dateStr,
				}, m.now())
				return fmt.Sprintf(m.tr.ExamPrep.StatusAdded, title), nil
			})
			return m.openExamPrepOverlayFor(newID)
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openAddExamTopicForm(trackID int) tea.Cmd {
	ti := newTextInput(m.tr.ExamPrep.PhTopicTitle, 80, m.inputWidth(), m.theme.IsDark)
	form := &formOverlay{
		title:  m.tr.ExamPrep.ModalAddTopic,
		fields: []formField{{id: "title", label: m.tr.ExamPrep.LblTopicTitle, input: ti}},
		onCancel: func(m *Model) {
			m.openExamPrepOverlayFor(trackID)
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			text := strings.TrimSpace(f.value("title"))
			if text == "" {
				m.setStatus(m.tr.Homework.ErrSubtaskEmpty, true)
				return f.focusByID("title")
			}
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if _, ok := d.AddExamTopic(trackID, text, m.now()); !ok {
					return "", errRecordNotFound
				}
				return m.tr.ExamPrep.StatusTopicAdd, nil
			})
			return m.openExamPrepOverlayFor(trackID)
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openAddMockAttemptForm(track domain.ExamPrepTrack) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	dateIn.SetValue(m.now().In(time.Local).Format("2006-01-02"))
	rawIn := newTextInput("0", 5, w, dark)
	rawIn.SetValue("0")
	scaledIn := newTextInput(strconv.Itoa(track.TargetScore), 5, w, dark)
	durIn := newTextInput("180", 4, w, dark)
	notesIn := newTextInput(m.tr.Forms.PhComment, 80, w, dark)

	form := &formOverlay{
		title: m.tr.ExamPrep.ModalAddMock,
		fields: []formField{
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
			{id: "raw", label: m.tr.ExamPrep.LblRawScore, input: rawIn},
			{id: "scaled", label: m.tr.ExamPrep.LblScaledScore, input: scaledIn},
			{id: "dur", label: m.tr.ExamPrep.LblDuration, input: durIn},
			{id: "notes", label: m.tr.Forms.LblComment, input: notesIn},
		},
		onCancel: func(m *Model) { m.openExamPrepOverlayFor(track.ID) },
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			dateStr := strings.TrimSpace(f.value("date"))
			if _, err := time.Parse("2006-01-02", dateStr); err != nil {
				m.setStatus(m.tr.Errors.DateFormat, true)
				return f.focusByID("date")
			}
			scaled, errS := strconv.Atoi(strings.TrimSpace(f.value("scaled")))
			if errS != nil || scaled < 0 || scaled > track.MaxScore {
				m.setStatus(m.tr.ExamPrep.ErrScore, true)
				return f.focusByID("scaled")
			}
			rawVal, _ := strconv.Atoi(strings.TrimSpace(f.value("raw")))
			durVal, _ := strconv.Atoi(strings.TrimSpace(f.value("dur")))
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if _, ok := d.AddMockAttempt(track.ID, domain.MockAttemptInput{
					Date:        dateStr,
					RawScore:    max(0, rawVal),
					ScaledScore: scaled,
					DurationMin: max(0, min(600, durVal)),
					Notes:       strings.TrimSpace(f.value("notes")),
				}, m.now()); !ok {
					return "", errRecordNotFound
				}
				return fmt.Sprintf(m.tr.ExamPrep.StatusMockAdd, scaled, track.MaxScore), nil
			})
			return m.openExamPrepOverlayFor(track.ID)
		},
	}
	cmd := form.focusIndex(2)
	m.openOverlay(form)
	return cmd
}

func (o *examPrepOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	tracks := m.diary.FilterExamPrepTracks("")
	if len(tracks) > 0 && o.trackIdx >= len(tracks) {
		o.trackIdx = len(tracks) - 1
	}

	switch msg.String() {
	case "esc", "q", "P":
		m.closeOverlay()
	case "a":
		return m.openAddExamPrepTrackForm()
	case "left", "h":
		if len(tracks) > 1 {
			o.trackIdx = (o.trackIdx + len(tracks) - 1) % len(tracks)
			o.topicCursor = 0
		}
	case "right", "l":
		if len(tracks) > 1 {
			o.trackIdx = (o.trackIdx + 1) % len(tracks)
			o.topicCursor = 0
		}
	case "up", "k":
		if o.topicCursor > 0 {
			o.topicCursor--
		}
	case "down", "j":
		if len(tracks) > 0 && o.topicCursor < len(tracks[o.trackIdx].Topics)-1 {
			o.topicCursor++
		}
	case "space", " ", "enter":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if len(tr.Topics) > 0 && o.topicCursor < len(tr.Topics) {
				topID := tr.Topics[o.topicCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if _, ok := d.CycleExamTopicStatus(tr.ID, topID, m.now()); !ok {
						return "", errRecordNotFound
					}
					return m.tr.ExamPrep.StatusTopicCyc, nil
				})
			}
		}
	case "t":
		if len(tracks) > 0 {
			return m.openAddExamTopicForm(tracks[o.trackIdx].ID)
		}
	case "m":
		if len(tracks) > 0 {
			return m.openAddMockAttemptForm(tracks[o.trackIdx])
		}
	case "x":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if len(tr.Topics) > 0 && o.topicCursor < len(tr.Topics) {
				topID := tr.Topics[o.topicCursor].ID
				m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteExamTopic(tr.ID, topID, m.now()) {
						return "", errRecordNotFound
					}
					return m.tr.ExamPrep.StatusTopicCyc, nil
				})
				if o.topicCursor > 0 && o.topicCursor >= len(tr.Topics)-1 {
					o.topicCursor--
				}
			}
		}
	case "d", "delete":
		if len(tracks) > 0 {
			id := tracks[o.trackIdx].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteExamPrepTrackByID(id, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.ExamPrep.StatusDeleted, nil
			})
			o.topicCursor = 0
		}
	}
	return nil
}

func (o *examPrepOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *examPrepOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *examPrepOverlay) SyncTheme(*Model)                              {}
func (o *examPrepOverlay) Footer(m Model) string                         { return m.tr.ExamPrep.Footer }

func (o *examPrepOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	tracks := m.diary.FilterExamPrepTracks("")
	if len(tracks) == 0 {
		return nil
	}
	cur := max(0, min(len(tracks)-1, o.trackIdx))
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.topicCursor > 0 {
			o.topicCursor--
		}
	case tea.MouseWheelDown:
		if o.topicCursor < len(tracks[cur].Topics)-1 {
			o.topicCursor++
		}
	}
	return nil
}

func (o *examPrepOverlay) View(m Model) string {
	tracks := m.diary.FilterExamPrepTracks("")
	boxW := m.boxWidth(92)
	innerW := max(24, boxW-6)

	title := m.theme.SectionTitle.Render(truncate(m.tr.ExamPrep.Modal, innerW))
	if len(tracks) == 0 {
		return m.renderOverlayFrame(boxW, title, m.theme.Muted.Render(truncate(m.tr.ExamPrep.Empty, innerW)))
	}

	idx := max(0, min(len(tracks)-1, o.trackIdx))
	tr := tracks[idx]
	mastered, _, totalTopics, pct := tr.MasteryStats()

	sub := fmt.Sprintf(
		m.tr.ExamPrep.HeaderFmt,
		tr.Title, tr.ExamType, tr.TargetScore, tr.MaxScore,
		mastered, totalTopics, pct, len(tr.Mocks),
	)
	if len(tracks) > 1 {
		sub = fmt.Sprintf("(%d/%d) %s", idx+1, len(tracks), sub)
	}
	header := title + "\n" + m.theme.RowNormal.Render(truncate(sub, innerW))

	var body strings.Builder
	// Mastery progress bar
	barW := min(28, max(10, innerW-18))
	filled := (pct * barW) / 100
	body.WriteString("  ")
	body.WriteString(m.theme.StatusOK.Render(strings.Repeat("█", filled) + strings.Repeat("░", barW-filled)))
	body.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %d%%", pct)))
	if tr.ExamDate != "" {
		days, ok := domain.DaysUntilDue(tr.ExamDate, m.now())
		body.WriteString("  •  ")
		body.WriteString(m.theme.Soon.Render(tr.ExamDate + " (" + m.tr.FormatCountdown(tr.ExamDate, days, ok) + ")"))
	}
	body.WriteString("\n\n")

	// Syllabus topics
	body.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.ExamPrep.TopicsSec, innerW)))
	body.WriteByte('\n')
	if len(tr.Topics) == 0 {
		body.WriteString(m.theme.Muted.Render("  " + m.tr.SubjectCard.EmptyNone))
		body.WriteByte('\n')
	} else {
		curT := max(0, min(len(tr.Topics)-1, o.topicCursor))
		start, end := visibleWindow(len(tr.Topics), curT, 7)
		for i := start; i < end; i++ {
			tp := tr.Topics[i]
			sel := i == curT
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			mark := m.tr.ExamPrep.TopicTodo
			mStyle := m.theme.Muted
			switch domain.NormalizeTopicStatus(tp.Status) {
			case domain.TopicStatusProgress:
				mark = m.tr.ExamPrep.TopicProgress
				mStyle = m.theme.Soon
			case domain.TopicStatusMastered:
				mark = m.tr.ExamPrep.TopicMastered
				mStyle = m.theme.StatusOK
			}
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(5, sel, &mStyle).Render(mark),
				m.theme.Cell(max(12, innerW-8), sel, nil).Render(truncate(tp.Title, max(10, innerW-10))),
			)
			body.WriteString(row)
			body.WriteByte('\n')
		}
	}

	// Mock attempts log + sparkline
	body.WriteByte('\n')
	body.WriteString(m.theme.SectionTitle.Render(truncate(m.tr.ExamPrep.MocksSec, innerW)))
	if len(tr.Mocks) > 0 && tr.MaxScore > 0 {
		vals100 := make([]int, len(tr.Mocks))
		for i, mk := range tr.Mocks {
			vals100[i] = (mk.ScaledScore * 10000) / tr.MaxScore
		}
		body.WriteString("   ")
		body.WriteString(m.theme.TierStyle(3).Render(Sparkline(vals100, domain.Scale100)))
	}
	body.WriteByte('\n')
	if len(tr.Mocks) == 0 {
		body.WriteString(m.theme.Muted.Render("  " + m.tr.SubjectCard.EmptyNone))
	} else {
		startM := max(0, len(tr.Mocks)-5)
		for i := len(tr.Mocks) - 1; i >= startM; i-- {
			mk := tr.Mocks[i]
			st := m.theme.Soon
			if mk.ScaledScore >= tr.TargetScore {
				st = m.theme.StatusOK
			}
			line := fmt.Sprintf("  %s  %d/%d", mk.Date, mk.ScaledScore, tr.MaxScore)
			if mk.RawScore > 0 {
				line += fmt.Sprintf(" (raw %d)", mk.RawScore)
			}
			if mk.DurationMin > 0 {
				line += fmt.Sprintf(" [%s]", m.tr.FormatDuration(mk.DurationMin))
			}
			if mk.Notes != "" {
				line += " — " + mk.Notes
			}
			body.WriteString(st.Render(truncate(line, innerW)))
			body.WriteByte('\n')
		}
	}

	return m.renderOverlayFrame(boxW, header, body.String())
}
