package i18n

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"path"
)

//go:embed locales/en/*.json locales/ru/*.json
var embeddedLocales embed.FS

var localeModules = [...]string{
	"core.json",
	"academic.json",
	"planning.json",
	"overlays.json",
	"bot.json",
}

var (
	catalogEN = mustLoadEmbeddedCatalog(LangEN)
	catalogRU = mustLoadEmbeddedCatalog(LangRU)
)

func loadEmbeddedCatalog(lang string) (Catalog, error) {
	var cat Catalog
	for _, mod := range localeModules {
		p := path.Join("locales", lang, mod)
		raw, err := embeddedLocales.ReadFile(p)
		if err != nil {
			return Catalog{}, fmt.Errorf("read locale file %s: %w", p, err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cat); err != nil {
			return Catalog{}, fmt.Errorf("decode locale file %s: %w", p, err)
		}
	}
	return cat, nil
}

func mustLoadEmbeddedCatalog(lang string) Catalog {
	cat, err := loadEmbeddedCatalog(lang)
	if err != nil {
		panic(fmt.Sprintf("ediary i18n: %v", err))
	}
	return cat
}
