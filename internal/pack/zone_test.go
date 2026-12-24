package pack

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// Effets de zone (projet 20) : ce que l'import accepte et refuse dans l'action d'une capacité.
const packZone = `{"format":"cof-dm-pack","version":1,"cle":"onde","titre":"Onde",
 "ressources":[{"cle":"pv","nom":"PV","role":"vie","max_saisi":true}],
 "derivees":[{"cle":"garde","nom":"Garde","formule":"10"}],
 "jets":[{"cle":"d","des":[{"nombre":"1","faces":"20"}],"modificateur":"bonus","seuil":"difficulte"}],
 "parcours":{"types":[{"cle":"voie","nom":"Voie"}],"elements":[{"type":"voie","nom":"Voie de l'onde","rangs":[
   {"nom":"Onde","action":{"genre":"sort","zone":{"cibles_max":20,"jet":"commun","degats":"chaque","sauvegarde":"fuir","difficulte":"10 + att.v.garde + niveau","si_reussie":"moitie"}}},
   {"nom":"Vague","action":{"genre":"autre","zone":{}}}]}]},
 "combat":{"modes_degats":[{"cle":"moitie","nom":"Moitié","formule":"div(degats, 2)"}],
   "sauvegardes":[{"cle":"fuir","nom":"Fuir","jet":"d"}]}}`

func TestFormatZone(t *testing.T) {
	p, err := Lire([]byte(packZone))
	if err != nil {
		t.Fatal(err)
	}
	rangs := p.Elements()[0].Rangs
	if z := rangs[1].Action.Zone; z == nil || z.Max() != 20 || z.JetCommun() || !z.DegatsCommuns() || z.Effet() != "aucun" {
		t.Fatalf("zone vide : %+v", rangs[1].Action)
	}
	const ou = "parcours.elements.0.rangs.0.action.zone."
	for quoi, x := range map[string]struct {
		champ string
		cle   string
		v     any
	}{
		"zéro":             {"cibles_max", "cibles_max", 0},
		"vingt et une":     {"cibles_max", "cibles_max", 21},
		"jet":              {"jet", "jet", "ensemble"},
		"dégâts":           {"degats", "degats", "deux"},
		"sauvegarde":       {"sauvegarde", "sauvegarde", "nulle"},
		"sans difficulté":  {"difficulte", "difficulte", nil},
		"sans sauvegarde":  {"difficulte", "sauvegarde", nil},
		"difficulté cible": {"difficulte", "difficulte", "cible.v.garde"},
		"nom inconnu":      {"difficulte", "difficulte", "10 + att.v.nul"},
		"booléen":          {"difficulte", "difficulte", "niveau > 1"},
		"trop longue":      {"difficulte", "difficulte", "1" + strings.Repeat(" + 1", 100)},
		"mode":             {"si_reussie", "si_reussie", "double"},
		"inconnu":          {"", "portee", 3},
	} {
		var brut map[string]any
		if err := json.Unmarshal([]byte(packZone), &brut); err != nil {
			t.Fatal(err)
		}
		z := brut["parcours"].(map[string]any)["elements"].([]any)[0].(map[string]any)["rangs"].([]any)[0].(map[string]any)["action"].(map[string]any)["zone"].(map[string]any)
		if x.v == nil {
			delete(z, x.cle)
		} else {
			z[x.cle] = x.v
		}
		data, _ := json.Marshal(brut)
		for nom, lire := range map[string]func([]byte) (*Pack, error){"Lire": Lire, "LireRange": LireRange} {
			_, err := lire(data)
			var e *Erreur
			if x.champ == "" { // champ inconnu : refusé, où qu'il soit dit
				if err == nil {
					t.Errorf("%s (%s) : accepté", quoi, nom)
				}
			} else if !errors.As(err, &e) || e.Chemin != ou+x.champ {
				t.Errorf("%s (%s) : %v, attendu %s", quoi, nom, err, ou+x.champ)
			}
		}
	}
	// « si_reussie » sans sauvegarde
	sans := strings.Replace(packZone, `"sauvegarde":"fuir","difficulte":"10 + att.v.garde + niveau",`, "", 1)
	var e *Erreur
	if _, err := Lire([]byte(sans)); !errors.As(err, &e) || e.Chemin != ou+"si_reussie" {
		t.Errorf("si_reussie seul : %v", err)
	}
}
