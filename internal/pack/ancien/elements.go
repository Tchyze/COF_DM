package ancien

import "github.com/Tchyze/cof_dm/internal/modele"

// Les voies et leurs capacités, telles que les lisent encore la feuille, le combat et le serveur ;
// la passerelle les tire des éléments de parcours du pack. Les profils et les peuples ne sont plus
// lus que par leur nom : ils restent des éléments du pack.

// Bonus permanent d'une capacité, ajouté à la feuille quand le PJ a atteint son rang. Il vaut
// Valeur, multipliée par le rang atteint dans la voie si ParRang, plus le niveau du PJ si Niveau,
// plus le modificateur de Carac si elle est donnée.
type Bonus struct {
	Cible   string `json:"cible"` // pv, pm, def, init, att (toutes), att_c, att_d, att_m, rd, ou une caractéristique (sa valeur)
	Valeur  int    `json:"valeur"`
	ParRang bool   `json:"par_rang,omitempty"`
	Niveau  bool   `json:"niveau,omitempty"`
	Carac   string `json:"carac,omitempty"`
}

// CiblesBonus : ce qu'un bonus peut augmenter, en plus des caractéristiques.
var CiblesBonus = []string{"pv", "pm", "def", "init", "att", "att_c", "att_d", "att_m", "rd"}

// Action : ce qu'une capacité active préremplit en combat ; le MJ valide toujours.
type Action struct {
	Genre   string `json:"genre"`             // sort, attaque, soin, etat, autre
	CoutPm  int    `json:"cout_pm,omitempty"` // points de mana dépensés
	Attaque string `json:"attaque,omitempty"` // jet d'attaque : C, D ou M (vide : pas de jet)
	Bonus   int    `json:"bonus,omitempty"`   // ajouté au jet d'attaque
	Degats  string `json:"degats,omitempty"`  // formule de dés
	Soin    string `json:"soin,omitempty"`    // formule de dés
	Etat    string `json:"etat,omitempty"`    // nom d'un état de combat
}

// Utilisations : « Fois fois par » combat, jour, repos (« repos:<clé> ») ou remise à zéro à la main.
type Utilisations struct {
	Fois int    `json:"fois"`
	Par  string `json:"par"`
}

// Capacite : un rang d'une voie.
type Capacite struct {
	Nom          string        `json:"nom"`
	Texte        string        `json:"texte"`
	Limitee      bool          `json:"limitee"` // (L) : action limitée
	Sort         bool          `json:"sort"`    // * : sort
	Bonus        []Bonus       `json:"bonus,omitempty"`
	Action       *Action       `json:"action,omitempty"`
	Utilisations *Utilisations `json:"utilisations,omitempty"`
	// Effet : ce que fait la capacité quand le PJ l'utilise (immédiat, temporaire, récurrent), hors
	// du combat comme en combat ; ses utilisations comptent.
	Effet *modele.Effet `json:"effet,omitempty"`
}

// Voie : un élément de parcours qui se prend rang par rang. ID : son document dans l'univers.
type Voie struct {
	ID    int64      `json:"id,omitempty"`
	Ref   string     `json:"ref"`
	Nom   string     `json:"nom"`
	Type  string     `json:"type"` // clé du type de parcours
	Rangs []Capacite `json:"rangs"`
}
