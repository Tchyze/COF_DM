package serveur

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Tchyze/cof_dm/internal/comptes"
)

// quandParis : la date et l'heure (à la minute) d'un instant, dans le fuseau par défaut de l'univers.
func quandParis(t *testing.T, d time.Duration) (date, heure string) {
	t.Helper()
	l, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("fuseau Europe/Paris indisponible :", err)
	}
	x := time.Now().Add(d).In(l)
	return x.Format("2006-01-02"), x.Format("15:04")
}

// prochaineDuCorps : la séance d'une réponse de …/prochaine (nil pour null).
func prochaineDuCorps(t *testing.T, corps string) map[string]any {
	t.Helper()
	var v struct {
		Seance map[string]any `json:"seance"`
	}
	if err := json.Unmarshal([]byte(corps), &v); err != nil {
		t.Fatalf("réponse illisible : %v %s", err, corps)
	}
	return v.Seance
}

// Le rappel du MJ : la première séance pas encore finie, annulées et archivées à part, en cours
// comprise ; une séance dont l'heure de fin est passée est finie, même sans après-séance ; le
// décompte des réponses porte sur les PJ actifs attendus ; ?campagne= restreint ; rien : null.
func TestProchaineSeance(t *testing.T) {
	b, _ := bancReseau(t)
	marche := b.fiche("campagne", "La Marche", nil)
	ailleurs := b.fiche("campagne", "Ailleurs", nil)
	arwen := b.fiche("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa"})
	b.fiche("pj", "Cid", map[string]any{"campagne": marche, "joueur": "Hugo"})
	b.fiche("pj", "Dara", map[string]any{"campagne": marche, "joueur": "Zoé", "statut": "mort"})
	lire := func(u string) map[string]any {
		t.Helper()
		c, v := b.local("GET", u, nil)
		if c != 200 {
			t.Fatalf("%s : %d %v", u, c, v)
		}
		corps, _ := json.Marshal(v)
		return prochaineDuCorps(t, string(corps))
	}
	if s := lire("/api/agenda/prochaine"); s != nil {
		t.Fatalf("aucune séance : %v", s)
	}
	// finie depuis deux heures, jamais passée « jouée » : ignorée (de la marge pour une heure ambiguë)
	d, h := quandParis(t, -6*time.Hour)
	b.fiche("seance", "Passée", map[string]any{"campagne": marche, "date_reelle": d, "heure": h, "duree": "4 h", "statut": "prévue"})
	if s := lire("/api/agenda/prochaine"); s != nil {
		t.Fatalf("séance passée non clôturée : %v", s)
	}
	// commencée il y a une heure, finie dans trois : affichée, en cours
	d, h = quandParis(t, -time.Hour)
	enCours := b.fiche("seance", "En cours", map[string]any{"campagne": marche, "date_reelle": d, "heure": h, "duree": "4 h"})
	b.fiche("seance", "Plus tard", map[string]any{"campagne": marche, "date_reelle": "2099-03-13", "heure": "14:00"})
	b.fiche("seance", "Annulée", map[string]any{"campagne": ailleurs, "date_reelle": "2099-03-01", "statut": "annulée"})
	arch := b.fiche("seance", "Archivée", map[string]any{"campagne": ailleurs, "date_reelle": "2099-03-02"})
	if c, _ := b.local("POST", "/api/entites/"+ftoa(arch)+"/archive", map[string]any{"archive": true}); c != 200 {
		t.Fatalf("archivage : %d", c)
	}
	b.fiche("seance", "A1", map[string]any{"campagne": ailleurs, "date_reelle": "2099-03-06", "heure": "20:00"})
	s := lire("/api/agenda/prochaine")
	if s == nil || s["nom"] != "En cours" || s["en_cours"] != true || s["campagne"].(map[string]any)["nom"] != "La Marche" {
		t.Fatalf("séance en cours : %v", s)
	}
	// Arwen et Cid sont attendus (Dara, morte, non) ; Léa répond « peut-être » depuis la page des joueurs
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	if c, _ := b.joueurLibre("POST", "/api/joueur/agenda/"+ftoa(enCours)+"/reponse?pj="+ftoa(arwen), map[string]any{"reponse": "peut-être"}, true); c != 200 {
		t.Fatalf("réponse : %d", c)
	}
	s = lire("/api/agenda/prochaine")
	if r := s["reponses"].(map[string]any); r["peut_etre"] != float64(1) || r["sans_reponse"] != float64(1) || r["present"] != float64(0) || r["absent"] != float64(0) {
		t.Fatalf("décompte : %v", r)
	}
	// par campagne : Ailleurs n'a que A1 (l'annulée et l'archivée ne comptent pas)
	if s := lire("/api/agenda/prochaine?campagne=" + ftoa(ailleurs)); s == nil || s["nom"] != "A1" || s["en_cours"] != nil {
		t.Fatalf("prochaine d'Ailleurs : %v", s)
	}
	// toute la journée aujourd'hui : « aujourd'hui », jamais « en cours »
	journee := b.fiche("campagne", "Journée", nil)
	jour, _ := quandParis(t, 0)
	b.fiche("seance", "Tout le jour", map[string]any{"campagne": journee, "date_reelle": jour})
	if s := lire("/api/agenda/prochaine?campagne=" + ftoa(journee)); s == nil || s["nom"] != "Tout le jour" || s["aujourdhui"] != true || s["en_cours"] != nil || s["jour_entier"] != true {
		t.Fatalf("séance de toute la journée : %v", s)
	}
	// annulée à son tour, la séance en cours laisse la place à la suivante
	if c, _ := b.local("PATCH", "/api/entites/"+ftoa(enCours), map[string]any{"data": map[string]any{"statut": "annulée"}}); c != 200 {
		t.Fatalf("annulation : %d", c)
	}
	if s := lire("/api/agenda/prochaine?campagne=" + ftoa(marche)); s == nil || s["nom"] != "Plus tard" {
		t.Fatalf("après annulation : %v", s)
	}
	// l'agenda coupé, la route disparaît
	b.local("PUT", "/api/fonctionnalites", map[string]bool{"agenda": false})
	if c, _ := b.local("GET", "/api/agenda/prochaine", nil); c != 404 {
		t.Fatalf("agenda coupé : %d", c)
	}
}

// Page des joueurs, à la maison : le rappel ne porte que sur ses campagnes (séance annulée sautée,
// séance en cours ou de toute la journée signalée, null sans séance), avec sa réponse et le décompte,
// sans rien de réservé au MJ (notes et préparation de la séance, notes de la campagne, conflit, lien
// [[Nom]], identifiant de campagne) ni le lieu, la visio ou le texte (ils sont dans l'onglet Agenda).
func TestProchaineSeanceJoueursLibre(t *testing.T) {
	b, _ := bancReseau(t)
	marche := b.fiche("campagne", "La Marche", map[string]any{"notes": "SECRET-CAMPAGNE"})
	autre := b.fiche("campagne", "Sans Léa", nil)
	arwen := b.fiche("pj", "Arwen", map[string]any{"campagne": marche, "joueur": "Léa"})
	cid := b.fiche("pj", "Cid", map[string]any{"campagne": marche, "joueur": "Hugo"})
	b.fiche("pj", "Erin", map[string]any{"campagne": autre, "joueur": "Zoé"})
	// plus tôt, mais d'une campagne qui n'est pas la sienne
	b.fiche("seance", "SECRET-AUTRE", map[string]any{"campagne": autre, "date_reelle": "2099-03-01", "notes": "SECRET-NOTES-AUTRE"})
	// en conflit avec M1 pour le MJ
	b.fiche("seance", "Chevauche", map[string]any{"campagne": autre, "date_reelle": "2099-03-06", "heure": "15:00"})
	m1 := b.fiche("seance", "M1", map[string]any{"campagne": marche, "date_reelle": "2099-03-06", "heure": "14:00", "duree": "4 h",
		"lieu_reel": "LIEU-REEL", "visio": "https://visio.example/SECRET", "infos_joueurs": "Voir [[Château secret|la tour]]",
		"notes": "SECRET-NOTES", "preparation": "SECRET-PREPA"})
	b.fiche("seance", "M2", map[string]any{"campagne": marche, "date_reelle": "2099-03-20"})
	// plus tôt que M1, mais annulée : sautée
	b.fiche("seance", "Annulée", map[string]any{"campagne": marche, "date_reelle": "2099-03-02", "heure": "14:00", "statut": "annulée"})
	// Vera : une séance commencée il y a une heure ; Yann : une séance de toute la journée, aujourd'hui ;
	// Zed : aucune séance dans sa campagne
	enCours, journee, vide := b.fiche("campagne", "En cours", nil), b.fiche("campagne", "Journée", nil), b.fiche("campagne", "Vide", nil)
	vera := b.fiche("pj", "Vera", map[string]any{"campagne": enCours, "joueur": "Vera"})
	yann := b.fiche("pj", "Yann", map[string]any{"campagne": journee, "joueur": "Yann"})
	zed := b.fiche("pj", "Zed", map[string]any{"campagne": vide, "joueur": "Zed"})
	d, h := quandParis(t, -time.Hour)
	b.fiche("seance", "Commencée", map[string]any{"campagne": enCours, "date_reelle": d, "heure": h, "duree": "4 h"})
	jour, _ := quandParis(t, 0)
	b.fiche("seance", "Tout le jour", map[string]any{"campagne": journee, "date_reelle": jour})
	lire := func(pj float64) (int, string) {
		return b.joueurLibre("GET", "/api/joueur/agenda/prochaine?pj="+ftoa(pj), nil, false)
	}
	if c, _ := lire(arwen); c != 401 {
		t.Fatalf("page fermée : %d", c)
	}
	b.local("POST", "/api/acces/joueurs", map[string]any{"active": true})
	if c, _ := b.joueurLibre("POST", "/api/joueur/agenda/"+ftoa(m1)+"/reponse?pj="+ftoa(cid), map[string]any{"reponse": "présent"}, true); c != 200 {
		t.Fatalf("réponse de Hugo : %d", c)
	}
	c, corps := lire(arwen)
	s := prochaineDuCorps(t, corps)
	if c != 200 || s == nil || s["nom"] != "M1" || s["campagne"] != "La Marche" || s["mon_pj"] != arwen || s["ma_reponse"] != nil {
		t.Fatalf("rappel de Léa : %d %s", c, corps)
	}
	if r := s["reponses"].(map[string]any); r["present"] != float64(1) || r["sans_reponse"] != float64(1) {
		t.Fatalf("décompte vu par Léa : %v", r)
	}
	for _, interdit := range []string{"SECRET", "LIEU-REEL", "conflit", "Chevauche", "Château", "[[", "participants", `"campagne":{`} {
		if strings.Contains(corps, interdit) {
			t.Errorf("%q dans le rappel d'un joueur : %s", interdit, corps)
		}
	}
	if c, corps := lire(vera); c != 200 || prochaineDuCorps(t, corps)["nom"] != "Commencée" || prochaineDuCorps(t, corps)["en_cours"] != true {
		t.Fatalf("séance en cours vue par Vera : %d %s", c, corps)
	}
	if c, corps := lire(yann); c != 200 || prochaineDuCorps(t, corps)["aujourdhui"] != true || prochaineDuCorps(t, corps)["en_cours"] != nil {
		t.Fatalf("séance de toute la journée vue par Yann : %d %s", c, corps)
	}
	if c, corps := lire(zed); c != 200 || prochaineDuCorps(t, corps) != nil || !strings.Contains(corps, `"seance":null`) {
		t.Fatalf("aucune séance pour Zed : %d %s", c, corps)
	}
	// sa propre réponse
	if c, corps := lire(cid); c != 200 || prochaineDuCorps(t, corps)["ma_reponse"] != "présent" {
		t.Fatalf("rappel de Hugo : %d %s", c, corps)
	}
	if c, _ := b.joueurLibre("GET", "/api/joueur/agenda/prochaine", nil, false); c != 404 {
		t.Fatalf("sans PJ : %d", c)
	}
	b.local("PUT", "/api/fonctionnalites", map[string]bool{"agenda": false})
	if c, _ := lire(arwen); c != 404 {
		t.Fatalf("agenda coupé : %d", c)
	}
}

// Sur un serveur, un compte joueur n'a le rappel que de la campagne de son PJ, quel que soit le PJ
// demandé ; sans séance à venir dans sa campagne : null. Le rappel du MJ lui est fermé.
func TestProchaineSeanceCompteJoueur(t *testing.T) {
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
	brom := creer("pj", "Brom", map[string]any{"campagne": ailleurs, "joueur": "Léa"})
	b.proxy("POST", "/api/entites/"+ftoa(arwen)+"/partage", map[string]any{"partage": true}, mj)
	creer("seance", "A1", map[string]any{"campagne": ailleurs, "date_reelle": "2099-03-01"})
	reg.Creer("joueuse", "mot-de-passe-esueuoj", false)
	reg.Modifier("joueuse", func(c *comptes.Compte) error {
		c.Admis = append(c.Admis, b.s.store.ID())
		c.Roles[b.s.store.ID()] = comptes.Joueur
		c.Persos[b.s.store.ID()] = int64(arwen)
		return nil
	})
	joueuse := b.connecter("joueuse")
	if c, v, _ := b.proxy("GET", "/api/joueur/agenda/prochaine?pj="+ftoa(brom), nil, joueuse); c != 200 || v["seance"] != nil {
		t.Fatalf("rien dans sa campagne : %d %v", c, v)
	}
	creer("seance", "M1", map[string]any{"campagne": marche, "date_reelle": "2099-03-06"})
	if c, v, _ := b.proxy("GET", "/api/joueur/agenda/prochaine?pj="+ftoa(brom), nil, joueuse); c != 200 || v["seance"].(map[string]any)["nom"] != "M1" {
		t.Fatalf("rappel de la joueuse : %d %v", c, v)
	}
	if c, _, _ := b.proxy("GET", "/api/agenda/prochaine", nil, joueuse); c != 403 {
		t.Fatalf("rappel du MJ par un joueur : %d", c)
	}
	if c, v, _ := b.proxy("GET", "/api/agenda/prochaine", nil, mj); c != 200 || v["seance"].(map[string]any)["nom"] != "A1" {
		t.Fatalf("rappel du MJ : %d %v", c, v)
	}
}
