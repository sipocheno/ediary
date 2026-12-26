package themes

import (
	_ "embed"
	"encoding/json/v2"
	"slices"
	"strings"
)

//go:embed themes.json
var catalogJSON []byte

// Def defines one built-in visual theme shared between Web UI and TUI.
type Def struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	IsDark bool              `json:"isDark"`
	Vars   map[string]string `json:"vars"`
}

var parsedCatalog []Def

func init() {
	_ = json.Unmarshal(catalogJSON, &parsedCatalog)
}

// All returns a copy of all 18 declarative built-in themes.
func All() []Def {
	return slices.Clone(parsedCatalog)
}

// IDs returns "auto" followed by every built-in theme ID in display order.
func IDs() []string {
	out := make([]string, 0, len(parsedCatalog)+1)
	out = append(out, "auto")
	for _, t := range parsedCatalog {
		out = append(out, t.ID)
	}
	return out
}

// Lookup finds a theme definition by ID (case-insensitive).
func Lookup(id string) (Def, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, t := range parsedCatalog {
		if strings.ToLower(t.ID) == id {
			return t, true
		}
	}
	return Def{}, false
}
