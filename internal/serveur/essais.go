package serveur

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Tchyze/cof_dm/internal/combat"
	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/jets"
	"github.com/Tchyze/cof_dm/internal/pack"
	"github.com/Tchyze/cof_dm/internal/store"
)

// Tests du pack hors combat, par le MJ ou par un joueur depuis la feuille de son PJ. Le moteur de combat
// les joue sur le PJ seul, dans un état jetable : un combat en cours n'est jamais touché. Comme les jets
// de dés, ils vivent en mémoire le temps d'une partie.

const (
	essaisGardes   = 100
	demandesGardes = 50
)

// vueTest : ce qu'on montre d'un test. Juge : le verdict n'est pas montré, le MJ tranche ; sans Total ni
// Des, il garde tout pour lui.
type vueTest struct {
	Nom       string           `json:"nom"`
	Sujet     string           `json:"sujet"`
	Total     *int             `json:"total,omitempty"`
	Calc      string           `json:"calc,omitempty"`
	Seuil     *int             `json:"seuil,omitempty"`
	Palier    string           `json:"palier,omitempty"`
	Reussi    *bool            `json:"reussi,omitempty"`
	Juge      bool             `json:"juge,omitempty"`
	Resultats []string         `json:"resultats,omitempty"`
	Des       []jets.De        `json:"des,omitempty"`
	AChoisir  int              `json:"a_choisir,omitempty"`
	Depenses  []string         `json:"depenses,omitempty"`
	Effets    []string         `json:"effets,omitempty"` // ce qui a changé sur la feuille du PJ
	Permises  []depensePermise `json:"permises,omitempty"`
}

type depensePermise = combat.DepensePermise

// priveTest : ce que le MJ seul reçoit d'un test : tout, et ce qui attend son accord.
type priveTest struct {
	Essai  int64               `json:"essai"`
	Vue    vueTest             `json:"vue"`
	Effets []combat.EffetPret  `json:"effets,omitempty"` // à appliquer
	Table  *combat.Nomme       `json:"table,omitempty"`
	Fait   bool                `json:"fait,omitempty"`
	Tirage *combat.TirageTable `json:"tirage,omitempty"`
}

// demandeTest : un test que le MJ demande à des PJ. Public : la difficulté et les réglages leur sont
// montrés.
type demandeTest struct {
	ID         int64          `json:"id"`
	Pj         []int64        `json:"pj"`
	Test       string         `json:"test"`
	Competence string         `json:"competence,omitempty"`
	Carac      string         `json:"carac,omitempty"`
	Difficulte int            `json:"difficulte,omitempty"`
	Divers     int            `json:"divers,omitempty"`
	Parametres map[string]int `json:"parametres,omitempty"`
	Variantes  []string       `json:"variantes,omitempty"`
	Public     bool           `json:"public"`
	Texte      string         `json:"texte,omitempty"`
	Faits      []int64        `json:"faits"` // ceux qui ont lancé
}

// regle : la demande change plus que la difficulté.
func (d *demandeTest) regle() bool {
	return d.Divers != 0 || len(d.Parametres) > 0 || len(d.Variantes) > 0
}

// essai : un test lancé, qu'un choix de dés, une dépense ou l'accord du MJ peuvent encore changer.
type essai struct {
	id      int64
	st      *combat.Etat
	pj      int64
	qui     string
	mj      bool
	cache   bool
	demande *demandeTest
	jet     int64 // celui de la table, une fois publié
	effets  []combat.EffetPret
	fini    bool     // il ne dépense plus rien
	passe   bool     // des effets sont déjà appliqués : le verdict ne bouge plus
	faits   []string // ce qui a changé sur la feuille
}

type tableEssais struct {
	mu       sync.Mutex
	dernier  int64
	essais   []*essai
	demandes []*demandeTest
}

func (t *tableEssais) essai(id int64) *essai {
	if i := slices.IndexFunc(t.essais, func(e *essai) bool { return e.id == id }); i >= 0 {
		return t.essais[i]
	}
	return nil
}

func (t *tableEssais) demande(id int64) *demandeTest {
	if i := slices.IndexFunc(t.demandes, func(d *demandeTest) bool { return d.ID == id }); i >= 0 {
		return t.demandes[i]
	}
	return nil
}

func (s *Serveur) routesEssais() {
	s.essais = &tableEssais{}
	s.mux.HandleFunc("POST /api/tests", s.suiteDirecte(essaiDuCorps, s.testerMJ))
	s.mux.HandleFunc("POST /api/tests/{id}/effets", s.suiteDirecte(essaiDuChemin, s.effetsDuTest))
	s.mux.HandleFunc("GET /api/tests/demandes", s.desDirect(s.demandesLire))
	s.mux.HandleFunc("POST /api/tests/demandes", s.parServeurMsg(s.demanderTest, false, msgTestsServeur))
	s.mux.HandleFunc("DELETE /api/tests/demandes/{id}", s.parServeurMsg(s.retirerDemande, false, msgTestsServeur))
	s.mux.HandleFunc("POST /api/tables/{cle}", s.desDirect(s.tirerTable))
}

const msgTestsServeur = "Les joueurs lancent leurs tests sur le serveur, qui ne répond pas : réessayez une fois la connexion revenue."

// essaisDIci : sur une copie reliée, les essais lancés sans le serveur sont numérotés à partir d'ici. Leur
// suite reste ici, et celle d'un essai du serveur ne vise jamais l'un d'eux.
const essaisDIci = 1 << 40

func essaiDuChemin(r *http.Request) int64 { id, _ := idDe(r); return id }

func essaiDuCorps(r *http.Request) int64 {
	var x struct {
		Essai int64 `json:"essai"`
	}
	_ = json.Unmarshal(garderCorps(r), &x)
	return x.Essai
}

// suiteDirecte : desDirect pour un essai qui commence ; sa suite va là où il a été lancé, et nulle part
// ailleurs si le serveur ne répond pas.
func (s *Serveur) suiteDirecte(essai func(*http.Request) int64, local http.HandlerFunc) http.HandlerFunc {
	debut, serveur := s.desDirect(local), s.parServeurMsg(local, false, msgTestsServeur)
	return func(w http.ResponseWriter, r *http.Request) {
		switch id := essai(r); {
		case id == 0:
			debut(w, r)
		case id >= essaisDIci:
			local(w, r)
		default:
			serveur(w, r)
		}
	}
}

// routesEssaisJoueurs : lancer un test pour son PJ, et lire ceux que le MJ demande. pj : le contrôle du PJ
// (celui du compte sur un serveur, celui qu'on a choisi à la maison).
func (s *Serveur) routesEssaisJoueurs(m *http.ServeMux, pj func(http.ResponseWriter, *http.Request) (store.Entite, bool)) {
	m.HandleFunc("GET /api/joueur/tests", s.demandesJoueur)
	m.HandleFunc("POST /api/joueur/pj/{id}/test", s.testerJoueur(pj))
}

// demandeEssai : un test à lancer (Test…), ou la suite d'un essai (Essai) : les dés gardés, une dépense.
type demandeEssai struct {
	Pj         int64           `json:"pj"`
	Test       string          `json:"test"`
	Competence string          `json:"competence"`
	Carac      string          `json:"carac"`
	Valeur     json.RawMessage `json:"valeur"` // MJ : sans PJ, ou à la place de la sienne
	Nom        string          `json:"nom"`    // MJ : sans PJ, qui lance
	Difficulte int             `json:"difficulte"`
	Divers     int             `json:"divers"`
	Parametres map[string]int  `json:"parametres"`
	Variantes  []string        `json:"variantes"`
	Des        []int           `json:"des"`
	Cache      bool            `json:"cache"`
	Public     bool            `json:"public"` // MJ : la difficulté et les réglages se montrent à la table
	Demande    int64           `json:"demande"`

	Essai   int64  `json:"essai"`
	Fin     bool   `json:"fin"` // il ne dépense plus rien : ce que change le verdict s'applique
	Garde   []int  `json:"garde"`
	Depense string `json:"depense"`
	Montant int    `json:"montant"`
}

func (d *demandeEssai) verifier() error {
	if d.Divers < -999 || d.Divers > 999 || d.Difficulte < -9999 || d.Difficulte > 9999 || len(d.Parametres) > 20 || len(d.Variantes) > 50 || len(d.Des) > 200 || len(d.Garde) > 200 {
		return store.ErrValidation{Msg: "Réglages du test hors limites."}
	}
	return nil
}

func (s *Serveur) testerMJ(w http.ResponseWriter, r *http.Request) {
	if !s.jetPermis(w, r) {
		return
	}
	var in demandeEssai
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	var pj *store.Entite
	if in.Pj != 0 {
		e, err := s.store.Lire(in.Pj)
		if err != nil || e.Type != "pj" || e.Archive {
			erreurStore(w, store.ErrIntrouvable)
			return
		}
		pj = &e
	}
	s.tester(w, r, pj, in, true)
}

// testerJoueur : un joueur lance pour son PJ, à la même fréquence que les dés, en public.
func (s *Serveur) testerJoueur(pj func(http.ResponseWriter, *http.Request) (store.Entite, bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.jetPermis(w, r) {
			return
		}
		var in demandeEssai
		if err := lireJSON(r, &in); err != nil {
			erreurStore(w, err)
			return
		}
		e, ok := pj(w, r)
		if !ok || refusHorsJeu(w, e) {
			return
		}
		// ni valeur, ni difficulté, ni nom, ni jet caché : ils sont au MJ
		in.Valeur, in.Difficulte, in.Nom, in.Cache = nil, 0, "", false
		s.tester(w, r, &e, in, false)
	}
}

func (s *Serveur) tester(w http.ResponseWriter, r *http.Request, pj *store.Entite, in demandeEssai, mj bool) {
	refus := func(err error) {
		if mj {
			erreur(w, 422, err.Error())
			return
		}
		msg := err.Error()
		if c := s.cachesDe(s.store.Pack().Pack); c.nomme(msg) || c.cite(msg) {
			msg = msgReserve
		}
		erreur(w, 422, msg)
	}
	if err := in.verifier(); err != nil {
		refus(err)
		return
	}
	s.essais.mu.Lock()
	defer s.essais.mu.Unlock()
	if in.Essai != 0 {
		s.suivreEssai(w, r, pj, in, mj, refus)
		return
	}
	x := &essai{mj: mj, cache: in.Cache, qui: "MJ"}
	a := combat.Action{Type: "test", Test: in.Test, Competence: in.Competence, Carac: in.Carac, Valeur: in.Valeur, Difficulte: in.Difficulte,
		Divers: in.Divers, Parametres: in.Parametres, Variantes: in.Variantes, Des: in.Des}
	if in.Demande != 0 && !mj {
		d := s.essais.demande(in.Demande)
		if d == nil || !slices.Contains(d.Pj, pj.ID) || slices.Contains(d.Faits, pj.ID) {
			erreur(w, 404, "Le MJ n'attend plus ce test.")
			return
		}
		if !d.Public && (len(d.Parametres) > 0 || len(d.Variantes) > 0) && len(in.Des) > 0 {
			// le nombre de dés attendus dirait ce que le MJ garde pour lui
			erreur(w, 422, "Le MJ a réglé ce test sans le montrer : laissez l'application lancer les dés.")
			return
		}
		x.demande = d
		a.Test, a.Competence, a.Carac, a.Difficulte, a.Divers, a.Parametres, a.Variantes = d.Test, d.Competence, d.Carac, d.Difficulte, d.Divers, d.Parametres, d.Variantes
	}
	if mj && (in.Public || in.Difficulte != 0 || in.Divers != 0 || len(in.Parametres) > 0 || len(in.Variantes) > 0) {
		x.demande = &demandeTest{Difficulte: in.Difficulte, Divers: in.Divers, Parametres: in.Parametres, Variantes: in.Variantes, Public: in.Public}
	}
	c, err := s.combattantDuTest(pj, in.Nom)
	if err != nil {
		refus(err)
		return
	}
	if !mj {
		if err := s.testMontrable(a); err != nil {
			refus(err)
			return
		}
	} else if s.testMontrable(a) != nil {
		x.cache = true // la table ne connaît pas cette compétence
	}
	x.st = combat.NouveauDe("test", []*combat.Combattant{c}, s.reglesCombat(), true) // sans combat, pas d'initiative
	if pj != nil {
		x.pj, x.qui = pj.ID, pj.Nom
	} else if in.Nom != "" {
		x.qui = libelleJet(in.Nom)
	}
	a.ID = c.ID
	if err := x.st.Appliquer(a); err != nil {
		if !mj && x.demande != nil && !x.demande.Public {
			erreur(w, 422, "Ce test ne peut pas se lancer : voyez avec le MJ.")
			return
		}
		refus(err)
		return
	}
	s.essais.dernier++
	x.id = s.essais.dernier
	if s.estRelie() {
		x.id += essaisDIci
	}
	if s.essais.essais = append(s.essais.essais, x); len(s.essais.essais) > essaisGardes {
		s.essais.essais = slices.Clone(s.essais.essais[1:])
	}
	if x.demande != nil && !mj {
		x.demande.Faits = append(x.demande.Faits, pj.ID)
	}
	s.rendreEssai(w, r, pj, x)
}

// combattantDuTest : le PJ, avec ce que dit sa feuille ; sans PJ, un inconnu dont le MJ donne la valeur.
func (s *Serveur) combattantDuTest(pj *store.Entite, nom string) (*combat.Combattant, error) {
	if pj == nil {
		if nom = libelleJet(nom); nom == "" {
			nom = "MJ"
		}
		return combat.DepuisFiche(combat.FicheCombat{Nom: nom, Pv: 1}, "", "", "allie"), nil
	}
	f, _, existe, err := s.feuilleDe(*pj)
	if err != nil {
		return nil, err
	}
	if !existe {
		return nil, combat.ErrAction(pj.Nom + " n'a pas encore de feuille de personnage.")
	}
	return combat.DepuisFiche(s.ficheDePJ(*pj, f), "pj", "", "pj"), nil
}

// testMontrable refuse à un joueur un test sur une compétence qu'il ne voit pas.
func (s *Serveur) testMontrable(a combat.Action) error {
	p := s.store.Pack().Pack
	if p == nil {
		return combat.ErrAction("Cet univers n'a pas de pack système : il n'a pas de test.")
	}
	connue := slices.ContainsFunc(p.Competences, func(x pack.Competence) bool { return x.Cle == a.Competence })
	if connue && s.cachesDe(p).tue("comp."+a.Competence) {
		return combat.ErrAction(msgReserve)
	}
	return nil
}

// suivreEssai : les dés gardés ou une dépense, sur un essai déjà lancé par la même personne.
func (s *Serveur) suivreEssai(w http.ResponseWriter, r *http.Request, pj *store.Entite, in demandeEssai, mj bool, refus func(error)) {
	x := s.essais.essai(in.Essai)
	if x == nil || x.mj != mj || !mj && (pj == nil || x.pj != pj.ID) {
		erreur(w, 404, "Ce test n'est plus là : relancez-le.")
		return
	}
	if mj && x.pj != 0 && pj == nil {
		e, err := s.store.Lire(x.pj)
		if err != nil {
			erreurStore(w, err)
			return
		}
		pj = &e
	}
	avant, _ := json.Marshal(x.st)
	rendre := func() {
		var st combat.Etat
		_ = json.Unmarshal(avant, &st)
		st.Regler(s.reglesCombat())
		st.Normaliser()
		x.st = &st
	}
	a := combat.Action{Type: "choisir", Sur: "test", Garde: in.Garde, Des: in.Des}
	var cbt *combat.Combattant
	for _, c := range x.st.Cbts {
		cbt = c
	}
	ressources := map[string]combat.Compteur{}
	if in.Depense != "" {
		if x.passe || x.fini {
			refus(combat.ErrAction("Ce test est terminé : plus rien ne s'y dépense."))
			return
		}
		if msg := s.peutPayer(x, pj); msg != "" {
			refus(combat.ErrAction(msg))
			return
		}
		a = combat.Action{Type: "depense", Sur: "test", Cle: in.Depense, Montant: in.Montant}
		ressources = maps.Clone(cbt.Ressources)
	}
	if in.Fin {
		if x.st.Test.Jet.Jet.Attend() {
			refus(combat.ErrAction("Choisissez d'abord les dés gardés."))
			return
		}
		x.fini = true
		s.rendreEssai(w, r, pj, x)
		return
	}
	pv := cbt.Pv
	if err := x.st.Appliquer(a); err != nil {
		rendre()
		refus(err)
		return
	}
	if in.Depense != "" {
		// payé sur la feuille : c'est elle qui dit s'il en reste
		var paye []combat.EffetPret
		for k, n := range ressources {
			if e := cbt.Ressources[k].Actuel - n.Actuel; e != 0 {
				paye = append(paye, combat.EffetPret{Cle: k, Jauge: s.nomRessource(k), Valeur: e})
			}
		}
		if e := cbt.Pv - pv; e != 0 {
			vie := s.reglesCombat().Vie()
			paye = append(paye, combat.EffetPret{Cle: vie, Jauge: s.nomRessource(vie), Valeur: e})
		}
		if _, err := s.jaugesDuPJ(*pj, paye, "dépense sur un test", auteurDe(r), true); err != nil {
			rendre()
			refus(err)
			return
		}
	}
	s.rendreEssai(w, r, pj, x)
}

func (s *Serveur) nomRessource(cle string) string {
	if rg := s.regles(); rg != nil && rg.RessourceConnue(cle) {
		return rg.NomCible(cle)
	}
	return cle
}

// peutPayer : pourquoi une dépense ou un effet ne s'écrit pas tout de suite sur la feuille du PJ (vide : il
// s'écrit).
func (s *Serveur) peutPayer(x *essai, pj *store.Entite) string {
	switch {
	case pj == nil:
		return "Seul un PJ a de quoi payer."
	case s.enCombat(pj.ID):
		return pj.Nom + " est dans un combat en cours : ses jauges se changent depuis l'écran de combat."
	case !x.mj && !s.editionJoueurs():
		return "Les feuilles sont verrouillées par le MJ."
	case !x.mj && !s.verdictMontre(x): // le lui faire payer ou changer dirait le verdict
		return "Le MJ tranche ce test."
	}
	return ""
}

// enCombat : ce PJ se bat dans un combat qui n'est pas terminé.
func (s *Serveur) enCombat(pj int64) bool {
	docs, _ := s.store.ListerDocs(collCombats)
	for _, d := range docs {
		var st combat.Etat
		if json.Unmarshal(d.Data, &st) == nil && !st.Termine && participe(&st, pj) {
			return true
		}
	}
	return false
}

// verdictMontre : le joueur voit si son test est réussi. Pas quand le MJ garde la difficulté ou un réglage
// pour lui, ni quand personne n'a dit de difficulté à un jet qui la lit.
func (s *Serveur) verdictMontre(x *essai) bool {
	lue := slices.Contains(s.reglesCombat().NomsDuJet(x.st.Test.Jet.Jet.Jet), "difficulte")
	if x.demande == nil {
		return !lue
	}
	return x.demande.Public || !lue && !x.demande.regle()
}

// vues : ce que la table voit du test, et ce que le MJ en voit.
func (s *Serveur) vues(x *essai) (table, mj vueTest) {
	t := x.st.Test
	j := t.Jet
	total := j.Total
	mj = vueTest{Nom: j.NomTest, Sujet: j.NomCarac, Des: j.Jet.Des, AChoisir: j.Jet.AChoisir, Depenses: j.Depenses}
	if !j.Jet.Attend() {
		reussi := t.Reussi
		mj.Total, mj.Calc, mj.Seuil, mj.Palier, mj.Reussi, mj.Permises = &total, x.st.CalculDuTest(), j.Jet.Seuil, j.Palier, &reussi, t.Permises
		for _, r := range j.Jet.Resultats {
			mj.Resultats = append(mj.Resultats, r.Texte)
		}
	}
	table = mj
	lus := s.reglesCombat().NomsAvantVerdict(j.Jet.Jet)
	if x.demande != nil && !x.demande.Public && (x.demande.regle() || slices.Contains(lus, "difficulte")) {
		return vueTest{Nom: mj.Nom, Sujet: mj.Sujet, Juge: true}, mj
	}
	if !s.verdictMontre(x) && !j.Jet.Attend() {
		table.Seuil, table.Palier, table.Reussi, table.Permises, table.Juge = nil, "", nil, nil, true
		for _, n := range []string{"seuil", "marge", "reussi", "rang"} { // un résultat qui le dirait
			if slices.Contains(lus, n) {
				table.Resultats, table.Calc = nil, ""
			}
		}
	}
	// un jet qui lit une valeur réservée ne montre que son total : un résultat pourrait la recopier
	c := s.cachesDe(s.store.Pack().Pack)
	if c.cite(s.reglesCombat().NomsDuJet(j.Jet.Jet)...) {
		table.Calc, table.Seuil, table.Permises, table.Resultats = "", nil, nil, nil
		if !j.Jet.Attend() {
			table.Des = nil
		}
	}
	return table, mj
}

// effetsMontres : ce qui a changé sur la feuille, dit à la table ; rien quand le pack le calcule d'une
// valeur réservée (la jauge, elle, se lit sur la feuille).
func (s *Serveur) effetsMontres(faits []string) []string {
	p := s.store.Pack().Pack
	c := s.cachesDe(p)
	for _, e := range p.EffetsDesJets() {
		if c.cite(e.Valeur, e.Si) {
			return nil
		}
	}
	return faits
}

// rendreEssai répond à qui a lancé, et montre le test à la table une fois les dés choisis.
func (s *Serveur) rendreEssai(w http.ResponseWriter, r *http.Request, pj *store.Entite, x *essai) {
	t := x.st.Test
	if t.Jet.Jet.Attend() {
		table, mj := s.vues(x)
		if x.mj {
			table = mj
		}
		repondre(w, 200, map[string]any{"essai": x.id, "attend": true, "test": table})
		return
	}
	if !x.passe {
		x.effets = t.Effets
	}
	// tant qu'il peut dépenser, ce que change son verdict attend : il s'applique une seule fois
	peut := pj != nil && s.peutPayer(x, pj) == ""
	attend := len(x.effets) > 0 && !x.mj && peut && !x.fini && !x.passe && len(t.Permises) > 0
	if len(x.effets) > 0 && !x.mj && !attend && !x.passe && peut {
		var siens, autres []combat.EffetPret
		for _, e := range x.effets {
			if e.Reserve {
				autres = append(autres, e) // la réserve de la table est au MJ
			} else {
				siens = append(siens, e)
			}
		}
		if f, err := s.jaugesDuPJ(*pj, siens, "effets d'un test", auteurDe(r), false); err == nil {
			x.faits, x.effets, x.passe = f, autres, len(siens) > 0
		}
	}
	table, mj := s.vues(x)
	mj.Effets = x.faits
	table.Effets = s.effetsMontres(x.faits)
	j := jet{Qui: x.qui, Pj: x.pj, MJ: x.pj == 0, Cache: x.cache, Libelle: libelleJet(t.Jet.NomTest + " : " + t.Jet.NomCarac),
		Resultat: des.Resultat{Formule: t.Jet.NomTest, Detail: table.Calc}, Test: &table,
		Prive: &priveTest{Essai: x.id, Vue: mj, Effets: x.effets, Table: t.Table, Fait: len(x.effets) == 0}}
	if table.Total != nil {
		j.Resultat.Total = *table.Total
	} else {
		j.Resultat.SansTotal = true
	}
	j.Test.Permises = nil // à qui a lancé, pas à toute la table
	if x.jet == 0 {
		j = s.annoncerJet(j)
		x.jet = j.ID
	} else {
		j = s.corrigerJet(x.jet, j)
		x.jet = j.ID
	}
	if x.mj {
		repondre(w, 201, j)
		return
	}
	j.Prive = nil
	vu, _ := s.vues(x)
	vu.Effets = s.effetsMontres(x.faits)
	if !peut || x.fini || x.passe {
		vu.Permises = nil
	}
	// attend_fin : ce que change le verdict part quand il dit qu'il ne dépense plus ; propose : c'est au MJ
	repondre(w, 201, map[string]any{"essai": x.id, "jet": j, "test": vu, "attend_fin": attend, "propose": !attend && len(x.effets) > 0 && !vu.Juge})
}

// jaugesDuPJ ajoute ces valeurs aux jauges de la feuille, de 0 à leur maximum, et dit ce qui a changé.
// exact : refuse de descendre sous 0 (on ne paie pas ce qu'on n'a plus).
func (s *Serveur) jaugesDuPJ(e store.Entite, l []combat.EffetPret, action, auteur string, exact bool) ([]string, error) {
	if len(l) == 0 {
		return nil, nil
	}
	f, lue, existe, err := s.feuilleDe(e)
	if err != nil {
		return nil, err
	}
	if !existe {
		return nil, combat.ErrAction("Ce personnage n'a pas encore de feuille.")
	}
	var faits []string
	for _, x := range l {
		if f.Manque("ressource."+x.Cle+".max") || f.MaxDe(x.Cle) == 0 {
			if exact {
				return nil, combat.ErrAction("Il ne reste pas assez de " + x.Jauge + ".")
			}
			continue
		}
		if exact && f.ActuelDe(x.Cle)+x.Valeur < 0 {
			return nil, combat.ErrAction("Il ne reste pas assez de " + x.Jauge + ".")
		}
		if n := f.Changer(x.Cle, x.Valeur); n != 0 {
			faits = append(faits, fmt.Sprintf("%s %+d (%d / %d)", x.Jauge, n, f.ActuelDe(x.Cle), f.MaxDe(x.Cle)))
		}
	}
	if len(faits) == 0 {
		return nil, nil
	}
	s.deriver(e, f)
	if _, err := s.store.EcrireFeuilleNotee(e.ID, f.Stockage(), lue, action, strings.Join(faits, ", "), auteur); err != nil {
		return nil, err
	}
	s.joueurs.fiche(e.ID)
	return faits, nil
}

// effetsDuTest : le MJ applique ce que propose un test (jauges du PJ, réserves de la table).
func (s *Serveur) effetsDuTest(w http.ResponseWriter, r *http.Request) {
	id, _ := idDe(r)
	s.essais.mu.Lock()
	defer s.essais.mu.Unlock()
	x := s.essais.essai(id)
	if x == nil || len(x.effets) == 0 {
		erreur(w, 409, "Rien à appliquer sur ce test.")
		return
	}
	var siens []combat.EffetPret
	ecarts := map[string]int{}
	for _, e := range x.effets {
		if e.Reserve {
			ecarts[e.Cle] += e.Valeur
		} else {
			siens = append(siens, e)
		}
	}
	var faits []string
	if len(siens) > 0 {
		if x.pj == 0 {
			siens = nil // un inconnu n'a pas de feuille : rien à y changer
		} else {
			if s.enCombat(x.pj) {
				erreur(w, 409, x.qui+" est dans un combat en cours : changez ses jauges depuis l'écran de combat.")
				return
			}
			e, err := s.store.Lire(x.pj)
			if err != nil {
				erreurStore(w, err)
				return
			}
			if faits, err = s.jaugesDuPJ(e, siens, "effets d'un test", auteurDe(r), false); err != nil {
				erreurStore(w, err)
				return
			}
		}
	}
	s.changerReserves(ecarts, "test de "+x.qui, auteurDe(r))
	x.passe, x.effets, x.faits = true, nil, append(x.faits, faits...)
	j := s.jets.changer(x.jet, func(j *jet) {
		if j.Prive != nil {
			p := *j.Prive
			p.Fait, p.Vue.Effets = true, append(slices.Clone(p.Vue.Effets), faits...)
			j.Prive = &p
		}
	})
	repondre(w, 200, map[string]any{"jet": j, "effets": faits, "reserves": s.lesReserves(false)})
}

// ---------------------------------------------------------------- tests demandés

func (s *Serveur) demandesLire(w http.ResponseWriter, r *http.Request) {
	s.essais.mu.Lock()
	defer s.essais.mu.Unlock()
	l := []demandeTest{}
	for _, d := range s.essais.demandes {
		l = append(l, *d)
	}
	repondre(w, 200, map[string]any{"demandes": l})
}

func (s *Serveur) demanderTest(w http.ResponseWriter, r *http.Request) {
	var d demandeTest
	if err := lireJSON(r, &d); err != nil {
		erreurStore(w, err)
		return
	}
	d.Texte = strings.TrimSpace(d.Texte)
	if len(d.Pj) == 0 || len(d.Pj) > 50 || len([]rune(d.Texte)) > 200 {
		erreur(w, 422, "Choisissez au moins un PJ ; 200 caractères au plus pour le message.")
		return
	}
	in := demandeEssai{Divers: d.Divers, Difficulte: d.Difficulte, Parametres: d.Parametres, Variantes: d.Variantes}
	if err := in.verifier(); err != nil {
		erreurStore(w, err)
		return
	}
	rg := s.reglesCombat()
	i := slices.IndexFunc(rg.Pack.Tests, func(t pack.Test) bool { return t.Cle == d.Test })
	if i < 0 {
		erreur(w, 422, "Le pack système de cet univers n'a pas ce test.")
		return
	}
	k := slices.IndexFunc(rg.Pack.Jets, func(j pack.Jet) bool { return j.Cle == rg.Pack.Tests[i].Jet })
	if !d.Public && (d.regle() || slices.Contains(rg.NomsAvantVerdict(rg.Pack.Jets[k].Cle), "difficulte")) && rg.Pack.Jets[k].AuChoix() {
		erreur(w, 422, "Les joueurs choisissent leurs dés sur ce jet : rendez la difficulté et les réglages publics.")
		return
	}
	for _, id := range d.Pj {
		e, err := s.store.Lire(id)
		if err != nil || e.Type != "pj" || e.Archive || horsJeu(e) {
			erreur(w, 422, "Un de ces PJ n'est pas en jeu.")
			return
		}
		// tout ce qui rendrait le test impossible se dit au MJ, pas au joueur
		c, err := s.combattantDuTest(&e, "")
		if err == nil {
			a := combat.Action{Type: "test", ID: c.ID, Test: d.Test, Competence: d.Competence, Carac: d.Carac, Difficulte: d.Difficulte, Divers: d.Divers, Parametres: d.Parametres, Variantes: d.Variantes}
			if err = s.testMontrable(a); err == nil {
				err = combat.NouveauDe("test", []*combat.Combattant{c}, rg, true).Appliquer(a)
			}
		}
		if err != nil {
			erreur(w, 422, err.Error())
			return
		}
	}
	s.essais.mu.Lock()
	s.essais.dernier++
	d.ID, d.Faits = s.essais.dernier, []int64{}
	if s.essais.demandes = append(s.essais.demandes, &d); len(s.essais.demandes) > demandesGardes {
		s.essais.demandes = slices.Clone(s.essais.demandes[1:])
	}
	out := d
	s.essais.mu.Unlock()
	s.joueurs.envoyer(map[string]any{"type": "tests"}) // sans rien en dire : chacun relit les siens
	repondre(w, 201, out)
}

func (s *Serveur) retirerDemande(w http.ResponseWriter, r *http.Request) {
	id, _ := idDe(r)
	s.essais.mu.Lock()
	s.essais.demandes = slices.DeleteFunc(slices.Clone(s.essais.demandes), func(d *demandeTest) bool { return d.ID == id })
	s.essais.mu.Unlock()
	s.joueurs.envoyer(map[string]any{"type": "tests"})
	repondre(w, 200, map[string]any{"ok": true})
}

// demandeVue : un test demandé, tel que le joueur le lit.
type demandeVue struct {
	ID         int64          `json:"id"`
	Test       string         `json:"test"`
	Competence string         `json:"competence,omitempty"`
	Carac      string         `json:"carac,omitempty"`
	Texte      string         `json:"texte,omitempty"`
	Public     bool           `json:"public"`
	Difficulte int            `json:"difficulte,omitempty"`
	Divers     int            `json:"divers,omitempty"`
	Parametres map[string]int `json:"parametres,omitempty"`
	Variantes  []string       `json:"variantes,omitempty"`
}

// demandesJoueur : les tests que le MJ attend du PJ (celui du compte ; à la maison, ?pj=).
func (s *Serveur) demandesJoueur(w http.ResponseWriter, r *http.Request) {
	pj, restreint := s.pjDuCompte(r)
	if !restreint {
		pj = entierParam(r, "pj")
	}
	s.essais.mu.Lock()
	defer s.essais.mu.Unlock()
	l := []demandeVue{}
	for _, d := range s.essais.demandes {
		if pj == 0 || !slices.Contains(d.Pj, pj) || slices.Contains(d.Faits, pj) {
			continue
		}
		v := demandeVue{ID: d.ID, Test: d.Test, Competence: d.Competence, Carac: d.Carac, Texte: d.Texte, Public: d.Public}
		if d.Public {
			v.Difficulte, v.Divers, v.Parametres, v.Variantes = d.Difficulte, d.Divers, d.Parametres, d.Variantes
		}
		l = append(l, v)
	}
	tests, jets := s.testsMontres()
	repondre(w, 200, map[string]any{"demandes": l, "tests": tests, "jets": jets})
}

// testsMontres : les tests qu'un joueur peut lancer, et ce que leurs jets demandent de saisir (dés,
// paramètres, variantes), sans aucune formule.
func (s *Serveur) testsMontres() ([]combat.VueTest, []pack.Jet) {
	tests, out := []combat.VueTest{}, []pack.Jet{}
	p := s.store.Pack().Pack
	if p == nil {
		return tests, out
	}
	vus := s.filtre(p).vue.Tests
	nombre := func(f string) string { // un nombre écrit tel quel ; une formule se tait
		if _, err := strconv.Atoi(strings.TrimSpace(f)); err != nil {
			return ""
		}
		return f
	}
	garder := func(g *pack.Garder) *pack.Garder {
		if g == nil {
			return nil
		}
		return &pack.Garder{Quoi: g.Quoi, Nombre: nombre(g.Nombre)}
	}
	des := func(l []pack.De) (out []pack.De) {
		for _, d := range l {
			x := pack.De{Nombre: nombre(d.Nombre), Faces: nombre(d.Faces), De: d.De, Garder: garder(d.Garder)}
			if d.Explose != nil {
				x.Explose = &pack.Relance{Quand: d.Explose.Quand}
			}
			out = append(out, x)
		}
		return out
	}
	for _, t := range s.reglesCombat().Vue().Tests {
		if !slices.ContainsFunc(vus, func(x pack.Test) bool { return x.Cle == t.Cle }) {
			continue
		}
		t.Difficulte = false // elle est au MJ
		tests = append(tests, t)
		if slices.ContainsFunc(out, func(j pack.Jet) bool { return j.Cle == t.Jet }) {
			continue
		}
		j := p.Jets[slices.IndexFunc(p.Jets, func(j pack.Jet) bool { return j.Cle == t.Jet })]
		x := pack.Jet{Cle: j.Cle, Nom: j.Nom, Des: des(j.Des), Garder: garder(j.Garder), Saisie: j.Saisie}
		for _, y := range j.Parametres {
			x.Parametres = append(x.Parametres, pack.Parametre{Cle: y.Cle, Nom: y.Nom, Min: y.Min, Max: y.Max, Defaut: cmp.Or(nombre(y.Defaut), map[bool]string{true: "?"}[y.Defaut != ""])})
		}
		for _, y := range j.Variantes {
			x.Variantes = append(x.Variantes, pack.Variante{Cle: y.Cle, Nom: y.Nom, Des: des(y.Des), Garder: garder(y.Garder), Saisie: y.Saisie, Annule: y.Annule})
		}
		out = append(out, x)
	}
	return tests, out
}

// ---------------------------------------------------------------- tables

// vueTable : une ligne de table montrée à tous.
type vueTable struct {
	Nom   string `json:"nom"`
	Plage string `json:"plage"`
	Texte string `json:"texte"`
}

// tirerTable : le MJ lance une table du pack hors combat. Les joueurs n'en voient le résultat que si le
// pack la leur montre et que le jet n'est pas caché.
func (s *Serveur) tirerTable(w http.ResponseWriter, r *http.Request) {
	if !s.jetPermis(w, r) {
		return
	}
	var in struct {
		Divers int  `json:"divers"`
		Total  *int `json:"total"` // les vrais dés
		Cache  bool `json:"cache"`
	}
	if err := lireJSON(r, &in); err != nil {
		erreurStore(w, err)
		return
	}
	if in.Divers < -999 || in.Divers > 999 {
		erreur(w, 422, "Un modificateur de -999 à 999.")
		return
	}
	t, saut, err := s.reglesCombat().Tirer(r.PathValue("cle"), in.Divers, in.Total)
	if err != nil {
		erreur(w, 422, err.Error())
		return
	}
	montree := slices.ContainsFunc(s.reglesCombat().Pack.Tables, func(x pack.TableTirage) bool { return x.Cle == t.Table && x.Joueurs })
	j := s.annoncerJet(jet{Qui: "MJ", MJ: true, Cache: in.Cache || !montree, Libelle: libelleJet(t.Nom),
		Resultat: des.Resultat{Formule: t.Nom, Total: t.Total, Detail: t.Calc}, Table: &vueTable{t.Nom, t.Plage, t.Texte},
		Prive: &priveTest{Fait: true, Tirage: &t}})
	out := map[string]any{"jet": j, "tirage": t}
	if saut {
		out["avertissement"] = "Cette table a un modificateur qui dépend d'un combattant : ajoutez-le à la main."
	}
	repondre(w, 201, out)
}
