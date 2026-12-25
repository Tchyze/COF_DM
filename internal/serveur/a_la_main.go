package serveur

import (
	"net/http"

	"github.com/Tchyze/cof_dm/internal/pack"
)

// regleALaMain : une règle que l'application n'applique pas, et le fichier du jeu qui la porte.
type regleALaMain struct {
	Fichier pack.Porteur `json:"fichier"`
	pack.ALaMain
}

// aLaMainLire : pour l'écran des règles et le panneau du combat ; MJ et auditeur, jamais un joueur.
func (s *Serveur) aLaMainLire(w http.ResponseWriter, r *http.Request) {
	out := []regleALaMain{}
	if p := s.store.Pack().Pack; p != nil {
		for _, f := range p.Porteurs() {
			for _, x := range f.ALaMain {
				out = append(out, regleALaMain{f, x})
			}
		}
	}
	repondre(w, 200, map[string]any{"regles": out})
}

// aLaMainRetirer : ?sorte=regles|bestiaire|extra&extra=&titre=
func (s *Serveur) aLaMainRetirer(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	err := s.store.ChangerPack(func(p *pack.Pack) *pack.Pack {
		return p.RetirerALaMain(q.Get("sorte"), q.Get("extra"), q.Get("titre"))
	}, "règle à jouer à la main « "+q.Get("titre")+" » retirée", auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"ok": true})
}
