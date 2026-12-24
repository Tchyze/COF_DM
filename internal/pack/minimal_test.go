package pack

import (
	"slices"
	"testing"
)

// Le pack embarqué passe le même validateur que les autres, et décrit tout ce qu'il faut à un combat.
func TestMinimal(t *testing.T) {
	p, err := Lire(minimalJSON)
	if err != nil {
		t.Fatal(err)
	}
	if p.Combat == nil || p.Combat.Test == nil || len(p.Attaques) == 0 || len(p.Combat.Etats) > 0 || len(p.Combat.Budget) > 0 {
		t.Fatalf("combat : %+v", p.Combat)
	}
	for _, j := range p.Jets { // sans pack : ni critique, ni échec naturel, ni dépense
		if len(j.Paliers) != 2 || len(j.Depenses) > 0 {
			t.Errorf("jet %s : %+v", j.Cle, j)
		}
	}
	if Minimal() != Minimal() {
		t.Error("lu plusieurs fois")
	}
}

func TestRessourcesCombat(t *testing.T) {
	p := lu(t)
	if l := p.RessourcesCombat(); !slices.Equal(l, []string{"veine", "sang_froid"}) {
		t.Errorf("déclarées : %v", l)
	}
	p.Combat.Ressources = nil
	if l := p.RessourcesCombat(); !slices.Equal(l, []string{"sang_froid", "veine"}) {
		t.Errorf("toutes, sauf la vie : %v", l)
	}
	// une liste vide ne veut pas dire « toutes », même après un aller-retour
	q, err := Lire(modifier(t, "combat", map[string]any{"ressources": []any{}, "reserves": []any{map[string]any{"cle": "presages", "nom": "P", "max": 1}}, "etats": []any{map[string]any{"cle": "sonne", "nom": "Sonné"}}}))
	if err != nil {
		t.Fatal(err)
	}
	data, err := q.Exporter()
	if err != nil {
		t.Fatal(err)
	}
	if q, err = Lire(data); err != nil || q.Combat.Ressources == nil || len(q.RessourcesCombat()) != 0 {
		t.Errorf("aucune : %v %v", q.Combat.Ressources, err)
	}
}
