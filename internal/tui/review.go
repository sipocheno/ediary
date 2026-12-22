package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/quickcmd"
	"ediary/internal/service"
)

type reviewOverlay struct {
	cardID    int
	revealed  bool
	browseAll bool
}

func (m *Model) openReviewOverlay() tea.Cmd {
	m.openOverlay(&reviewOverlay{})
	return nil
}

type reviewSourceRef struct {
	gradeID     int
	examID      int
	prepTrackID int
	mockID      int
	fromMock    bool
}

func (m *Model) openReviewCardForm(existing *domain.ReviewCard, prefillSubj, prefillPrompt string, src reviewSourceRef, onDone func(*Model) tea.Cmd) tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	subjIn := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	promptIn := newTextInput(m.tr.Review.PhPrompt, 160, w, dark)
	ansIn := newTextInput(m.tr.Review.PhAnswer, 200, w, dark)

	title := m.tr.Review.ModalAddCard
	editID := 0
	startFocus := 0
	if existing != nil {
		title = m.tr.Review.ModalEditCard
		editID = existing.ID
		subjIn.SetValue(existing.Subject)
		promptIn.SetValue(existing.Prompt)
		ansIn.SetValue(existing.Answer)
		startFocus = 1
	} else {
		if strings.TrimSpace(prefillSubj) != "" {
			subjIn.SetValue(prefillSubj)
			startFocus = 1
		} else if cur := m.currentSelectedSubject(); cur != "" {
			subjIn.SetValue(cur)
		}
		if strings.TrimSpace(prefillPrompt) != "" {
			promptIn.SetValue(prefillPrompt)
			startFocus = 2
		}
	}

	form := &formOverlay{
		title: title,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subjIn, isSubject: true},
			{id: "prompt", label: m.tr.Review.LblPrompt, input: promptIn},
			{id: "answer", label: m.tr.Review.LblAnswer, input: ansIn},
		},
		onCancel: func(m *Model) {
			if onDone != nil {
				onDone(m)
			} else {
				m.closeOverlay()
			}
		},
		onSubmit: func(m *Model, f *formOverlay) tea.Cmd {
			subj := quickcmd.ResolveSubjectCasing(f.value("subject"), m.diary.UniqueSubjects())
			if subj == "" {
				m.setStatus(m.tr.Errors.SubjectEmpty, true)
				return f.focusByID("subject")
			}
			prompt := strings.TrimSpace(f.value("prompt"))
			if prompt == "" {
				m.setStatus(m.tr.Review.ErrPromptEmpty, true)
				return f.focusByID("prompt")
			}
			ans := strings.TrimSpace(f.value("answer"))
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if editID > 0 {
					if !d.UpdateReviewCardByID(editID, domain.ReviewCardInput{
						Subject: subj,
						Prompt:  prompt,
						Answer:  ans,
					}, m.now()) {
						return "", errRecordNotFound
					}
					return m.tr.Review.StatusUpdated, nil
				}
				d.AddReviewCard(domain.ReviewCardInput{
					Subject:           subj,
					Prompt:            prompt,
					Answer:            ans,
					SourceGradeID:     src.gradeID,
					SourceExamID:      src.examID,
					SourcePrepTrackID: src.prepTrackID,
					SourceMockID:      src.mockID,
				}, m.now())
				if src.fromMock {
					return fmt.Sprintf(m.tr.ExamPrep.StatusCardFromMock, subj), nil
				}
				if src.gradeID > 0 || prefillPrompt != "" {
					return fmt.Sprintf(m.tr.Review.StatusFromEntry, subj), nil
				}
				return fmt.Sprintf(m.tr.Review.StatusAdded, subj), nil
			})
			if onDone != nil {
				return onDone(m)
			}
			m.closeOverlay()
			return nil
		},
	}
	cmd := form.focusIndex(startFocus)
	m.openOverlay(form)
	return cmd
}

func (m *Model) openReviewCardFormFromGrade(g domain.Grade, returnToCard bool) tea.Cmd {
	prompt := service.BuildReviewPromptFromGrade(m.diary, g)
	var onDone func(*Model) tea.Cmd
	if returnToCard {
		subj := g.Subject
		onDone = func(m *Model) tea.Cmd { return m.openSubjectCardOverlay(subj) }
	}
	return m.openReviewCardForm(nil, g.Subject, prompt, reviewSourceRef{gradeID: g.ID}, onDone)
}

func (m *Model) openReviewCardFormFromRemark(r domain.Remark, returnToRemarks bool) tea.Cmd {
	prompt := service.BuildReviewPromptFromRemark(r)
	var onDone func(*Model) tea.Cmd
	if returnToRemarks {
		remID := r.ID
		onDone = func(m *Model) tea.Cmd { return m.openRemarksOverlay(remID) }
	}
	return m.openReviewCardForm(nil, r.Subject, prompt, reviewSourceRef{}, onDone)
}

func (m *Model) openReviewCardFormFromMock(tr domain.ExamPrepTrack, mk domain.MockAttempt, ret examPrepState) tea.Cmd {
	prompt := service.BuildReviewPromptFromMock(tr, mk)
	return m.openReviewCardForm(
		nil,
		tr.Subject,
		prompt,
		reviewSourceRef{examID: tr.ExamID, prepTrackID: tr.ID, mockID: mk.ID, fromMock: true},
		func(m *Model) tea.Cmd { return m.openExamPrepOverlayWithState(ret) },
	)
}

func (m *Model) openReviewCardFormForSubject(subject string, returnToCard bool) tea.Cmd {
	var onDone func(*Model) tea.Cmd
	if returnToCard {
		onDone = func(m *Model) tea.Cmd { return m.openSubjectCardOverlay(subject) }
	}
	return m.openReviewCardForm(nil, subject, "", reviewSourceRef{}, onDone)
}

func (o *reviewOverlay) activeList(m Model) (list []domain.ReviewCard, dueCnt, totalCnt int) {
	now := m.now()
	all := m.diary.FilterReviewCards("", false, now)
	due := m.diary.FilterReviewCards("", true, now)
	if o.browseAll {
		return all, len(due), len(all)
	}
	return due, len(due), len(all)
}

func (o *reviewOverlay) currentCard(m Model) (card domain.ReviewCard, idx, listLen, dueCnt, totalCnt int, ok bool) {
	list, dueCnt, totalCnt := o.activeList(m)
	if len(list) == 0 {
		o.cardID = 0
		o.revealed = false
		return domain.ReviewCard{}, 0, 0, dueCnt, totalCnt, false
	}
	for i, c := range list {
		if c.ID == o.cardID {
			return c, i, len(list), dueCnt, totalCnt, true
		}
	}
	o.cardID = list[0].ID
	o.revealed = false
	return list[0], 0, len(list), dueCnt, totalCnt, true
}

func (o *reviewOverlay) stepBrowse(m Model, delta int) {
	o.browseAll = true
	all := m.diary.FilterReviewCards("", false, m.now())
	if len(all) == 0 {
		return
	}
	cur := 0
	for i, c := range all {
		if c.ID == o.cardID {
			cur = i
			break
		}
	}
	next := (cur + delta + len(all)) % len(all)
	o.cardID = all[next].ID
	o.revealed = false
}

func (o *reviewOverlay) rate(m *Model, cardID, rating int) {
	m.commitUpdate(true, func(d *domain.Diary) (string, error) {
		updated, ok := d.ReviewCardGradeSM2(cardID, rating, m.now())
		if !ok {
			return "", errRecordNotFound
		}
		return fmt.Sprintf(m.tr.Review.StatusRatedFmt, updated.IntervalDays, updated.NextReview), nil
	})
	o.cardID = 0
	o.revealed = false
}

func (o *reviewOverlay) headerBlock(m Model, dueCnt, totalCnt, innerW int) string {
	modeLbl := m.tr.Review.ModeDue
	if o.browseAll {
		modeLbl = m.tr.Review.ModeAll
	}
	return m.theme.SectionTitle.Render(truncate(m.tr.Review.Modal, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Review.HeaderFmt, dueCnt, totalCnt, modeLbl), innerW))
}

type ratingBtnSpan struct {
	rating int
	x0     int
	x1     int
	text   string
}

func (o *reviewOverlay) ratingButtons(m Model) ([]ratingBtnSpan, string) {
	items := []struct {
		r     int
		label string
		st    lipgloss.Style
	}{
		{1, "[" + m.tr.Review.RateAgain + "]", m.theme.Urgent.Padding(0, 1)},
		{2, "[" + m.tr.Review.RateHard + "]", m.theme.Soon.Padding(0, 1)},
		{3, "[" + m.tr.Review.RateGood + "]", m.theme.TierStyle(2).Padding(0, 1)},
		{4, "[" + m.tr.Review.RateEasy + "]", m.theme.StatusOK.Padding(0, 1)},
	}
	x := layoutLeftPad + 3
	spans := make([]ratingBtnSpan, 0, len(items))
	parts := make([]string, 0, len(items)*2)
	for i, it := range items {
		if i > 0 {
			parts = append(parts, " ")
			x++
		}
		rendered := it.st.Render(it.label)
		w := lipgloss.Width(rendered)
		spans = append(spans, ratingBtnSpan{rating: it.r, x0: x, x1: x + w, text: rendered})
		parts = append(parts, rendered)
		x += w
	}
	return spans, lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (o *reviewOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	card, _, _, _, _, hasCard := o.currentCard(*m)

	switch msg.String() {
	case "esc", "q", "E":
		m.closeOverlay()
	case "tab":
		o.browseAll = !o.browseAll
		o.cardID = 0
		o.revealed = false
	case "left", "h":
		o.stepBrowse(*m, -1)
	case "right", "l":
		o.stepBrowse(*m, 1)
	case "a":
		return m.openReviewCardForm(nil, "", "", reviewSourceRef{}, func(m *Model) tea.Cmd { return m.openReviewOverlay() })
	case "r":
		if hasCard {
			cp := card
			browse := o.browseAll
			return m.openReviewCardForm(&cp, "", "", reviewSourceRef{}, func(m *Model) tea.Cmd {
				m.openOverlay(&reviewOverlay{cardID: cp.ID, browseAll: browse})
				return nil
			})
		}
	case "space", " ", "enter":
		if hasCard {
			o.revealed = !o.revealed
		}
	case "1":
		if hasCard && o.revealed {
			o.rate(m, card.ID, 1)
		}
	case "2":
		if hasCard && o.revealed {
			o.rate(m, card.ID, 2)
		}
	case "3":
		if hasCard && o.revealed {
			o.rate(m, card.ID, 3)
		}
	case "4":
		if hasCard && o.revealed {
			o.rate(m, card.ID, 4)
		}
	case "d", "delete":
		if hasCard {
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				if !d.DeleteReviewCardByID(card.ID, m.now()) {
					return "", errRecordNotFound
				}
				return m.tr.Review.StatusDeleted, nil
			})
			o.cardID = 0
			o.revealed = false
		}
	}
	return nil
}

func (o *reviewOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd { return nil }
func (o *reviewOverlay) SyncTheme(*Model)                  {}
func (o *reviewOverlay) Footer(m Model) string             { return m.tr.Review.Footer }

func (o *reviewOverlay) HandleWheel(m *Model, msg tea.MouseWheelMsg) tea.Cmd {
	switch msg.Button {
	case tea.MouseWheelUp:
		o.stepBrowse(*m, -1)
	case tea.MouseWheelDown:
		o.stepBrowse(*m, 1)
	}
	return nil
}

func (o *reviewOverlay) HandleClick(m *Model, msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	card, _, _, dueCnt, totalCnt, hasCard := o.currentCard(*m)
	if !hasCard {
		return nil
	}
	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)
	header := o.headerBlock(*m, dueCnt, totalCnt, innerW)
	bodyY := m.overlayBodyStartY(header)

	if !o.revealed {
		if msg.Y >= bodyY {
			o.revealed = true
		}
		return nil
	}

	promptBlock := lipgloss.NewStyle().Width(innerW).Render(m.theme.RowNormal.Render(card.Prompt))
	ans := card.Answer
	if ans == "" {
		ans = "—"
	}
	ansBlock := lipgloss.NewStyle().Width(innerW).Render(m.theme.StatusOK.Render(ans))
	// body layout: badge(1) + blank(1) + promptLbl(1) + promptH + blank(1) + ansLbl(1) + ansH + blank(1) = rateRow
	rateRowY := bodyY + 5 + lipgloss.Height(promptBlock) + lipgloss.Height(ansBlock) + 1
	if msg.Y == rateRowY {
		spans, _ := o.ratingButtons(*m)
		for _, sp := range spans {
			if msg.X >= sp.x0 && msg.X < sp.x1 {
				o.rate(m, card.ID, sp.rating)
				return nil
			}
		}
	}
	return nil
}

func (o *reviewOverlay) View(m Model) string {
	card, idx, listLen, dueCnt, totalCnt, hasCard := o.currentCard(m)
	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)
	header := o.headerBlock(m, dueCnt, totalCnt, innerW)

	if totalCnt == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Review.Empty, innerW)))
	}
	if !hasCard {
		return m.renderOverlayFrame(boxW, header, m.theme.StatusOK.Render(truncate(m.tr.Review.AllCaughtUp, innerW)))
	}

	var b strings.Builder
	b.WriteString(m.theme.PeriodBadge.Render(card.Subject))
	b.WriteString("  ")
	if o.browseAll {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf(m.tr.Review.BrowseCardFmt, idx+1, listLen, card.NextReview)))
	} else {
		b.WriteString(m.theme.Muted.Render(fmt.Sprintf("EF %.2f • rep %d • int %dd", card.EaseFactor, card.Repetitions, card.IntervalDays)))
	}
	b.WriteString("\n\n")

	b.WriteString(m.theme.SectionTitle.Render(m.tr.Review.PromptLabel))
	b.WriteByte('\n')
	b.WriteString(lipgloss.NewStyle().Width(innerW).Render(m.theme.RowNormal.Render(card.Prompt)))
	b.WriteString("\n\n")

	if !o.revealed {
		b.WriteString(m.theme.Soon.Render(truncate(m.tr.Review.RevealHint, innerW)))
	} else {
		b.WriteString(m.theme.SectionTitle.Render(m.tr.Review.AnswerLabel))
		b.WriteByte('\n')
		ans := card.Answer
		if ans == "" {
			ans = "—"
		}
		b.WriteString(lipgloss.NewStyle().Width(innerW).Render(m.theme.StatusOK.Render(ans)))
		b.WriteString("\n\n")
		_, btnRow := o.ratingButtons(m)
		b.WriteString(btnRow)
	}

	return m.renderOverlayFrame(boxW, header, b.String())
}
