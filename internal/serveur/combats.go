package serveur

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Combats (repris de tracker_COF) : ils vivent dans l'univers, en cours ou terminés. Le serveur est
// la seule source de vérité : une action arrive par POST /api/combats/{id}/actions, le moteur
// l'applique avec les règles de l'univers, l'état est enregistré puis diffusé aux écrans ouverts
// sur le combat (GET /api/combats/{id}/direct, un WebSocket qui ne fait que recevoir). Les PV et
// les points de chance des PJ sont reportés sur leur feuille de personnage à chaque action.

const collCombats = "combats"

func (s *Serveur) routesCombats() {
	s.salles = &salles{s: s, ouvertes: map[int64]*salle{}, distants: map[int64]bool{}, suivis: map[*ecran]bool{}}
	m := s.mux
	m.HandleFunc("GET /api/combats", s.combatsListerDirect)
	m.HandleFunc("POST /api/combats", s.combatCreerDirect)
	m.HandleFunc("GET /api/combats/{id}", s.direct(s.combatLire))
	m.HandleFunc("PATCH /api/combats/{id}", s.direct(s.combatModifier))
	m.HandleFunc("DELETE /api/combats/{id}", s.direct(s.combatSupprimer))
	m.HandleFunc("POST /api/combats/{id}/actions", s.direct(s.combatAgir))
	m.HandleFunc("GET /api/combats/{id}/direct", s.combatSuivreDirect)
}

// Fermer coupe les écrans qui suivent un combat : l'univers va être fermé.
func (s *Serveur) Fermer() {
	if s.salles != nil {
		s.salles.fermer()
	}
	if s.joueurs != nil {
		s.joueurs.fermer()
	}
	if s.mj != nil {
		s.mj.fermer()
	}
}

// ---------------------------------------------------------------- combats ouverts

// salles garde en mémoire les combats suivis ou joués, pour les annulations et la diffusion.
type salles struct {
	s        *Serveur
	mu       sync.Mutex
	ouvertes map[int64]*salle
	distants map[int64]bool  // combats en cours sur le serveur, vus d'une copie reliée (direct.go)
	suivis   map[*ecran]bool // écrans qui suivent ici un combat du serveur
}

type salle struct {
	mu     sync.Mutex
	etat   *combat.Etat
	hist   [][]byte
	ecarts []map[int64]ecartEffets // par instantané de hist : ce que l'action a changé aux effets des feuilles
	// reserves : par instantané, ce que l'action a changé aux réserves de la table
	reserves []map[string]int
	ecrans   map[*ecran]bool
	regles   *combat.Regles   // celles que le combat a suivies en dernier (suivrePack)
	reporte  map[int64]string // dernières valeurs (PV, PC, PM, utilisations) reportées sur les feuilles des PJ
}

// ecran : un appareil qui suit le combat.
type ecran struct {
	conn  *websocket.Conn
	envoi chan []byte
}

const histMax = 100

func (h *salles) lire(id int64) (*combat.Etat, error) {
	d, err := h.s.store.LireDoc(collCombats, id)
	if err != nil {
		return nil, err
	}
	var st combat.Etat
	if err := json.Unmarshal(d.Data, &st); err != nil {
		return nil, err
	}
	st.Normaliser()
	return &st, nil
}

func (h *salles) salle(id int64) (*salle, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if sa, ok := h.ouvertes[id]; ok {
		return sa, nil
	}
	st, err := h.lire(id)
	if err != nil {
		return nil, err
	}
	sa := &salle{etat: st, ecrans: map[*ecran]bool{}, reporte: map[int64]string{}}
	h.ouvertes[id] = sa
	return sa, nil
}

func (e *ecran) envoyer(msg []byte) {
	select {
	case e.envoi <- msg:
	default: // écran trop lent : on le déconnecte, il se reconnectera
		_ = e.conn.Close()
	}
}

func (sa *salle) message(id int64) []byte {
	b, _ := json.Marshal(map[string]any{"type": "etat", "id": id, "etat": sa.etat, "annulable": len(sa.hist)})
	return b
}

func (sa *salle) diffuser(msg []byte) {
	for e := range sa.ecrans {
		e.envoyer(msg)
	}
}

// oublier retire un combat supprimé et prévient ses écrans.
func (h *salles) oublier(id int64) {
	h.mu.Lock()
	sa, ok := h.ouvertes[id]
	delete(h.ouvertes, id)
	h.mu.Unlock()
	if !ok {
		return
	}
	sa.mu.Lock()
	defer sa.mu.Unlock()
	sa.diffuser([]byte(`{"type":"supprime"}`))
}

func (h *salles) fermer() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, sa := range h.ouvertes {
		sa.mu.Lock()
		for e := range sa.ecrans {
			_ = e.conn.Close()
		}
		sa.mu.Unlock()
		delete(h.ouvertes, id)
	}
	for e := range h.suivis {
		_ = e.conn.Close()
	}
}

func (h *salles) restaurer(instantane []byte) *combat.Etat {
	var st combat.Etat
	_ = json.Unmarshal(instantane, &st)
	st.Regler(h.s.reglesCombat())
	st.Normaliser()
	return &st
}

// agir applique une action à un combat, l'enregistre et le diffuse. « annuler » revient à l'état
// d'avant la dernière action.
func (h *salles) agir(id int64, a combat.Action, auteur string) (sa *salle, err error) {
	if sa, err = h.salle(id); err != nil {
		return nil, err
	}
	sa.mu.Lock()
	defer sa.mu.Unlock()
	h.suivrePack(sa, id)
	avant, _ := json.Marshal(sa.etat)
	var fini *combat.Combattant
	// ecarts : ce que l'action change aux effets des feuilles, que « Annuler » défera
	ecarts, empiler := map[int64]ecartEffets{}, false
	// une erreur imprévue du moteur ne doit pas laisser un état à moitié modifié
	defer func() {
		if e := recover(); e != nil {
			log.Printf("panique sur l'action %q du combat %d : %v\n%s", a.Type, id, e, debug.Stack())
			sa.etat = h.restaurer(avant)
			err = errors.New("erreur interne")
		}
	}()
	if a.Type == "annuler" {
		if len(sa.hist) == 0 {
			return nil, combat.ErrAction("Rien à annuler.")
		}
		instantane, ecarts, reserves := sa.depiler()
		sa.etat = h.restaurer(instantane)
		h.s.feuillesAnnuler(sa.etat, ecarts, sa.reporte, auteur)
		rendre := map[string]int{}
		for k, n := range reserves {
			rendre[k] = -n
		}
		h.s.changerReserves(rendre, "annulation en combat", auteur)
	} else if c := sa.etat.Cbts[a.ID]; (a.Type == "effet" || a.Type == "arreter_effet") && c != nil && c.PorteParFeuille() {
		// sur un PJ, l'effet se pose ou s'arrête sur sa feuille ; le combat suit
		if err := h.s.effetSurFeuille(sa.etat, c, a, auteur, ecarts, sa.reporte); err != nil {
			sa.etat = h.restaurer(avant)
			return nil, err
		}
		empiler = true
	} else {
		if err := h.s.preparerAction(&a); err != nil {
			return nil, err
		}
		sa.etat.SaisirDes(!h.s.store.Active("des")) // dés virtuels coupés : les jets des effets récurrents se saisissent
		if c := sa.etat.Courant(); a.Type == "suivant" && c != nil {
			copie := *c
			fini = &copie // son tour s'achève : la feuille d'un PJ décompte ses effets en rounds
		}
		if err := sa.etat.Appliquer(a); err != nil {
			sa.etat = h.restaurer(avant)
			return nil, err
		}
		empiler = true
	}
	h.s.reporterSurFeuilles(sa.etat, sa.reporte)
	if empiler {
		h.s.feuillesApres(sa.etat, a, fini, sa.reporte, auteur, ecarts)
		sa.empiler(avant, ecarts, h.s.changerReserves(sa.etat.Reserves(), "combat « "+sa.etat.Nom+" »", auteur))
	}
	data, _ := json.Marshal(sa.etat)
	if _, err := h.s.store.MajDoc(collCombats, id, data, sa.etat.Nom, ""); err != nil {
		log.Printf("enregistrement du combat %d : %v", id, err)
		return nil, err
	}
	switch a.Type {
	case "terminer":
		h.s.store.Noter("combat", fmt.Sprintf("combat « %s » terminé", sa.etat.Nom), auteur)
	case "rouvrir":
		h.s.store.Noter("combat", fmt.Sprintf("combat « %s » rouvert", sa.etat.Nom), auteur)
	}
	sa.diffuser(sa.message(id))
	go h.s.joueurs.combat() // après libération du verrou de la salle
	if a.Type == "terminer" || a.Type == "rouvrir" || a.Type == "annuler" {
		go h.s.joueurs.envoyer(map[string]any{"type": "hauts_faits"})
	}
	return sa, nil
}

// reporterSurFeuilles recopie les ressources que le combat suit et les utilisations
// des capacités (hors « par combat ») des PJ du combat sur leur feuille de personnage (annulation
// comprise). deja : dernières valeurs écrites, pour ne réécrire que les feuilles qui changent.
func (s *Serveur) reporterSurFeuilles(st *combat.Etat, deja map[int64]string) {
	for _, c := range st.Cbts {
		if c.Ref == nil || c.Ref.Kind != "pj" || c.Ref.ID == 0 {
			continue
		}
		usages := map[string]fiches.Utilisation{}
		for _, a := range c.Actives {
			if a.Fois > 0 && a.Par != "combat" {
				usages[a.Cle] = fiches.Utilisation{Par: a.Par, N: a.Deja + c.Usages[a.Cle]} // N = 0 : rendue par « Annuler »
			}
		}
		u, _ := json.Marshal(usages)
		// la vie, et chaque ressource qu'il a (sans maximum, sa feuille reste telle quelle)
		tenues := map[string]int{}
		vie := st.Vie
		if vie != "" {
			tenues[vie] = c.Pv
		}
		for k, x := range c.Ressources {
			if x.Max > 0 {
				tenues[k] = x.Actuel
			}
		}
		t, _ := json.Marshal(tenues)
		valeurs := fmt.Sprintf("%s %s", t, u)
		if v, ok := deja[c.Ref.ID]; ok && v == valeurs {
			continue
		}
		raw, _, err := s.store.LireFeuille(c.Ref.ID)
		if err != nil {
			continue
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		deja[c.Ref.ID] = valeurs
		ressources, _ := m["ressources"].(map[string]any)
		if ressources == nil {
			ressources = map[string]any{}
		}
		changeRessources := false
		rg := s.regles()
		for k, n := range tenues {
			if !rg.Chiffree() || !rg.RessourceConnue(k) {
				continue // sans feuille chiffrée, rien ne s'y écrit ; ou le pack a changé en plein combat
			}
			x, _ := ressources[k].(map[string]any)
			if x == nil && (c.Inconnue("ressource."+k+".max") || rg.MaxSaisi(k)) {
				continue // elle reste à saisir : une valeur donnée au combat seul ne dit pas son maximum
			}
			if a, ok := x["actuel"].(float64); ok && int(a) == n || x == nil && k != vie && n == 0 {
				continue
			}
			if x == nil {
				x = map[string]any{}
				ressources[k] = x
			}
			x["actuel"], changeRessources = n, true
		}
		ancien, _ := m["utilisations"].(map[string]any)
		if ancien == nil {
			ancien = map[string]any{}
		}
		changeUsages := false
		for k, x := range usages {
			a, _ := ancien[k].(map[string]any)
			switch {
			case x.N == 0 && a != nil:
				delete(ancien, k)
				changeUsages = true
			case x.N > 0 && (a == nil || a["n"] != float64(x.N) || a["par"] != x.Par):
				ancien[k], changeUsages = map[string]any{"par": x.Par, "n": x.N}, true
			}
		}
		if !changeRessources && !changeUsages {
			continue // la feuille est déjà à jour
		}
		m["ressources"] = ressources
		if len(ancien) > 0 {
			m["utilisations"] = ancien
		} else {
			delete(m, "utilisations")
		}
		data, _ := json.Marshal(m)
		if _, err := s.store.EcrireFeuille(c.Ref.ID, data, 0, ""); err != nil {
			log.Printf("report des PV sur la feuille n°%d : %v", c.Ref.ID, err)
			continue
		}
		s.joueurs.fiche(c.Ref.ID)
	}
}

// recaler : la feuille du PJ pj vient de changer hors du combat (nouveau jour, repos, remise à
// zéro) ; les combats en cours où il se bat adoptent ses utilisations, historique des annulations
// compris, pour que leur prochain report ne les défasse pas.
func (h *salles) recaler(pj int64, utils map[string]fiches.Utilisation) {
	docs, err := h.s.store.ListerDocs(collCombats)
	if err != nil {
		return
	}
	for _, d := range docs {
		var st combat.Etat
		if json.Unmarshal(d.Data, &st) != nil || st.Termine || !recalerEtat(&st, pj, utils) {
			continue
		}
		sa, err := h.salle(d.ID)
		if err != nil {
			continue
		}
		sa.mu.Lock()
		if recalerEtat(sa.etat, pj, utils) {
			for i, avant := range sa.hist {
				if ancien := h.restaurer(avant); recalerEtat(ancien, pj, utils) {
					sa.hist[i], _ = json.Marshal(ancien)
				}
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

// recalerEtat aligne les utilisations (hors « par combat ») du PJ pj dans st sur celles de sa
// feuille : celles du combat restent comptées tant que la feuille en a autant. Vrai si st change.
func recalerEtat(st *combat.Etat, pj int64, utils map[string]fiches.Utilisation) bool {
	change := false
	for _, c := range st.Cbts {
		if c.Ref == nil || c.Ref.Kind != "pj" || c.Ref.ID != pj {
			continue
		}
		for i := range c.Actives {
			a := &c.Actives[i]
			if a.Fois <= 0 || a.Par == "combat" {
				continue
			}
			n, u := utils[a.Cle].N, c.Usages[a.Cle]
			if a.Deja+u == n {
				continue
			}
			if n >= u {
				a.Deja = n - u
			} else {
				a.Deja = 0
				if c.Usages == nil {
					c.Usages = map[string]int{}
				}
				c.Usages[a.Cle] = n
			}
			change = true
		}
	}
	return change
}

// ---------------------------------------------------------------- fiches de combat

// ficheDeMonstre : une créature telle que le combat la reprend, avec les jauges que suivent ces règles.
func ficheDeMonstre(rg *combat.Regles, id int64, m *fiches.Monstre) combat.FicheCombat {
	var jauges map[string]combat.Compteur
	for _, k := range rg.Ressources() {
		if j, ok := m.Ressources[k]; ok {
			if jauges == nil {
				jauges = map[string]combat.Compteur{}
			}
			jauges[k] = combat.Compteur{Actuel: j.Actuel, Max: j.Max}
		}
	}
	return combat.FicheCombat{Ressources: jauges, ID: id, Nom: m.Nom, Pv: m.Pv, Valeurs: m.Valeurs, Crit: m.Crit,
		Attaques: m.Attaques, Resistances: m.Resistances, Capacites: m.Capacites, Superieures: m.Superieures, Sbire: m.Sbire, Pertes: m.Pertes}
}

// attaquesCombat : les attaques d'un PJ en combat, avec leurs DM entiers (la caractéristique que
// les règles y ajoutent et le bonus de DM de l'arme) ; celles qui ne s'emploient pas (magie sans
// caractéristique de magie) n'y sont pas.
func attaquesCombat(fe *fiches.Feuille) []fiches.Attaque {
	out := []fiches.Attaque{}
	for _, a := range fe.Attaques {
		if a.Indisponible {
			continue
		}
		if a.DmTotal != "" {
			a.Dm = a.DmTotal
		}
		a.DmTotal, a.DmDetail = "", ""
		out = append(out, a)
	}
	return out
}

// ficheCombat : ce qu'il faut pour combattre, d'après un monstre du bestiaire (« monstre »), la
// feuille d'un PJ (« pj ») ou le profil de combat d'un PNJ (« pnj », qui garde son nom).
func (s *Serveur) ficheCombat(kind string, id int64) (*combat.FicheCombat, error) {
	switch kind {
	case "monstre":
		m, err := s.monstre(id)
		if err != nil {
			return nil, combat.ErrAction("Ce monstre n'est plus dans le bestiaire.")
		}
		f := ficheDeMonstre(s.reglesCombat(), id, m)
		return &f, nil
	case "pnj":
		e, err := s.store.Lire(id)
		if err != nil || e.Type != "pnj" {
			return nil, combat.ErrAction("PNJ introuvable.")
		}
		m, err := s.monstre(premierID(e.Data["profil_combat"]))
		if err != nil {
			return nil, combat.ErrAction(e.Nom + " n'a pas de profil de combat.")
		}
		f := ficheDeMonstre(s.reglesCombat(), id, m)
		f.Nom = e.Nom
		f.Sbire = false // un PNJ du monde a un nom : il reste à l'écran, grisé, s'il tombe
		return &f, nil
	case "pj":
		e, err := s.store.Lire(id)
		if err != nil || e.Type != "pj" {
			return nil, combat.ErrAction("PJ introuvable.")
		}
		fe, _, existe, err := s.feuilleDe(e)
		if err != nil || !existe {
			return nil, combat.ErrAction(e.Nom + " n'a pas encore de feuille de personnage.")
		}
		if fe.Manque("ressource." + s.store.Pack().Combat.Vie() + ".max") { // sans sa vie, il n'y a rien à suivre
			return nil, combat.ErrAction(e.Nom + " : à saisir d'abord sur sa feuille : " + s.nomsASaisir(fe) + ".")
		}
		f := s.ficheDePJ(e, fe)
		return &f, nil
	}
	return nil, combat.ErrAction("Fiche inconnue.")
}

// ficheDePJ : ce qu'il faut pour combattre d'après la feuille fe du PJ e, avec les bonus des
// capacités atteintes et des effets actifs : les valeurs et les ressources que lisent les règles du
// combat, et de quoi faire un test de chaque caractéristique.
func (s *Serveur) ficheDePJ(e store.Entite, fe *fiches.Feuille) combat.FicheCombat {
	return ficheDeFeuille(s.store.Pack(), e.ID, e.Nom, niveauDe(e), fe)
}

func ficheDeFeuille(lu store.PackLu, id int64, nom string, niveau int, fe *fiches.Feuille) combat.FicheCombat {
	rg := lu.Combat
	valeurs, textes := map[string]int{"niveau": niveau}, map[string]any{}
	for k, v := range fe.Valeurs {
		if strings.HasPrefix(k, "mod.") || strings.HasPrefix(k, "carac.") || slices.Contains(rg.Lues(), k) {
			valeurs[k] = v
		}
	}
	for _, n := range rg.Lues() {
		if k, ok := strings.CutPrefix(n, "champ."); ok {
			switch v := fe.Champ(lu.Regles, k).(type) {
			case string, bool:
				textes[n] = v
			}
		}
	}
	if rg.TesteCompetences() {
		for _, c := range fe.CompetencesLibres {
			valeurs[combat.Libre+c.Nom] = c.Valeur
		}
	}
	ressources := map[string]combat.Compteur{}
	for _, k := range rg.Ressources() {
		if fe.Manque("ressource." + k + ".max") {
			continue // jamais un compteur inventé
		}
		ressources[k] = combat.Compteur{Actuel: fe.ActuelDe(k), Max: fe.MaxDe(k)}
	}
	var aSaisir []combat.Nomme
	for _, k := range fe.ASaisir(lu.Regles) {
		aSaisir = append(aSaisir, combat.Nomme{Cle: k, Nom: lu.Regles.NomCible(k)})
	}
	var inconnues []string
	if len(aSaisir) > 0 {
		inconnues = fe.Manques()
	}
	return combat.FicheCombat{ID: id, Nom: nom, ASaisir: aSaisir, Inconnues: inconnues, Pv: fe.MaxDe(rg.Vie()), PvActuel: fe.Ressources[rg.Vie()].Actuel, Crit: fe.Crit, BonusCrit: fe.Valeurs[fiches.CleBonusCrit],
		Valeurs: valeurs, Textes: textes, Ressources: ressources, Attaques: attaquesCombat(fe), Resistances: fe.ResistancesEffectives, Capacites: fe.Capacites,
		Voies: capacitesAcquises(fe.Voies), Actives: capacitesActives(lu.Voies, fe), Effets: fe.EffetsActifs}
}

// nomsASaisir : ce que le pack demande et que cette feuille n'a pas, en toutes lettres.
func (s *Serveur) nomsASaisir(fe *fiches.Feuille) string {
	rg := s.regles()
	var noms []string
	for _, k := range fe.ASaisir(rg) {
		noms = append(noms, rg.NomCible(k))
	}
	return strings.Join(noms, ", ")
}

// capacitesAcquises : les capacités des voies d'un PJ jusqu'à son rang dans chacune.
func capacitesAcquises(voies []fiches.Voie) []string {
	var out []string
	for _, v := range voies {
		for i, c := range v.Capacites {
			c = strings.Join(strings.Fields(c), " ")
			if i >= v.Rang || c == "" {
				continue
			}
			if r := []rune(c); len(r) > 80 {
				c = string(r[:80])
			}
			out = append(out, c)
		}
	}
	return out
}

// preparerAction résout côté serveur la fiche d'une action « ajouter » : un écran ne fournit que
// la référence, jamais les statistiques d'un monstre, d'un PNJ ou d'un PJ de l'univers.
func (s *Serveur) preparerAction(a *combat.Action) error {
	if a.Type == "effet" {
		return preparerEffet(a)
	}
	if a.Type != "ajouter" {
		return nil
	}
	switch a.Kind {
	case "monstre", "pnj", "pj":
		f, err := s.ficheCombat(a.Kind, a.RefID)
		if err != nil {
			return err
		}
		a.Fiche = f
		if a.Kind != "monstre" {
			a.Qte = 1
		}
	default:
		a.Kind = "" // saisie libre : la fiche vient de l'écran
	}
	return nil
}

// ---------------------------------------------------------------- API

// resumeCombat : ligne de la liste des combats.
type resumeCombat struct {
	combat.Resume
	Rencontre int64 `json:"rencontre,omitempty"`
	Campagne  int64 `json:"campagne,omitempty"`
	Seance    int64 `json:"seance,omitempty"`
}

func resumer(id int64, modifie float64, st *combat.Etat) resumeCombat {
	r := resumeCombat{Resume: st.Resume(id, modifie), Campagne: st.CampagneID, Seance: st.SeanceID}
	if st.RencontreID != nil {
		r.Rencontre = *st.RencontreID
	}
	return r
}

// combatsLister : les combats de l'univers, ceux en cours d'abord, le plus récent en tête.
// ?seance=12 : ceux d'une séance ; ?en_cours=1 : ceux qui ne sont pas terminés.
func (s *Serveur) combatsLister(w http.ResponseWriter, r *http.Request) {
	out, err := s.listeCombats(r)
	if err != nil {
		erreurStore(w, err)
		return
	}
	repondre(w, 200, out)
}

func (s *Serveur) listeCombats(r *http.Request) ([]resumeCombat, error) {
	docs, err := s.store.ListerDocs(collCombats)
	if err != nil {
		return nil, err
	}
	seance, enCours := entierParam(r, "seance"), r.URL.Query().Get("en_cours") != ""
	out := []resumeCombat{}
	for _, d := range docs {
		var st combat.Etat
		if json.Unmarshal(d.Data, &st) != nil {
			continue
		}
		if (seance != 0 && st.SeanceID != seance) || (enCours && st.Termine) {
			continue
		}
		out = append(out, resumer(d.ID, d.Modifie, &st))
	}
	trierCombats(out)
	return out, nil
}

// combatCreer lance un combat. Avec « rencontre » : ses créatures, ses PNJ présents qui ont un
// profil de combat, et les PJ en jeu de sa campagne (ou ceux de « pj »). Sans rencontre : les PJ
// de « pj », ou un combat vide à remplir. Il est rattaché à la séance de la campagne que montre
// l'écran du MJ.
func (s *Serveur) combatCreer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Nom       string  `json:"nom"`
		Rencontre int64   `json:"rencontre"`
		Campagne  int64   `json:"campagne"`
		Pj        []int64 `json:"pj"` // absent : les PJ en jeu de la campagne
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	nom := strings.TrimSpace(in.Nom)
	if len([]rune(nom)) > 120 {
		erreur(w, 422, "Nom du combat : 120 caractères au plus.")
		return
	}
	var cbts []*combat.Combattant
	deja := map[string]*combat.Combattant{}
	ajouter := func(l ...*combat.Combattant) {
		for _, c := range l {
			cbts = append(cbts, c)
			deja[c.ID] = c
		}
	}
	absents := []string{} // ce qui n'a pas pu entrer en combat, et pourquoi
	campagne := in.Campagne
	var rencontre *int64
	if in.Rencontre != 0 {
		e, err := s.store.Lire(in.Rencontre)
		if err != nil || e.Type != "rencontre" {
			erreur(w, 404, "Rencontre introuvable.")
			return
		}
		rencontre = &e.ID
		if nom == "" {
			nom = e.Nom
		}
		if campagne == 0 {
			campagne = s.campagneDeRencontre(e)
		}
		creatures, sans := s.creaturesDe(e)
		for _, c := range creatures {
			kind, id := "monstre", c.Monstre
			if c.Pnj != nil {
				kind, id = "pnj", c.Pnj.ID
			}
			f, err := s.ficheCombat(kind, id)
			if err != nil {
				absents = append(absents, c.Nom+" : "+strings.TrimSuffix(err.Error(), "."))
				continue
			}
			ajouter(combat.InstancierGroupe(*f, c.Qte, c.Camp, kind, deja)...)
		}
		for _, p := range sans {
			absents = append(absents, p.Nom+" : pas de profil de combat")
		}
	}
	pj := in.Pj
	if pj == nil && (in.Rencontre != 0 || in.Campagne != 0) {
		for _, p := range s.pjDeTable(campagne) {
			if p.Statut != "absent" {
				pj = append(pj, p.Fiche.ID)
			}
		}
	}
	for _, id := range pj {
		f, err := s.ficheCombat("pj", id)
		if err != nil {
			absents = append(absents, strings.TrimSuffix(err.Error(), "."))
			continue
		}
		ajouter(combat.DepuisFiche(*f, "pj", "", "pj"))
	}
	if nom == "" {
		nom = "Combat"
	}
	st := combat.NouveauDe(nom, cbts, s.reglesCombat(), !s.store.Active("des"))
	st.RencontreID, st.CampagneID, st.SeanceID = rencontre, campagne, s.seanceDeTable(campagne)
	data, _ := json.Marshal(st)
	d, err := s.store.CreerDoc(collCombats, data, nom, "")
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.store.Noter("combat", fmt.Sprintf("combat « %s » lancé", nom), auteurDe(r))
	go s.joueurs.combat()
	repondre(w, 201, map[string]any{"combat": resumer(d.ID, d.Modifie, st), "absents": absents})
}

// campagneDeRencontre : la campagne d'une rencontre, sinon celle de sa quête, sinon celle de
// l'écran du MJ.
func (s *Serveur) campagneDeRencontre(e store.Entite) int64 {
	if c := premierID(e.Data["campagne"]); c != 0 {
		return c
	}
	if q, err := s.store.Lire(premierID(e.Data["quete"])); err == nil {
		return s.campagneDeTable(&q)
	}
	return s.campagneDeTable(nil)
}

func idCombat(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		erreur(w, 404, "Combat introuvable.")
		return 0, false
	}
	return id, true
}

// repondreCombat : l'état d'un combat, tel que les écrans le reçoivent aussi en direct.
func repondreCombat(w http.ResponseWriter, id int64, sa *salle) {
	repondre(w, 200, map[string]any{"id": id, "etat": sa.etat, "annulable": len(sa.hist)})
}

func (s *Serveur) combatLire(w http.ResponseWriter, r *http.Request) {
	id, ok := idCombat(w, r)
	if !ok {
		return
	}
	sa, err := s.salles.salle(id)
	if err != nil {
		erreur(w, 404, "Combat introuvable.")
		return
	}
	sa.mu.Lock()
	defer sa.mu.Unlock()
	repondreCombat(w, id, sa)
}

// combatModifier renomme un combat ou le rattache à une autre séance (0 : aucune).
func (s *Serveur) combatModifier(w http.ResponseWriter, r *http.Request) {
	id, ok := idCombat(w, r)
	if !ok {
		return
	}
	var in struct {
		Nom    *string `json:"nom"`
		Seance *int64  `json:"seance"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if in.Nom != nil {
		if *in.Nom = strings.TrimSpace(*in.Nom); *in.Nom == "" || len([]rune(*in.Nom)) > 120 {
			erreur(w, 422, "Nom du combat : de 1 à 120 caractères.")
			return
		}
	}
	if in.Seance != nil && *in.Seance != 0 {
		if e, err := s.store.Lire(*in.Seance); err != nil || e.Type != "seance" {
			erreur(w, 422, "Séance introuvable.")
			return
		}
	}
	sa, err := s.salles.salle(id)
	if err != nil {
		erreur(w, 404, "Combat introuvable.")
		return
	}
	sa.mu.Lock()
	defer sa.mu.Unlock()
	if in.Nom != nil {
		sa.etat.Nom = *in.Nom
	}
	if in.Seance != nil {
		sa.etat.SeanceID = *in.Seance
	}
	data, _ := json.Marshal(sa.etat)
	if _, err := s.store.MajDoc(collCombats, id, data, sa.etat.Nom, ""); err != nil {
		erreurStore(w, err)
		return
	}
	sa.diffuser(sa.message(id))
	repondreCombat(w, id, sa)
}

func (s *Serveur) combatSupprimer(w http.ResponseWriter, r *http.Request) {
	id, ok := idCombat(w, r)
	if !ok {
		return
	}
	nom := "combat n°" + strconv.FormatInt(id, 10)
	if st, err := s.salles.lire(id); err == nil {
		nom = st.Nom
	}
	if err := s.store.SupprimerDoc(collCombats, id, nom, auteurDe(r)); err != nil {
		erreur(w, 404, "Combat introuvable.")
		return
	}
	s.salles.oublier(id)
	go s.joueurs.combat()
	go s.joueurs.envoyer(map[string]any{"type": "hauts_faits"})
	repondre(w, 200, map[string]any{"supprime": true})
}

// combatAgir applique une action au combat et renvoie son nouvel état. Une action refusée par les
// règles répond 422, avec la raison.
func (s *Serveur) combatAgir(w http.ResponseWriter, r *http.Request) {
	id, ok := idCombat(w, r)
	if !ok {
		return
	}
	var a combat.Action
	if err := lireJSON(r, &a); err != nil {
		erreurStore(w, err)
		return
	}
	sa, err := s.salles.agir(id, a, auteurDe(r))
	var refus combat.ErrAction
	switch {
	case errors.As(err, &refus):
		erreur(w, 422, refus.Error())
	case errors.Is(err, store.ErrIntrouvable):
		erreur(w, 404, "Combat introuvable.")
	case err != nil:
		log.Printf("combat n°%d : %v", id, err)
		erreur(w, 500, "Action impossible. "+msgInterne)
	default:
		sa.mu.Lock()
		defer sa.mu.Unlock()
		repondreCombat(w, id, sa)
	}
}

// ---------------------------------------------------------------- suivi en direct

// memeOrigine : la page qui ouvre le WebSocket est servie par cette application. Un navigateur
// envoie toujours Origin ; un client qui n'en envoie pas n'est pas une page d'un autre site.
func memeOrigine(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

var versWebSocket = websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 16384, CheckOrigin: memeOrigine}

// combatDirect : l'état du combat, renvoyé à chaque changement. La connexion ne fait que recevoir :
// les actions passent par POST /api/combats/{id}/actions, qui suit les rôles.
func (s *Serveur) combatDirect(w http.ResponseWriter, r *http.Request) {
	id, ok := idCombat(w, r)
	if !ok {
		return
	}
	sa, err := s.salles.salle(id)
	if err != nil {
		erreur(w, 404, "Combat introuvable.")
		return
	}
	droits := s.droitsDuSuivi(r)
	conn, err := versWebSocket.Upgrade(w, r, nil)
	if err != nil {
		return // la réponse d'erreur est déjà partie
	}
	defer s.surveiller(conn, r, droits)()
	e := &ecran{conn: conn, envoi: make(chan []byte, 64)}
	go e.ecrire()
	sa.mu.Lock()
	sa.ecrans[e] = true
	e.envoyer(sa.message(id))
	sa.mu.Unlock()
	defer func() {
		sa.mu.Lock()
		delete(sa.ecrans, e)
		sa.mu.Unlock()
		close(e.envoi)
	}()
	conn.SetReadLimit(4096)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if strings.Contains(string(data), `"ping"`) { // l'écran vérifie que la connexion vit
			sa.mu.Lock()
			e.envoyer([]byte(`{"type":"pong"}`))
			sa.mu.Unlock()
		}
	}
}

func (e *ecran) ecrire() {
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case msg, ok := <-e.envoi:
			if !ok {
				_ = e.conn.Close()
				return
			}
			_ = e.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := e.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				_ = e.conn.Close()
				return
			}
		case <-ping.C:
			_ = e.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := e.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				_ = e.conn.Close()
				return
			}
		}
	}
}

// preparerEffet : l'effet que le MJ pose sur un combattant que le combat porte (PNJ, monstre),
// d'après sa description (la forme de modele.Effet) : chaque bonus vaut sa valeur saisie (un PNJ
// ou un monstre n'a ni rang ni niveau de PJ). Le moteur vérifie le reste (cibles, durée).
func preparerEffet(a *combat.Action) error {
	eff, err := modele.NormaliserEffet(a.Effet)
	if err != nil {
		return combat.ErrAction("Effet : " + err.Error() + ".")
	}
	if eff == nil || eff.Duree == nil {
		return combat.ErrAction("Décrivez l'effet : un bonus, un malus ou un effet récurrent, et sa durée.")
	}
	p := &fiches.EffetActif{Origine: a.Origine, Recurrent: eff.Recurrent, Duree: *eff.Duree, Le: float64(time.Now().UnixMilli()) / 1000, Cache: a.Cache}
	for _, b := range eff.Bonus {
		if b.ParRang || b.Niveau || b.Carac != "" {
			return combat.ErrAction("Sur un PNJ ou un monstre, un bonus vaut une valeur fixe (ni rang, ni niveau, ni caractéristique).")
		}
		if _, _, resiste := modele.CibleResistance(b.Cible); b.Valeur != 0 || resiste {
			p.Bonus = append(p.Bonus, fiches.BonusActif{Cible: b.Cible, Valeur: b.Valeur})
		}
	}
	if a.Arme != "" {
		p.Arme = &fiches.ArmeVisee{Nom: a.Arme}
	}
	a.Pose = p
	return nil
}
