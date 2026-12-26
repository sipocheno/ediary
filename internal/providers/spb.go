package providers

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultSPBBaseURL is the production base URL for "Петербургское образование".
	DefaultSPBBaseURL = "https://dnevnik2.petersburgedu.ru"
	defaultSPBUA      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"
	maxSPBPages       = 60
	spbPageLimit      = 100
)

// SPBProvider implements integration with "Петербургское образование" (dnevnik2.petersburgedu.ru).
type SPBProvider struct {
	baseURL string
	client  *http.Client
}

// NewSPBProvider creates a new provider targeting baseURL (defaults to DefaultSPBBaseURL).
func NewSPBProvider(baseURL string) *SPBProvider {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultSPBBaseURL
	}
	return &SPBProvider{
		baseURL: base,
		client: &http.Client{
			Timeout: 25 * time.Second,
		},
	}
}

func (p *SPBProvider) Descriptor() ProviderDescriptor {
	return ProviderDescriptor{
		ID:           ProviderSPB,
		Status:       StatusActive,
		PortalURL:    DefaultSPBBaseURL,
		LoginURL:     DefaultSPBBaseURL + "/",
		SupportsESIA: true,
		SupportsCSV:  true,
		Name: map[string]string{
			"ru": "Петербургское образование",
			"en": "Petersburg Education",
		},
		ShortName: map[string]string{
			"ru": "СПб дневник",
			"en": "SPB Diary",
		},
		Regions: map[string]string{
			"ru": "Санкт-Петербург (dnevnik2.petersburgedu.ru)",
			"en": "Saint Petersburg (dnevnik2.petersburgedu.ru)",
		},
		Description: map[string]string{
			"ru": "Автоматическая загрузка оценок, расписания, ДЗ, пропусков и замечаний. Вход через Госуслуги (ЕСИА) в окне приложения.",
			"en": "Automatic sync for grades, schedule, homework, attendance, and remarks. Sign in via ESIA inside the app window.",
		},
	}
}

type spbSessionClient struct {
	mu       sync.Mutex
	baseURL  *url.URL
	http     *http.Client
	session  Session
	onUpdate OnSessionUpdate
}

func (p *SPBProvider) newSessionClient(sess Session, onUpdate OnSessionUpdate) (*spbSessionClient, error) {
	u, err := url.Parse(p.baseURL)
	if err != nil {
		return nil, err
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	// Seed cookie jar with saved cookies + X-JWT-Token.
	var seed []*http.Cookie
	if sess.Cookies != "" {
		seed = append(seed, ParseCookiesHeader(sess.Cookies)...)
	}
	hasJWT := false
	for _, c := range seed {
		if strings.EqualFold(c.Name, "X-JWT-Token") {
			hasJWT = true
			if c.Value == "" && sess.Token != "" {
				c.Value = sess.Token
			}
			if sess.Token == "" && c.Value != "" {
				sess.Token = c.Value
			}
		}
	}
	if !hasJWT && sess.Token != "" {
		seed = append(seed, &http.Cookie{Name: "X-JWT-Token", Value: sess.Token, Path: "/"})
	}
	if len(seed) > 0 {
		jar.SetCookies(u, seed)
	}
	if sess.ExpiresAt.IsZero() && sess.Token != "" {
		sess.ExpiresAt = ExtractJWTExpiry(sess.Token)
	}
	baseClient := p.client
	if baseClient == nil {
		baseClient = &http.Client{Timeout: 25 * time.Second}
	}
	hc := &http.Client{
		Transport: baseClient.Transport,
		Timeout:   baseClient.Timeout,
		Jar:       jar,
	}
	return &spbSessionClient{
		baseURL:  u,
		http:     hc,
		session:  sess,
		onUpdate: onUpdate,
	}, nil
}

func (c *spbSessionClient) getJSON(ctx context.Context, path string, query url.Values) (jsontext.Value, error) {
	c.mu.Lock()
	tok := strings.TrimSpace(c.session.Token)
	ua := strings.TrimSpace(c.session.UserAgent)
	c.mu.Unlock()

	if tok == "" {
		return nil, ErrSessionExpired
	}
	if ua == "" {
		ua = defaultSPBUA
	}
	endpoint := *c.baseURL
	endpoint.Path = strings.TrimRight(c.baseURL.Path, "/") + path
	if len(query) > 0 {
		endpoint.RawQuery = query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("X-JWT-Token", tok)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", c.baseURL.String()+"/")
	req.Header.Set("User-Agent", ua)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Refresh X-JWT-Token and cookies transparently when portal sends Set-Cookie.
	c.captureCookies(resp)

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
		return nil, fmt.Errorf("dnevnik2 %s returned HTTP %d", path, resp.StatusCode)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return jsontext.Value("{}"), nil
	}
	// Verify JSON validity before returning.
	if !jsontext.Value(body).IsValid() {
		return nil, fmt.Errorf("dnevnik2 %s returned non-JSON response (session may have expired)", path)
	}
	return jsontext.Value(body), nil
}

func (c *spbSessionClient) captureCookies(resp *http.Response) {
	if resp == nil {
		return
	}
	setCookies := resp.Cookies()
	if len(setCookies) == 0 {
		return
	}
	updated := false
	c.mu.Lock()
	for _, sc := range setCookies {
		if strings.EqualFold(sc.Name, "X-JWT-Token") && sc.Value != "" && sc.Value != c.session.Token {
			c.session.Token = sc.Value
			c.session.ExpiresAt = ExtractJWTExpiry(sc.Value)
			updated = true
		}
	}
	if c.http.Jar != nil {
		jarCookies := FormatCookies(c.http.Jar.Cookies(c.baseURL))
		if jarCookies != "" && jarCookies != c.session.Cookies {
			c.session.Cookies = jarCookies
			updated = true
		}
	}
	snap := c.session
	cb := c.onUpdate
	c.mu.Unlock()
	if updated && cb != nil {
		cb(snap)
	}
}

func (p *SPBProvider) ListProfiles(ctx context.Context, sess Session, onUpdate OnSessionUpdate) ([]ExternalProfile, error) {
	if sess.Token == "" && sess.Cookies == "" {
		return nil, ErrSessionExpired
	}
	if IsJWTExpired(sess.Token, time.Now(), 30*time.Second) {
		return nil, ErrSessionExpired
	}
	client, err := p.newSessionClient(sess, onUpdate)
	if err != nil {
		return nil, err
	}
	raw, err := client.getJSON(ctx, "/api/journal/person/related-child-list", url.Values{
		"p_page": {"1"},
	})
	if err != nil {
		return nil, err
	}
	profiles, err := parseSPBProfiles(raw)
	if err != nil {
		return nil, err
	}
	return profiles, nil
}

func (p *SPBProvider) FetchBundle(ctx context.Context, profile ExternalProfile, opts FetchOptions) (SyncBundle, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	if opts.Session.Token == "" && opts.Session.Cookies == "" {
		return SyncBundle{}, ErrSessionExpired
	}
	if IsJWTExpired(opts.Session.Token, now, 30*time.Second) {
		return SyncBundle{}, ErrSessionExpired
	}

	dateFrom := opts.DateFrom
	dateTo := opts.DateTo
	if dateFrom.IsZero() {
		// Default to current academic year start (September 1).
		y := now.Year()
		if now.Month() < time.September {
			y--
		}
		dateFrom = time.Date(y, time.September, 1, 0, 0, 0, 0, now.Location())
	}
	if dateTo.IsZero() {
		dateTo = now.AddDate(0, 0, 21)
	}

	client, err := p.newSessionClient(opts.Session, opts.OnSessionUpdate)
	if err != nil {
		return SyncBundle{}, err
	}

	bundle := SyncBundle{
		Provider:     ProviderSPB,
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

	subjectMap := map[string]ExternalSubject{}
	registerSubject := func(s ExternalSubject) {
		id := strings.TrimSpace(s.ExternalID)
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return
		}
		if id == "" {
			id = "name:" + strings.ToLower(name)
		}
		cur, exists := subjectMap[id]
		if !exists {
			s.ExternalID = id
			s.Name = name
			subjectMap[id] = s
			return
		}
		if cur.Teacher == "" && s.Teacher != "" {
			cur.Teacher = s.Teacher
			subjectMap[id] = cur
		}
	}

	// 0. Best-effort probe of estimate-type weights dictionary and period metadata endpoints.
	typeWeights := map[string]float64{}
	eduQuery := url.Values{"p_educations[]": {profile.ExternalID}}
	for _, ep := range []string{"/api/journal/estimate-type/list", "/api/journal/estimate/type-list"} {
		if rawTypes, tErr := client.getJSON(ctx, ep, eduQuery); tErr == nil {
			if m, dErr := decodeJSONMap(rawTypes); dErr == nil {
				for k, v := range parseSPBEstimateTypeWeights(m) {
					typeWeights[k] = v
				}
			}
		}
	}
	for _, ep := range []string{"/api/journal/period/list", "/api/journal/group-period/list"} {
		if rawPer, pErr := client.getJSON(ctx, ep, eduQuery); pErr == nil {
			for _, per := range parseSPBPeriodsPayload(rawPer) {
				if !hasPeriodIndex(bundle.Periods, per.Index) {
					bundle.Periods = append(bundle.Periods, per)
				}
			}
		}
	}

	// 1. Fetch grades / estimate table with defensive pagination.
	debugSync := os.Getenv("EDIARY_DEBUG_SYNC") == "1"
	seenGrades := map[string]bool{}
	seenAtt := map[string]bool{}
	seenRem := map[string]bool{}
	for page := 1; page <= maxSPBPages; page++ {
		q := url.Values{
			"p_educations[]":  {profile.ExternalID},
			"p_date_from":     {dateFrom.Format("02.01.2006")},
			"p_date_to":       {dateTo.Format("02.01.2006")},
			"p_limit":         {strconv.Itoa(spbPageLimit)},
			"p_page":          {strconv.Itoa(page)},
			"p_datetime_from": {dateFrom.Format("2006-01-02") + " 00:00:00"},
			"p_datetime_to":   {dateTo.Format("2006-01-02") + " 23:59:59"},
		}
		raw, gErr := client.getJSON(ctx, "/api/journal/estimate/table", q)
		if gErr != nil {
			return SyncBundle{}, gErr
		}
		parsed, hasMore, itemCount, pErr := parseSPBEstimateTablePage(raw, page, now, typeWeights)
		if pErr != nil {
			return SyncBundle{}, pErr
		}
		newOnPage := 0
		for _, sub := range parsed.Subjects {
			registerSubject(sub)
		}
		for _, per := range parsed.Periods {
			if !hasPeriodIndex(bundle.Periods, per.Index) {
				bundle.Periods = append(bundle.Periods, per)
			}
		}
		for _, gr := range parsed.Grades {
			if gr.ExternalID != "" && !seenGrades[gr.ExternalID] {
				seenGrades[gr.ExternalID] = true
				bundle.Grades = append(bundle.Grades, gr)
				newOnPage++
			}
		}
		for _, fg := range parsed.FinalGrades {
			if fg.ExternalID != "" && !seenGrades["fg:"+fg.ExternalID] {
				seenGrades["fg:"+fg.ExternalID] = true
				bundle.FinalGrades = append(bundle.FinalGrades, fg)
				newOnPage++
			}
		}
		for _, at := range parsed.Attendance {
			if at.ExternalID != "" && !seenAtt[at.ExternalID] {
				seenAtt[at.ExternalID] = true
				bundle.Attendance = append(bundle.Attendance, at)
				newOnPage++
			}
		}
		for _, rm := range parsed.Remarks {
			if rm.ExternalID != "" && !seenRem[rm.ExternalID] {
				seenRem[rm.ExternalID] = true
				bundle.Remarks = append(bundle.Remarks, rm)
				newOnPage++
			}
		}
		if debugSync {
			fmt.Fprintf(os.Stderr, "[spb-sync] estimate/table page=%d raw_items=%d new=%d total_grades=%d has_more=%v\n",
				page, itemCount, newOnPage, len(bundle.Grades), hasMore)
		}
		// Terminate cleanly if portal returned an empty page or no new records (guards heuristic probing).
		if itemCount == 0 || !hasMore || (page > 1 && newOnPage == 0) {
			break
		}
	}

	// 1b. Best-effort fetch of dedicated final/period estimate endpoints.
	for _, ep := range []string{"/api/journal/estimate/final", "/api/journal/estimate/period", "/api/journal/result/list-by-education"} {
		if rawFin, fErr := client.getJSON(ctx, ep, eduQuery); fErr == nil {
			if parsedFin, _, _, pErr := parseSPBEstimateTablePage(rawFin, 1, now, typeWeights); pErr == nil {
				for _, fg := range parsedFin.FinalGrades {
					if fg.ExternalID != "" && !seenGrades["fg:"+fg.ExternalID] {
						seenGrades["fg:"+fg.ExternalID] = true
						bundle.FinalGrades = append(bundle.FinalGrades, fg)
					}
				}
				for _, per := range parsedFin.Periods {
					if !hasPeriodIndex(bundle.Periods, per.Index) {
						bundle.Periods = append(bundle.Periods, per)
					}
				}
			}
		}
	}

	// 2. Fetch lessons & homework with pagination.
	seenLessons := map[string]bool{}
	seenHW := map[string]bool{}
	for page := 1; page <= maxSPBPages; page++ {
		q := url.Values{
			"p_educations[]":  {profile.ExternalID},
			"p_datetime_from": {dateFrom.Format("2006-01-02") + " 00:00:00"},
			"p_datetime_to":   {dateTo.Format("2006-01-02") + " 23:59:59"},
			"p_limit":         {strconv.Itoa(spbPageLimit)},
			"p_page":          {strconv.Itoa(page)},
		}
		raw, lErr := client.getJSON(ctx, "/api/journal/lesson/list-by-education", q)
		if lErr != nil {
			return SyncBundle{}, lErr
		}
		lessons, hws, subs, rems, hasMore, pErr := parseSPBLessons(raw)
		if pErr != nil {
			return SyncBundle{}, pErr
		}
		for _, sub := range subs {
			registerSubject(sub)
		}
		newOnPage := 0
		for _, ls := range lessons {
			if ls.ExternalID != "" && !seenLessons[ls.ExternalID] {
				seenLessons[ls.ExternalID] = true
				bundle.Lessons = append(bundle.Lessons, ls)
				newOnPage++
			}
		}
		for _, hw := range hws {
			if hw.ExternalID != "" && !seenHW[hw.ExternalID] {
				seenHW[hw.ExternalID] = true
				bundle.Homeworks = append(bundle.Homeworks, hw)
				newOnPage++
			}
		}
		for _, rm := range rems {
			if rm.ExternalID != "" && !seenRem[rm.ExternalID] {
				seenRem[rm.ExternalID] = true
				bundle.Remarks = append(bundle.Remarks, rm)
				newOnPage++
			}
		}
		if len(lessons) == 0 || !hasMore || (page > 1 && newOnPage == 0) {
			break
		}
	}

	bundle.Subjects = make([]ExternalSubject, 0, len(subjectMap))
	for _, s := range subjectMap {
		bundle.Subjects = append(bundle.Subjects, s)
	}

	// Auto-detect real period mode (semesters / trimesters / quarters) from portal names, count, or class grade.
	bundle.PeriodMode = inferPeriodModeFromPeriods(bundle.Periods, bundle.Profile.ClassName)

	return bundle, nil
}

// DumpAnonymized fetches raw SPB API responses and scrubs all PII for safe diagnostics/debugging.
func (p *SPBProvider) DumpAnonymized(ctx context.Context, profile ExternalProfile, opts FetchOptions) (map[string]any, error) {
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
	client, err := p.newSessionClient(opts.Session, opts.OnSessionUpdate)
	if err != nil {
		return nil, err
	}
	dump := map[string]any{
		"provider":     ProviderSPB,
		"generated_at": now.UTC().Format(time.RFC3339),
		"date_from":    dateFrom.Format("2006-01-02"),
		"date_to":      dateTo.Format("2006-01-02"),
	}
	if raw, err := client.getJSON(ctx, "/api/journal/person/related-child-list", url.Values{"p_page": {"1"}}); err == nil {
		dump["related_child_list"] = ScrubJSONAnonymized(raw)
	}
	q := url.Values{
		"p_educations[]":  {profile.ExternalID},
		"p_date_from":     {dateFrom.Format("02.01.2006")},
		"p_date_to":       {dateTo.Format("02.01.2006")},
		"p_limit":         {strconv.Itoa(spbPageLimit)},
		"p_page":          {"1"},
		"p_datetime_from": {dateFrom.Format("2006-01-02") + " 00:00:00"},
		"p_datetime_to":   {dateTo.Format("2006-01-02") + " 23:59:59"},
	}
	if raw, err := client.getJSON(ctx, "/api/journal/estimate/table", q); err == nil {
		dump["estimate_table_page1"] = ScrubJSONAnonymized(raw)
	}
	ql := url.Values{
		"p_educations[]":  {profile.ExternalID},
		"p_datetime_from": {dateFrom.Format("2006-01-02") + " 00:00:00"},
		"p_datetime_to":   {dateTo.Format("2006-01-02") + " 23:59:59"},
		"p_limit":         {strconv.Itoa(spbPageLimit)},
		"p_page":          {"1"},
	}
	if raw, err := client.getJSON(ctx, "/api/journal/lesson/list-by-education", ql); err == nil {
		dump["lessons_page1"] = ScrubJSONAnonymized(raw)
	}
	eduQ := url.Values{"p_educations[]": {profile.ExternalID}}
	extras := map[string]any{}
	for _, ep := range []string{
		"/api/journal/estimate-type/list",
		"/api/journal/estimate/type-list",
		"/api/journal/period/list",
		"/api/journal/group-period/list",
		"/api/journal/estimate/final",
		"/api/journal/estimate/period",
		"/api/journal/result/list-by-education",
	} {
		if raw, err := client.getJSON(ctx, ep, eduQ); err == nil {
			extras[ep] = ScrubJSONAnonymized(raw)
		} else {
			extras[ep] = map[string]string{"error": err.Error()}
		}
	}
	dump["extra_endpoints"] = extras
	_ = json.Marshal
	return dump, nil
}

func hasPeriodIndex(list []ExternalPeriod, idx int) bool {
	for _, p := range list {
		if p.Index == idx {
			return true
		}
	}
	return false
}
