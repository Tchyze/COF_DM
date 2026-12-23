// Package ancien garde les structures « combat » des anciennes règles, que lit encore
// internal/combat. La passerelle (internal/pack/passerelle.go) les tire d'un pack. Ce paquet
// disparaît avec elle au lot 3.
// Reprend les structures de l'ancien fichier de règles.
package ancien

import (
	"strings"
	"unicode"
)

// Manque : ce que l'application ne sait pas lire dans le pack, et ce qu'elle fait sans.
type Manque struct {
	Cle   string `json:"cle"`
	Texte string `json:"texte"`
}

// Emplacement : où se porte un objet de l'inventaire. Nombre : combien d'objets s'y portent à la
// fois (0 : un). Occupe : les emplacements que prend en fait un objet porté là (une arme à deux
// mains prend les deux mains) ; vide : lui-même.
type Emplacement struct {
	Cle    string   `json:"cle"`
	Nom    string   `json:"nom"`
	Nombre int      `json:"nombre,omitempty"`
	Occupe []string `json:"occupe,omitempty"`
}

// EmplacementsParDefaut : les emplacements d'une feuille quand le fichier de règles n'en donne pas.
// Rien d'un livre : les parties du corps où l'on porte quelque chose.
var EmplacementsParDefaut = []Emplacement{
	{Cle: "tete", Nom: "Tête"}, {Cle: "cou", Nom: "Cou"}, {Cle: "epaules", Nom: "Épaules"},
	{Cle: "corps", Nom: "Corps"}, {Cle: "mains", Nom: "Mains"}, {Cle: "taille", Nom: "Taille"},
	{Cle: "pieds", Nom: "Pieds"}, {Cle: "anneau", Nom: "Anneau", Nombre: 2},
	{Cle: "main_principale", Nom: "Main principale"}, {Cle: "main_secondaire", Nom: "Main secondaire"},
	{Cle: "deux_mains", Nom: "Deux mains", Occupe: []string{"main_principale", "main_secondaire"}},
}

// CleEmplacement : la clé de l'emplacement que désigne s, par sa clé ou par son nom, sans tenir
// compte des majuscules, des accents ni des espaces (« Tête », « deux mains ») ; "" si aucun.
func CleEmplacement(liste []Emplacement, s string) string {
	norme := func(x string) string { return strings.ReplaceAll(Cle(x), " ", "_") }
	n := norme(s)
	if n == "" {
		return ""
	}
	for _, e := range liste {
		if norme(e.Cle) == n || norme(e.Nom) == n {
			return e.Cle
		}
	}
	return ""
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

// Combat : ce que le fichier de règles dit du combat. Le code garde le déroulement (initiative,
// tours, attaque contre la DEF, dégâts) ; les valeurs et les états viennent d'ici. Sans cette
// partie, le combat reste jouable, sans état prédéfini, critique, point de chance ni budget
// d'actions.
type Combat struct {
	// De : dé des attaques et des tests (0 : 20).
	De int `json:"de"`
	// EchecNaturel : résultat du dé qui fait toujours échouer (0 : aucun).
	EchecNaturel int `json:"echec_naturel"`
	// CritiqueDm : par combien un critique multiplie les dégâts (0 : pas de critique). Un critique
	// est aussi une réussite automatique ; il n'existe qu'avec le dé normal.
	CritiqueDm int `json:"critique_dm"`
	// Chance : ce qu'un point de chance ajoute à un jet déjà lancé (0 : pas de point de chance).
	Chance int `json:"chance"`
	// BudgetActions : chaque tour se limite à une action limitée, ou un mouvement et une attaque,
	// ou deux mouvements.
	BudgetActions bool         `json:"budget_actions"`
	Etats         []EtatCombat `json:"etats"`
	// Caracs : les caractéristiques du pack, dans l'ordre (tests de caractéristique).
	Caracs []CaracCombat `json:"caracs"`
}

// CaracCombat : une caractéristique et son nom court.
type CaracCombat struct {
	Cle string `json:"cle"`
	Nom string `json:"nom"`
}

// NomCarac : le nom court d'une caractéristique ; faux si les règles ne la connaissent pas. Sans
// règles, toute clé convient, montrée en majuscules.
func (c *Combat) NomCarac(cle string) (string, bool) {
	if c == nil || len(c.Caracs) == 0 {
		return strings.ToUpper(cle), cle != ""
	}
	for _, x := range c.Caracs {
		if x.Cle == cle {
			return x.Nom, true
		}
	}
	return strings.ToUpper(cle), false
}

// EtatCombat : un état que peut porter un combattant, et ses effets.
type EtatCombat struct {
	Nom          string `json:"nom"`
	Description  string `json:"description"`
	Att          int    `json:"att,omitempty"`          // modificateur aux attaques
	AttDistance  int    `json:"att_distance,omitempty"` // aux attaques à distance (remplace att)
	Def          int    `json:"def,omitempty"`
	Init         int    `json:"init,omitempty"`
	De           int    `json:"de,omitempty"`                   // dé qui remplace le dé normal
	Bloque       bool   `json:"bloque,omitempty"`               // aucune action possible
	CritiqueAuto bool   `json:"critique_automatique,omitempty"` // toute attaque contre lui est un critique
	UneAction    bool   `json:"une_action,omitempty"`           // une seule action par tour, pas d'action limitée
	// Fin automatique : « round » à la fin du premier round, « tour » au début du prochain tour du
	// combattant.
	Fin string `json:"fin,omitempty"`
	// Action : l'état se prend à son propre tour et coûte cette action (« A » attaque, « L »
	// limitée) : les postures défensives.
	Action string `json:"action,omitempty"`
}

// DeNormal : le dé des attaques et des tests.
func (c *Combat) DeNormal() int {
	if c == nil || c.De == 0 {
		return 20
	}
	return c.De
}

// Etat renvoie les effets d'un état ; un état que les règles ne connaissent pas (saisie libre) n'en
// a aucun.
func (c *Combat) Etat(nom string) EtatCombat {
	if c != nil {
		for _, e := range c.Etats {
			if e.Nom == nom {
				return e
			}
		}
	}
	return EtatCombat{Nom: nom}
}

// Connu : l'état est décrit par les règles.
func (c *Combat) Connu(nom string) bool {
	if c != nil {
		for _, e := range c.Etats {
			if e.Nom == nom {
				return true
			}
		}
	}
	return false
}

// Rang d'un état dans l'ordre des règles (les états libres viennent après).
func (c *Combat) Rang(nom string) int {
	if c != nil {
		for i, e := range c.Etats {
			if e.Nom == nom {
				return i
			}
		}
		return len(c.Etats)
	}
	return 0
}
