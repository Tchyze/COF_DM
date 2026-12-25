package pack

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// brumesChange : « Brumes », changé, puis lu comme à l'import.
func brumesChange(t *testing.T, change func(map[string]any)) (*Pack, error) {
	t.Helper()
	raw, err := os.ReadFile("testdata/brumes.json")
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	change(p)
	b, _ := json.Marshal(p)
	return Lire(b)
}

// Ce qu'un pack peut dire d'un coup : accepté bien formé, refusé avec son chemin et ce qui manque.
func TestCoupsImport(t *testing.T) {
	type m = map[string]any
	contact := func(cle string, v any) func(m) {
		return func(p m) { p["attaques"].([]any)[0].(m)[cle] = v }
	}
	combat := func(cle string, v any) func(m) { return func(p m) { p["combat"].(m)[cle] = v } }
	palier := func(degats m) func(m) {
		return func(p m) { p["jets"].([]any)[0].(m)["paliers"].([]any)[0].(m)["degats"] = degats }
	}
	jet := func(i int, cle string, v any) func(m) { return func(p m) { p["jets"].([]any)[i].(m)[cle] = v } }
	repos := func(v any) func(m) { return func(p m) { p["repos"].([]any)[0].(m)["de"] = v } }
	tenir := func(plus m) m {
		x := m{"nom": "Tenir bon", "jet": "sous20", "valeur": "cible.carac.vigueur", "si": "degats > 0", "degats": "encaisse.reussi ? 0 : degats"}
		for k, v := range plus {
			x[k] = v
		}
		return x
	}
	for nom, c := range map[string]struct {
		change func(m)
		dit    string // vide : accepté
	}{
		"jet, valeur d'arme":  {jet(0, "modificateur", "bonus + arme.percement"), ""},
		"jet, coche d'arme":   {jet(0, "seuil", "arme.legere ? defense - 2 : defense"), ""},
		"jet, arme inconnue":  {jet(0, "modificateur", "bonus + arme.autre"), "arme.autre"},
		"jet, coche mal lue":  {jet(0, "modificateur", "bonus + arme.legere"), "jets.0.modificateur"},
		"test, valeur d'arme": {jet(1, "seuil", "valeur + arme.percement"), "« arme.percement », que rien ne donne à un test"},
		"défense, valeur d'arme": {func(p m) {
			jet(2, "seuil", "valeur + arme.percement")(p)
			p["attaques"].([]any)[1].(m)["defenses"] = []any{m{"cle": "esquive", "nom": "Esquive", "valeur": "cible.carac.vigueur"}}
		}, "que rien ne donne à la défense opposée"},
		"relance":              {palier(m{"facteur": 1, "sur": "max", "relance": m{"fois": 2, "bonus": true, "parts": true}}), ""},
		"relance, fois":        {palier(m{"facteur": 1, "sur": "max", "relance": m{"bonus": true}}), "degats.relance.fois"},
		"relance, trop":        {palier(m{"facteur": 1, "sur": "max", "relance": m{"fois": 11}}), "degats.relance.fois"},
		"relance d'un total":   {palier(m{"facteur": 2, "sur": "total", "relance": m{"fois": 1}}), "total multiplié"},
		"réduction par rang":   {combat("reduction", "rang_jet >= 2 ? degats : max(0, degats - arme.percement)"), ""},
		"réduction, coche":     {combat("reduction", "arme.legere ? 0 : degats"), ""},
		"réduction sans jet":   {combat("reduction_sans_jet", "max(0, degats - rang_jet)"), "rang_jet"},
		"réduction, inconnue":  {combat("reduction", "degats - arme.autre"), "arme.autre"},
		"bonus d'arme":         {contact("bonus", "v.att_contact + arme.percement"), ""},
		"jauge":                {contact("ressource", "sang_froid"), ""},
		"jauge inconnue":       {contact("ressource", "nulle"), "attaques.0.ressource"},
		"jauge à condition":    {contact("ressource_si", m{"ressource": "sang_froid", "si": "degats < cible.v.defense"}), ""},
		"jauge sans condition": {contact("ressource_si", m{"ressource": "sang_froid"}), "ressource_si.si"},
		"effet":                {contact("effets", []any{m{"qui": "cible", "ressource": "sang_froid", "valeur": "-1", "si": "subis > 0"}}), ""},
		"effet, degats":        {contact("effets", []any{m{"ressource": "sang_froid", "valeur": "-degats"}}), "degats"},
		"encaissement":         {contact("encaissement", tenir(nil)), ""},
		"encaissement payé":    {contact("encaissement", m{"nom": "Payer", "facultatif": true, "cout": m{"sang_froid": "1"}, "degats": "0"}), ""},
		"sans jet, encaisse":   {contact("encaissement", m{"nom": "Payer", "degats": "encaisse.total"}), "encaisse.total"},
		"sans jet, échec":      {contact("encaissement", m{"nom": "Payer", "degats": "0", "echec": m{"etat": "sonne"}}), "echec"},
		"encaissement, clé":    {contact("encaissement", tenir(m{"autre": 1})), "autre"},
		"encaissement, jet":    {contact("encaissement", tenir(m{"jet": "attaque"})), "defense"},
		"encaissement, seuil": {func(p m) {
			p["jets"] = append(p["jets"].([]any), m{"cle": "neuf", "des": []any{m{"nombre": "1", "faces": "20"}}, "seuil": "difficulte"})
			contact("encaissement", tenir(m{"jet": "neuf"}))(p)
		}, "difficulte"},
		"initiative":          {combat("initiative_jet", m{"jet": "sous20", "chaque_round": true}), ""},
		"initiative, defense": {combat("initiative_jet", m{"jet": "attaque"}), "defense"},
		"initiative, inconnu": {combat("initiative_jet", m{"jet": "nul"}), "combat.initiative_jet.jet"},
		"repos 2d6":           {repos("2d6"), ""},
		"repos 2d1":           {repos("2d1"), "2 faces"},
		"repos illisible":     {repos("2d6+1"), "champ.<clé>"},
		"plus": {func(p m) {
			p["jets"].([]any)[0].(m)["paliers"].([]any)[1].(m)["degats"] = m{"facteur": 2, "sur": "max", "plus": "1d6!"}
		}, ""},
		"plus illisible": {func(p m) {
			p["jets"].([]any)[0].(m)["paliers"].([]any)[1].(m)["degats"] = m{"facteur": 2, "sur": "max", "plus": "1d6 de feu"}
		}, "degats.plus"},
		"valeur d'arme, genre": {func(p m) { p["valeurs_arme"] = []any{m{"cle": "x", "nom": "X", "genre": "texte"}} }, "valeurs_arme.0.genre"},
		"valeur d'arme, clé":   {func(p m) { p["valeurs_arme"] = []any{m{"cle": "degats", "nom": "X", "genre": "nombre"}} }, "arme.degats"},
		"trop de valeurs": {func(p m) {
			var l []any
			for _, k := range strings.Split("abcdefghijklm", "") {
				l = append(l, m{"cle": k, "nom": k, "genre": "nombre"})
			}
			p["valeurs_arme"] = l
		}, "valeurs_arme"},
	} {
		_, err := brumesChange(t, c.change)
		switch {
		case c.dit == "" && err != nil:
			t.Errorf("%s : %v", nom, err)
		case c.dit != "" && (err == nil || !strings.Contains(err.Error(), c.dit)):
			t.Errorf("%s : refus citant « %s » attendu, reçu %v", nom, c.dit, err)
		}
	}
}

func TestLireDes(t *testing.T) {
	for s, x := range map[string][2]int{"d8": {1, 8}, "1d8": {1, 8}, "2d6": {2, 6}, "10d100": {10, 100}, "": {}, "8": {}, "d": {}, "0d6": {}, "2d6+1": {}, "2d6!": {}, "100d6": {}} {
		if n, f := LireDes(s); n != x[0] || f != x[1] {
			t.Errorf("%q : %d d %d", s, n, f)
		}
	}
}
