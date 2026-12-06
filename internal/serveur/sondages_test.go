package serveur

import (
	"fmt"
	"testing"
)

// creneaux d'un sondage vu par le MJ, par date.
func creneauxDe(v map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, x := range v["creneaux"].([]any) {
		m := x.(map[string]any)
		out[m["date"].(string)] = m
	}
	return out
}

func votantsDe(v map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, x := range v["participants"].([]any) {
		m := x.(map[string]any)
		out[m["nom"].(string)] = m
	}
	return out
}

// Le MJ propose des dates, note des réponses, voit le décompte et les conflits, retient une date :
// la séance est créée et le sondage se clôt.
func TestSondagesMJ(t *testing.T) {
	b, marche, ailleurs := bancAgenda(t)
	b.fiche("seance", "A1", map[string]any{"campagne": ailleurs, "date_reelle": "2027-03-06", "heure": "20:00", "duree": "3 h"})
	b.fiche("seance", "Séance 4", map[string]any{"campagne": marche, "numero": 4.0})

	for _, mauvais := range []map[string]any{
		{"campagne": 999, "creneaux": []any{map[string]any{"date": "2027-03-06"}}},
		{"campagne": marche, "creneaux": []any{}},
		{"campagne": marche, "creneaux": []any{map[string]any{"date": "6 mars"}}},
	} {
		if c, v := b.local("POST", "/api/sondages", mauvais); c != 422 {
			t.Fatalf("sondage refusé attendu : %d %v", c, v)
		}
	}
	c, v := b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "titre": "Prochaine séance", "texte": "Chez Léa", "limite": "2027-03-01",
		"creneaux": []any{
			map[string]any{"date": "2027-03-06", "heure": "20:00", "duree": "4 h"},
			map[string]any{"date": "2027-03-13", "heure": "14:00", "duree": "4 h"},
		}})
	if c != 201 {
		t.Fatalf("création : %d %v", c, v)
	}
	id := v["id"].(float64)
	url := fmt.Sprintf("/api/sondages/%d", int(id))
	if v["statut"] != "ouvert" || v["campagne"].(map[string]any)["nom"] != "La Marche" || v["sans_reponse"].(float64) != 2 {
		t.Fatalf("sondage : %v", v)
	}
	cr := creneauxDe(v)
	samedi, autre := cr["2027-03-06"], cr["2027-03-13"]
	// le 6 mars, Léa joue déjà dans Ailleurs, et le MJ y mène
	if l, _ := samedi["conflits"].([]any); len(l) != 1 || resumeConflits(samedi) != "A1 chevauchement Léa,le MJ" {
		t.Fatalf("conflits du 6 mars : %v", samedi["conflits"])
	}
	if l, _ := autre["conflits"].([]any); len(l) != 0 {
		t.Fatalf("conflits du 13 mars : %v", autre["conflits"])
	}
	pj := votantsDe(v)
	arwen, cid := pj["Arwen"]["pj"], pj["Cid"]["pj"]

	// réponses notées par le MJ ; un PJ d'une autre campagne est refusé
	vote := func(pj any, creneau any, rep string) (int, map[string]any) {
		return b.local("POST", url+"/votes", map[string]any{"pj": pj, "creneau": creneau, "reponse": rep})
	}
	vote(arwen, samedi["id"], "non")
	vote(arwen, autre["id"], "oui")
	if c, v = vote(cid, autre["id"], "peut-être"); c != 200 {
		t.Fatalf("vote : %d %v", c, v)
	}
	brom := b.fiche("pj", "Erin", map[string]any{"campagne": ailleurs})
	if c, _ := vote(brom, autre["id"], "oui"); c != 422 {
		t.Fatalf("PJ d'une autre campagne : %d", c)
	}
	if c, _ := vote(cid, autre["id"], "bof"); c != 422 {
		t.Fatalf("réponse inconnue : %d", c)
	}
	cr = creneauxDe(v)
	if a := cr["2027-03-13"]; a["oui"].(float64) != 1 || a["peut_etre"].(float64) != 1 || a["non"].(float64) != 0 || v["sans_reponse"].(float64) != 0 {
		t.Fatalf("décompte : %v", v)
	}
	if p := votantsDe(v)["Cid"]; p["votes"].(map[string]any)[fmt.Sprint(autre["id"])] != "peut-être" || len(p["par_mj"].([]any)) != 1 {
		t.Fatalf("réponses de Cid : %v", p)
	}

	// un créneau qui change d'heure perd ses réponses ; un nouveau s'ajoute
	c, v = b.local("PUT", url, map[string]any{"titre": "Prochaine séance", "texte": "Chez Léa", "creneaux": []any{
		map[string]any{"id": samedi["id"], "date": "2027-03-06", "heure": "14:00", "duree": "4 h"},
		map[string]any{"id": autre["id"], "date": "2027-03-13", "heure": "14:00", "duree": "5 h"},
		map[string]any{"date": "2027-03-20"},
	}})
	if c != 200 || len(v["creneaux"].([]any)) != 3 {
		t.Fatalf("modification : %d %v", c, v)
	}
	cr = creneauxDe(v)
	if cr["2027-03-06"]["oui"].(float64)+cr["2027-03-06"]["non"].(float64) != 0 || cr["2027-03-13"]["oui"].(float64) != 1 || cr["2027-03-06"]["id"] == samedi["id"] {
		t.Fatalf("réponses après modification : %v", v["creneaux"])
	}

	// le MJ retient le 13 mars : séance 5, à 14 h, 5 h, avec le texte pour les joueurs
	c, v = b.local("POST", url+"/choisir", map[string]any{"creneau": autre["id"]})
	if c != 200 || v["statut"] != "clos" || v["retenu"] != autre["id"] || v["seance"] == nil {
		t.Fatalf("choix : %d %v", c, v)
	}
	seance := v["seance"].(map[string]any)
	if seance["nom"] != "Séance 5" {
		t.Fatalf("séance créée : %v", seance)
	}
	_, f := b.local("GET", fmt.Sprintf("/api/entites/%d", int(seance["id"].(float64))), nil)
	d := f["data"].(map[string]any)
	if d["date_reelle"] != "2027-03-13" || d["heure"] != "14:00" || d["duree"] != "5 h" || d["infos_joueurs"] != "Chez Léa" || d["statut"] != "prévue" || d["numero"].(float64) != 5 {
		t.Fatalf("champs de la séance : %v", d)
	}
	if l, _ := v["creneaux"].([]any)[0].(map[string]any)["conflits"].([]any); len(l) != 0 {
		t.Fatalf("un sondage clos ne calcule plus de conflits : %v", l)
	}
	if c, _ := vote(cid, autre["id"], "oui"); c != 422 {
		t.Fatalf("vote sur un sondage clos : %d", c)
	}
	if c, _ := b.local("POST", url+"/choisir", map[string]any{"creneau": autre["id"]}); c != 422 {
		t.Fatalf("second choix : %d", c)
	}
	if c, _ := b.local("POST", url+"/rouvrir", nil); c != 422 {
		t.Fatalf("rouvrir après un choix : %d", c)
	}

	// un second sondage : clos sans choisir, puis rouvert ; un PJ effacé emporte ses réponses
	_, v = b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "creneaux": []any{map[string]any{"date": "2027-04-03"}}})
	url2 := fmt.Sprintf("/api/sondages/%d", int(v["id"].(float64)))
	premier := v["creneaux"].([]any)[0].(map[string]any)["id"]
	vote(cid, premier, "oui")
	if c, v = b.local("POST", url2+"/clore", nil); c != 200 || v["statut"] != "clos" {
		t.Fatalf("clore : %d %v", c, v)
	}
	if c, v = b.local("POST", url2+"/rouvrir", nil); c != 200 || v["statut"] != "ouvert" {
		t.Fatalf("rouvrir : %d %v", c, v)
	}
	_, l := b.local("GET", fmt.Sprintf("/api/sondages?campagne=%d", int(marche)), nil)
	if s := l["sondages"].([]any); len(s) != 2 || s[0].(map[string]any)["statut"] != "ouvert" {
		t.Fatalf("liste, les ouverts d'abord : %v", l)
	}
	if c, _ := b.local("DELETE", fmt.Sprintf("/api/entites/%d?definitif=1", int(cid.(float64))), nil); c != 200 {
		t.Fatal("suppression du PJ")
	}
	_, v = b.local("GET", url2, nil)
	if cr := v["creneaux"].([]any)[0].(map[string]any); cr["oui"].(float64) != 0 || len(v["participants"].([]any)) != 1 {
		t.Fatalf("après la suppression de Cid : %v", v)
	}
	// une campagne effacée emporte ses sondages
	if c, _ := b.local("DELETE", fmt.Sprintf("/api/entites/%d?definitif=1", int(marche)), nil); c != 200 {
		t.Fatal("suppression de la campagne")
	}
	if _, l = b.local("GET", "/api/sondages", nil); len(l["sondages"].([]any)) != 0 {
		t.Fatalf("sondages d'une campagne effacée : %v", l)
	}
	if c, _ := b.local("DELETE", url, nil); c != 404 {
		t.Fatalf("sondage effacé : %d", c)
	}
}

// Coupé, l'agenda emporte les sondages (404) ; rien n'est effacé.
func TestFonctionnalitesSondagesCoupe(t *testing.T) {
	b, marche, _ := bancAgenda(t)
	c, v := b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "creneaux": []any{map[string]any{"date": "2027-04-03"}}})
	if c != 201 {
		t.Fatal(c, v)
	}
	b.local("PUT", "/api/fonctionnalites", map[string]bool{"agenda": false})
	for _, u := range []string{"/api/sondages", fmt.Sprintf("/api/sondages/%d", int(v["id"].(float64)))} {
		if c, _ := b.local("GET", u, nil); c != 404 {
			t.Errorf("%s : %d", u, c)
		}
	}
	b.local("PUT", "/api/fonctionnalites", map[string]bool{"agenda": true})
	if _, l := b.local("GET", "/api/sondages", nil); len(l["sondages"].([]any)) != 1 {
		t.Fatalf("sondage perdu : %v", l)
	}
}
