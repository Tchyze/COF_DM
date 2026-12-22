// Package ancien garde les structures « personnage » et « combat » des anciennes règles, que
// lisent encore internal/fiches et internal/combat. La passerelle (internal/pack/passerelle.go)
// les tire d'un pack. Ce paquet disparaît avec elle : la feuille au lot 2, le combat au lot 3.
// Reprend les structures de l'ancien fichier de règles.
package ancien

import (
	"slices"
	"strings"
	"unicode"
)

// Feuille : ce que les règles disent de la feuille de personnage. Sans elles, la feuille n'impose
// aucune borne et ne propose aucune valeur de départ.
type Feuille struct {
	NiveauMax    int               `json:"niveau_max"`       // 0 : pas de limite
	ValeurMin    int               `json:"valeur_min"`       // caractéristiques
	ValeurMax    int               `json:"valeur_max"`       // 0 : pas de limite
	DesDeVie     []string          `json:"des_de_vie"`       // vide : tout dé « dN »
	DeDeVie      string            `json:"de_de_vie"`        // proposé sur une feuille neuve
	CaracsMagie  []string          `json:"caracs_magie"`     // vide : n'importe quelle caractéristique
	CaracMagie   string            `json:"carac_magie"`      // proposée sur une feuille neuve
	DefenseBase  int               `json:"defense_base"`     // DEF sans rien : base + mod. DEX + armure… ; 0 : non définie
	Degats       map[string]string `json:"degats,omitempty"` // type d'attaque (C, D, M) → caractéristique ajoutée aux DM ; absente : rien
	PcMax        int               `json:"pc_max"`           // valeurs de départ des ressources
	PrMax        int               `json:"pr_max"`
	RangMax      int               `json:"rang_max"`      // 0 : pas de limite
	OriginesVoie []string          `json:"origines_voie"` // vide : texte libre
	Repos        []Repos           `json:"repos,omitempty"`
	Montee       *Montee           `json:"montee,omitempty"`       // absente : montée de niveau en saisie libre
	Emplacements []Emplacement     `json:"emplacements,omitempty"` // vide : EmplacementsParDefaut
	Textes       map[string]string `json:"textes,omitempty"`
}

// Manque : une valeur de la partie « personnage » des règles qui n'est pas définie, et ce que la
// feuille fait sans elle.
type Manque struct {
	Cle   string `json:"cle"`
	Texte string `json:"texte"`
}

// Manques : ce que la partie « personnage » des règles (nil : absente) ne définit pas, et sans quoi
// une feuille calcule avec 0 ou laisse la saisie libre. Vide : rien ne manque.
func (f *Feuille) Manques() []Manque {
	if f == nil {
		f = &Feuille{}
	}
	var m []Manque
	if f.DefenseBase == 0 {
		m = append(m, Manque{"defense_base", "défense de base non définie : la DEF est calculée sans base (mod. DEX, armure et divers seulement)"})
	}
	if f.DeDeVie == "" && len(f.DesDeVie) == 0 {
		m = append(m, Manque{"de_de_vie", "dé de vie non défini : à saisir sur chaque feuille"})
	}
	if f.CaracMagie == "" && len(f.CaracsMagie) == 0 {
		m = append(m, Manque{"carac_magie", "caractéristique de magie non définie : à choisir sur chaque feuille (sans elle, pas d'attaque magique)"})
	}
	return m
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

// LesEmplacements : ceux des règles, sinon ceux par défaut (f peut être nil).
func (f *Feuille) LesEmplacements() []Emplacement {
	if f == nil || len(f.Emplacements) == 0 {
		return EmplacementsParDefaut
	}
	return f.Emplacements
}

// Montee : ce que gagne un PJ qui passe un niveau. PV gagnés : somme de Pv et de PvFixe, chaque dé
// de vie étant lancé en vrai et saisi ; sans formule, les PV se saisissent. Points : les points de
// capacité gagnés, que coûtent les rangs de voie (Couts : le coût de chaque rang, le dernier valant
// pour les suivants ; vide : 1 ; CoutsOrigine : de même pour les voies d'une origine donnée) ;
// NiveauMin : le niveau qu'il faut pour prendre chaque rang (0 : aucun). Sans points, les rangs se
// prennent librement. Pm : les PM max gagnés selon le profil du PJ. Etapes : ce que le joueur note
// en plus à certains niveaux.
type Montee struct {
	Pv           []string         `json:"pv,omitempty"` // somme de « dv » (un dé de vie, saisi), « con » (mod. CON), « niveau » (le nouveau)
	PvFixe       int              `json:"pv_fixe,omitempty"`
	PvMin        int              `json:"pv_min,omitempty"` // PV gagnés au moins
	Points       int              `json:"points,omitempty"`
	Couts        []int            `json:"couts,omitempty"`
	CoutsOrigine map[string][]int `json:"couts_origine,omitempty"`
	NiveauMin    []int            `json:"niveau_min,omitempty"`
	Report       bool             `json:"report,omitempty"` // les points non dépensés se gardent pour le niveau suivant
	Pm           []GainPm         `json:"pm,omitempty"`
	Etapes       []Etape          `json:"etapes,omitempty"`
	Aide         string           `json:"aide,omitempty"`
}

// GainPm : les PM max que gagne à chaque niveau un PJ de l'un de ces profils.
type GainPm struct {
	Profils []string `json:"profils"`
	Gain    int      `json:"gain"`
}

// Etape : un écran de plus de la montée, aux niveaux donnés : le joueur y note un choix (une
// capacité…), ajouté aux capacités de sa feuille.
type Etape struct {
	Cle     string `json:"cle"`
	Libelle string `json:"libelle"`
	Aide    string `json:"aide,omitempty"`
	Niveaux []int  `json:"niveaux"`
}

// Formule : les PV gagnés se calculent (dés saisis compris) ; sinon, ils se saisissent.
func (m *Montee) Formule() bool { return m != nil && (len(m.Pv) > 0 || m.PvFixe != 0) }

// NbDes : le nombre de dés de vie à saisir.
func (m *Montee) NbDes() int {
	n := 0
	if m != nil {
		for _, t := range m.Pv {
			if t == "dv" {
				n++
			}
		}
	}
	return n
}

// Cout : ce que coûte le rang r (à partir de 1) d'une voie de cette origine.
func (m *Montee) Cout(origine string, r int) int {
	if m == nil {
		return 1
	}
	couts := m.Couts
	if c, ok := m.CoutsOrigine[origine]; ok && len(c) > 0 {
		couts = c
	}
	switch {
	case len(couts) == 0:
		return 1
	case r <= len(couts):
		return couts[r-1]
	}
	return couts[len(couts)-1]
}

// NiveauPour : le niveau qu'il faut pour prendre le rang r (0 : aucun).
func (m *Montee) NiveauPour(r int) int {
	if m == nil || r < 1 || r > len(m.NiveauMin) {
		return 0
	}
	return m.NiveauMin[r-1]
}

// GainPmDe : les PM max gagnés par niveau par un PJ de ce profil (0 : aucun).
func (m *Montee) GainPmDe(profil string) int {
	if m == nil || strings.TrimSpace(profil) == "" {
		return 0
	}
	for _, g := range m.Pm {
		for _, p := range g.Profils {
			if strings.EqualFold(strings.TrimSpace(p), strings.TrimSpace(profil)) {
				return g.Gain
			}
		}
	}
	return 0
}

// EtapesDu : les étapes en plus d'une montée à ce niveau.
func (m *Montee) EtapesDu(niveau int) []Etape {
	var out []Etape
	if m != nil {
		for _, e := range m.Etapes {
			if slices.Contains(e.Niveaux, niveau) {
				out = append(out, e)
			}
		}
	}
	return out
}

// Repos : une façon de récupérer proposée sur la feuille (un bouton). Ce qu'elle coûte et ce
// qu'elle rend est décrit ici, pas dans le code.
type Repos struct {
	Cle     string   `json:"cle"`
	Libelle string   `json:"libelle"`
	Aide    string   `json:"aide,omitempty"`
	CoutPr  int      `json:"cout_pr,omitempty"` // points de récupération dépensés
	GainPr  int      `json:"gain_pr,omitempty"` // points de récupération rendus
	Pv      []string `json:"pv,omitempty"`      // PV rendus : somme de « dv » (un dé de vie lancé), « con » (mod. CON), « niveau »
	PvMax   bool     `json:"pv_max,omitempty"`  // PV remis au maximum
	PmMax   bool     `json:"pm_max,omitempty"`  // PM remis au maximum
	// NouveauJour : ce repos vaut un nouveau jour (les capacités « par jour » redeviennent
	// utilisables) ; il remet toujours à zéro celles « par » ce repos.
	NouveauJour bool `json:"nouveau_jour,omitempty"`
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
