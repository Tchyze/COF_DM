package serveur

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Propositions d'utilisation (1.7.0) : le joueur propose, depuis sa page et même feuille verrouillée,
// d'utiliser un objet ou une capacité de son PJ, avec son jet ; le MJ voit la proposition arriver
// en direct (GET /api/feuilles/propositions/direct le prévient, et il relit alors la liste
// GET /api/feuilles/propositions ; sans le direct, il la relit de temps en temps), la valide
// (l'utilisation se fait alors comme par POST …/utiliser, jets corrigés au besoin) ou la refuse.
// Rien ne s'applique sans lui. Le joueur ne reçoit jamais que ce qu'il voit déjà : le rappel vient
// de la description de la capacité, des notes de sa ligne, ou des champs montrables d'un objet du
// monde partagé.

// routesPropositions : celles du MJ. Sur une copie reliée, elles passent par le serveur, où les
// joueurs proposent.
func (s *Serveur) routesPropositions() {
	s.mj = &diffusion{s: s, ecrans: map[*ecran]int64{}}
	s.mux.HandleFunc("GET /api/feuilles/propositions/direct", s.propositionsDirect)
	s.mux.HandleFunc("GET /api/feuilles/propositions", s.parServeurMsg(s.listerPropositions, false, msgPropositionsServeur))
	s.mux.HandleFunc("POST /api/feuilles/{id}/propositions/{n}/valider", s.parServeurMsg(s.validerProposition, true, msgPropositionsServeur))
	s.mux.HandleFunc("POST /api/feuilles/{id}/propositions/{n}/refuser", s.parServeurMsg(s.refuserProposition, true, msgPropositionsServeur))
}

const msgPropositionsServeur = "Les propositions des joueurs sont sur le serveur, qui ne répond pas : elles reviendront avec la connexion."

// routesPropositionsJoueur : celles du joueur, pour le PJ que pj désigne (celui du compte, ou celui
// de la page des joueurs).
func (s *Serveur) routesPropositionsJoueur(m *http.ServeMux, pj func(http.ResponseWriter, *http.Request) (store.Entite, bool)) {
	m.HandleFunc("POST /api/joueur/pj/{id}/utiliser", s.proposerUtilisation(pj))
	m.HandleFunc("POST /api/joueur/pj/{id}/propositions/{n}/retirer", s.retirerProposition(pj))
}

// rappelJoueur : le rappel que le joueur peut lire, jamais un champ réservé au MJ : la description
// de la capacité (celle de « Mes voies »), les notes de sa ligne d'inventaire, ou pour un objet du
// monde partagé avec les joueurs, son résumé et ses effets s'ils sont montrables.
// Les liens [[…]] n'en gardent que leur texte (sansLiens), comme partout chez les joueurs.
func (s *Serveur) rappelJoueur(u utilisable) string {
	if u.fiche == 0 {
		return sansLiens(u.rappel)
	}
	e, err := s.store.Lire(u.fiche)
	if err != nil || !partagee(e) {
		return sansLiens(u.rappel)
	}
	vue := ficheJoueur(e, nil)
	var l []string
	for _, k := range []string{"resume", "effets"} {
		if t, _ := vue.Data[k].(string); strings.TrimSpace(t) != "" {
			l = append(l, strings.TrimSpace(t))
		}
	}
	if len(l) == 0 {
		return sansLiens(u.rappel)
	}
	return sansLiens(strings.Join(l, "\n\n"))
}

// proposerUtilisation : {"source", "jets", "arme", "essai"}. Avec "essai" : ce que le joueur relit
// avant de proposer. Sinon la proposition attend le MJ.
func (s *Serveur) proposerUtilisation(pj func(http.ResponseWriter, *http.Request) (store.Entite, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Source string            `json:"source"`
			Jets   []int             `json:"jets"`
			Arme   *fiches.ArmeVisee `json:"arme"`
			Essai  bool              `json:"essai"`
		}
		if err := lireJSON(r, &in); err != nil {
			erreurStore(w, err)
			return
		}
		e, ok := pj(w, r)
		if !ok || refusHorsJeu(w, e) {
			return
		}
		f, modifie, existe, err := s.feuilleDe(e)
		if err != nil || !existe {
			erreur(w, 404, "Ce personnage n'a pas encore de feuille.")
			return
		}
		l := s.utilisables(f)
		i := slices.IndexFunc(l, func(u utilisable) bool { return u.Source == in.Source })
		if i < 0 {
			erreur(w, 404, "Rien à utiliser sous ce nom sur cette feuille.")
			return
		}
		u := l[i]
		if in.Essai {
			actif, _, _ := s.preparer(r, e, f, u, in.Arme)
			repondre(w, 200, map[string]any{"source": u.Source, "nom": u.Nom, "genre": u.Genre, "rappel": s.rappelJoueur(u),
				"texte": u.Texte, "reste": u.Reste, "epuise": u.Epuise, "des": u.Des, "arme": u.Arme,
				"avertissements": f.Avertissements(u.Effet, actif, true)})
			return
		}
		switch {
		case u.Epuise:
			erreur(w, 422, "« "+u.Nom+" » : plus rien à utiliser ("+u.Reste+").")
			return
		case len(in.Jets) != len(u.Des):
			erreur(w, 422, "Saisissez le résultat de chaque jet : "+strings.Join(u.Des, ", ")+".")
			return
		}
		for _, j := range in.Jets {
			if j < 0 || j > 999 {
				erreur(w, 422, "Un jet va de 0 à 999.")
				return
			}
		}
		var arme *fiches.ArmeVisee
		if u.Arme {
			x := f.TrouverArme(in.Arme)
			if x == nil {
				erreur(w, 422, "Choisissez l'arme que vise cet effet.")
				return
			}
			arme = &fiches.ArmeVisee{Objet: x.Objet, Nom: x.Nom}
		}
		par := "joueur de " + e.Nom
		p, err := f.Proposer(fiches.PropositionUsage{Source: u.Source, Nom: u.Nom, Jets: in.Jets, Arme: arme, Par: par, Le: float64(time.Now().UnixMilli()) / 1000})
		if err != nil {
			erreurFiche(w, err)
			return
		}
		f.Deriver(niveauDe(e), orVide(s.reglesFeuille()))
		modifie, err = s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), modifie, "utilisation proposée", p.Nom+texteJets(p.Jets), par)
		if err != nil {
			erreurStore(w, err)
			return
		}
		s.joueurs.fiche(e.ID)
		s.mj.propositions()
		repondre(w, 200, s.vueFeuilleJoueur(e, s.vuJoueur(e, f), modifie, true))
	}
}

func texteJets(l []int) string {
	if len(l) == 0 {
		return ""
	}
	t := make([]string, len(l))
	for i, x := range l {
		t[i] = strconv.Itoa(x)
	}
	return " (jet : " + strings.Join(t, ", ") + ")"
}

// retirerProposition : le joueur retire sa proposition tant que le MJ ne l'a pas tranchée.
func (s *Serveur) retirerProposition(pj func(http.ResponseWriter, *http.Request) (store.Entite, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if err := lireJSON(r, &in); err != nil {
			erreurStore(w, err)
			return
		}
		e, ok := pj(w, r)
		if !ok {
			return
		}
		f, modifie, existe, err := s.feuilleDe(e)
		if err != nil || !existe {
			erreur(w, 404, "Cette proposition n'attend plus le MJ.")
			return
		}
		n, _ := strconv.Atoi(r.PathValue("n"))
		p, attend := f.EnAttente(n)
		if !attend {
			erreur(w, 404, "Cette proposition n'attend plus le MJ.")
			return
		}
		f.Trancher(n, "", "", 0)
		f.Deriver(niveauDe(e), orVide(s.reglesFeuille()))
		par := "joueur de " + e.Nom
		modifie, err = s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), modifie, "proposition retirée", p.Nom, par)
		if err != nil {
			erreurStore(w, err)
			return
		}
		s.joueurs.fiche(e.ID)
		s.mj.propositions()
		repondre(w, 200, s.vueFeuilleJoueur(e, s.vuJoueur(e, f), modifie, true))
	}
}

// propositionMJ : une proposition telle que le MJ la tranche : ce que le joueur a saisi, le rappel
// (celui du MJ), ce qui va se passer et les conflits avec les effets déjà là.
type propositionMJ struct {
	fiches.PropositionUsage
	Pj       int64              `json:"pj"`
	PjNom    string             `json:"pj_nom"`
	Genre    string             `json:"genre"`
	Rappel   string             `json:"rappel,omitempty"`
	Resume   string             `json:"resume"`
	Reste    string             `json:"reste,omitempty"`
	Epuise   bool               `json:"epuise,omitempty"`
	Des      []string           `json:"des,omitempty"`
	VeutArme bool               `json:"veut_arme,omitempty"`
	Armes    []fiches.ArmeVisee `json:"armes,omitempty"`
	Conflits []fiches.Conflit   `json:"conflits,omitempty"`
	Modes    []string           `json:"modes"`
	// Avertissements : sans rien bloquer, PV ou PM déjà au maximum, effet déjà actif
	Avertissements []string `json:"avertissements,omitempty"`
	Modifie        float64  `json:"modifie"`
	Absente        bool     `json:"absente,omitempty"` // ce qu'il proposait n'est plus sur la feuille
}

// listerPropositions : les propositions qui attendent le MJ, de tous les PJ, les plus anciennes
// d'abord.
func (s *Serveur) listerPropositions(w http.ResponseWriter, r *http.Request) {
	pjs, err := s.store.Lister(store.Filtre{Type: "pj"})
	if err != nil {
		erreurStore(w, err)
		return
	}
	out := []propositionMJ{}
	for _, x := range pjs {
		e, err := s.store.Lire(x.ID)
		if err != nil || e.Archive {
			continue
		}
		f, modifie, existe, err := s.feuilleDe(e)
		if err != nil || !existe {
			continue
		}
		l := s.utilisables(f)
		for _, p := range f.Propositions {
			if p.Statut != "" {
				continue
			}
			v := propositionMJ{PropositionUsage: p, Pj: e.ID, PjNom: e.Nom, Modes: fiches.ModesCumul, Modifie: modifie}
			for _, a := range f.Attaques {
				v.Armes = append(v.Armes, fiches.ArmeVisee{Objet: a.Objet, Nom: a.Nom})
			}
			i := slices.IndexFunc(l, func(u utilisable) bool { return u.Source == p.Source })
			if i < 0 {
				v.Absente = true
				out = append(out, v)
				continue
			}
			u := l[i]
			v.Genre, v.Rappel, v.Resume, v.Reste, v.Epuise, v.Des, v.VeutArme = u.Genre, s.rappelDe(u), u.Texte, u.Reste, u.Epuise, u.Des, u.Arme
			var actif *fiches.EffetActif
			actif, v.Conflits, _ = s.preparer(r, e, f, u, p.Arme)
			v.Avertissements = f.Avertissements(u.Effet, actif, false)
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b propositionMJ) int {
		switch {
		case a.Le < b.Le:
			return -1
		case a.Le > b.Le:
			return 1
		}
		return 0
	})
	repondre(w, 200, map[string]any{"propositions": out})
}

// propositionVisee : le PJ, sa feuille et la proposition n qui attend encore le MJ. La date de la
// feuille (modifie, sinon celle lue ici) garde l'écriture d'un changement fait entre-temps ; source,
// si l'écran la donne, doit être celle qu'il a montrée (409 sinon).
func (s *Serveur) propositionVisee(w http.ResponseWriter, r *http.Request, modifie float64, source string) (store.Entite, *fiches.Feuille, fiches.PropositionUsage, float64, bool) {
	var p fiches.PropositionUsage
	e, ok := s.pjDe(w, r)
	if !ok {
		return e, nil, p, 0, false
	}
	f, lue, existe, err := s.feuilleDe(e)
	if err != nil || !existe {
		erreur(w, 404, "Cette proposition n'attend plus le MJ.")
		return e, nil, p, 0, false
	}
	n, _ := strconv.Atoi(r.PathValue("n"))
	p, attend := f.EnAttente(n)
	if !attend {
		erreur(w, 404, "Cette proposition n'attend plus le MJ.")
		return e, nil, p, 0, false
	}
	if source != "" && source != p.Source {
		erreur(w, 409, "La proposition a changé entre-temps : relisez-la.")
		return e, nil, p, 0, false
	}
	if modifie == 0 {
		modifie = lue
	}
	return e, f, p, modifie, true
}

// validerProposition : {"source"?, "jets"?, "arme"?, "cumul"?, "modifie"?} : le MJ valide ;
// l'utilisation se fait avec les jets du joueur, ou ceux qu'il a corrigés.
func (s *Serveur) validerProposition(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source  string            `json:"source"`
		Jets    []int             `json:"jets"`
		Arme    *fiches.ArmeVisee `json:"arme"`
		Cumul   string            `json:"cumul"`
		Modifie float64           `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	e, f, p, modifie, ok := s.propositionVisee(w, r, in.Modifie, in.Source)
	if !ok || refusHorsJeu(w, e) {
		return
	}
	d := demandeUtiliser{Source: p.Source, Jets: p.Jets, Arme: p.Arme, Cumul: in.Cumul, Modifie: modifie}
	if in.Jets != nil {
		d.Jets = in.Jets
	}
	if in.Arme != nil {
		d.Arme = in.Arme
	}
	s.faireUtiliser(w, r, e, f, d, func(f *fiches.Feuille, u fiches.Usage) string {
		f.Trancher(p.ID, "validee", u.Texte, u.ID)
		return " (proposée par le " + p.Par + ")"
	})
	s.mj.propositions() // les autres écrans du MJ la retirent
}

// refuserProposition : {"source"?, "motif"?, "modifie"?} : le MJ refuse ; rien ne se fait, le
// joueur le voit.
func (s *Serveur) refuserProposition(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source  string  `json:"source"`
		Motif   string  `json:"motif"`
		Modifie float64 `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if len([]rune(in.Motif)) > 200 {
		erreur(w, 422, "Motif : 200 caractères au plus.")
		return
	}
	e, f, p, modifie, ok := s.propositionVisee(w, r, in.Modifie, in.Source)
	if !ok {
		return
	}
	f.Trancher(p.ID, "refusee", strings.TrimSpace(in.Motif), 0)
	f.Deriver(niveauDe(e), orVide(s.reglesFeuille()))
	detail := p.Nom + " (proposée par le " + p.Par + ")"
	if m := strings.TrimSpace(in.Motif); m != "" {
		detail += " : " + m
	}
	modifie, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), modifie, "utilisation refusée", detail, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.joueurs.fiche(e.ID)
	s.mj.propositions()
	s.repondreFeuille(w, e, *f, modifie, true)
}

// propositions : les écrans du MJ relisent la liste des propositions.
func (d *diffusion) propositions() { d.envoyer(map[string]any{"type": "propositions"}) }

// propositionsDirect : les écrans du MJ (et de l'auditeur) sont prévenus de toute proposition qui
// arrive, est retirée ou tranchée ; ils relisent alors la liste. Rien d'autre n'y passe, ni nom ni
// chiffre. Sur une copie reliée, les joueurs proposent sur le serveur : « relie » dit à l'écran de
// relire la liste de temps en temps.
func (s *Serveur) propositionsDirect(w http.ResponseWriter, r *http.Request) {
	droits := s.droitsDuSuivi(r)
	conn, err := versWebSocket.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer s.surveiller(conn, r, droits)()
	e := &ecran{conn: conn, envoi: make(chan []byte, 16)}
	go e.ecrire()
	debut, _ := json.Marshal(map[string]any{"type": "etat", "relie": s.estRelie()})
	s.mj.mu.Lock()
	s.mj.ecrans[e] = sansRestriction
	e.envoyer(debut)
	s.mj.mu.Unlock()
	defer func() {
		s.mj.mu.Lock()
		delete(s.mj.ecrans, e)
		s.mj.mu.Unlock()
		close(e.envoi)
	}()
	conn.SetReadLimit(4096)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if strings.Contains(string(data), `"ping"`) {
			s.mj.mu.Lock()
			e.envoyer([]byte(`{"type":"pong"}`))
			s.mj.mu.Unlock()
		}
	}
}
