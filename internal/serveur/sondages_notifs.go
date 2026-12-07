package serveur

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/agenda"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Notifications des sondages de dates (choix du MJ, 7 décembre 2026). Le veilleur (une fois par
// minute, avec celui des séances) compare chaque sondage à ce qu'il en a retenu (table locale
// notif_sondages) :
//   - un sondage qui s'ouvre : aux joueurs de la campagne (« sondage ») ;
//   - une date ajoutée ou déplacée dans un sondage ouvert : aux joueurs (« sondage ») ; un titre, un
//     texte ou une date limite changés ne préviennent personne ;
//   - la date retenue : aux joueurs (« retenue ») ; clos sans date, supprimé ou rouvert : rien ;
//   - les réponses d'un joueur, regroupées : une seule notification au MJ quand il n'a plus rien
//     changé depuis delaiVotes (« reponse ») ; une réponse notée par le MJ ne le prévient pas ;
//   - tous ont répondu à toutes les dates : au MJ (« complet »), une fois ; de nouveau si une date
//     s'ajoute et que tous y répondent.
//
// Le veilleur, et non la requête du MJ : sur une copie reliée, un sondage n'arrive au serveur qu'à la
// synchronisation, et c'est là que les notifications naissent. La relance, elle, est un geste du MJ :
// POST /api/sondages/{id}/relance, vers ceux qui n'ont pas répondu à toutes les dates.

// delaiVotes : le calme qu'on attend après le dernier clic d'un joueur avant de prévenir le MJ.
const delaiVotes = 2 * time.Minute

const lienAgendaMJ = "#/agenda"

// suiviSondage : ce que le veilleur a retenu d'un sondage.
type suiviSondage struct {
	Statut   string                 `json:"statut"`
	Creneaux []int                  `json:"creneaux"`
	Tous     bool                   `json:"tous,omitempty"`    // « tous ont voté » déjà dit (ou vrai à la première visite)
	Votants  map[string]suiviVotant `json:"votants,omitempty"` // par PJ, même ceux qui ne sont plus actifs
}

// suiviVotant : les réponses d'un joueur (numéro du créneau → réponse) dont le MJ a été prévenu (Vu),
// et celles qui attendent que le joueur ait fini de cliquer (Attente, vues pour la première fois à
// Depuis). Seulement celles que le joueur a données lui-même.
type suiviVotant struct {
	Vu      map[string]string `json:"vu,omitempty"`
	Attente map[string]string `json:"attente,omitempty"`
	Depuis  float64           `json:"depuis,omitempty"`
}

// recent : ce qu'un sondage vu pour la première fois doit avoir de frais pour être annoncé (créé, ou
// clos avec une date retenue, il y a moins longtemps) ; au-delà, c'est un univers importé, restauré
// ou délié, ou une mise à jour : on ne réannonce pas d'anciens sondages.
const recent = 48 * time.Hour

// veillerSondages : un passage du veilleur sur les sondages de l'univers.
func (s *Serveur) veillerSondages(maintenant time.Time) {
	suivis, err := s.store.SuivisSondages()
	if err != nil {
		log.Printf("veilleur des sondages : %v", err)
		return
	}
	l, err := s.lireSondages(0, 0, false)
	if err != nil {
		log.Printf("veilleur des sondages : %v", err)
		return
	}
	fz := s.fuseau()
	vus := map[int64]bool{}
	for _, v := range l {
		vus[v.ID] = true
		etat, connu := suivis[v.ID]
		var avant suiviSondage
		if connu && json.Unmarshal([]byte(etat), &avant) != nil {
			connu = false
		}
		b, _ := json.Marshal(s.suivreSondage(v, avant, connu, maintenant, fz))
		if string(b) != etat {
			_ = s.store.NoterSuiviSondage(v.ID, string(b))
		}
	}
	for id := range suivis {
		if !vus[id] {
			_ = s.store.OublierSuiviSondage(id)
		}
	}
}

// suivreSondage prévient qui doit l'être de ce qui a changé dans le sondage, et rend le nouvel état.
func (s *Serveur) suivreSondage(v *sondageVu, avant suiviSondage, connu bool, maintenant time.Time, fz *time.Location) suiviSondage {
	ouvert := v.Statut == agenda.SondageOuvert
	apres := suiviSondage{Statut: v.Statut, Creneaux: []int{}, Tous: avant.Tous, Votants: map[string]suiviVotant{}}
	for _, c := range v.Creneaux {
		apres.Creneaux = append(apres.Creneaux, c.ID)
	}
	joueurs := make([]int64, 0, len(v.Participants))
	for _, p := range v.Participants {
		joueurs = append(joueurs, p.PJ)
	}
	frais := func(t float64) bool { return maintenant.Sub(time.Unix(int64(t), 0)) < recent }
	nouvelles := connu && nouveauxCreneaux(avant.Creneaux, apres.Creneaux)
	switch {
	case !connu && ouvert && frais(v.Cree), nouvelles && ouvert && avant.Statut == agenda.SondageOuvert:
		titre := "Nouveau sondage de dates : " + v.nom()
		if connu {
			titre = "Nouvelles dates au sondage " + v.nom()
		}
		s.notifier(store.NouvelleNotif{Genre: store.NotifSondage, Lien: lienAgendaJoueur, Titre: titre, Texte: v.consigne(fz)}, joueurs...)
	case !ouvert && v.Retenu != 0 && (avant.Statut == agenda.SondageOuvert || !connu && frais(v.Modifie)):
		n := store.NouvelleNotif{Genre: store.NotifRetenue, Lien: lienAgendaJoueur, Titre: "Date retenue : " + v.quandRetenu(fz)}
		if v.Seance != nil {
			n.Seance, n.Titre = v.Seance.ID, "Date retenue : "+v.Seance.Nom+", "+v.quandRetenu(fz)
		}
		if v.Campagne != nil {
			n.Texte = v.Campagne.Nom
		}
		s.notifier(n, joueurs...)
	}
	if !connu {
		apres.Tous = v.complet() // ce qui est déjà complet ne se dit pas
	} else if nouvelles {
		apres.Tous = false // une date de plus : « tous ont voté » se redira quand tous y auront répondu
	}

	// les réponses de chaque joueur, regroupées
	for cle, e := range avant.Votants { // un PJ qui n'est plus actif garde ce qu'on a dit de lui
		apres.Votants[cle] = e
	}
	attente := false
	for _, p := range v.Participants {
		cle, siennes := fmt.Sprint(p.PJ), v.reponsesDe(p.PJ)
		e, suivi := avant.Votants[cle]
		vu, att := v.encore(p.PJ, e.Vu), v.encore(p.PJ, e.Attente)
		switch {
		case !connu || !suivi || !ouvert || memesReponses(siennes, vu):
			// première visite, nouveau participant, sondage clos, ou rien de neuf : rien à dire
			e = suiviVotant{Vu: siennes}
		case e.Depuis == 0 || !memesReponses(siennes, att):
			e = suiviVotant{Vu: vu, Attente: siennes, Depuis: float64(maintenant.Unix())}
		case maintenant.Sub(time.Unix(int64(e.Depuis), 0)) >= delaiVotes:
			s.prevenirReponses(v, p, siennes, fz)
			e = suiviVotant{Vu: siennes}
		default:
			e = suiviVotant{Vu: vu, Attente: att, Depuis: e.Depuis}
		}
		attente = attente || e.Depuis != 0
		apres.Votants[cle] = e
	}
	// tous ont voté : une fois, après les réponses du dernier
	if connu && ouvert && !apres.Tous && !attente && v.complet() {
		s.notifier(store.NouvelleNotif{Genre: store.NotifComplet, Lien: lienAgendaMJ, Titre: "Tout le monde a voté : " + v.nom(),
			Texte: v.texteMeilleur(fz)}, store.PourMJ)
		apres.Tous = true
	}
	return apres
}

// nouveauxCreneaux : un créneau n'était pas là (date ajoutée, ou déplacée : elle change de numéro).
func nouveauxCreneaux(avant, apres []int) bool {
	vu := map[int]bool{}
	for _, id := range avant {
		vu[id] = true
	}
	for _, id := range apres {
		if !vu[id] {
			return true
		}
	}
	return false
}

// prevenirReponses : le MJ apprend les réponses d'un joueur, toutes ensemble (celles qu'il a données
// lui-même).
func (s *Serveur) prevenirReponses(v *sondageVu, p votantSondage, siennes map[string]string, fz *time.Location) {
	qui := p.Nom
	if p.Joueur != "" && p.Joueur != p.Nom {
		qui = p.Joueur + " (" + p.Nom + ")"
	}
	marques := map[string]string{"oui": "✓", "peut-être": "?", "non": "✗"}
	l := []string{}
	for _, c := range v.Creneaux {
		if r := siennes[fmt.Sprint(c.ID)]; r != "" {
			l = append(l, marques[r]+" "+c.court(fz))
		}
	}
	n := store.NouvelleNotif{Genre: store.NotifReponse, Lien: lienAgendaMJ, Titre: qui + " a répondu au sondage " + v.nom(), Texte: strings.Join(l, " · ")}
	if len(l) == 0 {
		n.Titre, n.Texte = qui+" a retiré ses réponses au sondage "+v.nom(), ""
		if v.Campagne != nil {
			n.Texte = v.Campagne.Nom
		}
	}
	s.notifier(n, store.PourMJ)
}

// reponsesDe : les réponses que le joueur a données lui-même (pas celles que le MJ a notées pour
// lui), par numéro de créneau.
func (v *sondageVu) reponsesDe(pj int64) map[string]string {
	out := map[string]string{}
	for c, vote := range v.votes[pj] {
		if vote.Par == "" {
			out[fmt.Sprint(c)] = vote.Reponse
		}
	}
	return out
}

// encore : de réponses retenues, celles qui comptent encore : pas sur une date retirée ou déplacée,
// ni là où le MJ a noté depuis une autre réponse (ce n'est pas le joueur qui a changé d'avis).
func (v *sondageVu) encore(pj int64, m map[string]string) map[string]string {
	out := map[string]string{}
	for c, r := range m {
		id := 0
		_, _ = fmt.Sscan(c, &id)
		if _, ok := v.sondage.Creneau(id); !ok {
			continue
		}
		if vote, ok := v.votes[pj][id]; ok && vote.Par != "" {
			continue
		}
		out[c] = r
	}
	return out
}

func memesReponses(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, x := range a {
		if b[k] != x {
			return false
		}
	}
	return true
}

// complet : chaque PJ attendu a répondu à chaque date (lui-même ou par le MJ).
func (v *sondageVu) complet() bool {
	if len(v.Participants) == 0 || len(v.Creneaux) == 0 {
		return false
	}
	for _, p := range v.Participants {
		if !v.aToutRepondu(p) {
			return false
		}
	}
	return true
}

func (v *sondageVu) aToutRepondu(p votantSondage) bool {
	for _, c := range v.Creneaux {
		if p.Votes[fmt.Sprint(c.ID)] == "" {
			return false
		}
	}
	return true
}

// nom : « « Séance de janvier » (La Marche grise) ».
func (v *sondageVu) nom() string {
	t := v.Titre
	if t == "" {
		t = "Sondage de dates"
	}
	t = "« " + sansLiens(t) + " »"
	if v.Campagne != nil {
		t += " (" + v.Campagne.Nom + ")"
	}
	return t
}

// consigne : « 3 dates proposées · répondre avant le samedi 20 décembre ».
func (v *sondageVu) consigne(fz *time.Location) string {
	t := fmt.Sprintf("%d dates proposées", len(v.Creneaux))
	if len(v.Creneaux) == 1 {
		t = "1 date proposée"
	}
	if d, err := time.ParseInLocation("2006-01-02", v.Limite, fz); err == nil {
		t += " · répondre avant le " + texteQuand(d, true)
	}
	return t
}

// quandRetenu : « samedi 13 mars à 14 h », le créneau retenu.
func (v *sondageVu) quandRetenu(fz *time.Location) string {
	for _, c := range v.Creneaux {
		if c.ID == v.Retenu {
			if d, err := time.Parse(time.RFC3339, c.Debut); err == nil {
				return texteQuand(d.In(fz), c.JourEntier)
			}
		}
	}
	return ""
}

// texteMeilleur : la date qui réunit le plus de monde (des « oui » d'abord, puis des « peut-être »),
// comme le tableau du MJ la surligne.
func (v *sondageVu) texteMeilleur(fz *time.Location) string {
	var m *creneauVu
	score := 0
	for i := range v.Creneaux {
		c := &v.Creneaux[i]
		if sc := c.Oui*2 + c.PeutEtre; c.Oui > 0 && sc > score {
			m, score = c, sc
		}
	}
	if m == nil {
		return "Aucune date n'a de « oui »."
	}
	return fmt.Sprintf("Le plus de monde : %s (%d oui, %d peut-être, %d non)", m.court(fz), m.Oui, m.PeutEtre, m.Non)
}

var (
	joursCourts = []string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."}
	moisCourts  = []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}
)

// court : « sam. 9 janv. 14 h » (sans l'heure pour toute la journée).
func (c creneauVu) court(fz *time.Location) string {
	d, err := time.Parse(time.RFC3339, c.Debut)
	if err != nil {
		return c.Date
	}
	d = d.In(fz)
	t := fmt.Sprintf("%s %d %s", joursCourts[d.Weekday()], d.Day(), moisCourts[d.Month()-1])
	if !c.JourEntier {
		t += " " + heureFR(d)
	}
	return t
}

// relancerSondage : POST /api/sondages/{id}/relance — le MJ demande une réponse à ceux qui n'ont
// pas répondu à toutes les dates d'un sondage ouvert. Réponse : {"relances": n, "noms": [...]}.
func (s *Serveur) relancerSondage(w http.ResponseWriter, r *http.Request) {
	id, err := idDe(r)
	if err != nil {
		erreur(w, 404, "Sondage introuvable.")
		return
	}
	l, err := s.lireSondages(0, id, false)
	if err != nil {
		erreurStore(w, err)
		return
	}
	if len(l) == 0 {
		erreur(w, 404, "Sondage introuvable.")
		return
	}
	v := l[0]
	if v.Statut != agenda.SondageOuvert {
		erreur(w, 422, "Ce sondage est clos : rien à relancer.")
		return
	}
	pour, noms := []int64{}, []string{}
	for _, p := range v.Participants {
		if !v.aToutRepondu(p) {
			pour, noms = append(pour, p.PJ), append(noms, p.Nom)
		}
	}
	if len(pour) > 0 {
		s.notifier(store.NouvelleNotif{Genre: store.NotifRelance, Lien: lienAgendaJoueur,
			Titre: "Le MJ attend votre réponse au sondage " + v.nom(), Texte: v.consigne(s.fuseau())}, pour...)
		camp := ""
		if v.Campagne != nil {
			camp = v.Campagne.Nom
		}
		s.store.Noter("sondages : relance", nomSondage(v.Titre, camp)+" — "+strings.Join(noms, ", "), auteurDe(r))
	}
	repondre(w, 200, map[string]any{"relances": len(pour), "noms": noms})
}
