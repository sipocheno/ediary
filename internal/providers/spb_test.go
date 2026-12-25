package providers

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ediary/internal/domain"
)

func makeTestJWT(expUnix int64) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	pld := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d,"sub":"123"}`, expUnix)))
	sig := base64.RawURLEncoding.EncodeToString([]byte("test-signature-bytes"))
	return hdr + "." + pld + "." + sig
}

func TestRegistryAndPlaceholders(t *testing.T) {
	reg := NewDefaultRegistry()
	descs := reg.Descriptors()
	if len(descs) != 5 {
		t.Fatalf("expected 5 providers, got %d", len(descs))
	}
	if descs[0].ID != ProviderSPB || descs[0].Status != StatusActive {
		t.Fatalf("expected spb active first, got %+v", descs[0])
	}

	for _, id := range []string{ProviderDnevnikRU, ProviderEljur, ProviderNetCity} {
		p, err := reg.Get(id)
		if err != nil {
			t.Fatalf("provider %s missing: %v", id, err)
		}
		if p.Descriptor().Status != StatusComingSoon {
			t.Fatalf("expected %s coming_soon, got %s", id, p.Descriptor().Status)
		}
		if _, err := p.ListProfiles(context.Background(), Session{Token: "t"}, nil); !errors.Is(err, ErrProviderComingSoon) {
			t.Fatalf("expected ErrProviderComingSoon for %s ListProfiles, got %v", id, err)
		}
		if _, err := p.FetchBundle(context.Background(), ExternalProfile{ExternalID: "1"}, FetchOptions{}); !errors.Is(err, ErrProviderComingSoon) {
			t.Fatalf("expected ErrProviderComingSoon for %s FetchBundle, got %v", id, err)
		}
	}
	if mes, err := reg.Get(ProviderMES); err != nil || mes.Descriptor().Status != StatusActive {
		t.Fatalf("expected mes to be active in v6.1.0, got err=%v desc=%+v", err, mes.Descriptor())
	}
}

func TestParseAuthInputAndJWT(t *testing.T) {
	futureTok := makeTestJWT(time.Now().Add(2 * time.Hour).Unix())
	curl := fmt.Sprintf(`curl 'https://dnevnik2.petersburgedu.ru/api/journal/person/related-child-list' \
  -H 'User-Agent: TestBrowser/1.0' \
  -H 'Cookie: session_id=xyz; X-JWT-Token=%s'`, futureTok)

	sess, err := ParseAuthInput(curl)
	if err != nil {
		t.Fatalf("ParseAuthInput curl failed: %v", err)
	}
	if sess.Token != futureTok {
		t.Fatalf("token mismatch")
	}
	if sess.UserAgent != "TestBrowser/1.0" {
		t.Fatalf("expected UA TestBrowser/1.0, got %q", sess.UserAgent)
	}
	if IsJWTExpired(sess.Token, time.Now(), time.Minute) {
		t.Fatalf("future token should not be expired")
	}

	// Raw JWT paste
	sess2, err := ParseAuthInput(futureTok)
	if err != nil || sess2.Token != futureTok {
		t.Fatalf("raw JWT parse failed: %+v %v", sess2, err)
	}

	// Expired JWT detection
	pastTok := makeTestJWT(time.Now().Add(-10 * time.Minute).Unix())
	if !IsJWTExpired(pastTok, time.Now(), time.Minute) {
		t.Fatalf("past token should be expired")
	}
}

func TestSPBProviderFixturesAndTokenRefresh(t *testing.T) {
	initialTok := makeTestJWT(time.Now().Add(2 * time.Hour).Unix())
	refreshedTok := makeTestJWT(time.Now().Add(4 * time.Hour).Unix())

	mux := http.NewServeMux()
	mux.HandleFunc("/api/journal/person/related-child-list", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-JWT-Token") == "expired-manual" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "X-JWT-Token", Value: refreshedTok, Path: "/"})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {
				"items": [{
					"id": 1001,
					"surname": "Иванов",
					"firstname": "Артём",
					"middlename": "Сергеевич",
					"educations": [{
						"education_id": 55501,
						"institution_name": "ГБОУ Гимназия №1",
						"group_name": "9А",
						"academic_year": "2026-2027"
					}]
				}]
			}
		}`))
	})
	mux.HandleFunc("/api/journal/estimate/table", func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("p_page")
		w.Header().Set("Content-Type", "application/json")
		if page == "1" {
			_, _ = w.Write([]byte(`{
				"data": {
					"pagination": {"page_current": 1, "page_last": 2},
					"periods": [
						{"number": 1, "name": "1 четверть", "date_from": "01.09.2026", "date_to": "25.10.2026"},
						{"number": 2, "name": "2 четверть", "date_from": "05.11.2026", "date_to": "28.12.2026"}
					],
					"items": [
						{"id": "e1", "subject_id": "s1", "subject_name": "Алгебра", "estimate_value_name": "5", "estimate_type_name": "Контрольная работа", "date": "10.09.2026", "period_number": 1},
						{"id": "e2", "subject_id": "s1", "subject_name": "Алгебра", "estimate_value_name": "Н", "estimate_type_name": "Посещаемость", "date": "11.09.2026", "period_number": 1},
						{"id": "e3", "subject_id": "s2", "subject_name": "Физика", "estimate_value_name": "Б", "date": "12.09.2026", "period_number": 1},
						{"id": "e4", "subject_id": "s2", "subject_name": "Физика", "estimate_value_name": null, "estimate_type_name": "Замечание", "estimate_comment": "Опоздал на урок", "date": "12.09.2026", "period_number": 1}
					]
				}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"data": {
				"pagination": {"page_current": 2, "page_last": 2},
				"items": [
					{"id": "e5", "subject_id": "s2", "subject_name": "Физика", "estimate_value_name": "4", "estimate_type_name": "Домашнее задание", "date": "14.09.2026", "period_number": 1}
				]
			}
		}`))
	})
	mux.HandleFunc("/api/journal/lesson/list-by-education", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {
				"items": [
					{
						"id": "l1",
						"subject_id": "s1",
						"subject_name": "Алгебра",
						"teacher_name": "Смирнова О.И.",
						"datetime_from": "2026-09-14 08:30:00",
						"datetime_to": "2026-09-14 09:15:00",
						"number": 1,
						"room_name": "304",
						"tasks": [{"id": "hw1", "task_name": "№125-130", "date_to": "2026-09-15", "link": "https://example.org/task"}]
					}
				]
			}
		}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	spb := NewSPBProvider(srv.URL)
	var updatedToken string
	profiles, err := spb.ListProfiles(context.Background(), Session{Token: initialTok}, func(u Session) {
		updatedToken = u.Token
	})
	if err != nil {
		t.Fatalf("ListProfiles failed: %v", err)
	}
	if len(profiles) != 1 || profiles[0].ExternalID != "55501" || profiles[0].ClassName != "9А" {
		t.Fatalf("unexpected profiles: %+v", profiles)
	}
	if updatedToken != refreshedTok {
		t.Fatalf("expected Set-Cookie refresh token update, got %q", updatedToken)
	}

	bundle, err := spb.FetchBundle(context.Background(), profiles[0], FetchOptions{
		Session:  Session{Token: refreshedTok},
		DateFrom: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		DateTo:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		Now:      time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("FetchBundle failed: %v", err)
	}

	if len(bundle.Grades) != 2 {
		t.Fatalf("expected strictly 2 numeric grades (no Н/Б/remarks), got %+v", bundle.Grades)
	}
	// When API omits explicit weight field, category weight applies (test=2.0, hw=1.0).
	if bundle.Grades[0].Value100 != 500 || bundle.Grades[0].Category != domain.GradeCatTest || bundle.Grades[0].Weight != 2.0 {
		t.Fatalf("unexpected grade[0]: %+v", bundle.Grades[0])
	}
	if bundle.Grades[1].Value100 != 400 || bundle.Grades[1].Category != domain.GradeCatHW || bundle.Grades[1].Weight != 1.0 {
		t.Fatalf("unexpected grade[1]: %+v", bundle.Grades[1])
	}
	if len(bundle.Attendance) != 2 || bundle.Attendance[0].Kind != domain.AttendAbsent || bundle.Attendance[1].Kind != domain.AttendSick {
		t.Fatalf("unexpected attendance: %+v", bundle.Attendance)
	}
	if len(bundle.Remarks) != 1 || bundle.Remarks[0].Text != "Опоздал на урок" {
		t.Fatalf("unexpected remarks: %+v", bundle.Remarks)
	}
	if len(bundle.Homeworks) != 1 || bundle.Homeworks[0].Task != "№125-130" {
		t.Fatalf("unexpected homeworks: %+v", bundle.Homeworks)
	}
	if len(bundle.Lessons) != 1 || bundle.Lessons[0].Room != "304" || bundle.Lessons[0].StartTime != "08:30" {
		t.Fatalf("unexpected lessons: %+v", bundle.Lessons)
	}

	// Verify 401 maps to ErrSessionExpired
	if _, err := spb.ListProfiles(context.Background(), Session{Token: "expired-manual"}, nil); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired on 401, got %v", err)
	}
}

func TestSPBParserDoubleGradesDecoratorsNestedAndTopLevelPagination(t *testing.T) {
	raw := `{
		"data": {
			"current": 1,
			"last": 3,
			"items": [
				{
					"subject_id": "10",
					"subject_name": "История",
					"date": "2026-10-05",
					"estimates": [
						{"estimate_value_name": "5/4", "estimate_type_name": "Ответ на уроке"},
						{"estimate_value_name": "5•", "estimate_type_name": "Домашнее задание"},
						{"estimate_value_name": "4 (у)", "estimate_type_name": "Самостоятельная работа"},
						{"estimate_value_name": "4", "estimate_type_name": "Работа на уроке"},
						{"estimate_value_name": "4", "estimate_type_name": "Работа на уроке"}
					]
				}
			]
		}
	}`
	parsed, hasMore, itemCount, err := parseSPBEstimateTablePage([]byte(raw), 1, time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !hasMore || itemCount != 1 {
		t.Fatalf("expected hasMore=true (top-level current=1,last=3) and itemCount=1, got hasMore=%v itemCount=%d", hasMore, itemCount)
	}
	// 5/4 (2 grades) + 5• + 4 (у) + 4 + 4 = 6 unique grades!
	if len(parsed.Grades) != 6 {
		t.Fatalf("expected 6 grades (double + decorated + identical marks preserved), got %d: %+v", len(parsed.Grades), parsed.Grades)
	}
	if parsed.Grades[0].Value100 != 500 || parsed.Grades[1].Value100 != 400 {
		t.Fatalf("expected double grade 5/4 split into 500 and 400, got %+v %+v", parsed.Grades[0], parsed.Grades[1])
	}
}

func TestSPBPeriodInferenceWeightsDictAndFinalFlags(t *testing.T) {
	if got := inferPeriodModeFromPeriods(nil, "10А"); got != domain.PeriodModeSemesters {
		t.Fatalf("expected semesters for grade 10A when periods omitted, got %q", got)
	}
	if got := inferPeriodModeFromPeriods(nil, "11 Б"); got != domain.PeriodModeSemesters {
		t.Fatalf("expected semesters for grade 11B when periods omitted, got %q", got)
	}
	if got := inferPeriodModeFromPeriods(nil, "7В"); got != "" {
		t.Fatalf("expected empty (preserve user mode) when periods omitted for 7V, got %q", got)
	}
	raw := `{
		"data": {
			"estimate_types": [
				{"code": 1058, "name": "Работа на уроке", "weight": 1.25}
			],
			"items": [
				{"id": "1", "subject_id": "s1", "subject_name": "Физика", "estimate_value_name": "5", "estimate_type_code": 1058, "estimate_type_name": "Работа на уроке", "date": "10.10.2026"},
				{"id": "2", "subject_id": "s1", "subject_name": "Физика", "estimate_value_name": "4", "is_final": true, "period_name": "1 полугодие", "date": "25.12.2026"}
			]
		}
	}`
	parsed, _, _, err := parseSPBEstimateTablePage([]byte(raw), 1, time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(parsed.Grades) != 1 || parsed.Grades[0].Weight != 1.25 {
		t.Fatalf("expected explicit dictionary weight 1.25 on regular grade, got %+v", parsed.Grades)
	}
	if len(parsed.FinalGrades) != 1 || parsed.FinalGrades[0].PeriodIndex != 1 || parsed.FinalGrades[0].RawValue != "4" {
		t.Fatalf("expected final grade for semester 1 isolated, got %+v", parsed.FinalGrades)
	}
	// Verify "аттестация" never triggers substring match for "тест".
	if _, w := mapSPBCategoryAndWeight("Аттестационная работа", ""); w != 1.0 {
		t.Fatalf("expected weight 1.0 for 'Аттестационная работа', got %v", w)
	}
	if _, w := mapSPBCategoryAndWeight("Тест по теме", ""); w != 1.5 {
		t.Fatalf("expected weight 1.5 for 'Тест по теме', got %v", w)
	}
	if _, w := mapSPBCategoryAndWeight("Контрольная работа", ""); w != 2.0 {
		t.Fatalf("expected weight 2.0 for 'Контрольная работа', got %v", w)
	}
	if _, w := mapSPBCategoryAndWeight("Домашнее задание", ""); w != 1.0 {
		t.Fatalf("expected weight 1.0 for 'Домашнее задание', got %v", w)
	}
}
