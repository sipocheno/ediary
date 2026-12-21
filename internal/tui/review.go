package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"ediary/internal/domain"
	"ediary/internal/quickcmd"
)

type reviewOverlay struct {
	cardID   int
	revealed bool
}

func (m *Model) openReviewOverlay() tea.Cmd {
	m.openOverlay(&reviewOverlay{})
	return nil
}

func (m *Model) openAddReviewCardForm() tea.Cmd {
	w, dark := m.inputWidth(), m.theme.IsDark
	subjIn := newTextInput(m.tr.Forms.PhSubject, 40, w, dark)
	if cur := m.currentSelectedSubject(); cur != "" {
		subjIn.SetValue(cur)
	}
	promptIn := newTextInput(m.tr.Review.PhPrompt, 160, w, dark)
	ansIn := newTextInput(m.tr.Review.PhAnswer, 200, w, dark)

	form := &formOverlay{
		title: m.tr.Review.ModalAddCard,
		fields: []formField{
			{id: "subject", label: m.tr.Forms.LblSubject, input: subjIn, isSubject: true},
			{id: "prompt", label: m.tr.Review.LblPrompt, input: promptIn},
			{id: "answer", label: m.tr.Review.LblAnswer, input: ansIn},
		},
		onCancel: func(m *Model) { m.openReviewOverlay() },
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
			m.commitUpdate(true, func(d *domain.Diary) (string, error) {
				d.AddReviewCard(domain.ReviewCardInput{
					Subject: subj,
					Prompt:  prompt,
					Answer:  strings.TrimSpace(f.value("answer")),
				}, m.now())
				return fmt.Sprintf(m.tr.Review.StatusAdded, subj), nil
			})
			return m.openReviewOverlay()
		},
	}
	cmd := form.focusIndex(0)
	m.openOverlay(form)
	return cmd
}

func (o *reviewOverlay) currentCard(m Model) (domain.ReviewCard, int, int, bool) {
	now := m.now()
	all := m.diary.FilterReviewCards("", false, now)
	due := m.diary.FilterReviewCards("", true, now)
	if len(due) == 0 {
		o.cardID = 0
		o.revealed = false
		return domain.ReviewCard{}, 0, len(all), false
	}
	for _, c := range due {
		if c.ID == o.cardID {
			return c, len(due), len(all), true
		}
	}
	o.cardID = due[0].ID
	o.revealed = false
	return due[0], len(due), len(all), true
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

func (o *reviewOverlay) UpdateKey(m *Model, msg tea.KeyPressMsg) tea.Cmd {
	card, _, _, hasDue := o.currentCard(*m)

	switch msg.String() {
	case "esc", "q", "E":
		m.closeOverlay()
	case "a":
		return m.openAddReviewCardForm()
	case "space", " ", "enter":
		if hasDue && !o.revealed {
			o.revealed = true
		}
	case "1":
		if hasDue && o.revealed {
			o.rate(m, card.ID, 1)
		}
	case "2":
		if hasDue && o.revealed {
			o.rate(m, card.ID, 2)
		}
	case "3":
		if hasDue && o.revealed {
			o.rate(m, card.ID, 3)
		}
	case "4":
		if hasDue && o.revealed {
			o.rate(m, card.ID, 4)
		}
	case "d", "delete":
		if hasDue {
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

func (o *reviewOverlay) UpdateMsg(*Model, tea.Msg) tea.Cmd             { return nil }
func (o *reviewOverlay) HandleClick(*Model, tea.MouseClickMsg) tea.Cmd { return nil }
func (o *reviewOverlay) HandleWheel(*Model, tea.MouseWheelMsg) tea.Cmd { return nil }
func (o *reviewOverlay) SyncTheme(*Model)                              {}
func (o *reviewOverlay) Footer(m Model) string                         { return m.tr.Review.Footer }

func (o *reviewOverlay) View(m Model) string {
	card, dueCnt, totalCnt, hasDue := o.currentCard(m)
	boxW := m.boxWidth(86)
	innerW := max(24, boxW-6)

	header := m.theme.SectionTitle.Render(truncate(m.tr.Review.Modal, innerW)) + "\n" +
		m.theme.Muted.Render(truncate(fmt.Sprintf(m.tr.Review.HeaderFmt, dueCnt, totalCnt), innerW))

	if totalCnt == 0 {
		return m.renderOverlayFrame(boxW, header, m.theme.Muted.Render(truncate(m.tr.Review.Empty, innerW)))
	}
	if !hasDue {
		return m.renderOverlayFrame(boxW, header, m.theme.StatusOK.Render(truncate(m.tr.Review.AllCaughtUp, innerW)))
	}

	var b strings.Builder
	b.WriteString(m.theme.PeriodBadge.Render(card.Subject))
	b.WriteString("  ")
	b.WriteString(m.theme.Muted.Render(fmt.Sprintf("EF %.2f • rep %d • int %dd", card.EaseFactor, card.Repetitions, card.IntervalDays)))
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
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top,
			m.theme.Urgent.Padding(0, 1).Render("["+m.tr.Review.RateAgain+"]"), " ",
			m.theme.Soon.Padding(0, 1).Render("["+m.tr.Review.RateHard+"]"), " ",
			m.theme.TierStyle(2).Padding(0, 1).Render("["+m.tr.Review.RateGood+"]"), " ",
			m.theme.StatusOK.Padding(0, 1).Render("["+m.tr.Review.RateEasy+"]"),
		))
	}

	return m.renderOverlayFrame(boxW, header, b.String())
}
