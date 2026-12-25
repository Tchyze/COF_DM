package serveur

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Des monnaies inventées : quatre, dont une sans abrégé ; puis une seule.
const (
	quatreMonnaies = `{"monnaies":[{"cle":"ambre","nom":"Ambre","abrege":"am","vaut":1000},{"cle":"nacre","nom":"Nacre","vaut":50},{"cle":"sel","nom":"Sel","abrege":"sl","vaut":7},{"cle":"grain","nom":"Grain","vaut":1}]}`
	uneMonnaie     = `{"monnaies":[{"cle":"bon","nom":"Bon","vaut":1}]}`
)

type bancMonnaies struct {
	*banc
	t                  *testing.T
	camp, pj, autre    float64
	pot, feuille, rang string
}

func nouveauMonnaies(t *testing.T, b *banc) *bancMonnaies {
	m := &bancMonnaies{banc: b, t: t}
	m.camp = b.fiche("campagne", "Les Brumes", nil)
	m.pj = b.fiche("pj", "Aldric", map[string]any{"campagne": m.camp, "statut": "actif"})
	m.autre = b.fiche("pj", "Brune", map[string]any{"campagne": m.camp, "statut": "actif"})
	m.pot = fmt.Sprintf("/api/campagnes/%v/pot", m.camp)
	m.feuille = fmt.Sprintf("/api/entites/%v/feuille", m.pj)
	return m
}

func (m *bancMonnaies) importer(surcharge string) {
	m.t.Helper()
	if c, v := m.local("POST", "/api/pack/import?confirmer=1", json.RawMessage(packEssai(surcharge))); c != 200 {
		m.t.Fatalf("pack : %d %v", c, v)
	}
}

func (m *bancMonnaies) faire(code int, methode, url string, corps any) map[string]any {
	m.t.Helper()
	c, v := m.local(methode, url, corps)
	if c != code {
		m.t.Fatalf("%s %s %s : %d %v, attendu %d", methode, url, toJSON(corps), c, v, code)
	}
	return v
}

func (m *bancMonnaies) bourse(attendu string) {
	m.t.Helper()
	v := m.faire(200, "GET", m.feuille, nil)
	if x := toJSON(v["bourse"]); x != attendu {
		m.t.Fatalf("bourse : %s, attendu %s", x, attendu)
	}
}

func TestMonnaiesDuPack(t *testing.T) {
	b := nouveau(t)
	m := nouveauMonnaies(t, b)
	b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": true})

	// sans pack : les monnaies du pack minimal, partout
	v := m.faire(200, "GET", "/api/pack", nil)
	if x := toJSON(v["monnaies"]); !strings.Contains(x, `"cle":"po"`) || !strings.Contains(x, `"cle":"pc"`) {
		t.Fatalf("monnaies sans pack : %s", x)
	}
	m.faire(200, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"po": 3}})
	m.bourse(`{"pa":0,"pc":0,"po":3}`)
	m.faire(422, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"ambre": 1}})
	m.faire(422, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"po": -1}})
	m.faire(422, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"po": 2 * modele.MaxTotal}})
	m.faire(422, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"ambre": 1}})
	m.faire(422, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"po": -1}})
	m.faire(422, "POST", "/api/entites", map[string]any{"type": "rencontre", "nom": "X",
		"data": map[string]any{"butin_chiffre": map[string]any{"pieces": map[string]any{"ambre": 1}}}})
	renc := b.fiche("rencontre", "Gué", map[string]any{"campagne": m.camp, "butin_chiffre": map[string]any{"pieces": map[string]any{"po": 6}}})
	v = m.faire(200, "GET", fmt.Sprintf("/api/entites/%v", renc), nil)
	if x := toJSON(v["data"].(map[string]any)["butin_chiffre"]); x != `{"pieces":{"pa":0,"pc":0,"po":6}}` {
		t.Fatalf("forme rangée du butin : %s", x)
	}

	// le pack change : l'ancienne monnaie est gardée et signalée, sur la feuille, le pot et le butin
	v = m.faire(200, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"po": 9}})
	if x := toJSON(v["pieces"]); x != `{"pa":0,"pc":0,"po":9}` {
		t.Fatalf("pot : %s", x)
	}
	m.importer(quatreMonnaies)
	v = m.faire(200, "GET", m.feuille, nil)
	if x := toJSON(v["inconnues"]); !strings.Contains(x, `"monnaie.po"`) || strings.Contains(x, "monnaie.pa") {
		t.Fatalf("inconnues de la feuille : %s", x)
	}
	// le MJ enregistre ce qu'il a lu, puis sans la monnaie inconnue : rien ne se perd
	v = m.faire(200, "PUT", m.feuille, v)
	m.bourse(`{"ambre":0,"grain":0,"nacre":0,"po":3,"sel":0}`)
	m.faire(200, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"ambre": 2}})
	m.bourse(`{"ambre":2,"grain":0,"nacre":0,"po":3,"sel":0}`)
	m.faire(422, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"po": 4}})
	m.faire(422, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"pa": 4}})

	v = m.faire(200, "GET", m.pot, nil)
	if x := toJSON(v["inconnues"]); x != `["monnaie.po"]` || len(v["monnaies"].([]any)) != 4 {
		t.Fatalf("pot : %v", v)
	}
	m.faire(422, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"po": 1}})
	v = m.faire(200, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"ambre": 7, "grain": 5}})
	if x := toJSON(v["pieces"]); x != `{"ambre":7,"grain":5,"nacre":0,"po":9,"sel":0}` {
		t.Fatalf("pot après ajout : %s", x)
	}
	// partage monnaie par monnaie, le reste au pot, sans change
	v = m.faire(200, "POST", m.pot+"/partager", map[string]any{"pj": m.pj, "pieces": map[string]any{"ambre": 3, "grain": 2}})
	if x := toJSON(v["pieces"]); x != `{"ambre":4,"grain":3,"nacre":0,"po":9,"sel":0}` {
		t.Fatalf("reste au pot : %s", x)
	}
	m.bourse(`{"ambre":5,"grain":2,"nacre":0,"po":3,"sel":0}`)
	if x := toJSON(v["historique"]); !strings.Contains(x, `"grain":2`) {
		t.Fatalf("historique : %s", x)
	}
	m.faire(422, "POST", m.pot+"/partager", map[string]any{"pj": m.pj, "pieces": map[string]any{"ambre": 5}})
	journal := toJSON(m.faire(200, "GET", "/api/journal", nil))
	if !strings.Contains(journal, "3 am, 2 Grain") {
		t.Fatalf("journal : %s", journal)
	}
	// la monnaie inconnue du pot se partage encore, puis le partage s'annule
	v = m.faire(200, "POST", m.pot+"/partager", map[string]any{"pj": m.pj, "pieces": map[string]any{"po": 4}})
	m.bourse(`{"ambre":5,"grain":2,"nacre":0,"po":7,"sel":0}`)
	h := v["historique"].([]any)
	m.faire(200, "POST", fmt.Sprintf("%s/partages/%v/annuler", m.pot, h[len(h)-1].(map[string]any)["id"]), map[string]any{})
	m.bourse(`{"ambre":5,"grain":2,"nacre":0,"po":3,"sel":0}`)

	// le butin d'une rencontre garde l'ancienne monnaie à l'enregistrement, même vidé par un écran
	u := fmt.Sprintf("/api/entites/%v", renc)
	v = m.faire(200, "GET", u, nil)
	if x := toJSON(v["inconnues"]); x != `["monnaie.po"]` {
		t.Fatalf("butin signalé : %v", v["inconnues"])
	}
	butin := func(envoi any, attendu string) {
		t.Helper()
		v := m.faire(200, "PATCH", u, map[string]any{"data": map[string]any{"butin_chiffre": envoi}})
		if x := toJSON(v["data"].(map[string]any)["butin_chiffre"]); x != attendu {
			t.Fatalf("butin : %s, attendu %s", x, attendu)
		}
	}
	butin(map[string]any{"pieces": map[string]any{"sel": 1}}, `{"pieces":{"ambre":0,"grain":0,"nacre":0,"po":6,"sel":1}}`)
	butin(nil, `{"pieces":{"ambre":0,"grain":0,"nacre":0,"po":6,"sel":0}}`)
	m.faire(422, "PATCH", u, map[string]any{"data": map[string]any{"butin_chiffre": map[string]any{"pieces": map[string]any{"po": 8}}}})
	v = m.faire(200, "PUT", u, map[string]any{"nom": "Gué", "data": map[string]any{"campagne": m.camp}})
	if x := toJSON(v["data"].(map[string]any)["butin_chiffre"]); !strings.Contains(x, `"po":6`) {
		t.Fatalf("butin après un remplacement : %s", x)
	}
	v = m.faire(200, "POST", u+"/verser-butin", map[string]any{})
	if x := toJSON(v["pieces"]); x != `{"ambre":4,"grain":3,"nacre":0,"po":15,"sel":0}` {
		t.Fatalf("versement : %s", x)
	}

	// pack à une monnaie : tout le reste est gardé ; le MJ retire une inconnue en la mettant à zéro
	m.importer(uneMonnaie)
	v = m.faire(200, "GET", m.feuille, nil)
	m.faire(200, "PUT", m.feuille, v)
	m.bourse(`{"ambre":5,"bon":0,"grain":2,"po":3}`)
	m.faire(200, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"bon": 2, "po": 0}})
	m.bourse(`{"ambre":5,"bon":2,"grain":2}`)

	// pas de débordement : le pot refuse, la feuille et le pot ne bougent pas
	m.faire(200, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"bon": modele.MaxTotal}})
	m.faire(422, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"bon": 1}})
	m.faire(422, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"bon": int64(1<<63 - 1)}})
	m.faire(422, "POST", m.pot+"/partager", map[string]any{"pj": m.pj, "pieces": map[string]any{"bon": modele.MaxTotal}})
	m.bourse(`{"ambre":5,"bon":2,"grain":2}`)

	// le pack retiré : les monnaies par défaut reviennent
	m.faire(200, "DELETE", "/api/pack?confirmer=1", nil)
	m.bourse(`{"ambre":5,"bon":2,"grain":2,"pa":0,"pc":0,"po":0}`)
}

// Ce qu'un joueur ne voit pas d'une monnaie que le pack n'a plus : ni sur sa feuille, ni au pot ; ce
// qu'il enregistre ou propose ne l'efface pas.
func TestMonnaiesInconnuesJoueur(t *testing.T) {
	b, _ := bancReseau(t)
	m := nouveauMonnaies(t, b)
	b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": true, "page_joueurs": true})
	m.faire(200, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"po": 7777}})
	m.faire(200, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"po": 8888}})
	m.faire(200, "POST", m.pot+"/propositions", map[string]any{"pj": m.pj, "pieces": map[string]any{"po": 4444}})
	m.faire(200, "POST", m.pot+"/partager", map[string]any{"pj": m.autre, "pieces": map[string]any{"po": 1111}})
	m.importer(quatreMonnaies)
	m.faire(200, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"sel": 6}})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	lire := func(code int, methode, url string, corps any) map[string]any {
		t.Helper()
		c, x := b.joueurLibre(methode, url, corps, true)
		if c != code {
			t.Fatalf("%s %s : %d %s", methode, url, c, x)
		}
		for _, secret := range []string{`"po"`, "7777", "8888", "4444", "1111", "monnaie.po"} {
			if strings.Contains(x, secret) {
				t.Errorf("%s %s : « %s » dans %s", methode, url, secret, x)
			}
		}
		var v map[string]any
		_ = json.Unmarshal([]byte(x), &v)
		return v
	}
	u := m.feuille
	v := lire(200, "GET", u, nil)
	if x := toJSON(v["bourse"]); x != `{"ambre":0,"grain":0,"nacre":0,"sel":0}` {
		t.Fatalf("bourse du joueur : %s", x)
	}
	lire(200, "GET", "/api/pack", nil)
	v["bourse"].(map[string]any)["sel"] = 2
	lire(200, "PUT", u, v)
	lire(200, "PUT", u, map[string]any{"bourse": map[string]any{"sel": 3, "po": 0}})
	lire(422, "PUT", u, map[string]any{"bourse": map[string]any{"po": 1}})
	m.bourse(`{"ambre":0,"grain":0,"nacre":0,"po":7777,"sel":3}`)

	pot := lire(200, "GET", fmt.Sprintf("/api/joueur/pot?pj=%v", m.pj), nil)
	if x := toJSON(pot["pieces"]); x != `{"ambre":0,"grain":0,"nacre":0,"sel":6}` || len(pot["propositions"].([]any)) != 0 {
		t.Fatalf("pot du joueur : %v", pot)
	}
	// ni l'existence de la monnaie cachée, ni ce que le pot en a
	for _, p := range []map[string]any{{"po": 1}, {"po": 999999}} {
		c, x := b.joueurLibre("POST", "/api/joueur/pot/propositions", map[string]any{"pj": m.pj, "pieces": p}, true)
		if c != 422 || !strings.Contains(x, "Monnaie inconnue") {
			t.Fatalf("proposition cachée : %d %s", c, x)
		}
	}
	lire(422, "POST", "/api/joueur/pot/propositions", map[string]any{"pj": m.pj, "pieces": map[string]any{"sel": 99}})
	lire(200, "POST", "/api/joueur/pot/propositions", map[string]any{"pj": m.pj, "pieces": map[string]any{"sel": 5}})
	mj := m.faire(200, "GET", m.pot, nil)
	if x := toJSON(mj["pieces"]); x != `{"ambre":0,"grain":0,"nacre":0,"po":7777,"sel":6}` {
		t.Fatalf("pot du MJ : %s", x)
	}
	props := mj["propositions"].([]any)
	m.faire(200, "POST", fmt.Sprintf("%s/propositions/%v/valider", m.pot, props[len(props)-1].(map[string]any)["id"]), map[string]any{})
	m.bourse(`{"ambre":0,"grain":0,"nacre":0,"po":7777,"sel":8}`)
	lire(200, "GET", fmt.Sprintf("/api/joueur/pot?pj=%v", m.pj), nil)
}

// La séance se lit chez les joueurs : le butin versé n'y note pas une monnaie que le pack n'a plus.
func TestMonnaieInconnueSeance(t *testing.T) {
	b := nouveau(t)
	m := nouveauMonnaies(t, b)
	seance := b.fiche("seance", "Séance 3", map[string]any{"campagne": m.camp})
	verser := func(nom string, pieces map[string]any) string {
		renc := b.fiche("rencontre", nom, map[string]any{"campagne": m.camp, "seance": seance, "butin_chiffre": map[string]any{"pieces": pieces}})
		if pieces["sel"] == nil {
			m.importer(quatreMonnaies)
		} else {
			m.faire(200, "PATCH", fmt.Sprintf("/api/entites/%v", renc), map[string]any{"data": map[string]any{"butin_chiffre": map[string]any{"pieces": pieces}}})
		}
		m.faire(200, "POST", fmt.Sprintf("/api/entites/%v/verser-butin", renc), map[string]any{})
		return toJSON(m.faire(200, "GET", fmt.Sprintf("/api/entites/%v", seance), nil)["data"])
	}
	if x := verser("Gué", map[string]any{"po": 6543}); strings.Contains(x, "6543") || strings.Contains(x, "Gué") {
		t.Fatalf("séance : %s", x)
	}
	if x := verser("Pont", map[string]any{"sel": 4}); !strings.Contains(x, "Pont : 4 sl") {
		t.Fatalf("séance : %s", x)
	}
	if x := toJSON(m.faire(200, "GET", "/api/journal", nil)); !strings.Contains(x, "6543 po") {
		t.Fatal("le journal du MJ garde le montant")
	}
}

// Un écran ouvert avant un changement de pack enregistre sans les monnaies qu'il ne connaît pas : elles
// restent.
func TestBourseEcranPerime(t *testing.T) {
	b := nouveau(t)
	m := nouveauMonnaies(t, b)
	b.local("PUT", "/api/fonctionnalites", map[string]any{"feuilles": true})
	m.faire(200, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"po": 77}})
	m.importer(quatreMonnaies)
	m.faire(200, "DELETE", "/api/pack?confirmer=1", nil)
	m.faire(200, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"pa": 1}})
	m.bourse(`{"pa":1,"pc":0,"po":77}`)
	m.faire(200, "PUT", m.feuille, map[string]any{"bourse": map[string]any{"po": 0}})
	m.bourse(`{"pa":1,"pc":0,"po":0}`)
}

// Beaucoup de monnaies gardées ne rendent pas un pot illisible ; un pot illisible n'est pas remplacé.
func TestPotJamaisPerdu(t *testing.T) {
	b := nouveau(t)
	m := nouveauMonnaies(t, b)
	pieces := map[string]int{}
	for i := range 900 {
		pieces[fmt.Sprintf("m%d", i)] = i + 1
	}
	brut, _ := json.Marshal(map[string]any{"campagne": m.camp, "pieces": pieces})
	id, err := b.s.store.CreerDoc("pots", brut, "", "")
	if err != nil {
		t.Fatal(err)
	}
	v := m.faire(200, "POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"po": 1}})
	if len(v["pieces"].(map[string]any)) != 903 {
		t.Fatalf("%d monnaies", len(v["pieces"].(map[string]any)))
	}
	if _, err := b.s.store.MajDoc("pots", id.ID, []byte(fmt.Sprintf(`{"campagne":%v,"pieces":{"po":-4}}`, m.camp)), "", ""); err != nil {
		t.Fatal(err)
	}
	if c, _ := b.local("POST", m.pot+"/ajouter", map[string]any{"pieces": map[string]any{"po": 1}}); c < 400 {
		t.Fatal("pot illisible remplacé :", c)
	}
	if l, _ := b.s.store.ListerDocs("pots"); len(l) != 1 {
		t.Fatal(len(l), "pots")
	}
}
