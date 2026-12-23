// Package fiches définit les fiches de combat (les monstres du bestiaire, pour l'instant) et leur
// validation. Repris de tracker_COF. Aucune donnée des livres : les listes de choix (tailles,
// catégories) viennent du pack système de l'univers (internal/pack).
package fiches

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Tchyze/cof_dm/internal/modele"
	"github.com/Tchyze/cof_dm/internal/pack"
)

// ErrValidation est renvoyée quand une fiche est refusée ; son message s'affiche tel quel.
type ErrValidation struct{ Msg string }

func (e ErrValidation) Error() string { return "Fiche invalide. " + e.Msg }

func invalide(format string, a ...any) error { return ErrValidation{fmt.Sprintf(format, a...)} }

// ---------------------------------------------------------------- types communs

type Attaque struct {
	Nom string `json:"nom"`
	// Type : la clé d'une attaque du pack (feuille d'un PJ) ; C, D ou M (monstre, combat) jusqu'au
	// lot 3 de l'ADR 0001
	Type   string `json:"type"`
	Bonus  int    `json:"bonus"`
	Dm     string `json:"dm"`
	Notes  string `json:"notes"`
	Mod    int    `json:"mod"`             // bonus d'attaque propre à l'arme (personnages)
	Portee string `json:"portee"`          // personnages
	Objet  int    `json:"objet,omitempty"` // personnages : l'arme portée de l'inventaire qui donne cette ligne (calculée)
	// personnages : le bonus de DM propre à l'arme ; DmTotal, les DM lancés (Dm, la caractéristique
	// que les règles ajoutent aux DM de ce type d'attaque, puis BonusDm) et DmDetail, leur détail
	// (calculés)
	BonusDm  int    `json:"bonus_dm,omitempty"`
	DmTotal  string `json:"dm_total,omitempty"`
	DmDetail string `json:"dm_detail,omitempty"`
	// personnages : ce que les effets actifs (temporaires) ajoutent à l'attaque (déjà dans Bonus) et
	// aux DM (déjà dans DmTotal), et leur détail (« DM +1 Lame d'aube ») ; calculés, jamais rangés
	BonusTemp int      `json:"bonus_temp,omitempty"`
	DmTemp    int      `json:"dm_temp,omitempty"`
	Temp      []string `json:"temp,omitempty"`
	// personnages : ce type d'attaque ne s'emploie pas (magie sans caractéristique de magie) ; calculé
	Indisponible bool `json:"indisponible,omitempty"`
}

// Carac : une valeur par caractéristique, sous la clé que lui donne le pack.
type Carac = Table

type base struct {
	Nom       string    `json:"nom"`
	Defense   int       `json:"defense"`
	Pv        int       `json:"pv"`
	Init      int       `json:"init"`
	Rd        int       `json:"rd"`
	Crit      int       `json:"crit"`
	Carac     Carac     `json:"carac"`
	Attaques  []Attaque `json:"attaques"`
	Capacites string    `json:"capacites"`
	Notes     string    `json:"notes"`
}

func baseParDefaut() base {
	return base{Defense: 10, Pv: 1, Init: 10, Crit: 20, Carac: Carac{}, Attaques: []Attaque{}}
}

func (b *base) valider() error {
	b.Nom = strings.TrimSpace(b.Nom)
	if b.Nom == "" {
		return invalide("nom : Le nom est obligatoire.")
	}
	if len([]rune(b.Nom)) > 120 {
		return invalide("nom : 120 caractères au maximum.")
	}
	if b.Pv < 1 {
		return invalide("pv : au moins 1.")
	}
	if b.Rd < 0 {
		return invalide("rd : ne peut pas être négative.")
	}
	if b.Crit < 2 || b.Crit > 20 {
		return invalide("crit : entre 2 et 20.")
	}
	if err := verifierCaracs(b.Carac); err != nil {
		return err
	}
	if b.Carac == nil {
		b.Carac = Carac{}
	}
	if b.Attaques == nil {
		b.Attaques = []Attaque{}
	}
	for i := range b.Attaques {
		a := &b.Attaques[i]
		if a.Type == "" {
			a.Type = "C"
		}
		if a.Type != "C" && a.Type != "D" && a.Type != "M" {
			return invalide("attaques.%d.type : C, D ou M.", i)
		}
		if strings.TrimSpace(a.Nom) == "" {
			a.Nom = "Attaque"
		}
	}
	return nil
}

// verifierCaracs : des clés de pack bien formées (celles que le pack ne connaît pas sont gardées).
func verifierCaracs(c Carac) error {
	if len(c) > pack.ClesMax {
		return invalide("carac : %d valeurs au plus.", pack.ClesMax)
	}
	for k := range c {
		if !modele.CleValide(k) {
			return invalide("carac : « %.40s » n'est pas une clé de caractéristique (minuscules, chiffres et « _ »).", k)
		}
	}
	return nil
}

// ---------------------------------------------------------------- monstres

type Monstre struct {
	base
	Source      string   `json:"source"`
	Nc          float64  `json:"nc"`
	Categorie   string   `json:"categorie"`
	Taille      string   `json:"taille"`
	Tags        []string `json:"tags"`
	Superieures []string `json:"superieures"` // Carac. supérieures (*) : 2 dés, on garde le meilleur
	Description string   `json:"description"`
	// Pour le jouer : comment il se bat et réagit, où on le croise, ce qu'il porte, ce qu'il parle.
	Comportement string `json:"comportement,omitempty"`
	Habitat      string `json:"habitat,omitempty"`
	Butin        string `json:"butin,omitempty"`
	Langues      string `json:"langues,omitempty"`
	// Sbire : un « petit » adversaire (invocation, sbire) qui disparaît de l'afficheur de table et de
	// la page des joueurs dès qu'il tombe ; les autres y restent, grisés. Seule case modifiable sur une
	// fiche officielle verrouillée, et gardée quand l'import officiel la met à jour.
	Sbire bool `json:"sbire,omitempty"`
	// Fiches officielles : identifiant fixe (mise à jour par import) et référence au livre.
	Ref   string `json:"ref,omitempty"`
	Livre string `json:"livre,omitempty"`
	Page  int    `json:"page,omitempty"`
}

// Verrouillee : une fiche officielle importée ne se modifie pas, on la duplique.
func (m *Monstre) Verrouillee() bool { return m.Source == "officiel" && m.Ref != "" }

func NormaliserMonstre(raw []byte) (*Monstre, error) {
	m := &Monstre{base: baseParDefaut(), Source: "maison", Tags: []string{}}
	if err := decoder(raw, m); err != nil {
		return nil, err
	}
	if err := m.valider(); err != nil {
		return nil, err
	}
	if m.Source != "officiel" && m.Source != "maison" {
		return nil, invalide("source : officiel ou maison.")
	}
	if m.Nc < 0 {
		return nil, invalide("nc : ne peut pas être négatif.")
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	sup := []string{}
	for _, c := range m.Superieures {
		if !modele.CleValide(c) {
			return nil, invalide("superieures : « %.40s » n'est pas la clé d'une caractéristique.", c)
		}
		if !slices.Contains(sup, c) {
			sup = append(sup, c)
		}
	}
	m.Superieures = sup
	m.Ref = strings.TrimSpace(m.Ref)
	return m, nil
}

// ---------------------------------------------------------------- générique

func decoder(raw []byte, v any) error {
	if err := json.Unmarshal(raw, v); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return invalide("%s : type de valeur incorrect.", te.Field)
		}
		return invalide("JSON illisible.")
	}
	return nil
}
