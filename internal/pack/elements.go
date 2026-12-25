package pack

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Tchyze/cof_dm/internal/des"
	"github.com/Tchyze/cof_dm/internal/formules"
	"github.com/Tchyze/cof_dm/internal/modele"
)

// Étiquette d'un élément : une simple marque pour trier et filtrer, qui ne verrouille rien. Sans
// étiquette, un élément qui a une référence est officiel, les autres sont maison.
const (
	Officielle = "officielle"
	Maison     = "maison"
)

// Parcours : les types (profils, classes, carrières…) et leurs éléments.
type Parcours struct {
	Types    []TypeParcours `json:"types,omitempty"`
	Elements []Element      `json:"elements,omitempty"`
}

// TypeParcours : ChampPJ désigne le champ de la fiche PJ qu'il remplit (origine ou metier).
type TypeParcours struct {
	Cle       string `json:"cle"`
	Nom       string `json:"nom"`
	Pluriel   string `json:"pluriel,omitempty"`
	RangMax   int    `json:"rang_max,omitempty"`
	Plusieurs bool   `json:"plusieurs,omitempty"`
	Affichage string `json:"affichage,omitempty"` // grille, liste (défaut) ou texte
	ChampPJ   string `json:"champ_pj,omitempty"`
	// Origine : la clé du type est une origine des voies d'une feuille (cout_rang la lit).
	Origine bool `json:"origine,omitempty"`
}

// Element : un profil, une voie, une classe… Liens désigne d'autres éléments (« type:ref » ou
// « type:nom »). Champs donne les valeurs qu'il propose pour des champs de la feuille ;
// Modificateurs, ceux de caractéristiques montrés à la création (jamais ajoutés d'office).
type Element struct {
	ID            int64          `json:"id,omitempty"` // donné à la lecture depuis l'univers
	Type          string         `json:"type"`
	Ref           string         `json:"ref,omitempty"`
	Nom           string         `json:"nom"`
	Etiquette     string         `json:"etiquette,omitempty"`
	Liens         []string       `json:"liens,omitempty"`
	Description   string         `json:"description,omitempty"`
	Infos         []Info         `json:"infos,omitempty"` // mentions libres (prérequis, équipement…)
	Rangs         []Rang         `json:"rangs,omitempty"`
	Champs        map[string]any `json:"champs,omitempty"`
	Modificateurs map[string]int `json:"modificateurs,omitempty"`
	Livre         string         `json:"livre,omitempty"`
	Page          int            `json:"page,omitempty"`
}

// Info : une mention d'un élément, sous le nom que le pack lui donne.
type Info struct {
	Nom   string `json:"nom"`
	Texte string `json:"texte"`
}

// Rang d'un élément : une capacité.
type Rang struct {
	Nom          string        `json:"nom,omitempty"`
	Texte        string        `json:"texte,omitempty"`
	Limitee      bool          `json:"limitee,omitempty"`
	Sort         bool          `json:"sort,omitempty"`
	Bonus        []Bonus       `json:"bonus,omitempty"`
	Action       *Action       `json:"action,omitempty"`
	Utilisations *Utilisations `json:"utilisations,omitempty"`
	Effet        *Effet        `json:"effet,omitempty"`
}

// Action : ce qu'une capacité active préremplit en combat ; le MJ valide toujours.
type Action struct {
	Genre   string         `json:"genre,omitempty"`   // sort, attaque, soin, etat, autre
	Cout    map[string]int `json:"cout,omitempty"`    // par ressource
	Attaque string         `json:"attaque,omitempty"` // clé d'une attaque (vide : pas de jet)
	Bonus   int            `json:"bonus,omitempty"`
	Degats  string         `json:"degats,omitempty"` // formule de dés
	Soin    string         `json:"soin,omitempty"`   // formule de dés
	Etat    string         `json:"etat,omitempty"`   // clé d'un état de combat
	// TypeDegats : le type des dégâts (« degats ») ; Parts : les dégâts en plus.
	TypeDegats string              `json:"type_degats,omitempty"`
	Parts      []modele.PartDegats `json:"parts,omitempty"`
	// Zone : la capacité vise plusieurs combattants à la fois (absente : un seul).
	Zone *modele.Zone `json:"zone,omitempty"`
}

// Utilisations : « Fois fois par » combat, jour, repos (« repos:<clé> ») ou remise à zéro à la main.
type Utilisations struct {
	Fois int    `json:"fois"`
	Par  string `json:"par"`
}

// Effet : ce que fait une capacité quand le PJ l'utilise.
type Effet struct {
	Immediat  []Immediat `json:"immediat,omitempty"`
	Bonus     []Bonus    `json:"bonus,omitempty"`
	Recurrent *Immediat  `json:"recurrent,omitempty"`
	Duree     *Duree     `json:"duree,omitempty"`
}

// Immediat : une ressource rendue (ou perdue), une valeur fixe ou une formule de dés.
type Immediat struct {
	Cible   string `json:"cible"` // clé d'une ressource
	Formule string `json:"formule"`
	Perte   bool   `json:"perte,omitempty"`
}

// Duree d'un effet : rounds, combat, repos (Repos : la clé d'un repos, vide pour tous), jour, main.
type Duree struct {
	Genre  string `json:"genre"`
	Rounds int    `json:"rounds,omitempty"`
	Repos  string `json:"repos,omitempty"`
}

var sansAccents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "ù", "u", "û", "u", "ü", "u", "ú", "u",
	"ÿ", "y", "œ", "oe", "æ", "ae",
)

// Cle : nom sans accents ni majuscules, pour rapprocher deux écritures d'un même nom.
func Cle(s string) string {
	var b strings.Builder
	for _, r := range sansAccents.Replace(strings.ToLower(strings.TrimSpace(s))) {
		if unicode.IsSpace(r) || r == '\'' || r == '’' || r == '-' || r == ',' {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Ident : ce qui reconnaît un élément d'un fichier à l'autre : son type, puis sa référence ou à
// défaut son nom.
func (e *Element) Ident() string {
	if e.Ref != "" {
		return e.Type + " ref:" + e.Ref
	}
	return e.Type + " nom:" + Cle(e.Nom)
}

func (v *validation) parcours() {
	x := v.p.Parcours
	if x == nil {
		return
	}
	for i := range x.Types {
		t, ou := &x.Types[i], joindre("parcours.types", i)
		v.nom(ou+".nom", &t.Nom)
		v.court(ou+".pluriel", t.Pluriel)
		if t.RangMax < 0 || t.RangMax > RangsMax {
			v.echec(ou+".rang_max", "de 0 à %d", RangsMax)
		}
		if t.Affichage == "" {
			t.Affichage = "liste"
		}
		v.choix(ou+".affichage", t.Affichage, "grille", "liste", "texte")
		v.choix(ou+".champ_pj", t.ChampPJ, "", "origine", "metier")
		if t.Origine && t.ChampPJ != "" {
			v.echec(ou+".origine", "un type qui remplit un champ de la fiche n'est pas une origine de voie")
		}
	}
	v.taille("parcours.elements", len(x.Elements), ElementsMax)
	vus := map[string]bool{}
	for i := range x.Elements {
		if v.err != nil {
			return
		}
		e, ou := &x.Elements[i], joindre("parcours.elements", i)
		v.element(ou, e)
		if vus[e.Ident()] {
			v.echec(ou, "élément « %.80s » en double (même référence, ou même nom sans référence)", e.Nom)
		}
		vus[e.Ident()] = true
	}
}

func (v *validation) element(ou string, e *Element) {
	v.nom(joindre(ou, "nom"), &e.Nom)
	v.court(joindre(ou, "ref"), e.Ref)
	v.court(joindre(ou, "livre"), e.Livre)
	rangMax := RangsMax
	if j, ok := v.types[e.Type]; !ok && aTrou(v.types) {
	} else if !ok {
		v.attendre(joindre(ou, "type"), clesDe(v.types), "type de parcours « %.40s » inconnu(e)", e.Type)
	} else if n := v.p.Parcours.Types[j].RangMax; n > 0 {
		rangMax = n
	}
	switch e.Etiquette {
	case "":
		e.Etiquette = Maison
		if e.Ref != "" {
			e.Etiquette = Officielle
		}
	case Officielle, Maison:
	default:
		v.echec(joindre(ou, "etiquette"), "officielle ou maison")
	}
	v.taille(joindre(ou, "liens"), len(e.Liens), ClesMax)
	for i, l := range e.Liens {
		c := joindre(joindre(ou, "liens"), i)
		t, cible, ok := strings.Cut(l, ":")
		if !ok || cible == "" {
			v.echec(c, "« type:référence » attendu")
		}
		v.connu(c, t, v.types, "type de parcours")
		v.court(c, l)
	}
	v.taille(joindre(ou, "infos"), len(e.Infos), 20)
	for i := range e.Infos {
		v.nom(joindre(joindre(ou, "infos"), i)+".nom", &e.Infos[i].Nom)
	}
	v.taille(joindre(ou, "champs"), len(e.Champs), ClesMax)
	for _, k := range slices.Sorted(maps.Keys(e.Champs)) {
		c := joindre(joindre(ou, "champs"), k)
		if j, ok := v.champs[k]; ok {
			v.valeurChamp(c, v.p.Champs[j], e.Champs[k])
		} else if v.inconnu(v.champs, k) {
			v.attendre(c, clesDe(v.champs), "champ inconnu de la feuille")
		}
	}
	v.taille(joindre(ou, "modificateurs"), len(e.Modificateurs), ClesMax)
	for _, k := range slices.Sorted(maps.Keys(e.Modificateurs)) {
		v.connu(joindre(joindre(ou, "modificateurs"), k), k, v.caracs, "caractéristique")
	}
	v.taille(joindre(ou, "rangs"), len(e.Rangs), rangMax)
	for i := range e.Rangs {
		if v.err != nil {
			return
		}
		v.unRang(joindre(joindre(ou, "rangs"), i), &e.Rangs[i])
	}
}

func (v *validation) unRang(ou string, r *Rang) {
	v.court(ou+".nom", r.Nom)
	v.bonus(ou+".bonus", r.Bonus, nil)
	if a := r.Action; a != nil {
		if a.Genre == "" && len(a.Cout) == 0 && a.Attaque == "" && a.Bonus == 0 && a.Degats == "" && a.Soin == "" && a.Etat == "" && a.TypeDegats == "" && len(a.Parts) == 0 && a.Zone == nil {
			r.Action = nil // « action »: {} : comme absente
		} else {
			v.action(ou+".action", a)
		}
	}
	if u := r.Utilisations; u != nil {
		par := u.Par
		if cle, ok := strings.CutPrefix(par, "repos:"); ok {
			v.connu(ou+".utilisations.par", cle, v.repos, "repos")
			par = "repos"
		}
		v.choix(ou+".utilisations.par", par, "combat", "jour", "repos", "main")
		if u.Fois < 1 || u.Fois > 99 {
			v.echec(ou+".utilisations.fois", "entre 1 et 99")
		}
	}
	if x := r.Effet; x != nil {
		c := ou + ".effet"
		v.taille(c+".immediat", len(x.Immediat), 20)
		for i, m := range x.Immediat {
			v.immediat(joindre(c+".immediat", i), m)
		}
		v.effet = true
		v.bonus(c+".bonus", x.Bonus, nil)
		v.effet = false
		if x.Recurrent != nil {
			v.immediat(c+".recurrent", *x.Recurrent)
		}
		if d := x.Duree; d != nil {
			v.choix(c+".duree.genre", d.Genre, "rounds", "combat", "repos", "jour", "main")
			if d.Rounds < 0 || d.Rounds > 1000 || (d.Genre == "rounds") != (d.Rounds > 0) {
				v.echec(c+".duree.rounds", "de 1 à 1000, pour le genre « rounds » seulement")
			}
			if d.Repos != "" {
				v.connu(c+".duree.repos", d.Repos, v.repos, "repos")
			}
		}
	}
}

func (v *validation) action(ou string, a *Action) {
	v.choix(ou+".genre", a.Genre, "sort", "attaque", "soin", "etat", "autre")
	v.taille(ou+".cout", len(a.Cout), ClesMax)
	for _, k := range slices.Sorted(maps.Keys(a.Cout)) {
		v.connu(joindre(ou+".cout", k), k, v.ressources, "ressource")
		if a.Cout[k] < 0 || a.Cout[k] > 1000 {
			v.echec(joindre(ou+".cout", k), "de 0 à 1000")
		}
	}
	if a.Attaque != "" {
		v.connu(ou+".attaque", a.Attaque, v.attaques, "attaque")
	}
	if a.Bonus < -1000 || a.Bonus > 1000 {
		v.echec(ou+".bonus", "de −1000 à 1000")
	}
	for _, d := range []struct{ nom, f string }{{"degats", a.Degats}, {"soin", a.Soin}} {
		if d.f != "" {
			v.des(ou+"."+d.nom, d.f)
		}
	}
	v.typeDegats(ou+".type_degats", a.TypeDegats)
	v.taille(ou+".parts", len(a.Parts), modele.PartsMax)
	for i, x := range a.Parts {
		o := joindre(ou+".parts", i)
		v.obligatoire(o+".dm", x.Dm)
		v.des(o+".dm", x.Dm)
		v.typeDegats(o+".type_degats", x.TypeDegats)
	}
	if a.Etat != "" {
		v.connu(ou+".etat", a.Etat, v.etats, "état")
	}
	v.zone(ou+".zone", a.Zone)
}

func (v *validation) immediat(ou string, m Immediat) {
	v.connu(ou+".cible", m.Cible, v.ressources, "ressource")
	v.des(ou+".formule", m.Formule)
}

// des : un nombre ou une formule de dés d'internal/des.
func (v *validation) des(ou, f string) {
	if n, err := strconv.Atoi(f); err == nil && n >= 0 && n <= nombreAbsMax {
		return
	}
	if err := v.jeu.Verifier(f, des.Table); err != nil {
		v.echecDes(ou, f, err)
	} else if _, err := v.jeu.Lancer(f); err != nil {
		v.echecDes(ou, f, err)
	}
}

// NormaliserElement valide un élément seul (rangé un par un dans l'univers) contre le pack et le
// renvoie tel qu'il se range, sans identifiant.
func (p *Pack) NormaliserElement(data []byte) ([]byte, error) { return p.Normaliseur()(data) }

// Normaliseur : NormaliserElement, les tables du pack préparées une fois pour plusieurs éléments.
// La fonction rendue ne sert pas à deux goroutines à la fois.
func (p *Pack) Normaliseur() func([]byte) ([]byte, error) {
	verifier := p.verificateur()
	return func(data []byte) ([]byte, error) { return normaliserElement(data, verifier) }
}

func normaliserElement(data []byte, verifier func(*Element) error) ([]byte, error) {
	if len(data) > TailleElem {
		return nil, fmt.Errorf("élément trop gros (%d Ko au plus)", TailleElem>>10)
	}
	brut, data, err := generique(data, false)
	if err != nil {
		return nil, err
	}
	e := &Element{}
	if err := decoder(data, brut, e, ""); err != nil {
		return nil, err
	}
	if err := verifier(e); err != nil {
		return nil, err
	}
	e.ID = 0
	return json.Marshal(e)
}

// verificateur prépare une fois les tables du pack, qui n'est pas modifié, et rend la validation
// d'un élément.
func (p *Pack) verificateur() func(*Element) error {
	v := &validation{p: p, trous: map[string]bool{}, prog: map[string]*formules.Formule{}}
	v.cles()
	v.portees()
	defaut := v.err
	return func(e *Element) error {
		if defaut != nil {
			return defaut
		}
		v.err, v.nb = nil, 0
		clear(v.prog)
		v.element("", e)
		return v.err
	}
}

// LireElement lit strictement un élément seul, sans pack : ce qu'un échange ou une restauration
// vérifie avant que le pack assemblé le soit.
func LireElement(data []byte) (*Element, error) { return lireElement(data, false) }

// LireElementRange : comme LireElement, pour un élément déjà rangé (voir LireRange).
func LireElementRange(data []byte) (*Element, error) { return lireElement(data, true) }

func lireElement(data []byte, nettoyer bool) (*Element, error) {
	if len(data) > TailleElem {
		return nil, fmt.Errorf("élément trop gros (%d Ko au plus)", TailleElem>>10)
	}
	brut, data, err := generique(data, nettoyer)
	if err != nil {
		return nil, err
	}
	e := &Element{}
	if err := decoder(data, brut, e, ""); err != nil {
		return nil, err
	}
	if e.Type == "" || strings.TrimSpace(e.Nom) == "" {
		return nil, fmt.Errorf("élément sans type ou sans nom")
	}
	return e, nil
}

// SansElements : une copie du pack sans les éléments de parcours, telle qu'elle se range dans
// l'univers. Les autres parties sont partagées avec l'original.
func (p *Pack) SansElements() *Pack {
	return p.AvecElements(nil)
}

// AvecElements : une copie du pack portant ces éléments (pour l'export).
func (p *Pack) AvecElements(elements []Element) *Pack {
	q := *p
	var x Parcours
	if p.Parcours != nil {
		x = *p.Parcours
	}
	x.Elements = elements
	q.Parcours = &x
	if len(x.Types) == 0 && len(x.Elements) == 0 {
		q.Parcours = nil
	}
	return &q
}

// Elements du pack (aucun sans parcours).
func (p *Pack) Elements() []Element {
	if p.Parcours == nil {
		return nil
	}
	return p.Parcours.Elements
}

// Etiqueter donne la même étiquette à tous les éléments.
func (p *Pack) Etiqueter(e string) error {
	if e != Officielle && e != Maison {
		return fmt.Errorf("étiquette %q : officielle ou maison", e)
	}
	if p.Parcours != nil {
		for i := range p.Parcours.Elements {
			p.Parcours.Elements[i].Etiquette = e
		}
	}
	return nil
}

// Bilan d'une fusion.
type Bilan struct {
	Elements int `json:"elements"` // reçus
	Nouveaux int `json:"nouveaux"`
	MisAJour int `json:"mis_a_jour"`
	// Problemes : liens sans cible.
	Problemes []string `json:"problemes"`
}

// ErreurElements : des éléments gardés que le nouveau pack n'accepte plus.
type ErreurElements struct {
	Elements []string `json:"elements"`
}

func (e *ErreurElements) Error() string {
	const montres = 20
	l, reste := e.Elements, ""
	if len(l) > montres {
		l, reste = l[:montres], fmt.Sprintf(" ; … et %d autres", len(e.Elements)-montres)
	}
	return "import refusé, des éléments gardés ne conviennent plus au nouveau pack : " + strings.Join(l, " ; ") + reste
}

// Fusionner réimporte n, déjà lu, dans p : les règles deviennent celles de n ; ses éléments
// remplacent ceux de même identité (référence, sinon nom), les autres sont gardés, maison compris.
// Si un élément gardé ne convient plus, rien n'est modifié : *ErreurElements les cite tous.
func (p *Pack) Fusionner(n *Pack) (Bilan, error) {
	b := Bilan{Elements: len(n.Elements())}
	elements := slices.Clone(p.Elements())
	idx := map[string]int{}
	for i := range elements {
		idx[elements[i].Ident()] = i
	}
	recus := map[string]bool{}
	for _, e := range n.Elements() {
		k := e.Ident()
		recus[k] = true
		if i, ok := idx[k]; ok {
			e.ID = elements[i].ID
			elements[i] = e
			b.MisAJour++
			continue
		}
		idx[k] = len(elements)
		elements = append(elements, e)
		b.Nouveaux++
	}
	sort.SliceStable(elements, func(i, j int) bool { return Cle(elements[i].Nom) < Cle(elements[j].Nom) })
	verifier := n.verificateur()
	var refus []string
	for i := range elements {
		if recus[elements[i].Ident()] {
			continue
		}
		e := elements[i] // déjà normalisé : la vérification n'y change rien
		if err := verifier(&e); err != nil {
			refus = append(refus, fmt.Sprintf("%s « %s » (%v)", e.Type, e.Nom, err))
		}
	}
	if len(refus) > 0 {
		return Bilan{}, &ErreurElements{refus}
	}
	q := n.AvecElements(elements)
	b.Problemes = q.Problemes()
	*p = *q
	return b, nil
}

// Problemes signale les liens vers des éléments absents.
func (p *Pack) Problemes() []string {
	connus := map[string]bool{}
	for _, e := range p.Elements() {
		connus[e.Type+":"+Cle(e.Nom)] = true
		if e.Ref != "" {
			connus[e.Type+":"+e.Ref] = true
		}
	}
	out := []string{}
	for _, e := range p.Elements() {
		for _, l := range e.Liens {
			t, cible, _ := strings.Cut(l, ":")
			if !connus[l] && !connus[t+":"+Cle(cible)] {
				out = append(out, fmt.Sprintf("%s « %s » : « %s » introuvable", e.Type, e.Nom, l))
			}
		}
	}
	return out
}
