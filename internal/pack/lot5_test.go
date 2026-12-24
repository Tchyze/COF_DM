package pack

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// Un pack inventé qui montre tout le format du lot 5 : d100 à degrés, opposition, localisation,
// variantes qui s'annulent, sauvegardes, pertes.
const packLot5 = `{"format":"cof-dm-pack","version":1,"cle":"cendre","titre":"Cendre",
 "caracteristiques":[{"cle":"poigne","nom":"Poigne"}],
 "ressources":[{"cle":"pv","nom":"PV","role":"vie","max_saisi":true},{"cle":"nerfs","nom":"Nerfs","max_saisi":true}],
 "competences":[{"cle":"armes","nom":"Armes","carac":"poigne","base":"0"},{"cle":"esquive","nom":"Esquive","carac":"poigne","base":"0"}],
 "derivees":[{"cle":"resolution","nom":"Résolution","formule":"carac.poigne"}],
 "attaques":[{"cle":"melee","nom":"Mêlée","jet":"d100","bonus":"comp.armes","degats_jet":"max(0, ecart) + rang_jet",
   "defenses":[{"cle":"parade","nom":"Parade","valeur":"cible.comp.armes"},{"cle":"esquive","nom":"Esquive","valeur":"cible.comp.esquive"}]},
  {"cle":"tir","nom":"Tir","jet":"d100","bonus":"comp.armes","degats_jet":"total + marge"}],
 "jets":[{"cle":"d100","parametres":[{"cle":"des_bonus","nom":"Dés bonus","min":0,"max":10}],"des":[{"nombre":"1","faces":"100","dizaines":{"plus":"p.des_bonus","garder":"bas"}}],
   "modificateur":"0","seuil":"valeur","sens":"au_plus","marge":"div(seuil, 10) - div(total, 10)",
   "paliers":[{"cle":"desastre","si":"nat >= 98","reussite":false,"rang":0},{"cle":"nette","si":"total <= div(seuil, 3)","reussite":true,"rang":2},
     {"cle":"reussite","si":"reussi","reussite":true,"rang":1},{"cle":"echec","si":"true","reussite":false,"rang":0}],
   "opposition":{"jet":"d100","compare":["rang","marge"]},
   "localisation":{"formule":"unite * 10 + dizaine == 0 ? 100 : unite * 10 + dizaine",
     "zones":[{"de":41,"a":100,"nom":"Bas"},{"de":1,"a":40,"nom":"Haut"}]},
   "variantes":[{"cle":"aide","des":[{"nombre":"1","faces":"100","dizaines":{"plus":"1","garder":"bas"}}],"annule":["gene"]},{"cle":"gene"}]},
  {"cle":"sans_seuil","des":[{"nombre":"1","faces":"6"}]}],
 "combat":{"initiative":"carac.poigne","reduction_sans_jet":"max(0, degats - 1)",
   "sauvegardes":[{"cle":"volonte","nom":"Volonté","jet":"d100","bonus":"carac.poigne"}],
   "pertes":[{"cle":"effroi","nom":"Effroi","ressource":"nerfs","jet":"d100","valeur":"ressource.nerfs.actuel"}]}}`

// changer : le pack du lot 5 après une modification de sa structure.
func changerLot5(t *testing.T, f func(p map[string]any)) []byte {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal([]byte(packLot5), &p); err != nil {
		t.Fatal(err)
	}
	f(p)
	data, _ := json.Marshal(p)
	return data
}

func liste(p map[string]any, cle string, i int) map[string]any {
	return p[cle].([]any)[i].(map[string]any)
}

func TestFormatLot5(t *testing.T) {
	p, err := Lire([]byte(packLot5))
	if err != nil {
		t.Fatal(err)
	}
	prog, err := p.Compiler()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"attaques.0.degats_jet", "attaques.0.defenses.1.valeur", "jets.0.localisation.formule",
		"combat.sauvegardes.0.bonus", "combat.pertes.0.valeur", "combat.reduction_sans_jet"} {
		if prog.Formule(c) == nil {
			t.Errorf("formule %s non compilée", c)
		}
	}
	// aller-retour : rien ne se perd
	data, err := p.Exporter()
	if err != nil {
		t.Fatal(err)
	}
	if q, err := Lire(data); err != nil || len(q.Combat.Pertes) != 1 || len(q.Jets[0].Localisation.Zones) != 2 || q.Jets[0].Variantes[0].Annule[0] != "gene" {
		t.Errorf("aller-retour : %v", err)
	}
}

func TestFormatLot5Refuse(t *testing.T) {
	type ch = map[string]any
	for _, c := range []struct {
		nom    string
		change func(p map[string]any)
		chemin string
	}{
		{"marge sans seuil", func(p ch) { liste(p, "attaques", 1)["jet"] = "sans_seuil" }, "attaques.1.degats_jet"},
		{"degats_jet sans jet", func(p ch) { delete(liste(p, "attaques", 1), "jet") }, "attaques.1.degats_jet"},
		{"degats_jet nom inconnu", func(p ch) { liste(p, "attaques", 1)["degats_jet"] = "rang" }, "attaques.1.degats_jet"},
		{"défense sans opposition", func(p ch) { delete(liste(p, "jets", 0), "opposition") }, "attaques.0.defenses"},
		{"défense en double", func(p ch) {
			liste(p, "attaques", 0)["defenses"].([]any)[1].(ch)["cle"] = "parade"
		}, "attaques.0.defenses.1.cle"},
		{"défense, formule", func(p ch) {
			liste(p, "attaques", 0)["defenses"].([]any)[0].(ch)["valeur"] = "cible.comp.nulle"
		}, "attaques.0.defenses.0.valeur"},
		{"zones avec un trou", func(p ch) { liste(p, "jets", 0)["localisation"].(ch)["zones"].([]any)[1].(ch)["a"] = 30 }, "jets.0.localisation.zones.0"},
		{"zones qui se chevauchent", func(p ch) { liste(p, "jets", 0)["localisation"].(ch)["zones"].([]any)[1].(ch)["a"] = 50 }, "jets.0.localisation.zones.0"},
		{"zone à l'envers", func(p ch) { liste(p, "jets", 0)["localisation"].(ch)["zones"].([]any)[0].(ch)["de"] = 101 }, "jets.0.localisation.zones.0"},
		{"zones vides", func(p ch) { liste(p, "jets", 0)["localisation"].(ch)["zones"] = []any{} }, "jets.0.localisation.zones"},
		{"localisation, formule", func(p ch) { liste(p, "jets", 0)["localisation"].(ch)["formule"] = "nul" }, "jets.0.localisation.formule"},
		{"annule inconnue", func(p ch) {
			liste(p, "jets", 0)["variantes"].([]any)[0].(ch)["annule"] = []any{"nulle"}
		}, "jets.0.variantes.0.annule.0"},
		{"annule elle-même", func(p ch) {
			liste(p, "jets", 0)["variantes"].([]any)[0].(ch)["annule"] = []any{"aide"}
		}, "jets.0.variantes.0.annule.0"},
		{"sauvegarde, jet", func(p ch) { p["combat"].(ch)["sauvegardes"].([]any)[0].(ch)["jet"] = "nul" }, "combat.sauvegardes.0.jet"},
		{"sauvegarde sans seuil", func(p ch) { p["combat"].(ch)["sauvegardes"].([]any)[0].(ch)["jet"] = "sans_seuil" }, "combat.sauvegardes.0.jet"},
		{"sauvegarde, bonus", func(p ch) { p["combat"].(ch)["sauvegardes"].([]any)[0].(ch)["bonus"] = "cible.nul" }, "combat.sauvegardes.0.bonus"},
		{"perte, ressource", func(p ch) { p["combat"].(ch)["pertes"].([]any)[0].(ch)["ressource"] = "or" }, "combat.pertes.0.ressource"},
		{"perte, valeur manquante", func(p ch) { p["combat"].(ch)["pertes"].([]any)[0].(ch)["valeur"] = "" }, "combat.pertes.0.valeur"},
		{"perte, formule", func(p ch) { p["combat"].(ch)["pertes"].([]any)[0].(ch)["valeur"] = "ressource.or.actuel" }, "combat.pertes.0.valeur"},
		{"perte en double", func(p ch) {
			l := p["combat"].(ch)["pertes"].([]any)
			p["combat"].(ch)["pertes"] = append(l, l[0])
		}, "combat.pertes.1.cle"},
		{"réduction sans jet", func(p ch) { p["combat"].(ch)["reduction_sans_jet"] = "degats - cible.nul" }, "combat.reduction_sans_jet"},
		{"réduction sans jet, total", func(p ch) { p["combat"].(ch)["reduction_sans_jet"] = "total" }, "combat.reduction_sans_jet"},
	} {
		_, err := Lire(changerLot5(t, c.change))
		var e *Erreur
		if !errors.As(err, &e) || e.Chemin != c.chemin {
			t.Errorf("%s : erreur attendue en %s, obtenu %v", c.nom, c.chemin, err)
		}
	}
	// trop de zones
	_, err := Lire(changerLot5(t, func(p ch) {
		zones := []any{}
		for i := range zonesMax + 1 {
			zones = append(zones, ch{"de": i, "a": i, "nom": "Z"})
		}
		liste(p, "jets", 0)["localisation"].(ch)["zones"] = zones
	}))
	if err == nil || !strings.Contains(err.Error(), "jets.0.localisation.zones") {
		t.Errorf("trop de zones : %v", err)
	}
}

// Sans seuil, ni « marge » ni « ecart » dans les dégâts du jet : le message le dit.
func TestDegatsJetSansSeuil(t *testing.T) {
	_, err := Lire(changerLot5(t, func(p map[string]any) { liste(p, "attaques", 1)["jet"] = "sans_seuil" }))
	if err == nil || !strings.Contains(err.Error(), "sans seuil") {
		t.Errorf("message : %v", err)
	}
}
