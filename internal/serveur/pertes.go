package serveur

import (
	"net/http"
	"strings"

	"github.com/Tchyze/cof_dm/internal/combat"
)

// perdre : POST /api/feuilles/{id}/pertes, par le MJ seul. Un jet qui fait perdre une ressource, hors
// combat : le moteur de combat le joue sur le PJ seul, et la feuille garde ce qui reste. Le joueur voit
// sa ressource changer, jamais le jet, ni les montants, ni le détail (au journal de l'univers, que seul le MJ lit).
func (s *Serveur) perdre(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cle       string            `json:"cle"`
		Montants  map[string]string `json:"montants"`
		Variantes []string          `json:"variantes"`
		Divers    int               `json:"divers"`
		Des       []int             `json:"des"` // les vrais dés ; absents : le serveur lance
		Modifie   float64           `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	e, f, ok := s.pjAvecFeuille(w, r)
	if !ok {
		return
	}
	s.deriver(e, f)
	if f.Manque("ressource." + s.ressourcePerdue(in.Cle) + ".max") {
		erreur(w, 422, "À saisir d'abord sur la feuille : "+s.nomsASaisir(f)+".")
		return
	}
	c := combat.DepuisFiche(s.ficheDePJ(e, f), "pj", "", "pj")
	st := combat.NouveauDe(e.Nom, []*combat.Combattant{c}, s.reglesCombat(), true)
	a := combat.Action{Type: "perte", Cle: in.Cle, Cibles: []string{c.ID}, Montants: in.Montants, Variantes: in.Variantes, Divers: in.Divers}
	if in.Des != nil {
		a.Saisies = map[string][]int{c.ID: in.Des}
	}
	if err := st.Appliquer(a); err != nil {
		erreur(w, 422, err.Error()) // le moteur ne rend que des refus à montrer
		return
	}
	jet := st.Serie.Lignes[0]
	reste := jet.Reste
	f.Fixer(s.ressourcePerdue(in.Cle), &reste)
	s.deriver(e, f)
	// la ligne de ce jet, pas la dernière : le moteur peut noter après elle la chute du PJ
	detail := ""
	for _, l := range st.Log {
		if strings.Contains(l.T, jet.Calc) {
			detail = l.T
		}
	}
	modifie, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), in.Modifie, "perte", detail, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.salles.recalerFeuille(e.ID, true)
	s.joueurs.fiche(e.ID)
	out := s.vueFeuille(e, *f, modifie, true)
	out["perte"], out["message"] = jet, detail
	repondre(w, 200, out)
}

// ressourcePerdue : la ressource que coûte cette perte (vide : le pack n'a pas cette perte).
func (s *Serveur) ressourcePerdue(cle string) string {
	if p := s.store.Pack().Pack; p != nil && p.Combat != nil {
		for _, x := range p.Combat.Pertes {
			if x.Cle == cle {
				return x.Ressource
			}
		}
	}
	return ""
}
