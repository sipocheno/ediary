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
	mockCursor  int
	focusMocks  bool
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

func (m *Model) openExamPrepTrackForm(existing *domain.ExamPrepTrack) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	subjIn := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	titleIn := newTextInput(m.tr.ExamPrep.PhTrackTitle, 60, w, dark)
	typeIn := newTextInput(m.tr.ExamPrep.PhExamType, 20, w, dark)
	targetIn := newTextInput(m.tr.ExamPrep.PhScore, 4, w, dark)
	maxIn := newTextInput("100", 4, w, dark)
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)

	modalTitle := m.tr.ExamPrep.ModalAddTrack
	editID := 0
	if existing != nil {
		modalTitle = m.tr.ExamPrep.ModalEditTrack
		editID = existing.ID
		subjIn.SetValue(existing.Subject)
		titleIn.SetValue(existing.Title)
		typeIn.SetValue(existing.ExamType)
		targetIn.SetValue(strconv.Itoa(existing.TargetScore))
		maxIn.SetValue(strconv.Itoa(existing.MaxScore))
		dateIn.SetValue(existing.ExamDate)
	} else {
		if cur := m.currentSelectedSubject(); cur != "" {
			subjIn.SetValue(cur)
		}
		if m.tr.LangCode == "en" {
			typeIn.SetValue("Exam")
		} else {
			typeIn.SetValue("ЕГЭ")
		}
		targetIn.SetValue("90")
		maxIn.SetValue("100")
	}

	form := &formOverlay{
		title: modalTitle,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subjIn, isSubject: true},
			{id: "title", label: m.tr.ExamPrep.LblTrackTitle, input: titleIn},
			{id: "type", label: m.tr.ExamPrep.LblExamType, input: typeIn},
			{id: "target", label: m.tr.ExamPrep.LblTargetScore, input: targetIn},
			{id: "max", label: m.tr.ExamPrep.LblMaxScore, input: maxIn},
			{id: "date", label: m.tr.Forms.LblDate, input: dateIn},
		},
		onCancel: func(m *Model) { m.openExamPrepOverlayFor(editID) },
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
			in := domain.ExamPrepTrackInput{
				Subject:     subj,
				Title:       title,
				ExamType:    strings.TrimSpace(f.value("type")),
				TargetScore: targetSc,
				MaxScore:    maxSc,
				ExamDate:    dateStr,
			}
			targetID := editID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					if !d.UpdateExamPrepTrackByID(editID, in, m.now()) {
						return "", errRecordNotFound
					}
					return fmt.Sprintf(m.tr.ExamPrep.StatusTrackUpd, title), nil
				}
				targetID = d.AddExamPrepTrack(in, m.now())
				return fmt.Sprintf(m.tr.ExamPrep.StatusAdded, title), nil
			})
			return m.openExamPrepOverlayFor(targetID)
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openExamTopicForm(trackID int, existing *domain.ExamTopic) tea.Cmd {
	ti := newTextInput(m.tr.ExamPrep.PhTopicTitle, 80, m.inputWidth(), m.theme.IsDark)
	title := m.tr.ExamPrep.ModalAddTopic
	editTopicID := 0
	if existing != nil {
		title = m.tr.ExamPrep.ModalEditTopic
		editTopicID = existing.ID
		ti.SetValue(existing.Title)
		ti.CursorEnd()
	}

	form := &formOverlay{
		title:  title,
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
				if editTopicID > 0 {
					if !d.UpdateExamTopicTitle(trackID, editTopicID, text, m.now()) {
						return "", errRecordNotFound
					}
					return m.tr.ExamPrep.StatusTopicUpd, nil
				}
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

func (m *Model) openMockAttemptForm(track domain.ExamPrepTrack, existing *domain.MockAttempt) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	dateIn := newTextInput(m.tr.Forms.PhDate, 10, w, dark)
	rawIn := newTextInput("0", 5, w, dark)
	scaledIn := newTextInput(strconv.Itoa(track.TargetScore), 5, w, dark)
	durIn := newTextInput("180", 4, w, dark)
	notesIn := newTextInput(m.tr.Forms.PhComment, 80, w, dark)

	modalTitle := m.tr.ExamPrep.ModalAddMock
	editMockID := 0
	startFocus := 2
	if existing != nil {
		modalTitle = m.tr.ExamPrep.ModalEditMock
		editMockID = existing.ID
		dateIn.SetValue(existing.Date)
		rawIn.SetValue(strconv.Itoa(existing.RawScore))
		scaledIn.SetValue(strconv.Itoa(existing.ScaledScore))
		if existing.DurationMin > 0 {
			durIn.SetValue(strconv.Itoa(existing.DurationMin))
		}
		notesIn.SetValue(existing.Notes)
		startFocus = 0
	} else {
		dateIn.SetValue(m.now().In(time.Local).Format("2006-01-02"))
		rawIn.SetValue("0")
	}

	form := &formOverlay{
		title: modalTitle,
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
			in := domain.MockAttemptInput{
				Date:        dateStr,
				RawScore:    max(0, rawVal),
				ScaledScore: scaled,
				DurationMin: max(0, min(600, durVal)),
				Notes:       strings.TrimSpace(f.value("notes")),
			}
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editMockID > 0 {
					if !d.UpdateMockAttempt(track.ID, editMockID, in, m.now()) {
						return "", errRecordNotFound
					}
					return fmt.Sprintf(m.tr.ExamPrep.StatusMockUpd, scaled, track.MaxScore), nil
				}
				if _, ok := d.AddMockAttempt(track.ID, in, m.now()); !ok {
					return "", errRecordNotFound
				}
				return fmt.Sprintf(m.tr.ExamPrep.StatusMockAdd, scaled, track.MaxScore), nil
			})
			return m.openExamPrepOverlayFor(track.ID)
		},
	}
	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

func (o *examPrepOverlay) clamp(tracks []domain.ExamPrepTrack) {
	if len(tracks) == 0 {
		o.trackIdx, o.topicCursor, o.mockCursor = 0, 0, 0
		return
	}
	o.trackIdx = max(0, min(len(tracks)-1, o.trackIdx))
	tr := tracks[o.trackIdx]
	if len(tr.Topics) == 0 {
		o.topicCursor = 0
	} else {
		o.topicCursor = max(0, min(len(tr.Topics)-1, o.topicCursor))
	}
	if len(tr.Mocks) == 0 {
		o.mockCursor = 0
	} else {
		o.mockCursor = max(0, min(len(tr.Mocks)-1, o.mockCursor))
	}
}

func (o *examPrepOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	tracks := m.diary.FilterExamPrepTracks("")
	o.clamp(tracks)

	switch msg.String() {
	case "esc", "q", "P":
		m.closeOverlay()
	case "tab":
		o.focusMocks = !o.focusMocks
	case "a":
		return m.openExamPrepTrackForm(nil)
	case "e":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			return m.openExamPrepTrackForm(&tr)
		}
	case "left", "h":
		if len(tracks) > 1 {
			o.trackIdx = (o.trackIdx + len(tracks) - 1) % len(tracks)
			o.topicCursor = 0
			o.mockCursor = 0
		}
	case "right", "l":
		if len(tracks) > 1 {
			o.trackIdx = (o.trackIdx + 1) % len(tracks)
			o.topicCursor = 0
			o.mockCursor = 0
		}
	case "up", "k":
		if o.focusMocks {
			if o.mockCursor > 0 {
				o.mockCursor--
			}
		} else if o.topicCursor > 0 {
			o.topicCursor--
		}
	case "down", "j":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if o.focusMocks {
				if o.mockCursor < len(tr.Mocks)-1 {
					o.mockCursor++
				}
			} else if o.topicCursor < len(tr.Topics)-1 {
				o.topicCursor++
			}
		}
	case "space", " ", "enter":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if o.focusMocks {
				if len(tr.Mocks) > 0 {
					mk := tr.Mocks[len(tr.Mocks)-1-o.mockCursor]
					return m.openMockAttemptForm(tr, &mk)
				}
				break
			}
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
	case "r":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if o.focusMocks && len(tr.Mocks) > 0 {
				mk := tr.Mocks[len(tr.Mocks)-1-o.mockCursor]
				return m.openMockAttemptForm(tr, &mk)
			}
			if !o.focusMocks && len(tr.Topics) > 0 {
				tp := tr.Topics[o.topicCursor]
				return m.openExamTopicForm(tr.ID, &tp)
			}
		}
	case "t":
		if len(tracks) > 0 {
			return m.openExamTopicForm(tracks[o.trackIdx].ID, nil)
		}
	case "m":
		if len(tracks) > 0 {
			return m.openMockAttemptForm(tracks[o.trackIdx], nil)
		}
	case "x":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if o.focusMocks {
				if len(tr.Mocks) > 0 {
					mkID := tr.Mocks[len(tr.Mocks)-1-o.mockCursor].ID
					m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.DeleteMockAttempt(tr.ID, mkID, m.now()) {
							return "", errRecordNotFound
						}
						return m.tr.ExamPrep.StatusMockDel, nil
					})
					if o.mockCursor > 0 && o.mockCursor >= len(tr.Mocks)-1 {
						o.mockCursor--
					}
				}
				break
			}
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
			o.mockCursor = 0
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
	o.clamp(tracks)
	tr := tracks[o.trackIdx]
	switch msg.Button {
	case tea.MouseWheelUp:
		if o.focusMocks {
			if o.mockCursor > 0 {
				o.mockCursor--
			}
		} else if o.topicCursor > 0 {
			o.topicCursor--
		}
	case tea.MouseWheelDown:
		if o.focusMocks {
			if o.mockCursor < len(tr.Mocks)-1 {
				o.mockCursor++
			}
		} else if o.topicCursor < len(tr.Topics)-1 {
			o.topicCursor++
		}
	}
	return nil
}

func (o *examPrepOverlay) View(m Model) string {
	tracks := m.diary.FilterExamPrepTracks("")
	boxW := m.boxWidth(94)
	innerW := max(24, boxW-6)

	title := m.theme.SectionTitle.Render(truncate(m.tr.ExamPrep.Modal, innerW))
	if len(tracks) == 0 {
		return m.renderOverlayFrame(boxW, title, m.theme.Muted.Render(truncate(m.tr.ExamPrep.Empty, innerW)))
	}

	o.clamp(tracks)
	tr := tracks[o.trackIdx]
	mastered, _, totalTopics, pct := tr.MasteryStats()

	sub := fmt.Sprintf(
		m.tr.ExamPrep.HeaderFmt,
		tr.Title, tr.ExamType, tr.TargetScore, tr.MaxScore,
		mastered, totalTopics, pct, len(tr.Mocks),
	)
	if len(tracks) > 1 {
		sub = fmt.Sprintf("(%d/%d) %s", o.trackIdx+1, len(tracks), sub)
	}
	header := title + "\n" + m.theme.RowNormal.Render(truncate(sub, innerW))

	var body strings.Builder
	barW := min(32, max(10, innerW-22))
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

	topSecTitle := m.tr.ExamPrep.TopicsSec
	if !o.focusMocks {
		topSecTitle = "▸ " + topSecTitle
	}
	body.WriteString(m.theme.SectionTitle.Render(truncate(topSecTitle, innerW)))
	body.WriteByte('\n')
	if len(tr.Topics) == 0 {
		body.WriteString(m.theme.Muted.Render("  " + m.tr.SubjectCard.EmptyNone))
		body.WriteByte('\n')
	} else {
		start, end := visibleWindow(len(tr.Topics), o.topicCursor, 6)
		for i := start; i < end; i++ {
			tp := tr.Topics[i]
			sel := !o.focusMocks && i == o.topicCursor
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

	body.WriteByte('\n')
	mockSecTitle := m.tr.ExamPrep.MocksSec
	if o.focusMocks {
		mockSecTitle = "▸ " + mockSecTitle
	}
	body.WriteString(m.theme.SectionTitle.Render(truncate(mockSecTitle, max(14, innerW-12))))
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
		// Show newest mocks first.
		startM, endM := visibleWindow(len(tr.Mocks), o.mockCursor, 5)
		for dispIdx := startM; dispIdx < endM; dispIdx++ {
			mk := tr.Mocks[len(tr.Mocks)-1-dispIdx]
			sel := o.focusMocks && dispIdx == o.mockCursor
			prefix := "  "
			if sel {
				prefix = "▸ "
			}
			st := m.theme.Soon
			if mk.ScaledScore >= tr.TargetScore {
				st = m.theme.StatusOK
			}
			line := fmt.Sprintf("%s  %d/%d", mk.Date, mk.ScaledScore, tr.MaxScore)
			if mk.RawScore > 0 {
				line += fmt.Sprintf(" (raw %d)", mk.RawScore)
			}
			if mk.DurationMin > 0 {
				line += fmt.Sprintf(" [%s]", m.tr.FormatDuration(mk.DurationMin))
			}
			if mk.Notes != "" {
				line += " — " + mk.Notes
			}
			row := lipgloss.JoinHorizontal(lipgloss.Top,
				m.theme.Cell(2, sel, nil).Render(prefix),
				m.theme.Cell(max(12, innerW-3), sel, &st).Render(truncate(line, max(10, innerW-5))),
			)
			body.WriteString(row)
			body.WriteByte('\n')
		}
	}

	return m.renderOverlayFrame(boxW, header, body.String())
}
