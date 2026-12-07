package serveur

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Tchyze/cof_dm/internal/store"
)

// notifsDe : les notifications d'un destinataire, des plus anciennes aux plus récentes, « genre : titre
// — texte ».
func notifsDe(t *testing.T, b *banc, pour float64) []string {
	t.Helper()
	l, _, err := b.s.store.Notifications(100, int64(pour))
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for i := len(l) - 1; i >= 0; i-- {
		out = append(out, l[i].Genre+" : "+l[i].Titre+" — "+l[i].Texte)
	}
	return out
}

// Les notifications d'un sondage : nouveau et nouvelles dates aux joueurs ; les réponses d'un joueur
// au MJ, regroupées quand il a fini de cliquer ; tous ont voté, une fois ; la relance du MJ vers ceux
// à qui il manque une date ; la date retenue aux joueurs ; rien pour un sondage clos sans date, un
// titre changé ou une réponse notée par le MJ.
func TestNotificationsSondages(t *testing.T) {
	b, _ := bancReseau(t)
	marche := b.fiche("campagne", "La Marche", nil)
	ailleurs := b.fiche("campagne", "Ailleurs", nil)
	arwen := b.fiche("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa"})
	cid := b.fiche("pj", "Cid", map[string]any{"campagne": marche, "joueur": "Hugo"})
	brom := b.fiche("pj", "Brom", map[string]any{"campagne": ailleurs, "joueur": "Zoé"})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	mj := float64(store.PourMJ)
	t0 := time.Now()
	veiller := func(minutes int) { b.s.veillerNotifications(t0.Add(time.Duration(minutes) * time.Minute)) }

	c, v := b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "titre": "Janvier", "texte": "Chez [[Léa]], SECRET-TEXTE-JOUEURS",
		"limite": "2099-01-05", "creneaux": []any{map[string]any{"date": "2099-01-09", "heure": "14:00", "duree": "4 h"}, map[string]any{"date": "2099-01-10"}}})
	if c != 201 {
		t.Fatal(c, v)
	}
	url := fmt.Sprintf("/api/sondages/%d", int(v["id"].(float64)))
	cr := v["creneaux"].([]any)
	c1, c2 := cr[0].(map[string]any)["id"], cr[1].(map[string]any)["id"]

	veiller(0)
	veiller(1)
	if n := notifsDe(t, b, arwen); len(n) != 1 || !strings.HasPrefix(n[0], "sondage : Nouveau sondage de dates : « Janvier » (La Marche) — 2 dates proposées · répondre avant le lundi 5 janvier") {
		t.Fatalf("nouveau sondage, chez Arwen : %v", n)
	}
	if n := notifsDe(t, b, cid); len(n) != 1 {
		t.Fatalf("nouveau sondage, chez Cid : %v", n)
	}
	if n := notifsDe(t, b, brom); len(n) != 0 {
		t.Fatalf("Brom n'est pas de la campagne : %v", n)
	}
	if n := notifsDe(t, b, mj); len(n) != 0 {
		t.Fatalf("le MJ n'est pas prévenu de son propre sondage : %v", n)
	}

	// Léa clique, change d'avis, puis s'arrête : une seule notification, deux minutes après
	voter := func(creneau any, rep string) {
		t.Helper()
		if c, corps := b.joueurLibre("POST", "/api/joueur"+url[len("/api"):]+"/vote?pj="+ftoa(arwen), map[string]any{"creneau": creneau, "reponse": rep}, true); c != 200 {
			t.Fatalf("vote : %d %s", c, corps)
		}
	}
	voter(c1, "non")
	veiller(2)
	voter(c1, "oui")
	voter(c2, "non")
	veiller(3) // la réponse a changé depuis : on attend encore
	veiller(4)
	if n := notifsDe(t, b, mj); len(n) != 0 {
		t.Fatalf("trop tôt : %v", n)
	}
	veiller(5)
	veiller(6)
	if n := notifsDe(t, b, mj); len(n) != 1 || n[0] != "reponse : Léa (Arwen) a répondu au sondage « Janvier » (La Marche) — ✓ ven. 9 janv. 14 h · ✗ sam. 10 janv." {
		t.Fatalf("réponses de Léa : %v", n)
	}

	// le MJ note les réponses de Hugo : pas de notification pour elles, mais tout le monde a voté
	for _, x := range []any{c1, c2} {
		b.local("POST", url+"/votes", map[string]any{"pj": cid, "creneau": x, "reponse": "oui"})
	}
	veiller(7)
	veiller(8)
	veiller(20)
	if n := notifsDe(t, b, mj); len(n) != 2 || n[1] != "complet : Tout le monde a voté : « Janvier » (La Marche) — Le plus de monde : ven. 9 janv. 14 h (2 oui, 0 peut-être, 0 non)" {
		t.Fatalf("tous ont voté : %v", n)
	}
	if c, r := b.local("POST", url+"/relance", nil); c != 200 || r["relances"].(float64) != 0 {
		t.Fatalf("relance quand tous ont répondu : %d %v", c, r)
	}

	// un titre changé ne prévient personne ; une date ajoutée, si
	modifier := func(titre string, creneaux ...any) {
		t.Helper()
		if c, v := b.local("PUT", url, map[string]any{"titre": titre, "texte": "", "limite": "2099-01-05", "creneaux": creneaux}); c != 200 {
			t.Fatal(c, v)
		}
	}
	modifier("Séances de janvier", map[string]any{"id": c1, "date": "2099-01-09", "heure": "14:00", "duree": "4 h"}, map[string]any{"id": c2, "date": "2099-01-10"})
	veiller(21)
	if n := notifsDe(t, b, arwen); len(n) != 1 {
		t.Fatalf("titre changé : %v", n)
	}
	modifier("Séances de janvier", map[string]any{"id": c1, "date": "2099-01-09", "heure": "14:00", "duree": "4 h"}, map[string]any{"id": c2, "date": "2099-01-10"},
		map[string]any{"date": "2099-01-16"})
	veiller(22)
	if n := notifsDe(t, b, cid); len(n) != 2 || !strings.HasPrefix(n[1], "sondage : Nouvelles dates au sondage « Séances de janvier » (La Marche) — 3 dates proposées") {
		t.Fatalf("date ajoutée : %v", n)
	}

	// la relance va à ceux à qui il manque une date ; notée au journal
	c, r := b.local("POST", url+"/relance", nil)
	if c != 200 || r["relances"].(float64) != 2 {
		t.Fatalf("relance : %d %v", c, r)
	}
	if n := notifsDe(t, b, arwen); len(n) != 3 || !strings.HasPrefix(n[2], "relance : Le MJ attend votre réponse au sondage « Séances de janvier » (La Marche)") {
		t.Fatalf("relance chez Arwen : %v", n)
	}
	if _, j := b.local("GET", "/api/journal", nil); !strings.Contains(fmt.Sprint(j), "sondages : relance") {
		t.Fatalf("journal : %v", j)
	}

	// le MJ retient le 9 janvier : la séance est annoncée aux joueurs, pas au MJ
	if c, v := b.local("POST", url+"/choisir", map[string]any{"creneau": c1}); c != 200 {
		t.Fatal(c, v)
	}
	veiller(23)
	veiller(24)
	if n := notifsDe(t, b, cid); len(n) != 4 || n[3] != "retenue : Date retenue : Séance 1, vendredi 9 janvier à 14 h — La Marche" {
		t.Fatalf("date retenue : %v", n)
	}
	if c, _ := b.local("POST", url+"/relance", nil); c != 422 {
		t.Fatalf("relance d'un sondage clos : %d", c)
	}
	mjAvant := len(notifsDe(t, b, mj))

	// un sondage clos sans date, puis supprimé : rien
	_, v = b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "creneaux": []any{map[string]any{"date": "2099-02-06"}}})
	url2 := fmt.Sprintf("/api/sondages/%d", int(v["id"].(float64)))
	veiller(30)
	b.local("POST", url2+"/clore", nil)
	veiller(31)
	b.local("DELETE", url2, nil)
	veiller(32)
	if n := notifsDe(t, b, arwen); len(n) != 5 || !strings.Contains(n[4], "Nouveau sondage de dates : « Sondage de dates »") {
		t.Fatalf("sondage clos sans date : %v", n)
	}
	if n := notifsDe(t, b, mj); len(n) != mjAvant {
		t.Fatalf("le MJ n'a rien à apprendre : %v", n)
	}
	if suivis, _ := b.s.store.SuivisSondages(); len(suivis) != 1 {
		t.Fatalf("suivi d'un sondage supprimé : %v", suivis)
	}
	// jamais le texte du MJ ni un lien dans une notification
	for _, pour := range []float64{arwen, cid, mj} {
		for _, n := range notifsDe(t, b, pour) {
			if strings.Contains(n, "SECRET") || strings.Contains(n, "[[") {
				t.Fatalf("texte du sondage dans une notification : %s", n)
			}
		}
	}
}

// Chaque genre de notification a son texte neutre sur les appareils.
func TestTextesPushGenres(t *testing.T) {
	for _, g := range GenresPush {
		if textesPush[g] == "" {
			t.Errorf("genre %q sans texte sur les appareils", g)
		}
	}
}

// Pas de fausse alerte au MJ : une date retirée, une réponse notée par le MJ à la place du joueur, un
// joueur qui décoche puis recoche après « tous ont voté », un PJ qui redevient actif. Un sondage
// ancien vu pour la première fois n'est pas annoncé ; un sondage créé et clos avec une date retenue
// avant le premier passage annonce sa date.
func TestNotificationsSondagesSansFaussesAlertes(t *testing.T) {
	b, _ := bancReseau(t)
	marche := b.fiche("campagne", "La Marche", nil)
	arwen := b.fiche("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa"})
	cid := b.fiche("pj", "Cid", map[string]any{"campagne": marche, "joueur": "Hugo"})
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	mj := float64(store.PourMJ)
	t0 := time.Now()
	minute := 0
	veiller := func(n int) {
		for i := 0; i < n; i++ {
			minute++
			b.s.veillerNotifications(t0.Add(time.Duration(minute) * time.Minute))
		}
	}
	_, v := b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "titre": "J",
		"creneaux": []any{map[string]any{"date": "2099-01-09"}, map[string]any{"date": "2099-01-10"}}})
	id := int(v["id"].(float64))
	url := fmt.Sprintf("/api/sondages/%d", id)
	cr := v["creneaux"].([]any)
	c1, c2 := cr[0].(map[string]any)["id"], cr[1].(map[string]any)["id"]
	veiller(1)
	voter := func(pj float64, c any, rep string) {
		t.Helper()
		if c, corps := b.joueurLibre("POST", fmt.Sprintf("/api/joueur/sondages/%d/vote?pj=%s", id, ftoa(pj)), map[string]any{"creneau": c, "reponse": rep}, true); c != 200 {
			t.Fatalf("vote : %d %s", c, corps)
		}
	}
	for _, pj := range []float64{arwen, cid} {
		voter(pj, c1, "oui")
		voter(pj, c2, "oui")
	}
	veiller(5)
	if n := notifsDe(t, b, mj); len(n) != 3 || !strings.HasPrefix(n[2], "complet : ") {
		t.Fatalf("deux réponses puis tous ont voté : %v", n)
	}
	compte := func() int { return len(notifsDe(t, b, mj)) }

	// Hugo décoche puis recoche : sa réponse arrive, pas un second « tous ont voté »
	voter(cid, c2, "")
	veiller(1)
	voter(cid, c2, "oui")
	veiller(5)
	if n := notifsDe(t, b, mj); len(n) != 3 {
		t.Fatalf("décoche, recoche : %v", n)
	}
	// le MJ note « non » pour Léa : rien
	b.local("POST", url+"/votes", map[string]any{"pj": arwen, "creneau": c1, "reponse": "non"})
	veiller(5)
	if compte() != 3 {
		t.Fatalf("réponse notée par le MJ : %v", notifsDe(t, b, mj))
	}
	// le MJ retire la seconde date : rien pour le MJ
	b.local("PUT", url, map[string]any{"titre": "J", "creneaux": []any{map[string]any{"id": c1, "date": "2099-01-09"}}})
	veiller(5)
	if compte() != 3 {
		t.Fatalf("date retirée : %v", notifsDe(t, b, mj))
	}
	// Cid passe absent puis redevient actif : rien
	b.local("PATCH", "/api/entites/"+ftoa(cid), map[string]any{"data": map[string]any{"statut": "absent"}})
	veiller(2)
	b.local("PATCH", "/api/entites/"+ftoa(cid), map[string]any{"data": map[string]any{"statut": "actif"}})
	veiller(5)
	if compte() != 3 {
		t.Fatalf("PJ de nouveau actif : %v", notifsDe(t, b, mj))
	}
	// Léa reprend la main sur sa réponse : le MJ l'apprend
	voter(arwen, c1, "peut-être")
	veiller(5)
	if n := notifsDe(t, b, mj); len(n) != 4 || n[3] != "reponse : Léa (Arwen) a répondu au sondage « J » (La Marche) — ? ven. 9 janv." {
		t.Fatalf("réponse de Léa après celle du MJ : %v", n)
	}

	// un sondage vu pour la première fois longtemps après sa création : pas annoncé
	avant := len(notifsDe(t, b, arwen))
	b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "titre": "Ancien", "creneaux": []any{map[string]any{"date": "2099-02-06"}}})
	b.s.veillerNotifications(t0.Add(72 * time.Hour))
	if n := notifsDe(t, b, arwen); len(n) != avant {
		t.Fatalf("ancien sondage annoncé : %v", n)
	}
	// créé et clos avec une date retenue avant le premier passage : la date est annoncée
	_, v = b.local("POST", "/api/sondages", map[string]any{"campagne": marche, "titre": "Vite", "creneaux": []any{map[string]any{"date": "2099-03-06"}}})
	b.local("POST", fmt.Sprintf("/api/sondages/%d/choisir", int(v["id"].(float64))), map[string]any{"creneau": v["creneaux"].([]any)[0].(map[string]any)["id"]})
	b.s.veillerNotifications(time.Now())
	if n := notifsDe(t, b, arwen); len(n) != avant+1 || !strings.HasPrefix(n[avant], "retenue : Date retenue : Séance 1, vendredi 6 mars") {
		t.Fatalf("date retenue d'un sondage jamais vu ouvert : %v", n)
	}
}
