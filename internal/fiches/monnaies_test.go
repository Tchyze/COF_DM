package fiches

import (
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// Une bourse et un pot rangés avant les monnaies du pack se relisent à l'identique.
func TestMonnaiesRangeesRelues(t *testing.T) {
	f, err := RelireFeuille([]byte(`{"bourse":{"po":3,"pa":0,"pc":0}}`), 1, nil)
	if err != nil || !strings.Contains(string(f.Stockage()), `"bourse":{"pa":0,"pc":0,"po":3}`) {
		t.Fatalf("%v %s", err, f.Stockage())
	}
	p, err := NormaliserPot([]byte(`{"campagne":1,"pieces":{"po":2,"pa":0,"pc":5},"historique":[{"id":1,"genre":"entree","pieces":{"po":2,"pa":0,"pc":5}}]}`))
	if err != nil || strings.Count(string(p.JSON()), `"pieces":{"pa":0,"pc":5,"po":2}`) != 2 {
		t.Fatalf("%v %s", err, p.JSON())
	}
	m := pack.Minimal().Monnaies
	if x := TextePieces(Pieces{"pa": 3, "po": 12, "pc": 0}, m); x != "12 po, 3 pa" {
		t.Fatal(x)
	}
	if x := TextePieces(Pieces{"zinc": 2, "po": 1}, []pack.Monnaie{{Cle: "po", Nom: "Écu"}}); x != "1 Écu, 2 zinc" {
		t.Fatal(x)
	}
	for _, faux := range []string{`{"campagne":1,"pieces":{"po":-1}}`, `{"campagne":1,"pieces":{"P O":1}}`, `{"campagne":1,"historique":[{"pieces":{"po":-2}}]}`} {
		if _, err := NormaliserPot([]byte(faux)); err == nil {
			t.Error(faux)
		}
	}
}
