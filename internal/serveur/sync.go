package serveur

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/store"
	"github.com/Tchyze/cof_dm/internal/synchro"
)

// Synchronisation hors ligne, côté serveur (voir internal/store/protocole.go). Réservée au mode
// serveur, et aux comptes qui écrivent dans l'univers (MJ, administrateur) : ces routes ne sont ni en
// lecture pour l'auditeur, ni dans la liste blanche du joueur.

// tailleMaxEchange : un échange porte les changements faits hors ligne, sans les images.
const tailleMaxEchange = 64 << 20

func (s *Serveur) routesSync(m *http.ServeMux) {
	m.HandleFunc("POST /api/sync/copie", s.syncCopie)
	m.HandleFunc("POST /api/sync", s.syncEchanger)
	m.HandleFunc("PUT /api/sync/images/{fichier}", s.syncImage)
	m.HandleFunc("GET /api/sync/copies", s.syncCopies)
	m.HandleFunc("GET /api/conflits", s.conflits)
	m.HandleFunc("POST /api/conflits/{id}", s.resoudreConflit)
}

func syncPermise(w http.ResponseWriter, r *http.Request) bool {
	if !modeServeur(r) {
		erreur(w, 404, "La synchronisation se fait avec un serveur COF DM.")
		return false
	}
	return true
}

// syncCopie : {"nom": "Portable de Marion"} inscrit une copie et renvoie le fichier de l'univers
// tel qu'elle le gardera (en-têtes X-COF-Replique : son numéro, X-COF-Univers : l'univers).
func (s *Serveur) syncCopie(w http.ResponseWriter, r *http.Request) {
	if !syncPermise(w, r) {
		return
	}
	var in struct {
		Nom string `json:"nom"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	v := synchro.DeLaRequete(r)
	if synchro.Comparer(v, synchro.Ici()) == synchro.ServeurRecent {
		erreur(w, http.StatusUpgradeRequired, msgBureauEnRetard(v))
		return
	}
	dir, err := os.MkdirTemp("", "cofdm-copie-")
	if err != nil {
		erreurStore(w, err)
		return
	}
	defer os.RemoveAll(dir)
	fichier := filepath.Join(dir, "copie"+store.Extension)
	c, _ := compteDe(r)
	libere, ok := s.placeLourde(w) // le temps d'écrire la copie, pas de l'envoyer
	if !ok {
		return
	}
	n, err := s.store.Inscrire(in.Nom, c.Nom, fichier)
	libere()
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.store.CopieConnue(n, r.Header.Get(synchro.EnteteVersion), v.Protocole, v.Modele)
	f, err := os.Open(fichier)
	if err != nil {
		erreurStore(w, err)
		return
	}
	defer f.Close()
	s.store.Noter("synchronisation", "copie « "+in.Nom+" » inscrite (n°"+strconv.FormatInt(n, 10)+")", auteurDe(r))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-COF-Replique", strconv.FormatInt(n, 10))
	w.Header().Set("X-COF-Univers", s.store.ID())
	_, _ = f.WriteTo(w)
}

// syncEchanger : {"replique", "curseur", "changements"} → store.Reponse.
func (s *Serveur) syncEchanger(w http.ResponseWriter, r *http.Request) {
	if !syncPermise(w, r) {
		return
	}
	corps, err := lireCorps(r, tailleMaxEchange)
	if err != nil {
		erreurStore(w, err)
		return
	}
	var in struct {
		Replique    int64              `json:"replique"`
		Curseur     int64              `json:"curseur"`
		Changements []store.Changement `json:"changements"`
	}
	if err := json.Unmarshal(corps, &in); err != nil {
		erreur(w, 422, "Échange illisible.")
		return
	}
	// l'échange d'une bibliothèque la relit en entier : lui seul prend une place lourde, une fois le
	// corps reçu ; le suivi ordinaire (et avec lui le combat en direct) n'attend jamais
	if s.store.ToucheBibliotheque(in.Changements) {
		libere, ok := s.placeLourde(w)
		if !ok {
			return
		}
		defer libere()
	}
	v := synchro.DeLaRequete(r)
	if in.Replique <= 0 || !s.store.CopieConnue(in.Replique, r.Header.Get(synchro.EnteteVersion), v.Protocole, v.Modele) {
		erreur(w, 409, "Cette copie n'est pas inscrite auprès de ce serveur : reliez-la de nouveau.")
		return
	}
	// un bureau d'un autre modèle : plus ancien, il ne saurait pas lire ce qu'il recevrait ; plus
	// récent, il ne fait que recevoir (ses changements attendent la mise à jour de ce serveur)
	switch synchro.Comparer(v, synchro.Ici()) {
	case synchro.ServeurRecent:
		erreur(w, http.StatusUpgradeRequired, msgBureauEnRetard(v))
		return
	case synchro.BureauRecent:
		if len(in.Changements) > 0 {
			erreur(w, 409, "Ce serveur (version "+synchro.Ici().Affichee()+") est plus ancien que cette application : ses changements attendent la mise à jour du serveur.")
			return
		}
	}
	edition := s.editionJoueurs()
	rep, err := s.store.Recevoir(in.Curseur, in.Changements)
	if err != nil {
		erreurStore(w, err)
		return
	}
	if slices.ContainsFunc(in.Changements, func(c store.Changement) bool { return c.Objet == store.ObjReglage && c.Cle == store.MetaPack }) {
		s.salles.packChange()
	}
	s.recalerRecues(in.Changements)
	if e := s.editionJoueurs(); e != edition { // réglée sur un bureau relié : les pages des joueurs suivent
		s.joueurs.envoyer(map[string]any{"type": "edition", "active": e})
	}
	repondre(w, 200, rep)
}

// recalerRecues : le MJ a changé, depuis son bureau relié, les ressources, les effets ou les utilisations
// d'une feuille (perte, repos, objet utilisé) ; un combat en cours ici les adopte, comme s'il l'avait
// fait sur place, faute de quoi son prochain report les déferait.
func (s *Serveur) recalerRecues(chs []store.Changement) {
	vus, saisies := map[int64]bool{}, map[int64]bool{}
	defer func() { // les caractéristiques que ces combats attendaient peut-être
		for pj := range saisies {
			s.salles.completerFeuille(pj)
		}
	}()
	for _, c := range chs {
		pj, err := strconv.ParseInt(c.Cle, 10, 64)
		cle, _, _ := strings.Cut(strings.TrimPrefix(c.Champ, "data."), ".")
		if c.Objet == store.ObjFeuille && err == nil && cle == "carac" {
			saisies[pj] = true
		}
		if c.Objet != store.ObjFeuille || err != nil || vus[pj] || !slices.Contains([]string{"ressources", "effets_actifs", "utilisations"}, cle) {
			continue
		}
		vus[pj] = true
		e, err := s.store.Lire(pj)
		if err != nil {
			continue
		}
		if f, _, existe, err := s.feuilleDe(e); err == nil && existe {
			s.salles.recaler(pj, f.Utilisations)
			s.salles.recalerFeuille(pj, true)
		}
	}
}

// msgBureauEnRetard : la réponse du serveur à un bureau plus ancien que lui (un bureau d'avant les
// numéros l'affiche tel quel).
func msgBureauEnRetard(v synchro.Versions) string {
	bureau := "Cette application"
	if v.Version != "" {
		bureau = "Cette application (" + v.Affichee() + ")"
	}
	return bureau + " est plus ancienne que le serveur (" + synchro.Ici().Affichee() +
		") : mettez-la à jour (Paramètres → Mises à jour) pour reprendre la synchronisation. Vos changements attendent sur cet ordinateur."
}

// syncImage : le contenu d'une image que le serveur attend (corps brut).
func (s *Serveur) syncImage(w http.ResponseWriter, r *http.Request) {
	if !syncPermise(w, r) {
		return
	}
	f := r.PathValue("fichier")
	if !store.NomMediaValide(f) {
		erreur(w, 404, "Image inconnue.")
		return
	}
	data, err := lireCorps(r, tailleMaxImage)
	if err != nil {
		erreur(w, 413, "Image trop lourde (20 Mo au plus).")
		return
	}
	if ext, ok := extensions[http.DetectContentType(data)]; !ok || filepath.Ext(f) != ext {
		erreur(w, 415, "Le contenu ne correspond pas au format de l'image.")
		return
	}
	if s.quotaAtteint(w, int64(len(data))) {
		return
	}
	if err := s.store.ContenuAttendu(f, data); err != nil {
		if errors.Is(err, store.ErrIntrouvable) {
			erreur(w, 404, "Image inconnue.")
			return
		}
		erreurStore(w, err)
		return
	}
	w.WriteHeader(204)
}

// syncCopies : les copies inscrites de l'univers.
func (s *Serveur) syncCopies(w http.ResponseWriter, r *http.Request) {
	if !syncPermise(w, r) {
		return
	}
	l := s.store.Copies()
	if l == nil {
		l = []store.CopieInscrite{}
	}
	repondre(w, 200, map[string]any{"copies": l})
}

// conflits : la liste « Conflits » d'une copie synchronisée (vide ailleurs).
func (s *Serveur) conflits(w http.ResponseWriter, r *http.Request) {
	l, err := s.store.Conflits()
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, map[string]any{"conflits": l})
}

// resoudreConflit : {"garder": "local" | "serveur"}.
func (s *Serveur) resoudreConflit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		erreur(w, 404, "Conflit introuvable.")
		return
	}
	var in struct {
		Garder string `json:"garder"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if in.Garder != "local" && in.Garder != "serveur" {
		erreur(w, 422, "Choisissez « local » ou « serveur ».")
		return
	}
	if err := s.store.ResoudreConflit(id, in.Garder == "local", auteurDe(r)); err != nil {
		erreurStore(w, err)
		return
	}
	s.conflits(w, r)
}
