package fiches

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// Feuille de personnage d'un PJ : ses caractéristiques, ses ressources, ses compétences, ses
// attaques, ses voies. Elle complète la fiche du PJ, qui garde son nom, son joueur, son origine, son
// métier, son niveau et ses textes : rien n'est saisi deux fois.
//
// Le pack système de l'univers dit quelles valeurs elle a, leurs bornes, leur départ et leurs
// formules (derivees.go) ; ce qui se saisit est rangé dans des tables, par clé. Une clé que le pack ne
// connaît plus est gardée. Sans pack, les chiffres rangés restent, sans se calculer.

// Ressource : une jauge. Actuel nil : au maximum. Max : le maximum saisi, sans les bonus (0 quand le
// pack le calcule) ; le total est dans Valeurs.
type Ressource struct {
	Actuel *int `json:"actuel"`
	Max    int  `json:"max"`
}

// Competence : ce que le joueur remplit d'une compétence du pack.
type Competence struct {
	Points int  `json:"points,omitempty"`
	Coche  bool `json:"coche,omitempty"`
}

// CompetenceLibre : une compétence ajoutée sur la feuille ; Valeur est saisie.
type CompetenceLibre struct {
	Nom    string `json:"nom"`
	Valeur int    `json:"valeur"`
}

type Voie struct {
	Nom       string   `json:"nom"`
	Origine   string   `json:"origine"`
	Rang      int      `json:"rang"`
	Capacites []string `json:"capacites"`
	Ref       string   `json:"ref,omitempty"` // voie du fichier de profils et voies
}

type Feuille struct {
	Sexe           string `json:"sexe"`
	Age            string `json:"age"`
	TaillePhysique string `json:"taille_physique"`
	Poids          string `json:"poids"`
	Divinite       string `json:"divinite"`
	Langues        string `json:"langues"`
	// Carac, Ressources, Champs, Competences, Divers : ce qui se saisit, par clé du pack. Divers :
	// ce que le MJ ajoute à une valeur dérivée.
	Carac             Table                 `json:"carac"`
	Ressources        map[string]Ressource  `json:"ressources"`
	Champs            map[string]any        `json:"champs"`
	Competences       map[string]Competence `json:"competences,omitempty"`
	CompetencesLibres []CompetenceLibre     `json:"competences_libres,omitempty"`
	Divers            Table                 `json:"divers,omitempty"`
	// Valeurs : tout ce qui se calcule, bonus compris, sous le nom que cela a dans une formule
	// (derivees.go). Gardées avec la feuille pour se lire encore sans pack.
	Valeurs    Table     `json:"valeurs,omitempty"`
	Crit       int       `json:"crit"`
	Attaques   []Attaque `json:"attaques"`
	Voies      []Voie    `json:"voies"`
	Capacites  string    `json:"capacites"`
	Inventaire []Objet   `json:"inventaire"` // inventaire.go
	Bourse     Pieces    `json:"bourse"`
	Notes      string    `json:"notes"` // notes du MJ : jamais montrées au joueur
	// Utilisations : ce qui a été utilisé des capacités à utilisations comptées (par jour, par repos,
	// à remettre à zéro à la main ; celles « par combat » se comptent dans le combat), par CleCapacite.
	Utilisations map[string]Utilisation `json:"utilisations,omitempty"`
	// Niveaux : l'historique des montées de niveau (niveaux.go) ; PointsCapacite : les points de
	// capacité gardés pour le niveau suivant, quand les règles le permettent.
	Niveaux        []Montee `json:"niveaux,omitempty"`
	PointsCapacite int      `json:"points_capacite,omitempty"`
	// NiveauAccorde : le niveau que le MJ a accordé au PJ et que le joueur n'a pas encore pris
	// (0 : aucun) ; le joueur fait alors lui-même ses choix (PV, rangs) depuis sa page.
	NiveauAccorde int `json:"niveau_accorde,omitempty"`
	// Effets : ce que les capacités atteintes ajoutent (« A + b »), calculé à la lecture, jamais
	// rangé (Stockage).
	Effets *Effets `json:"effets,omitempty"`
	// EffetsActifs : les bonus et malus temporaires posés sur le PJ (effets_actifs.go), rangés.
	EffetsActifs []EffetActif `json:"effets_actifs,omitempty"`
	// Usages : les dernières utilisations d'objets et de capacités, pour les annuler (usages.go).
	Usages []Usage `json:"usages,omitempty"`
	// Propositions : les utilisations proposées par le joueur, en attente du MJ ou tranchées.
	Propositions []PropositionUsage `json:"propositions,omitempty"`

	// Erreurs : les formules qui n'ont pas pu se calculer (la valeur vaut 0), par valeur ; calculé.
	Erreurs map[string]string `json:"erreurs,omitempty"`

	// Resistances : celles que l'on saisit sur la feuille. ResistancesEffectives : avec celles des objets
	// portés, des effets et des capacités, calculées (jamais lues d'un écran, jamais rangées).
	Resistances           []modele.Resistance `json:"resistances,omitempty"`
	ResistancesEffectives []modele.Resistance `json:"resistances_effectives,omitempty"`

	// manque : les valeurs qui ne sont pas connues, faute de saisie (a_saisir.go) ; calculé
	manque        map[string]bool
	apports       Apports
	apportsConnus bool // false : feuille relue sans la bibliothèque (synchronisation, restauration)
}

// Apports : ce que les éléments de parcours du PJ donnent à sa feuille : les bonus des capacités
// atteintes, et les valeurs que son métier ou son origine posent sur des champs.
type Apports struct {
	Effets []EffetVoie
	Champs map[string]any
	// Avant : la feuille déjà rangée que celle-ci remplace (nil : une feuille neuve). Ce qui manque aux
	// deux reste à saisir : les valeurs de départ du pack ne sont que pour une feuille neuve.
	Avant *Feuille
	// Garder remet dans une feuille reçue d'un joueur ce qu'il n'en voit pas, sans le contrôler :
	// appelée entre le contrôle des valeurs reçues et le calcul (nil : rien à remettre).
	Garder func(*Feuille)
}

// Utilisation : combien de fois une capacité a servi depuis sa dernière remise à zéro, et quand
// celle-ci vient (jour, repos:<clé>, main).
type Utilisation struct {
	Par string `json:"par"`
	N   int    `json:"n"`
}

// CleCapacite : la clé d'une capacité dans Utilisations, tirée du nom de sa voie et de son rang.
func CleCapacite(voie string, rang int) string {
	return pack.Cle(voie) + "#" + strconv.Itoa(rang)
}

// RemettreAZero oublie les utilisations dont la période est l'une de celles données.
func (f *Feuille) RemettreAZero(pars ...string) int {
	n := 0
	for k, u := range f.Utilisations {
		if dans(pars, u.Par) {
			delete(f.Utilisations, k)
			n++
		}
	}
	return n
}

// EffetVoie : un bonus sur une cible. Il vient d'une capacité que le PJ a atteinte (sa formule, où
// Rang est le rang atteint dans la voie), d'un objet porté ou d'un effet actif (Valeur).
type EffetVoie struct {
	Cible    string
	Valeur   int
	Rang     int
	Capacite string
	Voie     string
	RangCapa int    // rang de la capacité dans sa voie
	Objet    string // ou : l'objet porté qui donne ce bonus (inventaire.go)
	Actif    int    // ou : l'effet actif (temporaire) qui le donne, et son origine
	Effet    string
	Reserve  bool // sa formule lit une valeur réservée au MJ : le joueur n'en voit pas le montant

	formule *formules.Formule
}

// Formule : le texte de la formule du bonus (vide : une valeur fixe).
func (e EffetVoie) Formule() string {
	if e.formule == nil {
		return ""
	}
	return e.formule.Texte()
}

// Effets : pour chaque valeur calculée, ce qu'elle vaut sans les bonus (Base), ce qu'ils ajoutent
// (Bonus, non nul), et le détail. Sources : les caractéristiques bonifiées dont dépend une valeur.
type Effets struct {
	Base    Table               `json:"base"`
	Bonus   Table               `json:"bonus"`
	Detail  []EffetDetail       `json:"detail"`
	Sources map[string][]string `json:"sources,omitempty"`
}

type EffetDetail struct {
	Cible    string `json:"cible"`
	Valeur   int    `json:"valeur"`
	Capacite string `json:"capacite"`
	Voie     string `json:"voie"`
	Rang     int    `json:"rang"`
	Objet    string `json:"objet,omitempty"`   // bonus d'un objet porté, et non d'une capacité
	Actif    int    `json:"actif,omitempty"`   // bonus d'un effet actif (temporaire) : son identifiant
	Effet    string `json:"effet,omitempty"`   // … et son origine
	Reserve  bool   `json:"reserve,omitempty"` // le montant vient d'une valeur réservée au MJ
}

func dans(liste []string, v string) bool {
	for _, x := range liste {
		if x == v {
			return true
		}
	}
	return false
}

// FeuilleNeuve : une feuille vierge, avec les valeurs de départ que donne le pack. Une ressource part
// pleine.
func FeuilleNeuve(rg *Regles) *Feuille {
	f := &Feuille{Crit: 0, Carac: Table{}, Ressources: map[string]Ressource{}, Champs: map[string]any{},
		Attaques: []Attaque{}, Voies: []Voie{}, Inventaire: []Objet{}}
	f.CompleterBourse(rg)
	if rg == nil {
		return f
	}
	for _, x := range rg.Pack.Caracteristiques {
		v := max(x.Defaut, x.Min)
		if x.Max > 0 {
			v = min(v, x.Max)
		}
		f.Carac[x.Cle] = v
	}
	for _, x := range rg.Pack.Ressources {
		r := Ressource{Max: x.Defaut}
		switch {
		case x.Max != "":
			r = Ressource{}
			if x.Depart != "max" {
				r.Actuel = new(int)
			}
		case x.Role == pack.RoleVie:
			r.Max = max(1, x.Defaut)
		default:
			n := x.Defaut
			r.Actuel = &n
		}
		f.Ressources[x.Cle] = r
	}
	// le défaut d'un champ ne se range pas : il passerait avant ce que donnent le métier ou l'origine
	return f
}

// CompleterBourse : chaque monnaie en vigueur est dans la bourse, à zéro au besoin (rg nil : sans
// pack).
func (f *Feuille) CompleterBourse(rg *Regles) {
	var p *pack.Pack
	if rg != nil {
		p = rg.Pack
	}
	f.Bourse = f.Bourse.Completer(pack.ClesMonnaies(p.LesMonnaies()))
}

// NormaliserFeuille valide une feuille et recalcule ses valeurs. niveau est celui de la fiche du PJ ;
// rg, les règles de l'univers (nil : aucune borne, rien ne se calcule) ; a, ce que donnent les
// éléments de parcours du PJ.
func NormaliserFeuille(raw []byte, niveau int, rg *Regles, a Apports) (*Feuille, error) {
	depart := rg
	if a.Avant != nil {
		depart = nil
	}
	f, err := lireFeuille(raw, depart)
	if err != nil {
		return nil, err
	}
	if a.Avant != nil {
		f.reprendre(rg, a.Avant)
	}
	f.CompleterBourse(rg)
	f.PrendreApports(a)
	if a.Garder != nil && rg.Chiffree() {
		for _, x := range rg.Pack.Champs {
			if x.MJ {
				delete(f.Champs, x.Cle)
			}
		}
	}
	if err := f.verifierChiffres(rg, a.Avant); err != nil {
		return nil, err
	}
	if a.Garder != nil {
		a.Garder(f)
	}
	if err := f.verifier(rg, rg.emplacements()); err != nil {
		return nil, err
	}
	f.Deriver(niveau, rg)
	return f, nil
}

// RelireFeuille : une feuille rangée, relue sans la contrôler contre le pack (les règles ont pu
// changer depuis), ni connaître ce que ses voies lui donnent. rg nil : ses chiffres restent tels
// qu'ils sont rangés.
func RelireFeuille(raw []byte, niveau int, rg *Regles) (*Feuille, error) {
	f, err := lireFeuille(raw, rg)
	if err != nil {
		return nil, err
	}
	if err := f.verifier(nil, nil); err != nil {
		return nil, err
	}
	f.Deriver(niveau, rg)
	return f, nil
}

func lireFeuille(raw []byte, rg *Regles) (*Feuille, error) {
	f := FeuilleNeuve(rg)
	f.Inventaire, f.Bourse = nil, nil // la bourse rangée ne se mêle pas à une bourse neuve
	if err := decoder(raw, f); err != nil {
		return nil, err
	}
	if f.Bourse == nil {
		f.Bourse = Pieces{}
	}
	if f.Carac == nil {
		f.Carac = Table{}
	}
	if f.Ressources == nil {
		f.Ressources = map[string]Ressource{}
	}
	if f.Champs == nil {
		f.Champs = map[string]any{}
	}
	return f, nil
}

// FigerChiffres : sans règles, les chiffres ne se saisissent pas : f garde ceux de la feuille d'avant.
func (f *Feuille) FigerChiffres(avant *Feuille) {
	if avant == nil {
		avant = FeuilleNeuve(nil)
	}
	f.Carac, f.Ressources, f.Champs, f.Competences = avant.Carac, avant.Ressources, avant.Champs, avant.Competences
	f.CompetencesLibres, f.Divers, f.Valeurs, f.Crit = avant.CompetencesLibres, avant.Divers, avant.Valeurs, avant.Crit
	f.Resistances = avant.Resistances
	f.Attaques = sansAttaquesObjets(slices.Clone(avant.Attaques))
}

// verifierChiffres : les valeurs saisies, dans les bornes du pack. Une clé qu'il ne connaît pas est
// gardée telle quelle. avant : la feuille remplacée (nil : une neuve) ; ce qui manque à une feuille
// rangée ne la refuse pas, il reste à saisir (ASaisir).
func (f *Feuille) verifierChiffres(rg *Regles, avant *Feuille) error {
	if !rg.Chiffree() {
		return nil
	}
	for _, x := range rg.Pack.Caracteristiques {
		v, ok := f.Carac[x.Cle]
		switch {
		case !ok && avant != nil:
		case x.Max > 0 && (v < x.Min || v > x.Max):
			return invalide("%s : entre %d et %d.", x.Nom, x.Min, x.Max)
		case v < x.Min:
			return invalide("%s : au moins %d.", x.Nom, x.Min)
		}
	}
	for _, x := range rg.Pack.Ressources {
		r, ok := f.Ressources[x.Cle]
		if avant != nil && (!ok || r.Max == 0 && f.absente(x) && avant.absente(x)) {
			continue
		}
		if x.Max != "" {
			r.Max = 0 // calculé
			f.Ressources[x.Cle] = r
			continue
		}
		if x.Role == pack.RoleVie && r.Max < 1 {
			return invalide("%s : au moins 1.", x.Nom)
		}
		if r.Max < 0 || (r.Actuel != nil && *r.Actuel < 0 && x.Role != pack.RoleVie) {
			return invalide("%s : ne peut pas être négatif.", x.Nom)
		}
	}
	for _, x := range rg.Pack.Champs {
		v, present := f.Champs[x.Cle]
		if !present || v == nil {
			delete(f.Champs, x.Cle)
			continue
		}
		if s, ok := v.(string); ok {
			s = strings.TrimSpace(s)
			if x.Genre == "de" {
				s = strings.ToLower(s)
			}
			v = s
		}
		v = valeurChamp(x.Genre, v)
		if err := f.verifierChamp(rg, x, v); err != nil {
			return err
		}
		f.Champs[x.Cle] = v
	}
	for _, x := range rg.Pack.Competences {
		if n := f.Competences[x.Cle].Points; n < -9999 || n > 9999 {
			return invalide("%s : entre −9999 et 9999.", x.Nom)
		}
	}
	return nil
}

func (f *Feuille) verifierChamp(rg *Regles, x pack.Champ, v any) error {
	switch n := v.(type) {
	case nil:
		return invalide("%s : valeur de genre « %s » attendue.", x.Nom, x.Genre)
	case int:
		switch {
		case x.Min != nil && n < *x.Min:
			return invalide("%s : au moins %d.", x.Nom, *x.Min)
		case x.Max != nil && n > *x.Max:
			return invalide("%s : %d au plus.", x.Nom, *x.Max)
		case n < -1_000_000 || n > 1_000_000:
			return invalide("%s : nombre trop grand.", x.Nom)
		}
	case string:
		connue := func() bool { _, ok := rg.place["carac."+n]; return ok }
		switch {
		case len([]rune(n)) > 2000:
			return invalide("%s : texte trop long.", x.Nom)
		case x.Genre == "texte" || (n == "" && (x.Genre != "de" || len(x.Options) == 0)):
		case len(x.Options) > 0 && !dans(x.Options, n):
			return invalide("%s : %s.", x.Nom, strings.Join(x.Options, ", "))
		case x.Genre == "de" && !desLus(n):
			return invalide("%s : un dé comme d8, ou plusieurs comme 2d6.", x.Nom)
		case x.Genre == "carac" && !connue():
			return invalide("%s : une caractéristique du pack.", x.Nom)
		}
	}
	return nil
}

// verifier : ce qui ne dépend pas des chiffres du pack. rg nil : la feuille est relue, ni ses types
// d'attaque ni ses origines ne sont contrôlés ; emplacements nil : ni ce qui est porté.
func (f *Feuille) verifier(rg *Regles, emplacements []pack.Emplacement) error {
	for _, n := range []int{len(f.Carac), len(f.Ressources), len(f.Champs), len(f.Competences), len(f.Divers), len(f.CompetencesLibres)} {
		if n > 2*pack.ClesMax {
			return invalide("trop de valeurs.")
		}
	}
	for _, cles := range [][]string{slices.Collect(maps.Keys(f.Carac)), slices.Collect(maps.Keys(f.Ressources)), slices.Collect(maps.Keys(f.Champs)),
		slices.Collect(maps.Keys(f.Competences)), slices.Collect(maps.Keys(f.Divers))} {
		for _, k := range cles {
			if !modele.CleValide(k) {
				return invalide("« %.40s » n'est pas une clé du pack (minuscules, chiffres et « _ »).", k)
			}
		}
	}
	for i := range f.CompetencesLibres {
		c := &f.CompetencesLibres[i]
		if c.Nom = strings.TrimSpace(c.Nom); c.Nom == "" || len([]rune(c.Nom)) > 120 || c.Valeur < -9999 || c.Valeur > 9999 {
			return invalide("competences_libres.%d : un nom de 1 à 120 caractères et une valeur.", i)
		}
	}
	haut := 1000
	if rg != nil && rg.critMax > 0 {
		haut = rg.critMax
	}
	if f.Crit < 0 || f.Crit == 1 || f.Crit > haut {
		return invalide("crit : 0 (le maximum du dé) ou de 2 à %d.", haut)
	}
	for _, n := range f.Bourse {
		if n < 0 {
			return invalide("la bourse ne peut pas être négative.")
		}
	}
	if err := f.Bourse.Forme(); err != nil {
		return invalide("bourse : %v.", err)
	}
	if f.Attaques = sansAttaquesObjets(f.Attaques); f.Attaques == nil {
		f.Attaques = []Attaque{}
	}
	if err := f.verifierInventaire(rg, emplacements); err != nil {
		return err
	}
	if len(f.Attaques) > 40 || len(f.Voies) > 40 {
		return invalide("trop d'attaques ou de voies.")
	}
	for i := range f.Attaques {
		a := &f.Attaques[i]
		if err := rg.typeAttaque(&a.Type); err != nil {
			return err
		}
		if strings.TrimSpace(a.Nom) == "" {
			a.Nom = "Attaque"
		}
		if err := modele.VerifierParts(a.TypeDegats, a.Parts); err != nil {
			return invalide("attaques.%d.%v.", i, err)
		}
		if err := modele.VerifierTables(a.Tables); err != nil {
			return invalide("attaques.%d.%v.", i, err)
		}
		if err := modele.VerifierValeursArme(a.ValeursArme); err != nil {
			return invalide("attaques.%d.%v.", i, err)
		}
		a.Zone = nil // les zones d'un PJ sont celles de ses capacités
		if a.BonusDm < -20 || a.BonusDm > 20 {
			return invalide("attaques.%d.bonus_dm : de -20 à +20.", i)
		}
	}
	if err := modele.VerifierResistances(f.Resistances); err != nil {
		return invalide("%v.", err)
	}
	if f.Voies == nil {
		f.Voies = []Voie{}
	}
	if err := f.verifierUsages(); err != nil {
		return err
	}
	if err := f.verifierPropositions(); err != nil {
		return err
	}
	if err := f.verifierEffetsActifs(); err != nil {
		return err
	}
	if err := f.verifierNiveaux(); err != nil {
		return err
	}
	if len(f.Utilisations) > 200 {
		return invalide("utilisations : trop de capacités.")
	}
	for k, u := range f.Utilisations {
		if u.N <= 0 || u.Par == "" || u.Par == "combat" {
			delete(f.Utilisations, k)
			continue
		}
		if len(k) > 160 || len(u.Par) > 80 || u.N > 999 {
			return invalide("utilisations.%s : invalide.", k)
		}
	}
	if len(f.Utilisations) == 0 {
		f.Utilisations = nil
	}
	for i := range f.Voies {
		v := &f.Voies[i]
		if rg != nil && len(rg.origines) > 0 {
			if v.Origine == "" {
				v.Origine = rg.origines[0]
			}
			if !dans(rg.origines, v.Origine) {
				return invalide("voies.%d.origine : %s.", i, strings.Join(rg.origines, ", "))
			}
		}
		if len(v.Capacites) > 20 {
			return invalide("voies.%d : trop de capacités.", i)
		}
		rangMax, fixe := rg.rangMax(v.Origine)
		if fixe { // une ligne par rang, même vide
			for len(v.Capacites) < rangMax {
				v.Capacites = append(v.Capacites, "")
			}
			v.Capacites = v.Capacites[:rangMax]
		}
		if v.Capacites == nil {
			v.Capacites = []string{}
		}
		if v.Rang < 0 || v.Rang > rangMax {
			return invalide("voies.%d.rang : entre 0 et %d.", i, rangMax)
		}
	}
	return nil
}

// typeAttaque : une attaque du pack ; vide, la première.
func (rg *Regles) typeAttaque(t *string) error {
	if !rg.Chiffree() || len(rg.Pack.Attaques) == 0 {
		return nil
	}
	if *t == "" {
		*t = rg.Pack.Attaques[0].Cle
	}
	if !modele.CleValide(*t) {
		return invalide("« %.40s » n'est pas la clé d'une attaque.", *t)
	}
	if !rg.AttaqueConnue(*t) {
		var l []string
		for _, a := range rg.Pack.Attaques {
			l = append(l, a.Cle)
		}
		return invalide("type d'attaque « %s » inconnu : %s.", *t, strings.Join(l, ", "))
	}
	return nil
}

// PrendreApports donne à la feuille ce que lui valent les éléments de parcours du PJ ; Deriver
// l'applique ensuite.
func (f *Feuille) PrendreApports(a Apports) {
	f.apports, f.apportsConnus = a, true
}

// termeDm : ce qu'une attaque ajoute à ses DM, et le nom de la valeur lue (« » : une formule).
type termeDm struct {
	Valeur  int
	Origine string
}

// degats : les DM d'une attaque, sa formule (Dm) augmentée de ce que le pack ajoute à ce type
// d'attaque (plus, nil : rien), de son bonus de DM et des effets actifs, et leur détail
// (« 1d8 + FOR (+2) + 1 »). Sans formule, rien.
func degats(a *Attaque, plus *termeDm, temp []BonusTemp) (string, string) {
	dm := strings.TrimSpace(a.Dm)
	if dm == "" {
		return "", ""
	}
	n, detail := a.BonusDm, dm
	if plus != nil {
		n += plus.Valeur
		if v := strings.Replace(fmt.Sprintf("%+d", plus.Valeur), "-", "−", 1); plus.Origine != "" {
			detail += fmt.Sprintf(" + %s (%s)", plus.Origine, v)
		} else if plus.Valeur != 0 {
			detail += " " + string([]rune(v)[0]) + " " + string([]rune(v)[1:])
		}
	}
	if b := a.BonusDm; b > 0 {
		detail += fmt.Sprintf(" + %d", b)
	} else if b < 0 {
		detail += fmt.Sprintf(" − %d", -b)
	}
	for _, x := range temp { // les effets actifs, à la fin
		n += x.Valeur
		detail += fmt.Sprintf(" %s %d %s", map[bool]string{true: "+", false: "−"}[x.Valeur >= 0], abs(x.Valeur), x.Origine)
	}
	total := dm
	if n != 0 {
		total = fmt.Sprintf("%s%+d", dm, n)
	}
	if detail == dm {
		return total, ""
	}
	return total, detail
}

// MaxDe : le maximum d'une ressource, bonus compris.
func (f *Feuille) MaxDe(cle string) int {
	if n, ok := f.Valeurs["ressource."+cle+".max"]; ok {
		return n
	}
	return f.Ressources[cle].Max
}

// ActuelDe : la valeur actuelle d'une ressource.
func (f *Feuille) ActuelDe(cle string) int {
	if a := f.Ressources[cle].Actuel; a != nil {
		return *a
	}
	return f.MaxDe(cle)
}

// Changer ajoute v à la valeur actuelle d'une ressource, bornée de 0 à son maximum, et renvoie ce qui
// a vraiment changé. La feuille est dérivée (maximums connus).
func (f *Feuille) Changer(cle string, v int) int {
	avant := f.ActuelDe(cle)
	n := max(0, avant+v)
	switch _, ok := f.Ressources[cle]; {
	case !f.manque["ressource."+cle+".max"]:
		n = min(n, f.MaxDe(cle))
	case !ok || f.Ressources[cle].Actuel == nil:
		return 0 // jamais saisie : ni son maximum ni ce qu'il en reste ne sont connus
	}
	f.Fixer(cle, &n)
	return n - avant
}

// Fixer donne sa valeur actuelle à une ressource (nil : pleine).
func (f *Feuille) Fixer(cle string, n *int) {
	r := f.Ressources[cle]
	r.Actuel = n
	f.Ressources[cle] = r
}

// Stockage : la feuille telle qu'elle se range, sans ce que la bibliothèque et les objets portés y
// ajoutent.
func (f Feuille) Stockage() []byte {
	f.Effets, f.Erreurs, f.ResistancesEffectives = nil, nil, nil
	f.Attaques = sansAttaquesObjets(slices.Clone(f.Attaques))
	for i := range f.Attaques {
		a := &f.Attaques[i]
		a.DmTotal, a.DmDetail, a.BonusTemp, a.DmTemp, a.Temp, a.Indisponible, a.Zone = "", "", 0, 0, nil, false, nil
	}
	return f.JSON()
}

// PourJoueur renvoie la feuille telle que le joueur la voit : sans les notes du MJ.
func (f Feuille) PourJoueur() Feuille {
	f.Notes = ""
	f.Ressources = maps.Clone(f.Ressources) // recalculée ensuite, sans toucher à l'originale
	// un effet caché : ni son nom, ni d'où il vient, ni qui l'a posé (à recalculer ensuite pour les
	// textes dérivés : détail des effets, attaques)
	f.EffetsActifs = slices.Clone(f.EffetsActifs)
	for i, e := range f.EffetsActifs {
		if e.Cache {
			e.Origine, e.Source, e.Par = NomCache, "", ""
			f.EffetsActifs[i] = e
		}
	}
	// les effets d'avant un cumul ne servent qu'à l'annulation, que le joueur ne fait pas : ils
	// nommeraient un effet caché
	f.Usages = slices.Clone(f.Usages)
	for i := range f.Usages {
		f.Usages[i].Remplaces = nil
	}
	return f
}

// JSON de la feuille.
func (f *Feuille) JSON() []byte {
	b, _ := json.Marshal(f)
	return b
}
