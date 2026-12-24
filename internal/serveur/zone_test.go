package serveur

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Effets de zone (projet 20), sur le pack inventé des lanternes : ce que le bestiaire refuse et garde, une
// attaque de zone sur deux PJ et leurs feuilles, « Annuler », la capacité « Brasier », et rien de la zone
// hors des écrans du MJ. Dés au milieu : d6 4, d20 11.
func TestZoneBoutEnBout(t *testing.T) {
	b, reg := bancServeur(t)
	desFixes(t)
	raw, err := os.ReadFile("../../exemples/lanternes.json")
	if err != nil {
		t.Fatal(err)
	}
	mj := b.connecter("meneur")
	ok := func(attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v, _ := b.proxy(m, u, corps, mj)
		if c != attendu {
			t.Fatalf("%s %s : %d %v", m, u, c, v)
		}
		return v
	}
	ok(200, "POST", "/api/pack/import", json.RawMessage(raw))
	maud, noe := pjPartage(t, b, mj, "Maud"), pjPartage(t, b, mj, "Noé")
	feuille := func(pj float64) string { return fmt.Sprintf("/api/entites/%v/feuille", pj) }
	ok(200, "PUT", fmt.Sprintf("/api/entites/%v", maud), map[string]any{"data": map[string]any{"statut": "actif", "niveau": 8, "profil": "Allumeuse"}})
	ok(200, "PUT", feuille(maud), map[string]any{"ressources": map[string]any{"vie": jauge(30, 30), "huile_2": jauge(2, 2)},
		"voies": []any{map[string]any{"nom": "Parler aux flammes", "ref": "lanternes-flamme", "origine": "savoir_faire", "rang": 4}}})
	ok(200, "PUT", feuille(noe), map[string]any{"ressources": map[string]any{"vie": jauge(30, 30)}})
	vie := func(pj float64) float64 {
		t.Helper()
		return res(ok(200, "GET", feuille(pj), nil), "vie", "actuel").(float64)
	}
	joueuse := joueurDe(t, b, reg, maud)

	zone := map[string]any{"cibles_max": 2, "jet": "commun", "degats": "commun", "sauvegarde": "souffle", "difficulte": "7777", "si_reussie": "tenace"}
	chose := func(z map[string]any) map[string]any {
		return map[string]any{"nom": "Chose du phare", "pv": 40, "valeurs": map[string]any{"v.defense": 5},
			"attaques": []any{map[string]any{"nom": "Ressac", "type": "melee", "bonus": 40, "dm": "1d6", "type_degats": "choc", "zone": z}}}
	}
	for _, faux := range []map[string]any{{"cibles_max": 0}, {"cibles_max": 21}, {"jet": "ensemble"}, {"sauvegarde": "nulle", "difficulte": "1"},
		{"sauvegarde": "souffle"}, {"difficulte": "1"}, {"sauvegarde": "souffle", "difficulte": "cible.v.defense"},
		{"sauvegarde": "souffle", "difficulte": "1", "si_reussie": "double"}} {
		if c, v, _ := b.proxy("POST", "/api/bestiaire", chose(faux), mj); c != 422 {
			t.Fatalf("%v : %d %v", faux, c, v)
		}
	}
	monstre := ok(201, "POST", "/api/bestiaire", chose(zone))["id"]

	camp := ok(201, "POST", "/api/entites", map[string]any{"type": "campagne", "nom": "Le phare", "data": map[string]any{"statut": "en cours"}})["id"]
	renc := ok(201, "POST", "/api/entites", map[string]any{"type": "rencontre", "nom": "Dans l'escalier", "data": map[string]any{"campagne": camp,
		"adversaires": []any{map[string]any{"monstre": monstre, "nom": "Chose du phare", "qte": 1}}}})["id"]
	id := ok(201, "POST", "/api/combats", map[string]any{"rencontre": renc, "pj": []any{maud, noe}})["combat"].(map[string]any)["id"]
	uc := fmt.Sprintf("/api/combats/%v", id)
	l := cbts(ok(200, "GET", uc, nil))
	m, n, bete := l["Maud"]["id"].(string), l["Noé"]["id"].(string), l["Chose du phare"]["id"].(string)

	souffle := map[string]any{"type": "attaque", "att": bete, "cibles": []any{m, n}, "attaque": 0, "act": "G"}
	e := ok(200, "POST", uc+"/actions", souffle)["etat"].(map[string]any)
	z, _ := e["zone"].(map[string]any)
	lignes, _ := z["cibles"].([]any)
	if e["resultat"] != nil || len(lignes) != 2 || lignes[0].(map[string]any)["final"] != 4.0 || z["sauvegarde"].(map[string]any)["difficulte"] != 7777.0 {
		t.Fatalf("zone : %s", toJSON(e["zone"]))
	}
	fuite := regexp.MustCompile(`\b7777\b|"zone"|"cibles_max"|si_reussie|degats_parts|jet_commun`)
	sansFuite := func() {
		t.Helper()
		for _, route := range []string{"/api/joueur/etat", "/api/joueur/fins", "/api/joueur/notifications", fmt.Sprintf("/api/pack/parcours?pj=%v", maud), feuille(maud)} {
			c, v, _ := b.proxy("GET", route, nil, joueuse)
			x := toJSON(v)
			if strings.HasPrefix(route, "/api/pack/parcours") && !strings.Contains(x, "Brasier") {
				t.Fatalf("parcours du joueur sans la capacité : %.200s", x)
			}
			if c != 200 || fuite.MatchString(x) {
				t.Errorf("GET %s : %d, fuite « %s » : %.400s", route, c, fuite.FindString(x), x)
			}
		}
		if c, _, _ := b.proxy("GET", uc, nil, joueuse); c != http.StatusForbidden {
			t.Errorf("combat lu par la joueuse : %d", c)
		}
	}
	sansFuite()
	afficheurSansFuite(t, e, fuite)

	e = ok(200, "POST", uc+"/actions", map[string]any{"type": "appliquer_dm"})["etat"].(map[string]any)
	if vie(maud) != 26 || vie(noe) != 26 {
		t.Fatalf("feuilles après la zone : %v %v", vie(maud), vie(noe))
	}
	sansFuite()
	afficheurSansFuite(t, e, fuite)
	ok(200, "POST", uc+"/actions", map[string]any{"type": "annuler"})
	if vie(maud) != 30 || vie(noe) != 30 {
		t.Fatalf("feuilles après « Annuler » : %v %v", vie(maud), vie(noe))
	}
	// refus : une cible inconnue n'entame rien
	if c, v, _ := b.proxy("POST", uc+"/actions", map[string]any{"type": "attaque", "att": bete, "cibles": []any{m, "zzz"}, "attaque": 0}, mj); c != 422 {
		t.Fatalf("cible inconnue : %d %v", c, v)
	}

	// « Brasier » : une capacité de zone sans jet d'attaque : sa sauvegarde la fait attendre, puis elle est rendue
	l = cbts(ok(200, "GET", uc, nil))
	var brasier string
	actives, _ := l["Maud"]["actives"].([]any)
	for _, a := range actives {
		if a := a.(map[string]any); a["nom"] == "Brasier" {
			brasier = a["cle"].(string)
		}
	}
	e = ok(200, "POST", uc+"/actions", map[string]any{"type": "capacite", "id": m, "capacite": brasier, "cibles": []any{bete, n}, "dm": "3d6"})["etat"].(map[string]any)
	if z, _ = e["zone"].(map[string]any); z["applique"] != false || vie(noe) != 30 {
		t.Fatalf("Brasier n'attend pas : %s, vie %v", toJSON(e["zone"]), vie(noe))
	}
	sansFuite()
	afficheurSansFuite(t, e, fuite)
	e = ok(200, "POST", uc+"/actions", map[string]any{"type": "appliquer_dm"})["etat"].(map[string]any)
	if z, _ = e["zone"].(map[string]any); z["applique"] != true || vie(noe) >= 30 {
		t.Fatalf("Brasier : %s, vie %v", toJSON(e["zone"]), vie(noe))
	}
	ok(200, "POST", uc+"/actions", map[string]any{"type": "annuler"})
	if vie(noe) != 30 {
		t.Fatalf("Brasier annulé : %v", vie(noe))
	}

	// le pack perd la sauvegarde et le mode : la zone reste, signalée ; une clé changée est vérifiée
	var p map[string]any
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	combat := p["combat"].(map[string]any)
	combat["sauvegardes"] = combat["sauvegardes"].([]any)[:1]
	s := regexp.MustCompile(`"zone":\{[^{}]*\},?`).ReplaceAllString(toJSON(p), "")
	s = strings.ReplaceAll(s, ",}", "}")
	ok(200, "POST", "/api/pack/import?confirmer=1", json.RawMessage(s))
	x := ok(200, "GET", fmt.Sprintf("/api/bestiaire/%v", monstre), nil)
	if i := toJSON(x["inconnues"]); !strings.Contains(i, "zone.sauvegarde.souffle") {
		t.Errorf("inconnues du monstre : %s", toJSON(x))
	}
	x["notes"] = "revu"
	ok(200, "PUT", fmt.Sprintf("/api/bestiaire/%v", monstre), x)
	x = ok(200, "GET", fmt.Sprintf("/api/bestiaire/%v", monstre), nil)
	if !strings.Contains(toJSON(x["attaques"]), `"sauvegarde":"souffle"`) {
		t.Errorf("zone perdue : %s", toJSON(x))
	}
	x["attaques"].([]any)[0].(map[string]any)["zone"].(map[string]any)["difficulte"] = "7778"
	ok(422, "PUT", fmt.Sprintf("/api/bestiaire/%v", monstre), x)
}
