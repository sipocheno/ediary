package i18n

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var fmtVerbRe = regexp.MustCompile(`%[-+#0]*[0-9]*(?:\.[0-9]+)?[vTtbcdoOqxXUeEfFgGsp]`)

func extractFormatVerbs(s string) []string {
	cleaned := strings.ReplaceAll(s, "%%", "")
	return fmtVerbRe.FindAllString(cleaned, -1)
}

func compareCatalogValues(t *testing.T, path string, vEN, vRU reflect.Value) {
	t.Helper()
	if vEN.Kind() != vRU.Kind() {
		t.Fatalf("%s: mismatched kinds %v vs %v", path, vEN.Kind(), vRU.Kind())
	}

	switch vEN.Kind() {
	case reflect.String:
		enStr := vEN.String()
		ruStr := vRU.String()
		if strings.TrimSpace(enStr) == "" {
			t.Errorf("%s: English string is empty", path)
		}
		if strings.TrimSpace(ruStr) == "" {
			t.Errorf("%s: Russian string is empty", path)
		}
		enVerbs := extractFormatVerbs(enStr)
		ruVerbs := extractFormatVerbs(ruStr)
		if !slices.Equal(enVerbs, ruVerbs) {
			t.Errorf("%s: fmt specifier mismatch: EN=%v (%q) vs RU=%v (%q)", path, enVerbs, enStr, ruVerbs, ruStr)
		}

	case reflect.Struct:
		typ := vEN.Type()
		for i := range typ.NumField() {
			field := typ.Field(i)
			if !field.IsExported() {
				continue
			}
			childPath := field.Name
			if path != "" {
				childPath = path + "." + field.Name
			}
			compareCatalogValues(t, childPath, vEN.Field(i), vRU.Field(i))
		}

	case reflect.Array, reflect.Slice:
		if vEN.Len() == 0 {
			t.Errorf("%s: slice/array is empty in EN", path)
		}
		if vEN.Len() != vRU.Len() {
			t.Fatalf("%s: length mismatch EN=%d vs RU=%d", path, vEN.Len(), vRU.Len())
		}
		for i := range vEN.Len() {
			compareCatalogValues(t, fmt.Sprintf("%s[%d]", path, i), vEN.Index(i), vRU.Index(i))
		}
	}
}

func TestEmbeddedLocalesLoadAndCompleteness(t *testing.T) {
	en, err := loadEmbeddedCatalog(LangEN)
	if err != nil {
		t.Fatalf("loadEmbeddedCatalog(en): %v", err)
	}
	ru, err := loadEmbeddedCatalog(LangRU)
	if err != nil {
		t.Fatalf("loadEmbeddedCatalog(ru): %v", err)
	}
	compareCatalogValues(t, "Catalog", reflect.ValueOf(en), reflect.ValueOf(ru))
}

func TestFormattingHelpersAndCustomLocale(t *testing.T) {
	en := Get(LangEN)
	ru := Get(LangRU)

	if NormalizeLang("RU") != LangRU || NormalizeLang("unknown") != LangEN {
		t.Fatalf("NormalizeLang unexpected result")
	}
	if en.FormatDuration(125) != "2h 5m" || ru.FormatDuration(60) != "1ч" {
		t.Fatalf("FormatDuration mismatch: en=%q ru=%q", en.FormatDuration(125), ru.FormatDuration(60))
	}
	if en.FormatSignedDuration(30) != "+30m" || en.FormatSignedDuration(-90) != "-1h 30m" || ru.FormatSignedDuration(0) != "0м" {
		t.Fatalf("FormatSignedDuration mismatch: +30=%q -90=%q 0=%q",
			en.FormatSignedDuration(30), en.FormatSignedDuration(-90), ru.FormatSignedDuration(0))
	}
	if en.FormatDeadline("2026-12-20", 0, true) != "Today" || ru.FormatDeadline("2026-12-20", 1, true) != "Завтра" {
		t.Fatalf("FormatDeadline mismatch")
	}
	if en.FormatCountdown("2026-12-20", 1, true) != "Tomorrow" || ru.FormatCountdown("2026-12-20", 2, true) != "Через 2 дня" {
		t.Fatalf("FormatCountdown mismatch")
	}

	de := en
	de.LangName = "Deutsch (de)"
	de.Nav.TodayWord = "Heute"
	de.Nav.TomorrowWord = "Morgen"
	RegisterCatalog("de", de)
	t.Cleanup(func() {
		customMu.Lock()
		delete(customCatalogs, "de")
		customMu.Unlock()
	})

	if NormalizeLang("DE") != "de" {
		t.Fatalf("expected custom locale 'de' to normalize")
	}
	gotDE := Get("de")
	if gotDE.FormatDeadline("2026-12-20", 0, true) != "Heute" || gotDE.FormatCountdown("2026-12-20", 1, true) != "Morgen" {
		t.Fatalf("custom locale FormatDeadline/Countdown failed: %q / %q",
			gotDE.FormatDeadline("2026-12-20", 0, true),
			gotDE.FormatCountdown("2026-12-20", 1, true))
	}
}
