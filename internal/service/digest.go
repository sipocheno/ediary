package service

import (
	"fmt"
	"strings"
	"time"

	"ediary/internal/domain"
)

// IsInQuietHours reports whether now falls inside the configured HH:MM quiet-hours window.
// Handles overnight ranges such as 22:00 -> 07:30.
func IsInQuietHours(now time.Time, startHHMM, endHHMM string) bool {
	var sh, sm, eh, em int
	if _, err := fmt.Sscanf(strings.TrimSpace(startHHMM), "%d:%d", &sh, &sm); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(strings.TrimSpace(endHHMM), "%d:%d", &eh, &em); err != nil {
		return false
	}
	if sh < 0 || sh > 23 || sm < 0 || sm > 59 || eh < 0 || eh > 23 || em < 0 || em > 59 {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	start := sh*60 + sm
	end := eh*60 + em
	if start == end {
		return false
	}
	if start < end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}

// BuildTomorrowDigest builds a concise evening summary string for tomorrow's schedule,
// homework due tomorrow, and exams tomorrow.
func BuildTomorrowDigest(d *domain.Diary, now time.Time, lang string) string {
	if d == nil {
		return ""
	}
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	tomorrow := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	tomorrowStr := tomorrow.Format("2006-01-02")
	lessonsCount := len(d.EffectiveLessonsForDate(tomorrow))
	hwCount := 0
	for _, hw := range d.FilterHomeworks("", true) {
		if hw.DueDate == tomorrowStr {
			hwCount++
		}
	}
	var examTitles []string
	for _, ex := range d.FilterExams("", false, now) {
		if ex.Date == tomorrowStr {
			if ex.Subject != "" {
				examTitles = append(examTitles, ex.Subject)
			} else if ex.Title != "" {
				examTitles = append(examTitles, ex.Title)
			}
		}
	}

	ru := !strings.EqualFold(lang, "en")
	var parts []string
	if ru {
		parts = append(parts, fmt.Sprintf("%d %s", lessonsCount, ruLessonsWord(lessonsCount)))
		if hwCount > 0 {
			parts = append(parts, fmt.Sprintf("%d ДЗ", hwCount))
		}
		if len(examTitles) > 0 {
			parts = append(parts, "контрольная/экзамен: "+strings.Join(examTitles, ", "))
		}
		return "Завтра " + strings.Join(parts, ", ")
	}
	lessonWord := "lessons"
	if lessonsCount == 1 {
		lessonWord = "lesson"
	}
	parts = append(parts, fmt.Sprintf("%d %s", lessonsCount, lessonWord))
	if hwCount > 0 {
		parts = append(parts, fmt.Sprintf("%d homework", hwCount))
	}
	if len(examTitles) > 0 {
		parts = append(parts, "exam: "+strings.Join(examTitles, ", "))
	}
	return "Tomorrow: " + strings.Join(parts, ", ")
}

func ruLessonsWord(n int) string {
	rem100 := n % 100
	if rem100 >= 11 && rem100 <= 14 {
		return "уроков"
	}
	switch n % 10 {
	case 1:
		return "урок"
	case 2, 3, 4:
		return "урока"
	default:
		return "уроков"
	}
}
