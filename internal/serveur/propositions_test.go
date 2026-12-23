package serveur

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// Le joueur propose (même feuille verrouillée), le MJ voit la proposition, la valide avec un jet
// corrigé ou la refuse ; rien ne s'applique avant. Le rappel du joueur ne vient jamais d'un champ
// réservé au MJ, ni d'un objet du monde qui ne lui est pas montré.
func TestPropositionsPageJoueurs(t *testing.T) {
	b, _ := bancReseau(t)
	pj, u := feuilleUtiliser(t, b)
	_, v := b.local("GET", u, nil)
	v["notes"] = "MARQUEUR-NOTES-MJ"
	b.local("PUT", u, v)
	b.fiche("pnj", "Commanditaire caché", map[string]any{})
	objet := b.fiche("objet", "Baguette de saule", map[string]any{"detenteur": pj, "resume": "MARQUEUR-RESUME, forgée pour [[Commanditaire caché|un inconnu]] ![[carte.png]]", "effets": "MARQUEUR-EFFETS",
		"secrets": "MARQUEUR-SECRET", "equipement": map[string]any{"utilisation": map[string]any{"conso": "charges", "charges": map[string]any{"restantes": 2, "max": 3},
			"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "1d6"}}}}}})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	_, v = b.local("GET", u, nil)
	fiole := fmt.Sprintf("ligne:%v", ligneNommee(v, "Fiole d'ambre")["id"])
	baguette := fmt.Sprintf("ligne:%v", ligneNommee(v, "Baguette de saule")["id"])
	url := fmt.Sprintf("/api/joueur/pj/%v/utiliser", pj)
	proposer := func(corps map[string]any) (int, string) { return b.joueurLibre("POST", url, corps, true) }

	// aperçus : le rappel du joueur ; l'objet du monde non partagé ne montre rien de sa fiche
	if c, corps := proposer(map[string]any{"source": fiole, "essai": true}); c != 200 || !strings.Contains(corps, "RAPPEL-FIOLE") || !strings.Contains(corps, "1d8+2") {
		t.Fatalf("aperçu fiole : %d %s", c, corps)
	}
	if c, corps := proposer(map[string]any{"source": "capacite:voie du saule#1", "essai": true}); c != 200 || !strings.Contains(corps, "RAPPEL-CAPACITE") {
		t.Fatalf("aperçu capacité : %d %s", c, corps)
	}
	c, corps := proposer(map[string]any{"source": baguette, "essai": true})
	if c != 200 || strings.Contains(corps, "MARQUEUR") {
		t.Fatalf("aperçu d'un objet non partagé : %d %s", c, corps)
	}
	// partagé : son résumé et ses effets, jamais ses secrets
	b.local("POST", fmt.Sprintf("/api/entites/%v/partage", objet), map[string]any{"partage": true})
	c, corps = proposer(map[string]any{"source": baguette, "essai": true})
	if c != 200 || !strings.Contains(corps, "MARQUEUR-RESUME") || strings.Contains(corps, "MARQUEUR-SECRET") || strings.Contains(corps, "MARQUEUR-NOTES") ||
		strings.Contains(corps, "Commanditaire") || strings.Contains(corps, "carte.png") || !strings.Contains(corps, "forgée pour un inconnu") {
		t.Fatalf("aperçu d'un objet partagé : %d %s", c, corps)
	}

	// proposer, feuille verrouillée : le jet est exigé, rien ne s'applique
	if c, _ := proposer(map[string]any{"source": fiole}); c != 422 {
		t.Fatalf("sans jet : %d", c)
	}
	c, corps = proposer(map[string]any{"source": fiole, "jets": []int{6}})
	if c != 200 || !strings.Contains(corps, `"propositions":[{`) || strings.Contains(corps, "MARQUEUR") {
		t.Fatalf("proposition : %d %s", c, corps)
	}
	if _, v := b.local("GET", u, nil); pvDe(v) != 8 || ligneNommee(v, "Fiole d'ambre")["quantite"] != float64(2) || len(effetsDe(v)) != 0 {
		t.Fatalf("appliquée avant le MJ : %v", v)
	}
	// le joueur n'agit pas à la place du MJ
	for _, route := range []string{"/api/feuilles/propositions", fmt.Sprintf("/api/feuilles/%v/propositions/1/valider", pj), fmt.Sprintf("/api/feuilles/%v/propositions/1/refuser", pj)} {
		meth := "POST"
		if strings.HasSuffix(route, "propositions") {
			meth = "GET"
		}
		if c, _ := b.joueurLibre(meth, route, map[string]any{}, true); c == 200 {
			t.Fatalf("%s %s par la page des joueurs", meth, route)
		}
	}
	// ni réécrire ses propositions par sa feuille
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	faux := []any{map[string]any{"id": 1, "source": fiole, "nom": "Triche", "statut": "validee"}}
	_, complete := b.local("GET", u, nil)
	complete["propositions"], complete["PROPOSITIONS"] = faux, faux
	if c, corps := b.joueurLibre("PUT", u, complete, true); c != 200 || strings.Contains(corps, "Triche") || !strings.Contains(corps, `"propositions":[{`) {
		t.Fatalf("propositions réécrites : %d %s", c, corps)
	}
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": false})

	// le MJ la voit, avec son rappel, et la valide avec un jet corrigé
	_, l := b.local("GET", "/api/feuilles/propositions", nil)
	props := l["propositions"].([]any)
	if len(props) != 1 {
		t.Fatalf("propositions du MJ : %v", l)
	}
	p := props[0].(map[string]any)
	if p["pj_nom"] != "Aldric" || p["rappel"] != "RAPPEL-FIOLE" || fmt.Sprint(p["jets"]) != "[6]" || fmt.Sprint(p["des"]) != "[1d8+2]" {
		t.Fatalf("proposition vue du MJ : %v", p)
	}
	valider := fmt.Sprintf("/api/feuilles/%v/propositions/%v/valider", pj, p["id"])
	// la fenêtre a été ouverte sur une autre proposition, ou la feuille a changé depuis : 409
	if c, _ := b.local("POST", valider, map[string]any{"source": "capacite:voie du saule#1"}); c != 409 {
		t.Fatalf("source changée : %d", c)
	}
	if c, _ := b.local("POST", valider, map[string]any{"modifie": p["modifie"].(float64) - 10}); c != 409 {
		t.Fatalf("feuille changée depuis : %d", c)
	}
	c, v = b.local("POST", valider, map[string]any{"source": fiole, "modifie": p["modifie"], "jets": []int{4}})
	if c != 200 || pvDe(v) != 12 || ligneNommee(v, "Fiole d'ambre")["quantite"] != float64(1) || len(effetsDe(v)) != 1 {
		t.Fatalf("validée : %d %v", c, v)
	}
	if c, _ := b.local("POST", valider, map[string]any{}); c != 404 {
		t.Fatalf("validée deux fois : %d", c)
	}
	// le joueur voit le résultat
	_, corps = b.joueurLibre("GET", u, nil, true)
	if !strings.Contains(corps, `"statut":"validee"`) || !strings.Contains(corps, "PV +4") {
		t.Fatalf("résultat chez le joueur : %s", corps)
	}
	// refusée : rien ne se fait
	proposer(map[string]any{"source": "capacite:voie du saule#1"})
	_, l = b.local("GET", "/api/feuilles/propositions", nil)
	n := l["propositions"].([]any)[0].(map[string]any)["id"]
	if c, v = b.local("POST", fmt.Sprintf("/api/feuilles/%v/propositions/%v/refuser", pj, n), map[string]any{"motif": "Pas maintenant"}); c != 200 || res(v, "pm", "actuel") != float64(2) {
		t.Fatalf("refusée : %d %v", c, v)
	}
	if _, corps = b.joueurLibre("GET", u, nil, true); !strings.Contains(corps, `"statut":"refusee"`) || !strings.Contains(corps, "Pas maintenant") {
		t.Fatalf("refus chez le joueur : %s", corps)
	}
	// retirée par le joueur
	proposer(map[string]any{"source": fiole, "jets": []int{3}})
	_, v = b.local("GET", u, nil)
	var attente any
	for _, x := range v["propositions"].([]any) {
		if x.(map[string]any)["statut"] == nil {
			attente = x.(map[string]any)["id"]
		}
	}
	retirer := fmt.Sprintf("/api/joueur/pj/%v/propositions/%v/retirer", pj, attente)
	if c, _ := b.joueurLibre("POST", retirer, map[string]any{}, true); c != 200 {
		t.Fatalf("retirée : %d", c)
	}
	if c, _ := b.joueurLibre("POST", retirer, map[string]any{}, true); c != 404 {
		t.Fatalf("retirée deux fois : %d", c)
	}
	// cinq en attente au plus
	for i := 0; i < 6; i++ {
		c, _ = proposer(map[string]any{"source": fiole, "jets": []int{1}})
	}
	if c != 422 {
		t.Fatalf("sixième proposition : %d", c)
	}
	_, j := b.local("GET", "/api/journal", nil)
	for _, attendu := range []string{"utilisation proposée", "proposée par le joueur de Aldric", "utilisation refusée", "proposition retirée"} {
		if !strings.Contains(j["_liste"].(string), attendu) {
			t.Fatalf("journal sans %q : %s", attendu, j["_liste"])
		}
	}
	// feuilles coupées : 404
	b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": false})
	if c, _ := proposer(map[string]any{"source": fiole, "essai": true}); c != 404 {
		t.Fatalf("feuilles coupées : %d", c)
	}
}

// Compte joueur d'un serveur : il propose pour son PJ seulement, ne tranche rien.
func TestPropositionsCompteJoueur(t *testing.T) {
	b, reg := bancServeur(t)
	mj := b.connecter("meneur")
	creer := func(nom string) float64 {
		c, v, _ := b.proxy("POST", "/api/entites", map[string]any{"type": "pj", "nom": nom, "data": map[string]any{"statut": "actif"}}, mj)
		if c != 201 {
			t.Fatalf("PJ : %d %v", c, v)
		}
		pj := v["id"].(float64)
		b.proxy("PUT", fmt.Sprintf("/api/entites/%v/feuille", pj), map[string]any{"ressources": vie(10, 5), "inventaire": []any{map[string]any{"nom": "Fiole d'ambre", "quantite": 1,
			"utilisation": map[string]any{"effet": map[string]any{"immediat": []any{map[string]any{"cible": "pv", "formule": "2"}}}}}}}, mj)
		b.proxy("POST", fmt.Sprintf("/api/entites/%v/partage", pj), map[string]any{"partage": true}, mj)
		return pj
	}
	b.proxy("POST", "/api/pack/import", json.RawMessage(reglesEffets), mj)
	pj, autre := creer("Aldric"), creer("Brune")
	if _, err := reg.Creer("joueuse", "mot-de-passe-esueuoj", false); err != nil {
		t.Fatal(err)
	}
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		c.Persos[b.s.store.ID()] = int64(pj)
		return nil
	})
	joueuse := b.connecter("joueuse")
	if c, v, _ := b.proxy("POST", fmt.Sprintf("/api/joueur/pj/%v/utiliser", pj), map[string]any{"source": "ligne:1"}, joueuse); c != 200 {
		t.Fatalf("proposition : %d %v", c, v)
	}
	if c, _, _ := b.proxy("POST", fmt.Sprintf("/api/joueur/pj/%v/utiliser", autre), map[string]any{"source": "ligne:1"}, joueuse); c != 404 {
		t.Fatalf("pour un autre PJ : %d", c)
	}
	for _, route := range []string{fmt.Sprintf("/api/feuilles/%v/propositions/1/valider", pj), fmt.Sprintf("/api/feuilles/%v/utiliser", pj)} {
		if c, _, _ := b.proxy("POST", route, map[string]any{"source": "ligne:1"}, joueuse); c != 403 {
			t.Fatalf("%s par le compte joueur : %d", route, c)
		}
	}
	for _, route := range []string{"/api/feuilles/propositions", "/api/feuilles/propositions/direct"} {
		if c, _, _ := b.proxy("GET", route, nil, joueuse); c != 403 {
			t.Fatalf("%s par le compte joueur : %d", route, c)
		}
	}
	// l'auditeur lit la liste, ne tranche rien
	audit := b.connecter("audit")
	if c, v, _ := b.proxy("GET", "/api/feuilles/propositions", nil, audit); c != 200 || len(v["propositions"].([]any)) != 1 {
		t.Fatalf("liste par l'auditeur : %d %v", c, v)
	}
	for _, fin := range []string{"valider", "refuser"} {
		if c, _, _ := b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/propositions/1/%s", pj, fin), map[string]any{}, audit); c != 403 {
			t.Fatalf("%s par l'auditeur : %d", fin, c)
		}
	}
	c, v, _ := b.proxy("GET", "/api/feuilles/propositions", nil, mj)
	if c != 200 || len(v["propositions"].([]any)) != 1 {
		t.Fatalf("propositions du MJ : %d %v", c, v)
	}
	if c, v, _ = b.proxy("POST", fmt.Sprintf("/api/feuilles/%v/propositions/1/valider", pj), map[string]any{}, mj); c != 200 || res(v, "pv", "actuel") != float64(7) {
		t.Fatalf("validée : %d %v", c, v)
	}
}

// Le direct du MJ : prévenu de chaque proposition qui arrive, est retirée ou tranchée, sans nom ni
// chiffre ; fermé à la page des joueurs et aux autres sites.
func TestPropositionsDirect(t *testing.T) {
	b, _ := bancReseau(t)
	pj, u := feuilleUtiliser(t, b)
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	_, v := b.local("GET", u, nil)
	fiole := fmt.Sprintf("ligne:%v", ligneNommee(v, "Fiole d'ambre")["id"])
	if c, _ := b.joueurLibre("GET", "/api/feuilles/propositions/direct", nil, true); c == 200 || c == 101 {
		t.Fatalf("direct du MJ par la page des joueurs : %d", c)
	}
	srv := httptest.NewServer(b.s)
	defer srv.Close()
	adresse := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/feuilles/propositions/direct"
	if _, rep, err := websocket.DefaultDialer.Dial(adresse, http.Header{"Origin": {"http://ailleurs.example"}}); err == nil || rep == nil || rep.StatusCode != 403 {
		t.Fatalf("connexion depuis un autre site acceptée : %v", err)
	}
	conn, _, err := websocket.DefaultDialer.Dial(adresse, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	lire := func() string {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, m, err := conn.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		return string(m)
	}
	if m := lire(); m != `{"relie":false,"type":"etat"}` {
		t.Fatalf("à la connexion : %s", m)
	}
	url := fmt.Sprintf("/api/joueur/pj/%v/utiliser", pj)
	b.joueurLibre("POST", url, map[string]any{"source": fiole, "jets": []int{3}}, true)
	if m := lire(); m != `{"type":"propositions"}` {
		t.Fatalf("proposition : %s", m)
	}
	// à chaque signal, la liste relue par l'écran du MJ ne porte plus la proposition tranchée
	// ailleurs : sa fenêtre se ferme (frontend/js/jets-choix.js, TestJetsChoixJS)
	attend := func(quoi string, n int) {
		t.Helper()
		_, v := b.local("GET", "/api/feuilles/propositions", nil)
		if l := v["propositions"].([]any); len(l) != n {
			t.Fatalf("%s : %d propositions en attente, %d attendues (%v)", quoi, len(l), n, l)
		}
	}
	attend("proposée", 1)
	b.local("POST", fmt.Sprintf("/api/feuilles/%v/propositions/1/refuser", pj), map[string]any{})
	if m := lire(); m != `{"type":"propositions"}` {
		t.Fatalf("refus : %s", m)
	}
	attend("refusée", 0)
	b.joueurLibre("POST", url, map[string]any{"source": fiole, "jets": []int{3}}, true)
	lire()
	b.joueurLibre("POST", fmt.Sprintf("/api/joueur/pj/%v/propositions/2/retirer", pj), map[string]any{}, true)
	if m := lire(); m != `{"type":"propositions"}` {
		t.Fatalf("retrait : %s", m)
	}
	attend("retirée", 0)
	b.joueurLibre("POST", url, map[string]any{"source": fiole, "jets": []int{3}}, true)
	lire()
	if c, v := b.local("POST", fmt.Sprintf("/api/feuilles/%v/propositions/2/valider", pj), map[string]any{}); c != 200 {
		t.Fatalf("validation : %d %v", c, v)
	}
	if m := lire(); m != `{"type":"propositions"}` {
		t.Fatalf("validation : %s", m)
	}
	attend("validée", 0)
	// feuilles coupées : 404, avant tout WebSocket
	b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": false})
	if c, _ := b.local("GET", "/api/feuilles/propositions/direct", nil); c != 404 {
		t.Fatalf("feuilles coupées : %d", c)
	}
}
