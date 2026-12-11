package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// sondagesJoueur : les sondages d'une réponse de la page des joueurs, par titre.
func sondagesJoueur(t *testing.T, corps string) map[string]map[string]any {
	t.Helper()
	var v struct {
		Sondages []map[string]any `json:"sondages"`
	}
	if err := json.Unmarshal([]byte(corps), &v); err != nil {
		t.Fatalf("réponse illisible : %v %s", err, corps)
	}
	out := map[string]map[string]any{}
	for _, s := range v.Sondages {
		out[s["titre"].(string)] = s
	}
	return out
}

// premierCreneau : le numéro du premier créneau d'un sondage.
func premierCreneau(s map[string]any) any { return s["creneaux"].([]any)[0].(map[string]any)["id"] }

// À la maison : chaque joueur voit les sondages ouverts de ses campagnes, avec les réponses de tous,
// nom par nom, et répond pour le PJ qu'il y joue ; jamais un conflit, une note, un lien [[Nom]], un
// « noté par le MJ », ni le sondage d'une campagne qui n'est pas la sienne. Seule écriture : son vote.
func TestSondagesJoueursLibre(t *testing.T) {
	b, _ := bancReseau(t)
	marche := b.fiche("campagne", "La Marche", nil)
	ailleurs := b.fiche("campagne", "Ailleurs", nil)
	autre := b.fiche("campagne", "Sans Léa", nil)
	arwen := b.fiche("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa"})
	brom := b.fiche("pj", "Brom", map[string]any{"campagne": ailleurs, "joueur": "léa"})
	vieux := b.fiche("pj", "Vieux", map[string]any{"campagne": autre, "joueur": "Léa", "statut": "mort"})
	cid := b.fiche("pj", "Cid", map[string]any{"campagne": marche, "joueur": "Hugo"})
	dorn := b.fiche("pj", "Dorn", map[string]any{"campagne": marche, "joueur": "Max", "statut": "absent"})
	b.fiche("pj", "Erin", map[string]any{"campagne": autre, "joueur": "Zoé"})
	// le 6 mars, Léa joue déjà dans Ailleurs : le MJ voit un conflit sur ce créneau, pas les joueurs
	b.fiche("seance", "A1", map[string]any{"campagne": ailleurs, "date_reelle": "2099-03-06", "heure": "16:00", "duree": "3 h", "notes": "SECRET-NOTES"})
	creer := func(camp float64, titre, texte string) (string, map[string]any) {
		c, v := b.local("POST", "/api/sondages", map[string]any{"campagne": camp, "titre": titre, "texte": texte, "limite": "2099-03-01",
			"creneaux": []any{map[string]any{"date": "2099-03-06", "heure": "14:00", "duree": "4 h"}, map[string]any{"date": "2099-03-13"}}})
		if c != 201 {
			t.Fatalf("sondage %s : %d %v", titre, c, v)
		}
		return fmt.Sprintf("/api/sondages/%d", int(v["id"].(float64))), v
	}
	urlM, sM := creer(marche, "Marche", "Chez Léa ; on part de [[Château secret|la tour]]")
	_, sA := creer(ailleurs, "Ailleurs", "")
	_, sX := creer(autre, "Sans Léa", "")
	urlC, sC := creer(marche, "Clos", "")
	if _, v := b.local("GET", urlM, nil); len(v["creneaux"].([]any)[0].(map[string]any)["conflits"].([]any)) == 0 {
		t.Fatalf("le MJ devrait voir le conflit du 6 mars : %v", v)
	}
	b.local("POST", urlC+"/clore", nil)
	// le MJ note la réponse de Hugo, dite à la table
	if c, v := b.local("POST", urlM+"/votes", map[string]any{"pj": cid, "creneau": premierCreneau(sM), "reponse": "oui"}); c != 200 {
		t.Fatalf("réponse notée par le MJ : %d %v", c, v)
	}

	lister := func(pj float64) (int, string) {
		return b.joueurLibre("GET", "/api/joueur/sondages?pj="+ftoa(pj), nil, false)
	}
	if c, _ := lister(arwen); c != 401 {
		t.Fatalf("page fermée : %d", c)
	}
	if c, _ := b.local("POST", "/api/acces/joueurs", map[string]any{"active": true}); c != 200 {
		t.Fatal(c)
	}
	c, corps := lister(arwen)
	l := sondagesJoueur(t, corps)
	if c != 200 || len(l) != 2 || l["Marche"] == nil || l["Ailleurs"] == nil {
		t.Fatalf("sondages de Léa : %d %s", c, corps)
	}
	for _, interdit := range []string{"SECRET", "conflits", "chevauchement", "A1", "Château", "[[", "par_mj", `"MJ"`, "sans_reponse",
		`"le"`, `"campagne":` + ftoa(marche), `"campagne":` + ftoa(ailleurs), "Sans Léa", "Clos", "Erin", ftoa(sX["id"].(float64)) + ","} {
		if strings.Contains(corps, interdit) {
			t.Errorf("%q dans les sondages d'un joueur : %s", interdit, corps)
		}
	}
	m := l["Marche"]
	if m["campagne"] != "La Marche" || m["texte"] != "Chez Léa ; on part de la tour" || m["limite"] != "2099-03-01" || m["mon_pj"] != arwen ||
		len(m["participants"].([]any)) != 2 || len(m["creneaux"].([]any)) != 2 {
		t.Fatalf("sondage de La Marche vu par Léa : %v", m)
	}
	// les réponses de chacun et le total, sans dire qui les a notées
	premier := m["creneaux"].([]any)[0].(map[string]any)
	if premier["oui"].(float64) != 1 || premier["debut"] == "" {
		t.Fatalf("total du premier créneau : %v", premier)
	}
	if l["Ailleurs"]["mon_pj"] != brom {
		t.Fatalf("Léa répond pour Brom dans Ailleurs : %v", l["Ailleurs"])
	}

	_, avantJournal := b.local("GET", "/api/journal", nil)
	voter := func(pj float64, s map[string]any, creneau any, rep string) (int, string) {
		return b.joueurLibre("POST", fmt.Sprintf("/api/joueur/sondages/%d/vote?pj=%s", int(s["id"].(float64)), ftoa(pj)),
			map[string]any{"creneau": creneau, "reponse": rep}, true)
	}
	if c, corps := voter(arwen, sM, premierCreneau(sM), "peut-être"); c != 200 || !strings.Contains(corps, `"votes":{"`+fmt.Sprint(premierCreneau(sM))+`":"peut-être"}`) {
		t.Fatalf("vote de Léa : %d %s", c, corps)
	}
	// depuis Arwen, elle répond pour Brom à Ailleurs
	if c, corps := voter(arwen, sA, premierCreneau(sA), "non"); c != 200 {
		t.Fatalf("vote pour Ailleurs : %d %s", c, corps)
	}
	// une autre campagne ou un sondage qui n'existe pas : la même réponse ; clos : 422 ; réponse
	// ou créneau inconnus : 422
	_, absent := b.joueurLibre("POST", "/api/joueur/sondages/987654/vote?pj="+ftoa(arwen), map[string]any{"creneau": 1, "reponse": "oui"}, true)
	if c, corps := voter(arwen, sX, premierCreneau(sX), "oui"); c != 404 || corps != absent {
		t.Fatalf("sondage d'une autre campagne : %d %s (inexistant : %s)", c, corps, absent)
	}
	// Vieux (mort) voit le sondage de sa campagne, mais n'y vote pas
	if c, corps := lister(vieux); c != 200 || sondagesJoueur(t, corps)["Sans Léa"]["mon_pj"].(float64) != 0 {
		t.Fatalf("sondages de Vieux : %d %s", c, corps)
	}
	if c, _ := voter(vieux, sX, premierCreneau(sX), "oui"); c != 403 { // mort : lecture seule (fins.go)
		t.Fatalf("vote d'un PJ mort : %d", c)
	}
	if c, _ := voter(dorn, sM, premierCreneau(sM), "oui"); c != 404 { // absent : pas un PJ actif de la campagne
		t.Fatalf("vote d'un PJ absent : %d", c)
	}
	if c, _ := voter(arwen, sC, premierCreneau(sC), "oui"); c != 422 {
		t.Fatalf("vote sur un sondage clos : %d", c)
	}
	if c, _ := voter(arwen, sM, premierCreneau(sM), "bof"); c != 422 {
		t.Fatalf("réponse inconnue : %d", c)
	}
	if c, _ := voter(arwen, sM, 999, "oui"); c != 422 {
		t.Fatalf("créneau inconnu : %d", c)
	}
	if c, _ := b.joueurLibre("POST", fmt.Sprintf("/api/joueur/sondages/%d/vote", int(sM["id"].(float64))), map[string]any{"creneau": premierCreneau(sM), "reponse": "oui"}, true); c != 404 {
		t.Fatalf("vote sans PJ : %d", c)
	}

	// le MJ voit les réponses ; celle de Léa n'est pas « notée par le MJ » ; rien au journal
	_, v := b.local("GET", urlM, nil)
	p := votantsDe(v)
	if p["Arwen"]["votes"].(map[string]any)[fmt.Sprint(premierCreneau(sM))] != "peut-être" || p["Arwen"]["par_mj"] != nil || len(p["Cid"]["par_mj"].([]any)) != 1 {
		t.Fatalf("réponses vues par le MJ : %v", v["participants"])
	}
	_, v = b.local("GET", fmt.Sprintf("/api/sondages/%d", int(sA["id"].(float64))), nil)
	if votantsDe(v)["Brom"]["votes"].(map[string]any)[fmt.Sprint(premierCreneau(sA))] != "non" {
		t.Fatalf("réponse de Brom : %v", v["participants"])
	}
	_, v = b.local("GET", fmt.Sprintf("/api/sondages/%d", int(sX["id"].(float64))), nil)
	if n := v["creneaux"].([]any)[0].(map[string]any); n["oui"].(float64) != 0 {
		t.Fatalf("aucune réponse ne doit être rangée dans Sans Léa : %v", v)
	}
	if _, apres := b.local("GET", "/api/journal", nil); fmt.Sprint(apres) != fmt.Sprint(avantJournal) {
		t.Fatalf("un vote ne va pas au journal :\n%v\n%v", avantJournal, apres)
	}
	// recliquer retire sa réponse
	if c, corps := voter(arwen, sM, premierCreneau(sM), ""); c != 200 || sondagesJoueur(t, corps)["Marche"]["participants"].([]any)[0].(map[string]any)["votes"].(map[string]any)[fmt.Sprint(premierCreneau(sM))] != nil {
		t.Fatalf("réponse retirée : %d %s", c, corps)
	}
	// Hugo voit La Marche, pas Ailleurs
	if c, corps := lister(cid); c != 200 || len(sondagesJoueur(t, corps)) != 1 || sondagesJoueur(t, corps)["Marche"]["mon_pj"] != cid {
		t.Fatalf("sondages de Hugo : %d %s", c, corps)
	}
	if c, _ := b.joueurLibre("GET", "/api/joueur/sondages", nil, false); c != 404 {
		t.Fatalf("sans PJ : %d", c)
	}

	// le MJ retient une date : le sondage disparaît de la page, la séance est dans l'agenda
	if c, v := b.local("POST", urlM+"/choisir", map[string]any{"creneau": premierCreneau(sM)}); c != 200 {
		t.Fatalf("choix : %d %v", c, v)
	}
	if _, corps := lister(arwen); sondagesJoueur(t, corps)["Marche"] != nil {
		t.Fatalf("sondage clos sur la page : %s", corps)
	}
	if _, corps := b.joueurLibre("GET", "/api/joueur/agenda?pj="+ftoa(arwen), nil, false); !strings.Contains(corps, `"Séance 1"`) {
		t.Fatalf("séance retenue absente de l'agenda : %s", corps)
	}

	// l'agenda coupé, ni lecture ni vote
	b.local("PUT", "/api/fonctionnalites", map[string]bool{"agenda": false})
	if c, _ := lister(arwen); c != 404 {
		t.Fatalf("agenda coupé, lecture : %d", c)
	}
	if c, _ := voter(arwen, sA, premierCreneau(sA), "oui"); c != 404 {
		t.Fatalf("agenda coupé, vote : %d", c)
	}
}

// Sur un serveur, un compte joueur ne voit que les sondages de la campagne de son PJ et ne vote que
// pour lui, quel que soit le PJ qu'il nomme ; il n'atteint pas les sondages du MJ.
func TestSondagesCompteJoueur(t *testing.T) {
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	creer := func(typ, nom string, data map[string]any) float64 {
		c, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": typ, "nom": nom, "data": data}, mj)
		if c != 201 {
			t.Fatalf("création de %s : %d %v", nom, c, v)
		}
		return v["id"].(float64)
	}
	marche := creer("campagne", "La Marche", nil)
	ailleurs := creer("campagne", "Ailleurs", nil)
	arwen := creer("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa"})
	brom := creer("pj", "Brom", map[string]any{"campagne": marche, "joueur": "Léa"})
	creer("pj", "Dara", map[string]any{"campagne": ailleurs, "joueur": "Léa"})
	b.proxy("POST", "/api/entites/"+ftoa(arwen)+"/partage", map[string]any{"partage": true}, mj)
	sondage := func(camp float64, titre string) map[string]any {
		c, v, _ := b.proxy("POST", "/api/sondages", map[string]any{"campagne": camp, "titre": titre, "creneaux": []any{map[string]any{"date": "2099-03-06"}}}, mj)
		if c != 201 {
			t.Fatalf("sondage : %d %v", c, v)
		}
		return v
	}
	sM, sA := sondage(marche, "Marche"), sondage(ailleurs, "Ailleurs")
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		c.Persos[b.s.store.ID()] = int64(arwen)
		return nil
	})
	joueuse := b.connecter("joueuse")
	for _, u := range []string{"/api/joueur/sondages", "/api/joueur/sondages?pj=" + ftoa(brom)} {
		c, v, _ := b.proxy("GET", u, nil, joueuse)
		corps, _ := json.Marshal(v)
		l := sondagesJoueur(t, string(corps))
		if c != 200 || len(l) != 1 || l["Marche"] == nil || l["Marche"]["mon_pj"] != arwen {
			t.Fatalf("%s : %d %s", u, c, corps)
		}
	}
	for _, x := range [][2]string{{"GET", "/api/sondages"}, {"GET", fmt.Sprintf("/api/sondages/%d", int(sM["id"].(float64)))},
		{"POST", fmt.Sprintf("/api/sondages/%d/votes", int(sM["id"].(float64)))}} {
		if c, _, _ := b.proxy(x[0], x[1], map[string]any{"pj": arwen, "creneau": premierCreneau(sM), "reponse": "oui"}, joueuse); c != 403 {
			t.Fatalf("%s %s par un joueur : %d", x[0], x[1], c)
		}
	}
	// elle vote pour Arwen, même en nommant Brom ; pas au sondage d'Ailleurs
	vote := func(s map[string]any) int {
		c, _, _ := b.proxy("POST", fmt.Sprintf("/api/joueur/sondages/%d/vote?pj=%s", int(s["id"].(float64)), ftoa(brom)),
			map[string]any{"creneau": premierCreneau(s), "reponse": "oui"}, joueuse)
		return c
	}
	if c := vote(sM); c != 200 {
		t.Fatalf("vote de la joueuse : %d", c)
	}
	if c := vote(sA); c != 404 {
		t.Fatalf("vote à un sondage d'une autre campagne : %d", c)
	}
	_, v, _ := b.proxy("GET", fmt.Sprintf("/api/sondages/%d", int(sM["id"].(float64))), nil, mj)
	p := votantsDe(v)
	if len(p["Arwen"]["votes"].(map[string]any)) != 1 || len(p["Brom"]["votes"].(map[string]any)) != 0 {
		t.Fatalf("réponses rangées : %v", v["participants"])
	}
	_, v, _ = b.proxy("GET", fmt.Sprintf("/api/sondages/%d", int(sA["id"].(float64))), nil, mj)
	if len(votantsDe(v)["Dara"]["votes"].(map[string]any)) != 0 {
		t.Fatalf("réponse rangée dans Ailleurs : %v", v["participants"])
	}
}
