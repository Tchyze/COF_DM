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
	fuite := regexp.MustCompile(`ENCAISSE|encaisse|valeurs_arme":\{"percement":7766|\b(7766|77[67]\d|66\d\d|5000)\b|"init"`) // un nombre entier, pas un bout d'identifiant
	heures := regexp.MustCompile(`"(le|quand|modifie)":[0-9.e+]+`)                                                           // une heure peut contenir ces chiffres par hasard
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
	ok(200, "POST", "/api/pack/import?confirmer=1", json.RawMessage(packEssai(strings.NewReplacer(`"valeurs_arme":[{"cle":"percement","nom":"Percement","genre":"nombre"}],`, "", " - arme.percement", "").Replace(packCoups))))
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

// Les jauges d'une créature : vérifiées contre le pack à la saisie, acceptées par l'import, reprises par
// chaque combattant et par le PNJ dont elle est le profil, jamais montrées aux joueurs ni sur l'afficheur, même
// quand le pack y met cette ressource. Une créature sans jauge entre comme avant.
func TestJaugesCreature(t *testing.T) {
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
	const ressources = `{"ressources":[{"cle":"pv","nom":"Vie","role":"vie","max_saisi":true},{"cle":"voile","nom":"Voile","max":"3"}],`
	const avec = ressources + `"combat":{"initiative":"v.initiative","ressources":["voile"],"afficheur":["voile"]}}`
	ok(200, "POST", "/api/pack/import", json.RawMessage(packEssai(avec)))
	maud := pjPartage(t, b, mj, "Maud")
	ok(200, "PUT", fmt.Sprintf("/api/entites/%v/feuille", maud), map[string]any{"ressources": vie(30)})
	joueuse := joueurDe(t, b, reg, maud)
	chose := func(ref string, jauges any) map[string]any {
		m := map[string]any{"nom": "Chose du phare", "pv": 40, "valeurs": map[string]any{"v.defense": 1}, "attaques": []any{}, "ressources": jauges}
		if ref != "" {
			m["source"], m["ref"], m["nom"] = "officiel", ref, "Chose "+ref
		}
		return m
	}
	type t_ = map[string]any
	for _, faux := range []any{t_{"nulle": t_{"max": 3}}, t_{"pv": t_{"max": 3}}, t_{"voile": t_{"actuel": 5, "max": 3}}, t_{"voile": 3}} {
		if c, v, _ := b.proxy("POST", "/api/bestiaire", chose("", faux), mj); c != 422 {
			t.Fatalf("%v : %d %v", faux, c, v)
		}
	}
	m := ok(201, "POST", "/api/bestiaire", chose("", t_{"voile": t_{"actuel": 8801, "max": 8809}}))
	if x := toJSON(m); !strings.Contains(x, `"ressources":{"voile":{"actuel":8801,"max":8809}}`) || strings.Contains(x, "inconnues") {
		t.Fatalf("bestiaire : %s", x)
	}
	// l'import accepte une jauge pleine, et garde sans effet ce que le pack n'a pas
	if v := ok(200, "POST", "/api/bestiaire/import", []any{chose("r1", t_{"voile": t_{"max": 8807}, "autre": t_{"max": 2}}), chose("r2", nil), chose("r3", t_{"voile": 1})}); v["crees"] != 2.0 || len(v["rejets"].([]any)) != 1 {
		t.Fatalf("import : %v", v)
	}
	ids := map[string]any{}
	for n := range 3 {
		if c, x, _ := b.proxy("GET", fmt.Sprintf("/api/bestiaire/%v", m["id"].(float64)+float64(n)), nil, mj); c == 200 {
			ids[x["nom"].(string)] = x["id"]
			if x["nom"] == "Chose r1" && !strings.Contains(toJSON(x["inconnues"]), `"ressource.autre"`) {
				t.Fatalf("inconnues : %v", x)
			}
		}
	}
	if len(ids) != 3 {
		t.Fatalf("créatures importées : %v", ids)
	}
	gardien := ok(201, "POST", "/api/entites", t_{"type": "pnj", "nom": "Gardien", "data": t_{"profil_combat": m["id"]}})["id"]
	uc := fmt.Sprintf("/api/combats/%v", ok(201, "POST", "/api/combats", t_{"nom": "Phare", "pj": []any{maud}})["combat"].(map[string]any)["id"])
	var e map[string]any
	for _, a := range []t_{{"kind": "monstre", "ref_id": m["id"], "qte": 2}, {"kind": "monstre", "ref_id": ids["Chose r1"]}, {"kind": "monstre", "ref_id": ids["Chose r2"]}, {"kind": "pnj", "ref_id": gardien}} {
		a["type"], a["camp"] = "ajouter", "ennemi"
		e = ok(200, "POST", uc+"/actions", a)["etat"].(map[string]any)
	}
	jauges := func(e map[string]any) map[string]string {
		out := map[string]string{}
		for _, c := range e["cbts"].(map[string]any) {
			c := c.(map[string]any)
			if c["camp"] != "pj" {
				out[c["nom"].(string)] = toJSON(c["ressources"])
			}
		}
		return out
	}
	const deux = `{"voile":{"actuel":8801,"max":8809}}`
	if v := jauges(e); len(v) != 5 || v["Gardien"] != deux || v["Chose r1"] != `{"voile":{"actuel":8807,"max":8807}}` || v["Chose r2"] != "null" {
		t.Fatalf("jauges au combat : %v", v)
	}
	// chacun a les siennes, et le combat ne touche pas au bestiaire
	e = ok(200, "POST", uc+"/actions", t_{"type": "ressource", "id": cbts(t_{"etat": e})["Gardien"]["id"], "cle": "voile", "sens": "depense", "valeur": 1})["etat"].(map[string]any)
	pleines := 0
	for _, x := range jauges(e) {
		if x == deux {
			pleines++
		}
	}
	if pleines != 2 || !strings.Contains(toJSON(ok(200, "GET", fmt.Sprintf("/api/bestiaire/%v", m["id"]), nil)), deux) {
		t.Fatalf("après une dépense : %v", jauges(e))
	}
	fuite := regexp.MustCompile(`[:\[,]88\d\d[,}\]]`) // un nombre entier, pas un bout d'identifiant
	heures := regexp.MustCompile(`"(le|quand|modifie)":[0-9.e+]+`)
	for _, route := range []string{"/api/joueur/etat", "/api/joueur/des", "/api/joueur/notifications", "/api/pack"} {
		c, v, _ := b.proxy("GET", route, nil, joueuse)
		if x := heures.ReplaceAllString(toJSON(v), ""); c != 200 || fuite.MatchString(x) {
			t.Errorf("GET %s : %d, fuite « %s »", route, c, fuite.FindString(x))
		}
	}
	for _, route := range []string{"/api/bestiaire", fmt.Sprintf("/api/bestiaire/%v", m["id"]), uc} {
		if c, _, _ := b.proxy("GET", route, nil, joueuse); c != 403 {
			t.Errorf("GET %s par un joueur : %d", route, c)
		}
	}
	afficheurSansFuite(t, e, fuite, "voile")
	// le pack perd la jauge : la fiche la garde, le combat ne la prend plus
	ok(200, "POST", "/api/pack/import?confirmer=1", json.RawMessage(packEssai(strings.NewReplacer(`,{"cle":"voile","nom":"Voile","max":"3"}`, "", `"ressources":["voile"],"afficheur":["voile"]`, `"ressources":[]`).Replace(avec))))
	u := fmt.Sprintf("/api/bestiaire/%v", m["id"])
	m = ok(200, "GET", u, nil)
	if !strings.Contains(toJSON(m["inconnues"]), "ressource.voile") {
		t.Fatalf("inconnues : %v", m["inconnues"])
	}
	for _, k := range []string{"id", "modifie", "inconnues"} {
		delete(m, k)
	}
	if x := toJSON(ok(200, "PUT", u, m)); !strings.Contains(x, deux) {
		t.Fatalf("jauge perdue : %s", x)
	}
	e = ok(200, "POST", uc+"/actions", t_{"type": "ajouter", "kind": "monstre", "ref_id": ids["Chose r1"], "camp": "ennemi"})["etat"].(map[string]any)
	if v := jauges(e); len(v) != 6 || strings.Count(toJSON(v), "8807") != 2 {
		t.Fatalf("jauge que le pack n'a plus : %v", v)
	}
}
