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
 "attaques":[{"cle":"contact","nom":"Contact","jet":"attaque","bonus":"v.att_contact","contre":"cible.v.defense"},{"cle":"distance","nom":"Distance","jet":"attaque","bonus":"v.att_distance","contre":"cible.v.defense"},
  {"cle":"magie","nom":"Magie","jet":"attaque","bonus":"v.att_magie","contre":"cible.v.defense"}],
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

// groupeAttaques : un groupe qui réunit les trois attaques, pour une surcharge de « groupes ».
const groupeAttaques = `{"groupes":[{"cle":"attaques","nom":"Attaques","cibles":["v.att_contact","v.att_distance","v.att_magie"]}]}`

// caracsNeutres : des caractéristiques qui partent à 10 (modificateur nul).
const caracsNeutres = `{"caracteristiques":[{"cle":"for","nom":"For","defaut":10,"mod":"div(valeur - 10, 2)"},{"cle":"dex","nom":"Dex","defaut":10,"mod":"div(valeur - 10, 2)"},
 {"cle":"con","nom":"Con","defaut":10,"mod":"div(valeur - 10, 2)"},{"cle":"int","nom":"Int","defaut":10,"mod":"div(valeur - 10, 2)"},
 {"cle":"sag","nom":"Sag","defaut":10,"mod":"div(valeur - 10, 2)"},{"cle":"cha","nom":"Cha","defaut":10,"mod":"div(valeur - 10, 2)"}]}`

// jauge : une ressource à envoyer ; sans valeur actuelle, au maximum.
func jauge(max int, actuel ...int) map[string]any {
	j := map[string]any{"max": max}
	if len(actuel) > 0 {
		j["actuel"] = actuel[0]
	}
	return j
}

// vie : les ressources d'une feuille qui n'a que ses PV.
func vie(max int, actuel ...int) map[string]any { return map[string]any{"pv": jauge(max, actuel...)} }

// res lit « actuel » ou « max » d'une ressource d'une feuille reçue (nil : absent).
func res(f map[string]any, cle, champ string) any {
	l, _ := f["ressources"].(map[string]any)
	r, _ := l[cle].(map[string]any)
	return r[champ]
}

// val lit une valeur calculée d'une feuille reçue.
func val(f map[string]any, cle string) any {
	l, _ := f["valeurs"].(map[string]any)
	return l[cle]
}

// gain : ce qu'une montée de niveau (ou une montée prévue) donne à une ressource.
func gain(m any, ressource string) map[string]any {
	x, _ := m.(map[string]any)
	l, _ := x["gains"].([]any)
	for _, y := range l {
		if g := y.(map[string]any); g["ressource"] == ressource {
			return g
		}
	}
	return map[string]any{}
}
