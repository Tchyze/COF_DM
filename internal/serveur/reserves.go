package serveur

import (
	"encoding/json"
	"log"
	"net/http"
)

// Réserves communes de la table (combat.reserves du pack) : une valeur par univers. Le MJ les règle ; les
// effets d'un jet les changent ; les joueurs ne voient que les visibles.

type vueReserve struct {
	Cle     string `json:"cle"`
	Nom     string `json:"nom"`
	Max     int    `json:"max"`
	Visible bool   `json:"visible"`
	Valeur  int    `json:"valeur"`
}

// lesReserves : celles du pack, avec leur valeur ; joueurs : les visibles seules.
func (s *Serveur) lesReserves(joueurs bool) []vueReserve {
	out := []vueReserve{}
	p := s.store.Pack().Pack
	if p == nil || p.Combat == nil || len(p.Combat.Reserves) == 0 {
		return out
	}
	m := s.store.Reserves()
	for _, r := range p.Combat.Reserves {
		if r.Visible || !joueurs {
			out = append(out, vueReserve{r.Cle, r.Nom, r.Max, r.Visible, min(r.Max, m[r.Cle])})
		}
	}
	return out
}

// Une réserve se garde dans l'univers : sans le serveur, rien ne change ici, ou elle compterait deux fois.
const msgReservesServeur = "Les réserves sont sur le serveur, qui ne répond pas : réessayez une fois la connexion revenue."

func (s *Serveur) routesReserves() {
	s.mux.HandleFunc("GET /api/reserves", s.desDirect(func(w http.ResponseWriter, r *http.Request) {
		repondre(w, 200, map[string]any{"reserves": s.lesReserves(false)})
	}))
	s.mux.HandleFunc("POST /api/reserves", s.parServeurMsg(s.reglerReserves, false, msgReservesServeur))
}

// reglerReserves : {"cle", "ecart"}, {"cle", "valeur"}, ou {"zero": true} pour toutes.
func (s *Serveur) reglerReserves(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cle    string `json:"cle"`
		Ecart  int    `json:"ecart"`
		Valeur *int   `json:"valeur"`
		Zero   bool   `json:"zero"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	var err error
	switch {
	case in.Zero:
		err = s.store.ViderReserves(auteurDe(r))
	case in.Valeur != nil:
		err = s.store.FixerReserve(in.Cle, *in.Valeur, auteurDe(r))
	case in.Ecart < -1000 || in.Ecart > 1000:
		erreur(w, 422, "Un écart de -1000 à 1000.")
		return
	default:
		err = s.store.AjouterReserve(in.Cle, in.Ecart, auteurDe(r))
	}
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.reservesChangees()
	repondre(w, 200, map[string]any{"reserves": s.lesReserves(false)})
}

// changerReserves applique ces écarts et le dit aux écrans ; rend ce qui a vraiment changé.
func (s *Serveur) changerReserves(ecarts map[string]int, detail, auteur string) map[string]int {
	if len(ecarts) == 0 {
		return nil
	}
	reel, err := s.store.ChangerReserves(ecarts, detail, auteur)
	if err != nil {
		log.Printf("réserves de la table : %v", err)
		return nil
	}
	if len(reel) > 0 {
		go s.reservesChangees() // hors du verrou de la salle qui les change
	}
	return reel
}

// reservesChangees : les écrans du combat reçoivent toutes les réserves, les joueurs les visibles.
func (s *Serveur) reservesChangees() {
	b, _ := json.Marshal(map[string]any{"type": "reserves", "reserves": s.lesReserves(false)})
	s.salles.mu.Lock()
	var l []*salle
	for _, sa := range s.salles.ouvertes {
		l = append(l, sa)
	}
	s.salles.mu.Unlock()
	for _, sa := range l {
		sa.mu.Lock()
		sa.diffuser(b)
		sa.mu.Unlock()
	}
	s.joueurs.envoyer(map[string]any{"type": "reserves", "reserves": s.lesReserves(true)})
}
