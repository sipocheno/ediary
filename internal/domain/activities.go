package domain

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

const (
	ActivityCatTutor    = "tutor"
	ActivityCatCourse   = "course"
	ActivityCatClub     = "club"
	ActivityCatOlympiad = "olympiad"
	ActivityCatSport    = "sport"
	ActivityCatOther    = "other"
)

// Activity represents a personal extracurricular activity (tutor, club, sport, olympiad prep, course)
// stored separately from synced school lessons so provider sync never overwrites or conflicts with it.
type Activity struct {
	ID           int       `json:"id"`
	SyncUID      string    `json:"sync_uid,omitempty"`
	AcademicYear string    `json:"academic_year"`
	Title        string    `json:"title"`
	Category     string    `json:"category"` // tutor | course | club | olympiad | sport | other
	Day          int       `json:"day"`      // 0=Mon..6=Sun
	StartTime    string    `json:"start_time"`
	EndTime      string    `json:"end_time,omitempty"`
	Location     string    `json:"location,omitempty"`
	Color        string    `json:"color,omitempty"`
	Notes        string    `json:"notes,omitempty"`
	Enabled      bool      `json:"enabled"`
	UpdatedAt    time.Time `json:"updated_at,omitzero"`
}

// ActivityInput holds validated fields for creating or updating an extracurricular activity.
type ActivityInput struct {
	AcademicYear string `json:"academic_year,omitempty"`
	Title        string `json:"title"`
	Category     string `json:"category,omitempty"`
	Day          int    `json:"day"`
	StartTime    string `json:"start_time"`
	EndTime      string `json:"end_time,omitempty"`
	Location     string `json:"location,omitempty"`
	Color        string `json:"color,omitempty"`
	Notes        string `json:"notes,omitempty"`
	Enabled      *bool  `json:"enabled,omitempty"`
}

// NormalizeActivityCategory returns a canonical activity category value.
func NormalizeActivityCategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ActivityCatTutor:
		return ActivityCatTutor
	case ActivityCatCourse:
		return ActivityCatCourse
	case ActivityCatClub:
		return ActivityCatClub
	case ActivityCatOlympiad:
		return ActivityCatOlympiad
	case ActivityCatSport:
		return ActivityCatSport
	default:
		return ActivityCatOther
	}
}

// DurationMin returns the activity length in minutes (defaults to 60 if EndTime is empty/invalid).
func (a Activity) DurationMin() int {
	sh, sm, ok1 := parseHHMM(a.StartTime)
	eh, em, ok2 := parseHHMM(a.EndTime)
	if !ok1 || !ok2 {
		return 60
	}
	diff := (eh*60 + em) - (sh*60 + sm)
	if diff <= 0 {
		return 60
	}
	return diff
}

func parseHHMM(s string) (int, int, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 5 || s[2] != ':' {
		return 0, 0, false
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' ||
		s[3] < '0' || s[3] > '9' || s[4] < '0' || s[4] > '9' {
		return 0, 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

func (d *Diary) nextActivityID() int {
	return nextIDFrom(&d.ids.activity, d.Activities, func(a Activity) int { return a.ID })
}

// ActivitiesForYear returns all extracurricular activities for year sorted by day and start time.
func (d *Diary) ActivitiesForYear(year string) []Activity {
	if strings.TrimSpace(year) == "" {
		year = d.ActiveYear()
	}
	out := make([]Activity, 0, len(d.Activities))
	for _, a := range d.Activities {
		if a.AcademicYear == year || a.AcademicYear == "" {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b Activity) int {
		if c := cmp.Compare(a.Day, b.Day); c != 0 {
			return c
		}
		if c := cmp.Compare(a.StartTime, b.StartTime); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// GetActivityByID returns the activity with the given ID if found.
func (d *Diary) GetActivityByID(id int) (Activity, bool) {
	for _, a := range d.Activities {
		if a.ID == id {
			return a, true
		}
	}
	return Activity{}, false
}

// AddActivity appends a new extracurricular activity and returns its ID.
func (d *Diary) AddActivity(in ActivityInput, now time.Time) int {
	now = resolveNow(now)
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return 0
	}
	year := d.ActiveYear()
	if strings.TrimSpace(in.AcademicYear) != "" {
		year = d.EnsureAcademicYear(in.AcademicYear, now)
	}
	day := in.Day
	if day < 0 || day > 6 {
		day = 0
	}
	start := strings.TrimSpace(in.StartTime)
	if _, _, ok := parseHHMM(start); !ok {
		start = "16:00"
	}
	end := strings.TrimSpace(in.EndTime)
	if _, _, ok := parseHHMM(end); !ok {
		// Default +60 min
		sh, sm, _ := parseHHMM(start)
		tot := sh*60 + sm + 60
		if tot >= 24*60 {
			tot = 23*60 + 59
		}
		end = twoDigit(tot/60) + ":" + twoDigit(tot%60)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	id := d.nextActivityID()
	d.Activities = append(d.Activities, Activity{
		ID:           id,
		AcademicYear: year,
		Title:        title,
		Category:     NormalizeActivityCategory(in.Category),
		Day:          day,
		StartTime:    start,
		EndTime:      end,
		Location:     strings.TrimSpace(in.Location),
		Color:        strings.TrimSpace(in.Color),
		Notes:        strings.TrimSpace(in.Notes),
		Enabled:      enabled,
		UpdatedAt:    now.UTC(),
	})
	d.touch(now)
	return id
}

// UpdateActivityByID updates an existing activity matching id and returns whether it existed.
func (d *Diary) UpdateActivityByID(id int, in ActivityInput, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Activities {
		if d.Activities[i].ID != id {
			continue
		}
		if t := strings.TrimSpace(in.Title); t != "" {
			d.Activities[i].Title = t
		}
		if in.Category != "" {
			d.Activities[i].Category = NormalizeActivityCategory(in.Category)
		}
		if in.Day >= 0 && in.Day <= 6 {
			d.Activities[i].Day = in.Day
		}
		if s := strings.TrimSpace(in.StartTime); s != "" {
			if _, _, ok := parseHHMM(s); ok {
				d.Activities[i].StartTime = s
			}
		}
		if e := strings.TrimSpace(in.EndTime); e != "" {
			if _, _, ok := parseHHMM(e); ok {
				d.Activities[i].EndTime = e
			}
		}
		d.Activities[i].Location = strings.TrimSpace(in.Location)
		d.Activities[i].Color = strings.TrimSpace(in.Color)
		d.Activities[i].Notes = strings.TrimSpace(in.Notes)
		if in.Enabled != nil {
			d.Activities[i].Enabled = *in.Enabled
		}
		d.Activities[i].UpdatedAt = now.UTC()
		d.touch(now)
		return true
	}
	return false
}

// DeleteActivityByID removes an activity by ID and records a sync tombstone.
func (d *Diary) DeleteActivityByID(id int, now time.Time) bool {
	now = resolveNow(now)
	for i := range d.Activities {
		if d.Activities[i].ID == id {
			uid := d.Activities[i].SyncUID
			d.Activities = slices.Delete(d.Activities, i, i+1)
			d.RecordTombstoneUID("activity", id, uid, now)
			d.touch(now)
			return true
		}
	}
	return false
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string([]byte{byte('0' + n/10), byte('0' + n%10)})
}
