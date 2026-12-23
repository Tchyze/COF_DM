package serveur

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Effets actifs sur la feuille d'un PJ (1.7.0, sous-lot A) : le MJ en pose un à la main ou en
// arrête un ; le repos et le Nouveau jour retirent ceux qui prennent fin. Les utilisations d'un
// objet ou d'une capacité (sous-lot B) et les propositions des joueurs (sous-lot C) passeront par
// le même Poser. Rien ici n'est ouvert aux joueurs : ces routes ne sont dans aucune liste blanche.

func (s *Serveur) routesEffets() {
	s.mux.HandleFunc("POST /api/feuilles/{id}/effets", s.poserEffet)
	s.mux.HandleFunc("POST /api/feuilles/{id}/effets/{n}/arreter", s.arreterEffet)
}

// poserEffet : le MJ pose à la main un effet temporaire sur le PJ (un sort d'un PNJ, une potion
// déjà bue…). {"origine":"…","effet":{"bonus":[…],"duree":{…}},"arme":{"objet":3,"nom":"…"},
// "rang":2,"modifie":…}. Un effet immédiat n'a pas sa place ici : il passe par une utilisation.
func (s *Serveur) poserEffet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Origine string            `json:"origine"`
		Effet   map[string]any    `json:"effet"`
		Arme    *fiches.ArmeVisee `json:"arme"`
		Rang    int               `json:"rang"`
		Cache   bool              `json:"cache"`
		Modifie float64           `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	e, f, ok := s.pjAvecFeuille(w, r)
	if !ok || refusHorsJeu(w, e) {
		return
	}
	actif, err := s.poserSurFeuille(e, f, in.Origine, in.Effet, in.Arme, in.Rang, in.Cache, auteurDe(r))
	var refus refusEffet
	if errors.As(err, &refus) {
		erreur(w, 422, string(refus))
		return
	}
	if err != nil {
		erreurFiche(w, err)
		return
	}
	s.ecrireEffets(w, r, e, f, in.Modifie, "effet posé", actif.Origine+" : "+s.texteEffet(actif))
}

// refusEffet : un effet que la feuille ne peut pas recevoir (422, avec ce message).
type refusEffet string

func (r refusEffet) Error() string { return string(r) }

// poserSurFeuille pose sur la feuille f du PJ e l'effet décrit (la forme de modele.Effet), ses
// bonus figés au rang donné ; arme : l'attaque visée (exigée par arme.attaque et arme.degats). La feuille
// n'est pas écrite. Erreur refusEffet : l'effet est refusé.
func (s *Serveur) poserSurFeuille(e store.Entite, f *fiches.Feuille, origine string, effet map[string]any, arme *fiches.ArmeVisee, rang int, cache bool, par string) (fiches.EffetActif, error) {
	eff, err := modele.NormaliserEffet(effet)
	if err != nil {
		return fiches.EffetActif{}, refusEffet("Effet : " + err.Error() + ".")
	}
	if eff == nil || (len(eff.Bonus) == 0 && eff.Recurrent == nil) {
		return fiches.EffetActif{}, refusEffet("Cet effet ne change rien sur la durée : un bonus, un malus ou un effet récurrent est attendu.")
	}
	if !s.regles().Chiffree() {
		return fiches.EffetActif{}, refusEffet("Sans pack système, la feuille ne calcule rien : importez-en un pour poser un effet.")
	}
	if err := ciblesConnues(s.regles(), eff, nil); err != nil {
		return fiches.EffetActif{}, refusEffet("Effet : " + err.Error() + ".")
	}
	actif := fiches.EffetActif{Origine: origine, Recurrent: eff.Recurrent, Duree: *eff.Duree, Par: par, Le: float64(time.Now().UnixMilli()) / 1000, Cache: cache}
	if fiches.VeutArme(eff.Bonus) {
		a := f.TrouverArme(arme)
		if a == nil {
			return fiches.EffetActif{}, refusEffet("Choisissez l'arme de la feuille que vise cet effet.")
		}
		actif.Arme = &fiches.ArmeVisee{Objet: a.Objet, Nom: a.Nom}
	}
	if rang < 0 || rang > 20 {
		return fiches.EffetActif{}, refusEffet("Rang : de 0 à 20.")
	}
	// figé sur les caractéristiques sans les effets temporaires : renouveler un effet qui augmente
	// lui-même la caractéristique dont il dépend ne le gonfle pas
	actifs := f.EffetsActifs
	f.EffetsActifs = nil
	s.deriver(e, f)
	actif.Bonus, err = f.FigerBonus(eff.Bonus, niveauDe(e), rang, s.regles())
	f.EffetsActifs = actifs
	if err != nil {
		return fiches.EffetActif{}, err
	}
	return f.Poser(actif)
}

// arreterEffet : le MJ arrête un effet actif avant son terme.
func (s *Serveur) arreterEffet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Modifie float64 `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		erreurStore(w, store.ErrIntrouvable)
		return
	}
	e, f, ok := s.pjAvecFeuille(w, r)
	if !ok {
		return
	}
	actif, ok := f.Arreter(n)
	if !ok {
		erreur(w, 404, "Cet effet n'est plus actif.")
		return
	}
	s.ecrireEffets(w, r, e, f, in.Modifie, "effet arrêté", actif.Origine+" : "+actif.TexteBonus())
}

// ecrireEffets : la feuille dont les effets actifs viennent de changer, recalculée (PV et PM
// plafonnés au nouveau maximum, jamais remontés), enregistrée avec sa ligne au journal.
func (s *Serveur) ecrireEffets(w http.ResponseWriter, r *http.Request, e store.Entite, f *fiches.Feuille, attendu float64, action, detail string) {
	s.deriver(e, f)
	modifie, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), attendu, action, detail, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.joueurs.fiche(e.ID)
	s.salles.recalerFeuille(e.ID, true) // en combat, il paraît aussitôt
	s.repondreFeuille(w, e, *f, modifie, true)
}

// texteEffet : un effet actif en clair, pour le journal (« FOR +2, jusqu'au prochain repos »).
func (s *Serveur) texteEffet(a fiches.EffetActif) string {
	return a.TexteBonus() + ", " + a.TexteDuree(s.nomRepos)
}

// nomRepos : le libellé d'un repos des règles (sa clé s'il n'y est plus).
func (s *Serveur) nomRepos(cle string) string {
	if r := reposDe(s.store.Pack().Pack, cle); r != nil {
		return r.Nom
	}
	return cle
}

func reposDe(p *pack.Pack, cle string) *pack.Repos {
	if p == nil {
		return nil
	}
	for i, x := range p.Repos {
		if x.Cle == cle {
			return &p.Repos[i]
		}
	}
	return nil
}

// expirerA : retire de la feuille les effets actifs qui prennent fin à cet événement (« jour », ou
// « repos:<clé> », un repos des règles, qui peut valoir un nouveau jour) et dit lesquels, pour le
// journal (vide : aucun).
func (s *Serveur) expirerA(f *fiches.Feuille, evenement string, benefiquesSeuls bool) string {
	nouveauJour, ok := s.evenementConnu(evenement)
	if !ok {
		return ""
	}
	finis := f.Expirer(evenement, nouveauJour, benefiquesSeuls)
	if len(finis) == 0 {
		return ""
	}
	noms := make([]string, len(finis))
	for i, x := range finis {
		noms[i] = x.Origine + " (" + x.TexteBonus() + ")"
	}
	return "effets terminés : " + strings.Join(noms, ", ")
}

// evenementConnu : l'événement (jour, ou repos:<clé> d'un repos des règles) est-il connu, et vaut-il
// un Nouveau jour ?
func (s *Serveur) evenementConnu(evenement string) (nouveauJour, ok bool) {
	if cle, ok := strings.CutPrefix(evenement, "repos:"); ok {
		r := reposDe(s.store.Pack().Pack, cle)
		if r == nil {
			return false, false
		}
		return r.NouveauJour, true
	}
	return evenement == "jour", evenement == "jour"
}

// rechargerA : les charges des objets qui se rechargent à cet événement reviennent au maximum ;
// le texte pour le journal (vide : rien), et les objets du monde dont la fiche est à recharger
// (après l'écriture de la feuille : chargesPleines).
func (s *Serveur) rechargerA(f *fiches.Feuille, evenement string) (string, []int64) {
	nouveauJour, ok := s.evenementConnu(evenement)
	if !ok {
		return "", nil
	}
	noms, liees := f.Recharger(evenement, nouveauJour)
	if len(noms) == 0 {
		return "", nil
	}
	return "objets rechargés : " + strings.Join(noms, ", "), liees
}

// chargesPleines : les fiches de ces objets du monde retrouvent toutes leurs charges.
func (s *Serveur) chargesPleines(ids []int64, auteur string) {
	for _, id := range ids {
		s.chargesObjet(id, func(c *modele.Charges) { c.Restantes = c.Max }, auteur)
	}
}

// effetsGardes : le corps d'une feuille reçue, avec les effets actifs et les utilisations de la
// feuille enregistrée à la place des siens : ils ne s'écrivent que par les routes des effets et des
// utilisations, jamais par la feuille.
func effetsGardes(corps []byte, ancienne *fiches.Feuille) ([]byte, error) {
	var champs map[string]json.RawMessage
	if err := json.Unmarshal(corps, &champs); err != nil || champs == nil {
		return corps, nil // illisible : la normalisation le dira
	}
	for k := range champs {
		if strings.EqualFold(k, "effets_actifs") || strings.EqualFold(k, "usages") || strings.EqualFold(k, "propositions") {
			delete(champs, k)
		}
	}
	if ancienne != nil {
		for cle, v := range map[string]any{"effets_actifs": ancienne.EffetsActifs, "usages": ancienne.Usages, "propositions": ancienne.Propositions} {
			b, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			if string(b) != "null" {
				champs[cle] = b
			}
		}
	}
	return json.Marshal(champs)
}
