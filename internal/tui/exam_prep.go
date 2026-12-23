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
	"ediary/internal/service"
)

type examPrepState struct {
	trackID     int
	topicCursor int
	mockCursor  int
	focusMocks  bool
}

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
	return m.openExamPrepOverlayWithState(examPrepState{trackID: trackID})
}

func (m *Model) openExamPrepOverlayWithState(st examPrepState) tea.Cmd {
	ov := &examPrepOverlay{
		topicCursor: max(0, st.topicCursor),
		mockCursor:  max(0, st.mockCursor),
		focusMocks:  st.focusMocks,
	}
	tracks := m.diary.FilterExamPrepTracks("")
	if st.trackID > 0 {
		for i, tr := range tracks {
			if tr.ID == st.trackID {
				ov.trackIdx = i
				break
			}
		}
	}
	ov.clamp(tracks)
	m.openOverlay(ov)
	return nil
}

func (o *examPrepOverlay) snapshot(tracks []domain.ExamPrepTrack) examPrepState {
	st := examPrepState{
		topicCursor: o.topicCursor,
		mockCursor:  o.mockCursor,
		focusMocks:  o.focusMocks,
	}
	if len(tracks) > 0 && o.trackIdx >= 0 && o.trackIdx < len(tracks) {
		st.trackID = tracks[o.trackIdx].ID
	}
	return st
}

func (m *Model) openExamPrepTrackForm(existing *domain.ExamPrepTrack, ret examPrepState) tea.Cmd {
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
		onCancel: func(m *Model) { m.openExamPrepOverlayWithState(ret) },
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
			nextState := ret
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					if !d.UpdateExamPrepTrackByID(editID, in, m.now()) {
						return "", errRecordNotFound
					}
					nextState.trackID = editID
					return fmt.Sprintf(m.tr.ExamPrep.StatusTrackUpd, title), nil
				}
				id := d.AddExamPrepTrack(in, m.now())
				nextState = examPrepState{trackID: id}
				return fmt.Sprintf(m.tr.ExamPrep.StatusAdded, title), nil
			})
			return m.openExamPrepOverlayWithState(nextState)
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openExamTopicForm(trackID int, existing *domain.ExamTopic, ret examPrepState) tea.Cmd {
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
			m.openExamPrepOverlayWithState(ret)
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			text := strings.TrimSpace(f.value("title"))
			if text == "" {
				m.setStatus(m.tr.Homework.ErrSubtaskEmpty, true)
				return f.focusByID("title")
			}
			nextState := ret
			nextState.trackID = trackID
			nextState.focusMocks = false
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
				if tr, ok := d.GetExamPrepTrackByID(trackID); ok && len(tr.Topics) > 0 {
					nextState.topicCursor = len(tr.Topics) - 1
				}
				return m.tr.ExamPrep.StatusTopicAdd, nil
			})
			return m.openExamPrepOverlayWithState(nextState)
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openMockAttemptForm(track domain.ExamPrepTrack, existing *domain.MockAttempt, ret examPrepState) tea.Cmd {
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
		dateIn.SetValue(m.now().Format("2006-01-02"))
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
		onCancel: func(m *Model) { m.openExamPrepOverlayWithState(ret) },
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
			rawVal := 0
			if rawStr := strings.TrimSpace(f.value("raw")); rawStr != "" {
				v, errR := strconv.Atoi(rawStr)
				if errR != nil || v < 0 {
					m.setStatus(m.tr.ExamPrep.ErrScore, true)
					return f.focusByID("raw")
				}
				rawVal = v
			}
			durVal := 0
			if durStr := strings.TrimSpace(f.value("dur")); durStr != "" {
				v, errD := strconv.Atoi(durStr)
				if errD != nil || v < 0 || v > 600 {
					m.setStatus(m.tr.Errors.MinutesRange, true)
					return f.focusByID("dur")
				}
				durVal = v
			}
			in := domain.MockAttemptInput{
				Date:        dateStr,
				RawScore:    rawVal,
				ScaledScore: scaled,
				DurationMin: durVal,
				Notes:       strings.TrimSpace(f.value("notes")),
			}
			nextState := ret
			nextState.trackID = track.ID
			nextState.focusMocks = true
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
				nextState.mockCursor = 0
				return fmt.Sprintf(m.tr.ExamPrep.StatusMockAdd, scaled, track.MaxScore), nil
			})
			return m.openExamPrepOverlayWithState(nextState)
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

func (o *examPrepOverlay) headerBlock(m Model, tracks []domain.ExamPrepTrack, innerW int) string {
	title := m.theme.SectionTitle.Render(truncate(m.tr.ExamPrep.Modal, innerW))
	if len(tracks) == 0 {
		return title
	}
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
	return title + "\n" + m.theme.RowNormal.Render(truncate(sub, innerW))
}

func (o *examPrepOverlay) rowLayout(m Model, tracks []domain.ExamPrepTrack) (topicY, topStart, topEnd, mockY, mkStart, mkEnd int) {
	boxW := m.boxWidth(94)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, tracks, innerW)
	bodyY := m.overlayBodyStartY(header)
	if len(tracks) == 0 {
		return bodyY, 0, 0, bodyY, 0, 0
	}
	tr := tracks[o.trackIdx]
	// Line 0: progress bar, Line 1: blank, Line 2: topics section title -> Line 3: first topic row.
	topicY = bodyY + 3
	topLines := 1
	if len(tr.Topics) > 0 {
		topStart, topEnd = visibleWindow(len(tr.Topics), o.topicCursor, 6)
		topLines = topEnd - topStart
	}
	// Blank line + mocks section title -> first mock row.
	mockY = topicY + topLines + 2
	if len(tr.Mocks) > 0 {
		mkStart, mkEnd = visibleWindow(len(tr.Mocks), o.mockCursor, 5)
	}
	return topicY, topStart, topEnd, mockY, mkStart, mkEnd
}

func (o *examPrepOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	tracks := m.diary.FilterExamPrepTracks("")
	o.clamp(tracks)
	st := o.snapshot(tracks)

	switch msg.String() {
	case "esc", "q", "P":
		m.closeOverlay()
	case "tab":
		o.focusMocks = !o.focusMocks
	case "a":
		return m.openExamPrepTrackForm(nil, st)
	case "e":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			return m.openExamPrepTrackForm(&tr, st)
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
					return m.openMockAttemptForm(tr, &mk, st)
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
	case "C":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if len(tr.Mocks) > 0 {
				mk := tr.Mocks[len(tr.Mocks)-1-o.mockCursor]
				return m.openReviewCardFormFromMock(tr, mk, st)
			}
		}
	case "r":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if o.focusMocks && len(tr.Mocks) > 0 {
				mk := tr.Mocks[len(tr.Mocks)-1-o.mockCursor]
				return m.openMockAttemptForm(tr, &mk, st)
			}
			if !o.focusMocks && len(tr.Topics) > 0 {
				tp := tr.Topics[o.topicCursor]
				return m.openExamTopicForm(tr.ID, &tp, st)
			}
		}
	case "t":
		if len(tracks) > 0 {
			return m.openExamTopicForm(tracks[o.trackIdx].ID, nil, st)
		}
	case "m":
		if len(tracks) > 0 {
			return m.openMockAttemptForm(tracks[o.trackIdx], nil, st)
		}
	case "S":
		if len(tracks) > 0 {
			return m.openMockTimerOverlay(tracks[o.trackIdx], st)
		}
	case "x":
		if len(tracks) > 0 {
			tr := tracks[o.trackIdx]
			if o.focusMocks {
				if len(tr.Mocks) > 0 {
					mkID := tr.Mocks[len(tr.Mocks)-1-o.mockCursor].ID
					if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
						if !d.DeleteMockAttempt(tr.ID, mkID, m.now()) {
							return "", errRecordNotFound
						}
						return m.tr.ExamPrep.StatusMockDel, nil
					}) && o.mockCursor > 0 && o.mockCursor >= len(tr.Mocks)-1 {
						o.mockCursor--
					}
				}
				break
			}
			if len(tr.Topics) > 0 && o.topicCursor < len(tr.Topics) {
				topID := tr.Topics[o.topicCursor].ID
				if m.commitUpdate(true, func(d *domain.Diary) (string, error) {
					if !d.DeleteExamTopic(tr.ID, topID, m.now()) {
						return "", errRecordNotFound
					}
					return m.tr.ExamPrep.StatusTopicCyc, nil
				}) && o.topicCursor > 0 && o.topicCursor >= len(tr.Topics)-1 {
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

func (o *examPrepOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *examPrepOverlay) SyncTheme(*Model)                  {}
func (o *examPrepOverlay) Footer(m Model) string             { return m.tr.ExamPrep.Footer }

func (o *examPrepOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft && msg.Button != tea.MouseRight {
		return nil
	}
	tracks := m.diary.FilterExamPrepTracks("")
	if len(tracks) == 0 {
		return nil
	}
	o.clamp(tracks)
	tr := tracks[o.trackIdx]
	topicY, topStart, topEnd, mockY, mkStart, mkEnd := o.rowLayout(*m, tracks)

	if rel := msg.Y - topicY; rel >= 0 && topStart+rel < topEnd {
		idx := topStart + rel
		already := !o.focusMocks && o.topicCursor == idx
		o.focusMocks = false
		o.topicCursor = idx
		if already || msg.Button == tea.MouseRight {
			topID := tr.Topics[idx].ID
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if _, ok := d.CycleExamTopicStatus(tr.ID, topID, m.now()); !ok {
					return "", errRecordNotFound
				}
				return m.tr.ExamPrep.StatusTopicCyc, nil
			})
		}
		return nil
	}

	if rel := msg.Y - mockY; rel >= 0 && mkStart+rel < mkEnd {
		idx := mkStart + rel
		already := o.focusMocks && o.mockCursor == idx
		o.focusMocks = true
		o.mockCursor = idx
		if already || msg.Button == tea.MouseRight {
			mk := tr.Mocks[len(tr.Mocks)-1-idx]
			return m.openMockAttemptForm(tr, &mk, o.snapshot(tracks))
		}
	}
	return nil
}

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

	if len(tracks) == 0 {
		return m.renderOverlayFrame(boxW, o.headerBlock(m, tracks, innerW), m.theme.Muted.Render(truncate(m.tr.ExamPrep.Empty, innerW)))
	}

	o.clamp(tracks)
	tr := tracks[o.trackIdx]
	_, _, _, pct := tr.MasteryStats()
	header := o.headerBlock(m, tracks, innerW)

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
			if len(mk.Mistakes) > 0 {
				line += fmt.Sprintf(" [err:%d]", len(mk.Mistakes))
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

// ── Live Mock Exam Timer & Mistake Logger ────────────────────────────────────

type mockTimerTickMsg struct {
	runID uint64
}

var mockTimerRunCounter uint64

func scheduleMockTimerTick(runID uint64) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		return mockTimerTickMsg{runID: runID}
	})
}

type mockTimerOverlay struct {
	track      domain.ExamPrepTrack
	ret        examPrepState
	runID      uint64
	running    bool
	startedAt  time.Time
	elapsedSec int
	mistakes   []domain.MockMistake
}

func (m *Model) openMockTimerOverlay(track domain.ExamPrepTrack, ret examPrepState) tea.Cmd {
	mockTimerRunCounter++
	ov := &mockTimerOverlay{
		track:     track,
		ret:       ret,
		runID:     mockTimerRunCounter,
		running:   true,
		startedAt: m.now(),
	}
	m.openOverlay(ov)
	return scheduleMockTimerTick(ov.runID)
}

func (o *mockTimerOverlay) currentElapsedSec(now time.Time) int {
	sec := o.elapsedSec
	if o.running && !o.startedAt.IsZero() {
		if d := int(now.Sub(o.startedAt).Seconds()); d > 0 {
			sec += d
		}
	}
	return max(0, sec)
}

func (o *mockTimerOverlay) pause(now time.Time) {
	if !o.running {
		return
	}
	o.elapsedSec = o.currentElapsedSec(now)
	o.running = false
	o.startedAt = time.Time{}
}

func (o *mockTimerOverlay) resume(now time.Time) tea.Cmd {
	if o.running {
		return nil
	}
	o.running = true
	o.startedAt = now
	return scheduleMockTimerTick(o.runID)
}

func (m *Model) openMockMistakeForm(ov *mockTimerOverlay) tea.Cmd {
	wasRunning := ov.running
	ov.pause(m.now())

	w, dark := m.inputWidth(), m.theme.IsDark
	topicIn := newTextInput(m.tr.ExamPrep.PhTopicTitle, 60, w, dark)
	noteIn := newTextInput(m.tr.ExamPrep.PhMistakeNote, 120, w, dark)

	restore := func(m *Model) tea.Cmd {
		m.openOverlay(ov)
		if wasRunning {
			return ov.resume(m.now())
		}
		return nil
	}

	form := &formOverlay{
		title: m.tr.ExamPrep.ModalMockMistake,
		fields: []formField{
			{id: "topic", label: m.tr.ExamPrep.LblMistakeTopic, input: topicIn},
			{id: "note", label: m.tr.ExamPrep.LblMistakeNote, input: noteIn},
		},
		onCancel: func(m *Model) { _ = restore(m) },
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			rawTopic := strings.TrimSpace(f.value("topic"))
			note := strings.TrimSpace(f.value("note"))
			if rawTopic == "" && note == "" {
				return f.focusByID("note")
			}
			var topicID int
			topicTitle := rawTopic
			if strings.HasPrefix(rawTopic, "#") {
				if id, err := strconv.Atoi(strings.TrimPrefix(rawTopic, "#")); err == nil {
					for _, tp := range ov.track.Topics {
						if tp.ID == id {
							topicID = tp.ID
							topicTitle = tp.Title
							break
						}
					}
				}
			} else if rawTopic != "" {
				for _, tp := range ov.track.Topics {
					if strings.EqualFold(tp.Title, rawTopic) {
						topicID = tp.ID
						topicTitle = tp.Title
						break
					}
				}
			}
			ov.mistakes = append(ov.mistakes, domain.MockMistake{
				TopicID:    topicID,
				TopicTitle: topicTitle,
				Note:       note,
			})
			return restore(m)
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openMockFinishForm(ov *mockTimerOverlay) tea.Cmd {
	now := m.now()
	elapsed := ov.currentElapsedSec(now)
	ov.pause(now)

	w, dark := m.inputWidth(), m.theme.IsDark
	rawIn := newTextInput("0", 5, w, dark)
	scaledIn := newTextInput(strconv.Itoa(ov.track.TargetScore), 5, w, dark)
	durIn := newTextInput("0", 4, w, dark)
	notesIn := newTextInput(m.tr.Forms.PhComment, 80, w, dark)
	cardsIn := newTextInput(m.tr.Forms.PhYesNo, 6, w, dark)
	focusIn := newTextInput(m.tr.Forms.PhYesNo, 6, w, dark)

	rawIn.SetValue("0")
	scaledIn.SetValue(strconv.Itoa(ov.track.TargetScore))
	durMin := 0
	if elapsed > 0 {
		durMin = max(1, (elapsed+59)/60)
	}
	durIn.SetValue(strconv.Itoa(durMin))
	cardsIn.SetValue(m.tr.Nav.YesWord)
	focusIn.SetValue(m.tr.Nav.YesWord)

	form := &formOverlay{
		title: fmt.Sprintf("%s (%s)", m.tr.ExamPrep.ModalMockRun, ov.track.Title),
		fields: []formField{
			{id: "raw", label: m.tr.ExamPrep.LblRawScore, input: rawIn},
			{id: "scaled", label: m.tr.ExamPrep.LblScaledScore, input: scaledIn},
			{id: "dur", label: m.tr.ExamPrep.LblDuration, input: durIn},
			{id: "notes", label: m.tr.Forms.LblComment, input: notesIn},
			{id: "cards", label: m.tr.ExamPrep.LblCreateCards, input: cardsIn},
			{id: "focus", label: m.tr.ExamPrep.LblLogFocus, input: focusIn},
		},
		onCancel: func(m *Model) { m.openOverlay(ov) },
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			scaled, errS := strconv.Atoi(strings.TrimSpace(f.value("scaled")))
			if errS != nil || scaled < 0 || scaled > ov.track.MaxScore {
				m.setStatus(m.tr.ExamPrep.ErrScore, true)
				return f.focusByID("scaled")
			}
			rawVal := 0
			if rs := strings.TrimSpace(f.value("raw")); rs != "" {
				v, errR := strconv.Atoi(rs)
				if errR != nil || v < 0 {
					m.setStatus(m.tr.ExamPrep.ErrScore, true)
					return f.focusByID("raw")
				}
				rawVal = v
			}
			durVal := durMin
			if ds := strings.TrimSpace(f.value("dur")); ds != "" {
				v, errD := strconv.Atoi(ds)
				if errD != nil || v < 0 || v > 600 {
					m.setStatus(m.tr.Errors.MinutesRange, true)
					return f.focusByID("dur")
				}
				durVal = v
			}
			createCards := parseYesNo(f.value("cards"))
			logFocus := parseYesNo(f.value("focus"))

			nextState := ov.ret
			nextState.trackID = ov.track.ID
			nextState.focusMocks = true
			if !m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				res, err := service.CompleteMockRun(d, service.CompleteMockRunRequest{
					TrackID:     ov.track.ID,
					Date:        m.now().Format("2006-01-02"),
					RawScore:    rawVal,
					ScaledScore: scaled,
					DurationMin: durVal,
					DurationSec: elapsed,
					Notes:       strings.TrimSpace(f.value("notes")),
					Mistakes:    ov.mistakes,
					CreateCards: createCards,
					LogFocus:    logFocus,
				}, m.now())
				if err != nil {
					return "", err
				}
				nextState.mockCursor = 0
				return fmt.Sprintf(m.tr.ExamPrep.StatusMockRunSaved, scaled, ov.track.MaxScore, res.CreatedCards, res.DemotedTopics), nil
			}) {
				return nil
			}
			return m.openExamPrepOverlayWithState(nextState)
		},
	}
	cmd := form.focusIndex(1)
	m.openOverlay(form)
	return cmd
}

func (o *mockTimerOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q":
		o.pause(m.now())
		return m.openExamPrepOverlayWithState(o.ret)
	case "space", " ", "p":
		if o.running {
			o.pause(m.now())
			return nil
		}
		return o.resume(m.now())
	case "m", "a":
		return m.openMockMistakeForm(o)
	case "x":
		if len(o.mistakes) > 0 {
			o.mistakes = o.mistakes[:len(o.mistakes)-1]
		}
	case "enter", "f":
		return m.openMockFinishForm(o)
	}
	return nil
}

func (o *mockTimerOverlay) UpdateMsg(m *Model, msg tea.Msg) tea.Cmd {
	tick, ok := msg.(mockTimerTickMsg)
	if !ok || tick.runID != o.runID || !o.running {
		return nil
	}
	return scheduleMockTimerTick(o.runID)
}

func (o *mockTimerOverlay) SyncTheme(*Model)                              {}
func (o *mockTimerOverlay) Footer(m Model) string                         { return m.tr.ExamPrep.TimerFooter }
func (o *mockTimerOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *mockTimerOverlay) HandleWheel(*Model, tea.MouseWheelMsg) tea.Cmd { return nil }

func (o *mockTimerOverlay) View(m Model) string {
	boxW := m.boxWidth(84)
	innerW := max(24, boxW-6)
	elapsed := o.currentElapsedSec(m.now())
	h := elapsed / 3600
	minVal := (elapsed % 3600) / 60
	sec := elapsed % 60
	clock := fmt.Sprintf("%02d:%02d:%02d", h, minVal, sec)

	stateLbl := m.tr.ExamPrep.TimerPaused
	stateStyle := m.theme.Soon
	if o.running {
		stateLbl = m.tr.ExamPrep.TimerRunning
		stateStyle = m.theme.StatusOK
	}

	header := m.theme.SectionTitle.Render(truncate(m.tr.ExamPrep.ModalMockRun, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf("%s • %s (%d/%d)", o.track.Title, o.track.Subject, o.track.TargetScore, o.track.MaxScore), innerW))

	var body strings.Builder
	body.WriteString("  " + stateStyle.Render(clock+"  ["+stateLbl+"]") + "\n\n")
	body.WriteString(m.theme.SectionTitle.Render(truncate(fmt.Sprintf(m.tr.ExamPrep.MistakesCountFmt, len(o.mistakes)), innerW)))
	body.WriteByte('\n')
	if len(o.mistakes) == 0 {
		body.WriteString(m.theme.Muted.Render("  "+m.tr.SubjectCard.EmptyNone) + "\n")
	} else {
		start := max(0, len(o.mistakes)-6)
		for i := start; i < len(o.mistakes); i++ {
			ms := o.mistakes[i]
			label := ms.Note
			if ms.TopicTitle != "" {
				if label != "" {
					label = "[" + ms.TopicTitle + "] " + label
				} else {
					label = "[" + ms.TopicTitle + "]"
				}
			}
			body.WriteString(lipgloss.NewStyle().Width(innerW).Render("  • "+label) + "\n")
		}
	}
	if len(o.track.Topics) > 0 {
		body.WriteByte('\n')
		var hints []string
		for i := 0; i < min(4, len(o.track.Topics)); i++ {
			hints = append(hints, fmt.Sprintf("#%d %s", o.track.Topics[i].ID, o.track.Topics[i].Title))
		}
		body.WriteString(m.theme.Muted.Render(truncate("  Topics: "+strings.Join(hints, " • "), innerW)))
	}
	return m.renderOverlayFrame(boxW, header, body.String())
}
