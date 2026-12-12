package serveur

import (
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
)

// Effets en combat (1.7.0) : sur un PJ, sa feuille porte les effets ; le combat en garde une copie,
// et ses valeurs viennent de la feuille. Ce qui suit fait suivre la feuille aux actions du combat,
// sous le verrou de la salle (jamais s.salles.recaler, qui le reprendrait) : la fin du tour d'un PJ
// décompte ses effets en rounds, la fin du combat termine ses effets « jusqu'à la fin du combat »
// et en rounds, « Annuler » reprend de la feuille ce qu'elle porte (les PV restent ceux du combat).

// pjsDuCombat : les PJ de l'univers qui se battent dans st.
func pjsDuCombat(st *combat.Etat) []int64 {
	var out []int64
	for _, c := range st.Cbts {
		if c.Ref != nil && c.Ref.Kind == "pj" && c.Ref.ID != 0 && !slices.Contains(out, c.Ref.ID) {
			out = append(out, c.Ref.ID)
		}
	}
	return out
}

// rafraichirDeFeuille : les combattants du PJ pj reprennent les valeurs et les effets de sa feuille.
func (s *Serveur) rafraichirDeFeuille(st *combat.Etat, pj int64, avecPv bool) bool {
	fc, err := s.ficheCombat("pj", pj)
	if err != nil {
		return false
	}
	return st.RafraichirPJ(pj, *fc, avecPv)
}

// feuilleChange : la feuille du PJ pj change par le combat (décompte, fin du combat) ; finir :
// change ses effets et renvoie ce qui prend fin, pour le journal. La feuille est écrite (notée si
// un effet prend fin), puis les combattants de ce PJ dans st la reprennent, PV compris.
func (s *Serveur) feuilleChange(st *combat.Etat, pj int64, deja map[int64]string, quand, auteur string, finir func(*fiches.Feuille) ([]fiches.EffetActif, bool)) {
	e, err := s.store.Lire(pj)
	if err != nil {
		return
	}
	f, modifie, existe, err := s.feuilleDe(e)
	if err != nil || !existe {
		return
	}
	finis, change := finir(f)
	if !change {
		return
	}
	f.Deriver(niveauDe(e), orVide(s.lireRegles().Personnage)) // PV et PM plafonnés au nouveau maximum
	if len(finis) > 0 {
		noms := make([]string, len(finis))
		for i, x := range finis {
			noms[i] = x.Origine + " (" + x.TexteBonus() + ")"
		}
		_, err = s.store.EcrireFeuilleNotee(pj, f.Stockage(), modifie, "effets terminés", quand+" : "+strings.Join(noms, ", "), auteur)
	} else {
		_, err = s.store.EcrireFeuille(pj, f.Stockage(), modifie, "")
	}
	if err != nil {
		log.Printf("effets du combat sur la feuille n°%d : %v", pj, err)
		return
	}
	s.rafraichirDeFeuille(st, pj, true)
	delete(deja, pj)
	s.joueurs.fiche(pj)
}

// feuillesApres : ce que la feuille des PJ suit de l'action a, déjà appliquée à st (et ses PV
// reportés). fini : le combattant dont le tour vient de s'achever (« suivant »), ou nil.
func (s *Serveur) feuillesApres(st *combat.Etat, a combat.Action, fini *combat.Combattant, deja map[int64]string, auteur string) {
	switch a.Type {
	case "suivant":
		if fini == nil || fini.Ref == nil || fini.Ref.Kind != "pj" || fini.Ref.ID == 0 {
			return
		}
		s.feuilleChange(st, fini.Ref.ID, deja, "fin du tour en combat", auteur, (*fiches.Feuille).DecompterRound)
	case "terminer":
		for _, pj := range pjsDuCombat(st) {
			s.feuilleChange(st, pj, deja, "fin du combat", auteur, func(f *fiches.Feuille) ([]fiches.EffetActif, bool) {
				finis := f.Expirer("combat", false, false)
				return finis, len(finis) > 0
			})
		}
	}
}

// feuillesAnnuler : « Annuler » a remis un instantané du combat ; les combattants des PJ reprennent
// les valeurs et les effets que leur feuille porte (les PV restent ceux de l'instantané, que le
// report écrit ensuite sur la feuille).
func (s *Serveur) feuillesAnnuler(st *combat.Etat) {
	for _, pj := range pjsDuCombat(st) {
		s.rafraichirDeFeuille(st, pj, false)
	}
}

// recalerFeuille : la feuille du PJ pj vient de changer hors du combat (effet posé, arrêté ou
// expiré, objet utilisé, PV changés…) ; les combats en cours où il se bat en reprennent valeurs,
// effets, PV et PM. L'historique des annulations suit : valeurs et effets de la feuille, PV et PM
// décalés d'autant (un « Annuler » ne défait pas ce qui s'est passé hors du combat).
func (h *salles) recalerFeuille(pj int64) {
	docs, err := h.s.store.ListerDocs(collCombats)
	if err != nil {
		return
	}
	fc, err := h.s.ficheCombat("pj", pj)
	if err != nil {
		return
	}
	for _, d := range docs {
		var st combat.Etat
		if json.Unmarshal(d.Data, &st) != nil || st.Termine {
			continue
		}
		sa, err := h.salle(d.ID)
		if err != nil {
			continue
		}
		sa.mu.Lock()
		pv, pm, ok := sa.etat.PvPJ(pj)
		if ok && sa.etat.RafraichirPJ(pj, *fc, true) {
			npv, npm, _ := sa.etat.PvPJ(pj)
			for i, avant := range sa.hist {
				ancien := restaurer(avant)
				ancien.RafraichirPJ(pj, *fc, false)
				ancien.DecalerPJ(pj, npv-pv, npm-pm)
				sa.hist[i], _ = json.Marshal(ancien)
			}
			delete(sa.reporte, pj)
			data, _ := json.Marshal(sa.etat)
			if _, err := h.s.store.MajDoc(collCombats, d.ID, data, sa.etat.Nom, ""); err != nil {
				log.Printf("recalage du combat %d : %v", d.ID, err)
			}
			sa.diffuser(sa.message(d.ID))
		}
		sa.mu.Unlock()
	}
}

// nomEffetVu : ce que la table voit d'un effet en combat : son origine, et les rounds qui lui
// restent ; jamais ses valeurs (le bonus d'un adversaire en dirait trop).
func nomEffetVu(e combat.EffetCombat) string {
	if e.Duree.Genre == "rounds" && e.Restant > 0 {
		return fmt.Sprintf("%s (%d r.)", e.Origine, e.Restant)
	}
	return e.Origine
}
