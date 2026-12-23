package serveur

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// La preuve d'ouverture : un pack en d20 qui ne partage aucune clé avec la famille COF (vie, défense,
// ressources, attaques, réduction en pourcentage, critique sur les seuls dés) mène un combat du
// lancement au bilan, par l'API. La page des joueurs et l'afficheur n'en laissent rien fuir.
func TestCombatHorsCOF(t *testing.T) {
	b, _ := bancReseau(t)
	desFixes(t) // d8 : 5, d10 : 6
	raw, err := os.ReadFile("testdata/etincelles.json")
	if err != nil {
		t.Fatal(err)
	}
	if c, v := b.local("POST", "/api/pack/import", string(raw)); c != 200 {
		t.Fatalf("pack : %d %v", c, v)
	}
	b.local("POST", "/api/acces/mdp", map[string]any{"nouveau": "dragon-vert"})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	creer := func(nom string, m map[string]any) float64 {
		m["nom"] = nom
		c, v := b.local("POST", "/api/bestiaire", m)
		if c != 201 {
			t.Fatalf("%s : %d %v", nom, c, v)
		}
		return v["id"].(float64)
	}
	automate := creer("Automate", map[string]any{"pv": 20, "valeurs": map[string]any{"v.esquive": 14, "v.allant": 6, "champ.blindage": 50},
		"attaques": []any{map[string]any{"nom": "Pince", "type": "lame", "bonus": 5, "dm": "1d10+2"}}})
	guetteur := creer("Guetteur tapi", map[string]any{"pv": 7, "valeurs": map[string]any{"v.esquive": 9, "v.allant": 2}})
	camp := b.fiche("campagne", "Les Forges", map[string]any{"statut": "en cours"})
	seve := b.fiche("pj", "Sève", map[string]any{"campagne": camp, "statut": "actif", "niveau": 2})
	feuille := fmt.Sprintf("/api/entites/%v/feuille", seve)
	if c, v := b.local("PUT", feuille, map[string]any{"carac": map[string]any{"corps": 4, "main": 3, "esprit": 2}, "champs": map[string]any{"dette": 77},
		"ressources": map[string]any{"souffle": jauge(18), "aplomb": jauge(2, 2)},
		"voies":      []any{map[string]any{"nom": "Art du fil", "rang": 1, "capacites": []any{"Trait vif"}}},
		"attaques":   []any{map[string]any{"nom": "Masse", "type": "lame", "dm": "1d8"}, map[string]any{"nom": "Arc", "type": "tir", "dm": "1d6"}}}); c != 200 {
		t.Fatalf("feuille : %d %v", c, v)
	}
	renc := b.fiche("rencontre", "À la fonderie", map[string]any{"campagne": camp, "adversaires": []any{
		map[string]any{"monstre": automate, "nom": "Automate", "qte": 1}, map[string]any{"monstre": guetteur, "nom": "Guetteur tapi", "qte": 1}}})
	c, v := b.local("POST", "/api/combats", map[string]any{"rencontre": renc})
	if c != 201 {
		t.Fatalf("lancement : %d %v", c, v)
	}
	u := fmt.Sprintf("/api/combats/%v", v["combat"].(map[string]any)["id"])
	etat := func() map[string]any {
		_, v := b.local("GET", u, nil)
		return v
	}
	lus := cbts(etat())
	id := map[string]any{}
	for nom, c := range lus {
		id[nom] = c["id"]
	}
	if x := lus["Sève"]; x["pv"] != 18.0 || x["valeurs"].(map[string]any)["v.esquive"] != 11.0 {
		t.Fatalf("combattant du PJ : %v", x)
	}
	if o := etat()["etat"].(map[string]any)["ordre"].([]any); o[0] != id["Sève"] || o[1] != id["Automate"] {
		t.Fatalf("ordre : %v", o)
	}
	agir := func(code int, a map[string]any) map[string]any {
		t.Helper()
		c, v := b.local("POST", u+"/actions", a)
		if c != code {
			t.Fatalf("%v : %d %v, attendu %d", a, c, v, code)
		}
		e, _ := etat()["etat"].(map[string]any)
		r, _ := e["resultat"].(map[string]any)
		return r
	}
	frappe := func(att, cible string, idx, nat int, act string, plus map[string]any) map[string]any {
		return coup(id[att].(string), id[cible].(string), idx, nat, act, plus)
	}
	voir := func(quoi string, r map[string]any, palier string, final any, souffle map[string]float64) {
		t.Helper()
		if r["palier"] != palier || r["final"] != final {
			t.Fatalf("%s : %v, %v DM ; attendu %s, %v", quoi, r["palier"], r["final"], palier, final)
		}
		l := cbts(etat())
		for nom, n := range souffle {
			if l[nom]["pv"] != n {
				t.Fatalf("%s : %s à %v, attendu %v", quoi, nom, l[nom]["pv"], n)
			}
		}
	}
	reste := func(cle string, n float64) {
		t.Helper()
		if r := cbts(etat())["Sève"]["ressources"].(map[string]any)[cle].(map[string]any); r["actuel"] != n {
			t.Fatalf("%s : %v, attendu %v", cle, r, n)
		}
	}
	appliquer := func(n int) map[string]any { return map[string]any{"type": "appliquer_dm", "valeur": n} }

	agir(200, map[string]any{"type": "modifier", "id": id["Guetteur tapi"], "champs": map[string]any{"cache": true}})
	// 1. un coup porté : 12 + 6 contre 14 ; 1d8+4 = 9, la moitié passe
	voir("coup", agir(200, frappe("Sève", "Automate", 0, 12, "A", nil)), "Porté", 4.0, nil)
	voir("coup appliqué", agir(200, appliquer(4)), "Porté", 4.0, map[string]float64{"Automate": 16})
	// 2. le budget du pack : une attaque et un mouvement, pas deux attaques
	if c, _ := b.local("POST", u+"/actions", frappe("Sève", "Automate", 0, 12, "A", nil)); c < 400 || c >= 500 {
		t.Fatalf("deuxième attaque du tour : %d", c)
	}
	// 3. le palier fort double les dés, pas le bonus : 5 × 2 + 4 = 14
	voir("éclat", agir(200, frappe("Sève", "Automate", 0, 19, "G", nil)), "Éclat", 7.0, nil)
	agir(200, appliquer(7))
	// 4. un raté rattrapé par la dépense du pack ; un échec du dé ne se rattrape pas
	voir("manqué", agir(200, frappe("Sève", "Automate", 0, 7, "G", nil)), "Manqué", nil, map[string]float64{"Automate": 9})
	voir("sursaut", agir(200, map[string]any{"type": "depense", "cle": "sursaut"}), "Porté", 4.0, nil)
	reste("aplomb", 1)
	agir(200, appliquer(4))
	if r := agir(200, frappe("Sève", "Automate", 0, 2, "G", nil)); r["palier"] != "Bourde" || r["permises"] != nil {
		t.Fatalf("bourde : %v", r)
	}
	if c, _ := b.local("POST", u+"/actions", map[string]any{"type": "depense", "cle": "sursaut"}); c < 400 || c >= 500 {
		t.Fatalf("dépense sur une bourde : %d", c)
	}
	// 5. un état du pack abaisse ce que vise l'attaque : 4 + 6 = 10 contre 14 − 4
	agir(200, map[string]any{"type": "etat", "id": id["Automate"], "etat": "Ébahi", "duree": 1})
	if r := agir(200, frappe("Sève", "Automate", 0, 4, "G", nil)); r["seuil"] != 10.0 || r["palier"] != "Porté" {
		t.Fatalf("contre un ébahi : %v", r)
	}
	agir(200, map[string]any{"type": "ignorer_dm"})
	agir(200, map[string]any{"type": "retirer_etat", "id": id["Automate"], "etat": "Ébahi"})
	// 6. l'épreuve du pack
	agir(200, map[string]any{"type": "test", "id": id["Sève"], "carac": "corps", "difficulte": 12, "nat": 8})
	if x := etat()["etat"].(map[string]any)["test"].(map[string]any); x["reussi"] != true {
		t.Fatalf("épreuve : %v", x)
	}
	// 7. l'automate rend les coups : 10 + 5 contre 11 ; 1d10+2 = 8, sans blindage
	agir(200, map[string]any{"type": "suivant"})
	voir("pince", agir(200, frappe("Automate", "Sève", 0, 10, "A", nil)), "Porté", 8.0, nil)
	agir(200, appliquer(8))

	// ce que voient les joueurs, en plein combat
	fuites := []string{"Guetteur", "souffle", "flux", "aplomb", "esquive", "allant", "blindage", "bras", `"pv`, `"valeurs"`, `"ressources"`, `"attaques"`, "dette"}
	_, corps := b.joueurLibre("GET", "/api/joueur/etat", nil, false)
	if !strings.Contains(corps, "Automate") {
		t.Fatalf("combat absent de la page des joueurs : %s", corps)
	}
	for _, x := range fuites {
		if strings.Contains(corps, x) {
			t.Fatalf("la page des joueurs laisse voir %s : %s", x, corps)
		}
	}
	for _, route := range []string{feuille, "/api/pack", "/api/joueur/pj"} {
		if c, corps := b.joueurLibre("GET", route, nil, false); c != 200 || strings.Contains(corps, "dette") || strings.Contains(corps, "Dette") {
			t.Fatalf("GET %s par un joueur : %d %s", route, c, corps)
		}
	}
	for _, route := range []string{u, "/api/combats", fmt.Sprintf("/api/bestiaire/%v", automate)} {
		if c, _ := b.joueurLibre("GET", route, nil, false); c != 401 {
			t.Fatalf("GET %s par un joueur : %d", route, c)
		}
	}
	afficheurHorsCOF(t, etat()["etat"], b)

	// 8. la capacité du pack : 7 + 5 contre 14 − 2, 2 flux ; 2d8 = 10, moitié
	var trait any
	for _, a := range cbts(etat())["Sève"]["actives"].([]any) {
		if x := a.(map[string]any); x["nom"] == "Trait vif" {
			trait = x["cle"]
		}
	}
	voir("trait vif", agir(200, frappe("Sève", "Automate", 1, 7, "G", map[string]any{"capacite": trait, "cout": map[string]any{"flux": 2}, "dm": "2d8"})), "Porté", 5.0, nil)
	reste("flux", 4)
	voir("dernier coup", agir(200, appliquer(5)), "Porté", 5.0, map[string]float64{"Automate": 0, "Sève": 10})

	// 9. la fin : le bilan, et la feuille qui garde ce qui reste
	agir(200, map[string]any{"type": "terminer"})
	e := etat()["etat"].(map[string]any)
	if e["termine"] != true || e["recap"] == nil {
		t.Fatalf("fin : %v, bilan %v", e["termine"], e["recap"])
	}
	if bilan, _ := json.Marshal(e["recap"]); !strings.Contains(string(bilan), "Sève") {
		t.Fatalf("bilan : %s", bilan)
	}
	_, f := b.local("GET", feuille, nil)
	r := f["ressources"].(map[string]any)
	for cle, n := range map[string]float64{"souffle": 10, "flux": 4, "aplomb": 1} {
		if x := r[cle].(map[string]any); x["actuel"] != n {
			t.Fatalf("feuille, %s : %v, attendu %v", cle, x, n)
		}
	}
}

// afficheurHorsCOF : ce que la fenêtre de la table tire de l'état complet (frontend/js/afficheur-vue.js), sous node.
func afficheurHorsCOF(t *testing.T, etat any, b *banc) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node introuvable en CI : l'afficheur ne serait pas vérifié")
		}
		return
	}
	src, err := os.ReadFile("../../frontend/js/afficheur-vue.js")
	if err != nil {
		t.Fatal(err)
	}
	_, p := b.local("GET", "/api/pack", nil)
	donnees, _ := json.Marshal(map[string]any{"etat": etat, "afficheur": p["combat"].(map[string]any)["afficheur"]})
	dir := t.TempDir()
	module := filepath.Join(dir, "afficheur-vue.mjs")
	for f, x := range map[string][]byte{module: src, filepath.Join(dir, "etat.json"): donnees} {
		if err := os.WriteFile(f, x, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	chemin := filepath.ToSlash(module)
	if !strings.HasPrefix(chemin, "/") {
		chemin = "/" + chemin // Windows : file:///C:/…
	}
	if sortie, err := exec.Command(node, "testdata/hors_cof.mjs", "file://"+chemin, filepath.Join(dir, "etat.json")).CombinedOutput(); err != nil {
		t.Fatalf("afficheur : %v\n%s", err, sortie)
	}
}
