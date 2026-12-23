package pack

import "testing"

// La cible de bonus « crit » (le « critique sur » d'une feuille) est connue du pack, sans clé.
func TestCibleCrit(t *testing.T) {
	p := lu(t)
	p.Parcours.Elements[0].Rangs[0].Bonus = []Bonus{{Cible: "crit", Valeur: "-1"}}
	if _, err := p.Compiler(); err != nil {
		t.Fatalf("cible « crit » refusée : %v", err)
	}
	p = lu(t)
	p.Parcours.Elements[0].Rangs[0].Bonus = []Bonus{{Cible: "crit.x", Valeur: "-1"}}
	if _, err := p.Compiler(); err == nil {
		t.Fatal("« crit.x » accepté")
	}
}
