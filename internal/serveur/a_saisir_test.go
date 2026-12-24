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

// Le combat d'un PJ dont la feuille n'a pas tout ce que demande le pack : sans sa vie il n'entre pas ;
// avec elle il se bat, ce qui manque est signalé au MJ seul, et un jet qui le lit est refusé.
func TestCombatASaisir(t *testing.T) {
	b, _ := bancReseau(t)
	desFixes(t)
	camp := b.fiche("campagne", "Les Forges", map[string]any{"statut": "en cours"})
	pj, feuille := feuilleSansCaracs(t, b, camp, "Sève")
	if c, v := b.local("POST", "/api/pack/import", packEtincelles(t)); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	b.local("POST", "/api/acces/mdp", map[string]any{"nouveau": "dragon-vert"})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	_, m := b.local("POST", "/api/bestiaire", map[string]any{"nom": "Automate", "pv": 20, "valeurs": map[string]any{"v.esquive": 14, "v.allant": 6},
		"attaques": []any{map[string]any{"nom": "Pince", "type": "lame", "bonus": 5, "dm": "1d10+2"}}})
	renc := b.fiche("rencontre", "À la fonderie", map[string]any{"campagne": camp, "adversaires": []any{map[string]any{"monstre": m["id"], "nom": "Automate", "qte": 1}}})

	// sans sa vie : dehors, avec la raison
	_, v := b.local("POST", "/api/combats", map[string]any{"rencontre": renc})
	if a := fmt.Sprint(v["absents"]); !strings.Contains(a, "Sève") || !strings.Contains(a, "Souffle") || !strings.Contains(a, "Corps") {
		t.Fatalf("absents : %v", v["absents"])
	}
	u := fmt.Sprintf("/api/combats/%v", v["combat"].(map[string]any)["id"])
	if c, x := b.local("POST", u+"/actions", map[string]any{"type": "ajouter", "kind": "pj", "ref_id": pj, "camp": "pj"}); c != 422 && c != 400 {
		t.Fatalf("ajout sans vie : %d %v", c, x)
	}
	if raw, _, _ := b.s.store.LireFeuille(int64(pj)); strings.Contains(string(raw), "souffle") {
		t.Fatalf("une vie inventée sur la feuille : %s", raw)
	}

	// la vie seule : il se bat
	if c, x := b.local("PUT", feuille, map[string]any{"ressources": map[string]any{"souffle": jauge(18)}, "attaques": []any{map[string]any{"nom": "Masse", "type": "lame", "dm": "1d8"}}}); c != 200 {
		t.Fatalf("la vie : %d %v", c, x)
	}
	c, v := b.local("POST", "/api/combats", map[string]any{"rencontre": renc})
	if c != 201 || len(v["absents"].([]any)) != 0 {
		t.Fatalf("lancement : %d %v", c, v)
	}
	u = fmt.Sprintf("/api/combats/%v", v["combat"].(map[string]any)["id"])
	seve := func() map[string]any {
		_, v := b.local("GET", u, nil)
		return cbts(v)["Sève"]
	}
	s := seve()
	if s["pv"] != 18.0 || len(s["a_saisir"].([]any)) != 4 || !slices.Contains(textes(s["inconnues"]), "v.esquive") {
		t.Fatalf("combattant : %v", s)
	}
	if val := s["valeurs"].(map[string]any); val["v.esquive"] != nil || val["mod.corps"] != nil || s["ressources"] != nil && len(s["ressources"].(map[string]any)) != 0 || len(s["attaques"].([]any)) != 0 {
		t.Fatalf("chiffres inventés : %v", s)
	}
	_, v = b.local("GET", u, nil)
	lame := cbts(v)["Automate"]["id"].(string)
	id := s["id"].(string)
	refus := func(quoi string, a map[string]any, mots ...string) {
		t.Helper()
		c, v := b.local("POST", u+"/actions", a)
		for _, x := range mots {
			if c < 400 || c >= 500 || !strings.Contains(fmt.Sprint(v["detail"]), x) {
				t.Fatalf("%s : %d %v, « %s » attendu", quoi, c, v["detail"], x)
			}
		}
	}
	agir := func(a map[string]any) {
		t.Helper()
		if c, v := b.local("POST", u+"/actions", a); c != 200 {
			t.Fatalf("%v : %d %v", a, c, v)
		}
	}
	refus("viser une esquive inconnue", coup(lame, id, 0, 12, "G", nil), "Esquive", "Sève", "Main")
	refus("tester une caractéristique inconnue", map[string]any{"type": "test", "id": id, "carac": "corps", "difficulte": 12, "nat": 8}, "Corps", "Sève")
	refus("rendre une ressource inconnue", map[string]any{"type": "ressource", "id": id, "cle": "aplomb", "valeur": 1}, "Aplomb", "Sève")
	agir(map[string]any{"type": "pv", "id": id, "valeur": 3, "sens": "degats"})

	// personne d'autre que le MJ ne le voit
	_, corps := b.joueurLibre("GET", "/api/joueur/etat", nil, false)
	if !strings.Contains(corps, "Sève") || strings.Contains(corps, "saisir") || strings.Contains(corps, "inconnues") {
		t.Fatalf("page des joueurs : %s", corps)
	}

	// un joueur complète sa feuille : le combat ne bouge pas ; le MJ l'enregistre : le combat suit
	tout := map[string]any{"carac": map[string]any{"corps": 4, "main": 3, "esprit": 2}, "ressources": map[string]any{"aplomb": jauge(2, 1)},
		"attaques": []any{map[string]any{"nom": "Masse", "type": "lame", "dm": "1d8"}}}
	if c, corps := b.joueurLibre("PUT", feuille, tout, true); c != 200 {
		t.Fatalf("feuille par le joueur : %d %s", c, corps)
	}
	if s := seve(); len(s["a_saisir"].([]any)) != 4 {
		t.Fatalf("un joueur a changé le combat : %v", s)
	}
	if c, v := b.local("PUT", feuille, tout); c != 200 {
		t.Fatalf("feuille par le MJ : %d %v", c, v)
	}
	complet := func(quoi string, pv float64) {
		t.Helper()
		s := seve()
		r, _ := s["ressources"].(map[string]any)
		if s["a_saisir"] != nil || s["inconnues"] != nil || s["pv"] != pv || s["valeurs"].(map[string]any)["v.esquive"] != 11.0 ||
			fmt.Sprint(r["flux"]) != "map[actuel:6 max:6]" || fmt.Sprint(r["aplomb"]) != "map[actuel:1 max:2]" || len(s["attaques"].([]any)) != 1 {
			t.Fatalf("%s : %v", quoi, s)
		}
	}
	complet("complété", 15)
	agir(coup(lame, id, 0, 12, "G", nil))
	agir(map[string]any{"type": "annuler"})
	agir(map[string]any{"type": "annuler"})
	complet("après « Annuler »", 18)
}

// L'écran de table et une perte hors combat : la ressource que la feuille n'a pas y est « à saisir ».
func TestTableASaisir(t *testing.T) {
	b, _ := bancReseau(t)
	camp := b.fiche("campagne", "Les Forges", map[string]any{"statut": "en cours"})
	pj, _ := feuilleSansCaracs(t, b, camp, "Sève")
	pack := strings.Replace(packEtincelles(t), `"budget":`, `"pertes": [{"cle": "effroi", "nom": "Effroi", "jet": "epreuve", "ressource": "aplomb", "valeur": "carac.esprit"}], "budget":`, 1)
	if c, v := b.local("POST", "/api/pack/import", pack); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	e, err := b.s.store.Lire(int64(pj))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range b.s.vieDe(e).Ressources {
		if !r.ASaisir || r.Actuel != 0 || r.Max != 0 {
			t.Fatalf("%s sur l'écran de table : %+v", r.Cle, r)
		}
	}
	c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/pertes", pj), map[string]any{"cle": "effroi", "montants": map[string]any{"reussite": "1", "echec": "1d4"}})
	if c != 422 || !strings.Contains(fmt.Sprint(v["detail"]), "Aplomb") {
		t.Fatalf("perte sans ressource : %d %v", c, v)
	}
}

// combatDeSeve : Sève, dont la feuille n'a que sa vie, contre un automate, sur ce pack.
func combatDeSeve(t *testing.T, b *banc, pk string, avant bool) (feuille, u string, cbt func(string) map[string]any) {
	t.Helper()
	camp := b.fiche("campagne", "Les Forges", map[string]any{"statut": "en cours"})
	pj, feuille := feuilleSansCaracs(t, b, camp, "Sève")
	importer := func() {
		if c, v := b.local("POST", "/api/pack/import", pk); c != 200 {
			t.Fatalf("pack : %d %v", c, v)
		}
	}
	if !avant {
		importer()
		if c, v := b.local("PUT", feuille, map[string]any{"ressources": map[string]any{"souffle": jauge(18)}}); c != 200 {
			t.Fatalf("la vie : %d %v", c, v)
		}
	}
	c, v := b.local("POST", "/api/combats", map[string]any{"nom": "À la fonderie"})
	if c != 201 {
		t.Fatalf("combat : %d %v", c, v)
	}
	u = fmt.Sprintf("/api/combats/%v", v["combat"].(map[string]any)["id"])
	for _, a := range []map[string]any{{"type": "ajouter", "kind": "pj", "ref_id": pj, "camp": "pj"}, {"type": "ajouter", "fiche": map[string]any{"nom": "Automate", "pv": 20}, "camp": "ennemi"}} {
		if c, v := b.local("POST", u+"/actions", a); c != 200 {
			t.Fatalf("%v : %d %v", a, c, v)
		}
	}
	if avant {
		importer()
	}
	return feuille, u, func(nom string) map[string]any {
		_, v := b.local("GET", u, nil)
		return cbts(v)[nom]
	}
}

// Une ressource donnée au combat seul ne range rien sur la feuille, où elle reste à saisir ; et une
// initiative inconnue ne se dit pas 0.
func TestCombatDonneSansFeuille(t *testing.T) {
	b, _ := bancReseau(t)
	feuille, u, cbt := combatDeSeve(t, b, packEtincelles(t), false)
	s := cbt("Sève")
	_, v := b.local("GET", u, nil)
	if j := fmt.Sprint(v["etat"].(map[string]any)["log"]); strings.Contains(j, "Sève** (initiative 0") || !strings.Contains(j, "initiative à saisir") {
		t.Errorf("journal : %s", j)
	}
	if o := textes(v["etat"].(map[string]any)["ordre"]); o[len(o)-1] != s["id"] {
		t.Errorf("une initiative inconnue passe devant : %v", o)
	}
	if c, v := b.local("POST", u+"/actions", map[string]any{"type": "modifier", "id": s["id"], "champs": map[string]any{"ressources": map[string]any{"aplomb": map[string]any{"actuel": 3, "max": 4}}}}); c != 200 {
		t.Fatalf("modifier : %d %v", c, v)
	}
	if r := fmt.Sprint(cbt("Sève")["ressources"]); !strings.Contains(r, "aplomb:map[actuel:3 max:4]") {
		t.Fatalf("combat : %s", r)
	}
	_, f := b.local("GET", feuille, nil)
	if !strings.Contains(fmt.Sprint(f["a_saisir"]), "ressource.aplomb") || f["ressources"].(map[string]any)["aplomb"] != nil {
		t.Errorf("la feuille a reçu une ressource sans maximum : %v, %v", f["a_saisir"], f["ressources"])
	}
}

// Un pack importé en plein combat : ce qu'il demande et que la feuille n'a pas y manque aussitôt, et ce
// que le MJ y saisit ensuite arrive dans le combat.
func TestPackImporteEnCombat(t *testing.T) {
	b, _ := bancReseau(t)
	desFixes(t)
	feuille, u, cbt := combatDeSeve(t, b, packEtincelles(t), true)
	s := cbt("Sève")
	if !slices.Contains(textes(s["inconnues"]), "carac.corps") || s["a_saisir"] == nil {
		t.Fatalf("rien n'est signalé : %v", s)
	}
	test := map[string]any{"type": "test", "id": s["id"], "carac": "corps", "difficulte": 12, "nat": 8}
	if c, v := b.local("POST", u+"/actions", test); c != 422 && c != 400 || !strings.Contains(fmt.Sprint(v["detail"]), "Corps") {
		t.Fatalf("test sur une valeur absente : %d %v", c, v)
	}
	pv := s["pv"]
	if c, v := b.local("PUT", feuille, map[string]any{"carac": map[string]any{"corps": 4, "main": 3, "esprit": 2}, "ressources": map[string]any{"souffle": jauge(18), "aplomb": jauge(2, 1)}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	s = cbt("Sève")
	if s["a_saisir"] != nil || s["inconnues"] != nil || s["pv"] != pv || s["valeurs"].(map[string]any)["v.esquive"] != 11.0 {
		t.Fatalf("complété : %v", s)
	}
	if c, v := b.local("POST", u+"/actions", test); c != 200 {
		t.Fatalf("test : %d %v", c, v)
	}
	if c, _ := b.local("POST", u+"/actions", map[string]any{"type": "annuler"}); c != 200 || cbt("Sève")["valeurs"].(map[string]any)["carac.corps"] != 4.0 {
		t.Errorf("« Annuler » perd la feuille : %v", cbt("Sève"))
	}
}

// Un état dont le bonus lit une valeur à saisir : le jet qu'il change est refusé, pas joué sans lui.
func TestEtatSurValeurASaisir(t *testing.T) {
	b, _ := bancReseau(t)
	desFixes(t)
	pk := strings.Replace(packEtincelles(t), `"-4"`, `"0 - carac.corps"`, 1)
	_, u, cbt := combatDeSeve(t, b, pk, false)
	id, lame := cbt("Sève")["id"].(string), cbt("Automate")["id"].(string)
	agir := func(a map[string]any) (int, string) {
		c, v := b.local("POST", u+"/actions", a)
		return c, fmt.Sprint(v["detail"])
	}
	for _, a := range []map[string]any{
		{"type": "modifier", "id": id, "champs": map[string]any{"valeurs": map[string]any{"v.esquive": 14}}},
		{"type": "modifier", "id": lame, "champs": map[string]any{"attaques": []any{map[string]any{"nom": "Pince", "type": "lame", "bonus": 5, "dm": "1d10"}}}},
	} {
		if c, d := agir(a); c != 200 {
			t.Fatalf("%v : %d %s", a, c, d)
		}
	}
	if c, d := agir(coup(lame, id, 0, 12, "G", nil)); c != 200 {
		t.Fatalf("esquive donnée : %d %s", c, d)
	}
	if c, d := agir(map[string]any{"type": "etat", "id": id, "etat": "Ébahi"}); c != 200 {
		t.Fatalf("état : %d %s", c, d)
	}
	if c, d := agir(coup(lame, id, 0, 12, "G", nil)); c < 400 || c >= 500 || !strings.Contains(d, "Corps") {
		t.Errorf("l'état est ignoré en silence : %d %s", c, d)
	}
}
