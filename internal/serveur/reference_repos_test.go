package serveur

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// reglesRepos : les règles d'essai de la feuille, avec quatre repos inventés.
var reglesRepos = packEssai(reglesFeuille, `{"repos":[
  {"cle":"halte","nom":"Halte","cout":{"pr":"1"},"rend":{"pv":"de_lance + mod.con + niveau"},"de":"champ.dv"},
  {"cle":"sieste","nom":"Sieste","cout":{"pr":"2"},"rend":{"pv":"de_lance","pr":"1"},"de":"champ.dv"},
  {"cle":"nuit","nom":"Nuit","rend":{"pv":"ressource.pv.max","pm":"ressource.pm.max","pr":"3"},"nouveau_jour":true},
  {"cle":"souffle","nom":"Souffle"}]}`)

// TestReferenceRepos : ce qu'un repos rend, à dé fixé. Les chiffres ont été relevés sur l'ancien
// calcul du navigateur (reposer, views/feuille.js), avant qu'il ne passe au serveur.
func TestReferenceRepos(t *testing.T) {
	b := nouveau(t)
	if c, v := b.local("POST", "/api/pack/import", reglesRepos); c != 200 {
		t.Fatalf("import : %d %v", c, v)
	}
	util := map[string]any{"voie|1": map[string]any{"n": 1, "par": "repos:halte"}, "voie|2": map[string]any{"n": 2, "par": "jour"}, "voie|3": map[string]any{"n": 1, "par": "main"}}
	type effet struct {
		genre, repos, cible string
		valeur              int
	}
	feuille := func(con int, plus map[string]any) map[string]any {
		// pv, pr, pr_max, dv : ce que « plus » change ; le reste va tel quel sur la feuille
		pv, pr, prMax, dv := any(6), any(3), any(4), any("d9")
		for k, x := range map[string]*any{"pv": &pv, "pr": &pr, "pr_max": &prMax, "dv": &dv} {
			if v, ok := plus[k]; ok {
				*x = v
			}
		}
		return map[string]any{"carac": map[string]any{"for": 10, "dex": 10, "con": con, "int": 10, "sag": 10, "cha": 10}, "champs": map[string]any{"dv": dv},
			"ressources": map[string]any{"pv": map[string]any{"actuel": pv, "max": 24}, "pr": map[string]any{"actuel": pr, "max": prMax},
				"pm": map[string]any{"actuel": 1, "max": 7}, "pc": map[string]any{"actuel": 2, "max": 2}}, "utilisations": util, "inventaire": plus["inventaire"]}
	}
	sortie := chiffres{}
	n := 0
	for _, x := range []struct {
		nom, repos string
		de         int
		feuille    map[string]any
		effets     []effet
	}{
		{"halte", "halte", 5, feuille(15, nil), nil},
		{"halte_un", "halte", 1, feuille(15, nil), nil},
		{"halte_con_basse", "halte", 1, feuille(3, nil), nil},
		{"halte_gain_nul", "halte", 1, feuille(2, nil), nil},
		{"halte_plafond", "halte", 9, feuille(15, map[string]any{"pv": 20}), nil},
		{"halte_pleine", "halte", 4, feuille(15, map[string]any{"pv": nil}), nil},
		{"halte_a_terre", "halte", 2, feuille(15, map[string]any{"pv": 0}), nil},
		{"halte_sans_pr", "halte", 5, feuille(15, map[string]any{"pr": 0}), nil},
		{"halte_petit_de", "halte", 6, feuille(15, map[string]any{"dv": "d6"}), nil},
		{"sieste", "sieste", 7, feuille(15, nil), nil},
		{"sieste_sans_pr", "sieste", 7, feuille(15, map[string]any{"pr": 1}), nil},
		{"nuit", "nuit", 1, feuille(15, nil), nil},
		{"nuit_pr_plafond", "nuit", 1, feuille(15, map[string]any{"pr": 0, "pr_max": 2}), nil},
		{"souffle", "souffle", 1, feuille(15, nil), nil},
		{"halte_bonus", "halte", 9, feuille(13, map[string]any{"pv": 18, "inventaire": []any{map[string]any{"nom": "Fibule d'essai", "porte": true, "emplacement": "cou",
			"bonus": []any{map[string]any{"cible": "carac.con", "valeur": 4}, map[string]any{"cible": "ressource.pv.max", "valeur": 5}, map[string]any{"cible": "ressource.pm.max", "valeur": 2}}}}}), nil},
		{"nuit_bonus", "nuit", 1, feuille(13, map[string]any{"inventaire": []any{map[string]any{"nom": "Fibule d'essai", "porte": true, "emplacement": "cou",
			"bonus": []any{map[string]any{"cible": "ressource.pv.max", "valeur": 5}, map[string]any{"cible": "ressource.pm.max", "valeur": 2}}}}}), nil},
		{"halte_effet_fini", "halte", 9, feuille(15, map[string]any{"pv": 20}), []effet{{"repos", "halte", "ressource.pv.max", 6}, {"jour", "", "ressource.pv.max", 2}}},
		{"nuit_effets_finis", "nuit", 1, feuille(15, nil), []effet{{"repos", "nuit", "ressource.pm.max", 3}, {"jour", "", "ressource.pv.max", 2}, {"main", "", "ressource.pv.max", 1}}},
	} {
		n++
		niveau := 3
		if x.nom == "halte_gain_nul" {
			niveau = 1 // la somme est négative
		}
		pj := b.fiche("pj", fmt.Sprintf("Essai %d", n), map[string]any{"niveau": niveau})
		u := fmt.Sprintf("/api/entites/%d/feuille", int(pj))
		c, v := b.local("PUT", u, x.feuille)
		if c != 200 {
			t.Fatalf("%s : feuille refusée : %d %v", x.nom, c, v)
		}
		for i, e := range x.effets {
			duree := map[string]any{"genre": e.genre}
			if e.repos != "" {
				duree["repos"] = e.repos
			}
			if c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%d/effets", int(pj)), map[string]any{"origine": fmt.Sprintf("Essai %d", i),
				"effet": map[string]any{"bonus": []any{map[string]any{"cible": e.cible, "valeur": e.valeur}}, "duree": duree}}); c != 200 {
				t.Fatalf("%s : effet refusé : %d %v", x.nom, c, v)
			}
		}
		if len(x.effets) > 0 {
			_, v = b.local("GET", u, nil)
		}
		corps := map[string]any{"cle": x.repos, "modifie": v["modifie"]}
		if x.repos == "halte" || x.repos == "sieste" { // les seuls qui lancent un dé
			corps["de"] = x.de
		}
		c, r := b.local("POST", fmt.Sprintf("/api/feuilles/%d/repos", int(pj)), corps)
		if c != 200 && c != 422 {
			t.Fatalf("%s : repos : %d %v", x.nom, c, r)
		}
		refus := c == 422
		_, v = b.local("GET", u, nil)
		p := x.nom + "."
		sortie[p+"refus"] = refus
		for _, k := range []string{"pr", "pm", "pc", "pv_actuel"} {
			sortie[p+k] = v["ressources"].(map[string]any)[strings.TrimSuffix(k, "_actuel")].(map[string]any)["actuel"]
		}
		l, _ := v["utilisations"].(map[string]any)
		for _, k := range []string{"voie|1", "voie|2", "voie|3"} {
			_, reste := l[k]
			sortie[p+"utilisee."+k] = reste
		}
		a, _ := v["effets_actifs"].([]any)
		sortie[p+"effets"] = len(a)
	}
	comparerChiffres(t, filepath.Join("testdata", "reference", "repos.json"), sortie, false)
}
