package serveur

import (
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Fins des PJ : un PJ mort ou parti (modele.HorsJeu) reste consultable par son joueur, en lecture
// seule : fiche, feuille, inventaire, aides reçues. Plus aucune action en son nom : ni feuille, ni
// réponse aux séances, ni vote, ni pot commun, ni dés, ni montée de niveau ; le refus se fait ici,
// côté serveur (403). Marquer sa cloche lue n'est pas une action de jeu : permis. Sur la page des
// joueurs, le « Cimetière » et les « Partis » listent ceux de ses campagnes : pour le PJ d'un autre
// joueur, la fiche seulement.
//
// Sur un serveur, le compte garde les PJ qu'il a joués (comptes.Compte.Anciens) : il en relit la
// feuille et les aides, jamais celles du PJ d'un autre.

// msgHorsJeu : la réponse à toute action au nom d'un PJ mort ou parti.
const msgHorsJeu = "Ce personnage n'est plus en jeu : sa fiche se consulte, plus rien ne s'y joue."

// horsJeu : ce PJ est mort ou parti.
func horsJeu(e store.Entite) bool { return e.Type == "pj" && modele.HorsJeu(e.Data["statut"]) }

// refusHorsJeu répond 403 (et vrai) si le PJ est mort ou parti.
func refusHorsJeu(w http.ResponseWriter, e store.Entite) bool {
	if horsJeu(e) {
		erreur(w, 403, msgHorsJeu)
		return true
	}
	return false
}

// pjAction : le PJ au nom duquel le joueur agit (comme pjDocuments : celui du compte sur un serveur,
// le PJ « pj » à la maison), refusé (403) s'il est mort ou parti.
func (s *Serveur) pjAction(w http.ResponseWriter, r *http.Request) (store.Entite, bool) {
	id, ok := s.pjDocuments(w, r)
	if !ok {
		return store.Entite{}, false
	}
	e, err := s.store.Lire(id)
	if err != nil {
		erreurStore(w, err)
		return e, false
	}
	if refusHorsJeu(w, e) {
		return e, false
	}
	return e, true
}

// aJoue : sur un serveur, le compte joueur joue ce PJ (partagé), ou l'a joué et il est mort ou parti
// (partagé lui aussi) ; à la maison, toujours vrai.
func (s *Serveur) aJoue(r *http.Request, e store.Entite) bool {
	if _, restreint := s.pjDuCompte(r); !restreint {
		return true
	}
	c, _ := compteDe(r)
	return e.Type == "pj" && partagee(e) && c.AJoue(s.store.ID(), e.ID) && (c.Persos[s.store.ID()] == e.ID || horsJeu(e))
}

// pjLecture : pour une lecture (documents reçus, feuille, voies), le PJ visé : sur un serveur, celui du
// compte, ou l'un de ses anciens PJ s'il le nomme (?pj=) ; à la maison, comme pjDocuments.
func (s *Serveur) pjLecture(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if pj, restreint := s.pjDuCompte(r); restreint {
		if voulu := entierParam(r, "pj"); voulu != 0 && voulu != pj {
			if e, err := s.store.Lire(voulu); err == nil && s.aJoue(r, e) {
				return voulu, true
			}
		}
	}
	return s.pjDocuments(w, r)
}

// monPJOuAncien : comme monPJ (le PJ du chemin, celui du compte), ou l'un de ses anciens PJ : pour lire.
func (s *Serveur) monPJOuAncien(w http.ResponseWriter, r *http.Request) (store.Entite, bool) {
	id, _ := idDe(r)
	e, err := s.store.Lire(id)
	if id == 0 || err != nil || !s.aJoue(r, e) {
		erreurStore(w, store.ErrIntrouvable)
		return e, false
	}
	return e, true
}

// finJoueur : la fin d'un PJ telle que les joueurs la lisent.
type finJoueur struct {
	Date         string `json:"date,omitempty"`         // au calendrier du monde, en toutes lettres
	Seance       string `json:"seance,omitempty"`       // le nom de la séance (de sa campagne)
	Circonstance string `json:"circonstance,omitempty"` // liens [[Nom]] réduits à leur texte
}

// finDe : la fin d'un PJ mort ou parti (nil sinon). La séance n'est nommée que si elle est de la
// campagne du PJ ; rien d'autre n'en sort.
func (s *Serveur) finDe(e store.Entite) *finJoueur {
	if !horsJeu(e) {
		return nil
	}
	f := &finJoueur{}
	if m, ok := e.Data["fin_date"].(map[string]any); ok {
		f.Date = s.store.Calendrier().Texte(modele.DateJeu{An: int(num(m["an"])), Mois: int(num(m["mois"])), Jour: int(num(m["jour"]))})
	}
	if id := premierID(e.Data["fin_seance"]); id != 0 {
		if x, err := s.store.Lire(id); err == nil && x.Type == "seance" && !x.Archive {
			if c := premierID(x.Data["campagne"]); c != 0 && c == premierID(e.Data["campagne"]) {
				f.Seance = x.Nom
			}
		}
	}
	if t, _ := e.Data["fin_circonstance"].(string); strings.TrimSpace(t) != "" {
		f.Circonstance = strings.TrimSpace(sansLiens(t))
	}
	return f
}

// pjFini : un PJ mort ou parti dans le Cimetière ou les Partis.
type pjFini struct {
	ID       int64        `json:"id"`
	Nom      string       `json:"nom"`
	Joueur   string       `json:"joueur,omitempty"`
	Peuple   string       `json:"peuple,omitempty"`
	Profil   string       `json:"profil,omitempty"`
	Niveau   int          `json:"niveau"`
	Statut   string       `json:"statut"`
	Campagne string       `json:"campagne,omitempty"` // son nom
	Fin      *finJoueur   `json:"fin"`
	Recit    []champRecit `json:"recit"`
	Sien     bool         `json:"sien"`              // son joueur : il en lit aussi la feuille et les aides
	Feuille  bool         `json:"feuille,omitempty"` // (les siens) sa feuille existe
}

// finsJoueur : GET /api/joueur/fins[?pj=] — les PJ morts et partis des campagnes du joueur. Ses
// campagnes : sur un serveur, celles du PJ de son compte et de ses anciens PJ (même sans PJ actuel) ;
// à la maison, celles du PJ « pj » et des autres PJ au même nom de joueur, quel que soit leur statut.
// Sur un serveur, le PJ d'un autre n'y est que si sa fiche est partagée.
func (s *Serveur) finsJoueur(w http.ResponseWriter, r *http.Request) {
	_, restreint := s.pjDuCompte(r)
	vise := store.Entite{}
	if !restreint {
		id, ok := s.pjDocuments(w, r)
		if !ok {
			return
		}
		e, err := s.store.Lire(id)
		if err != nil {
			erreurStore(w, err)
			return
		}
		vise = e
	}
	tout, err := s.store.Toutes()
	if err != nil {
		erreurStore(w, err)
		return
	}
	cle := cleJoueur(vise)
	sien := func(e store.Entite) bool {
		if restreint {
			return s.aJoue(r, e)
		}
		return e.ID == vise.ID || (cle != "" && cleJoueur(e) == cle)
	}
	campagnes, noms := map[int64]bool{}, map[int64]string{}
	for _, e := range tout {
		switch {
		case e.Type == "campagne":
			noms[e.ID] = e.Nom
		case e.Type == "pj" && !e.Archive && sien(e):
			for _, c := range idsDe(e.Data["campagne"]) {
				campagnes[c] = true
			}
		}
	}
	morts, partis := []pjFini{}, []pjFini{}
	for _, e := range tout {
		if e.Type != "pj" || e.Archive || !horsJeu(e) || !slices.ContainsFunc(idsDe(e.Data["campagne"]), func(c int64) bool { return campagnes[c] }) {
			continue
		}
		if restreint && !partagee(e) { // sur un serveur, une fiche non partagée n'en dit rien
			continue
		}
		p := s.pjPourJoueur(e)
		x := pjFini{ID: e.ID, Nom: e.Nom, Joueur: p.Joueur, Peuple: p.Peuple, Profil: p.Profil, Niveau: p.Niveau, Statut: p.Statut,
			Campagne: noms[premierID(e.Data["campagne"])], Fin: s.finDe(e), Recit: []champRecit{}, Sien: sien(e)}
		x.Recit = p.Recit
		if x.Sien { // la feuille : seulement la sienne
			x.Feuille = p.Feuille
		}
		if p.Statut == "mort" {
			morts = append(morts, x)
		} else {
			partis = append(partis, x)
		}
	}
	for _, l := range [][]pjFini{morts, partis} {
		sort.SliceStable(l, func(i, j int) bool { return store.Plier(l[i].Nom) < store.Plier(l[j].Nom) })
	}
	repondre(w, 200, map[string]any{"morts": morts, "partis": partis})
}
