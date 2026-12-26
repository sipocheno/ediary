// Package caldav provides a lightweight, pure-Go RFC 4791 two-way CalDAV client
// for synchronizing ediary exams and extracurricular activities with external calendars.
package caldav

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ediary/internal/domain"
)

const (
	uidPrefixExam     = "ediary-exam-"
	uidPrefixActivity = "ediary-activity-"
	uidSuffix         = "@ediary.local"
)

// Config configures a CalDAV connection.
type Config struct {
	URL      string
	Username string
	Password string
	Client   *http.Client
}

// RemoteEvent represents a single parsed VEVENT fetched from a CalDAV collection.
type RemoteEvent struct {
	Href         string
	ETag         string
	UID          string
	Kind         string // "exam" | "activity" | ""
	Summary      string
	Description  string
	Location     string
	DTStart      string
	DTEnd        string
	RRule        string
	LastModified time.Time
}

// SyncReport summarizes one bidirectional CalDAV sync pass.
type SyncReport struct {
	Pushed    int `json:"pushed"`
	Pulled    int `json:"pulled"`
	Updated   int `json:"updated"`
	Deleted   int `json:"deleted"`
	Conflicts int `json:"conflicts"`
}

// Client speaks CalDAV (PROPFIND, REPORT, PUT, DELETE) using Go's standard library.
type Client struct {
	baseURL  string
	username string
	password string
	hc       *http.Client
}

func isPrivateCalDAVHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".ts.net") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return true
	}
	return false
}

// New creates a validated CalDAV client.
func New(cfg Config) (*Client, error) {
	raw := strings.TrimSpace(cfg.URL)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("invalid CalDAV URL (expected https://...)")
	}
	if u.Scheme == "http" && !isPrivateCalDAVHost(u.Hostname()) {
		return nil, errors.New("CalDAV over internet must use HTTPS")
	}
	u.RawQuery = ""
	u.Fragment = ""
	clean := u.String()
	if !strings.HasSuffix(clean, "/") {
		clean += "/"
	}
	hc := cfg.Client
	if hc == nil {
		hc = &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &Client{
		baseURL:  clean,
		username: strings.TrimSpace(cfg.Username),
		password: cfg.Password,
		hc:       hc,
	}, nil
}

func (c *Client) setAuth(req *http.Request) {
	if c.username != "" || c.password != "" {
		req.SetBasicAuth(c.username, c.password)
	}
}

func (c *Client) resolveHref(href string) string {
	h := strings.TrimSpace(href)
	if h == "" {
		return ""
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(h)
	if err != nil {
		return ""
	}
	resolved := base.ResolveReference(ref)
	// Same-origin invariant: never send Basic Auth credentials to a cross-origin href from XML.
	if !strings.EqualFold(resolved.Scheme, base.Scheme) || !strings.EqualFold(resolved.Host, base.Host) {
		return ""
	}
	return resolved.String()
}

// multistatusXML handles generic WebDAV/CalDAV XML responses across namespaces (D:, C:, etc.).
type multistatusXML struct {
	Responses []struct {
		Href     string `xml:"href"`
		Propstat []struct {
			Prop struct {
				ETag         string `xml:"getetag"`
				CalendarData string `xml:"calendar-data"`
			} `xml:"prop"`
			Status string `xml:"status"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// FetchEvents queries all VEVENT resources from the CalDAV calendar collection.
func (c *Client) FetchEvents(ctx context.Context) ([]RemoteEvent, error) {
	reportBody := `<?xml version="1.0" encoding="utf-8" ?>
<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
  <D:prop>
    <D:getetag/>
    <C:calendar-data/>
  </D:prop>
  <C:filter>
    <C:comp-filter name="VCALENDAR">
      <C:comp-filter name="VEVENT"/>
    </C:comp-filter>
  </C:filter>
</C:calendar-query>`

	req, err := http.NewRequestWithContext(ctx, "REPORT", c.baseURL, strings.NewReader(reportBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	c.setAuth(req)

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("CalDAV auth failed (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("CalDAV REPORT failed (HTTP %d)", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	var ms multistatusXML
	if err := xml.Unmarshal(raw, &ms); err != nil {
		return nil, fmt.Errorf("CalDAV XML decode: %w", err)
	}
	events := make([]RemoteEvent, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		for _, ps := range r.Propstat {
			if strings.TrimSpace(ps.Prop.CalendarData) == "" {
				continue
			}
			for _, ev := range parseVEvents(ps.Prop.CalendarData, c.resolveHref(r.Href), strings.Trim(ps.Prop.ETag, `"`)) {
				if ev.UID != "" {
					events = append(events, ev)
				}
			}
		}
	}
	return events, nil
}

// PutEvent creates or updates a single VEVENT ICS resource on the CalDAV server.
func (c *Client) PutEvent(ctx context.Context, uid, icsBody, ifMatchETag string) error {
	target := c.baseURL + url.PathEscape(uid) + ".ics"
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewBufferString(icsBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/calendar; charset=utf-8")
	if et := strings.TrimSpace(ifMatchETag); et != "" {
		if strings.HasPrefix(et, `W/"`) || (strings.HasPrefix(et, `"`) && strings.HasSuffix(et, `"`)) {
			req.Header.Set("If-Match", et)
		} else {
			req.Header.Set("If-Match", `"`+strings.Trim(et, `"`)+`"`)
		}
	}
	c.setAuth(req)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("CalDAV auth failed (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("CalDAV PUT %s failed (HTTP %d)", uid, resp.StatusCode)
	}
	return nil
}

// DeleteEvent removes a remote VEVENT resource by href (preferred) or UID.
func (c *Client) DeleteEvent(ctx context.Context, href, uid string) error {
	target := c.resolveHref(href)
	if target == "" {
		target = c.baseURL + url.PathEscape(uid) + ".ics"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, target, nil)
	if err != nil {
		return err
	}
	c.setAuth(req)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("CalDAV DELETE %s failed (HTTP %d)", uid, resp.StatusCode)
	}
	return nil
}

// SyncDiary performs bidirectional Last-Write-Wins sync of Exams and Activities
// between a local Diary and a CalDAV server using stable SyncUID-based ICS UIDs.
func SyncDiary(ctx context.Context, c *Client, d *domain.Diary, now time.Time) (SyncReport, error) {
	var rep SyncReport
	if c == nil || d == nil {
		return rep, errors.New("client and diary are required")
	}
	d.EnsureSyncUIDs()
	remotes, err := c.FetchEvents(ctx)
	if err != nil {
		return rep, err
	}
	remoteByUID := make(map[string]RemoteEvent, len(remotes))
	for _, ev := range remotes {
		remoteByUID[ev.UID] = ev
	}

	// Build tombstone lookup for deleted exams & activities.
	examTombs := make(map[string]time.Time)
	actTombs := make(map[string]time.Time)
	for _, tb := range d.Tombstones {
		if tb.EntityUID == "" {
			continue
		}
		switch tb.EntityType {
		case "exam":
			examTombs[examICSUID(tb.EntityUID)] = tb.DeletedAt
		case "activity":
			actTombs[activityICSUID(tb.EntityUID)] = tb.DeletedAt
		}
	}

	// 1. Sync deleted local exams/activities -> DELETE on remote.
	for uid, delAt := range examTombs {
		if ev, ok := remoteByUID[uid]; ok {
			if ev.LastModified.IsZero() || delAt.After(ev.LastModified) {
				if err := c.DeleteEvent(ctx, ev.Href, ev.UID); err != nil {
					return rep, err
				}
				delete(remoteByUID, uid)
				rep.Deleted++
			}
		}
	}
	for uid, delAt := range actTombs {
		if ev, ok := remoteByUID[uid]; ok {
			if ev.LastModified.IsZero() || delAt.After(ev.LastModified) {
				if err := c.DeleteEvent(ctx, ev.Href, ev.UID); err != nil {
					return rep, err
				}
				delete(remoteByUID, uid)
				rep.Deleted++
			}
		}
	}

	seenRemote := make(map[string]bool)

	// 2. Sync Exams <-> Remote VEVENTs.
	for i := range d.Exams {
		ex := &d.Exams[i]
		uid := examICSUID(ex.SyncUID)
		seenRemote[uid] = true
		ev, exists := remoteByUID[uid]
		if !exists {
			if err := c.PutEvent(ctx, uid, marshalExamICS(*ex, uid, now), ""); err != nil {
				return rep, err
			}
			rep.Pushed++
			continue
		}
		if ev.LastModified.After(ex.UpdatedAt) {
			rep.Conflicts++
			applyICSToExam(ex, ev)
			rep.Updated++
		} else if ex.UpdatedAt.After(ev.LastModified) && !ex.UpdatedAt.IsZero() {
			if err := c.PutEvent(ctx, uid, marshalExamICS(*ex, uid, now), ev.ETag); err != nil {
				return rep, err
			}
			rep.Pushed++
		}
	}

	// 3. Sync Activities <-> Remote VEVENTs.
	for i := range d.Activities {
		act := &d.Activities[i]
		uid := activityICSUID(act.SyncUID)
		seenRemote[uid] = true
		ev, exists := remoteByUID[uid]
		if !exists {
			if err := c.PutEvent(ctx, uid, marshalActivityICS(*act, uid, now), ""); err != nil {
				return rep, err
			}
			rep.Pushed++
			continue
		}
		if ev.LastModified.After(act.UpdatedAt) {
			rep.Conflicts++
			applyICSToActivity(act, ev, now)
			rep.Updated++
		} else if act.UpdatedAt.After(ev.LastModified) && !act.UpdatedAt.IsZero() {
			if err := c.PutEvent(ctx, uid, marshalActivityICS(*act, uid, now), ev.ETag); err != nil {
				return rep, err
			}
			rep.Pushed++
		}
	}

	// 4. Pull new remote events not present locally (and not tombstoned).
	for _, ev := range remoteByUID {
		if seenRemote[ev.UID] {
			continue
		}
		if _, tomb := examTombs[ev.UID]; tomb {
			continue
		}
		if _, tomb := actTombs[ev.UID]; tomb {
			continue
		}
		if ev.Kind == "activity" || strings.HasPrefix(ev.UID, uidPrefixActivity) || strings.Contains(strings.ToUpper(ev.RRule), "FREQ=WEEKLY") {
			day, st, en := parseActivitySchedule(ev, now)
			id := d.AddActivity(domain.ActivityInput{
				Title:     ev.Summary,
				Day:       day,
				StartTime: st,
				EndTime:   en,
				Location:  ev.Location,
				Notes:     ev.Description,
			}, now)
			if syncUID := extractSyncUID(ev.UID, uidPrefixActivity); syncUID != "" {
				for j := range d.Activities {
					if d.Activities[j].ID == id {
						d.Activities[j].SyncUID = syncUID
						if !ev.LastModified.IsZero() {
							d.Activities[j].UpdatedAt = ev.LastModified.UTC()
						}
						break
					}
				}
			}
			rep.Pulled++
			continue
		}
		dateStr := parseICSDate(ev.DTStart, now)
		subj, title := splitExamSummary(ev.Summary)
		id := d.AddExam(domain.ExamInput{
			Subject: subj,
			Title:   title,
			Kind:    "exam",
			Date:    dateStr,
			Room:    ev.Location,
			Notes:   ev.Description,
		}, now)
		if syncUID := extractSyncUID(ev.UID, uidPrefixExam); syncUID != "" {
			for j := range d.Exams {
				if d.Exams[j].ID == id {
					d.Exams[j].SyncUID = syncUID
					if !ev.LastModified.IsZero() {
						d.Exams[j].UpdatedAt = ev.LastModified.UTC()
					}
					break
				}
			}
		}
		rep.Pulled++
	}

	d.Normalize(now)
	return rep, nil
}

func examICSUID(syncUID string) string {
	if strings.HasPrefix(syncUID, "ext:") {
		return strings.TrimPrefix(syncUID, "ext:")
	}
	return uidPrefixExam + syncUID + uidSuffix
}

func activityICSUID(syncUID string) string {
	if strings.HasPrefix(syncUID, "ext:") {
		return strings.TrimPrefix(syncUID, "ext:")
	}
	return uidPrefixActivity + syncUID + uidSuffix
}

func extractSyncUID(icsUID, prefix string) string {
	if strings.HasPrefix(icsUID, prefix) {
		s := strings.TrimPrefix(icsUID, prefix)
		return strings.TrimSuffix(s, uidSuffix)
	}
	return "ext:" + icsUID
}

func escapeICS(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, ";", "\\;")
	return s
}

var icsUnescaper = strings.NewReplacer(
	`\\`, `\`,
	`\n`, "\n",
	`\N`, "\n",
	`\,`, ",",
	`\;`, ";",
)

func unescapeICS(s string) string {
	return icsUnescaper.Replace(s)
}

func marshalExamICS(ex domain.Exam, uid string, now time.Time) string {
	mod := ex.UpdatedAt
	if mod.IsZero() {
		mod = now
	}
	dateCompact := strings.ReplaceAll(strings.TrimSpace(ex.Date), "-", "")
	if len(dateCompact) != 8 {
		dateCompact = now.Format("20060102")
	}
	summary := strings.TrimSpace(ex.Title)
	if ex.Subject != "" && !strings.Contains(strings.ToLower(summary), strings.ToLower(ex.Subject)) {
		if summary != "" {
			summary = ex.Subject + ": " + summary
		} else {
			summary = ex.Subject
		}
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//ediary//CalDAV//EN\r\nBEGIN:VEVENT\r\n")
	fmt.Fprintf(&b, "UID:%s\r\n", uid)
	fmt.Fprintf(&b, "DTSTAMP:%s\r\n", now.UTC().Format("20060102T150405Z"))
	fmt.Fprintf(&b, "LAST-MODIFIED:%s\r\n", mod.UTC().Format("20060102T150405Z"))
	fmt.Fprintf(&b, "DTSTART;VALUE=DATE:%s\r\n", dateCompact)
	fmt.Fprintf(&b, "SUMMARY:%s\r\n", escapeICS(summary))
	if ex.Room != "" {
		fmt.Fprintf(&b, "LOCATION:%s\r\n", escapeICS(ex.Room))
	}
	if ex.Notes != "" {
		fmt.Fprintf(&b, "DESCRIPTION:%s\r\n", escapeICS(ex.Notes))
	}
	b.WriteString("X-EDIARY-KIND:exam\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	return b.String()
}

var icsWeekdays = [7]string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

func marshalActivityICS(act domain.Activity, uid string, now time.Time) string {
	mod := act.UpdatedAt
	if mod.IsZero() {
		mod = now
	}
	day := act.Day
	if day < 0 || day > 6 {
		day = 0
	}
	st := strings.ReplaceAll(strings.TrimSpace(act.StartTime), ":", "")
	if len(st) != 4 {
		st = "1600"
	}
	en := strings.ReplaceAll(strings.TrimSpace(act.EndTime), ":", "")
	if len(en) != 4 || en <= st {
		if t, err := time.Parse("1504", st); err == nil {
			en = t.Add(time.Hour).Format("1504")
		} else {
			en = "1700"
		}
	}
	// Anchor date to next matching weekday relative to now.
	anchor := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	curWD := (int(anchor.Weekday()) + 6) % 7
	anchor = anchor.AddDate(0, 0, (day-curWD+7)%7)
	dateStr := anchor.Format("20060102")

	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//ediary//CalDAV//EN\r\nBEGIN:VEVENT\r\n")
	fmt.Fprintf(&b, "UID:%s\r\n", uid)
	fmt.Fprintf(&b, "DTSTAMP:%s\r\n", now.UTC().Format("20060102T150405Z"))
	fmt.Fprintf(&b, "LAST-MODIFIED:%s\r\n", mod.UTC().Format("20060102T150405Z"))
	fmt.Fprintf(&b, "DTSTART:%sT%s00\r\n", dateStr, st)
	fmt.Fprintf(&b, "DTEND:%sT%s00\r\n", dateStr, en)
	fmt.Fprintf(&b, "RRULE:FREQ=WEEKLY;BYDAY=%s\r\n", icsWeekdays[day])
	fmt.Fprintf(&b, "SUMMARY:%s\r\n", escapeICS(act.Title))
	if act.Location != "" {
		fmt.Fprintf(&b, "LOCATION:%s\r\n", escapeICS(act.Location))
	}
	if act.Notes != "" {
		fmt.Fprintf(&b, "DESCRIPTION:%s\r\n", escapeICS(act.Notes))
	}
	b.WriteString("X-EDIARY-KIND:activity\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	return b.String()
}

func unfoldICS(raw string) []string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		if (strings.HasPrefix(ln, " ") || strings.HasPrefix(ln, "\t")) && len(out) > 0 {
			out[len(out)-1] += ln[1:]
		} else {
			out = append(out, ln)
		}
	}
	return out
}

func parseVEvents(ics, href, etag string) []RemoteEvent {
	var out []RemoteEvent
	var cur *RemoteEvent
	for _, line := range unfoldICS(ics) {
		up := strings.ToUpper(strings.TrimSpace(line))
		if up == "BEGIN:VEVENT" {
			cur = &RemoteEvent{Href: href, ETag: etag}
			continue
		}
		if up == "END:VEVENT" && cur != nil {
			out = append(out, *cur)
			cur = nil
			continue
		}
		if cur == nil {
			continue
		}
		idx := strings.IndexByte(line, ':')
		if idx < 0 {
			continue
		}
		keyPart := strings.ToUpper(line[:idx])
		if semi := strings.IndexByte(keyPart, ';'); semi >= 0 {
			keyPart = keyPart[:semi]
		}
		val := strings.TrimSpace(line[idx+1:])
		switch keyPart {
		case "UID":
			cur.UID = val
		case "SUMMARY":
			cur.Summary = unescapeICS(val)
		case "DESCRIPTION":
			cur.Description = unescapeICS(val)
		case "LOCATION":
			cur.Location = unescapeICS(val)
		case "DTSTART":
			cur.DTStart = val
		case "DTEND":
			cur.DTEnd = val
		case "RRULE":
			cur.RRule = val
		case "X-EDIARY-KIND":
			cur.Kind = strings.ToLower(val)
		case "LAST-MODIFIED":
			if t, err := parseICSTime(val); err == nil {
				cur.LastModified = t
			}
		}
	}
	return out
}

func parseICSTime(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	for _, layout := range []string{"20060102T150405Z", "20060102T150405", "20060102"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized ICS time %q", v)
}

func parseICSDate(v string, fallback time.Time) string {
	v = strings.TrimSpace(v)
	if len(v) >= 8 {
		if t, err := time.Parse("20060102", v[:8]); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return fallback.Format("2006-01-02")
}

func parseActivitySchedule(ev RemoteEvent, fallback time.Time) (day int, startTime, endTime string) {
	day = (int(fallback.Weekday()) + 6) % 7
	upper := strings.ToUpper(ev.RRule)
	for i, abbr := range icsWeekdays {
		if strings.Contains(upper, "BYDAY="+abbr) {
			day = i
			break
		}
	}
	startTime = "16:00"
	if ti := strings.IndexByte(ev.DTStart, 'T'); ti >= 0 && len(ev.DTStart) >= ti+5 {
		startTime = ev.DTStart[ti+1:ti+3] + ":" + ev.DTStart[ti+3:ti+5]
	}
	endTime = ""
	if ti := strings.IndexByte(ev.DTEnd, 'T'); ti >= 0 && len(ev.DTEnd) >= ti+5 {
		endTime = ev.DTEnd[ti+1:ti+3] + ":" + ev.DTEnd[ti+3:ti+5]
	}
	return day, startTime, endTime
}

func splitExamSummary(summary string) (subject, title string) {
	s := strings.TrimSpace(summary)
	if idx := strings.Index(s, ":"); idx > 0 && idx < 40 {
		return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+1:])
	}
	return s, s
}

func applyICSToExam(ex *domain.Exam, ev RemoteEvent) {
	subj, title := splitExamSummary(ev.Summary)
	if subj != "" {
		ex.Subject = subj
	}
	if title != "" {
		ex.Title = title
	}
	if len(ev.DTStart) >= 8 {
		if t, err := time.Parse("20060102", ev.DTStart[:8]); err == nil {
			ex.Date = t.Format("2006-01-02")
		}
	}
	ex.Room = ev.Location
	ex.Notes = ev.Description
	if !ev.LastModified.IsZero() {
		ex.UpdatedAt = ev.LastModified.UTC()
	}
}

func applyICSToActivity(act *domain.Activity, ev RemoteEvent, now time.Time) {
	if ev.Summary != "" {
		act.Title = ev.Summary
	}
	day, st, en := parseActivitySchedule(ev, now)
	act.Day = day
	if st != "" {
		act.StartTime = st
	}
	act.EndTime = en
	act.Location = ev.Location
	act.Notes = ev.Description
	if !ev.LastModified.IsZero() {
		act.UpdatedAt = ev.LastModified.UTC()
	}
}
