package serveur

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Avancer le temps d'une campagne : la date suit le calendrier du monde, les événements franchis
// (de la campagne et de l'histoire du monde) sont rendus, les PJ en jeu avec une feuille sont
// proposés pour le Nouveau jour, un combat en cours demande confirmation, tout est noté au journal
// et l'annulation remet l'ancienne date tant que personne n'y a touché.
func TestAvancerTemps(t *testing.T) {
	b := nouveau(t)
	cal := map[string]any{"ere": "", "semaine": []any{"un", "deux", "trois"},
		"mois": []any{map[string]any{"nom": "Givre", "jours": 10}, map[string]any{"nom": "Brume", "jours": 3}}}
	if c, v := b.local("PUT", "/api/calendrier", cal); c != 200 {
		t.Fatalf("calendrier : %d %v", c, v)
	}
	date := func(an, mois, jour int) map[string]any { return map[string]any{"an": an, "mois": mois, "jour": jour} }
	camp := b.fiche("campagne", "Les Marches", nil)
	autre := b.fiche("campagne", "Ailleurs", nil)
	u := fmt.Sprintf("/api/campagnes/%v/temps", camp)

	// sans date actuelle : un message clair, rien d'écrit
	if c, v := b.local("POST", u, map[string]any{"jours": 1}); c != 422 || !strings.Contains(fmt.Sprint(v["detail"]), "date actuelle") {
		t.Fatalf("sans date : %d %v", c, v)
	}
	if c, _ := b.local("POST", fmt.Sprintf("/api/campagnes/%v/temps", b.fiche("lieu", "Port", nil)), map[string]any{"jours": 1}); c != 404 {
		t.Fatalf("un lieu n'est pas une campagne : %d", c)
	}
	if c, _ := b.local("PATCH", fmt.Sprintf("/api/entites/%v", camp), map[string]any{"data": map[string]any{"date_actuelle": date(5, 1, 9)}}); c != 200 {
		t.Fatal("date de la campagne")
	}
	for _, n := range []int{0, -3, 1000} {
		if c, _ := b.local("POST", u, map[string]any{"jours": n}); c != 422 {
			t.Fatalf("%d jours acceptés : %d", n, c)
		}
	}

	// événements : de la campagne et du monde, dans l'intervalle franchi (début exclu, fin comprise)
	b.fiche("evenement", "Avant", map[string]any{"date_jeu": date(5, 1, 9)})
	b.fiche("evenement", "Foire", map[string]any{"date_jeu": date(5, 2, 1), "campagne": camp})
	b.fiche("evenement", "Éclipse", map[string]any{"date_jeu": date(5, 1, 10)})
	b.fiche("evenement", "Siège", map[string]any{"date_jeu": date(4, 2, 1), "date_fin": date(5, 2, 2), "statut": "en cours"})
	b.fiche("evenement", "Ailleurs", map[string]any{"date_jeu": date(5, 1, 10), "campagne": autre})
	b.fiche("evenement", "Trop tard", map[string]any{"date_jeu": date(5, 2, 3)})
	b.fiche("evenement", "Sans date", nil)

	// PJ : en jeu et avec une feuille seulement
	aelis := b.fiche("pj", "Aelis", map[string]any{"campagne": camp, "statut": "actif"})
	bran := b.fiche("pj", "Bran", map[string]any{"campagne": camp, "statut": "absent"})
	mort := b.fiche("pj", "Corin", map[string]any{"campagne": camp, "statut": "mort"})
	b.fiche("pj", "Dame sans feuille", map[string]any{"campagne": camp})
	loin := b.fiche("pj", "Erwan", map[string]any{"campagne": autre})
	for _, id := range []float64{aelis, bran, mort, loin} {
		if c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", id), map[string]any{"ressources": vie(10)}); c != 200 {
			t.Fatalf("feuille : %d %v", c, v)
		}
	}

	// un combat en cours sans campagne (lancé de « Tous les combats ») : confirmation demandée
	c, v := b.local("POST", "/api/combats", map[string]any{"nom": "Bagarre"})
	if c != 201 {
		t.Fatalf("combat sans campagne : %d %v", c, v)
	}
	libre := v["combat"].(map[string]any)["id"]
	if c, v := b.local("POST", u, map[string]any{"jours": 4}); c != 409 || fmt.Sprint(v["combats"]) != "[Bagarre]" {
		t.Fatalf("combat sans campagne en cours : %d %v", c, v)
	}
	if c, v := b.local("POST", fmt.Sprintf("/api/combats/%v/actions", libre), map[string]any{"type": "terminer"}); c != 200 {
		t.Fatalf("terminer la bagarre : %d %v", c, v)
	}
	// un combat de la campagne en cours : confirmation demandée ; celui d'une autre campagne n'y est pas
	if c, _ := b.local("POST", "/api/combats", map[string]any{"nom": "Ailleurs", "campagne": autre}); c != 201 {
		t.Fatal("combat d'une autre campagne")
	}
	c, v = b.local("POST", "/api/combats", map[string]any{"nom": "Au gué", "campagne": camp})
	if c != 201 {
		t.Fatalf("combat : %d %v", c, v)
	}
	combat := v["combat"].(map[string]any)["id"]
	c, v = b.local("POST", u, map[string]any{"jours": 4})
	if c != 409 || fmt.Sprint(v["combats"]) != "[Au gué]" {
		t.Fatalf("combat en cours : %d %v", c, v)
	}
	lire := func() map[string]any {
		_, v := b.local("GET", fmt.Sprintf("/api/entites/%v", camp), nil)
		return v["data"].(map[string]any)["date_actuelle"].(map[string]any)
	}
	if d := lire(); d["jour"] != float64(9) {
		t.Fatalf("date changée malgré le combat : %v", d)
	}

	// confirmé : 9 Givre + 4 jours = 3 Brume (mois de 10 puis de 3 jours)
	c, v = b.local("POST", u, map[string]any{"jours": 4, "confirmer": true})
	if c != 200 || fmt.Sprint(v["apres"]) != fmt.Sprint(map[string]any{"an": 5.0, "mois": 2.0, "jour": 3.0}) || v["apres_texte"] != "3 Brume 5" {
		t.Fatalf("avancer : %d %v", c, v)
	}
	noms := []string{}
	for _, e := range v["evenements"].([]any) {
		noms = append(noms, e.(map[string]any)["nom"].(string))
	}
	if strings.Join(noms, ",") != "Éclipse,Foire,Siège,Trop tard" {
		t.Fatalf("événements franchis : %v", noms)
	}
	noms = noms[:0]
	for _, p := range v["pj"].([]any) {
		noms = append(noms, p.(map[string]any)["nom"].(string))
	}
	if strings.Join(noms, ",") != "Aelis,Bran" {
		t.Fatalf("PJ du nouveau jour : %v", noms)
	}
	if d := lire(); d["mois"] != float64(2) || d["jour"] != float64(3) {
		t.Fatalf("date rangée : %v", d)
	}

	// l'année change ; le journal note chaque pas
	if c, v := b.local("POST", fmt.Sprintf("/api/combats/%v/actions", combat), map[string]any{"type": "terminer"}); c != 200 {
		t.Fatalf("terminer le combat : %d %v", c, v)
	}
	c, v = b.local("POST", u, map[string]any{"jours": 1})
	if c != 200 || v["apres_texte"] != "1 Givre 6" {
		t.Fatalf("année suivante : %d %v", c, v)
	}
	_, j := b.local("GET", "/api/journal?limite=20", nil)
	if s := fmt.Sprint(j); !strings.Contains(s, "+1 jour : du 3 Brume 5 au 1 Givre 6") || !strings.Contains(s, "+4 jours : du 9 Givre 5 au 3 Brume 5") {
		t.Fatalf("journal : %v", s)
	}

	// annuler : seulement si la date n'a pas bougé depuis
	annuler := u + "/annuler"
	if c, _ := b.local("POST", annuler, map[string]any{"avant": date(5, 2, 3), "apres": date(5, 2, 2)}); c != 409 {
		t.Fatalf("annulation d'une date dépassée : %d", c)
	}
	if c, _ := b.local("POST", annuler, map[string]any{"avant": date(7, 1, 1), "apres": date(6, 1, 1)}); c != 422 {
		t.Fatalf("annulation vers l'avenir : %d", c)
	}
	if c, v := b.local("POST", annuler, map[string]any{"avant": date(5, 2, 3), "apres": date(6, 1, 1)}); c != 200 || v["date_texte"] != "3 Brume 5" {
		t.Fatalf("annuler : %d %v", c, v)
	}
	if d := lire(); d["an"] != float64(5) || d["jour"] != float64(3) {
		t.Fatalf("date après annulation : %v", d)
	}
	_, j = b.local("GET", "/api/journal?limite=5", nil)
	if !strings.Contains(fmt.Sprint(j), "annulé : du 1 Givre 6 au 3 Brume 5") {
		t.Fatalf("annulation au journal : %v", j)
	}
}

// Avancer le temps est une écriture du MJ : refusée à l'auditeur, au joueur et à l'administrateur.
func TestAvancerTempsRoles(t *testing.T) {
	b, reg := bancServeur(t)
	reg.Creer("joueuse", mdpEssai("joueuse"), false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		return nil
	})
	mj := b.connecter("meneur")
	_, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "campagne", "nom": "Les Marches",
		"data": map[string]any{"date_actuelle": map[string]any{"an": 1, "mois": 1, "jour": 1}}}, mj)
	u := fmt.Sprintf("/api/campagnes/%v/temps", v["id"])
	for _, qui := range []string{"audit", "joueuse"} {
		if c, _, _ := b.proxy("POST", u, map[string]any{"jours": 1}, b.connecter(qui)); c != 403 {
			t.Fatalf("%s avance le temps : %d", qui, c)
		}
		if c, _, _ := b.proxy("POST", u+"/annuler", map[string]any{}, b.connecter(qui)); c != 403 {
			t.Fatalf("%s annule : %d", qui, c)
		}
	}
	if c, _, _ := b.proxy("POST", u, map[string]any{"jours": 1}, b.connecterAdmin("chef", mdpEssai("chef"))); c != 403 {
		t.Fatalf("l'administrateur avance le temps : %d", c)
	}
	if c, v, _ := b.proxy("POST", u, map[string]any{"jours": 2}, mj); c != 200 || v["apres_texte"] == nil {
		t.Fatalf("MJ : %d %v", c, v)
	}
}

// Une campagne changée entre la lecture et l'écriture (autre écran, Claude, synchro) : le pas est
// refusé (conflit), rien n'est écrasé. Une campagne archivée n'avance pas.
func TestAvancerTempsConflit(t *testing.T) {
	b := nouveau(t)
	camp := b.fiche("campagne", "Les Marches", map[string]any{"date_actuelle": map[string]any{"an": 1, "mois": 1, "jour": 1}})
	lue, err := b.s.store.Lire(int64(camp))
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := b.local("PATCH", fmt.Sprintf("/api/entites/%v", camp), map[string]any{"data": map[string]any{"date_actuelle": map[string]any{"an": 1, "mois": 1, "jour": 5}}}); c != 200 {
		t.Fatal("modification")
	}
	cal := b.s.store.Calendrier()
	avant, _ := dateDe(lue.Data["date_actuelle"])
	apres, _ := cal.Ajouter(avant, 1)
	r := httptest.NewRequest("POST", "/", nil)
	if err := b.s.ecrireDate(r, lue, avant, apres, "+1 jour"); !errors.Is(err, store.ErrConflit) {
		t.Fatalf("écriture sur une campagne changée : %v", err)
	}
	_, v := b.local("GET", fmt.Sprintf("/api/entites/%v", camp), nil)
	if d := v["data"].(map[string]any)["date_actuelle"].(map[string]any); d["jour"] != float64(5) {
		t.Fatalf("date écrasée : %v", d)
	}

	if c, _ := b.local("POST", fmt.Sprintf("/api/entites/%v/archive", camp), map[string]any{"archive": true}); c != 200 {
		t.Fatal("archive")
	}
	if c, v := b.local("POST", fmt.Sprintf("/api/campagnes/%v/temps", camp), map[string]any{"jours": 1}); c != 422 || !strings.Contains(fmt.Sprint(v["detail"]), "archivée") {
		t.Fatalf("campagne archivée : %d %v", c, v)
	}
}

// La page des joueurs, ouverte sans mot de passe à la maison, n'avance pas le temps.
func TestAvancerTempsPageLibre(t *testing.T) {
	b, _ := bancReseau(t)
	camp := b.fiche("campagne", "Les Marches", map[string]any{"date_actuelle": map[string]any{"an": 1, "mois": 1, "jour": 1}})
	if c, v := b.local("POST", "/api/acces/joueurs", map[string]any{"active": true}); c != 200 {
		t.Fatalf("ouverture : %d %v", c, v)
	}
	u := fmt.Sprintf("/api/campagnes/%v/temps", camp)
	for _, x := range []string{u, u + "/annuler"} {
		if c, _ := b.joueurLibre("POST", x, map[string]any{"jours": 1}, true); c != 401 && c != 403 {
			t.Fatalf("page libre, POST %s : %d", x, c)
		}
	}
	_, v := b.local("GET", fmt.Sprintf("/api/entites/%v", camp), nil)
	if d := v["data"].(map[string]any)["date_actuelle"].(map[string]any); d["jour"] != float64(1) {
		t.Fatalf("date changée par la page libre : %v", d)
	}
}

// Le nouveau jour ne touche jamais la feuille d'un PJ mort, parti ou archivé, qu'il soit désigné ou
// pris dans « tous » : une liste gardée par l'écran du temps peut être périmée.
func TestNouveauJourHorsJeu(t *testing.T) {
	b := nouveau(t)
	usee := map[string]any{"ressources": vie(10), "utilisations": map[string]any{"halte": map[string]any{"n": 1, "par": "jour"}}}
	ids := map[string]float64{}
	for nom, statut := range map[string]string{"Aelis": "actif", "Milo": "mort", "Nora": "parti", "Olan": "actif"} {
		ids[nom] = b.fiche("pj", nom, map[string]any{"statut": statut})
	}
	if c, _ := b.local("POST", fmt.Sprintf("/api/entites/%v/archive", ids["Olan"]), map[string]any{"archive": true}); c != 200 {
		t.Fatal("archive")
	}
	remplir := func() {
		for nom, id := range ids {
			if c, v := b.local("PUT", fmt.Sprintf("/api/entites/%v/feuille", id), usee); c != 200 {
				t.Fatalf("feuille de %s : %d %v", nom, c, v)
			}
		}
	}
	verifier := func(cas string) {
		for nom, id := range ids {
			_, f := b.local("GET", fmt.Sprintf("/api/entites/%v/feuille", id), nil)
			if rendu := f["utilisations"] == nil; rendu != (nom == "Aelis") {
				t.Errorf("%s, %s : utilisations %v", cas, nom, f["utilisations"])
			}
		}
	}
	remplir()
	if c, v := b.local("POST", "/api/feuilles/nouveau-jour", map[string]any{}); c != 200 || v["feuilles"] != float64(1) {
		t.Fatalf("tous : %d %v", c, v)
	}
	verifier("tous")
	remplir()
	if c, v := b.local("POST", "/api/feuilles/nouveau-jour", map[string]any{"pj": []any{ids["Aelis"], ids["Milo"], ids["Nora"], ids["Olan"]}}); c != 200 || v["feuilles"] != float64(1) {
		t.Fatalf("désignés : %d %v", c, v)
	}
	verifier("désignés")
}
