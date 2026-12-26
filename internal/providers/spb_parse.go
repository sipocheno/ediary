package providers

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"ediary/internal/domain"
)

func decodeJSONMap(raw jsontext.Value) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return map[string]any{}, nil
	}
	return m, nil
}

func asSlice(v any) []any {
	if v == nil {
		return nil
	}
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func asMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return ""
		}
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

func firstNonEmpty(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := asString(m[k]); s != "" {
			return s
		}
	}
	return ""
}

func extractItemsAndMore(root map[string]any) ([]any, bool) {
	data := root
	if d := asMap(root["data"]); d != nil {
		data = d
	}
	items := asSlice(data["items"])
	if len(items) == 0 {
		items = asSlice(root["items"])
	}
	if len(items) == 0 {
		if arr := asSlice(root["data"]); len(arr) > 0 {
			items = arr
		}
	}
	if len(items) == 0 {
		items = asSlice(data["estimates"])
	}

	explicitPag := false
	hasMore := false
	checkPagMap := func(pag map[string]any) {
		if pag == nil {
			return
		}
		cur := parseInt(pag["page_current"])
		if cur == 0 {
			cur = parseInt(pag["current"])
		}
		last := parseInt(pag["page_last"])
		if last == 0 {
			last = parseInt(pag["last"])
		}
		if last == 0 {
			last = parseInt(pag["total_pages"])
		}
		if last == 0 {
			last = parseInt(pag["page_count"])
		}
		next := parseInt(pag["next"])
		total := parseInt(pag["total_items"])
		if total == 0 {
			total = parseInt(pag["total"])
		}
		if total == 0 {
			total = parseInt(pag["count"])
		}
		limit := parseInt(pag["limit"])
		if limit == 0 {
			limit = parseInt(pag["per_page"])
		}
		if last > 0 && cur > 0 {
			explicitPag = true
			if last > cur {
				hasMore = true
			}
		} else if next > 0 && cur > 0 {
			explicitPag = true
			if next > cur {
				hasMore = true
			}
		} else if total > 0 && cur > 0 && limit > 0 {
			explicitPag = true
			if cur*limit < total {
				hasMore = true
			}
		}
	}

	checkPagMap(asMap(data["before_pagination"]))
	checkPagMap(asMap(data["pagination"]))
	if !explicitPag {
		// dnevnik2 often places pagination fields (before/current/last/next/total_items/total_pages) directly on data!
		checkPagMap(data)
	}
	if asString(data["has_more"]) == "true" {
		explicitPag = true
		hasMore = true
	}
	// If no explicit pagination metadata was returned, probe the next page when the page looks non-trivial
	// (e.g. >= 20 items, covering portals that silently cap p_limit at 20/50/100).
	// The caller stops immediately on an empty page or when zero new records are found.
	if !explicitPag && len(items) >= 20 {
		hasMore = true
	}
	return items, hasMore
}

func parseInt(v any) int {
	s := asString(v)
	if s == "" {
		return 0
	}
	i, err := strconv.Atoi(s)
	if err == nil {
		return i
	}
	f, fErr := strconv.ParseFloat(s, 64)
	if fErr != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return int(math.Round(f))
}

// normalizeSPBDate converts "DD.MM.YYYY", "YYYY-MM-DD", or RFC3339 timestamps into "YYYY-MM-DD".
func normalizeSPBDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip time suffix for common formats.
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[:10]
	}
	if len(s) >= 10 && s[2] == '.' && s[5] == '.' {
		if t, err := time.Parse("02.01.2006", s[:10]); err == nil {
			return t.Format("2006-01-02")
		}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "02.01.2006 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// normalizeSPBTime extracts "HH:MM" from "YYYY-MM-DD HH:MM:SS" or "HH:MM:SS" or "HH:MM".
func normalizeSPBTime(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, " T"); idx >= 0 && idx+1 < len(s) {
		s = s[idx+1:]
	}
	if len(s) >= 5 && s[2] == ':' {
		if _, err := time.Parse("15:04", s[:5]); err == nil {
			return s[:5]
		}
	}
	return ""
}

func formatFullName(m map[string]any) string {
	if full := firstNonEmpty(m, "full_name", "fio", "name"); full != "" {
		return full
	}
	parts := []string{}
	for _, k := range []string{"surname", "last_name", "firstname", "first_name", "middlename", "middle_name"} {
		if p := asString(m[k]); p != "" {
			// Avoid duplicating firstname/first_name if both keys exist.
			if len(parts) == 0 || parts[len(parts)-1] != p {
				parts = append(parts, p)
			}
		}
	}
	return strings.Join(parts, " ")
}

func parseSPBProfiles(raw jsontext.Value) ([]ExternalProfile, error) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, fmt.Errorf("parse spb profiles: %w", err)
	}
	items, _ := extractItemsAndMore(root)
	if len(items) == 0 {
		// Some responses place list directly under data as an array.
		if arr := asSlice(root["data"]); len(arr) > 0 {
			items = arr
		}
	}

	var out []ExternalProfile
	for _, itemAny := range items {
		item := asMap(itemAny)
		if item == nil {
			continue
		}
		personID := firstNonEmpty(item, "id", "person_id", "identity_id")
		fullName := formatFullName(item)

		edus := asSlice(item["educations"])
		if len(edus) == 0 {
			// Single education flattened onto item
			if eduID := firstNonEmpty(item, "education_id"); eduID != "" {
				out = append(out, ExternalProfile{
					ExternalID:   eduID,
					PersonID:     personID,
					FullName:     fullName,
					School:       firstNonEmpty(item, "institution_name", "school_name"),
					ClassName:    firstNonEmpty(item, "group_name", "class_name"),
					AcademicYear: normalizeYearLabel(firstNonEmpty(item, "academic_year", "year_name")),
				})
			}
			continue
		}

		for _, eduAny := range edus {
			edu := asMap(eduAny)
			if edu == nil {
				continue
			}
			eduID := firstNonEmpty(edu, "education_id", "id")
			if eduID == "" {
				continue
			}
			school := firstNonEmpty(edu, "institution_name", "school_name", "organization_name")
			if inst := asMap(edu["institution"]); inst != nil && school == "" {
				school = firstNonEmpty(inst, "short_name", "name", "full_name")
			}
			className := firstNonEmpty(edu, "group_name", "class_name")
			groupID := firstNonEmpty(edu, "group_id")
			if grp := asMap(edu["group"]); grp != nil {
				if className == "" {
					className = firstNonEmpty(grp, "name", "short_name")
				}
				if groupID == "" {
					groupID = firstNonEmpty(grp, "id")
				}
			}
			year := normalizeYearLabel(firstNonEmpty(edu, "academic_year", "year_name"))
			out = append(out, ExternalProfile{
				ExternalID:   eduID,
				PersonID:     personID,
				FullName:     fullName,
				School:       school,
				ClassName:    className,
				AcademicYear: year,
				GroupID:      groupID,
			})
		}
	}
	return out, nil
}

func normalizeYearLabel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "-", "/")
	return s
}

type parsedEstimateTable struct {
	Subjects    []ExternalSubject
	Periods     []ExternalPeriod
	Grades      []ExternalGrade
	FinalGrades []ExternalFinalGrade
	Attendance  []ExternalAttendance
	Remarks     []ExternalRemark
}

// inferFinalGradeKind reports whether an estimate row represents an official final/attestation grade
// (quarter / trimester / semester / year / exam / final) rather than a regular lesson grade.
func inferFinalGradeKind(typeName, typeCode string) (kind string, isFinal bool) {
	tc := strings.ToLower(strings.TrimSpace(typeCode))
	combined := strings.ToLower(strings.TrimSpace(typeName + " " + tc))
	if combined == "" {
		return "", false
	}
	// Regular graded tests titled "Итоговая контрольная работа" / "Итоговый тест"
	// are regular weighted assessments, NOT official attestation grades.
	if strings.Contains(combined, "контрольн") || strings.Contains(combined, "к/р") ||
		strings.Contains(combined, "диктант") || strings.Contains(combined, "сочинен") ||
		containsStandaloneWord(combined, "тест") || containsStandaloneWord(combined, "test") {
		return "", false
	}
	switch {
	case strings.Contains(combined, "годов") || strings.Contains(combined, "за год") || strings.Contains(combined, "annual") ||
		strings.Contains(combined, "year_final") || tc == "year":
		return domain.FinalKindYear, true
	case strings.Contains(combined, "экзамен") || strings.Contains(combined, "огэ") || strings.Contains(combined, "егэ") || tc == "exam":
		return domain.FinalKindExam, true
	case strings.Contains(combined, "итогов") || strings.Contains(combined, "аттестат") || tc == "final":
		return domain.FinalKindFinal, true
	case strings.Contains(combined, "четверт") || strings.Contains(combined, "полугод") || strings.Contains(combined, "триместр") ||
		strings.Contains(combined, "за период") || strings.Contains(combined, "period_estimate") ||
		strings.Contains(combined, "quarter") || strings.Contains(combined, "semester") ||
		strings.Contains(combined, "halfyear") || strings.Contains(combined, "trimester"):
		return domain.FinalKindPeriod, true
	default:
		return "", false
	}
}

// inferPeriodModeFromPeriods determines quarters / trimesters / semesters using portal names & count,
// falling back to student class grade (10-11 -> semesters) when the portal omits period metadata.
// Returns "" when unknown so existing user/stored period_mode is never silently overwritten to quarters.
func inferPeriodModeFromPeriods(periods []ExternalPeriod, className string) string {
	for _, p := range periods {
		ln := strings.ToLower(p.Name)
		if strings.Contains(ln, "полугод") || strings.Contains(ln, "semest") {
			return domain.PeriodModeSemesters
		}
		if strings.Contains(ln, "триместр") || strings.Contains(ln, "trimest") {
			return domain.PeriodModeTrimesters
		}
		if strings.Contains(ln, "четверт") || strings.Contains(ln, "quarter") {
			return domain.PeriodModeQuarters
		}
	}
	switch len(periods) {
	case 2:
		return domain.PeriodModeSemesters
	case 3:
		return domain.PeriodModeTrimesters
	case 4:
		return domain.PeriodModeQuarters
	}
	// Fallback from class name: Russian high school (10-11 grade) uses semesters (2 half-years).
	cn := strings.TrimSpace(className)
	digits := ""
	for _, r := range cn {
		if r >= '0' && r <= '9' {
			digits += string(r)
		} else if digits != "" {
			break
		}
	}
	if digits == "10" || digits == "11" {
		return domain.PeriodModeSemesters
	}
	return ""
}

func inferPeriodIndexFromName(name string) int {
	ln := strings.ToLower(strings.TrimSpace(name))
	if ln == "" {
		return 0
	}
	for _, pair := range []struct {
		idx   int
		hints []string
	}{
		{1, []string{"1 полуг", "1-е полуг", "1-ое полуг", "i полуг", "1 четв", "1-я четв", "1-ая четв", "i четв", "1 триместр", "1-й триместр", "первое полуг", "первая четв"}},
		{2, []string{"2 полуг", "2-е полуг", "2-ое полуг", "ii полуг", "2 четв", "2-я четв", "2-ая четв", "ii четв", "2 триместр", "2-й триместр", "второе полуг", "вторая четв"}},
		{3, []string{"3 четв", "3-я четв", "3-ая четв", "iii четв", "3 триместр", "3-й триместр", "третья четв"}},
		{4, []string{"4 четв", "4-я четв", "4-ая четв", "iv четв", "четвертая четв", "четвёртая четв"}},
	} {
		for _, h := range pair.hints {
			if strings.Contains(ln, h) {
				return pair.idx
			}
		}
	}
	return 0
}

func parseBoolField(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case string:
		ls := strings.ToLower(strings.TrimSpace(x))
		return ls == "true" || ls == "1" || ls == "yes"
	default:
		return false
	}
}

func extractWeightFromMap(m map[string]any, keys ...string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	for _, k := range keys {
		if raw := asString(m[k]); raw != "" {
			if f, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64); err == nil &&
				!math.IsNaN(f) && !math.IsInf(f, 0) &&
				f >= domain.MinWeight && f <= domain.MaxWeight {
				return domain.NormalizeWeight(f), true
			}
		}
	}
	return 0, false
}

// parseSPBEstimateTypeWeights builds a lookup table of real weights from any estimate-type dictionary.
func parseSPBEstimateTypeWeights(root map[string]any) map[string]float64 {
	out := map[string]float64{}
	data := root
	if d := asMap(root["data"]); d != nil {
		data = d
	}
	var lists [][]any
	for _, src := range []map[string]any{data, root} {
		for _, key := range []string{"estimate_types", "types", "items"} {
			if arr := asSlice(src[key]); len(arr) > 0 {
				lists = append(lists, arr)
			}
		}
	}
	for _, list := range lists {
		for _, itemAny := range list {
			m := asMap(itemAny)
			if m == nil {
				continue
			}
			wt, ok := extractWeightFromMap(m, "weight", "estimate_weight", "estimate_type_weight", "weight_value", "coefficient", "coef", "koef", "factor", "mark_weight", "rate")
			if !ok {
				continue
			}
			for _, idKey := range []string{"id", "code", "estimate_type_code", "estimate_type_id", "name", "title"} {
				if k := strings.ToLower(firstNonEmpty(m, idKey)); k != "" {
					out[k] = wt
				}
			}
		}
	}
	return out
}

// extractEstimateWeight extracts the REAL weight reported by dnevnik2.petersburgedu.ru
// from the row itself or a loaded estimate-type dictionary, returning ok=false if omitted.
func extractEstimateWeight(item map[string]any, dict map[string]float64) (float64, bool) {
	if wt, ok := extractWeightFromMap(item, "estimate_weight", "estimate_type_weight", "weight", "weight_value", "coefficient", "coef", "koef", "factor", "mark_weight", "rate"); ok {
		return wt, true
	}
	for _, subKey := range []string{"estimate_type", "type"} {
		if et := asMap(item[subKey]); et != nil {
			if wt, ok := extractWeightFromMap(et, "weight", "weight_value", "coefficient", "coef", "koef", "factor", "rate"); ok {
				return wt, true
			}
		}
	}
	if len(dict) > 0 {
		for _, refKey := range []string{"estimate_type_code", "estimate_type_id", "type_id", "type_code", "estimate_type_name", "type_name"} {
			if k := strings.ToLower(firstNonEmpty(item, refKey)); k != "" {
				if wt, ok := dict[k]; ok {
					return wt, true
				}
			}
		}
	}
	return 0, false
}

// cleanGradeToken strips trailing decorators (*, •, ^, +/-) and parenthetical notes (e.g. "5 (у)" -> "5").
func cleanGradeToken(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.IndexByte(s, '('); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.ReplaceAll(s, ",", ".")
	s = strings.TrimRight(s, "*•^+-! ")
	return strings.TrimSpace(s)
}

// classifySPBEstimateMultiple handles regular marks, decorated marks ("5•", "4 (у)"),
// AND slash-separated double grades ("5/4" -> [500, 400]), while strictly separating
// attendance marks (Н, Б, У, О) and remarks.
func classifySPBEstimateMultiple(rawVal, typeName, typeCode string) (kind string, values100 []int, attKind string) {
	v := strings.TrimSpace(rawVal)
	upper := strings.ToUpper(v)
	tn := strings.ToLower(strings.TrimSpace(typeName))
	tc := strings.ToLower(strings.TrimSpace(typeCode))

	// Check remark classification FIRST so remarks with value "-", "—", "0", "!", or empty value
	// are NEVER swallowed by the generic non-numeric skip switch below.
	if upper == "!" || upper == "ЗАМ" || upper == "ЗАМ." || upper == "ЗАМЕЧАНИЕ" || upper == "REMARK" ||
		strings.Contains(tn, "замечан") || strings.Contains(tc, "remark") ||
		strings.Contains(tn, "поведен") || strings.Contains(tc, "behavior") || strings.Contains(tc, "behaviour") {
		return "remark", nil, ""
	}

	switch upper {
	case "Н", "N", "ОТ", "ПР":
		return "attendance", nil, domain.AttendAbsent
	case "Б", "B", "БОЛ":
		return "attendance", nil, domain.AttendSick
	case "У", "U", "УП", "УВ":
		return "attendance", nil, domain.AttendExcused
	case "О", "ОП", "L", "O":
		return "attendance", nil, domain.AttendLate
	case "З", "ЗАЧ", "ЗАЧЕТ", "ЗАЧЁТ", "НЗ", "НЕЗАЧ", "НЕЗАЧЕТ", "НЕЗАЧЁТ", "ОСВ", "Н/А", "НА", "0", "-", "—":
		return "skip", nil, ""
	}

	if strings.Contains(tn, "посещаем") || strings.Contains(tn, "пропуск") ||
		strings.Contains(tc, "absence") || strings.Contains(tc, "attendance") {
		if strings.Contains(upper, "Б") {
			return "attendance", nil, domain.AttendSick
		}
		if strings.Contains(upper, "У") {
			return "attendance", nil, domain.AttendExcused
		}
		if strings.Contains(upper, "О") {
			return "attendance", nil, domain.AttendLate
		}
		return "attendance", nil, domain.AttendAbsent
	}

	// Support double grades such as "5/4" or "4 / 5".
	parts := strings.Split(v, "/")
	for _, part := range parts {
		cleanNum := cleanGradeToken(part)
		if cleanNum == "" {
			continue
		}
		f, err := strconv.ParseFloat(cleanNum, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			continue
		}
		if f >= 1 && f <= 100 {
			values100 = append(values100, int(math.Round(f*100)))
		}
	}
	if len(values100) > 0 {
		return "grade", values100, ""
	}
	return "skip", nil, ""
}

// containsStandaloneWord reports whether word appears as a standalone token in s
// (Unicode-safe for Cyrillic, preventing "тест" from matching "аттестация").
func containsStandaloneWord(s, word string) bool {
	tokens := strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= 'а' && r <= 'я') && r != 'ё' && !(r >= '0' && r <= '9')
	})
	for _, tok := range tokens {
		if tok == word || strings.HasPrefix(tok, word+"ов") || strings.HasPrefix(tok, word+"а") {
			return true
		}
	}
	return false
}

// mapSPBCategoryAndWeight maps dnevnik2 estimate_type_name / estimate_type_code into category and
// standard school weight (used only when the portal omits an explicit numeric weight field; HW is always 1.0).
func mapSPBCategoryAndWeight(typeName, typeCode string) (category string, weight float64) {
	combined := strings.ToLower(strings.TrimSpace(typeName + " " + typeCode))
	switch {
	case strings.Contains(combined, "экзамен") || strings.Contains(combined, "проект") || containsStandaloneWord(combined, "exam"):
		return domain.GradeCatExam, 3.0
	case strings.Contains(combined, "контрольн") || strings.Contains(combined, "к/р") || containsStandaloneWord(combined, "control"):
		return domain.GradeCatTest, 2.0
	case strings.Contains(combined, "самостоятельн") || strings.Contains(combined, "проверочн") ||
		strings.Contains(combined, "диктант") || strings.Contains(combined, "изложен") ||
		strings.Contains(combined, "сочинен") || strings.Contains(combined, "лабораторн") ||
		strings.Contains(combined, "практическ") ||
		containsStandaloneWord(combined, "тест") || containsStandaloneWord(combined, "test") ||
		containsStandaloneWord(combined, "quiz") || containsStandaloneWord(combined, "lab"):
		return domain.GradeCatQuiz, 1.5
	case strings.Contains(combined, "домашн") || strings.Contains(combined, "д/з") ||
		strings.Contains(combined, "homework") || containsStandaloneWord(combined, "hw"):
		return domain.GradeCatHW, 1.0
	case strings.Contains(combined, "урок") || strings.Contains(combined, "ответ") ||
		strings.Contains(combined, "устн") || strings.Contains(combined, "доск") ||
		strings.Contains(combined, "классн") || strings.Contains(combined, "classwork"):
		return domain.GradeCatClasswork, 1.0
	default:
		return domain.GradeCatClasswork, 1.0
	}
}

func extractRawEstimateValue(item map[string]any) string {
	for _, k := range []string{"estimate_value_name", "estimate_value", "estimate_value_code", "value", "mark", "grade"} {
		val := item[k]
		if m := asMap(val); m != nil {
			if s := firstNonEmpty(m, "name", "value", "code", "short_name"); s != "" {
				return s
			}
		} else if s := asString(val); s != "" {
			return s
		}
	}
	return ""
}

func parseSPBPeriodsPayload(raw jsontext.Value) []ExternalPeriod {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil
	}
	data := root
	if d := asMap(root["data"]); d != nil {
		data = d
	}
	var perList []any
	for _, src := range []map[string]any{data, root} {
		for _, k := range []string{"periods", "study_periods", "academic_periods", "items"} {
			if arr := asSlice(src[k]); len(arr) > 0 {
				if k == "items" {
					// Confirm items actually look like periods (have date_from/start_date).
					if m := asMap(arr[0]); m == nil || firstNonEmpty(m, "date_from", "start_date", "begin_date") == "" {
						continue
					}
				}
				perList = arr
				break
			}
		}
		if len(perList) > 0 {
			break
		}
	}
	var out []ExternalPeriod
	for idx, perAny := range perList {
		pm := asMap(perAny)
		if pm == nil {
			continue
		}
		pIdx := parseInt(pm["number"])
		if pIdx == 0 {
			pIdx = parseInt(pm["index"])
		}
		name := firstNonEmpty(pm, "name", "title", "period_name")
		if pIdx == 0 {
			pIdx = inferPeriodIndexFromName(name)
		}
		if pIdx == 0 {
			pIdx = idx + 1
		}
		start := normalizeSPBDate(firstNonEmpty(pm, "date_from", "start_date", "begin_date"))
		end := normalizeSPBDate(firstNonEmpty(pm, "date_to", "end_date", "finish_date"))
		if pIdx >= 1 && pIdx <= 4 && start != "" && end != "" {
			out = append(out, ExternalPeriod{
				ExternalID: firstNonEmpty(pm, "id", "period_id"),
				Index:      pIdx,
				Name:       name,
				StartDate:  start,
				EndDate:    end,
			})
		}
	}
	return out
}

func parseSPBEstimateTablePage(raw jsontext.Value, page int, fallbackNow time.Time, typeWeights ...map[string]float64) (parsedEstimateTable, bool, int, error) {
	var out parsedEstimateTable
	root, err := decodeJSONMap(raw)
	if err != nil {
		return out, false, 0, fmt.Errorf("parse spb estimate table: %w", err)
	}
	items, hasMore := extractItemsAndMore(root)

	data := root
	if d := asMap(root["data"]); d != nil {
		data = d
	}
	// Merge inline estimate type weights if present on payload + any pre-fetched dictionary.
	mergedWeights := map[string]float64{}
	for _, dict := range typeWeights {
		for k, v := range dict {
			mergedWeights[k] = v
		}
	}
	for k, v := range parseSPBEstimateTypeWeights(root) {
		mergedWeights[k] = v
	}

	out.Periods = append(out.Periods, parseSPBPeriodsPayload(raw)...)

	// Extract optional dedicated final/result arrays if returned alongside items.
	for _, finalKey := range []string{"final_estimates", "period_results", "results", "totals"} {
		for fi, fAny := range asSlice(data[finalKey]) {
			fm := asMap(fAny)
			if fm == nil {
				continue
			}
			rawVal := extractRawEstimateValue(fm)
			if rawVal == "" {
				continue
			}
			subID := firstNonEmpty(fm, "subject_id")
			subName := firstNonEmpty(fm, "subject_name", "subject")
			pIdx := parseInt(fm["period_number"])
			if pIdx == 0 {
				pIdx = parseInt(fm["period"])
			}
			if pIdx == 0 {
				pIdx = inferPeriodIndexFromName(firstNonEmpty(fm, "period_name", "estimate_type_name", "type_name"))
			}
			fKind, ok := inferFinalGradeKind(firstNonEmpty(fm, "estimate_type_name", "type_name", "kind"), firstNonEmpty(fm, "estimate_type_code", "type_code"))
			if !ok {
				if pIdx > 0 {
					fKind = domain.FinalKindPeriod
				} else {
					fKind = domain.FinalKindYear
				}
			}
			_, vals100, _ := classifySPBEstimateMultiple(rawVal, "", "")
			v100 := 0
			if len(vals100) > 0 {
				v100 = vals100[0]
			}
			fid := firstNonEmpty(fm, "id", "estimate_id")
			if fid == "" {
				fid = fmt.Sprintf("fg-%s-%s-%d-%d", subID, fKind, pIdx, fi)
			}
			out.FinalGrades = append(out.FinalGrades, ExternalFinalGrade{
				ExternalID:  fid,
				SubjectID:   subID,
				SubjectName: subName,
				Kind:        fKind,
				PeriodIndex: pIdx,
				Value100:    v100,
				RawValue:    rawVal,
				Comment:     firstNonEmpty(fm, "estimate_type_name", "type_name", "period_name"),
			})
		}
	}

	processEntry := func(item map[string]any, subID, subName, teacher, fallbackDate string, rowKey string) {
		extID := firstNonEmpty(item, "id", "estimate_id", "uuid")
		rawVal := extractRawEstimateValue(item)
		typeName := firstNonEmpty(item, "estimate_type_name", "type_name")
		typeCode := firstNonEmpty(item, "estimate_type_code", "type_code")
		comment := firstNonEmpty(item, "estimate_comment", "comment", "comment_text", "estimate_remark", "remark_comment", "teacher_comment", "note", "text", "description", "reason", "message")
		dateStr := normalizeSPBDate(firstNonEmpty(item, "date", "lesson_date", "estimate_date", "datetime_from", "created_at", "updated_at"))
		if dateStr == "" {
			dateStr = fallbackDate
		}
		if dateStr == "" && !fallbackNow.IsZero() {
			dateStr = fallbackNow.Format("2006-01-02")
		}
		periodIdx := parseInt(item["period_number"])
		if periodIdx == 0 {
			periodIdx = parseInt(item["period"])
		}
		if periodIdx == 0 {
			periodIdx = inferPeriodIndexFromName(firstNonEmpty(item, "period_name", "estimate_type_name", "type_name"))
		}
		topic := firstNonEmpty(item, "topic", "lesson_topic", "content_name", "theme")
		if lMap := asMap(item["lesson"]); lMap != nil && topic == "" {
			topic = firstNonEmpty(lMap, "topic", "content_name", "theme", "name")
		}
		lessonID := firstNonEmpty(item, "lesson_id")

		// Strictly separate final/attestation grades (quarter/semester/trimester/year/final)
		// from current weighted lesson grades so they NEVER distort the average!
		finalKind, isFinal := inferFinalGradeKind(typeName, typeCode)
		if !isFinal && (parseBoolField(item["is_final"]) || parseBoolField(item["is_total"]) ||
			parseBoolField(item["is_summary"]) || parseBoolField(item["is_period"]) ||
			parseBoolField(item["period_estimate"]) || parseBoolField(item["final_estimate"])) {
			isFinal = true
			if periodIdx > 0 {
				finalKind = domain.FinalKindPeriod
			} else {
				finalKind = domain.FinalKindFinal
			}
		}
		if isFinal && rawVal != "" {
			_, vals100, _ := classifySPBEstimateMultiple(rawVal, "", "")
			val100 := 0
			if len(vals100) > 0 {
				val100 = vals100[0]
			}
			fid := extID
			if fid == "" {
				fid = fmt.Sprintf("fg-%s-%s-%d-%s", subID, finalKind, periodIdx, rowKey)
			}
			out.FinalGrades = append(out.FinalGrades, ExternalFinalGrade{
				ExternalID:  fid,
				SubjectID:   subID,
				SubjectName: subName,
				Kind:        finalKind,
				PeriodIndex: periodIdx,
				Value100:    val100,
				RawValue:    rawVal,
				Comment:     typeName,
			})
			return
		}

		kind, vals100, attKind := classifySPBEstimateMultiple(rawVal, typeName, typeCode)
		isRemarkFlag := parseBoolField(item["is_remark"]) || parseBoolField(item["is_warning"])
		if isRemarkFlag && kind != "grade" {
			kind = "remark"
		}
		// If portal sends a row with NO numeric grade and NO attendance mark, but carries a
		// teacher comment (not a pass/exempt code like "З", "ЗАЧ", "ОСВ", "Н/А"), treat it as a remark!
		if kind == "skip" && comment != "" {
			up := strings.ToUpper(strings.TrimSpace(rawVal))
			if up == "" || up == "-" || up == "—" || up == "!" || up == "?" {
				kind = "remark"
			}
		}
		switch kind {
		case "grade":
			cat, catWeight := mapSPBCategoryAndWeight(typeName, typeCode)
			wt, hasExplicit := extractEstimateWeight(item, mergedWeights)
			if !hasExplicit {
				wt = catWeight
			}
			fullComment := strings.TrimSpace(comment)
			if fullComment == "" && typeName != "" {
				fullComment = typeName
			}
			for vi, val100 := range vals100 {
				gid := extID
				if gid == "" {
					gid = fmt.Sprintf("g-%s-%s-%s-%d-%s", subID, dateStr, lessonID, val100, rowKey)
				}
				if len(vals100) > 1 {
					gid = fmt.Sprintf("%s-p%d", gid, vi)
				}
				out.Grades = append(out.Grades, ExternalGrade{
					ExternalID:  gid,
					SubjectID:   subID,
					SubjectName: subName,
					Value100:    val100,
					RawValue:    rawVal,
					Weight:      wt,
					Category:    cat,
					TypeName:    typeName,
					Comment:     fullComment,
					Date:        dateStr,
					PeriodIndex: periodIdx,
					LessonExtID: lessonID,
				})
			}
		case "attendance":
			if extID == "" {
				extID = fmt.Sprintf("a-%s-%s-%s-%s", subID, dateStr, attKind, rowKey)
			}
			out.Attendance = append(out.Attendance, ExternalAttendance{
				ExternalID:  extID,
				SubjectID:   subID,
				SubjectName: subName,
				Kind:        attKind,
				RawCode:     rawVal,
				Date:        dateStr,
				Lessons:     1,
				Reason:      comment,
				PeriodIndex: periodIdx,
			})
		case "remark":
			remText := strings.TrimSpace(comment)
			if remText == "" {
				remText = firstNonEmpty(item, "remark", "remark_text", "teacher_remark")
			}
			if remText == "" && rawVal != "!" && rawVal != "-" && rawVal != "—" && rawVal != "0" {
				remText = strings.TrimSpace(rawVal)
			}
			if remText == "" && typeName != "" {
				remText = strings.TrimSpace(typeName)
			}
			if remText != "" {
				rid := extID
				if rid == "" {
					rid = fmt.Sprintf("r-%s-%s-%s", subID, dateStr, rowKey)
				}
				out.Remarks = append(out.Remarks, ExternalRemark{
					ExternalID:  rid,
					SubjectID:   subID,
					SubjectName: subName,
					Text:        remText,
					Topic:       topic,
					Date:        dateStr,
					PeriodIndex: periodIdx,
				})
			}
		}

		// Extract explicit remark text fields attached to a grade/attendance row (skip if already consumed by case "remark").
		if kind != "remark" {
			if remText := firstNonEmpty(item, "remark", "remark_text", "teacher_remark"); remText != "" {
				rid := extID
				if rid == "" {
					rid = rowKey
				}
				out.Remarks = append(out.Remarks, ExternalRemark{
					ExternalID:  "rem-" + rid,
					SubjectID:   subID,
					SubjectName: subName,
					Text:        remText,
					Topic:       topic,
					Date:        dateStr,
					PeriodIndex: periodIdx,
				})
			}
		}
		// Extract nested remarks array attached to a row.
		for ri, rAny := range asSlice(item["remarks"]) {
			var rText, rExtID, rTopic string
			switch rv := rAny.(type) {
			case string:
				rText = strings.TrimSpace(rv)
			case map[string]any:
				rText = firstNonEmpty(rv, "text", "comment", "remark", "remark_text", "description", "message")
				rExtID = firstNonEmpty(rv, "id", "remark_id", "uuid")
				rTopic = firstNonEmpty(rv, "topic", "lesson_topic", "content_name")
			}
			if rText == "" {
				continue
			}
			if rExtID == "" {
				rExtID = fmt.Sprintf("rems-%s-%s-%d", subID, rowKey, ri)
			}
			if rTopic == "" {
				rTopic = topic
			}
			out.Remarks = append(out.Remarks, ExternalRemark{
				ExternalID:  rExtID,
				SubjectID:   subID,
				SubjectName: subName,
				Text:        rText,
				Topic:       rTopic,
				Date:        dateStr,
				PeriodIndex: periodIdx,
			})
		}
		_ = teacher
	}

	for idx, itemAny := range items {
		item := asMap(itemAny)
		if item == nil {
			continue
		}
		subID := firstNonEmpty(item, "subject_id")
		subName := firstNonEmpty(item, "subject_name", "subject")
		if subMap := asMap(item["subject"]); subMap != nil {
			if subID == "" {
				subID = firstNonEmpty(subMap, "id")
			}
			if subName == "" {
				subName = firstNonEmpty(subMap, "name", "short_name")
			}
		}
		teacher := firstNonEmpty(item, "teacher_name", "teacher")
		if subName != "" {
			out.Subjects = append(out.Subjects, ExternalSubject{
				ExternalID: subID,
				Name:       subName,
				Teacher:    teacher,
			})
		}
		rowDate := normalizeSPBDate(firstNonEmpty(item, "date", "lesson_date", "estimate_date", "datetime_from", "created_at"))

		// Handle nested arrays ("estimates" or "marks") if the portal groups multiple grades under one row.
		nested := asSlice(item["estimates"])
		if len(nested) == 0 {
			nested = asSlice(item["marks"])
		}
		if len(nested) > 0 {
			for ni, nAny := range nested {
				if nm := asMap(nAny); nm != nil {
					processEntry(nm, subID, subName, teacher, rowDate, fmt.Sprintf("p%d-i%d-n%d", page, idx, ni))
				}
			}
			continue
		}
		processEntry(item, subID, subName, teacher, rowDate, fmt.Sprintf("p%d-i%d", page, idx))
	}
	return out, hasMore, len(items), nil
}

func parseSPBLessons(raw jsontext.Value) ([]ExternalLesson, []ExternalHomework, []ExternalSubject, []ExternalRemark, bool, error) {
	root, err := decodeJSONMap(raw)
	if err != nil {
		return nil, nil, nil, nil, false, fmt.Errorf("parse spb lessons: %w", err)
	}
	items, hasMore := extractItemsAndMore(root)

	var (
		lessons  []ExternalLesson
		hws      []ExternalHomework
		subjects []ExternalSubject
		remarks  []ExternalRemark
	)

	for _, itemAny := range items {
		item := asMap(itemAny)
		if item == nil {
			continue
		}
		lessonID := firstNonEmpty(item, "id", "lesson_id")
		subID := firstNonEmpty(item, "subject_id")
		subName := firstNonEmpty(item, "subject_name", "subject")
		if subMap := asMap(item["subject"]); subMap != nil {
			if subID == "" {
				subID = firstNonEmpty(subMap, "id")
			}
			if subName == "" {
				subName = firstNonEmpty(subMap, "name", "short_name")
			}
		}
		teacher := firstNonEmpty(item, "teacher_name", "teacher")
		if tMap := asMap(item["teacher"]); tMap != nil && teacher == "" {
			teacher = formatFullName(tMap)
		}
		if subName != "" {
			subjects = append(subjects, ExternalSubject{
				ExternalID: subID,
				Name:       subName,
				Teacher:    teacher,
			})
		}

		dtFrom := firstNonEmpty(item, "datetime_from", "date_from", "start_time", "date")
		dtTo := firstNonEmpty(item, "datetime_to", "date_to", "end_time")
		dateStr := normalizeSPBDate(dtFrom)
		if dateStr == "" {
			dateStr = normalizeSPBDate(firstNonEmpty(item, "date", "lesson_date"))
		}
		startTime := normalizeSPBTime(dtFrom)
		endTime := normalizeSPBTime(dtTo)
		lessonNum := parseInt(item["number"])
		if lessonNum == 0 {
			lessonNum = parseInt(item["lesson_number"])
		}
		room := firstNonEmpty(item, "room_name", "room", "cabinet")
		if rMap := asMap(item["room"]); rMap != nil && room == "" {
			room = firstNonEmpty(rMap, "name", "number")
		}
		topic := firstNonEmpty(item, "content_name", "topic", "theme")
		canceled := strings.EqualFold(asString(item["canceled"]), "true") ||
			strings.EqualFold(asString(item["is_canceled"]), "true") ||
			strings.EqualFold(asString(item["status"]), "canceled")

		if dateStr != "" && subName != "" {
			if lessonID == "" {
				lessonID = fmt.Sprintf("l-%s-%s-%s", dateStr, startTime, subID)
			}
			lessons = append(lessons, ExternalLesson{
				ExternalID:   lessonID,
				Date:         dateStr,
				LessonNumber: lessonNum,
				StartTime:    startTime,
				EndTime:      endTime,
				SubjectID:    subID,
				SubjectName:  subName,
				Teacher:      teacher,
				Room:         room,
				Topic:        topic,
				Canceled:     canceled,
			})
		}

		// Extract attached lesson remarks / teacher comments (strictly isolated from grades).
		if remText := firstNonEmpty(item, "remark", "remark_text", "teacher_comment", "lesson_comment", "comment"); remText != "" && subName != "" {
			remarks = append(remarks, ExternalRemark{
				ExternalID:  "lrem-" + lessonID,
				SubjectID:   subID,
				SubjectName: subName,
				Text:        remText,
				Topic:       topic,
				Date:        dateStr,
			})
		}
		for ri, rAny := range asSlice(item["remarks"]) {
			var rText, rID string
			switch rv := rAny.(type) {
			case string:
				rText = strings.TrimSpace(rv)
			case map[string]any:
				rText = firstNonEmpty(rv, "text", "comment", "remark", "remark_text", "description", "message")
				rID = firstNonEmpty(rv, "id", "remark_id", "uuid")
			}
			if rText == "" || subName == "" {
				continue
			}
			if rID == "" {
				rID = fmt.Sprintf("lrems-%s-%d", lessonID, ri)
			}
			remarks = append(remarks, ExternalRemark{
				ExternalID:  rID,
				SubjectID:   subID,
				SubjectName: subName,
				Text:        rText,
				Topic:       topic,
				Date:        dateStr,
			})
		}

		// Extract attached homework tasks (array "tasks" or string "homework"/"task").
		tasks := asSlice(item["tasks"])
		for ti, tAny := range tasks {
			tm := asMap(tAny)
			if tm == nil {
				continue
			}
			taskText := firstNonEmpty(tm, "task_name", "task", "name", "description")
			if taskText == "" {
				continue
			}
			hwID := firstNonEmpty(tm, "id", "task_id")
			if hwID == "" {
				hwID = fmt.Sprintf("hw-%s-%d", lessonID, ti)
			}
			due := normalizeSPBDate(firstNonEmpty(tm, "date_to", "due_date", "deadline"))
			if due == "" {
				due = dateStr
			}
			link := firstNonEmpty(tm, "link", "url", "material_url")
			if files := asSlice(tm["files"]); len(files) > 0 && link == "" {
				if fm := asMap(files[0]); fm != nil {
					link = firstNonEmpty(fm, "url", "link")
				}
			}
			hws = append(hws, ExternalHomework{
				ExternalID:  hwID,
				SubjectID:   subID,
				SubjectName: subName,
				Task:        taskText,
				DueDate:     due,
				Link:        link,
				LessonExtID: lessonID,
			})
		}
		if len(tasks) == 0 {
			if hwText := firstNonEmpty(item, "homework", "task_name", "task"); hwText != "" {
				hws = append(hws, ExternalHomework{
					ExternalID:  "hw-" + lessonID,
					SubjectID:   subID,
					SubjectName: subName,
					Task:        hwText,
					DueDate:     dateStr,
					LessonExtID: lessonID,
				})
			}
		}
	}

	return lessons, hws, subjects, remarks, hasMore, nil
}
