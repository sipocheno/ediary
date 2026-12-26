package providers

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

func doPortalGetJSON(ctx context.Context, client *http.Client, baseURL, path string, query url.Values, headers map[string]string, cookies, userAgent string) (jsontext.Value, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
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
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	if cookies != "" {
		req.Header.Set("Cookie", cookies)
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	hc := client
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
		return nil, fmt.Errorf("%s returned HTTP %d", path, resp.StatusCode)
	}
	if !jsontext.Value(body).IsValid() {
		return nil, fmt.Errorf("%s returned non-JSON response", path)
	}
	return jsontext.Value(body), nil
}

// ── Dnevnik.ru (Beta) ────────────────────────────────────────────────────────

const DefaultDnevnikRUBaseURL = "https://api.dnevnik.ru"

// DnevnikRUProvider implements Dnevnik.ru integration (beta; based on public v2 REST API docs).
type DnevnikRUProvider struct {
	mu      sync.RWMutex
	baseURL string
	client  *http.Client
}

func NewDnevnikRUProvider(baseURL string) *DnevnikRUProvider {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		b = DefaultDnevnikRUBaseURL
	}
	return &DnevnikRUProvider{baseURL: b, client: &http.Client{Timeout: 25 * time.Second}}
}

func (p *DnevnikRUProvider) getBaseURL() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.baseURL
}

func (p *DnevnikRUProvider) Descriptor() ProviderDescriptor {
	return ProviderDescriptor{
		ID:           ProviderDnevnikRU,
		Status:       StatusActive,
		Beta:         true,
		PortalURL:    "https://dnevnik.ru",
		LoginURL:     "https://login.dnevnik.ru/login",
		SupportsESIA: true,
		SupportsCSV:  true,
		Name:         map[string]string{"ru": "Дневник.ру", "en": "Dnevnik.ru"},
		ShortName:    map[string]string{"ru": "Дневник.ру", "en": "Dnevnik.ru"},
		Regions:      map[string]string{"ru": "Школы по всей России", "en": "Schools across Russia"},
		Description: map[string]string{
			"ru": "Бета-интеграция с Дневник.ру (API v2): оценки, ДЗ, уроки и замечания.",
			"en": "Beta Dnevnik.ru integration (API v2): grades, homework, lessons, and remarks.",
		},
	}
}

func (p *DnevnikRUProvider) ListProfiles(ctx context.Context, sess Session, _ OnSessionUpdate) ([]ExternalProfile, error) {
	if sess.Token == "" && sess.Cookies == "" {
		return nil, ErrSessionExpired
	}
	raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/v2/users/me", nil, map[string]string{
		"Access-Token": sess.Token,
	}, sess.Cookies, sess.UserAgent)
	if err != nil {
		return nil, err
	}
	return parseDnevnikRUProfiles(raw)
}

func parseDnevnikRUProfiles(raw jsontext.Value) ([]ExternalProfile, error) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, err
	}
	id := firstNonEmpty(root, "personId", "id", "person_id")
	if id == "" {
		return nil, fmt.Errorf("dnevnikru: missing profile id")
	}
	return []ExternalProfile{{
		ExternalID: id,
		PersonID:   id,
		FullName:   firstNonEmpty(root, "fullName", "name", "shortName"),
		School:     firstNonEmpty(root, "schoolName", "organization"),
		ClassName:  firstNonEmpty(root, "eduGroupName", "className"),
	}}, nil
}

func (p *DnevnikRUProvider) FetchBundle(ctx context.Context, profile ExternalProfile, opts FetchOptions) (SyncBundle, error) {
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
	headers := map[string]string{"Access-Token": opts.Session.Token}
	bundle := SyncBundle{
		Provider:     ProviderDnevnikRU,
		Profile:      profile,
		AcademicYear: fmt.Sprintf("%d/%d", dateFrom.Year(), dateFrom.Year()+1),
		FetchedAt:    now,
		DateFrom:     dateFrom.Format("2006-01-02"),
		DateTo:       dateTo.Format("2006-01-02"),
	}
	q := url.Values{
		"from": {dateFrom.Format("2006-01-02")},
		"to":   {dateTo.Format("2006-01-02")},
	}
	marksPath := fmt.Sprintf("/v2/persons/%s/marks/%s/%s", url.PathEscape(profile.ExternalID), dateFrom.Format("2006-01-02"), dateTo.Format("2006-01-02"))
	if raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), marksPath, nil, headers, opts.Session.Cookies, opts.Session.UserAgent); err == nil {
		g, a, r, s := parseDnevnikRUMarks(raw)
		bundle.Grades = g
		bundle.Attendance = a
		bundle.Remarks = r
		bundle.Subjects = s
	} else {
		return SyncBundle{}, err
	}
	hwPath := fmt.Sprintf("/v2/persons/%s/homework", url.PathEscape(profile.ExternalID))
	if raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), hwPath, q, headers, opts.Session.Cookies, opts.Session.UserAgent); err == nil {
		bundle.Homeworks = parseDnevnikRUHomeworks(raw)
	}
	return bundle, nil
}

func parseDnevnikRUMarks(raw jsontext.Value) ([]ExternalGrade, []ExternalAttendance, []ExternalRemark, []ExternalSubject) {
	var items []any
	// Wait: extract from top-level map or JSON array.
	if m, err := decodeJSONMap(raw); err == nil {
		items = asSlice(m["marks"])
		if len(items) == 0 {
			items = asSlice(m["items"])
		}
	}
	if len(items) == 0 {
		// Handle top-level JSON array response.
		var arr []any
		if err := json.Unmarshal(raw, &arr); err == nil {
			items = arr
		}
	}
	var (
		grades []ExternalGrade
		att    []ExternalAttendance
		rems   []ExternalRemark
		subs   []ExternalSubject
	)
	seenSub := map[string]bool{}
	for idx, itAny := range items {
		m := asMap(itAny)
		if m == nil {
			continue
		}
		subName := firstNonEmpty(m, "subjectName", "subject_name", "subject")
		subID := firstNonEmpty(m, "subjectId", "subject_id")
		if subName != "" && !seenSub[subID+subName] {
			seenSub[subID+subName] = true
			subs = append(subs, ExternalSubject{ExternalID: subID, Name: subName})
		}
		extID := firstNonEmpty(m, "id", "id_str")
		rawVal := firstNonEmpty(m, "value", "textValue", "mark")
		comment := firstNonEmpty(m, "comment", "reason", "text")
		dateStr := normalizeSPBDate(firstNonEmpty(m, "date", "createdDate"))
		kind, vals, attKind := classifySPBEstimateMultiple(rawVal, firstNonEmpty(m, "type", "typeName"), "")
		if kind == "skip" && comment != "" && (rawVal == "" || rawVal == "!" || rawVal == "-") {
			kind = "remark"
		}
		switch kind {
		case "grade":
			for vi, v := range vals {
				gid := extID
				if gid == "" {
					gid = fmt.Sprintf("dn-%s-%s-%d-%d", subID, dateStr, idx, vi)
				}
				grades = append(grades, ExternalGrade{
					ExternalID: gid, SubjectID: subID, SubjectName: subName,
					Value100: v, RawValue: rawVal, Weight: 1.0, Comment: comment, Date: dateStr,
				})
			}
		case "attendance":
			att = append(att, ExternalAttendance{
				ExternalID: firstNonEmpty(m, "id", fmt.Sprintf("dn-a-%d", idx)),
				SubjectID:  subID, SubjectName: subName, Kind: attKind, RawCode: rawVal, Date: dateStr, Lessons: 1, Reason: comment,
			})
		case "remark":
			if txt := firstNonEmpty(m, "comment", "text", "value"); txt != "" {
				rems = append(rems, ExternalRemark{
					ExternalID: firstNonEmpty(m, "id", fmt.Sprintf("dn-r-%d", idx)),
					SubjectID:  subID, SubjectName: subName, Text: txt, Date: dateStr,
				})
			}
		}
	}
	return grades, att, rems, subs
}

func parseDnevnikRUHomeworks(raw jsontext.Value) []ExternalHomework {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil
	}
	items := asSlice(root["works"])
	if len(items) == 0 {
		items = asSlice(root["items"])
	}
	var out []ExternalHomework
	for idx, itAny := range items {
		m := asMap(itAny)
		if m == nil {
			continue
		}
		task := firstNonEmpty(m, "text", "description", "task")
		if task == "" {
			continue
		}
		out = append(out, ExternalHomework{
			ExternalID:  firstNonEmpty(m, "id", fmt.Sprintf("dn-hw-%d", idx)),
			SubjectID:   firstNonEmpty(m, "subjectId", "subject_id"),
			SubjectName: firstNonEmpty(m, "subjectName", "subject_name"),
			Task:        task,
			DueDate:     normalizeSPBDate(firstNonEmpty(m, "targetDate", "dueDate", "date")),
		})
	}
	return out
}

func (p *DnevnikRUProvider) DumpAnonymized(ctx context.Context, profile ExternalProfile, opts FetchOptions) (map[string]any, error) {
	headers := map[string]string{"Access-Token": opts.Session.Token}
	dump := map[string]any{"provider": ProviderDnevnikRU, "generated_at": time.Now().UTC().Format(time.RFC3339)}
	if raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/v2/users/me", nil, headers, opts.Session.Cookies, opts.Session.UserAgent); err == nil {
		dump["profile"] = ScrubJSONAnonymized(raw)
	}
	return dump, nil
}

// ── ElJur (Beta) ─────────────────────────────────────────────────────────────

const DefaultEljurBaseURL = "https://eljur.ru"

// EljurProvider implements ElJur integration (beta; based on public ElJur Mobile API v3).
type EljurProvider struct {
	mu      sync.RWMutex
	baseURL string
	client  *http.Client
}

func NewEljurProvider(baseURL string) *EljurProvider {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		b = DefaultEljurBaseURL
	}
	return &EljurProvider{baseURL: b, client: &http.Client{Timeout: 25 * time.Second}}
}

func (p *EljurProvider) getBaseURL() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.baseURL
}

func (p *EljurProvider) Descriptor() ProviderDescriptor {
	return ProviderDescriptor{
		ID:          ProviderEljur,
		Status:      StatusActive,
		Beta:        true,
		PortalURL:   "https://eljur.ru",
		LoginURL:    "https://eljur.ru/authorize",
		SupportsCSV: true,
		Name:        map[string]string{"ru": "ЭлЖур", "en": "ElJur"},
		ShortName:   map[string]string{"ru": "ЭлЖур", "en": "ElJur"},
		Regions:     map[string]string{"ru": "Школы России и СНГ на платформе ЭлЖур", "en": "Schools on the ElJur platform"},
		Description: map[string]string{
			"ru": "Бета-интеграция с ЭлЖур (API v3): дневник, оценки, ДЗ и расписание.",
			"en": "Beta ElJur integration (API v3): diary, grades, homework, and schedule.",
		},
	}
}

func (p *EljurProvider) ListProfiles(ctx context.Context, sess Session, _ OnSessionUpdate) ([]ExternalProfile, error) {
	if sess.Token == "" && sess.Cookies == "" {
		return nil, ErrSessionExpired
	}
	raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/apiv3/getrules", url.Values{
		"auth_token": {sess.Token},
		"out_format": {"json"},
	}, nil, sess.Cookies, sess.UserAgent)
	if err != nil {
		return nil, err
	}
	return parseEljurProfiles(raw)
}

func parseEljurProfiles(raw jsontext.Value) ([]ExternalProfile, error) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, err
	}
	resp := asMap(root["response"])
	if resp == nil {
		resp = root
	}
	result := asMap(resp["result"])
	if result == nil {
		return nil, fmt.Errorf("eljur: missing response.result")
	}
	id := firstNonEmpty(result, "id", "name")
	full := strings.TrimSpace(firstNonEmpty(result, "title", "lastname") + " " + firstNonEmpty(result, "firstname"))
	if full == "" {
		full = id
	}
	return []ExternalProfile{{
		ExternalID: id,
		PersonID:   id,
		FullName:   full,
	}}, nil
}

func (p *EljurProvider) FetchBundle(ctx context.Context, profile ExternalProfile, opts FetchOptions) (SyncBundle, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	dateFrom := opts.DateFrom
	dateTo := opts.DateTo
	if dateFrom.IsZero() {
		dateFrom = now.AddDate(0, 0, -28)
	}
	if dateTo.IsZero() {
		dateTo = now.AddDate(0, 0, 14)
	}
	bundle := SyncBundle{
		Provider:     ProviderEljur,
		Profile:      profile,
		AcademicYear: fmt.Sprintf("%d/%d", dateFrom.Year(), dateFrom.Year()+1),
		FetchedAt:    now,
		DateFrom:     dateFrom.Format("2006-01-02"),
		DateTo:       dateTo.Format("2006-01-02"),
	}
	q := url.Values{
		"auth_token": {opts.Session.Token},
		"out_format": {"json"},
		"days":       {dateFrom.Format("20060102") + "-" + dateTo.Format("20060102")},
		"student":    {profile.ExternalID},
	}
	raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/apiv3/getdiary", q, nil, opts.Session.Cookies, opts.Session.UserAgent)
	if err != nil {
		return SyncBundle{}, err
	}
	g, hw, ls, att, rem, subs := parseEljurDiary(raw)
	bundle.Grades = g
	bundle.Homeworks = hw
	bundle.Lessons = ls
	bundle.Attendance = att
	bundle.Remarks = rem
	bundle.Subjects = subs
	return bundle, nil
}

func parseEljurDiary(raw jsontext.Value) ([]ExternalGrade, []ExternalHomework, []ExternalLesson, []ExternalAttendance, []ExternalRemark, []ExternalSubject) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, nil, nil, nil, nil, nil
	}
	resp := asMap(root["response"])
	if resp == nil {
		resp = root
	}
	result := asMap(resp["result"])
	students := asMap(result["students"])
	var (
		grades []ExternalGrade
		hws    []ExternalHomework
		ls     []ExternalLesson
		att    []ExternalAttendance
		rems   []ExternalRemark
		subs   []ExternalSubject
	)
	seenSub := map[string]bool{}
	for _, sAny := range students {
		sm := asMap(sAny)
		if sm == nil {
			continue
		}
		days := asMap(sm["days"])
		for dayKey, dAny := range days {
			dm := asMap(dAny)
			if dm == nil {
				continue
			}
			dateStr := normalizeEljurDate(dayKey)
			items := asMap(dm["items"])
			for _, lAny := range items {
				lm := asMap(lAny)
				if lm == nil {
					continue
				}
				subName := firstNonEmpty(lm, "name", "subject")
				if subName == "" {
					continue
				}
				teacher := firstNonEmpty(lm, "teacher", "teacher_name", "teacherName")
				if !seenSub[subName] {
					seenSub[subName] = true
					subs = append(subs, ExternalSubject{ExternalID: "ej-" + strings.ToLower(subName), Name: subName, Teacher: teacher})
				}
				lid := fmt.Sprintf("ej-l-%s-%s-%s", dateStr, firstNonEmpty(lm, "num"), subName)
				ls = append(ls, ExternalLesson{
					ExternalID:   lid,
					Date:         dateStr,
					LessonNumber: parseInt(lm["num"]),
					StartTime:    normalizeSPBTime(firstNonEmpty(lm, "starttime")),
					EndTime:      normalizeSPBTime(firstNonEmpty(lm, "endtime")),
					SubjectName:  subName,
					Teacher:      teacher,
					Room:         firstNonEmpty(lm, "room"),
					Topic:        firstNonEmpty(lm, "topic"),
				})
				for hi, hAny := range asMap(lm["homework"]) {
					hm := asMap(hAny)
					if hm == nil {
						continue
					}
					if task := firstNonEmpty(hm, "value", "text"); task != "" {
						hws = append(hws, ExternalHomework{
							ExternalID:  fmt.Sprintf("ej-hw-%s-%s", lid, hi),
							SubjectName: subName,
							Task:        task,
							DueDate:     dateStr,
						})
					}
				}
				for ai, aAny := range asSlice(lm["assessments"]) {
					am := asMap(aAny)
					if am == nil {
						continue
					}
					rawVal := firstNonEmpty(am, "value")
					comment := firstNonEmpty(am, "comment")
					kind, vals, attKind := classifySPBEstimateMultiple(rawVal, firstNonEmpty(am, "control_type"), "")
					switch kind {
					case "grade":
						wt, ok := extractEstimateWeight(am, nil)
						if !ok {
							wt = 1.0
						}
						for vi, v := range vals {
							grades = append(grades, ExternalGrade{
								ExternalID:  fmt.Sprintf("ej-g-%s-%d-%d", lid, ai, vi),
								SubjectName: subName,
								Value100:    v,
								RawValue:    rawVal,
								Weight:      wt,
								Comment:     comment,
								Date:        dateStr,
							})
						}
					case "attendance":
						att = append(att, ExternalAttendance{
							ExternalID:  fmt.Sprintf("ej-a-%s-%d", lid, ai),
							SubjectName: subName,
							Kind:        attKind,
							RawCode:     rawVal,
							Date:        dateStr,
							Lessons:     1,
							Reason:      comment,
						})
					case "remark":
						if comment != "" {
							rems = append(rems, ExternalRemark{
								ExternalID:  fmt.Sprintf("ej-r-%s-%d", lid, ai),
								SubjectName: subName,
								Text:        comment,
								Topic:       firstNonEmpty(lm, "topic"),
								Date:        dateStr,
							})
						}
					}
				}
			}
		}
	}
	return grades, hws, ls, att, rems, subs
}

func normalizeEljurDate(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 8 {
		return s[:4] + "-" + s[4:6] + "-" + s[6:8]
	}
	return normalizeSPBDate(s)
}

func (p *EljurProvider) DumpAnonymized(ctx context.Context, _ ExternalProfile, opts FetchOptions) (map[string]any, error) {
	dump := map[string]any{"provider": ProviderEljur, "generated_at": time.Now().UTC().Format(time.RFC3339)}
	if raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/apiv3/getrules", url.Values{
		"auth_token": {opts.Session.Token},
		"out_format": {"json"},
	}, nil, opts.Session.Cookies, opts.Session.UserAgent); err == nil {
		dump["rules"] = ScrubJSONAnonymized(raw)
	}
	return dump, nil
}

// ── NetCity / СГО (Beta) ─────────────────────────────────────────────────────

const DefaultNetCityBaseURL = "https://sgo.egov66.ru"

// NetCityProvider implements NetCity Education ("Сетевой Город. Образование") integration (beta).
type NetCityProvider struct {
	mu      sync.RWMutex
	baseURL string
	client  *http.Client
}

func NewNetCityProvider(baseURL string) *NetCityProvider {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		b = DefaultNetCityBaseURL
	}
	return &NetCityProvider{baseURL: b, client: &http.Client{Timeout: 25 * time.Second}}
}

func (p *NetCityProvider) getBaseURL() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.baseURL
}

func (p *NetCityProvider) Descriptor() ProviderDescriptor {
	return ProviderDescriptor{
		ID:           ProviderNetCity,
		Status:       StatusActive,
		Beta:         true,
		PortalURL:    "https://sgo.egov66.ru",
		LoginURL:     "https://sgo.egov66.ru/",
		SupportsESIA: true,
		SupportsCSV:  true,
		Name:         map[string]string{"ru": "Сетевой Город. Образование", "en": "NetCity Education"},
		ShortName:    map[string]string{"ru": "Сетевой Город", "en": "NetCity"},
		Regions:      map[string]string{"ru": "Региональные порталы СГО", "en": "Regional NetCity portals"},
		Description: map[string]string{
			"ru": "Бета-интеграция с СГО (webapi): оценки, ДЗ, расписание и замечания.",
			"en": "Beta NetCity (SGO webapi) integration: grades, homework, schedule, and remarks.",
		},
	}
}

func (p *NetCityProvider) ListProfiles(ctx context.Context, sess Session, _ OnSessionUpdate) ([]ExternalProfile, error) {
	if sess.Token == "" && sess.Cookies == "" {
		return nil, ErrSessionExpired
	}
	headers := map[string]string{"at": sess.Token}
	raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/webapi/student/diary/init", nil, headers, sess.Cookies, sess.UserAgent)
	if err != nil {
		return nil, err
	}
	return parseNetCityProfiles(raw)
}

func parseNetCityProfiles(raw jsontext.Value) ([]ExternalProfile, error) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, err
	}
	students := asSlice(root["students"])
	var out []ExternalProfile
	for _, sAny := range students {
		sm := asMap(sAny)
		if sm == nil {
			continue
		}
		id := firstNonEmpty(sm, "studentId", "id")
		if id == "" {
			continue
		}
		out = append(out, ExternalProfile{
			ExternalID: id,
			PersonID:   id,
			FullName:   firstNonEmpty(sm, "nickName", "fullName", "name"),
			ClassName:  firstNonEmpty(sm, "className"),
		})
	}
	return out, nil
}

func (p *NetCityProvider) FetchBundle(ctx context.Context, profile ExternalProfile, opts FetchOptions) (SyncBundle, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	dateFrom := opts.DateFrom
	dateTo := opts.DateTo
	if dateFrom.IsZero() {
		dateFrom = now.AddDate(0, 0, -28)
	}
	if dateTo.IsZero() {
		dateTo = now.AddDate(0, 0, 14)
	}
	headers := map[string]string{"at": opts.Session.Token}
	q := url.Values{
		"studentId":     {profile.ExternalID},
		"weekStart":     {dateFrom.Format("2006-01-02")},
		"weekEnd":       {dateTo.Format("2006-01-02")},
		"withLaAssigns": {"true"},
	}
	raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/webapi/student/diary", q, headers, opts.Session.Cookies, opts.Session.UserAgent)
	if err != nil {
		return SyncBundle{}, err
	}
	g, hw, ls, att, rem, subs := parseNetCityDiary(raw)
	return SyncBundle{
		Provider:     ProviderNetCity,
		Profile:      profile,
		AcademicYear: fmt.Sprintf("%d/%d", dateFrom.Year(), dateFrom.Year()+1),
		Grades:       g,
		Homeworks:    hw,
		Lessons:      ls,
		Attendance:   att,
		Remarks:      rem,
		Subjects:     subs,
		FetchedAt:    now,
		DateFrom:     dateFrom.Format("2006-01-02"),
		DateTo:       dateTo.Format("2006-01-02"),
	}, nil
}

func parseNetCityDiary(raw jsontext.Value) ([]ExternalGrade, []ExternalHomework, []ExternalLesson, []ExternalAttendance, []ExternalRemark, []ExternalSubject) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, nil, nil, nil, nil, nil
	}
	var (
		grades []ExternalGrade
		hws    []ExternalHomework
		ls     []ExternalLesson
		att    []ExternalAttendance
		rems   []ExternalRemark
		subs   []ExternalSubject
	)
	seenSub := map[string]bool{}
	for _, wdAny := range asSlice(root["weekDays"]) {
		wd := asMap(wdAny)
		if wd == nil {
			continue
		}
		dateStr := normalizeSPBDate(firstNonEmpty(wd, "date"))
		for _, lAny := range asSlice(wd["lessons"]) {
			lm := asMap(lAny)
			if lm == nil {
				continue
			}
			subName := firstNonEmpty(lm, "subjectName")
			if subName == "" {
				continue
			}
			teacher := firstNonEmpty(lm, "teacherName", "teacher_name", "teacher")
			if teacher == "" {
				if tMap := asMap(lm["teacher"]); tMap != nil {
					teacher = firstNonEmpty(tMap, "name", "fullName", "full_name")
				}
			}
			if !seenSub[subName] {
				seenSub[subName] = true
				subs = append(subs, ExternalSubject{ExternalID: "nc-" + strings.ToLower(subName), Name: subName, Teacher: teacher})
			}
			lid := firstNonEmpty(lm, "classmeetingId", fmt.Sprintf("nc-l-%s-%s", dateStr, firstNonEmpty(lm, "number")))
			ls = append(ls, ExternalLesson{
				ExternalID:   lid,
				Date:         dateStr,
				LessonNumber: parseInt(lm["number"]),
				StartTime:    normalizeSPBTime(firstNonEmpty(lm, "startTime")),
				EndTime:      normalizeSPBTime(firstNonEmpty(lm, "endTime")),
				SubjectName:  subName,
				Teacher:      teacher,
				Room:         firstNonEmpty(lm, "room"),
			})
			for ai, aAny := range asSlice(lm["assignments"]) {
				am := asMap(aAny)
				if am == nil {
					continue
				}
				asgnName := firstNonEmpty(am, "assignmentName")
				if asgnName != "" {
					hws = append(hws, ExternalHomework{
						ExternalID:  firstNonEmpty(am, "id", fmt.Sprintf("nc-hw-%s-%d", lid, ai)),
						SubjectName: subName,
						Task:        asgnName,
						DueDate:     normalizeSPBDate(firstNonEmpty(am, "dueDate")),
					})
				}
				markMap := asMap(am["mark"])
				if markMap != nil {
					rawVal := firstNonEmpty(markMap, "mark", "value")
					comment := firstNonEmpty(markMap, "comment", "commentText")
					kind, vals, attKind := classifySPBEstimateMultiple(rawVal, "", "")
					if kind == "grade" {
						wt, ok := extractEstimateWeight(am, nil)
						if !ok {
							wt = 1.0
						}
						for vi, v := range vals {
							grades = append(grades, ExternalGrade{
								ExternalID:  fmt.Sprintf("nc-g-%s-%d-%d", lid, ai, vi),
								SubjectName: subName,
								Value100:    v,
								RawValue:    rawVal,
								Weight:      wt,
								Comment:     comment,
								Date:        dateStr,
							})
						}
					} else if kind == "attendance" {
						att = append(att, ExternalAttendance{
							ExternalID:  fmt.Sprintf("nc-a-%s-%d", lid, ai),
							SubjectName: subName,
							Kind:        attKind,
							RawCode:     rawVal,
							Date:        dateStr,
							Lessons:     1,
							Reason:      comment,
						})
					} else if kind == "remark" && comment != "" {
						rems = append(rems, ExternalRemark{
							ExternalID:  fmt.Sprintf("nc-r-%s-%d", lid, ai),
							SubjectName: subName,
							Text:        comment,
							Date:        dateStr,
						})
					}
				}
			}
		}
	}
	return grades, hws, ls, att, rems, subs
}

func (p *NetCityProvider) DumpAnonymized(ctx context.Context, _ ExternalProfile, opts FetchOptions) (map[string]any, error) {
	headers := map[string]string{"at": opts.Session.Token}
	dump := map[string]any{"provider": ProviderNetCity, "generated_at": time.Now().UTC().Format(time.RFC3339)}
	if raw, err := doPortalGetJSON(ctx, p.client, p.getBaseURL(), "/webapi/student/diary/init", nil, headers, opts.Session.Cookies, opts.Session.UserAgent); err == nil {
		dump["init"] = ScrubJSONAnonymized(raw)
	}
	return dump, nil
}
