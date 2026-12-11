package serveur

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/agenda"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Sondages de dates (fonctionnalité « agenda ») : le MJ propose plusieurs créneaux pour la prochaine
// séance d'une campagne, les joueurs répondent oui, peut-être ou non à chacun (pour le PJ qu'ils y
// jouent), et le MJ retient un créneau : la séance est créée dans l'agenda. Chacun voit les réponses
// des autres, nom par nom. La date limite n'est qu'indicative : rien ne se ferme tout seul. Un
// document par sondage (collection « sondages », internal/agenda/sondage.go).

const collSondages = "sondages"

// errSondageAbsent : le sondage n'est pas à la portée de qui le demande (réponse : celle d'un
// sondage qui n'existe pas).
var errSondageAbsent = errors.New("sondage introuvable")

func (s *Serveur) routesSondages() {
	m := s.mux
	m.HandleFunc("GET /api/sondages", s.listerSondages)
	m.HandleFunc("POST /api/sondages", s.creerSondage)
	m.HandleFunc("GET /api/sondages/{id}", s.lireSondage)
	m.HandleFunc("PUT /api/sondages/{id}", s.modifierSondage)
	m.HandleFunc("DELETE /api/sondages/{id}", s.supprimerSondage)
	m.HandleFunc("POST /api/sondages/{id}/votes", s.voterSondageMJ)
	m.HandleFunc("POST /api/sondages/{id}/choisir", s.choisirSondage)
	m.HandleFunc("POST /api/sondages/{id}/clore", s.cloreSondage)
	m.HandleFunc("POST /api/sondages/{id}/rouvrir", s.rouvrirSondage)
	m.HandleFunc("POST /api/sondages/{id}/relance", s.parServeur(s.relancerSondage, true))
}

// sondageVu : un sondage tel que le MJ le voit.
type sondageVu struct {
	ID           int64           `json:"id"`
	Campagne     *store.Resume   `json:"campagne"`
	Titre        string          `json:"titre"`
	Texte        string          `json:"texte,omitempty"`
	Limite       string          `json:"limite,omitempty"`
	Statut       string          `json:"statut"`
	Retenu       int             `json:"retenu,omitempty"`
	Seance       *store.Resume   `json:"seance,omitempty"`
	Creneaux     []creneauVu     `json:"creneaux"`
	Participants []votantSondage `json:"participants"`
	SansReponse  int             `json:"sans_reponse"` // participants qui n'ont répondu à aucun créneau
	Complets     int             `json:"complets"`     // participants qui ont répondu à tous les créneaux (« a voté »)
	Cree         float64         `json:"cree"`
	Modifie      float64         `json:"modifie"`
	sondage      *agenda.Sondage // tel qu'il est rangé
	votes        map[int64]map[int]agenda.VoteSondage
}

// creneauVu : une date proposée, placée dans le temps, avec le décompte des réponses.
type creneauVu struct {
	ID         int              `json:"id"`
	Date       string           `json:"date"`
	Heure      string           `json:"heure,omitempty"`
	Duree      string           `json:"duree,omitempty"`
	Debut      string           `json:"debut"`
	Fin        string           `json:"fin"`
	JourEntier bool             `json:"jour_entier,omitempty"`
	Oui        int              `json:"oui"`
	PeutEtre   int              `json:"peut_etre"`
	Non        int              `json:"non"`
	Conflits   []conflitAffiche `json:"conflits,omitempty"` // sondage ouvert seulement
}

// votantSondage : un PJ attendu (actif dans la campagne), qui le joue, et ses réponses par créneau.
type votantSondage struct {
	PJ     int64             `json:"pj"`
	Nom    string            `json:"nom"`
	Joueur string            `json:"joueur,omitempty"`
	Votes  map[string]string `json:"votes"`            // numéro du créneau → oui, peut-être, non
	ParMJ  []int             `json:"par_mj,omitempty"` // créneaux où la réponse a été notée par le MJ
}

// nomSondage : ce que le journal en dit.
func nomSondage(titre, campagne string) string {
	if titre == "" {
		titre = "Sondage de dates"
	}
	if campagne != "" {
		return titre + " (" + campagne + ")"
	}
	return titre
}

// lireSondages : les sondages de l'univers (campagne : ceux d'une seule), vus par le MJ, les ouverts
// d'abord puis les plus récents. conflits : calculer les conflits d'agenda des sondages ouverts.
func (s *Serveur) lireSondages(campagne, seul int64, conflits bool) ([]*sondageVu, error) {
	docs, err := s.store.ListerDocs(collSondages)
	if err != nil {
		return nil, err
	}
	parCompte := s.joueursDesPJ()
	fz := s.fuseau()
	var seances []*seanceAgenda
	var ext []creneauExterne
	pretes := false
	persCamp := map[int64]map[string]string{}
	out := []*sondageVu{}
	for _, d := range docs {
		if seul != 0 && d.ID != seul {
			continue
		}
		x, err := agenda.NormaliserSondage(d.Data)
		if err != nil || (campagne != 0 && x.Campagne != campagne) {
			continue
		}
		v := &sondageVu{ID: d.ID, Titre: x.Titre, Texte: x.Texte, Limite: x.Limite, Statut: x.Statut, Retenu: x.Retenu,
			Creneaux: []creneauVu{}, Participants: []votantSondage{}, Cree: d.Cree, Modifie: d.Modifie, sondage: x,
			votes: map[int64]map[int]agenda.VoteSondage{}}
		if c, err := s.store.Lire(x.Campagne); err == nil && c.Type == "campagne" {
			v.Campagne = &store.Resume{ID: c.ID, Type: c.Type, Nom: c.Nom}
		}
		if x.Seance != 0 {
			if e, err := s.store.Lire(x.Seance); err == nil && e.Type == "seance" {
				v.Seance = &store.Resume{ID: e.ID, Type: e.Type, Nom: e.Nom}
			}
		}
		for _, vote := range x.Votes {
			if v.votes[vote.PJ] == nil {
				v.votes[vote.PJ] = map[int]agenda.VoteSondage{}
			}
			v.votes[vote.PJ][vote.Creneau] = vote
		}
		// les attendus : les PJ actifs de la campagne
		ids, err := s.store.PJActifs(x.Campagne)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			pj, err := s.store.Lire(id)
			if err != nil {
				continue
			}
			joueur, _ := pj.Data["joueur"].(string)
			joueur = strings.TrimSpace(joueur)
			if joueur == "" {
				joueur = parCompte[id]
			}
			p := votantSondage{PJ: id, Nom: pj.Nom, Joueur: joueur, Votes: map[string]string{}}
			for c, vote := range v.votes[id] {
				p.Votes[fmt.Sprint(c)] = vote.Reponse
				if vote.Par != "" {
					p.ParMJ = append(p.ParMJ, c)
				}
			}
			sort.Ints(p.ParMJ)
			if len(p.Votes) == 0 {
				v.SansReponse++
			}
			v.Participants = append(v.Participants, p)
		}
		for _, c := range x.Creneaux {
			debut, fin, entier, ok := agenda.Placer(c.Date, c.Heure, c.Duree, fz)
			if !ok {
				continue
			}
			cv := creneauVu{ID: c.ID, Date: c.Date, Heure: c.Heure, Duree: c.Duree, Debut: debut.Format(time.RFC3339),
				Fin: fin.Format(time.RFC3339), JourEntier: entier}
			for _, p := range v.Participants {
				switch p.Votes[fmt.Sprint(c.ID)] {
				case "oui":
					cv.Oui++
				case "peut-être":
					cv.PeutEtre++
				case "non":
					cv.Non++
				}
			}
			if conflits && x.Statut == agenda.SondageOuvert {
				if !pretes {
					if seances, err = s.seancesLocales(); err != nil {
						return nil, err
					}
					ext, pretes = s.creneauxAilleurs(), true
				}
				pers, ok := persCamp[x.Campagne]
				if !ok {
					if pers, err = s.personnesDeCampagne(x.Campagne); err != nil {
						return nil, err
					}
					persCamp[x.Campagne] = pers
				}
				cv.Conflits = conflitsEssai(seances, debut, fin, entier, pers, 0, ext, s.comptesMJ)
			}
			v.Creneaux = append(v.Creneaux, cv)
		}
		for _, p := range v.Participants {
			if v.aToutRepondu(p) {
				v.Complets++
			}
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Statut == agenda.SondageOuvert) != (out[j].Statut == agenda.SondageOuvert) {
			return out[i].Statut == agenda.SondageOuvert
		}
		return out[i].Modifie > out[j].Modifie
	})
	return out, nil
}

// listerSondages : GET /api/sondages[?campagne=] — les sondages, ouverts d'abord.
func (s *Serveur) listerSondages(w http.ResponseWriter, r *http.Request) {
	l, err := s.lireSondages(entierParam(r, "campagne"), 0, true)
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"fuseau": s.store.Fuseau(), "sondages": l})
}

// unSondage : le sondage de l'adresse, vu par le MJ (404 s'il n'existe pas).
func (s *Serveur) unSondage(w http.ResponseWriter, r *http.Request) (*sondageVu, bool) {
	id, err := idDe(r)
	if err != nil {
		erreur(w, 404, "Sondage introuvable.")
		return nil, false
	}
	l, err := s.lireSondages(0, id, true)
	if err != nil {
		erreurStore(w, err)
		return nil, false
	}
	if len(l) == 0 {
		erreur(w, 404, "Sondage introuvable.")
		return nil, false
	}
	return l[0], true
}

// GET /api/sondages/{id}
func (s *Serveur) lireSondage(w http.ResponseWriter, r *http.Request) {
	if v, ok := s.unSondage(w, r); ok {
		repondre(w, 200, v)
	}
}

// entreeSondage : ce que le MJ envoie pour créer ou modifier un sondage.
type entreeSondage struct {
	Campagne int64                   `json:"campagne"`
	Titre    string                  `json:"titre"`
	Texte    string                  `json:"texte"`
	Limite   string                  `json:"limite"`
	Creneaux []agenda.CreneauSondage `json:"creneaux"`
}

// POST /api/sondages {campagne, titre, texte, limite, creneaux: [{date, heure, duree}]}
func (s *Serveur) creerSondage(w http.ResponseWriter, r *http.Request) {
	var in entreeSondage
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	c, err := s.store.Lire(in.Campagne)
	if err != nil || c.Type != "campagne" {
		erreur(w, 422, "Choisissez la campagne du sondage.")
		return
	}
	x := &agenda.Sondage{Campagne: c.ID, Titre: in.Titre, Texte: in.Texte, Limite: in.Limite, Statut: agenda.SondageOuvert}
	for i := range in.Creneaux {
		in.Creneaux[i].ID = 0
	}
	if err := x.RemplacerCreneaux(in.Creneaux); err != nil {
		erreur(w, 422, majuscule(err.Error())+".")
		return
	}
	s.sondageMu.Lock()
	d, err := s.store.CreerDoc(collSondages, x.JSON(), nomSondage(x.Titre, c.Nom), auteurDe(r))
	s.sondageMu.Unlock()
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.repondreSondage(w, d.ID, 201)
}

// repondreSondage : le sondage tel qu'il est maintenant.
func (s *Serveur) repondreSondage(w http.ResponseWriter, id int64, code int) {
	l, err := s.lireSondages(0, id, true)
	if err != nil || len(l) == 0 {
		erreurStore(w, store.ErrIntrouvable)
		return
	}
	repondre(w, code, l[0])
}

// changerSondage : relit le sondage, le passe à f, et range le résultat ; sous sondageMu, pour que
// deux réponses arrivées ensemble ne s'écrasent pas.
func (s *Serveur) changerSondage(w http.ResponseWriter, r *http.Request, f func(x *agenda.Sondage, nomCampagne string) (journal bool, err error)) (id int64, ok bool) {
	id, err := idDe(r)
	if err != nil {
		erreur(w, 404, "Sondage introuvable.")
		return 0, false
	}
	s.sondageMu.Lock()
	defer s.sondageMu.Unlock()
	d, err := s.store.LireDoc(collSondages, id)
	if err != nil {
		erreur(w, 404, "Sondage introuvable.")
		return 0, false
	}
	x, err := agenda.NormaliserSondage(d.Data)
	if err != nil {
		erreurStore(w, err)
		return 0, false
	}
	nomCamp := ""
	if c, err := s.store.Lire(x.Campagne); err == nil {
		nomCamp = c.Nom
	}
	journal, err := f(x, nomCamp)
	if err != nil {
		var ev store.ErrValidation
		if errors.Is(err, errSondageAbsent) {
			erreur(w, 404, "Sondage introuvable.") // la même réponse qu'un sondage qui n'existe pas
		} else if errors.As(err, &ev) || errors.Is(err, store.ErrIntrouvable) {
			erreurStore(w, err)
		} else {
			erreur(w, 422, majuscule(err.Error())+".")
		}
		return 0, false
	}
	if err := x.Verifier(); err != nil {
		erreur(w, 422, majuscule(err.Error())+".")
		return 0, false
	}
	auteur := ""
	if journal {
		auteur = auteurDe(r)
	}
	if _, err := s.store.MajDoc(collSondages, id, x.JSON(), nomSondage(x.Titre, nomCamp), auteur); err != nil {
		erreurStore(w, err)
		return 0, false
	}
	return id, true
}

// PUT /api/sondages/{id} {titre, texte, limite, creneaux: [{id?, date, heure, duree}]} — un créneau
// sans numéro est nouveau ; un créneau qui change de jour ou d'heure perd ses réponses ; un créneau
// absent est retiré. Seulement tant que le sondage est ouvert.
func (s *Serveur) modifierSondage(w http.ResponseWriter, r *http.Request) {
	var in entreeSondage
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	id, ok := s.changerSondage(w, r, func(x *agenda.Sondage, _ string) (bool, error) {
		if x.Statut != agenda.SondageOuvert {
			return false, fmt.Errorf("%s", agenda.MsgSondageClos)
		}
		if in.Campagne != 0 && in.Campagne != x.Campagne {
			return false, fmt.Errorf("un sondage ne change pas de campagne")
		}
		x.Titre, x.Texte, x.Limite = in.Titre, in.Texte, in.Limite
		return true, x.RemplacerCreneaux(in.Creneaux)
	})
	if ok {
		s.repondreSondage(w, id, 200)
	}
}

// DELETE /api/sondages/{id}
func (s *Serveur) supprimerSondage(w http.ResponseWriter, r *http.Request) {
	id, err := idDe(r)
	if err != nil {
		erreur(w, 404, "Sondage introuvable.")
		return
	}
	s.sondageMu.Lock()
	defer s.sondageMu.Unlock()
	d, err := s.store.LireDoc(collSondages, id)
	if err != nil {
		erreur(w, 404, "Sondage introuvable.")
		return
	}
	nom := "Sondage de dates"
	if x, err := agenda.NormaliserSondage(d.Data); err == nil {
		camp := ""
		if c, err := s.store.Lire(x.Campagne); err == nil {
			camp = c.Nom
		}
		nom = nomSondage(x.Titre, camp)
	}
	if err := s.store.SupprimerDoc(collSondages, id, nom, auteurDe(r)); err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"supprime": true})
}

// POST /api/sondages/{id}/votes {pj, creneau, reponse} — le MJ note la réponse d'un joueur (dite à la
// table, par message…) pour un PJ actif de la campagne ; reponse vide : la retire.
func (s *Serveur) voterSondageMJ(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PJ      int64  `json:"pj"`
		Creneau int    `json:"creneau"`
		Reponse string `json:"reponse"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	id, ok := s.changerSondage(w, r, func(x *agenda.Sondage, _ string) (bool, error) {
		ids, err := s.store.PJActifs(x.Campagne)
		if err != nil {
			return false, err
		}
		attendu := false
		for _, a := range ids {
			attendu = attendu || a == in.PJ
		}
		if !attendu {
			return false, fmt.Errorf("ce PJ n'est pas un PJ actif de la campagne")
		}
		_, err = x.Voter(in.Creneau, in.PJ, in.Reponse, "MJ", float64(time.Now().Unix()))
		return false, err
	})
	if ok {
		s.repondreSondage(w, id, 200)
	}
}

// POST /api/sondages/{id}/choisir {creneau, nom?} — le MJ retient un créneau : la séance est créée
// dans l'agenda (campagne, numéro suivant, date, heure, durée, texte pour les joueurs ; prévue) et le
// sondage se clôt. Réponse : le sondage, avec la séance créée.
func (s *Serveur) choisirSondage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Creneau int    `json:"creneau"`
		Nom     string `json:"nom"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	id, ok := s.changerSondage(w, r, func(x *agenda.Sondage, _ string) (bool, error) {
		if x.Statut != agenda.SondageOuvert {
			return false, fmt.Errorf("%s", agenda.MsgSondageClos)
		}
		c, ok := x.Creneau(in.Creneau)
		if !ok {
			return false, fmt.Errorf("ce créneau n'est pas proposé")
		}
		numero, err := s.numeroSuivant(x.Campagne)
		if err != nil {
			return false, err
		}
		data := map[string]any{"campagne": x.Campagne, "statut": "prévue", "numero": numero, "date_reelle": c.Date}
		if c.Heure != "" {
			data["heure"] = c.Heure
		}
		if c.Duree != "" {
			data["duree"] = c.Duree
		}
		if x.Texte != "" {
			data["infos_joueurs"] = x.Texte
		}
		nom := strings.TrimSpace(in.Nom)
		if nom == "" {
			nom = fmt.Sprintf("Séance %d", numero)
		}
		e, err := s.store.Creer("seance", nom, data, nil, auteurDe(r))
		if err != nil {
			return false, err
		}
		x.Statut, x.Retenu, x.Seance = agenda.SondageClos, c.ID, e.ID
		return true, nil
	})
	if ok {
		s.repondreSondage(w, id, 200)
	}
}

// POST /api/sondages/{id}/clore — clore sans retenir de date.
func (s *Serveur) cloreSondage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.changerSondage(w, r, func(x *agenda.Sondage, _ string) (bool, error) {
		if x.Statut != agenda.SondageOuvert {
			return false, fmt.Errorf("%s", agenda.MsgSondageClos)
		}
		x.Statut = agenda.SondageClos
		return true, nil
	})
	if ok {
		s.repondreSondage(w, id, 200)
	}
}

// POST /api/sondages/{id}/rouvrir — rouvrir un sondage clos sans date retenue.
func (s *Serveur) rouvrirSondage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.changerSondage(w, r, func(x *agenda.Sondage, _ string) (bool, error) {
		if x.Statut == agenda.SondageOuvert {
			return false, nil
		}
		if x.Retenu != 0 {
			return false, fmt.Errorf("une date a été retenue et la séance créée : ce sondage ne se rouvre pas")
		}
		x.Statut = agenda.SondageOuvert
		return true, nil
	})
	if ok {
		s.repondreSondage(w, id, 200)
	}
}

// sondagesSupprime : une campagne effacée emporte ses sondages ; un PJ effacé, ses réponses.
func (s *Serveur) sondagesSupprime(e store.Entite, auteur string) {
	if e.Type != "campagne" && e.Type != "pj" {
		return
	}
	s.sondageMu.Lock()
	defer s.sondageMu.Unlock()
	docs, err := s.store.ListerDocs(collSondages)
	if err != nil {
		return
	}
	for _, d := range docs {
		x, err := agenda.NormaliserSondage(d.Data)
		if err != nil {
			continue
		}
		switch {
		case e.Type == "campagne" && x.Campagne == e.ID:
			_ = s.store.SupprimerDoc(collSondages, d.ID, nomSondage(x.Titre, e.Nom), auteur)
		case e.Type == "pj" && x.RetirerPJ(e.ID):
			_, _ = s.store.MajDoc(collSondages, d.ID, x.JSON(), "", "")
		}
	}
}

// ---------------------------------------------------------------- page des joueurs

// Un joueur voit les sondages OUVERTS de ses campagnes (celle du PJ du compte sur un serveur) : le
// titre, le texte du MJ, la date limite, les créneaux et les réponses de chacun, nom par nom, avec le
// total par créneau. Jamais un conflit d'agenda (il citerait une autre campagne), un lien [[Nom]], ni
// le fait qu'une réponse a été notée par le MJ. Il répond pour le PJ qu'il joue dans la campagne du
// sondage (sur un serveur, le PJ du compte et lui seul), s'il y est actif ; c'est sa seule écriture.

func (s *Serveur) routesSondagesJoueurs(m *http.ServeMux) {
	m.HandleFunc("GET /api/joueur/sondages", s.sondagesJoueur)
	m.HandleFunc("POST /api/joueur/sondages/{id}/vote", s.voterSondageJoueur)
}

// sondageJoueur : un sondage tel qu'un joueur le voit (champs choisis un par un : rien de ce que le
// MJ y voit en plus n'y passe).
type sondageJoueur struct {
	ID           int64           `json:"id"`
	Campagne     string          `json:"campagne,omitempty"`
	Titre        string          `json:"titre,omitempty"`
	Texte        string          `json:"texte,omitempty"`
	Limite       string          `json:"limite,omitempty"`
	Creneaux     []creneauJoueur `json:"creneaux"`
	Participants []votantJoueur  `json:"participants"`
	MonPJ        int64           `json:"mon_pj"` // le PJ pour qui il répond (0 : aucun PJ actif à lui dans la campagne)
	cree         float64
}

type creneauJoueur struct {
	ID         int    `json:"id"`
	Date       string `json:"date"`
	Heure      string `json:"heure,omitempty"`
	Duree      string `json:"duree,omitempty"`
	Debut      string `json:"debut"`
	Fin        string `json:"fin"`
	JourEntier bool   `json:"jour_entier,omitempty"`
	Oui        int    `json:"oui"`
	PeutEtre   int    `json:"peut_etre"`
	Non        int    `json:"non"`
}

type votantJoueur struct {
	PJ     int64             `json:"pj"`
	Nom    string            `json:"nom"`
	Joueur string            `json:"joueur,omitempty"`
	Votes  map[string]string `json:"votes"`
}

// sesPJ : le PJ visé par la requête et ceux de la même personne (voir pjsDuJoueur), dans l'ordre où
// ils répondent pour elle.
func (s *Serveur) sesPJ(w http.ResponseWriter, r *http.Request) ([]int64, bool) {
	id, ok := s.pjDocuments(w, r)
	if !ok {
		return nil, false
	}
	pj, err := s.store.Lire(id)
	if err != nil {
		erreurStore(w, err)
		return nil, false
	}
	l, err := s.pjsDuJoueur(r, pj)
	if err != nil {
		erreurStore(w, err)
		return nil, false
	}
	ids := make([]int64, len(l))
	for i, e := range l {
		ids[i] = e.ID
	}
	return ids, true
}

// votantParmi : le premier de ses PJ qui est parmi les PJ actifs de la campagne (0 : aucun).
func votantParmi(siens []int64, actifs []int64) int64 {
	for _, p := range siens {
		for _, a := range actifs {
			if a == p {
				return p
			}
		}
	}
	return 0
}

// sondagesJoueur : GET /api/joueur/sondages[?pj=] — les sondages ouverts de ses campagnes.
func (s *Serveur) sondagesJoueur(w http.ResponseWriter, r *http.Request) {
	siens, ok := s.sesPJ(w, r)
	if !ok {
		return
	}
	campagnes := map[int64]bool{}
	for _, id := range siens {
		if e, err := s.store.Lire(id); err == nil {
			for _, c := range idsDe(e.Data["campagne"]) {
				campagnes[c] = true
			}
		}
	}
	l, err := s.lireSondages(0, 0, false)
	if err != nil {
		erreurStore(w, err)
		return
	}
	// mort ou parti : il lit les sondages de ses campagnes, il n'y vote plus pour personne
	fige := false
	if e, err := s.store.Lire(siens[0]); err == nil {
		fige = horsJeu(e)
	}
	out := []sondageJoueur{}
	for _, v := range l {
		if v.Statut != agenda.SondageOuvert || !campagnes[v.sondage.Campagne] {
			continue
		}
		x := sondageJoueur{ID: v.ID, Titre: sansLiens(v.Titre), Texte: sansLiens(v.Texte), Limite: v.Limite,
			Creneaux: make([]creneauJoueur, 0, len(v.Creneaux)), Participants: make([]votantJoueur, 0, len(v.Participants)), cree: v.Cree}
		if v.Campagne != nil {
			x.Campagne = v.Campagne.Nom
		}
		for _, c := range v.Creneaux {
			x.Creneaux = append(x.Creneaux, creneauJoueur{ID: c.ID, Date: c.Date, Heure: c.Heure, Duree: c.Duree, Debut: c.Debut, Fin: c.Fin,
				JourEntier: c.JourEntier, Oui: c.Oui, PeutEtre: c.PeutEtre, Non: c.Non})
		}
		actifs := make([]int64, 0, len(v.Participants))
		for _, p := range v.Participants {
			actifs = append(actifs, p.PJ)
			x.Participants = append(x.Participants, votantJoueur{PJ: p.PJ, Nom: p.Nom, Joueur: p.Joueur, Votes: p.Votes})
		}
		if !fige {
			x.MonPJ = votantParmi(siens, actifs)
		}
		out = append(out, x)
	}
	// dans l'ordre où le MJ les a ouverts : une carte ne saute pas d'une place à chaque réponse
	sort.SliceStable(out, func(i, j int) bool { return out[i].cree < out[j].cree })
	repondre(w, 200, map[string]any{"fuseau": s.store.Fuseau(), "sondages": out})
}

// voterSondageJoueur : POST /api/joueur/sondages/{id}/vote[?pj=] {"creneau": n, "reponse": "oui" |
// "peut-être" | "non" | ""} — le joueur répond à un créneau pour le PJ qu'il joue dans la campagne du
// sondage (sur un serveur, celui du compte), s'il y est actif ; "" retire sa réponse. Un sondage d'une
// autre campagne : 404 ; clos : 422. Ni journal ni « noté par le MJ » : c'est le joueur lui-même.
// Réponse : ses sondages, comme GET /api/joueur/sondages.
func (s *Serveur) voterSondageJoueur(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Creneau int    `json:"creneau"`
		Reponse string `json:"reponse"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if _, ok := s.pjAction(w, r); !ok { // mort ou parti : plus de vote en son nom
		return
	}
	siens, ok := s.sesPJ(w, r)
	if !ok {
		return
	}
	// le MJ en est prévenu par le veilleur, les réponses d'un joueur regroupées (sondages_notifs.go)
	_, ok = s.changerSondage(w, r, func(x *agenda.Sondage, _ string) (bool, error) {
		actifs, err := s.store.PJActifs(x.Campagne)
		if err != nil {
			return false, err
		}
		votant := votantParmi(siens, actifs)
		if votant == 0 {
			return false, errSondageAbsent // pas sa campagne : rien n'en est dit
		}
		_, err = x.Voter(in.Creneau, votant, in.Reponse, "", float64(time.Now().Unix()))
		return false, err
	})
	if ok {
		s.sondagesJoueur(w, r)
	}
}
