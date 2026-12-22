package serveur

import (
	"encoding/json"
	"maps"
	"testing"
)

// Un pack d'essai, inventé pour les tests : aucune valeur ne vient d'un livre. Il a la forme que la
// feuille et le combat savent encore lire, sans rien imposer (ni borne, ni valeur de départ).
const squeletteEssai = `{"format":"cof-dm-pack","version":1,"cle":"essai","titre":"Essai",
 "caracteristiques":[{"cle":"for","nom":"For","mod":"div(valeur - 10, 2)"},{"cle":"dex","nom":"Dex","mod":"div(valeur - 10, 2)"},
  {"cle":"con","nom":"Con","mod":"div(valeur - 10, 2)"},{"cle":"int","nom":"Int","mod":"div(valeur - 10, 2)"},
  {"cle":"sag","nom":"Sag","mod":"div(valeur - 10, 2)"},{"cle":"cha","nom":"Cha","mod":"div(valeur - 10, 2)"}],
 "ressources":[{"cle":"pv","nom":"PV","role":"vie","max_saisi":true},{"cle":"pm","nom":"PM","max_saisi":true},
  {"cle":"pc","nom":"PC","max_saisi":true},{"cle":"pr","nom":"PR","max_saisi":true}],
 "champs":[{"cle":"carac_magie","nom":"Magie","genre":"carac"}],
 "derivees":[{"cle":"defense","nom":"DEF","formule":"mod.dex","divers":true},{"cle":"initiative","nom":"Init","formule":"carac.dex","divers":true},
  {"cle":"att_contact","nom":"Contact","formule":"niveau + mod.for","divers":true},{"cle":"att_distance","nom":"Distance","formule":"niveau + mod.dex","divers":true},
  {"cle":"att_magie","nom":"Magie","si":"champ.carac_magie != ''","formule":"niveau + mod_de(champ.carac_magie)","divers":true}],
 "attaques":[{"cle":"contact","nom":"Contact","jet":"attaque","bonus":"v.att_contact"},{"cle":"distance","nom":"Distance","jet":"attaque","bonus":"v.att_distance"},
  {"cle":"magie","nom":"Magie","jet":"attaque","bonus":"v.att_magie"}],
 "jets":[{"cle":"attaque","des":[{"nombre":"1","faces":"20"}],"modificateur":"bonus","seuil":"defense",
  "paliers":[{"cle":"touche","si":"reussi","reussite":true,"rang":1},{"cle":"rate","si":"true","reussite":false,"rang":0}]}],
 "parcours":{"types":[{"cle":"voie","nom":"Voie","rang_max":5,"plusieurs":true},{"cle":"metier","nom":"Métier","champ_pj":"metier"},
  {"cle":"gens","nom":"Gens","champ_pj":"origine"}]}}`

// packEssai : le pack d'essai, chaque surcharge (un objet JSON) remplaçant les parties de même nom.
func packEssai(surcharges ...string) string {
	p := map[string]json.RawMessage{}
	for _, s := range append([]string{squeletteEssai}, surcharges...) {
		m := map[string]json.RawMessage{}
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			panic(err)
		}
		maps.Copy(p, m)
	}
	b, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// typesEssai : les types de parcours du pack d'essai, pour une surcharge de « parcours ».
const typesEssai = `"types":[{"cle":"voie","nom":"Voie","rang_max":5,"plusieurs":true},{"cle":"metier","nom":"Métier","champ_pj":"metier"},
 {"cle":"gens","nom":"Gens","champ_pj":"origine"}]`

// poserPack importe le pack d'essai dans l'univers visé.
func poserPack(t *testing.T, b *banc, surcharges ...string) {
	t.Helper()
	if c, v := b.local("POST", "/api/pack/import", packEssai(surcharges...)); c != 200 {
		t.Fatalf("pack d'essai : %d %v", c, v)
	}
}
