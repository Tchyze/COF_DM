package pack

import (
	"fmt"
	"strings"
	"testing"
)

func TestMonnaies(t *testing.T) {
	avec := func(monnaies string) (*Pack, error) {
		return Lire([]byte(`{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai","monnaies":` + monnaies + `}`))
	}
	cles := func(p *Pack) string { return strings.Join(ClesMonnaies(p.LesMonnaies()), " ") }
	var nul *Pack
	if x := cles(nul); x != "po pa pc" || x != cles(Minimal()) {
		t.Fatalf("sans pack : %s", x)
	}
	for monnaies, attendu := range map[string]string{
		`[]`:                                   "po pa pc",
		`[{"cle":"bon","nom":"Bon","vaut":1}]`: "bon",
		`[{"cle":"d","nom":"D","vaut":9},{"cle":"c","nom":"C","abrege":" c ","vaut":5},{"cle":"b","nom":"B","vaut":3},{"cle":"a","nom":"A","vaut":1}]`: "d c b a",
	} {
		p, err := avec(monnaies)
		if err != nil || cles(p) != attendu {
			t.Fatalf("%s : %v %v", monnaies, err, p)
		}
		if len(p.Monnaies) == 4 && p.Monnaies[1].Abrege != "c" {
			t.Fatalf("abrégé : %q", p.Monnaies[1].Abrege)
		}
	}
	var trop []string
	for i := range ClesMax + 1 {
		trop = append(trop, fmt.Sprintf(`{"cle":"m%d","nom":"M","vaut":1}`, i))
	}
	long := strings.Repeat("a", nomMax+1)
	for monnaies, chemin := range map[string]string{
		`[{"cle":"Bon","nom":"Bon","vaut":1}]`:                                  "monnaies.0.cle",
		`[{"cle":"bon","nom":"Bon","vaut":1},{"cle":"bon","nom":"B","vaut":2}]`: "monnaies.1.cle",
		`[{"cle":"bon","nom":" ","vaut":1}]`:                                    "monnaies.0.nom",
		`[{"cle":"bon","nom":"Bon","vaut":0}]`:                                  "monnaies.0.vaut",
		`[{"cle":"bon","nom":"Bon","vaut":1.5}]`:                                "monnaies.0.vaut",
		`[{"cle":"bon","nom":"Bon","vaut":1,"abrege":"` + long + `"}]`:          "monnaies.0.abrege",
		`[{"cle":"bon","nom":"Bon","vaut":1,"autre":1}]`:                        "monnaies.0",
		"[" + strings.Join(trop, ",") + "]":                                     "monnaies",
	} {
		if _, err := avec(monnaies); err == nil || !strings.Contains(err.Error(), chemin) {
			t.Errorf("%.80s : %v, attendu %s", monnaies, err, chemin)
		}
	}
}
