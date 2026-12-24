package serveur

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/fiches"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Feuille de personnage d'un PJ (reprise de tracker_COF) : caractéristiques, ressources, attaques,
// voies. Elle complète la fiche du PJ, qui garde son nom, son niveau et ses textes. Ses bornes et
// ses valeurs de départ viennent du pack système de l'univers.

func (s *Serveur) routesFeuille() {
	s.mux.HandleFunc("GET /api/entites/{id}/feuille", s.feuilleLire)
	s.mux.HandleFunc("PUT /api/entites/{id}/feuille", s.feuilleEcrire)
	s.mux.HandleFunc("POST /api/feuilles/nouveau-jour", s.nouveauJour)
	s.mux.HandleFunc("POST /api/feuilles/{id}/repos", s.reposer)
	s.mux.HandleFunc("POST /api/feuilles/{id}/pertes", s.perdre)
	s.mux.HandleFunc("POST /api/feuilles/{id}/niveau", s.monterNiveau)
	s.mux.HandleFunc("POST /api/feuilles/{id}/niveau/annuler", s.annulerNiveau)
	s.mux.HandleFunc("POST /api/feuilles/{id}/niveau/accorder", s.accorderNiveau)
}

// niveauDe : le niveau du PJ, lu sur sa fiche (1 s'il n'est pas renseigné).
func niveauDe(e store.Entite) int {
	if n, ok := e.Data["niveau"].(float64); ok && n >= 1 {
		return int(n)
	}
	return 1
}

// feuilleDe renvoie la feuille d'un PJ, recalculée avec son niveau et les règles de l'univers ; une
// fiche qui n'en a pas encore reçoit une feuille vierge (existe : false).
func (s *Serveur) feuilleDe(e store.Entite) (f *fiches.Feuille, modifie float64, existe bool, err error) {
	raw, modifie, err := s.store.LireFeuille(e.ID)
	if errors.Is(err, store.ErrIntrouvable) {
		f = fiches.FeuilleNeuve(s.regles())
		s.deriver(e, f)
		return f, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	// relue sans bornes : une feuille enregistrée reste lisible si les règles ont changé depuis
	if f, err = fiches.RelireFeuille(raw, niveauDe(e), nil); err != nil {
		return nil, 0, false, err
	}
	f.CompleterBourse(s.regles())
	s.deriver(e, f)
	return f, modifie, true, nil
}

// rangee : la feuille f si elle est enregistrée, sinon nil : une feuille neuve prend les valeurs de
// départ du pack, une feuille rangée garde ce qui lui manque à saisir.
func rangee(f *fiches.Feuille, existe bool) *fiches.Feuille {
	if existe {
		return f
	}
	return nil
}

// nouveauJour : les capacités « par jour » des PJ redeviennent utilisables, et leurs effets actifs
// « jusqu'au Nouveau jour » prennent fin. {"pj": [ids]} : ces PJ
// seulement (absent : tous ceux qui ont une feuille). Un PJ mort, parti ou archivé est laissé tel
// quel, même désigné : plus rien ne se joue sur sa feuille (PR 75).
func (s *Serveur) nouveauJour(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Pj []int64 `json:"pj"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	ids := in.Pj
	if len(ids) == 0 {
		liste, err := s.store.Lister(store.Filtre{Type: "pj"})
		if err != nil {
			erreurStore(w, err)
			return
		}
		for _, x := range liste {
			ids = append(ids, x.ID)
		}
	}
	n := 0
	for _, id := range ids {
		e, err := s.store.Lire(id)
		if err != nil || e.Type != "pj" || horsJeu(e) || e.Archive {
			continue
		}
		f, _, existe, err := s.feuilleDe(e)
		if err != nil || !existe {
			continue
		}
		rendues := f.RemettreAZero("jour")
		detail := s.expirerA(f, "jour", false)
		recharges, liees := s.rechargerA(f, "jour")
		if recharges != "" {
			detail = strings.TrimPrefix(detail+" ; "+recharges, " ; ")
		}
		if rendues == 0 && detail == "" {
			continue
		}
		s.deriver(e, f) // PV et PM plafonnés au nouveau maximum
		action := "feuille de personnage"
		if detail != "" {
			action = "effets terminés"
		}
		if _, err := s.store.EcrireFeuilleNotee(id, f.Stockage(), 0, action, detail, auteurDe(r)); err != nil {
			erreurStore(w, err)
			return
		}
		s.chargesPleines(liees, auteurDe(r))
		s.joueurs.fiche(id)
		s.salles.recaler(id, f.Utilisations)
		s.salles.recalerFeuille(id, true)
		n++
	}
	repondre(w, 200, map[string]int{"feuilles": n})
}

// capacitesActives : les capacités de la bibliothèque atteintes par le PJ qui ont une action en
// combat ou des utilisations comptées, avec ce qui en a déjà servi (sur la feuille).
func (s *Serveur) capacitesActives(f *fiches.Feuille) []combat.CapaciteActive {
	if len(f.Voies) == 0 {
		return nil
	}
	ref := s.store.Pack().Voies
	var out []combat.CapaciteActive
	for _, v := range f.Voies {
		lib := voieLiee(ref, v)
		if lib == nil {
			continue
		}
		for r := 0; r < v.Rang && r < len(lib.Rangs); r++ {
			c := lib.Rangs[r]
			if c.Nom == "" || (c.Action == nil && c.Utilisations == nil) {
				continue
			}
			a := combat.CapaciteActive{Cle: fiches.CleCapacite(lib.Nom, r+1), Nom: c.Nom, Voie: lib.Nom, Rang: r + 1, Texte: c.Texte, Limitee: c.Limitee, Action: c.Action}
			if u := c.Utilisations; u != nil {
				a.Fois, a.Par = u.Fois, u.Par
				if u.Par != "combat" {
					a.Deja = f.Utilisations[a.Cle].N
				}
			}
			out = append(out, a)
		}
	}
	return out
}

// voieAjoutee : le nom d'une voie de la bibliothèque que la nouvelle feuille a et que l'ancienne
// n'avait pas (vide : aucune). Un joueur monte de rang dans ses voies ou en écrit une libre ; ajouter
// une voie de la bibliothèque reste au MJ.
func (s *Serveur) voieAjoutee(avant, apres []fiches.Voie) string {
	ref := s.store.Pack().Voies
	deja := map[int64]bool{}
	for _, v := range avant {
		if lib := voieLiee(ref, v); lib != nil {
			deja[lib.ID] = true
		}
	}
	for _, v := range apres {
		if lib := voieLiee(ref, v); lib != nil && !deja[lib.ID] {
			return lib.Nom
		}
	}
	return ""
}

// voieLiee : la voie de la bibliothèque que désigne une voie de feuille (nil : voie libre).
func voieLiee(ref []pack.Voie, v fiches.Voie) *pack.Voie {
	for i, x := range ref {
		if v.Ref != "" && x.Ref != "" {
			if v.Ref == x.Ref {
				return &ref[i]
			}
			continue
		}
		if pack.Cle(x.Nom) == pack.Cle(v.Nom) {
			return &ref[i]
		}
	}
	return nil
}

// repondreFeuille : la feuille, avec ce qu'il faut pour l'afficher et la modifier (niveau du PJ,
// règles de la feuille dans cet univers).
func (s *Serveur) repondreFeuille(w http.ResponseWriter, e store.Entite, f fiches.Feuille, modifie float64, existe bool) {
	repondre(w, 200, s.vueFeuille(e, f, modifie, existe))
}

func (s *Serveur) vueFeuille(e store.Entite, f fiches.Feuille, modifie float64, existe bool) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(f.JSON(), &m)
	m["entite"], m["niveau"], m["modifie"], m["existe"] = e.ID, niveauDe(e), modifie, existe
	lu := s.store.Pack()
	m["regles"] = reglesDeFeuille(lu.Pack)
	m["emplacements"] = lu.Pack.LesEmplacements() // ceux du pack, sinon ceux par défaut
	// chiffree : les chiffres se saisissent et se calculent ; sinon ils restent ceux qui sont rangés
	m["chiffree"] = lu.Regles.Chiffree()
	// critique : un jet d'attaque lit le « critique sur » ; sinon l'écran n'en montre pas le champ
	m["critique"] = slices.ContainsFunc(s.reglesCombat().Vue().Attaques, func(a combat.VueAttaque) bool { return a.Critique })
	if l := manquesFeuille(lu); len(l) > 0 {
		m["regles_manquent"] = l
	}
	// ce que le pack demande et que la feuille n'a jamais eu, et ce qui ne se calcule pas sans
	if l := f.ASaisir(lu.Regles); len(l) > 0 {
		m["a_saisir"], m["incalculables"] = l, f.Incalculables()
	}
	m["monnaies"] = lu.Pack.LesMonnaies()
	if l := append(f.Inconnues(lu.Regles), monnaiesInconnues(pack.ClesMonnaies(lu.Pack.LesMonnaies()), f.Bourse)...); len(l) > 0 {
		m["inconnues"] = l
	}
	if lu.Pack != nil {
		champs := map[string]any{}
		for _, c := range lu.Pack.Champs {
			champs[c.Cle] = f.Champ(lu.Regles, c.Cle)
		}
		m["champs_effectifs"] = champs
	}
	if p := f.Prevoir(niveauDe(e)+1, lu.Regles); p != nil {
		m["montee_prevue"] = p
	}
	// les capacités atteintes dont les utilisations se comptent, avec ce qui en a servi
	comptees := []combat.CapaciteActive{}
	for _, a := range s.capacitesActives(&f) {
		if a.Fois > 0 {
			a.Action, a.Texte = nil, ""
			comptees = append(comptees, a)
		}
	}
	m["comptees"] = comptees
	// ce que le PJ peut utiliser (objets, capacités qui ont un effet)
	m["utilisables"] = s.utilisables(&f, caches{})
	return m
}

// niveauPermis refuse à un PJ un niveau au-delà de ce que disent les règles de l'univers.
func (s *Serveur) niveauPermis(typ string, data map[string]any) error {
	n, ok := data["niveau"].(float64)
	haut := s.regles().NiveauMax()
	// un niveau que le pack masque ne se voit ni ne se corrige : il ne bloque pas la fiche
	if typ != "pj" || !ok || haut <= 0 || int(n) <= haut || termesDe(s.store.Pack().Pack)["niveau"] == "" {
		return nil
	}
	return store.ErrValidation{Msg: "Niveau : " + strconv.Itoa(haut) + " au plus."}
}

// pjDe lit la fiche d'un PJ ; toute autre fiche n'a pas de feuille.
func (s *Serveur) pjDe(w http.ResponseWriter, r *http.Request) (store.Entite, bool) {
	id, err := idDe(r)
	if err != nil {
		erreurStore(w, err)
		return store.Entite{}, false
	}
	e, err := s.store.Lire(id)
	if err != nil {
		erreurStore(w, err)
		return e, false
	}
	if e.Type != "pj" {
		erreur(w, 422, "Seuls les PJ ont une feuille de personnage.")
		return e, false
	}
	return e, true
}

func (s *Serveur) feuilleLire(w http.ResponseWriter, r *http.Request) {
	e, ok := s.pjDe(w, r)
	if !ok {
		return
	}
	f, modifie, existe, err := s.feuilleDe(e)
	if err != nil {
		erreurFiche(w, err)
		return
	}
	s.repondreFeuille(w, e, *f, modifie, existe)
}

// enregistrerFeuille valide et enregistre une feuille. garderNotes : les notes du MJ ne viennent pas
// de la requête (un joueur ne les voit ni ne les change).
func (s *Serveur) enregistrerFeuille(w http.ResponseWriter, r *http.Request, e store.Entite, garderNotes bool) {
	corps, err := lireCorps(r, tailleMaxJSON)
	if err != nil {
		erreurStore(w, err)
		return
	}
	// evenement : un repos des règles (« repos:<clé> ») ou « jour », que l'écran vient de faire : les
	// effets actifs qui y prennent fin sont retirés
	var attendu struct {
		Modifie   float64 `json:"modifie"`
		Evenement string  `json:"evenement"`
	}
	_ = json.Unmarshal(corps, &attendu)
	ancienne, _, existe, errAncienne := s.feuilleDe(e)
	if errAncienne != nil {
		if garderNotes { // illisible : l'écrire effacerait ce que le joueur ne voit pas
			erreur(w, 422, "Cette feuille ne se relit pas : voyez avec le MJ.")
			return
		}
		ancienne = nil
	}
	if corps, err = effetsGardes(corps, ancienne); err != nil {
		erreurFiche(w, err)
		return
	}
	if garderNotes {
		// les chiffres des objets et les objets du monde restent ceux du MJ
		if corps, err = fiches.GarderChiffres(corps, ancienne); err != nil {
			erreurFiche(w, err)
			return
		}
	}
	// les bonus des capacités dépendent des voies de la feuille reçue
	var recue struct {
		Voies  []fiches.Voie `json:"voies"`
		Bourse fiches.Pieces `json:"bourse"`
	}
	_ = json.Unmarshal(corps, &recue)
	// un joueur ne touche pas à ce qu'il ne voit pas
	lu := s.store.Pack()
	var garder func(*fiches.Feuille)
	refus := func(err error) { erreurFiche(w, err) }
	if garderNotes {
		refus = func(err error) { s.erreurJoueur(w, err, false) }
		if lu.Regles.Chiffree() {
			c := s.cachesDe(lu.Pack)
			garder = func(f *fiches.Feuille) { c.garderReserves(f, ancienne) }
		} else if ancienne != nil {
			garder = func(f *fiches.Feuille) { garderTables(f, ancienne) }
		}
	}
	deja := rangee(ancienne, existe)
	f, err := s.normaliser(e, corps, recue.Voies, deja, garder)
	if err != nil {
		refus(err)
		return
	}
	if !lu.Regles.Chiffree() {
		f.FigerChiffres(ancienne) // sans règles, les chiffres ne se saisissent pas
	}
	if garderNotes && f.LiesAjoutes(ancienne) {
		erreur(w, 403, "Seul le MJ lie un objet du monde à une feuille.")
		return
	}
	if garderNotes && ancienne != nil {
		if nom := s.voieAjoutee(ancienne.Voies, f.Voies); nom != "" {
			erreur(w, 403, "Seul le MJ ajoute une voie de la bibliothèque à une feuille : « "+nom+" ».")
			return
		}
		if l := f.LiesRetires(ancienne); len(l) > 0 {
			erreur(w, 403, "Seul le MJ retire un objet du monde de l'inventaire : « "+strings.Join(l, " », « ")+" ».")
			return
		}
	}
	// la bourse : les monnaies que le pack ne déclare pas restent celles d'avant
	var bourse fiches.Pieces
	if ancienne != nil {
		bourse = ancienne.Bourse
	}
	if f.Bourse, err = monnaiesSaisies(s.clesMonnaies(), recue.Bourse, bourse, garderNotes); err != nil {
		erreurStore(w, err)
		return
	}
	// un objet du monde a le nom et les chiffres de sa fiche ; la feuille se revalide avec eux
	if err := s.lierInventaire(f); err != nil {
		erreur(w, 422, err.Error())
		return
	}
	if f, err = s.normaliser(e, f.JSON(), f.Voies, deja, garder); err != nil {
		refus(err)
		return
	}
	if garderNotes {
		// ni les notes du MJ, ni l'historique des niveaux, ni le niveau accordé (qui passent par les
		// routes de la montée de niveau)
		f.Notes, f.Niveaux, f.PointsCapacite, f.NiveauAccorde = "", nil, 0, 0
		if ancienne != nil {
			f.Notes, f.Niveaux, f.PointsCapacite, f.NiveauAccorde = ancienne.Notes, ancienne.Niveaux, ancienne.PointsCapacite, ancienne.NiveauAccorde
		}
	}
	action, detail, effetsFinis := "feuille de personnage", "", false
	// un joueur ne met fin qu'aux effets bénéfiques : un malus reste au MJ
	if detail = s.expirerA(f, attendu.Evenement, garderNotes); detail != "" {
		effetsFinis = true
		action = "effets terminés"
		s.deriver(e, f) // PV et PM plafonnés au nouveau maximum
	}
	// les charges ne reviennent qu'au repos ou au Nouveau jour du MJ (un joueur se rechargerait à
	// volonté)
	var recharges string
	var liees []int64
	if !garderNotes {
		recharges, liees = s.rechargerA(f, attendu.Evenement)
	}
	if recharges != "" {
		action, detail = "objets rechargés", strings.TrimPrefix(detail+" ; "+recharges, " ; ")
	}
	modifie, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), attendu.Modifie, action, detail, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	var avant []fiches.Objet
	if ancienne != nil {
		avant = ancienne.Inventaire
	}
	s.suivreDetenteurs(e.ID, avant, f.Inventaire, auteurDe(r))
	s.chargesPleines(liees, auteurDe(r))
	s.salles.recaler(e.ID, f.Utilisations)
	if !garderNotes && effetsFinis {
		s.salles.recalerFeuille(e.ID, true) // repos du MJ en combat ; jamais pour un joueur
	} else if !garderNotes {
		s.salles.completerFeuille(e.ID)
	}
	s.joueurs.fiche(e.ID)
	if garderNotes {
		repondre(w, 200, s.vueFeuilleJoueur(e, s.vuJoueur(e, f), modifie, true))
		return
	}
	s.repondreFeuille(w, e, *f, modifie, true)
}

func (s *Serveur) feuilleEcrire(w http.ResponseWriter, r *http.Request) {
	if e, ok := s.pjDe(w, r); ok {
		s.enregistrerFeuille(w, r, e, false)
	}
}

// ---------------------------------------------------------------- vue des joueurs

// monPJ : la fiche partagée du PJ que joue le compte. Toute autre fiche répond comme une fiche
// inexistante : un joueur ne lit que sa propre feuille.
func (s *Serveur) monPJ(w http.ResponseWriter, r *http.Request) (store.Entite, bool) {
	id, _ := idDe(r)
	c, _ := compteDe(r)
	e, err := s.store.Lire(id)
	if id == 0 || err != nil || e.Type != "pj" || !partagee(e) || c.Persos[s.store.ID()] != id {
		erreurStore(w, store.ErrIntrouvable)
		return e, false
	}
	return e, true
}

func (s *Serveur) feuilleLireJoueur(w http.ResponseWriter, r *http.Request) {
	e, ok := s.monPJOuAncien(w, r) // la feuille d'un ancien PJ se relit
	if !ok {
		return
	}
	f, modifie, existe, err := s.feuilleDe(e)
	if err != nil {
		erreurFiche(w, err)
		return
	}
	repondre(w, 200, s.vueFeuilleJoueur(e, s.vuJoueur(e, f), modifie, existe))
}

// vuJoueur : la feuille f du PJ e telle que la voit son joueur (sans notes du MJ, effets cachés
// réduits à « effet »), recalculée pour que les textes dérivés ne nomment pas l'effet caché.
func (s *Serveur) vuJoueur(e store.Entite, f *fiches.Feuille) fiches.Feuille {
	g := f.PourJoueur()
	g.Attaques = slices.Clone(g.Attaques)
	s.deriver(e, &g)
	return g
}

// feuilleEcrireJoueur : quand l'édition par les joueurs est ouverte, le joueur tient lui-même la
// feuille de son PJ (tout, sauf les notes du MJ).
func (s *Serveur) feuilleEcrireJoueur(w http.ResponseWriter, r *http.Request) {
	e, ok := s.monPJ(w, r)
	if !ok || refusHorsJeu(w, e) {
		return
	}
	if !s.editionJoueurs() {
		erreur(w, 403, "L'édition par les joueurs n'est pas ouverte dans cet univers.")
		return
	}
	s.enregistrerFeuille(w, r, e, true)
}

// ---------------------------------------------------------------- montée de niveau

// pjAvecFeuille : la fiche d'un PJ (id du chemin) et sa feuille, qui doit déjà exister.
func (s *Serveur) pjAvecFeuille(w http.ResponseWriter, r *http.Request) (store.Entite, *fiches.Feuille, bool) {
	e, ok := s.pjDe(w, r)
	if !ok {
		return e, nil, false
	}
	f, _, existe, err := s.feuilleDe(e)
	if err != nil {
		erreurFiche(w, err)
		return e, nil, false
	}
	if !existe {
		erreur(w, 422, "Ce PJ n'a pas encore de feuille : remplissez-la d'abord.")
		return e, nil, false
	}
	return e, f, true
}

// demandeMontee : ce qu'envoie l'écran de la montée de niveau (les choix, et la date de la feuille).
type demandeMontee struct {
	fiches.ChoixMontee
	Modifie float64 `json:"modifie"`
}

// monterNiveau : le MJ fait passer le PJ au niveau suivant, avec les dés lancés en vrai (ou les PV
// saisis) et les rangs choisis dans les voies de la feuille.
func (s *Serveur) monterNiveau(w http.ResponseWriter, r *http.Request) {
	var in demandeMontee
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if e, f, ok := s.pjAvecFeuille(w, r); ok {
		s.monter(w, r, e, f, in, false)
	}
}

// monterNiveauJoueur : le joueur prend le niveau que le MJ lui a accordé, en faisant lui-même ses
// choix. pj : le PJ visé et le droit de le jouer (compte, ou page libre).
func (s *Serveur) monterNiveauJoueur(pj func(http.ResponseWriter, *http.Request) (store.Entite, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in demandeMontee
		if err := lireJSON(r, &in); err != nil {
			erreurStore(w, err)
			return
		}
		e, ok := pj(w, r)
		if !ok || refusHorsJeu(w, e) {
			return
		}
		f, _, existe, err := s.feuilleDe(e)
		if err != nil {
			erreurFiche(w, err)
			return
		}
		if !existe || f.NiveauAccorde != niveauDe(e)+1 {
			erreur(w, 403, "Le MJ ne vous a pas accordé de nouveau niveau.")
			return
		}
		s.monter(w, r, e, f, in, true)
	}
}

// monter : la montée elle-même, pour le MJ ou pour le joueur (réponse sans les notes du MJ).
func (s *Serveur) monter(w http.ResponseWriter, r *http.Request, e store.Entite, f *fiches.Feuille, in demandeMontee, joueur bool) {
	rg := s.regles()
	avant := niveauDe(e)
	niveau := avant + 1
	if haut := rg.NiveauMax(); haut > 0 && niveau > haut {
		erreur(w, 422, "Niveau : "+strconv.Itoa(haut)+" au plus.")
		return
	}
	quand := float64(time.Now().UnixMilli()) / 1000
	p := s.store.Pack().Pack
	tait := false
	if cout, permis := s.cachesDe(p).rangs(p); joueur && (cout || permis) {
		// tout ce qui peut être refusé sans regarder les rangs l'est d'abord : sinon un joueur essaierait
		// les rangs sans jamais monter, l'autre refus lui disant que le rang passait
		sans, modifie, _, err := s.feuilleDe(e)
		if err == nil && in.Modifie != 0 && modifie != 0 && in.Modifie != modifie {
			err = store.ErrConflit
		}
		if err != nil {
			erreurStore(w, err)
			return
		}
		choix := in.ChoixMontee
		choix.Rangs = nil
		if _, err := sans.Monter(niveau, choix, rg, quand); err != nil {
			s.erreurJoueur(w, err, false)
			return
		}
		tait = true
	}
	ligne, err := f.Monter(niveau, in.ChoixMontee, rg, quand)
	if err != nil {
		if joueur {
			s.erreurJoueur(w, err, tait)
		} else {
			erreurFiche(w, err)
		}
		return
	}
	secrets := s.cachesDe(p).gains(p)
	for i := range ligne.Gains {
		ligne.Gains[i].Reserve = ligne.Gains[i].Jet != "" && secrets[ligne.Gains[i].Ressource]
	}
	f.PrendreApports(s.apportsDe(e, f.Voies))
	f.Deriver(niveau, rg)
	detail := fmt.Sprintf("niveau %d → %d", avant, niveau)
	for _, g := range ligne.Gains {
		detail += fmt.Sprintf(" ; %+d %s", g.Valeur, rg.NomCible(g.Ressource))
		if g.Jet != "" {
			detail += " (" + g.Jet + ")"
		}
	}
	for _, x := range ligne.Rangs {
		detail += fmt.Sprintf(" ; %s rang %d → %d", x.Voie, x.De, x.A)
	}
	for _, x := range ligne.Etapes {
		detail += fmt.Sprintf(" ; %s : %s", x.Libelle, x.Texte)
	}
	modifie, err := s.store.ChangerNiveau(e.ID, niveau, f.Stockage(), in.Modifie, "montée de niveau", detail, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	if e.Data == nil {
		e.Data = map[string]any{}
	}
	e.Data["niveau"] = float64(niveau)
	vue := *f
	if joueur {
		vue = s.vuJoueur(e, f)
	}
	out := s.vueFeuille(e, vue, modifie, true)
	if joueur {
		out = s.vueFeuilleJoueur(e, vue, modifie, true)
	}
	if joueur {
		vu := *ligne
		vu.Gains = slices.Clone(ligne.Gains)
		for i := range vu.Gains {
			if vu.Gains[i].Reserve {
				vu.Gains[i].Jet, vu.Gains[i].Reserve = "", false
			}
		}
		if cout, _ := s.cachesDe(p).rangs(p); cout {
			vu.Points, vu.Reste = 0, 0
		}
		ligne = &vu
	}
	out["montee"] = ligne
	s.joueurs.fiche(e.ID)
	repondre(w, 200, out)
}

// accorderNiveau : {"accorde": true} accorde au PJ le niveau suivant, que son joueur prendra
// lui-même depuis sa page (PV, rangs) ; false retire l'accord.
func (s *Serveur) accorderNiveau(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Accorde bool    `json:"accorde"`
		Modifie float64 `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	e, f, ok := s.pjAvecFeuille(w, r)
	if !ok {
		return
	}
	if in.Accorde && refusHorsJeu(w, e) { // retirer un niveau accordé reste permis
		return
	}
	f.NiveauAccorde = 0
	if in.Accorde {
		f.NiveauAccorde = niveauDe(e) + 1
		if haut := s.regles().NiveauMax(); haut > 0 && f.NiveauAccorde > haut {
			erreur(w, 422, "Niveau : "+strconv.Itoa(haut)+" au plus.")
			return
		}
	}
	modifie, err := s.store.EcrireFeuille(e.ID, f.Stockage(), in.Modifie, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	s.joueurs.fiche(e.ID)
	s.repondreFeuille(w, e, *f, modifie, true)
}

// annulerNiveau défait la dernière montée de niveau (MJ seulement) : la seule façon de baisser un
// niveau autrement qu'à la main.
func (s *Serveur) annulerNiveau(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Modifie float64 `json:"modifie"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	e, f, ok := s.pjAvecFeuille(w, r)
	if !ok {
		return
	}
	avant := niveauDe(e)
	ligne, err := f.Annuler(avant, s.regles())
	if err != nil {
		erreurFiche(w, err)
		return
	}
	niveau := max(1, ligne.Niveau-1)
	rg := s.regles()
	f.PrendreApports(s.apportsDe(e, f.Voies))
	f.Deriver(niveau, rg)
	detail := fmt.Sprintf("niveau %d → %d", avant, niveau)
	for _, g := range ligne.Gains {
		detail += fmt.Sprintf(" ; %+d %s", -g.Valeur, rg.NomCible(g.Ressource))
	}
	for _, x := range ligne.Rangs {
		detail += fmt.Sprintf(" ; %s rang %d → %d", x.Voie, x.A, x.De)
	}
	modifie, err := s.store.ChangerNiveau(e.ID, niveau, f.Stockage(), in.Modifie, "montée de niveau annulée", detail, auteurDe(r))
	if err != nil {
		erreurStore(w, err)
		return
	}
	if e.Data == nil {
		e.Data = map[string]any{}
	}
	e.Data["niveau"] = float64(niveau)
	out := s.vueFeuille(e, *f, modifie, true)
	out["annulee"] = ligne
	s.joueurs.fiche(e.ID)
	repondre(w, 200, out)
}
