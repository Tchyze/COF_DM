package pack

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Un test sans caractéristique associée ne donne ni « carac » ni « mod » ; « liee » les donne si chaque
// compétence a la sienne.
func TestFourniesParTest(t *testing.T) {
	raw, err := os.ReadFile("testdata/brumes.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		avec      string
		orpheline bool // une compétence sans caractéristique
		refuse    bool
	}{{"", false, true}, {"choix", true, false}, {"liee", true, true}, {"liee", false, false}} {
		var p map[string]any
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		for _, x := range p["competences"].([]any) {
			k := x.(map[string]any)
			if k["carac"] = "acuite"; c.orpheline {
				delete(k, "carac")
			}
		}
		p["jets"] = append(p["jets"].([]any), map[string]any{"cle": "essai", "nom": "Essai", "des": []any{map[string]any{"nombre": "1", "faces": "20"}},
			"modificateur": "bonus + mod", "paliers": []any{map[string]any{"cle": "ok", "nom": "Fait", "si": "true", "reussite": true, "rang": 1}}})
		test := map[string]any{"cle": "neuf", "nom": "Neuf", "jet": "essai", "sur": "competences"}
		if c.avec != "" {
			test["avec"] = c.avec
		}
		p["tests"] = append(p["tests"].([]any), test)
		b, _ := json.Marshal(p)
		_, err := Lire(b)
		if refuse := err != nil && strings.Contains(err.Error(), "« mod »") && strings.Contains(err.Error(), "avec"); refuse != c.refuse || !refuse && err != nil {
			t.Errorf("avec %q, orpheline %v : %v", c.avec, c.orpheline, err)
		}
	}
}
