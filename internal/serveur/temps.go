package serveur

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Avancer le temps d'une campagne (projet 25) : sa date actuelle (date_actuelle, au calendrier du
// monde) avance de n jours ; la réponse donne les événements du monde franchis (ceux de la campagne
// et ceux de l'histoire du monde) et les PJ en jeu à qui proposer le « Nouveau jour », que l'écran
// propose sans l'imposer. Rien de nouveau n'est rangé : la date est un champ de la campagne, qui se
// synchronise déjà. L'annulation remet l'ancienne date tant que personne n'y a touché ; le Nouveau
// jour, action distincte, ne s'annule pas.

// joursMaxTemps : on n'avance pas de plus d'un coup (une saisie erronée resterait annulable).
const joursMaxTemps = 999

func (s *Serveur) routesTemps() {
	s.mux.HandleFunc("POST /api/campagnes/{id}/temps", s.avancerTemps)
	s.mux.HandleFunc("POST /api/campagnes/{id}/temps/annuler", s.annulerTemps)
}

// evenementFranchi : un événement du monde daté dans l'intervalle franchi.
type evenementFranchi struct {
	ID     int64  `json:"id"`
	Nom    string `json:"nom"`
	Date   string `json:"date"`          // en toutes lettres
	Fin    string `json:"fin,omitempty"` // date_fin, s'il dure
	Statut string `json:"statut,omitempty"`
	Monde  bool   `json:"monde,omitempty"` // histoire du monde (sans campagne)
	absolu int
}

// pjJour : un PJ en jeu de la campagne, avec une feuille, à qui proposer le Nouveau jour.
type pjJour struct {
	ID  int64  `json:"id"`
	Nom string `json:"nom"`
}

// dateDe lit une date du monde rangée dans une fiche ({"an", "mois", "jour"}).
func dateDe(v any) (modele.DateJeu, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return modele.DateJeu{}, false
	}
	return modele.DateJeu{An: int(num(m["an"])), Mois: int(num(m["mois"])), Jour: int(num(m["jour"]))}, true
}

func dateRangee(d modele.DateJeu) map[string]any {
	return map[string]any{"an": float64(d.An), "mois": float64(d.Mois), "jour": float64(d.Jour)}
}

// campagneDatee : la campagne du chemin et sa date actuelle (422 si elle n'en a pas de valide).
func (s *Serveur) campagneDatee(w http.ResponseWriter, r *http.Request) (store.Entite, modele.DateJeu, bool) {
	id, _ := idDe(r)
	c, err := s.store.Lire(id)
	if err != nil || c.Type != "campagne" {
		erreur(w, 404, "Campagne introuvable.")
		return c, modele.DateJeu{}, false
	}
	if c.Archive {
		erreur(w, 422, "Cette campagne est archivée : restaurez-la pour avancer son temps.")
		return c, modele.DateJeu{}, false
	}
	d, ok := dateDe(c.Data["date_actuelle"])
	if !ok || s.store.Calendrier().VerifierDate(d) != nil {
		erreur(w, 422, "Donnez d'abord une date actuelle (en jeu) à la campagne : le temps avance à partir d'elle.")
		return c, d, false
	}
	return c, d, true
}

// combatsEnCours : les noms des combats non terminés de cette campagne ou sans campagne (un combat
// improvisé hors de toute campagne peut concerner celle-ci) ; ceux d'une autre campagne ne comptent
// pas. Ceux d'ici, et sur une
// copie reliée et connectée, ceux qui tournent sur le serveur (ils ne sont pas rangés ici, direct.go).
// Serveur injoignable : ceux d'ici seulement.
func (s *Serveur) combatsEnCours(campagne int64) ([]string, error) {
	docs, err := s.store.ListerDocs(collCombats)
	if err != nil {
		return nil, err
	}
	noms, vus := []string{}, map[int64]bool{}
	for _, d := range docs {
		var st combat.Etat
		if json.Unmarshal(d.Data, &st) == nil && !st.Termine && (st.CampagneID == campagne || st.CampagneID == 0) {
			noms = append(noms, st.Nom)
			vus[d.ID] = true
		}
	}
	if cl := s.clientDirect(); cl != nil {
		code, rep, err := cl.Relayer(http.MethodGet, "/api/combats?en_cours=1", nil)
		s.noterDirect(err)
		var distants []resumeCombat
		if err == nil && code == http.StatusOK && json.Unmarshal(rep, &distants) == nil {
			for _, c := range distants {
				if !c.Termine && (c.Campagne == campagne || c.Campagne == 0) && !vus[c.ID] {
					noms = append(noms, c.Nom)
				}
			}
		}
	}
	return noms, nil
}

// avancerTemps : POST /api/campagnes/{id}/temps {"jours": n, "confirmer"?} — la date actuelle de la
// campagne avance de n jours (1 à 999). Un combat encore en cours, de la campagne ou sans
// campagne : 409, sauf avec
// "confirmer": true.
func (s *Serveur) avancerTemps(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Jours     int  `json:"jours"`
		Confirmer bool `json:"confirmer"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if in.Jours < 1 || in.Jours > joursMaxTemps {
		erreur(w, 422, "Avancer de 1 à "+strconv.Itoa(joursMaxTemps)+" jours.")
		return
	}
	c, avant, ok := s.campagneDatee(w, r)
	if !ok {
		return
	}
	if !in.Confirmer {
		noms, err := s.combatsEnCours(c.ID)
		if err != nil {
			erreurStore(w, err)
			return
		}
		if len(noms) > 0 {
			repondre(w, 409, map[string]any{"detail": "Un combat est encore en cours : avancer le temps quand même ?", "combats": noms})
			return
		}
	}
	cal := s.store.Calendrier()
	apres, err := cal.Ajouter(avant, in.Jours)
	if err != nil {
		erreur(w, 422, err.Error())
		return
	}
	if err := s.ecrireDate(r, c, avant, apres, fmt.Sprintf("+%d jour%s", in.Jours, map[bool]string{true: "s"}[in.Jours > 1])); err != nil {
		erreurStore(w, err)
		return
	}
	evts, err := s.evenementsFranchis(c.ID, avant, apres)
	if err != nil {
		erreurStore(w, err)
		return
	}
	pjs, err := s.pjsDuJour(c.ID)
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"campagne": c.ID, "jours": in.Jours, "avant": dateRangee(avant), "apres": dateRangee(apres),
		"avant_texte": cal.Texte(avant), "apres_texte": cal.Texte(apres), "evenements": evts, "pj": pjs})
}

// annulerTemps : POST /api/campagnes/{id}/temps/annuler {"avant", "apres"} — la campagne revient à
// « avant », seulement si sa date est encore « apres » (sinon 409 : quelqu'un l'a changée depuis).
func (s *Serveur) annulerTemps(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Avant modele.DateJeu `json:"avant"`
		Apres modele.DateJeu `json:"apres"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	c, actuelle, ok := s.campagneDatee(w, r)
	if !ok {
		return
	}
	cal := s.store.Calendrier()
	if actuelle != in.Apres {
		erreur(w, 409, "La date de la campagne a changé depuis ("+cal.Texte(actuelle)+") : rien n'est annulé.")
		return
	}
	if cal.VerifierDate(in.Avant) != nil || cal.Absolu(in.Avant) > cal.Absolu(in.Apres) {
		erreur(w, 422, "Date à rétablir invalide.")
		return
	}
	if err := s.ecrireDate(r, c, actuelle, in.Avant, "annulé"); err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"campagne": c.ID, "date": dateRangee(in.Avant), "date_texte": cal.Texte(in.Avant)})
}

// ecrireDate range la nouvelle date de la campagne, par le store, et le note au journal.
// La campagne doit être restée telle qu'elle a été lue (c.Modifie) : sinon store.ErrConflit (409), et
// rien n'est écrit ; deux pas simultanés, ou une annulation pendant une autre modification, ne
// s'écrasent donc pas.
func (s *Serveur) ecrireDate(r *http.Request, c store.Entite, de, a modele.DateJeu, quoi string) error {
	auteur := auteurDe(r)
	if _, err := s.store.Modifier(c.ID, store.Maj{Data: map[string]any{"date_actuelle": dateRangee(a)}, Attendu: c.Modifie}, auteur); err != nil {
		return err
	}
	cal := s.store.Calendrier()
	s.store.NoterFiche("temps", c.ID, c.Nom, fmt.Sprintf("%s : du %s au %s", quoi, cal.Texte(de), cal.Texte(a)), auteur)
	return nil
}

// evenementsFranchis : les événements de la campagne et ceux sans campagne (histoire du monde) qui
// commencent ou finissent après « avant », jusqu'à « apres » compris, du plus ancien au plus récent.
func (s *Serveur) evenementsFranchis(campagne int64, avant, apres modele.DateJeu) ([]evenementFranchi, error) {
	tout, err := s.store.Toutes()
	if err != nil {
		return nil, err
	}
	cal := s.store.Calendrier()
	de, a := cal.Absolu(avant), cal.Absolu(apres)
	dedans := func(v any) (int, bool) {
		d, ok := dateDe(v)
		if !ok || cal.VerifierDate(d) != nil {
			return 0, false
		}
		n := cal.Absolu(d)
		return n, n > de && n <= a
	}
	out := []evenementFranchi{}
	for _, e := range tout {
		if e.Type != "evenement" || e.Archive {
			continue
		}
		camp := premierID(e.Data["campagne"])
		if camp != 0 && camp != campagne {
			continue
		}
		debut, ok1 := dedans(e.Data["date_jeu"])
		fin, ok2 := dedans(e.Data["date_fin"])
		if !ok1 && !ok2 {
			continue
		}
		x := evenementFranchi{ID: e.ID, Nom: e.Nom, Monde: camp == 0, absolu: debut}
		if !ok1 {
			x.absolu = fin
		}
		if d, ok := dateDe(e.Data["date_jeu"]); ok {
			x.Date = cal.Texte(d)
		}
		if d, ok := dateDe(e.Data["date_fin"]); ok {
			x.Fin = cal.Texte(d)
		}
		x.Statut, _ = e.Data["statut"].(string)
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].absolu < out[j].absolu })
	return out, nil
}

// pjsDuJour : les PJ en jeu de la campagne (actifs et absents, ni morts ni partis) qui ont une
// feuille ; vide sans la fonctionnalité « feuilles ».
func (s *Serveur) pjsDuJour(campagne int64) ([]pjJour, error) {
	out := []pjJour{}
	if !s.store.Active("feuilles") {
		return out, nil
	}
	tout, err := s.store.Toutes()
	if err != nil {
		return nil, err
	}
	for _, e := range tout {
		if e.Type != "pj" || e.Archive || horsJeu(e) || premierID(e.Data["campagne"]) != campagne {
			continue
		}
		if _, _, err := s.store.LireFeuille(e.ID); err == nil {
			out = append(out, pjJour{ID: e.ID, Nom: e.Nom})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return store.Plier(out[i].Nom) < store.Plier(out[j].Nom) })
	return out, nil
}
