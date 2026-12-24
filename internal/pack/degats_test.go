package pack

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Types de dégâts, résistances et parts (projet 21) : ce que l'import accepte et refuse. Tout est inventé.
const packDegats = `{"format":"cof-dm-pack","version":1,"cle":"verre","titre":"Verre",
 "ressources":[{"cle":"pv","nom":"PV","role":"vie","max_saisi":true}],
 "derivees":[{"cle":"garde","nom":"Garde","formule":"10"}],
 "attaques":[{"cle":"contact","nom":"Contact","type_degats":"sel"}],
 "parcours":{"types":[{"cle":"voie","nom":"Voie"}],"elements":[{"type":"voie","nom":"Voie du verre","rangs":[
   {"nom":"Éclat","action":{"genre":"sort","degats":"1d6","type_degats":"aucun","parts":[{"dm":"1d4","type_degats":"gel"},{"dm":"2"}]},
    "bonus":[{"cible":"resiste.gel.amorti","valeur":"rang"}]}]}]},
 "combat":{"types_degats":[{"cle":"sel","nom":"Sel"},{"cle":"gel","nom":"Gel"}],
   "modes_degats":[{"cle":"amorti","nom":"Amorti","formule":"degats - valeur"},{"cle":"nul","nom":"Nul","formule":"0"}]}}`

func changerDegats(t *testing.T, f func(p map[string]any)) []byte {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal([]byte(packDegats), &p); err != nil {
		t.Fatal(err)
	}
	f(p)
	data, _ := json.Marshal(p)
	return data
}

func TestFormatDegats(t *testing.T) {
	if _, err := Lire([]byte(packDegats)); err != nil {
		t.Fatal(err)
	}
	combat := func(p map[string]any) map[string]any { return p["combat"].(map[string]any) }
	type_ := func(p map[string]any, i int) map[string]any {
		return combat(p)["types_degats"].([]any)[i].(map[string]any)
	}
	mode := func(p map[string]any, i int) map[string]any {
		return combat(p)["modes_degats"].([]any)[i].(map[string]any)
	}
	rang := func(p map[string]any) map[string]any {
		return p["parcours"].(map[string]any)["elements"].([]any)[0].(map[string]any)["rangs"].([]any)[0].(map[string]any)
	}
	action := func(p map[string]any) map[string]any { return rang(p)["action"].(map[string]any) }
	beaucoup := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = map[string]any{"dm": "1"}
		}
		return out
	}
	types := make([]any, 201)
	for i := range types {
		types[i] = map[string]any{"cle": "t" + string(rune('a'+i%26)) + string(rune('a'+i/26)), "nom": "T"}
	}
	for quoi, x := range map[string]struct {
		chemin string
		f      func(map[string]any)
	}{
		"type aucun": {"combat.types_degats.2.cle", func(p map[string]any) {
			combat(p)["types_degats"] = append(combat(p)["types_degats"].([]any), map[string]any{"cle": "aucun", "nom": "A"})
		}},
		"mode aucun":      {"combat.modes_degats.0.cle", func(p map[string]any) { mode(p, 0)["cle"] = "aucun" }},
		"type en double":  {"combat.types_degats.1.cle", func(p map[string]any) { type_(p, 1)["cle"] = "sel" }},
		"trop de types":   {"combat.types_degats", func(p map[string]any) { combat(p)["types_degats"] = types }},
		"sans formule":    {"combat.modes_degats.0.formule", func(p map[string]any) { delete(mode(p, 0), "formule") }},
		"portée":          {"combat.modes_degats.0.formule", func(p map[string]any) { mode(p, 0)["formule"] = "degats - v.garde" }},
		"booléen":         {"combat.modes_degats.0.formule", func(p map[string]any) { mode(p, 0)["formule"] = "degats > 0" }},
		"attaque":         {"attaques.0.type_degats", func(p map[string]any) { p["attaques"].([]any)[0].(map[string]any)["type_degats"] = "feu" }},
		"action":          {"parcours.elements.0.rangs.0.action.type_degats", func(p map[string]any) { action(p)["type_degats"] = "feu" }},
		"part":            {"parcours.elements.0.rangs.0.action.parts.0.type_degats", func(p map[string]any) { action(p)["parts"].([]any)[0].(map[string]any)["type_degats"] = "feu" }},
		"part sans dés":   {"parcours.elements.0.rangs.0.action.parts.1.dm", func(p map[string]any) { delete(action(p)["parts"].([]any)[1].(map[string]any), "dm") }},
		"part illisible":  {"parcours.elements.0.rangs.0.action.parts.0.dm", func(p map[string]any) { action(p)["parts"].([]any)[0].(map[string]any)["dm"] = "beaucoup" }},
		"trop de parts":   {"parcours.elements.0.rangs.0.action.parts", func(p map[string]any) { action(p)["parts"] = beaucoup(11) }},
		"bonus, type":     {"parcours.elements.0.rangs.0.bonus.0.cible", func(p map[string]any) { rang(p)["bonus"].([]any)[0].(map[string]any)["cible"] = "resiste.feu.amorti" }},
		"bonus, mode":     {"parcours.elements.0.rangs.0.bonus.0.cible", func(p map[string]any) { rang(p)["bonus"].([]any)[0].(map[string]any)["cible"] = "resiste.gel.double" }},
		"bonus sans mode": {"parcours.elements.0.rangs.0.bonus.0.cible", func(p map[string]any) { rang(p)["bonus"].([]any)[0].(map[string]any)["cible"] = "resiste.gel" }},
	} {
		data := changerDegats(t, x.f)
		for nom, lire := range map[string]func([]byte) (*Pack, error){"Lire": Lire, "LireRange": LireRange} {
			_, err := lire(data)
			var e *Erreur
			if !errors.As(err, &e) || e.Chemin != x.chemin {
				t.Errorf("%s (%s) : %v, attendu %s", quoi, nom, err, x.chemin)
			}
		}
	}
}

// Un même mode sur un même type ne compte qu'une fois, avec la plus grande valeur ; l'ordre est celui du
// pack ; l'inconnu est laissé de côté.
func TestResistancesEffectives(t *testing.T) {
	p, err := Lire([]byte(packDegats))
	if err != nil {
		t.Fatal(err)
	}
	r := func(t, m string, v int) modele.Resistance { return modele.Resistance{Type: t, Mode: m, Valeur: v} }
	obtenu := p.Resistances([]modele.Resistance{r("gel", "amorti", 2), r("sel", "nul", 0), r("gel", "amorti", 5), r("sel", "amorti", 1),
		r("gel", "amorti", 3), r("feu", "amorti", 9), r("sel", "double", 9)})
	attendu := []modele.Resistance{r("sel", "amorti", 1), r("sel", "nul", 0), r("gel", "amorti", 5)}
	if !slices.Equal(obtenu, attendu) {
		t.Fatalf("résistances : %v", obtenu)
	}
	if (*Pack)(nil).Resistances(attendu) != nil {
		t.Fatal("sans pack, aucune")
	}
	if n := p.NomCible("resiste.gel.amorti"); n != "Amorti (Gel)" {
		t.Fatalf("nom : %s", n)
	}
}
