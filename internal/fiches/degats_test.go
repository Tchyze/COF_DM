package fiches

import (
	"encoding/json"
	"testing"

	"github.com/Tchyze/cof_dm/internal/pack/ancien"
)

// Les DM d'une attaque : les dés de l'arme, la caractéristique que les règles ajoutent à ce type
// d'attaque, puis le bonus de DM de l'arme ; le bonus d'attaque (mod) n'y entre pas. Sans règle de
// DM, la formule reste celle saisie. DmTotal et DmDetail se recalculent et ne se rangent pas.
func TestDegatsAttaques(t *testing.T) {
	raw := []byte(`{"valeurs":{"FOR":14,"DEX":8,"CON":10,"INT":10,"SAG":10,"CHA":10},"pv":10,"carac_magie":"INT",
		"attaques":[
			{"nom":"Masse","type":"C","dm":"1d6","mod":1,"bonus_dm":2},
			{"nom":"Fronde","type":"D","dm":"1d4","bonus_dm":-1},
			{"nom":"Rayon","type":"M","dm":"2d4"},
			{"nom":"Morsure","type":"C"}],
		"inventaire":[{"nom":"Épée bâtarde","porte":true,"emplacement":"main_principale","arme":{"type":"C","dm":"1d8","mod":1,"bonus_dm":1}}]}`)
	rg := &ancien.Feuille{DefenseBase: 7, Degats: map[string]string{"C": "FOR", "D": "DEX"}}
	f, err := NormaliserFeuille(raw, 1, rg)
	if err != nil {
		t.Fatal(err)
	}
	attendu := map[string][2]string{
		"Masse":        {"1d6+4", "1d6 + FOR (+2) + 2"},
		"Fronde":       {"1d4-2", "1d4 + DEX (−1) − 1"},
		"Rayon":        {"2d4", ""},
		"Morsure":      {"", ""},
		"Épée bâtarde": {"1d8+3", "1d8 + FOR (+2) + 1"},
	}
	for _, a := range f.Attaques {
		x, ok := attendu[a.Nom]
		if !ok || a.DmTotal != x[0] || a.DmDetail != x[1] {
			t.Errorf("%s : DM %q, détail %q ; attendu %q, %q", a.Nom, a.DmTotal, a.DmDetail, x[0], x[1])
		}
		if a.Nom == "Masse" && a.Bonus != 1+2+1 {
			t.Errorf("Masse : attaque %+d, le bonus de DM ne doit pas y entrer", a.Bonus)
		}
	}
	// sans règle de DM : la formule telle quelle, plus le seul bonus de DM
	g, err := NormaliserFeuille(raw, 1, &ancien.Feuille{})
	if err != nil || g.Attaques[0].DmTotal != "1d6+2" || g.Attaques[0].DmDetail != "1d6 + 2" || g.Attaques[2].DmTotal != "2d4" {
		t.Fatalf("sans règle de DM : %v %+v", err, g.Attaques)
	}
	var rangee map[string]any
	_ = json.Unmarshal(f.Stockage(), &rangee)
	for _, a := range rangee["attaques"].([]any) {
		m := a.(map[string]any)
		if _, ok := m["dm_total"]; ok {
			t.Fatalf("DM calculés rangés : %v", m)
		}
		if m["nom"] == "Masse" && m["bonus_dm"] != float64(2) {
			t.Fatalf("bonus de DM perdu : %v", m)
		}
	}
	// bornes du bonus de DM
	if _, err := NormaliserFeuille([]byte(`{"pv":1,"attaques":[{"nom":"X","bonus_dm":21}]}`), 1, rg); err == nil {
		t.Fatal("bonus de DM de 21 accepté")
	}
	if _, err := NormaliserFeuille([]byte(`{"pv":1,"inventaire":[{"nom":"X","arme":{"type":"C","bonus_dm":-21}}]}`), 1, rg); err == nil {
		t.Fatal("bonus de DM d'arme de -21 accepté")
	}
}

// Sans caractéristique de magie, une feuille est sans magie : pas d'attaque magique calculée (ni
// au niveau seul), même quand les règles limitent les caractéristiques de magie possibles.
func TestSansMagie(t *testing.T) {
	rg := &ancien.Feuille{CaracsMagie: []string{"INT", "SAG"}}
	raw := []byte(`{"valeurs":{"FOR":10,"DEX":10,"CON":10,"INT":16,"SAG":10,"CHA":10},"pv":8,"carac_magie":"",
		"attaques":[{"nom":"Étincelle","type":"M","dm":"1d4"},{"nom":"Dague","type":"C","dm":"1d4"}]}`)
	f, err := NormaliserFeuille(raw, 3, rg)
	if err != nil {
		t.Fatal(err)
	}
	if !f.SansMagie() || f.Attaques[0].Bonus != 0 || f.Attaques[1].Bonus != 3 {
		t.Fatalf("sans magie : %+v", f.Attaques)
	}
	if _, ok := f.calculer(3, rg, nil).attaque["M"]; ok {
		t.Fatal("attaque magique calculée sans caractéristique de magie")
	}
	// avec une caractéristique de magie : niveau + modificateur
	raw = []byte(`{"valeurs":{"FOR":10,"DEX":10,"CON":10,"INT":16,"SAG":10,"CHA":10},"pv":8,"carac_magie":"INT","attaques":[{"nom":"Étincelle","type":"M"}]}`)
	if g, err := NormaliserFeuille(raw, 3, rg); err != nil || g.Attaques[0].Bonus != 3+3 {
		t.Fatalf("avec magie : %v %+v", err, g)
	}
	// une caractéristique hors de la liste des règles reste refusée
	raw = []byte(`{"pv":8,"carac_magie":"CHA"}`)
	if _, err := NormaliserFeuille(raw, 3, rg); err == nil {
		t.Fatal("CHA accepté hors de la liste des règles")
	}
}

// Un joueur qui écrit sa feuille ne change pas le bonus de DM de l'arme d'un objet existant.
func TestGarderBonusDm(t *testing.T) {
	ancienne, _ := NormaliserFeuille([]byte(`{"pv":5,"inventaire":[{"id":1,"nom":"Hachette","arme":{"type":"C","dm":"1d6","bonus_dm":1}}]}`), 1, nil)
	raw := []byte(`{"pv":5,"inventaire":[{"id":1,"nom":"Hachette","arme":{"type":"C","dm":"1d6","bonus_dm":20}}]}`)
	garde, err := GarderChiffres(raw, ancienne)
	if err != nil {
		t.Fatal(err)
	}
	f, err := NormaliserFeuille(garde, 1, nil)
	if err != nil || f.Inventaire[0].Arme == nil || f.Inventaire[0].Arme.BonusDm != 1 {
		t.Fatalf("bonus de DM changé par le joueur : %v %+v", err, f.Inventaire[0].Arme)
	}
}
