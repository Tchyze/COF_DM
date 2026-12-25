package serveur

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Un pack en d100 (exemples/veilleurs.json) de bout en bout : défense opposée, pertes en combat et depuis la
// feuille. Le joueur ne voit que sa ressource changer : ni défense, ni montant, ni jet du MJ, ni ce que
// coûte une créature ; l'afficheur n'en montre rien.
func TestCombatD100SansFuite(t *testing.T) {
	b, reg := bancServeur(t)
	desFixes(t) // d6 : 4, d100 : 51
	raw, err := os.ReadFile("../../exemples/veilleurs.json")
	if err != nil {
		t.Fatal(err)
	}
	mj, audit := b.connecter("meneur"), b.connecter("audit")
	ok := func(attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v, _ := b.proxy(m, u, corps, mj)
		if c != attendu {
			t.Fatalf("%s %s : %d %v", m, u, c, v)
		}
		return v
	}
	ok(200, "POST", "/api/pack/import", json.RawMessage(raw))
	pj := pjPartage(t, b, mj, "Maud")
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	ok(200, "PUT", url, map[string]any{"carac": map[string]any{"vigueur": 48, "doigte": 60, "tete": 50, "coeur": 45}, "ressources": map[string]any{"aubaine": jauge(3, 3)},
		"attaques": []any{map[string]any{"nom": "Gaffe", "type": "corps_a_corps", "dm": "1d6"}}})
	joueuse := joueurDe(t, b, reg, pj)

	// une créature : ses pertes se vérifient contre le pack, et une clé déjà rangée reste
	chose := map[string]any{"nom": "Chose du phare", "pv": 12, "valeurs": map[string]any{"comp.se_derober": 30, "comp.empoigner": 40},
		"attaques": []any{map[string]any{"nom": "Étreinte", "type": "corps_a_corps", "bonus": 40, "dm": "1d6"}},
		"pertes":   map[string]any{"effroi": map[string]any{"reussite": "0", "echec": "1d6+2", "fiasco": "777"}}}
	for _, faux := range []map[string]any{{"ennui": map[string]any{"echec": "1"}}, {"effroi": map[string]any{"panique": "1"}}, {"effroi": map[string]any{"echec": "beaucoup"}}} {
		x := map[string]any{"nom": "X", "pv": 1, "pertes": faux}
		if c, v, _ := b.proxy("POST", "/api/bestiaire", x, mj); c != 422 {
			t.Fatalf("pertes %v : %d %v", faux, c, v)
		}
	}
	monstre := ok(201, "POST", "/api/bestiaire", chose)["id"]

	// hors combat, depuis la feuille : 80 contre 45, raté ; 1d6+2 = 6
	u := fmt.Sprintf("/api/feuilles/%v/pertes", pj)
	corps := map[string]any{"cle": "effroi", "montants": map[string]any{"reussite": "0", "echec": "1d6+2", "fiasco": "777"}, "des": []int{80}}
	for qui, prep := range map[string]func(*http.Request){"joueuse": joueuse, "auditrice": audit} {
		if c, v, _ := b.proxy("POST", u, corps, prep); c != 403 {
			t.Fatalf("perte demandée par la %s : %d %v", qui, c, v)
		}
	}
	calme := func(v map[string]any) any { return res(v, "calme", "actuel") }
	v := ok(200, "POST", u, corps)
	if p := v["perte"].(map[string]any); calme(v) != 39.0 || p["perdu"] != 6.0 || p["reussi"] != false {
		t.Fatalf("perte : calme %v, %v", calme(v), p)
	}
	if v = ok(200, "POST", u, map[string]any{"cle": "effroi", "montants": map[string]any{"echec": "4"}, "des": []int{12}}); calme(v) != 39.0 {
		t.Fatalf("réussie, rien n'est perdu : %v", calme(v))
	}
	// un PJ à terre : le jet reste dit, pas la fin du combat fictif
	f := ok(200, "GET", url, nil)
	f["ressources"].(map[string]any)["sante"] = jauge(10, 0)
	ok(200, "PUT", url, f)
	if v = ok(200, "POST", u, map[string]any{"cle": "effroi", "montants": map[string]any{"echec": "0"}, "des": []int{80}}); !strings.Contains(v["message"].(string), "Effroi de") {
		t.Fatalf("message d'une perte à 0 PV : %v", v["message"])
	}
	f = ok(200, "GET", url, nil)
	f["ressources"].(map[string]any)["sante"] = jauge(10, 10)
	ok(200, "PUT", url, f)
	for quoi, x := range map[string]map[string]any{"perte inconnue": {"cle": "ennui"}, "palier inconnu": {"cle": "effroi", "montants": map[string]any{"panique": "1"}},
		"dé impossible": {"cle": "effroi", "des": []int{101}}, "variante inconnue": {"cle": "effroi", "variantes": []string{"rien"}}} {
		if c, _, _ := b.proxy("POST", u, x, mj); c != 422 {
			t.Fatalf("%s : %d", quoi, c)
		}
	}

	// en combat
	camp := ok(201, "POST", "/api/entites", map[string]any{"type": "campagne", "nom": "Le phare", "data": map[string]any{"statut": "en cours"}})["id"]
	renc := ok(201, "POST", "/api/entites", map[string]any{"type": "rencontre", "nom": "Dans l'escalier", "data": map[string]any{"campagne": camp,
		"adversaires": []any{map[string]any{"monstre": monstre, "nom": "Chose du phare", "qte": 1}}}})["id"]
	id := ok(201, "POST", "/api/combats", map[string]any{"rencontre": renc, "pj": []any{pj}})["combat"].(map[string]any)["id"]
	uc := fmt.Sprintf("/api/combats/%v", id)
	agir := func(a map[string]any) map[string]any {
		t.Helper()
		return ok(200, "POST", uc+"/actions", a)["etat"].(map[string]any)
	}
	l := cbts(ok(200, "GET", uc, nil))
	maud, bete := l["Maud"]["id"].(string), l["Chose du phare"]["id"].(string)
	if x := l["Chose du phare"]["pertes"].(map[string]any)["effroi"].(map[string]any); x["fiasco"] != "777" {
		t.Fatalf("pertes de la créature en combat : %v", x)
	}
	// la gaffe : 30 (empoigner) réussit sur 12, nette ; la chose rate sa dérobade (90 contre 30)
	e := agir(coup(maud, bete, 0, 12, "G", map[string]any{"nat_opp": 90, "defense": "derobade"}))
	if r := e["resultat"].(map[string]any); r["palier"] != "Réussite nette" || r["final"] != 4.0 || r["defense"].(map[string]any)["nom"] != "Dérobade" {
		t.Fatalf("gaffe : %v", r)
	}
	e = agir(map[string]any{"type": "perte", "cle": "effroi", "cibles": []string{maud}, "montants": map[string]any{"echec": "1d6+2", "fiasco": "777"}, "saisies": map[string]any{maud: []int{99}}})
	if x := e["serie"].(map[string]any)["lignes"].([]any)[0].(map[string]any); x["perdu"] != 39.0 || x["montant"] != "777" {
		t.Fatalf("fiasco : %v", x)
	}
	if v := ok(200, "GET", url, nil); calme(v) != 0.0 {
		t.Fatalf("report sur la feuille : %v", calme(v))
	}

	// la joueuse : sa ressource, et rien d'autre
	fuite := regexp.MustCompile(`[^.\d]777\b|1d6\+2|"pertes"|"perte"|"serie"|"defenses?"|derobade|"degats_jet"|"montant|"localisation"|"jets"|Hantise|hantise`)
	for _, route := range []string{url, "/api/pack", "/api/joueur/etat", "/api/joueur/fins", "/api/joueur/notifications"} {
		c, v, _ := b.proxy("GET", route, nil, joueuse)
		x := toJSON(v)
		if c != 200 || fuite.MatchString(x) {
			t.Errorf("GET %s : %d, fuite « %s » : %.400s", route, c, fuite.FindString(x), x)
		}
		if route == url && calme(v) != 0.0 {
			t.Errorf("la joueuse doit voir son calme : %v", calme(v))
		}
	}
	for _, route := range []string{uc, fmt.Sprintf("/api/bestiaire/%v", monstre), "/api/journal"} {
		if c, _, _ := b.proxy("GET", route, nil, joueuse); c != 403 {
			t.Errorf("GET %s par la joueuse : %d", route, c)
		}
	}
	afficheurSansFuite(t, e, fuite)

	// « Annuler » rend ce qui a été perdu, feuille comprise
	ok(200, "POST", uc+"/actions", map[string]any{"type": "annuler"})
	if v := ok(200, "GET", url, nil); calme(v) != 39.0 {
		t.Fatalf("après « Annuler » : %v", calme(v))
	}
	// une perte faite depuis la feuille se reporte sur le combat en cours
	ok(200, "POST", u, map[string]any{"cle": "effroi", "montants": map[string]any{"echec": "9"}, "des": []int{80}})
	if x := cbts(ok(200, "GET", uc, nil))["Maud"]["ressources"].(map[string]any)["calme"].(map[string]any); x["actuel"] != 30.0 {
		t.Fatalf("combat après une perte depuis la feuille : %v", x)
	}
}

// afficheurSansFuite : ce que la fenêtre de la table tire de cet état (frontend/js/afficheur-vue.js), sous node.
func afficheurSansFuite(t *testing.T, etat map[string]any, fuite *regexp.Regexp, visibles ...string) {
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
	module := filepath.Join(t.TempDir(), "vue.mjs")
	src = append(src, `
const st = JSON.parse(process.argv[2]);
const visibles = process.argv.slice(3).map(cle => ({ cle, nom: cle }));
console.log(JSON.stringify(vueOrdre(st, visibles)));
`...)
	if err := os.WriteFile(module, src, 0o644); err != nil {
		t.Fatal(err)
	}
	vu, err := exec.Command(node, append([]string{module, toJSON(etat)}, visibles...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("afficheur : %v\n%s", err, vu)
	}
	if !strings.Contains(string(vu), "Chose du phare") || fuite.Match(vu) || strings.Contains(string(vu), "calme") {
		t.Fatalf("afficheur : fuite « %s » : %s", fuite.Find(vu), vu)
	}
}
