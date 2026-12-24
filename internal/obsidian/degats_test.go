package obsidian

import (
	"strings"
	"testing"
)

func TestArmeAvecTypeEtParts(t *testing.T) {
	e := &exporteur{u: Univers{MJ: true}}
	s := e.chiffres(map[string]any{"arme": map[string]any{"type": "melee", "dm": "1d8", "type_degats": "aucun", "parts": []any{map[string]any{"dm": "1d6", "type_degats": "braise"}}}})
	if !strings.Contains(s, "DM 1d8 + 1d6 ") || !strings.Contains(strings.ToLower(s), "braise") || strings.Contains(strings.ToLower(s), "aucun") {
		t.Fatal(s)
	}
}
