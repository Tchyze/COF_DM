package pack

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tchyze/cof_dm/internal/modele"
)

// Les exemples de contrôle d'un jeu : des cas, dans chacun de ses fichiers, que le moteur rejoue pour
// comparer ce qu'il trouve à ce qui est attendu. Ici, seulement leur forme et leurs limites : un cas qui ne
// peut pas se jouer se dit au contrôle, et n'empêche jamais d'importer.

const (
	// ExemplesMax : exemples d'un jeu, tous fichiers ensemble.
	ExemplesMax = 500
	attenduMax  = 60
)

// Les genres d'exemples, et d'où vient leur résultat.
const (
	ExemplePJ      = "pj"
	ExempleJet     = "jet"
	ExempleAttaque = "attaque"
	ExempleRepos   = "repos"
	ExempleNiveau  = "niveau"

	OrigineLivre   = "livre"
	OrigineCalcule = "calcule"
)

// Exemple : un cas et son résultat attendu. Selon le genre : pj (ses valeurs), jet (Test), attaque (Attaque ou
// Capacite, contre Cible), repos (Repos), niveau (le passage au niveau du PJ plus un).
type Exemple struct {
	Nom     string `json:"nom"`
	Genre   string `json:"genre"`
	Origine string `json:"origine"` // livre : écrit dans le livre ; calcule : déduit des règles
	Livre   string `json:"livre,omitempty"`
	Page    int    `json:"page,omitempty"`
	// PJ ou Monstre (son nom ou sa référence) : qui agit.
	PJ      *PJExemple `json:"pj,omitempty"`
	Monstre string     `json:"monstre,omitempty"`

	Test       string         `json:"test,omitempty"`
	Competence string         `json:"competence,omitempty"`
	Carac      string         `json:"carac,omitempty"`
	Valeur     *int           `json:"valeur,omitempty"` // à la place de celle de la fiche
	Difficulte int            `json:"difficulte,omitempty"`
	Divers     int            `json:"divers,omitempty"`
	Parametres map[string]int `json:"parametres,omitempty"`
	Variantes  []string       `json:"variantes,omitempty"`
	Des        []int          `json:"des,omitempty"` // les dés du jet, du repos ou de la montée, dans l'ordre

	// Attaque : son nom chez un monstre ; pour un PJ, un de ses objets, ou une clé d'attaque des règles, avec Dm.
	Attaque    string           `json:"attaque,omitempty"`
	Capacite   string           `json:"capacite,omitempty"`
	Dm         string           `json:"dm,omitempty"`
	Cible      *CibleExemple    `json:"cible,omitempty"`
	Defense    string           `json:"defense,omitempty"` // celle que la cible oppose ; vide : aucune
	DesDefense []int            `json:"des_defense,omitempty"`
	DesDegats  []int            `json:"des_degats,omitempty"` // chaque dé de dégâts, dans l'ordre
	Repos      string           `json:"repos,omitempty"`
	Rangs      []ElementExemple `json:"rangs,omitempty"` // niveau : ce que prend le PJ, et le rang atteint
	Attendu    map[string]any   `json:"attendu"`
}

// PJExemple : un PJ inventé pour un exemple. Ce qu'il ne dit pas est celui d'une feuille neuve.
type PJExemple struct {
	Niveau      int                     `json:"niveau,omitempty"` // 1 par défaut
	Carac       map[string]int          `json:"carac,omitempty"`
	Champs      map[string]any          `json:"champs,omitempty"`
	Competences map[string]any          `json:"competences,omitempty"` // points, ou true pour une case
	Divers      map[string]int          `json:"divers,omitempty"`
	Ressources  map[string]JaugeExemple `json:"ressources,omitempty"`
	Parcours    []ElementExemple        `json:"parcours,omitempty"`
	Objets      []string                `json:"objets,omitempty"` // du catalogue (référence ou nom), portés
}

// JaugeExemple : ce qui se saisit d'une ressource.
type JaugeExemple struct {
	Actuel *int `json:"actuel,omitempty"`
	Max    int  `json:"max,omitempty"`
}

// ElementExemple : un élément de parcours du PJ (référence ou nom), et le rang qu'il y a atteint.
type ElementExemple struct {
	Element string `json:"element"`
	Type    string `json:"type,omitempty"` // pour choisir entre deux du même nom
	Rang    int    `json:"rang,omitempty"`
}

// CibleExemple : un PJ, un monstre, ou seulement les chiffres que lit l'attaque.
type CibleExemple struct {
	PJ          *PJExemple          `json:"pj,omitempty"`
	Monstre     string              `json:"monstre,omitempty"`
	Pv          int                 `json:"pv,omitempty"`
	Valeurs     map[string]int      `json:"valeurs,omitempty"`
	Resistances []modele.Resistance `json:"resistances,omitempty"`
}

// Attendus : ce que l'auteur d'un fichier dit y avoir mis, tous ses morceaux ensemble.
type Attendus struct {
	Monstres   *int           `json:"monstres,omitempty"`
	Equipement *int           `json:"equipement,omitempty"`
	Elements   map[string]int `json:"elements,omitempty"` // par type
}

// Porteur : un des fichiers du jeu, avec ce qu'il porte pour le MJ seul.
type Porteur struct {
	Sorte    string    `json:"sorte"`
	Extra    string    `json:"extra,omitempty"`
	Nom      string    `json:"nom,omitempty"`
	Exemples []Exemple `json:"-"`
	ALaMain  []ALaMain `json:"-"`
	chemin   string
}

// Porteurs : les fichiers du jeu, règles d'abord.
func (p *Pack) Porteurs() []Porteur {
	l := []Porteur{{Sorte: PartieRegles, Exemples: p.Exemples, ALaMain: p.ALaMain}}
	if b := p.Bestiaire; b != nil {
		l = append(l, Porteur{Sorte: PartieBestiaire, Exemples: b.Exemples, ALaMain: b.ALaMain, chemin: "bestiaire."})
	}
	for i, x := range p.Extras {
		l = append(l, Porteur{Sorte: PartieExtra, Extra: x.Cle, Nom: x.Nom, Exemples: x.Exemples, ALaMain: x.ALaMain, chemin: joindre("extras", i) + "."})
	}
	return l
}

// NombreExemples du jeu, tous fichiers ensemble.
func (p *Pack) NombreExemples() (n int) {
	for _, x := range p.Porteurs() {
		n += len(x.Exemples)
	}
	return n
}

func (v *validation) lesExemples() {
	if n := v.p.NombreExemples(); n > ExemplesMax {
		v.echec("exemples", "%d exemples au plus, tous fichiers ensemble (%d ici)", ExemplesMax, n)
		return
	}
	for _, x := range v.p.Porteurs() {
		vus := map[string]bool{}
		for i := range x.Exemples {
			ou := joindre(x.chemin+"exemples", i)
			v.exemple(ou, &x.Exemples[i])
			if k := Cle(x.Exemples[i].Nom); vus[k] && k != "" {
				v.echec(ou+".nom", "exemple « %.80s » en double", x.Exemples[i].Nom)
			} else {
				vus[k] = true
			}
		}
	}
}

func (v *validation) exemple(ou string, x *Exemple) {
	v.nom(ou+".nom", &x.Nom)
	v.choix(ou+".genre", x.Genre, ExemplePJ, ExempleJet, ExempleAttaque, ExempleRepos, ExempleNiveau)
	v.choix(ou+".origine", x.Origine, OrigineLivre, OrigineCalcule)
	v.court(ou+".livre", x.Livre)
	if x.Page < 0 || x.Page > nombreAbsMax {
		v.echec(ou+".page", "un numéro de page")
	}
	for _, t := range []struct{ nom, s string }{{"monstre", x.Monstre}, {"test", x.Test}, {"competence", x.Competence}, {"carac", x.Carac},
		{"attaque", x.Attaque}, {"capacite", x.Capacite}, {"dm", x.Dm}, {"defense", x.Defense}, {"repos", x.Repos}} {
		v.court(ou+"."+t.nom, t.s)
	}
	nombres := func(nom string, l ...int) {
		for _, n := range l {
			if n < -nombreAbsMax || n > nombreAbsMax {
				v.echec(ou+"."+nom, "nombre hors limites")
				return
			}
		}
	}
	nombres("difficulte", x.Difficulte)
	nombres("divers", x.Divers)
	if x.Valeur != nil {
		nombres("valeur", *x.Valeur)
	}
	for _, l := range []struct {
		nom string
		l   []int
	}{{"des", x.Des}, {"des_defense", x.DesDefense}, {"des_degats", x.DesDegats},
		{"parametres", slices.Collect(maps.Values(x.Parametres))}} {
		v.taille(ou+"."+l.nom, len(l.l), ClesMax)
		nombres(l.nom, l.l...)
	}
	v.taille(ou+".variantes", len(x.Variantes), ClesMax)
	v.elementsExemple(ou+".rangs", x.Rangs)
	if x.PJ == nil && (x.Genre == ExemplePJ || x.Genre == ExempleRepos || x.Genre == ExempleNiveau) {
		v.attendre(ou+".pj", `"pj": {"niveau": 1, "carac": {…}, …}`, "cet exemple demande un PJ")
	}
	if x.PJ != nil && x.Monstre != "" {
		v.echec(ou+".monstre", "un PJ ou un monstre, pas les deux")
	}
	v.pjExemple(ou+".pj", x.PJ)
	if c := x.Cible; c != nil {
		if boolN(c.PJ != nil)+boolN(c.Monstre != "")+boolN(c.Pv != 0 || c.Valeurs != nil || c.Resistances != nil) > 1 {
			v.echec(ou+".cible", "un PJ, un monstre, ou des chiffres (« pv », « valeurs », « resistances ») : un seul des trois")
		}
		v.pjExemple(ou+".cible.pj", c.PJ)
		v.court(ou+".cible.monstre", c.Monstre)
		v.taille(ou+".cible.valeurs", len(c.Valeurs), ClesMax)
		v.taille(ou+".cible.resistances", len(c.Resistances), ClesMax)
		nombres("cible.pv", c.Pv)
		nombres("cible.valeurs", slices.Collect(maps.Values(c.Valeurs))...)
	}
	if len(x.Attendu) == 0 {
		v.attendre(ou+".attendu", `"attendu": {"v.defense": 12}`, "le résultat attendu manque")
	}
	v.taille(ou+".attendu", len(x.Attendu), attenduMax)
	for _, k := range slices.Sorted(maps.Keys(x.Attendu)) {
		if s, ok := x.Attendu[k].(string); ok && utf8.RuneCountInString(s) > nomMax || x.Attendu[k] == nil {
			v.echec(ou+".attendu."+k, "un nombre, true, false, ou un texte de %d caractères au plus", nomMax)
		}
	}
}

func (v *validation) pjExemple(ou string, x *PJExemple) {
	if x == nil {
		return
	}
	if x.Niveau < 0 || x.Niveau > NiveauMax {
		v.echec(ou+".niveau", "de 1 à %d", NiveauMax)
	}
	for _, t := range []struct {
		nom string
		n   int
	}{{"carac", len(x.Carac)}, {"champs", len(x.Champs)}, {"competences", len(x.Competences)}, {"divers", len(x.Divers)},
		{"ressources", len(x.Ressources)}, {"objets", len(x.Objets)}} {
		v.taille(ou+"."+t.nom, t.n, ClesMax)
	}
	v.elementsExemple(ou+".parcours", x.Parcours)
	for i, o := range x.Objets {
		v.court(joindre(ou+".objets", i), o)
	}
}

func (v *validation) elementsExemple(ou string, l []ElementExemple) {
	v.taille(ou, len(l), ClesMax)
	for i := range l {
		c := joindre(ou, i)
		v.nom(c+".element", &l[i].Element)
		v.court(c+".type", l[i].Type)
		if r := l[i].Rang; r < 0 || r > RangsMax {
			v.echec(c+".rang", "de 0 à %d", RangsMax)
		}
	}
}

// ajouterNommes : anciens, où recus remplacent ceux du même nom ; les autres restent.
func ajouterNommes[T any](anciens, recus []T, nom func(*T) string) []T {
	out := slices.Clone(anciens)
	for _, x := range recus {
		if i := slices.IndexFunc(out, func(y T) bool { return Cle(nom(&y)) == Cle(nom(&x)) }); i >= 0 {
			out[i] = x
		} else {
			out = append(out, x)
		}
	}
	return out
}

func nomExemple(x *Exemple) string { return x.Nom }

// changerPorteur : le pack où f a changé ce que porte ce fichier (une copie) ; nil : il n'y est pas.
func (p *Pack) changerPorteur(sorte, extra string, f func(*[]Exemple, *[]ALaMain) bool) *Pack {
	q := *p
	switch sorte {
	case PartieRegles:
		if f(&q.Exemples, &q.ALaMain) {
			return &q
		}
	case PartieBestiaire:
		if p.Bestiaire == nil {
			return nil
		}
		b := *p.Bestiaire
		q.Bestiaire = &b
		if f(&b.Exemples, &b.ALaMain) {
			return &q
		}
	case PartieExtra:
		q.Extras = slices.Clone(p.Extras)
		if x := q.Extra(extra); x != nil && f(&x.Exemples, &x.ALaMain) {
			return &q
		}
	}
	return nil
}

func retirerNomme[T any](l *[]T, nom string, de func(*T) string) bool {
	i := slices.IndexFunc(*l, func(x T) bool { return de(&x) == nom })
	if i < 0 {
		return false
	}
	*l = slices.Delete(slices.Clone(*l), i, i+1)
	return true
}

// RetirerExemple : le pack sans cet exemple ; nil : il n'y est pas.
func (p *Pack) RetirerExemple(sorte, extra, nom string) *Pack {
	return p.changerPorteur(sorte, extra, func(l *[]Exemple, _ *[]ALaMain) bool { return retirerNomme(l, nom, nomExemple) })
}

// recevoirAttendus retire « attendus » d'un fichier : il se compare à ce que portent les fichiers, et ne se
// range pas.
func (s *Sorte) recevoirAttendus(f fichierLu, noter noterFn) {
	v, ok := f.racine["attendus"]
	delete(f.racine, "attendus")
	if !ok || v == nil {
		return
	}
	mauvais := func(chemin string, x any, attendu string) {
		noter(f.nom, "attendus"+chemin, attendu, enClair(x), "nombre d'éléments attendus illisible")
	}
	o, ok := v.(map[string]any)
	if !ok {
		mauvais("", v, `{"monstres": 40} ou {"equipement": 60, "elements": {"<type>": 12}}`)
		return
	}
	if s.Attendus == nil {
		s.Attendus = &Attendus{}
	}
	for _, k := range slices.Sorted(maps.Keys(o)) {
		n, estNombre := compte(o[k])
		switch {
		case k == "monstres" && estNombre:
			s.Attendus.Monstres = &n
		case k == "equipement" && estNombre:
			s.Attendus.Equipement = &n
		case k == "monstres" || k == "equipement":
			mauvais("."+k, o[k], "un nombre entier")
		case k == "elements":
			l, ok := o[k].(map[string]any)
			if !ok {
				mauvais(".elements", o[k], `{"<type>": 12}`)
				continue
			}
			if s.Attendus.Elements == nil {
				s.Attendus.Elements = map[string]int{}
			}
			for _, t := range slices.Sorted(maps.Keys(l)) {
				if n, ok := compte(l[t]); ok && len(s.Attendus.Elements) < ClesMax {
					s.Attendus.Elements[t] = n
				} else {
					mauvais(".elements."+t, l[t], "un nombre entier")
				}
			}
		default:
			noter(f.nom, "attendus."+k, "monstres, equipement, elements", "", "champ inconnu")
		}
	}
}

func compte(v any) (int, bool) {
	var n int
	_, err := fmt.Sscanf(enClair(v), "%d", &n)
	return n, err == nil && n >= 0 && n <= nombreAbsMax && strings.TrimLeft(enClair(v), "0123456789") == ""
}

// parType compte les éléments reçus de chaque type.
func (s *Sorte) parType(l []any) {
	if s.Types == nil {
		s.Types = map[string]int{}
	}
	for _, x := range l {
		if o, ok := x.(map[string]any); ok {
			if t, ok := o["type"].(string); ok {
				s.Types[t]++
			}
		}
	}
}
