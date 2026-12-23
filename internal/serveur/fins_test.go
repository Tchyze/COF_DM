package serveur

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tchyze/cof_dm/internal/comptes"
	"github.com/Tchyze/cof_dm/internal/store"
)

// finsDuCorps : les morts et les partis d'une réponse de GET /api/joueur/fins, par nom.
func finsDuCorps(t *testing.T, corps string) (morts, partis map[string]map[string]any) {
	t.Helper()
	var v struct {
		Morts  []map[string]any `json:"morts"`
		Partis []map[string]any `json:"partis"`
	}
	if err := json.Unmarshal([]byte(corps), &v); err != nil {
		t.Fatalf("réponse illisible : %v %s", err, corps)
	}
	morts, partis = map[string]map[string]any{}, map[string]map[string]any{}
	for _, x := range v.Morts {
		morts[x["nom"].(string)] = x
	}
	for _, x := range v.Partis {
		partis[x["nom"].(string)] = x
	}
	return morts, partis
}

// À la maison : un PJ mort reste lisible (feuille, aides reçues, agenda, sondages, cloche), et plus
// rien ne se fait en son nom : feuille (même déverrouillée), montée de niveau, réponse à une séance,
// vote, proposition de partage du pot, jet de dés ; le MJ ne lui accorde plus de niveau. Tous ces
// refus sont des 403 du serveur. Marquer sa cloche lue reste permis (ce n'est pas une action de jeu).
func TestPJHorsJeuLectureSeule(t *testing.T) {
	b, _ := bancReseau(t)
	marche := b.fiche("campagne", "La Marche", nil)
	arwen := b.fiche("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa", "niveau": 1})
	id := ftoa(arwen)
	b.local("PUT", "/api/entites/"+id+"/feuille", map[string]any{"ressources": vie(6)})
	seance := b.fiche("seance", "Séance 8", map[string]any{"campagne": marche, "date_reelle": "2099-03-06", "heure": "14:00"})
	c, sd := b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "titre": "Mars", "creneaux": []any{map[string]any{"date": "2099-03-13"}}})
	if c != 201 {
		t.Fatalf("sondage : %d %v", c, sd)
	}
	aide := b.fiche("aide", "Lettre", map[string]any{"forme": "lettre", "campagne": marche, "contenu": "Rendez-vous au moulin."})
	if c, v := b.local("POST", fmt.Sprintf("/api/aides/%v/envoyer", aide), map[string]any{"qui": []any{arwen}}); c != 200 {
		t.Fatalf("envoi de l'aide : %d %v", c, v)
	}
	b.local("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}) // accordé de son vivant
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	b.local("PUT", "/api/joueurs/edition", map[string]any{"active": true})
	if c, _ := b.local("PATCH", "/api/entites/"+id, map[string]any{"data": map[string]any{"statut": "mort"}}); c != 200 {
		t.Fatalf("mort d'Arwen : %d", c)
	}

	pj := "?pj=" + id
	for _, a := range []struct {
		quoi, methode, url string
		corps              any
	}{
		{"feuille", "PUT", "/api/entites/" + id + "/feuille", map[string]any{"ressources": vie(1)}},
		{"montée de niveau", "POST", "/api/joueur/pj/" + id + "/niveau", map[string]any{"vie": 2}},
		{"réponse à une séance", "POST", "/api/joueur/agenda/" + ftoa(seance) + "/reponse" + pj, map[string]any{"reponse": "présent"}},
		{"vote", "POST", fmt.Sprintf("/api/joueur/sondages/%v/vote", sd["id"]) + pj, map[string]any{"creneau": premierCreneau(sd), "reponse": "oui"}},
		{"partage du pot", "POST", "/api/joueur/pot/propositions", map[string]any{"pj": arwen, "pieces": map[string]any{"po": 1}}},
		{"jet de dés", "POST", "/api/joueur/des", map[string]any{"formule": "1d20", "pj": arwen}},
	} {
		if c, corps := b.joueurLibre(a.methode, a.url, a.corps, true); c != 403 || !strings.Contains(corps, "plus en jeu") {
			t.Errorf("%s pour un PJ mort : %d %s", a.quoi, c, corps)
		}
	}
	// sa cloche se marque lue (une notification reçue de son vivant)
	if _, err := b.s.store.Notifier(store.NouvelleNotif{Genre: "message", Titre: "Un mot du MJ"}, int64(arwen)); err != nil {
		t.Fatal(err)
	}
	if c, corps := b.joueurLibre("GET", "/api/joueur/notifications"+pj, nil, false); c != 200 || !strings.Contains(corps, `"non_lues":1`) {
		t.Fatalf("cloche d'un PJ mort : %d %s", c, corps)
	}
	if c, corps := b.joueurLibre("POST", "/api/joueur/notifications/lues"+pj, map[string]any{"ids": []any{}}, true); c != 200 || !strings.Contains(corps, `"non_lues":0`) {
		t.Errorf("notifications marquées lues pour un PJ mort : %d %s", c, corps)
	}
	if c, _ := b.local("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": true}); c != 403 {
		t.Errorf("niveau accordé par le MJ à un PJ mort : %d", c)
	}
	if c, _ := b.local("POST", "/api/feuilles/"+id+"/niveau/accorder", map[string]any{"accorde": false}); c != 200 {
		t.Errorf("accord retiré par le MJ : %d", c)
	}
	// la lecture reste
	for _, u := range []string{"/api/entites/" + id + "/feuille", "/api/joueur/documents" + pj, "/api/joueur/notifications" + pj, "/api/joueur/pot" + pj} {
		if c, corps := b.joueurLibre("GET", u, nil, false); c != 200 {
			t.Errorf("lecture %s : %d %s", u, c, corps)
		}
	}
	if _, corps := b.joueurLibre("GET", "/api/joueur/documents"+pj, nil, false); !strings.Contains(corps, "Lettre") {
		t.Errorf("aides reçues d'un PJ mort : %s", corps)
	}
	// il ne se choisit plus, mais se relit avec ?fins=1 (sa fin comprise)
	if _, corps := b.joueurLibre("GET", "/api/joueur/pj", nil, false); strings.Contains(corps, "Arwen") {
		t.Errorf("PJ mort proposé au choix : %s", corps)
	}
	if _, corps := b.joueurLibre("GET", "/api/joueur/pj?fins=1&pj="+id, nil, false); !strings.Contains(corps, `"nom":"Arwen"`) || !strings.Contains(corps, `"fin":{`) {
		t.Errorf("PJ mort avec ?fins=1 : %s", corps)
	}
	// agenda, rappel et sondages se lisent, sans plus proposer de répondre pour lui
	if _, corps := b.joueurLibre("GET", "/api/joueur/agenda"+pj, nil, false); !strings.Contains(corps, "Séance 8") || !strings.Contains(corps, `"mon_pj":0`) {
		t.Errorf("agenda d'un PJ mort : %s", corps)
	}
	if _, corps := b.joueurLibre("GET", "/api/joueur/agenda/prochaine"+pj, nil, false); !strings.Contains(corps, `"mon_pj":0`) || strings.Contains(corps, "ma_reponse") {
		t.Errorf("rappel d'un PJ mort : %s", corps)
	}
	if _, corps := b.joueurLibre("GET", "/api/joueur/sondages"+pj, nil, false); !strings.Contains(corps, `"Mars"`) || !strings.Contains(corps, `"mon_pj":0`) {
		t.Errorf("sondages d'un PJ mort : %s", corps)
	}
	// parti, c'est la même chose ; revenu en jeu, il agit de nouveau
	b.local("PATCH", "/api/entites/"+id, map[string]any{"data": map[string]any{"statut": "parti"}})
	if c, _ := b.joueurLibre("POST", "/api/joueur/des", map[string]any{"formule": "1d20", "pj": arwen}, true); c != 403 {
		t.Errorf("jet d'un PJ parti : %d", c)
	}
	b.local("PATCH", "/api/entites/"+id, map[string]any{"data": map[string]any{"statut": "actif"}})
	if c, corps := b.joueurLibre("POST", "/api/joueur/agenda/"+ftoa(seance)+"/reponse"+pj, map[string]any{"reponse": "présent"}, true); c != 200 {
		t.Errorf("réponse d'un PJ revenu en jeu : %d %s", c, corps)
	}
}

// Page des joueurs, à la maison : le Cimetière et les Partis de ses campagnes, avec la fin de chacun
// (date du monde, séance de sa campagne, circonstance aux liens réduits), sans rien de réservé au
// MJ : ni le champ secret du PJ, ni les notes de la séance, ni un PJ d'une autre campagne, ni un
// identifiant de campagne ou de séance.
func TestFinsJoueursLibre(t *testing.T) {
	b, _ := bancReseau(t)
	marche := b.fiche("campagne", "La Marche", map[string]any{"notes": "SECRET-CAMPAGNE"})
	autre := b.fiche("campagne", "Sans Léa", nil)
	arwen := b.fiche("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa"})
	s7 := b.fiche("seance", "Séance 7", map[string]any{"campagne": marche, "notes": "SECRET-NOTES-SEANCE"})
	sx := b.fiche("seance", "SECRET-SEANCE-AUTRE", map[string]any{"campagne": autre})
	b.fiche("pnj", "Château secret", map[string]any{"secrets": "SECRET-PNJ"})
	b.fiche("pj", "Vieux", map[string]any{"campagne": marche, "joueur": "Léa", "statut": "mort", "niveau": 4, "peuple": "Sélénite", "profil": "Passeur",
		"secrets": "SECRET-PJ", "historique": "Né dans les mines.", "fin_date": map[string]any{"an": 1205, "mois": 3, "jour": 12},
		"fin_seance": s7, "fin_circonstance": "Tombé du haut de [[Château secret|la tour]]."})
	b.fiche("pj", "Cid", map[string]any{"campagne": marche, "joueur": "Hugo", "statut": "parti", "fin_seance": sx, "fin_circonstance": "Reparti vers le sud."})
	b.fiche("pj", "SECRET-PJ-AUTRE", map[string]any{"campagne": autre, "joueur": "Zoé", "statut": "mort"})
	b.fiche("pj", "Arch", map[string]any{"campagne": marche, "statut": "mort"})
	b.local("POST", "/api/entites/"+ftoa(b.fiche("pj", "Archivé", map[string]any{"campagne": marche, "statut": "mort"}))+"/archive", map[string]any{"archive": true})

	lire := func() (int, string) { return b.joueurLibre("GET", "/api/joueur/fins?pj="+ftoa(arwen), nil, false) }
	if c, _ := lire(); c != 401 {
		t.Fatalf("page fermée : %d", c)
	}
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	c, corps := lire()
	morts, partis := finsDuCorps(t, corps)
	if c != 200 || len(morts) != 2 || morts["Vieux"] == nil || morts["Arch"] == nil || len(partis) != 1 || partis["Cid"] == nil {
		t.Fatalf("fins vues par Léa : %d %s", c, corps)
	}
	v := morts["Vieux"]
	fin := v["fin"].(map[string]any)
	if v["sien"] != true || v["niveau"] != float64(4) || v["campagne"] != "La Marche" || fin["seance"] != "Séance 7" ||
		fin["circonstance"] != "Tombé du haut de la tour." || !strings.Contains(fin["date"].(string), "1205") || !strings.Contains(corps, "Né dans les mines.") {
		t.Fatalf("Vieux : %v", v)
	}
	cid := partis["Cid"]
	if cid["sien"] != false || cid["fin"].(map[string]any)["seance"] != nil || cid["fin"].(map[string]any)["circonstance"] != "Reparti vers le sud." {
		t.Fatalf("Cid (parti, séance d'une autre campagne) : %v", cid)
	}
	for _, interdit := range []string{"SECRET", "[[", "Château", `"campagne":{`, `"fin_seance"`, `"seance":` + ftoa(s7)} {
		if strings.Contains(corps, interdit) {
			t.Errorf("%q dans les fins vues par un joueur : %s", interdit, corps)
		}
	}
	// le choix du PJ, avec ?fins=1, montre la même fin, pour les siens seulement (le PJ choisi et
	// ceux au même nom de joueur), jamais les morts des autres
	if _, corps := b.joueurLibre("GET", "/api/joueur/pj?fins=1&pj="+ftoa(arwen), nil, false); strings.Contains(corps, "SECRET") || strings.Contains(corps, "[[") ||
		!strings.Contains(corps, "Tombé du haut de la tour.") || strings.Contains(corps, `"Cid"`) || strings.Contains(corps, `"Arch"`) {
		t.Errorf("fins dans le choix du PJ : %s", corps)
	}
	b.local("PUT", "/api/fonctionnalites", map[string]bool{"feuilles": false})
	if c, _ := lire(); c != 404 {
		t.Fatalf("feuilles coupées : %d", c)
	}
}

// Sur un serveur : le PJ mort du compte, remplacé par le MJ, rejoint ses anciens PJ. La joueuse le
// retrouve au Cimetière (« sien »), en relit la feuille et les aides, et ne voit des autres que la
// fiche des PJ partagés, ni les PJ morts d'une autre campagne. Elle n'écrit plus rien pour lui. Un PJ
// vivant qu'on lui retire (confié à un autre, ou donné par erreur) ne lui laisse rien.
func TestFinsCompteJoueur(t *testing.T) {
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
	autre := creer("campagne", "Ailleurs", nil)
	arwen := creer("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa", "historique": "Fille de meunier."})
	brom := creer("pj", "Brom", map[string]any{"campagne": marche, "joueur": "Léa"})
	vieux := creer("pj", "SECRET-NON-PARTAGE", map[string]any{"campagne": marche, "joueur": "Hugo", "statut": "mort", "historique": "HISTOIRE-NON-PARTAGEE"})
	cid := creer("pj", "Cid", map[string]any{"campagne": marche, "joueur": "Hugo", "statut": "parti", "historique": "Parti au sud."})
	creer("pj", "SECRET-AUTRE", map[string]any{"campagne": autre, "statut": "mort"})
	for _, x := range []float64{arwen, brom, cid} {
		b.proxy("POST", "/api/entites/"+ftoa(x)+"/partage", map[string]any{"partage": true}, mj)
	}
	b.proxy("PUT", "/api/entites/"+ftoa(arwen)+"/feuille", map[string]any{"ressources": vie(3), "notes": "SECRET-NOTES-MJ"}, mj)
	b.proxy("PUT", "/api/entites/"+ftoa(vieux)+"/feuille", map[string]any{"ressources": vie(3)}, mj)
	b.proxy("PUT", "/api/entites/"+ftoa(cid)+"/feuille", map[string]any{"ressources": vie(3)}, mj)
	aide := creer("aide", "Carte du moulin", map[string]any{"campagne": marche, "contenu": "Au nord."})
	b.proxy("POST", fmt.Sprintf("/api/aides/%v/envoyer", aide), map[string]any{"qui": []any{arwen}}, mj)
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		c.Persos[b.s.store.ID()] = int64(arwen)
		return nil
	})
	// Arwen meurt : sa joueuse marque encore sa cloche lue (pas une action de jeu) ; puis le MJ lui
	// donne Brom
	b.proxy("PATCH", "/api/entites/"+ftoa(arwen), map[string]any{"data": map[string]any{"statut": "mort", "fin_circonstance": "Emportée par la crue."}}, mj)
	if c, v, _ := b.proxy("POST", "/api/joueur/notifications/lues", map[string]any{"ids": []any{}}, b.connecter("joueuse")); c != 200 || v["non_lues"] != float64(0) {
		t.Errorf("cloche d'un PJ mort, compte joueur : %d %v", c, v)
	}
	if c, v, _ := b.proxy("PATCH", "/api/joueurs/comptes/joueuse", map[string]any{"pj": brom}, mj); c != 200 || v["pj"] != brom {
		t.Fatalf("nouveau PJ : %d %v", c, v)
	}
	joueuse := b.connecter("joueuse")
	get := func(u string) (int, string) {
		r := httptest.NewRequest("GET", u, nil)
		r.Host, r.RemoteAddr = "jdr.example", "127.0.0.1:5000"
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		r.Header.Set("X-Forwarded-Proto", "https")
		joueuse(r)
		w := httptest.NewRecorder()
		b.s.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	c, corps := get("/api/joueur/fins")
	morts, partis := finsDuCorps(t, corps)
	if c != 200 || len(morts) != 1 || morts["Arwen"]["sien"] != true || morts["Arwen"]["feuille"] != true || len(partis) != 1 || partis["Cid"]["sien"] != false || partis["Cid"]["feuille"] != nil {
		t.Fatalf("cimetière de la joueuse : %d %s", c, corps)
	}
	if !strings.Contains(corps, "Fille de meunier.") || !strings.Contains(corps, "Emportée par la crue.") || !strings.Contains(corps, "Parti au sud.") {
		t.Errorf("fiche de son ancien PJ : %s", corps)
	}
	for _, interdit := range []string{"SECRET", "HISTOIRE-NON-PARTAGEE"} {
		if strings.Contains(corps, interdit) {
			t.Errorf("%q dans le cimetière d'un compte joueur : %s", interdit, corps)
		}
	}
	// sa feuille et ses aides se relisent ; celles du PJ d'un autre, non
	if c, corps := get("/api/entites/" + ftoa(arwen) + "/feuille"); c != 200 || strings.Contains(corps, "SECRET") {
		t.Errorf("feuille de son ancien PJ : %d %s", c, corps)
	}
	for _, x := range []float64{vieux, cid} {
		if c, _ := get("/api/entites/" + ftoa(x) + "/feuille"); c != 404 {
			t.Errorf("feuille du PJ fini d'un autre : %d", c)
		}
	}
	if c, corps := get("/api/joueur/documents?pj=" + ftoa(arwen)); c != 200 || !strings.Contains(corps, "Carte du moulin") {
		t.Errorf("aides de son ancien PJ : %d %s", c, corps)
	}
	if _, corps := get("/api/joueur/documents?pj=" + ftoa(vieux)); strings.Contains(corps, "Carte du moulin") {
		t.Errorf("aides vues par un autre PJ : %s", corps)
	}
	if c, corps := get("/api/joueur/pj?fins=1"); c != 200 || !strings.Contains(corps, `"Arwen"`) || !strings.Contains(corps, `"Brom"`) || strings.Contains(corps, "Vieux") {
		t.Errorf("choix du PJ avec ses anciens : %d %s", c, corps)
	}
	// plus rien ne s'écrit pour Arwen, pas même en la nommant
	if c, _, _ := b.proxy("PUT", "/api/entites/"+ftoa(arwen)+"/feuille", map[string]any{"ressources": vie(1)}, joueuse); c == 200 {
		t.Errorf("feuille de son ancien PJ écrite : %d", c)
	}
	if c, _, _ := b.proxy("GET", "/api/agenda/prochaine", nil, joueuse); c != 403 {
		t.Errorf("route du MJ : %d", c)
	}
	// son ancien PJ n'est plus partagé : elle n'en lit plus rien
	b.proxy("POST", "/api/entites/"+ftoa(arwen)+"/partage", map[string]any{"partage": false}, mj)
	if c, _ := get("/api/entites/" + ftoa(arwen) + "/feuille"); c != 404 {
		t.Errorf("feuille d'un ancien PJ retiré aux joueurs : %d", c)
	}
	b.proxy("POST", "/api/entites/"+ftoa(arwen)+"/partage", map[string]any{"partage": true}, mj)
	// Brom, vivant, lui est retiré et confié à Hugo, qui reçoit une lettre : Léa n'en voit rien, et
	// garde sa Mémoire sans PJ actuel
	if c, v, _ := b.proxy("PATCH", "/api/joueurs/comptes/joueuse", map[string]any{"pj": 0}, mj); c != 200 {
		t.Fatalf("PJ retiré : %d %v", c, v)
	}
	lettre := creer("aide", "Lettre pour Hugo", map[string]any{"campagne": marche, "contenu": "SECRET-LETTRE"})
	b.proxy("POST", fmt.Sprintf("/api/aides/%v/envoyer", lettre), map[string]any{"qui": []any{brom}}, mj)
	if c, _ := get("/api/entites/" + ftoa(brom) + "/feuille"); c != 404 {
		t.Errorf("feuille d'un PJ vivant retiré : %d", c)
	}
	for _, u := range []string{"/api/joueur/documents?pj=" + ftoa(brom), "/api/pack/parcours?pj=" + ftoa(brom), "/api/joueur/pj?fins=1"} {
		if _, corps := get(u); strings.Contains(corps, "SECRET-LETTRE") || strings.Contains(corps, "Lettre pour Hugo") || strings.Contains(corps, `"Brom"`) {
			t.Errorf("%s après le retrait de Brom : %s", u, corps)
		}
	}
	if c, corps := get("/api/joueur/fins"); c != 200 || !strings.Contains(corps, `"Arwen"`) || strings.Contains(corps, "Brom") {
		t.Errorf("Mémoire sans PJ actuel : %d %s", c, corps)
	}
	if c, corps := get("/api/joueur/documents?pj=" + ftoa(arwen)); c != 200 || !strings.Contains(corps, "Carte du moulin") {
		t.Errorf("aides de son ancien PJ, sans PJ actuel : %d %s", c, corps)
	}
}
