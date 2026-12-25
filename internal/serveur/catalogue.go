package serveur

import (
	"errors"
	"net/http"

	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Le catalogue d'équipement du jeu, règles et extras ensemble. Une ligne d'inventaire en prend une copie, sur
// l'écran : rien ne relie ensuite la feuille au catalogue.

// objetPropose : un objet, et d'où il vient (Extra : clé, vide pour les règles ; Source : son nom).
type objetPropose struct {
	pack.ObjetCatalogue
	Ident  string `json:"ident"`
	Extra  string `json:"extra,omitempty"`
	Source string `json:"source,omitempty"`
}

func (s *Serveur) equipementLire(w http.ResponseWriter, r *http.Request) {
	out := []objetPropose{}
	if p := s.store.Pack().Pack; p != nil {
		for _, o := range p.Equipement {
			out = append(out, objetPropose{ObjetCatalogue: o, Ident: o.Ident()})
		}
		for _, x := range p.Extras {
			for _, o := range x.Equipement {
				out = append(out, objetPropose{o, o.Ident(), x.Cle, x.Nom})
			}
		}
	}
	repondre(w, 200, map[string]any{"objets": out})
}

// equipementRetirer : ?extra=<clé>&ident=<ident>.
func (s *Serveur) equipementRetirer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	err := s.store.RetirerObjet(q.Get("extra"), q.Get("ident"), auteurDe(r))
	if errors.Is(err, store.ErrIntrouvable) {
		erreur(w, 404, "Cet objet n'est plus dans le catalogue.")
		return
	}
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"ok": true})
}
