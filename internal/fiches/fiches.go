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
	// Type : la clé d'une attaque du pack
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
	// TypeDegats : le type de la part principale (Dm) ; vide : celui du type d'attaque ; « aucun » :
	// sans type. Parts : les dégâts en plus.
	TypeDegats string              `json:"type_degats,omitempty"`
	Parts      []modele.PartDegats `json:"parts,omitempty"`
	// Tables : palier du jet → table du pack, à la place de celle du type d'attaque.
	Tables map[string]string `json:"tables,omitempty"`
	// ValeursArme : valeur d'arme du pack → nombre (1 ou 0 pour une case) ; absente : son défaut.
	ValeursArme map[string]int `json:"valeurs_arme,omitempty"`
	// Zone : monstres seulement, l'attaque vise plusieurs combattants à la fois (une feuille n'en a pas).
	Zone *modele.Zone `json:"zone,omitempty"`
}

// ---------------------------------------------------------------- monstres

// Monstre : une créature du bestiaire. Pv : la ressource qui a le rôle « vie » ; Valeurs : les autres
// chiffres que lit le combat, sous le nom qu'ils ont dans une formule du pack (« v.x », « champ.x »,
// « mod.x »…). Ceux que le pack ne connaît pas sont gardés, sans effet.
type Monstre struct {
	Nom         string    `json:"nom"`
	Pv          int       `json:"pv"`
	Valeurs     Table     `json:"valeurs"`
	Crit        int       `json:"crit"` // le plus petit résultat du dé qui est un critique (0 : son maximum)
	Attaques    []Attaque `json:"attaques"`
	Capacites   string    `json:"capacites"`
	Notes       string    `json:"notes"`
	Source      string    `json:"source"`
	Nc          float64   `json:"nc"`
	Categorie   string    `json:"categorie"`
	Taille      string    `json:"taille"`
	Tags        []string  `json:"tags"`
	Superieures []string  `json:"superieures"` // Carac. supérieures (*) : 2 dés, on garde le meilleur
	Description string    `json:"description"`
	// Pour le jouer : comment il se bat et réagit, où on le croise, ce qu'il porte, ce qu'il parle.
	Comportement string `json:"comportement,omitempty"`
	Habitat      string `json:"habitat,omitempty"`
	Butin        string `json:"butin,omitempty"`
	Langues      string `json:"langues,omitempty"`
	// Pertes : ce que cette créature fait perdre, par clé de perte du pack puis par palier du jet,
	// « reussite » ou « echec » (formules de dés). Une clé que le pack n'a plus est gardée, sans effet.
	Pertes map[string]map[string]string `json:"pertes,omitempty"`
	// Ressources : ses jauges autres que la vie, par clé de ressource du pack ; le combat les reprend à
	// l'entrée de la créature. Une clé que le pack n'a plus est gardée, sans effet.
	Ressources map[string]Jauge `json:"ressources,omitempty"`
	// Sbire : un « petit » adversaire (invocation, sbire) qui disparaît de l'afficheur de table et de
	// la page des joueurs dès qu'il tombe ; les autres y restent, grisés. Seule case modifiable sur une
	// fiche officielle verrouillée, et gardée quand l'import officiel la met à jour.
	Sbire bool `json:"sbire,omitempty"`
	// Resistances : les modes de dégâts qui s'appliquent à elle. Une clé que le pack n'a plus est gardée,
	// sans effet.
	Resistances []modele.Resistance `json:"resistances,omitempty"`
	// Fiches officielles : identifiant fixe (mise à jour par import) et référence au livre.
	Ref   string `json:"ref,omitempty"`
	Livre string `json:"livre,omitempty"`
	Page  int    `json:"page,omitempty"`
	// Recu : ce qu'elle était dans le dernier fichier importé (pack.Marque), posé par le serveur seul. Sans
	// lui, ou s'il ne dit plus la même chose, la fiche a pu être modifiée par le MJ.
	Recu string `json:"recu,omitempty"`
}

// Ident : ce qui reconnaît une créature d'un fichier à l'autre : sa référence, sinon son nom.
func (m *Monstre) Ident() string {
	if m.Ref != "" {
		return "ref:" + m.Ref
	}
	return "nom:" + pack.Cle(m.Nom)
}

// Empreinte de la créature, sans ce que le MJ règle même sur une fiche verrouillée.
func (m *Monstre) Empreinte() string { return pack.Empreinte(m, "recu", "sbire") }

// Jauge : une ressource d'une créature. Sans « actuel », elle est pleine.
type Jauge struct {
	Actuel int `json:"actuel"`
	Max    int `json:"max"`
}

func (j *Jauge) UnmarshalJSON(raw []byte) error {
	var x struct {
		Actuel *int `json:"actuel"`
		Max    int  `json:"max"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return err
	}
	j.Max, j.Actuel = x.Max, x.Max
	if x.Actuel != nil {
		j.Actuel = *x.Actuel
	}
	return nil
}

// jaugeMax : le plus grand maximum d'une jauge de créature.
const jaugeMax = 9999

// validerRessources : la forme seulement ; les clés se vérifient contre le pack à la saisie. Une jauge
// vide (maximum 0) ne se garde pas.
func (m *Monstre) validerRessources(echec func(error)) {
	if len(m.Ressources) > pack.ClesMax {
		echec(invalide("ressources : %d au plus.", pack.ClesMax))
		return
	}
	for k, j := range m.Ressources {
		if !modele.CleValide(k) {
			echec(invalide("ressources : « %.40s » n'est pas la clé d'une ressource du pack.", k))
		}
		if j.Max < 0 || j.Max > jaugeMax || j.Actuel < 0 || j.Actuel > j.Max {
			echec(invalide("ressources.%s : un maximum de 0 à %d, et une valeur actuelle de 0 à ce maximum.", k, jaugeMax))
		}
		if j.Max == 0 {
			delete(m.Ressources, k)
		}
	}
	if len(m.Ressources) == 0 {
		m.Ressources = nil
	}
}

// Verrouillee : une fiche officielle importée ne se modifie pas, on la duplique.
func (m *Monstre) Verrouillee() bool { return m.Source == "officiel" && m.Ref != "" }

// genresValeur : les sortes de valeurs d'une formule que porte un monstre.
var genresValeur = []string{"carac", "mod", "comp", "v", "champ"}

// valider met la fiche en ordre ; echec reçoit chacune de ses fautes.
func (m *Monstre) valider(echec func(error)) {
	m.Nom = strings.TrimSpace(m.Nom)
	if m.Nom == "" {
		echec(invalide("nom : Le nom est obligatoire."))
	}
	if len([]rune(m.Nom)) > 120 {
		echec(invalide("nom : 120 caractères au maximum."))
	}
	if m.Pv < 1 {
		echec(invalide("pv : au moins 1."))
	}
	if m.Crit < 0 || m.Crit == 1 || m.Crit > 1000 {
		echec(invalide("crit : au moins 2, ou 0 (seul le maximum du dé)."))
	}
	if m.Valeurs == nil {
		m.Valeurs = Table{}
	}
	if len(m.Valeurs) > pack.ClesMax {
		echec(invalide("valeurs : %d au plus.", pack.ClesMax))
	}
	for k := range m.Valeurs {
		genre, cle, _ := strings.Cut(k, ".")
		if !slices.Contains(genresValeur, genre) || !modele.CleValide(cle) {
			echec(invalide("valeurs : « %.40s » n'est pas le nom d'une valeur du pack (« v.… », « champ.… », « mod.… »).", k))
		}
	}
	if m.Attaques == nil {
		m.Attaques = []Attaque{}
	}
	for i := range m.Attaques {
		a := &m.Attaques[i]
		if !modele.CleValide(a.Type) {
			echec(invalide("attaques.%d.type : la clé d'un type d'attaque du pack est attendue (une fiche d'avant le pack système se convertit avec outils/convertir_pack.py).", i))
		}
		if strings.TrimSpace(a.Nom) == "" {
			a.Nom = "Attaque"
		}
		if err := modele.VerifierParts(a.TypeDegats, a.Parts); err != nil {
			echec(invalide("attaques.%d.%v.", i, err))
		}
		if err := modele.VerifierTables(a.Tables); err != nil {
			echec(invalide("attaques.%d.%v.", i, err))
		}
		if err := modele.VerifierValeursArme(a.ValeursArme); err != nil {
			echec(invalide("attaques.%d.%v.", i, err))
		}
		if e := a.Zone.Verifier(); e != nil {
			echec(invalide("attaques.%d.zone.%v.", i, e))
		}
	}
	if err := modele.VerifierResistances(m.Resistances); err != nil {
		echec(invalide("%v.", err))
	}
	if len(m.Resistances) == 0 {
		m.Resistances = nil
	}
	m.validerRessources(echec)
	m.validerPertes(echec)
	if m.Source != "officiel" && m.Source != "maison" {
		echec(invalide("source : officiel ou maison."))
	}
	if m.Nc < 0 {
		echec(invalide("nc : ne peut pas être négatif."))
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	sup := []string{}
	for i, c := range m.Superieures {
		if !modele.CleValide(c) {
			echec(invalide("superieures.%d : « %.40s » n'est pas la clé d'une caractéristique.", i, c))
		}
		if !slices.Contains(sup, c) {
			sup = append(sup, c)
		}
	}
	m.Superieures = sup
	m.Ref = strings.TrimSpace(m.Ref)
}

// validerPertes : la forme seulement ; les clés se vérifient contre le pack à la saisie. Un montant vide
// ne se garde pas.
func (m *Monstre) validerPertes(echec func(error)) {
	if len(m.Pertes) > pack.ClesMax {
		echec(invalide("pertes : %d au plus.", pack.ClesMax))
		return
	}
	for k, montants := range m.Pertes {
		if !modele.CleValide(k) || len(montants) > pack.ClesMax {
			echec(invalide("pertes : « %.40s » n'est pas une perte du pack.", k))
			continue
		}
		for p, f := range montants {
			if !modele.CleValide(p) {
				echec(invalide("pertes.%s : « %.40s » n'est pas la clé d'un palier.", k, p))
			}
			if f = strings.TrimSpace(f); len([]rune(f)) > 40 {
				echec(invalide("pertes.%s.%s : 40 caractères au plus.", k, p))
			}
			if montants[p] = f; f == "" {
				delete(montants, p)
			}
		}
		if len(montants) == 0 {
			delete(m.Pertes, k)
		}
	}
	if len(m.Pertes) == 0 {
		m.Pertes = nil
	}
}

// NormaliserMonstre lit une fiche et la met en ordre ; l'erreur est la première.
func NormaliserMonstre(raw []byte) (*Monstre, error) {
	m, erreurs := ExaminerMonstre(raw)
	if len(erreurs) > 0 {
		return nil, erreurs[0]
	}
	return m, nil
}

// ExaminerMonstre : NormaliserMonstre, avec toutes les erreurs de la fiche.
func ExaminerMonstre(raw []byte) (*Monstre, []error) {
	m := &Monstre{Pv: 1, Source: "maison", Tags: []string{}}
	if err := decoder(raw, m); err != nil {
		return nil, []error{err}
	}
	var erreurs []error
	m.valider(func(err error) { erreurs = append(erreurs, err) })
	return m, erreurs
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
