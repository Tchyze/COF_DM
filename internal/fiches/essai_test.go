package fiches

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Règles d'essai, inventées, et traduction des noms : les tests décrivent leurs feuilles avec des noms
// courts (def, pv, att_c, FOR…), que ce fichier change en clés du pack.

// essai : ce qui varie d'un pack d'essai à l'autre.
type essai struct {
	Defense      int               // base de la DEF
	Min, Max     int               // bornes des caractéristiques
	Pc, Pr       int               // départ
	Des          []string          // dés de vie permis
	De           string            // dé de vie de départ
	Degats       map[string]string // type d'attaque → caractéristique ajoutée aux DM
	Magie        []string          // caractéristiques de magie permises
	Progression  string            // JSON
	Plus         string            // JSON : d'autres sections
	Emplacements string            // JSON
}

func (e essai) regles(t testing.TB) *Regles {
	t.Helper()
	caracs := []map[string]any{}
	for _, k := range caracsEssai {
		c := map[string]any{"cle": strings.ToLower(k), "nom": k, "mod": "div(valeur - 10, 2)", "defaut": 10}
		if e.Min != 0 {
			c["min"] = e.Min
		}
		if e.Max != 0 {
			c["max"] = e.Max
		}
		caracs = append(caracs, c)
	}
	attaque := func(cle, nom, typ string) map[string]any {
		a := map[string]any{"cle": cle, "nom": nom, "jet": "attaque", "bonus": "v.att_" + cle}
		if k := e.Degats[typ]; k != "" {
			a["degats_plus"] = "mod." + strings.ToLower(k)
		}
		return a
	}
	dv := map[string]any{"cle": "dv", "nom": "Dé de vie", "genre": "de"}
	if e.De != "" {
		dv["defaut"] = e.De
	}
	if e.Des != nil {
		dv["options"] = e.Des
	}
	magie := map[string]any{"cle": "carac_magie", "nom": "Magie", "genre": "carac"}
	if e.Magie != nil {
		magie["options"] = e.Magie
	}
	p := map[string]any{"format": "cof-dm-pack", "version": 1, "cle": "essai", "titre": "Essai", "caracteristiques": caracs,
		"ressources": []any{map[string]any{"cle": "pv", "nom": "PV", "role": "vie", "max_saisi": true}, map[string]any{"cle": "pm", "nom": "PM", "max_saisi": true},
			map[string]any{"cle": "pc", "nom": "PC", "max_saisi": true, "defaut": e.Pc}, map[string]any{"cle": "pr", "nom": "PR", "max_saisi": true, "defaut": e.Pr}},
		"champs": []any{dv, magie, map[string]any{"cle": "rd", "nom": "RD", "genre": "nombre", "min": 0}, map[string]any{"cle": "gain_pm", "nom": "PM par niveau", "genre": "nombre"}},
		"derivees": []any{
			map[string]any{"cle": "defense", "nom": "Défense", "abrege": "DEF", "formule": fmt.Sprintf("%d + mod.dex", e.Defense), "divers": true},
			map[string]any{"cle": "initiative", "nom": "Init", "formule": "carac.dex", "divers": true},
			map[string]any{"cle": "att_contact", "nom": "Contact", "formule": "niveau + mod.for", "divers": true},
			map[string]any{"cle": "att_distance", "nom": "Distance", "formule": "niveau + mod.dex", "divers": true},
			map[string]any{"cle": "att_magie", "nom": "Magie", "si": "champ.carac_magie != ''", "formule": "niveau + mod_de(champ.carac_magie)", "divers": true}},
		"groupes":  []any{map[string]any{"cle": "attaques", "nom": "ATK", "cibles": []any{"v.att_contact", "v.att_distance", "v.att_magie"}}},
		"attaques": []any{attaque("contact", "Contact", "C"), attaque("distance", "Distance", "D"), attaque("magie", "Magie", "M")},
		"jets": []any{map[string]any{"cle": "attaque", "des": []any{map[string]any{"nombre": "1", "faces": "20"}}, "modificateur": "bonus", "seuil": "defense",
			"paliers": []any{map[string]any{"cle": "touche", "si": "reussi", "reussite": true, "rang": 1}, map[string]any{"cle": "rate", "si": "true", "reussite": false, "rang": 0}}}},
		"parcours": json.RawMessage(`{"types":[{"cle":"voie","nom":"Voie","rang_max":4,"plusieurs":true}],
			"elements":[{"type":"voie","nom":"Voie du gué","rangs":[{"nom":"Souffle","bonus":[{"cible":"ressource.pv.max","valeur":"1"},{"cible":"ressource.pm.max","valeur":"1"}]}]}]}`)}
	if e.Progression != "" {
		p["progression"] = json.RawMessage(e.Progression)
	}
	if e.Emplacements != "" {
		p["emplacements"] = json.RawMessage(e.Emplacements)
	}
	if e.Plus != "" {
		var plus map[string]any
		if err := json.Unmarshal([]byte(e.Plus), &plus); err != nil {
			t.Fatal(err)
		}
		maps.Copy(p, plus)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return reglesJSON(t, string(b))
}

func reglesJSON(t testing.TB, s string) *Regles {
	t.Helper()
	p, err := pack.Lire([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	rg, err := NouvellesRegles(p)
	if err != nil {
		t.Fatal(err)
	}
	return rg
}

var caracsEssai = []string{"FOR", "DEX", "CON", "INT", "SAG", "CHA"}

// ciblesEssai : le nom court d'une cible → sa clé.
var ciblesEssai = map[string]string{"def": "v.defense", "init": "v.initiative", "rd": "champ.rd", "pv": "ressource.pv.max", "pm": "ressource.pm.max",
	"att": "groupe.attaques", "att_c": "v.att_contact", "att_d": "v.att_distance", "att_m": "v.att_magie", "dm": "degats", "dm_c": "degats.contact",
	"dm_d": "degats.distance", "dm_m": "degats.magie", "arme_att": "arme.attaque", "arme_dm": "arme.degats",
	"FOR": "carac.for", "DEX": "carac.dex", "CON": "carac.con", "INT": "carac.int", "SAG": "carac.sag", "CHA": "carac.cha"}

var typesEssai = map[string]string{"C": "contact", "D": "distance", "M": "magie"}

func cible(c string) string {
	if k, ok := ciblesEssai[c]; ok {
		return k
	}
	return c
}

// court : le nom court d'une cible, d'un type d'attaque ou d'une valeur calculée.
func court(k string) string {
	for c, x := range ciblesEssai {
		if x == k {
			return c
		}
	}
	for c, x := range typesEssai {
		if x == k {
			return c
		}
	}
	return k
}

// traduire : une feuille écrite avec les noms courts, sous les clés du pack.
func traduire(raw []byte) []byte {
	var f map[string]any
	if err := json.Unmarshal(raw, &f); err != nil {
		return raw // les tests envoient aussi des corps illisibles
	}
	out := map[string]any{}
	carac, ressources, champs, divers := map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}
	ressource := func(cle, quoi string, v any) {
		r, _ := ressources[cle].(map[string]any)
		if r == nil {
			r = map[string]any{"actuel": 0, "max": 0}
			if cle == "pv" {
				r["actuel"] = nil
			}
			ressources[cle] = r
		}
		r[quoi] = v
	}
	bonus := func(v any) {
		l, _ := v.([]any)
		for _, b := range l {
			if m, ok := b.(map[string]any); ok {
				if s, ok := m["cible"].(string); ok {
					m["cible"] = cible(s)
				}
			}
		}
	}
	typer := func(m map[string]any) {
		if s, ok := m["type"].(string); ok && typesEssai[s] != "" {
			m["type"] = typesEssai[s]
		}
	}
	for k, v := range f {
		switch k {
		case "valeurs":
			for c, n := range v.(map[string]any) {
				carac[strings.ToLower(c)] = n
			}
		case "pv":
			ressource("pv", "max", v)
		case "pv_actuel":
			ressource("pv", "actuel", v)
		case "pm", "pc", "pr":
			ressource(k, "actuel", v)
		case "pm_max", "pc_max", "pr_max":
			ressource(k[:2], "max", v)
		case "carac_magie":
			champs[k] = strings.ToLower(v.(string))
		case "dv", "rd":
			champs[k] = v
		case "def_divers":
			divers["defense"] = v
		case "init_divers":
			divers["initiative"] = v
		case "att_divers":
			for t, n := range v.(map[string]any) {
				divers["att_"+typesEssai[t]] = n
			}
		case "attaques":
			for _, a := range v.([]any) {
				typer(a.(map[string]any))
			}
			out[k] = v
		case "inventaire", "effets_actifs":
			l, _ := v.([]any)
			for _, o := range l {
				m := o.(map[string]any)
				bonus(m["bonus"])
				if a, ok := m["arme"].(map[string]any); ok {
					typer(a)
				}
			}
			out[k] = v
		default:
			out[k] = v
		}
	}
	for k, v := range map[string]map[string]any{"carac": carac, "ressources": ressources, "champs": champs, "divers": divers} {
		if len(v) > 0 {
			out[k] = v
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		panic(err)
	}
	return b
}

// lire : NormaliserFeuille d'une feuille écrite avec les noms courts.
func lire(raw []byte, niveau int, rg *Regles, effets ...EffetVoie) (*Feuille, error) {
	return NormaliserFeuille(traduire(raw), niveau, rg, Apports{Effets: effets})
}

// relire : RelireFeuille, de même.
func relire(raw []byte, niveau int, rg *Regles) (*Feuille, error) {
	return RelireFeuille(traduire(raw), niveau, rg)
}

// formuleBonus : la formule d'un bonus de capacité.
func formuleBonus(texte string) *formules.Formule {
	p := formules.Portee{"niveau": formules.Nombre, "rang": formules.Nombre}
	for _, k := range caracsEssai {
		p["mod."+strings.ToLower(k)] = formules.Nombre
	}
	f, err := formules.Compiler(texte, p)
	if err != nil {
		panic(err)
	}
	return f
}

// valeur : une valeur calculée de la feuille, par son nom court.
func (f *Feuille) valeur(c string) int { return f.Valeurs[cible(c)] }

func (f *Feuille) mod(c string) int { return f.Valeurs["mod."+strings.ToLower(c)] }

func (f *Feuille) attaqueNommee(nom string) Attaque {
	for _, a := range f.Attaques {
		if a.Nom == nom {
			return a
		}
	}
	return Attaque{}
}
