package combat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Ce que multiplie un critique : tout, les dés seuls, ou des dés à leur maximum.
func TestDegatsMultiplies(t *testing.T) {
	ancien := De
	defer func() { De = ancien }()
	De = func(int) int { return 2 }
	for _, x := range []struct {
		sur          string
		mult, attend int
	}{{"total", 1, 7}, {"total", 2, 14}, {"des", 2, 11}, {"max", 2, 27}, {"max", 1, 15}} {
		if j, err := lancerDm(nil, "2d6+3", dosage{facteur: x.mult, sur: x.sur}, De); err != nil || j.Total != x.attend {
			t.Errorf("%s × %d : %+v, attendu %d", x.sur, x.mult, j, x.attend)
		}
	}
}

// Plusieurs dés gardés, ou pas de seuil : le palier décide. Un type d'attaque sans jet est refusé seul,
// avec un message clair ; une valeur ou une ressource que les règles ne lisent pas aussi.
func TestAttaquesNonGerees(t *testing.T) {
	rg := reglesDuPack(func(p *pack.Pack) {
		p.Jets = append(p.Jets, pack.Jet{Cle: "poignee", Des: []pack.De{{Nombre: "3", Faces: "6"}}, Seuil: "defense"},
			pack.Jet{Cle: "sans_seuil", Des: []pack.De{{Nombre: "1", Faces: "20"}}, Paliers: []pack.Palier{{Cle: "net", Nom: "Net", Si: "nat >= 10", Reussite: true, Rang: 1}, {Cle: "rien", Si: "true"}}})
		p.Attaques = append(p.Attaques, pack.Attaque{Cle: "poignee", Nom: "Poignée", Jet: "poignee", Contre: "cible.v.defense"},
			pack.Attaque{Cle: "libre", Nom: "Libre", Jet: "sans_seuil"}, pack.Attaque{Cle: "rien", Nom: "Rien"})
	})
	a := depuis(F{Nom: "A", Init: 2, Defense: 5, Pv: 9, Attaques: []fiches.Attaque{{Nom: "Coup", Type: "contact"}, {Nom: "P", Type: "poignee"},
		{Nom: "L", Type: "libre"}, {Nom: "R", Type: "rien"}, {Nom: "I", Type: "inconnue"}}}, "pj", "", "")
	b := depuis(F{Nom: "B", Init: 1, Defense: 5, Pv: 9}, "ennemi", "", "")
	st := Nouveau("Essai", []*Combattant{a, b}, rg)
	coup := func(i int) error {
		return st.Appliquer(Action{Type: "attaque", Att: a.ID, Cible: b.ID, Attaque: i, Mode: "manuel", Nat: ptr(10), Act: "G"})
	}
	if err := coup(0); err != nil {
		t.Fatal(err)
	}
	if n := rg.NonGerees(); len(n) != 1 || !strings.HasPrefix(n[0], "Rien") {
		t.Errorf("attaques refusées : %v", n)
	}
	if err := coup(1); err == nil || !strings.Contains(err.Error(), "3 dés gardés") {
		t.Errorf("trois dés attendus : %v", err)
	}
	dm := "4"
	if err := st.Appliquer(Action{Type: "attaque", Att: a.ID, Cible: b.ID, Attaque: 1, Mode: "manuel", Des: []int{3, 4, 5}, Act: "G", Dm: &dm}); err != nil {
		t.Fatal(err)
	}
	if r := st.Resultat; r.Verdict != "hit" || r.Total != 12 || r.CalcAffiche != "[3, 4, 5] 12 = 12 vs Défense 5" {
		t.Errorf("poignée : %s %+v", r.CalcAffiche, r)
	}
	if err := coup(2); err != nil {
		t.Fatal(err)
	}
	if r := st.Resultat; r.Verdict != "hit" || r.Palier != "Net" || r.CalcAffiche != "10 = 10" {
		t.Errorf("sans seuil : %s %+v", r.CalcAffiche, r)
	}
	for i, m := range map[int]string{3: "quel jet lancer", 4: "type d'attaque"} {
		if err := coup(i); err == nil || !strings.Contains(err.Error(), m) {
			t.Errorf("attaque %d : %v", i, err)
		}
	}
	for _, champs := range []string{`{"v.ruse":3}`, `{"or":{"actuel":1}}`} {
		cle := map[bool]string{true: "valeurs", false: "ressources"}[strings.Contains(champs, "v.")]
		if err := st.Appliquer(Action{Type: "modifier", ID: a.ID, Champs: map[string]json.RawMessage{cle: json.RawMessage(champs)}}); err == nil {
			t.Errorf("%s accepté", champs)
		}
	}
}

// Un état peut régler un jet autrement que par la taille du dé : un modificateur, une variante.
func TestEtatSurUnJet(t *testing.T) {
	rg := reglesDuPack(func(p *pack.Pack) {
		p.Combat.Etats = append(p.Combat.Etats, pack.Etat{Cle: "inspire", Nom: "Inspiré",
			Jets: map[string]pack.EtatJet{"test": {Modificateur: "2 + mod.cha", Variante: "superieure"}}})
	})
	a := depuis(F{Nom: "A", Init: 2, Defense: 5, Pv: 9, Carac: map[string]int{"for": 1, "cha": 3}}, "pj", "", "")
	st := Nouveau("Essai", []*Combattant{a}, rg)
	if err := st.Appliquer(Action{Type: "etat", ID: a.ID, Etat: "Inspiré"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Appliquer(Action{Type: "test", ID: a.ID, Carac: "for", Difficulte: 10}); err != nil {
		t.Fatal(err)
	}
	if j := st.Test.Jet; len(j.Des) != 2 || j.Total != max(j.Des[0], j.Des[1])+1+5 {
		t.Fatalf("test : %+v", j)
	}
}

// Vue : ce que les écrans montrent vient du pack ; sans pack, du pack minimal, qui le dit.
func TestVue(t *testing.T) {
	sans, _ := NouvellesRegles(nil)
	if v := sans.Vue(); v.Regles || v.De != 20 || len(v.Attaques) != 3 || len(v.Caracs) != 0 || len(v.NonGerees) != 0 || v.Initiative == "" {
		t.Fatalf("sans pack : %+v", v)
	}
	v := reglesDuPack(nil).Vue()
	if !v.Regles || v.Vie.Cle == "" || len(v.Etats) == 0 || len(v.Caracs) == 0 || v.Attaques[0].Valeur == "" || len(v.Afficheur) == 0 {
		t.Fatalf("pack : %+v", v)
	}
}
