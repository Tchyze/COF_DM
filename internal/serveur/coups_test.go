package serveur

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// packCoups : tout ce qu'un pack peut ajouter autour d'un coup. Règles inventées.
const packCoups = `{"valeurs_arme":[{"cle":"percement","nom":"Percement","genre":"nombre"}],
 "jets":[{"cle":"attaque","des":[{"nombre":"1","faces":"20"}],"modificateur":"bonus","seuil":"defense",
   "paliers":[{"cle":"touche","si":"reussi","reussite":true,"rang":1},{"cle":"rate","si":"true"}]},
  {"cle":"tient","des":[{"nombre":"1","faces":"20"}],"modificateur":"valeur","seuil":"5000"},
  {"cle":"eveil","des":[{"nombre":"1","faces":"20"}],"modificateur":"bonus"}],
 "attaques":[{"cle":"contact","nom":"Contact","jet":"attaque","bonus":"v.att_contact","contre":"cible.v.defense",
   "encaissement":{"nom":"ENCAISSE","jet":"tient","valeur":"cible.v.defense","degats":"encaisse.reussi ? 0 : degats","echec":{"etat":"sonne","duree":1}}}],
 "combat":{"initiative":"v.initiative","initiative_jet":{"jet":"eveil"},"reduction":"max(0, degats - arme.percement)","etats":[{"cle":"sonne","nom":"Sonné"}]}}`

// Valeurs d'arme et encaissement, de bout en bout : gardés par le bestiaire et vérifiés contre le pack, ils
// comptent en combat, et rien d'un adversaire ne sort des écrans du MJ. Dés au milieu : d6 4, d20 11.
func TestCoupsBoutEnBout(t *testing.T) {
	b, reg := bancServeur(t)
	desFixes(t)
	mj := b.connecter("meneur")
	ok := func(attendu int, m, u string, corps any) map[string]any {
		t.Helper()
		c, v, _ := b.proxy(m, u, corps, mj)
		if c != attendu {
			t.Fatalf("%s %s : %d %v", m, u, c, v)
		}
		return v
	}
	ok(200, "POST", "/api/pack/import", json.RawMessage(packEssai(packCoups)))
	maud := pjPartage(t, b, mj, "Maud")
	feuille := fmt.Sprintf("/api/entites/%v/feuille", maud)
	ok(200, "PUT", feuille, map[string]any{"ressources": vie(30), "attaques": []any{map[string]any{"nom": "Gaule", "type": "contact", "dm": "2d6", "valeurs_arme": map[string]any{"percement": 3}}}})
	joueuse := joueurDe(t, b, reg, maud)

	chose := func(cle string, n any) map[string]any {
		return map[string]any{"nom": "Chose du phare", "pv": 40, "valeurs": map[string]any{"v.defense": 1, "v.initiative": 6600},
			"attaques": []any{map[string]any{"nom": "Ressac", "type": "contact", "bonus": 40, "dm": "2d6+7770", "valeurs_arme": map[string]any{cle: n}}}}
	}
	for _, faux := range []map[string]any{chose("nulle", 1), chose("percement", 10000), chose("percement", "x")} {
		if c, v, _ := b.proxy("POST", "/api/bestiaire", faux, mj); c != 422 {
			t.Fatalf("%v : %d %v", faux["attaques"], c, v)
		}
	}
	m := ok(201, "POST", "/api/bestiaire", chose("percement", 7766))
	if !strings.Contains(toJSON(m), `"valeurs_arme":{"percement":7766}`) {
		t.Fatalf("bestiaire : %v", m)
	}
	camp := ok(201, "POST", "/api/entites", map[string]any{"type": "campagne", "nom": "Le phare", "data": map[string]any{"statut": "en cours"}})["id"]
	renc := ok(201, "POST", "/api/entites", map[string]any{"type": "rencontre", "nom": "Dans l'escalier", "data": map[string]any{"campagne": camp,
		"adversaires": []any{map[string]any{"monstre": m["id"], "nom": "Chose du phare", "qte": 1}}}})["id"]
	c := ok(201, "POST", "/api/combats", map[string]any{"rencontre": renc, "pj": []any{maud}})["combat"].(map[string]any)
	uc := fmt.Sprintf("/api/combats/%v", c["id"])
	l := cbts(ok(200, "GET", uc, nil))
	pj, bete := l["Maud"]["id"].(string), l["Chose du phare"]["id"].(string)
	if x := toJSON(l["Chose du phare"]["init"]); !strings.Contains(x, "6611") {
		t.Fatalf("initiative lancée : %s", x)
	}
	fuite := regexp.MustCompile(`ENCAISSE|encaisse|valeurs_arme":\{"percement":7766|7766|77[67]\d|66\d\d|5000|"init"`)
	heures := regexp.MustCompile(`"(le|quand|modifie)":[0-9.e+]+`) // une heure peut contenir ces chiffres par hasard
	sansFuite := func(e map[string]any) {
		t.Helper()
		for _, route := range []string{"/api/joueur/etat", "/api/joueur/des", "/api/joueur/notifications", "/api/pack", feuille} {
			c, v, _ := b.proxy("GET", route, nil, joueuse)
			if x := heures.ReplaceAllString(toJSON(v), ""); c != 200 || fuite.MatchString(x) {
				t.Errorf("GET %s : %d, fuite « %s » : %.400s", route, c, fuite.FindString(x), x)
			}
		}
		afficheurSansFuite(t, e, fuite)
	}
	agir := func(corps map[string]any) map[string]any {
		t.Helper()
		e := ok(200, "POST", uc+"/actions", corps)["etat"].(map[string]any)
		sansFuite(e)
		return e
	}
	// l'adversaire frappe : 2 × 4 + 7770 = 7778, moins 7766 = 12 ; la joueuse n'encaisse pas
	e := agir(map[string]any{"type": "attaque", "att": bete, "cible": pj, "attaque": 0})
	if r := e["resultat"].(map[string]any); r["final"] != 12.0 || r["encaissement"] == nil {
		t.Fatalf("coup de l'adversaire : %s", toJSON(r))
	}
	agir(map[string]any{"type": "encaisser"})
	agir(map[string]any{"type": "appliquer_dm", "valeur": 12})
	if v := ok(200, "GET", feuille, nil); res(v, "pv", "actuel") != 18.0 {
		t.Fatalf("vie sur la feuille : %v", v["ressources"])
	}
	// la joueuse frappe : 8 - 3 = 5, que l'adversaire encaisse à son tour
	e = agir(map[string]any{"type": "attaque", "att": pj, "cible": bete, "attaque": 0, "act": "G"})
	if r := e["resultat"].(map[string]any); r["final"] != 5.0 {
		t.Fatalf("coup de la joueuse : %s", toJSON(r))
	}
	agir(map[string]any{"type": "encaisser"})
	// « Annuler » rend l'encaissement
	e = agir(map[string]any{"type": "annuler"})
	if x := toJSON(e["resultat"]); !strings.Contains(x, `"encaissement":{`) || strings.Contains(x, `"fait"`) {
		t.Fatalf("annulé : %s", x)
	}
	// le pack perd la valeur : le bestiaire et la feuille la gardent
	ok(200, "POST", "/api/pack/import", json.RawMessage(packEssai(strings.NewReplacer(`"valeurs_arme":[{"cle":"percement","nom":"Percement","genre":"nombre"}],`, "", " - arme.percement", "").Replace(packCoups))))
	u := fmt.Sprintf("/api/bestiaire/%v", m["id"])
	m = ok(200, "GET", u, nil)
	delete(m, "id")
	delete(m, "modifie")
	if x := toJSON(ok(200, "PUT", u, m)); !strings.Contains(x, `"percement":7766`) {
		t.Fatalf("valeur d'arme perdue : %s", x)
	}
	if x := toJSON(ok(200, "PUT", feuille, ok(200, "GET", feuille, nil))); !strings.Contains(x, `"percement":3`) {
		t.Fatalf("valeur d'arme de la feuille perdue : %s", x)
	}
}
