package serveur

import (
	"encoding/json"
	"fmt"
	"os/exec"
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
		f := map[string]any{"valeurs": map[string]any{"FOR": 10, "DEX": 10, "CON": con, "INT": 10, "SAG": 10, "CHA": 10}, "dv": "d9", "pv": 24, "pv_actuel": 6,
			"pr": 3, "pr_max": 4, "pm": 1, "pm_max": 7, "utilisations": util}
		for k, v := range plus {
			f[k] = v
		}
		return f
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
		{"halte_plafond", "halte", 9, feuille(15, map[string]any{"pv_actuel": 20}), nil},
		{"halte_pleine", "halte", 4, feuille(15, map[string]any{"pv_actuel": nil}), nil},
		{"halte_a_terre", "halte", 2, feuille(15, map[string]any{"pv_actuel": 0}), nil},
		{"halte_sans_pr", "halte", 5, feuille(15, map[string]any{"pr": 0}), nil},
		{"halte_petit_de", "halte", 6, feuille(15, map[string]any{"dv": "d6"}), nil},
		{"sieste", "sieste", 7, feuille(15, nil), nil},
		{"sieste_sans_pr", "sieste", 7, feuille(15, map[string]any{"pr": 1}), nil},
		{"nuit", "nuit", 1, feuille(15, nil), nil},
		{"nuit_pr_plafond", "nuit", 1, feuille(15, map[string]any{"pr": 0, "pr_max": 2}), nil},
		{"souffle", "souffle", 1, feuille(15, nil), nil},
		{"halte_bonus", "halte", 9, feuille(13, map[string]any{"pv_actuel": 18, "inventaire": []any{map[string]any{"nom": "Fibule d'essai", "porte": true, "emplacement": "cou",
			"bonus": []any{map[string]any{"cible": "CON", "valeur": 4}, map[string]any{"cible": "pv", "valeur": 5}, map[string]any{"cible": "pm", "valeur": 2}}}}}), nil},
		{"nuit_bonus", "nuit", 1, feuille(13, map[string]any{"inventaire": []any{map[string]any{"nom": "Fibule d'essai", "porte": true, "emplacement": "cou",
			"bonus": []any{map[string]any{"cible": "pv", "valeur": 5}, map[string]any{"cible": "pm", "valeur": 2}}}}}), nil},
		{"halte_effet_fini", "halte", 9, feuille(15, map[string]any{"pv_actuel": 20}), []effet{{"repos", "halte", "pv", 6}, {"jour", "", "pv", 2}}},
		{"nuit_effets_finis", "nuit", 1, feuille(15, nil), []effet{{"repos", "nuit", "pm", 3}, {"jour", "", "pv", 2}, {"main", "", "pv", 1}}},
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
		refus := !reposer(t, b, u, v, x.repos, x.de)
		_, v = b.local("GET", u, nil)
		p := x.nom + "."
		sortie[p+"refus"] = refus
		for _, k := range []string{"pr", "pm", "pc", "pv_actuel"} {
			sortie[p+k] = v[k]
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

func reposer(t *testing.T, b *banc, u string, F map[string]any, cle string, de int) bool {
	var r any
	for _, x := range F["regles"].(map[string]any)["repos"].([]any) {
		if x.(map[string]any)["cle"] == cle {
			r = x
		}
	}
	e, _ := json.Marshal(map[string]any{"F": F, "r": r, "de": de})
	cmd := exec.Command("node", "testdata/reposer_ancien.mjs", "../../frontend/js/views/feuille.js")
	cmd.Stdin = strings.NewReader(string(e))
	s, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, s)
	}
	var x struct {
		Envoye *struct {
			F map[string]any
			M string
		}
		Refuse bool
	}
	if err := json.Unmarshal(s, &x); err != nil {
		t.Fatal(err)
	}
	if x.Envoye == nil {
		return false
	}
	t.Log(x.Envoye.M)
	delete(x.Envoye.F, "regles")
	if c, v := b.local("PUT", u, x.Envoye.F); c != 200 {
		t.Fatalf("%d %v", c, v)
	}
	return true
}
