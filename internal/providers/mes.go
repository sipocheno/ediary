package providers

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"ediary/internal/domain"
)

const (
	// DefaultMESBaseURL is the Moscow MES contour (school.mos.ru).
	DefaultMESBaseURL = "https://school.mos.ru"
	// DefaultMOSRegMESBaseURL is the Moscow Region contour (myschool.mosreg.ru).
	DefaultMOSRegMESBaseURL = "https://myschool.mosreg.ru"
)

// MESProvider implements integration with "Моя школа" / МЭШ (Moscow, Moscow Region, and custom contours).
type MESProvider struct {
	mu      sync.RWMutex
	baseURL string
	client  *http.Client
}

// NewMESProvider creates an active MES provider targeting baseURL (defaults to school.mos.ru).
func NewMESProvider(baseURL string) *MESProvider {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultMESBaseURL
	}
	return &MESProvider{
		baseURL: base,
		client: &http.Client{
			Timeout: 25 * time.Second,
		},
	}
}

// SetBaseURL switches contour URL (school.mos.ru / myschool.mosreg.ru / custom regional URL).
func (p *MESProvider) SetBaseURL(raw string) {
	b := strings.TrimRight(strings.TrimSpace(raw), "/")
	if b != "" {
		p.mu.Lock()
		p.baseURL = b
		p.mu.Unlock()
	}
}

func (p *MESProvider) getBaseURL() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.baseURL
}

func (p *MESProvider) Descriptor() ProviderDescriptor {
	return ProviderDescriptor{
		ID:           ProviderMES,
		Status:       StatusActive,
		PortalURL:    DefaultMESBaseURL,
		LoginURL:     p.getBaseURL() + "/",
		SupportsESIA: true,
		SupportsCSV:  true,
		Name: map[string]string{
			"ru": "Моя школа / МЭШ",
			"en": "My School / MES",
		},
		ShortName: map[string]string{
			"ru": "МЭШ",
			"en": "MES",
		},
		Regions: map[string]string{
			"ru": "Москва (school.mos.ru), МО (myschool.mosreg.ru) и регионы",
			"en": "Moscow (school.mos.ru), Moscow Region & custom MES portals",
		},
		Description: map[string]string{
			"ru": "Автоматическая загрузка оценок с весами, итоговых оценок, периодов, ДЗ с вложениями и расписания.",
			"en": "Automatic sync for weighted grades, final grades, periods, homework with attachments, and schedule.",
		},
	}
}

func (p *MESProvider) getJSON(ctx context.Context, sess Session, path string, query url.Values) (jsontext.Value, error) {
	tok := strings.TrimSpace(sess.Token)
	if tok == "" {
		return nil, ErrSessionExpired
	}
	if IsJWTExpired(tok, time.Now(), 30*time.Second) {
		return nil, ErrSessionExpired
	}
	u, err := url.Parse(p.getBaseURL())
	if err != nil {
		return nil, err
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Auth-Token", tok)
	if sess.Cookies != "" {
		req.Header.Set("Cookie", sess.Cookies)
	}
	if sess.UserAgent != "" {
		req.Header.Set("User-Agent", sess.UserAgent)
	}
	hc := p.client
	if hc == nil {
		hc = &http.Client{Timeout: 25 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrSessionExpired
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, ErrRateLimited
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("mes %s returned HTTP %d", path, resp.StatusCode)
	}
	if !jsontext.Value(body).IsValid() {
		return nil, fmt.Errorf("mes %s returned non-JSON response", path)
	}
	return jsontext.Value(body), nil
}

func (p *MESProvider) ListProfiles(ctx context.Context, sess Session, _ OnSessionUpdate) ([]ExternalProfile, error) {
	raw, err := p.getJSON(ctx, sess, "/api/family/web/v1/profile", nil)
	if err != nil {
		return nil, err
	}
	return parseMESProfiles(raw)
}

func (p *MESProvider) FetchBundle(ctx context.Context, profile ExternalProfile, opts FetchOptions) (SyncBundle, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	dateFrom := opts.DateFrom
	dateTo := opts.DateTo
	if dateFrom.IsZero() {
		y := now.Year()
		if now.Month() < time.September {
			y--
		}
		dateFrom = time.Date(y, time.September, 1, 0, 0, 0, 0, now.Location())
	}
	if dateTo.IsZero() {
		dateTo = now.AddDate(0, 0, 21)
	}
	bundle := SyncBundle{
		Provider:     ProviderMES,
		Profile:      profile,
		AcademicYear: profile.AcademicYear,
		FetchedAt:    now,
		DateFrom:     dateFrom.Format("2006-01-02"),
		DateTo:       dateTo.Format("2006-01-02"),
	}
	if bundle.AcademicYear == "" {
		y := dateFrom.Year()
		bundle.AcademicYear = fmt.Sprintf("%d/%d", y, y+1)
	}

	// Marks (regular + final)
	if raw, err := p.getJSON(ctx, opts.Session, "/api/family/web/v1/marks", url.Values{
		"student_id": {profile.ExternalID},
		"from":       {dateFrom.Format("2006-01-02")},
		"to":         {dateTo.Format("2006-01-02")},
	}); err == nil {
		grades, finals, periods, subs := parseMESMarks(raw)
		bundle.Grades = grades
		bundle.FinalGrades = finals
		bundle.Periods = periods
		bundle.Subjects = subs
	} else {
		return SyncBundle{}, err
	}

	// Homeworks
	if raw, err := p.getJSON(ctx, opts.Session, "/api/family/web/v1/homeworks", url.Values{
		"student_id": {profile.ExternalID},
		"from":       {dateFrom.Format("2006-01-02")},
		"to":         {dateTo.Format("2006-01-02")},
	}); err == nil {
		bundle.Homeworks = parseMESHomeworks(raw)
	}

	// Schedule / lessons
	if raw, err := p.getJSON(ctx, opts.Session, "/api/family/web/v1/schedule", url.Values{
		"student_id": {profile.ExternalID},
		"date":       {now.Format("2006-01-02")},
	}); err == nil {
		bundle.Lessons = parseMESSchedule(raw)
	}

	bundle.PeriodMode = inferPeriodModeFromPeriods(bundle.Periods, profile.ClassName)
	return bundle, nil
}

func parseMESProfiles(raw jsontext.Value) ([]ExternalProfile, error) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, err
	}
	children := asSlice(root["children"])
	if len(children) == 0 {
		if prof := asMap(root["profile"]); prof != nil {
			children = []any{prof}
		}
	}
	var out []ExternalProfile
	for _, cAny := range children {
		c := asMap(cAny)
		if c == nil {
			continue
		}
		id := firstNonEmpty(c, "id", "student_id", "contract_id")
		if id == "" {
			continue
		}
		out = append(out, ExternalProfile{
			ExternalID: id,
			PersonID:   firstNonEmpty(c, "contingent_guid", "person_id"),
			FullName:   formatFullName(c),
			School:     firstNonEmpty(c, "school_name", "short_name"),
			ClassName:  firstNonEmpty(c, "class_name"),
		})
	}
	return out, nil
}

func parseMESMarks(raw jsontext.Value) ([]ExternalGrade, []ExternalFinalGrade, []ExternalPeriod, []ExternalSubject) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, nil, nil, nil
	}
	var (
		grades  []ExternalGrade
		finals  []ExternalFinalGrade
		periods []ExternalPeriod
		subs    []ExternalSubject
	)
	for i, pAny := range asSlice(root["periods"]) {
		pm := asMap(pAny)
		if pm == nil {
			continue
		}
		idx := parseInt(pm["number"])
		if idx == 0 {
			idx = i + 1
		}
		periods = append(periods, ExternalPeriod{
			ExternalID: firstNonEmpty(pm, "id"),
			Index:      idx,
			Name:       firstNonEmpty(pm, "name", "title"),
			StartDate:  normalizeSPBDate(firstNonEmpty(pm, "start", "date_from")),
			EndDate:    normalizeSPBDate(firstNonEmpty(pm, "end", "date_to")),
		})
	}

	payload := asSlice(root["payload"])
	if len(payload) == 0 {
		payload = asSlice(root["items"])
	}
	seenSub := map[string]bool{}
	for idx, itemAny := range payload {
		m := asMap(itemAny)
		if m == nil {
			continue
		}
		subID := firstNonEmpty(m, "subject_id")
		subName := firstNonEmpty(m, "subject_name")
		if subName != "" && !seenSub[subID+subName] {
			seenSub[subID+subName] = true
			subs = append(subs, ExternalSubject{ExternalID: subID, Name: subName})
		}
		extID := firstNonEmpty(m, "id")
		rawVal := firstNonEmpty(m, "value", "mark")
		isFinal := strings.EqualFold(asString(m["is_exam"]), "true") || strings.EqualFold(asString(m["is_final"]), "true")
		controlForm := firstNonEmpty(m, "control_form_name", "comment")
		periodIdx := parseInt(m["period_number"])
		if isFinal {
			_, vals, _ := classifySPBEstimateMultiple(rawVal, "", "")
			v100 := 0
			if len(vals) > 0 {
				v100 = vals[0]
			}
			kind := domain.FinalKindPeriod
			if fk, ok := inferFinalGradeKind(controlForm, ""); ok {
				kind = fk
			}
			finals = append(finals, ExternalFinalGrade{
				ExternalID:  firstNonEmpty(m, "id"),
				SubjectID:   subID,
				SubjectName: subName,
				Kind:        kind,
				PeriodIndex: periodIdx,
				Value100:    v100,
				RawValue:    rawVal,
				Comment:     controlForm,
			})
			continue
		}
		_, vals, _ := classifySPBEstimateMultiple(rawVal, controlForm, "")
		wt, ok := extractEstimateWeight(m, nil)
		if !ok {
			wt = 1.0
		}
		dateStr := normalizeSPBDate(firstNonEmpty(m, "date", "created_at"))
		for vi, v100 := range vals {
			gid := extID
			if gid == "" {
				gid = fmt.Sprintf("mes-%s-%s-%d-%d-%d", subID, dateStr, v100, idx, vi)
			} else if len(vals) > 1 {
				gid = fmt.Sprintf("%s-p%d", gid, vi)
			}
			cat, _ := mapSPBCategoryAndWeight(controlForm, "")
			grades = append(grades, ExternalGrade{
				ExternalID:  gid,
				SubjectID:   subID,
				SubjectName: subName,
				Value100:    v100,
				RawValue:    rawVal,
				Weight:      wt,
				Category:    cat,
				Comment:     controlForm,
				Date:        dateStr,
				PeriodIndex: periodIdx,
			})
		}
	}
	return grades, finals, periods, subs
}

func parseMESHomeworks(raw jsontext.Value) []ExternalHomework {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil
	}
	var out []ExternalHomework
	for idx, itemAny := range asSlice(root["payload"]) {
		m := asMap(itemAny)
		if m == nil {
			continue
		}
		task := firstNonEmpty(m, "description", "homework", "task")
		if task == "" {
			continue
		}
		link := firstNonEmpty(m, "url", "link")
		if mats := asSlice(m["materials"]); len(mats) > 0 && link == "" {
			if mm := asMap(mats[0]); mm != nil {
				if urls := asSlice(mm["urls"]); len(urls) > 0 {
					if um := asMap(urls[0]); um != nil {
						link = firstNonEmpty(um, "url")
					}
				}
			}
		}
		out = append(out, ExternalHomework{
			ExternalID:  firstNonEmpty(m, "id", fmt.Sprintf("hw-%d", idx)),
			SubjectID:   firstNonEmpty(m, "subject_id"),
			SubjectName: firstNonEmpty(m, "subject_name"),
			Task:        task,
			DueDate:     normalizeSPBDate(firstNonEmpty(m, "date", "due_date")),
			Link:        link,
		})
	}
	return out
}

func parseMESSchedule(raw jsontext.Value) []ExternalLesson {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil
	}
	var out []ExternalLesson
	for idx, itemAny := range asSlice(root["activities"]) {
		m := asMap(itemAny)
		if m == nil {
			continue
		}
		lesson := asMap(m["lesson"])
		subName := firstNonEmpty(m, "subject_name")
		if lesson != nil && subName == "" {
			subName = firstNonEmpty(lesson, "subject_name")
		}
		if subName == "" {
			continue
		}
		out = append(out, ExternalLesson{
			ExternalID:   firstNonEmpty(m, "id", fmt.Sprintf("ls-%d", idx)),
			Date:         normalizeSPBDate(firstNonEmpty(m, "begin_utc", "date")),
			LessonNumber: parseInt(m["lesson_number"]),
			StartTime:    normalizeSPBTime(firstNonEmpty(m, "begin_time", "start_time")),
			EndTime:      normalizeSPBTime(firstNonEmpty(m, "end_time")),
			SubjectID:    firstNonEmpty(m, "subject_id"),
			SubjectName:  subName,
			Room:         firstNonEmpty(m, "room_number", "room"),
		})
	}
	_ = strconv.Itoa
	_ = json.Marshal
	return out
}
