package serveur

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Repos d'un PJ : le serveur calcule ce qu'il coûte et ce qu'il rend, avec un dé qu'il lance ou celui
// que la table a lancé en vrai.

type demandeRepos struct {
	Cle     string  `json:"cle"`
	De      *int    `json:"de"` // le dé lancé en vrai ; absent : le serveur le lance
	Modifie float64 `json:"modifie"`
}

// reposer : POST /api/feuilles/{id}/repos, par le MJ.
func (s *Serveur) reposer(w http.ResponseWriter, r *http.Request) {
	var in demandeRepos
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if e, f, ok := s.pjAvecFeuille(w, r); ok {
		s.faireRepos(w, r, e, f, in, false)
	}
}

// reposerJoueur : la même route pour le joueur du PJ, quand il peut tenir sa feuille (édition par les
// joueurs ouverte, feuille déverrouillée). pj : le PJ visé et le droit de le jouer.
func (s *Serveur) reposerJoueur(pj func(http.ResponseWriter, *http.Request) (store.Entite, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in demandeRepos
		if err := lireJSON(r, &in); err != nil {
			erreurStore(w, err)
			return
		}
		e, ok := pj(w, r)
		if !ok || refusHorsJeu(w, e) {
			return
		}
		if !s.editionJoueurs() {
			erreur(w, 403, "Les feuilles sont verrouillées par le MJ.")
			return
		}
		f, lue, existe, err := s.feuilleDe(e)
		if err != nil {
			erreurFiche(w, err)
			return
		}
		if !existe {
			erreur(w, 422, "Ce personnage n'a pas encore de feuille.")
			return
		}
		if in.Modifie == 0 {
			in.Modifie = lue // un changement fait entre-temps ne se perd pas
		}
		s.faireRepos(w, r, e, f, in, true)
	}
}

func (s *Serveur) faireRepos(w http.ResponseWriter, r *http.Request, e store.Entite, f *fiches.Feuille, in demandeRepos, joueur bool) {
	fait, err := f.Reposer(in.Cle, in.De, lancerDe, niveauDe(e), s.regles())
	if err != nil {
		if joueur {
			s.erreurJoueur(w, err, s.reposReserve(in.Cle))
		} else {
			erreurFiche(w, err)
		}
		return
	}
	detail := []string{fait.Texte()}
	// un joueur ne met fin qu'aux effets bénéfiques, et ne recharge pas ses objets : c'est au MJ
	finis := s.expirerA(f, "repos:"+fait.Cle, joueur)
	if finis != "" {
		detail = append(detail, finis)
	}
	var liees []int64
	if !joueur {
		var recharges string
		if recharges, liees = s.rechargerA(f, "repos:"+fait.Cle); recharges != "" {
			detail = append(detail, recharges)
		}
	}
	s.deriver(e, f) // les ressources ne dépassent pas leur nouveau maximum
	modifie, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), in.Modifie, "repos", strings.Join(detail, " ; "), auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.chargesPleines(liees, auteurDe(r))
	s.salles.recaler(e.ID, f.Utilisations)
	if !joueur {
		s.salles.recalerFeuille(e.ID, true) // jamais pour un joueur : il n'agit pas sur un combat
	}
	s.joueurs.fiche(e.ID)
	var out map[string]any
	if joueur {
		s.reposVuJoueur(fait)
		out = s.vueFeuilleJoueur(e, s.vuJoueur(e, f), modifie, true)
	} else {
		out = s.vueFeuille(e, *f, modifie, true)
	}
	out["repos"], out["message"] = fait, fait.Texte()
	repondre(w, 200, out)
}

func lancerDe(faces int) int {
	j, _ := combat.Lancer("1d"+strconv.Itoa(faces), 1)
	return j.Total
}

// reposVuJoueur : le détail d'un gain qui lit un champ réservé au MJ ne part pas.
func (s *Serveur) reposVuJoueur(x *fiches.ReposFait) {
	p := s.store.Pack().Pack
	if p == nil { // retiré entre-temps
		for i := range x.Change {
			x.Change[i].Detail = ""
		}
		return
	}
	c := champsCaches(p)
	for _, r := range p.Repos {
		if r.Cle != x.Cle {
			continue
		}
		for i := range x.Change {
			if c.cite(r.Rend[x.Change[i].Cle], r.Cout[x.Change[i].Cle]) {
				x.Change[i].Detail = ""
			}
		}
	}
}

// reposReserve : ce repos coûte ou rend selon une valeur réservée au MJ.
func (s *Serveur) reposReserve(cle string) bool {
	p := s.store.Pack().Pack
	if p == nil {
		return false
	}
	c := champsCaches(p)
	return slices.ContainsFunc(p.Repos, func(r pack.Repos) bool {
		return r.Cle == cle && (c.cite(slices.Collect(maps.Values(r.Cout))...) || c.cite(slices.Collect(maps.Values(r.Rend))...))
	})
}
