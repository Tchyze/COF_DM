package serveur

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// packEtincelles : le pack étranger des essais, avec une valeur que seul le MJ connaît.
func packEtincelles(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/etincelles.json")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(raw), `"derivees": [`, `"derivees": [{"cle": "ombre", "nom": "Ombre", "formule": "carac.corps + champ.dette"},`, 1)
}

// feuilleSansCaracs : un PJ dont la feuille date d'un autre pack que celui, importé depuis.
func feuilleSansCaracs(t *testing.T, b *banc, camp any, nom string) (pj float64, url string) {
	t.Helper()
	pj = b.fiche("pj", nom, map[string]any{"campagne": camp, "statut": "actif", "niveau": 2})
	url = fmt.Sprintf("/api/entites/%v/feuille", pj)
	if c, v := b.local("PUT", url, map[string]any{"notes": "avant le pack", "capacites": "sait nager"}); c != 200 {
		t.Fatalf("feuille d'avant : %d %v", c, v)
	}
	return pj, url
}

func textes(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, x := range l {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

// Un pack importé sur une feuille qui n'a pas ses caractéristiques : elle s'enregistre toujours, ce qui
// manque est « à saisir » et rien n'est inventé, ni montré ni rangé.
func TestFeuilleASaisir(t *testing.T) {
	b, _ := bancReseau(t)
	camp := b.fiche("campagne", "Les Forges", map[string]any{"statut": "en cours"})
	// un univers d'abord sans pack, puis le pack arrive
	pj, u := feuilleSansCaracs(t, b, camp, "Sève")
	if c, v := b.local("POST", "/api/pack/import", packEtincelles(t)); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	lire := func() map[string]any {
		t.Helper()
		c, f := b.local("GET", u, nil)
		if c != 200 {
			t.Fatalf("lecture : %d %v", c, f)
		}
		return f
	}
	attendre := func(quoi string, f map[string]any, attendu ...string) {
		t.Helper()
		if l := textes(f["a_saisir"]); !slices.Equal(l, attendu) {
			t.Fatalf("%s : à saisir %v, attendu %v", quoi, l, attendu)
		}
	}
	tout := []string{"carac.corps", "carac.main", "carac.esprit", "ressource.souffle", "ressource.aplomb"}
	f := lire()
	attendre("après l'import", f, tout...)
	if c, v := b.local("PUT", u, map[string]any{"attaques": []any{map[string]any{"nom": "Gourdin", "type": "lame", "dm": "1d6"}}}); c != 200 {
		t.Fatalf("une attaque ajoutée : %d %v", c, v)
	}
	f = lire()
	inc := textes(f["incalculables"])
	for _, k := range []string{"v.esquive", "v.allant", "v.bras", "v.ombre", "ressource.flux.max", "attaque.lame"} {
		if !slices.Contains(inc, k) {
			t.Fatalf("incalculables sans %s : %v", k, inc)
		}
		if _, ok := f["valeurs"].(map[string]any)[k]; ok {
			t.Fatalf("%s a une valeur inventée : %v", k, f["valeurs"])
		}
	}

	// l'écran renvoie la feuille telle quelle, puis une note seule : les deux s'enregistrent
	f["notes"] = "après le pack"
	for i, corps := range []any{f, map[string]any{"notes": "après le pack", "attaques": f["attaques"]}} {
		c, v := b.local("PUT", u, corps)
		if c != 200 || v["notes"] != "après le pack" {
			t.Fatalf("enregistrement %d : %d %v", i, c, v)
		}
		attendre("enregistrée sans rien saisir", v, tout...)
	}
	raw, _, err := b.s.store.LireFeuille(int64(pj))
	if err != nil {
		t.Fatal(err)
	}
	var range_ struct {
		Carac      map[string]int
		Ressources map[string]any
	}
	if err := json.Unmarshal(raw, &range_); err != nil {
		t.Fatal(err)
	}
	if len(range_.Carac) != 0 || range_.Ressources["souffle"] != nil || range_.Ressources["aplomb"] != nil {
		t.Fatalf("chiffres inventés dans la feuille rangée : %s", raw)
	}
	// une valeur hors des bornes du pack reste refusée
	if c, _ := b.local("PUT", u, map[string]any{"carac": map[string]any{"corps": 40}}); c != 422 {
		t.Fatalf("corps à 40 : %d", c)
	}

	// le joueur : ce qui lui manque, jamais ce que seul le MJ connaît
	b.local("POST", "/api/acces/mdp", map[string]any{"nouveau": "dragon-vert"})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	c, corps := b.joueurLibre("GET", u, nil, false)
	if c != 200 || !strings.Contains(corps, `"carac.corps"`) || !strings.Contains(corps, `"v.esquive"`) {
		t.Fatalf("feuille du joueur : %d %s", c, corps)
	}
	for _, x := range []string{"v.ombre", `"ombre"`, "Ombre", "dette"} {
		if strings.Contains(corps, x) {
			t.Fatalf("la feuille du joueur laisse voir %s : %s", x, corps)
		}
	}

	// saisie peu à peu : ce qui est connu se calcule, le reste attend
	_, v := b.local("PUT", u, map[string]any{"carac": map[string]any{"main": 3}})
	attendre("la main saisie", v, "carac.corps", "carac.esprit", "ressource.souffle", "ressource.aplomb")
	if val := v["valeurs"].(map[string]any); val["v.esquive"] != 11.0 || val["v.visee"] != 5.0 || val["v.allant"] != nil {
		t.Fatalf("valeurs avec la main seule : %v", val)
	}
	c, v = b.local("PUT", u, map[string]any{"carac": map[string]any{"corps": 4, "esprit": 2}, "ressources": map[string]any{"souffle": jauge(18), "aplomb": jauge(2, 2)}})
	if c != 200 || v["a_saisir"] != nil || v["incalculables"] != nil {
		t.Fatalf("feuille complète : %d %v %v", c, v["a_saisir"], v["incalculables"])
	}
	if v["carac"].(map[string]any)["main"] != 3.0 || v["valeurs"].(map[string]any)["ressource.flux.max"] != 6.0 {
		t.Fatalf("feuille complète : %v %v", v["carac"], v["valeurs"])
	}
}
