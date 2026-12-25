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

// Types de dégâts et résistances (projet 21), sur le pack inventé des lanternes : ce que la feuille rend,
// ce que le bestiaire refuse et garde, le combat, et rien de la résistance d'un adversaire hors des écrans
// du MJ. Dés au milieu : d6 4, d8 5, d20 11.
func TestCombatDegatsSansFuite(t *testing.T) {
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
	pj := pjPartage(t, b, mj, "Maud")
	url := fmt.Sprintf("/api/entites/%v/feuille", pj)
	f := ok(200, "PUT", url, map[string]any{"ressources": map[string]any{"vie": jauge(30, 30)},
		"resistances": []any{map[string]any{"type": "choc", "mode": "amorti", "valeur": 3}, map[string]any{"type": "choc", "mode": "amorti", "valeur": 1},
			map[string]any{"type": "poix", "mode": "amorti", "valeur": 9}},
		"resistances_effectives": []any{map[string]any{"type": "suie", "mode": "insensible", "valeur": 0}},
		"attaques":               []any{map[string]any{"nom": "Gaffe", "type": "melee", "dm": "1d6", "parts": []any{map[string]any{"dm": "1d8", "type_degats": "suie"}}}}})
	// la plus grande valeur, l'inconnu sans effet mais gardé, rien lu de l'écran
	if x := toJSON(f["resistances_effectives"]); x != `[{"mode":"amorti","type":"choc","valeur":3}]` {
		t.Fatalf("résistances effectives : %s", x)
	}
	if x := toJSON(f["inconnues"]); !strings.Contains(x, "resiste.poix.amorti") {
		t.Fatalf("inconnues : %s", x)
	}
	joueuse := joueurDe(t, b, reg, pj)
	// ce que le pack ne déclare pas ne part pas chez elle, et ce qu'elle enregistre ne le perd pas
	ok(200, "PUT", "/api/joueurs/edition", map[string]any{"active": true})
	c, vue, _ := b.proxy("GET", url, nil, joueuse)
	if x := toJSON(vue); c != 200 || strings.Contains(x, "poix") || !strings.Contains(x, `"resistances_effectives":[{"mode":"amorti","type":"choc","valeur":3}]`) {
		t.Fatalf("feuille de la joueuse : %d %s", c, x)
	}
	if c, v, _ := b.proxy("PUT", url, vue, joueuse); c != 200 {
		t.Fatalf("feuille écrite par la joueuse : %d %v", c, v)
	}
	if x := toJSON(ok(200, "GET", url, nil)["resistances"]); !strings.Contains(x, `{"mode":"amorti","type":"poix","valeur":9}`) || !strings.Contains(x, `"choc"`) {
		t.Fatalf("résistances gardées : %s", x)
	}

	chose := map[string]any{"nom": "Chose du phare", "pv": 40, "valeurs": map[string]any{"v.defense": 5},
		"attaques": []any{map[string]any{"nom": "Étreinte", "type": "melee", "bonus": 4, "dm": "1d6", "type_degats": "choc",
			"parts": []any{map[string]any{"dm": "1d6", "type_degats": "braise"}}}},
		"resistances": []any{map[string]any{"type": "suie", "mode": "amorti", "valeur": 777}, map[string]any{"type": "entaille", "mode": "tenace"}}}
	for _, faux := range []map[string]any{
		{"resistances": []any{map[string]any{"type": "poix", "mode": "amorti", "valeur": 1}}},
		{"resistances": []any{map[string]any{"type": "choc", "mode": "double", "valeur": 1}}},
		{"attaques": []any{map[string]any{"nom": "X", "type_degats": "poix"}}},
		{"attaques": []any{map[string]any{"nom": "X", "parts": []any{map[string]any{"dm": "1", "type_degats": "poix"}}}}},
	} {
		x := map[string]any{"nom": "X", "pv": 1}
		for k, v := range faux {
			x[k] = v
		}
		if c, v, _ := b.proxy("POST", "/api/bestiaire", x, mj); c != 422 {
			t.Fatalf("%v : %d %v", faux, c, v)
		}
	}
	monstre := ok(201, "POST", "/api/bestiaire", chose)["id"]

	camp := ok(201, "POST", "/api/entites", map[string]any{"type": "campagne", "nom": "Le phare", "data": map[string]any{"statut": "en cours"}})["id"]
	renc := ok(201, "POST", "/api/entites", map[string]any{"type": "rencontre", "nom": "Dans l'escalier", "data": map[string]any{"campagne": camp,
		"adversaires": []any{map[string]any{"monstre": monstre, "nom": "Chose du phare", "qte": 1}}}})["id"]
	id := ok(201, "POST", "/api/combats", map[string]any{"rencontre": renc, "pj": []any{pj}})["combat"].(map[string]any)["id"]
	uc := fmt.Sprintf("/api/combats/%v", id)
	l := cbts(ok(200, "GET", uc, nil))
	maud, bete := l["Maud"]["id"].(string), l["Chose du phare"]["id"].(string)
	e := ok(200, "POST", uc+"/actions", coup(maud, bete, 0, 15, "G"))["etat"].(map[string]any)
	// entaille (défaut de la mêlée) : 4 + mod, tenace ; suie : 5 - 777, plancher 0
	r := e["resultat"].(map[string]any)
	parts, _ := r["degats_parts"].([]any)
	if r["type_degats"] != "entaille" || len(parts) != 2 || parts[1].(map[string]any)["apres"] != 0.0 || parts[1].(map[string]any)["brut"] != 5.0 {
		t.Fatalf("gaffe : %v", r)
	}

	fuite := regexp.MustCompile(`777|"resistances"|degats_parts|[Tt]enace|"modes"|"apres"`)
	heures := regexp.MustCompile(`"(le|quand|modifie)":[0-9.e+]+`) // une heure peut contenir ces chiffres par hasard
	for _, route := range []string{"/api/joueur/etat", "/api/joueur/fins", "/api/joueur/notifications"} {
		c, v, _ := b.proxy("GET", route, nil, joueuse)
		if x := heures.ReplaceAllString(toJSON(v), ""); c != 200 || fuite.MatchString(x) {
			t.Errorf("GET %s : %d, fuite « %s » : %.400s", route, c, fuite.FindString(x), x)
		}
	}
	for _, route := range []string{uc, fmt.Sprintf("/api/bestiaire/%v", monstre), "/api/journal", "/api/export/obsidian?secrets=0"} {
		if c, _, _ := b.proxy("GET", route, nil, joueuse); c != http.StatusForbidden {
			t.Errorf("GET %s par la joueuse : %d", route, c)
		}
	}
	// le pack des joueurs : les noms des types et des modes, jamais les formules
	_, v, _ := b.proxy("GET", "/api/pack", nil, joueuse)
	paquet, _ := v["pack"].(map[string]any)
	if paquet == nil {
		paquet = v
	}
	combat, _ := paquet["combat"].(map[string]any)
	if x := toJSON(combat); !strings.Contains(x, "Tenace") || strings.Contains(x, "degats") && strings.Contains(x, "div(") {
		t.Errorf("combat du pack des joueurs : %s", x)
	}
	// sa feuille : ses résistances, pas celles de l'adversaire
	_, f, _ = b.proxy("GET", url, nil, joueuse)
	if x := heures.ReplaceAllString(toJSON(f), ""); strings.Contains(x, "777") || !strings.Contains(x, "resistances_effectives") {
		t.Errorf("feuille de la joueuse : %s", x)
	}
	afficheurSansFuite(t, e, fuite)

	// le pack perd ses types : ce qui est rangé reste, signalé et sans effet
	var p map[string]any
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p["combat"].(map[string]any)["modes_degats"] = []any{map[string]any{"cle": "tenace", "nom": "Tenace", "formule": "div(degats, 2)"}}
	s := toJSON(p)
	s = regexp.MustCompile(`\{"cible":"resiste\.[a-z_.]+","valeur":"[^"]*"\},?|,\{"cible":"resiste\.[a-z_.]+","valeur":"[^"]*"\}`).ReplaceAllString(s, "")
	ok(200, "POST", "/api/pack/import?confirmer=1", json.RawMessage(s))
	m := ok(200, "GET", fmt.Sprintf("/api/bestiaire/%v", monstre), nil)
	if x := toJSON(m["inconnues"]); !strings.Contains(x, "resiste.suie.amorti") {
		t.Errorf("inconnues du monstre : %s", toJSON(m))
	}
	m["notes"] = "revu"
	ok(200, "PUT", fmt.Sprintf("/api/bestiaire/%v", monstre), m)
}
